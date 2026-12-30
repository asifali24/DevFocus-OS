package proxy

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"

	"devfocus-os/internal/matcher"
	"devfocus-os/internal/state"
)

var (
	cspNonceRe       = regexp.MustCompile(`nonce="([A-Za-z0-9+/=_-]+)"`)
	cspHeaderNonceRe = regexp.MustCompile(`'nonce-([A-Za-z0-9+/=_-]+)'`)
)

// IsYouTubeHost returns true ONLY for YouTube web hosts we should intercept.
// All other hosts (banking, email, GitHub, CDNs, etc.) pass through untouched.
func IsYouTubeHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if idx := strings.IndexByte(h, ':'); idx != -1 {
		h = h[:idx]
	}
	switch h {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be", "www.youtube-nocookie.com":
		return true
	default:
		return false
	}
}

// ExtractScriptNonce finds YouTube's per-request CSP nonce inside HTML or CSP header.
func ExtractScriptNonce(htmlBytes []byte, cspHeader string) string {
	if m := cspNonceRe.FindSubmatch(htmlBytes); len(m) >= 2 {
		return string(m[1])
	}
	if cspHeader != "" {
		if m := cspHeaderNonceRe.FindStringSubmatch(cspHeader); len(m) >= 2 {
			return m[1]
		}
	}
	return ""
}

// InjectIntoHTML inserts DevFocus CSS & JS (with synchronously embedded rules/status) into YouTube HTML.
func InjectIntoHTML(htmlBytes []byte, cspHeader string, snap state.StatusSnapshot) []byte {
	nonce := ExtractScriptNonce(htmlBytes, cspHeader)
	block := []byte(buildInjectionBlock(nonce, snap))

	if idx := bytes.Index(htmlBytes, []byte("</head>")); idx != -1 {
		out := make([]byte, 0, len(htmlBytes)+len(block))
		out = append(out, htmlBytes[:idx]...)
		out = append(out, block...)
		out = append(out, htmlBytes[idx:]...)
		return out
	}
	if idx := bytes.Index(htmlBytes, []byte("</body>")); idx != -1 {
		out := make([]byte, 0, len(htmlBytes)+len(block))
		out = append(out, htmlBytes[:idx]...)
		out = append(out, block...)
		out = append(out, htmlBytes[idx:]...)
		return out
	}
	return append(htmlBytes, block...)
}

// ExtractInitialPlayerVideoInfo parses `ytInitialPlayerResponse = {...}` from YouTube `/watch` HTML.
func ExtractInitialPlayerVideoInfo(htmlBytes []byte) (matcher.VideoInfo, bool) {
	markers := [][]byte{
		[]byte("var ytInitialPlayerResponse = "),
		[]byte(`window["ytInitialPlayerResponse"] = `),
		[]byte("ytInitialPlayerResponse = "),
	}
	var start int = -1
	for _, marker := range markers {
		if idx := bytes.Index(htmlBytes, marker); idx != -1 {
			start = idx + len(marker)
			break
		}
	}
	if start == -1 {
		return matcher.VideoInfo{}, false
	}

	rawJSON, ok := extractBalancedJSONObject(htmlBytes[start:])
	if !ok {
		return matcher.VideoInfo{}, false
	}

	var parsed struct {
		VideoDetails struct {
			VideoID          string `json:"videoId"`
			Title            string `json:"title"`
			Author           string `json:"author"`
			ShortDescription string `json:"shortDescription"`
		} `json:"videoDetails"`
	}
	if err := json.Unmarshal(rawJSON, &parsed); err != nil {
		return matcher.VideoInfo{}, false
	}
	if parsed.VideoDetails.Title == "" && parsed.VideoDetails.Author == "" {
		return matcher.VideoInfo{}, false
	}
	return matcher.VideoInfo{
		VideoID:     parsed.VideoDetails.VideoID,
		Title:       parsed.VideoDetails.Title,
		Channel:     parsed.VideoDetails.Author,
		Description: parsed.VideoDetails.ShortDescription,
	}, true
}

func extractBalancedJSONObject(data []byte) ([]byte, bool) {
	idx := bytes.IndexByte(data, '{')
	if idx == -1 {
		return nil, false
	}
	depth := 0
	inString := false
	escaped := false

	for i := idx; i < len(data); i++ {
		ch := data[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}

		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return data[idx : i+1], true
			}
		}
	}
	return nil, false
}

// FilterPlayerAPIResponse inspects `/youtubei/v1/player` JSON responses.
// 1. Strips ad payloads (`adPlacements`, `playerAds`, `adSlots`) if blockAds is enabled.
// 2. When DevFocus strict mode is active, blocks non-dev videos at the network layer by stripping streamingData.
func FilterPlayerAPIResponse(body []byte, store *state.Store) ([]byte, bool) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return body, false
	}

	modified := false
	cfg := store.Config()

	// Strip network-level YouTube ads
	if cfg.Filter.BlockAds {
		var adsRemoved int64
		for _, key := range []string{"adPlacements", "playerAds", "adSlots"} {
			if raw, exists := payload[key]; exists {
				if arr, ok := raw.([]any); ok && len(arr) > 0 {
					adsRemoved += int64(len(arr))
				}
				delete(payload, key)
				modified = true
			}
		}
		if adsRemoved > 0 {
			store.RecordAdsBlocked(adsRemoved)
		}
	}

	filteringActive := store.IsFilteringActive()
	if !filteringActive {
		store.TouchActivity()
	}

	// Extract video metadata
	var info matcher.VideoInfo
	if vd, ok := payload["videoDetails"].(map[string]any); ok {
		info.VideoID, _ = vd["videoId"].(string)
		info.Title, _ = vd["title"].(string)
		info.Channel, _ = vd["author"].(string)
		info.Description, _ = vd["shortDescription"].(string)
	}

	if filteringActive && (info.Title != "" || info.Channel != "") {
		dec := store.Matcher().Evaluate(info)
		store.RecordVideoDecision(info.Title, info.Channel, dec, state.ModeDevFocus)
		if !dec.Allow {
			snap := store.Status()
			headline := "Blocked by DevFocus OS — Non-Programming Topic"
			var subreason string
			if snap.RemainingSeconds > 0 {
				subreason = "Click \"Start Free Mode\" in the bottom-right pill or top Menu Bar (" + formatSecondsHuman(snap.RemainingSeconds) + " remaining today)."
			} else {
				subreason = "Your 2-hour daily non-dev limit is exhausted. Enter your Master Password in the bottom-right pill or top Menu Bar to unlock extra time."
			}

			delete(payload, "streamingData")
			payload["playabilityStatus"] = map[string]any{
				"status": "UNPLAYABLE",
				"reason": headline + ". " + subreason,
				"errorScreen": map[string]any{
					"playerErrorMessageRenderer": map[string]any{
						"reason":    map[string]any{"simpleText": headline},
						"subreason": map[string]any{"simpleText": subreason},
						"icon":      map[string]any{"iconType": "ERROR_OUTLINE"},
					},
				},
			}
			modified = true
		}
	} else if !filteringActive && (info.Title != "" || info.Channel != "") {
		dec := store.Matcher().Evaluate(info)
		if dec.Allow {
			// Watching a CS/dev video during Free Mode: pause the 2h non-dev timer!
			store.PauseNonDevActivity()
			store.RecordVideoDecision(info.Title, info.Channel, dec, state.ModeFreeSession)
		} else {
			// Watching a non-CS video during Free Mode: start ticking the 2h timer!
			store.TouchNonDevActivity()
			store.RecordVideoDecision(info.Title, info.Channel, matcher.Decision{
				Allow:  true,
				Reason: "free_mode_non_dev",
			}, state.ModeFreeSession)
		}
	}

	if !modified {
		return body, false
	}

	out, err := json.Marshal(payload)
	if err != nil {
		return body, false
	}
	return out, true
}
