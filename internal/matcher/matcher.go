package matcher

import (
	"regexp"
	"strings"

	"devfocus-os/internal/topics"
)

var (
	wsCollapseRe = regexp.MustCompile(`\s+`)
	endsAlphaRe  = regexp.MustCompile(`[a-z0-9]$`)
	urlStripRe   = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`)
)

// VideoInfo holds metadata extracted from a YouTube video page or InnerTube API response.
type VideoInfo struct {
	VideoID     string `json:"videoId,omitempty"`
	Title       string `json:"title"`
	Channel     string `json:"channel"`
	Description string `json:"description,omitempty"`
	IsShort     bool   `json:"isShort"`
}

// Decision represents the evaluation outcome for a YouTube video.
type Decision struct {
	Allow          bool   `json:"allow"`
	Reason         string `json:"reason"`
	MatchedBy      string `json:"matchedBy,omitempty"`
	MatchedKeyword string `json:"matchedKeyword,omitempty"`
}

type customRule struct {
	ID    string
	Label string
	Re    *regexp.Regexp
}

type keywordRule struct {
	Keyword string
	Re      *regexp.Regexp
}

type builtinRule struct {
	ID       string
	Name     string
	Keywords []keywordRule
}

type trustedChannelRule struct {
	ID         string
	Name       string
	Normalized string
}

// Compiled holds pre-compiled regex rules for instant evaluation across thousands of videos.
type Compiled struct {
	Settings        topics.FilterSettings
	customRules     []customRule
	builtinRules    []builtinRule
	trustedChannels []trustedChannelRule
	noiseRules      []keywordRule
}

// NormalizeText collapses internal whitespace and trims outer spaces.
func NormalizeText(s string) string {
	return strings.TrimSpace(wsCollapseRe.ReplaceAllString(s, " "))
}

// NormalizeChannelName normalizes channel handles/names for exact comparison.
func NormalizeChannelName(name string) string {
	n := NormalizeText(name)
	n = strings.TrimPrefix(n, "@")
	return strings.ToLower(n)
}

// BuildKeywordRegex builds a boundary-aware, case-insensitive RE2 regexp.
// Handles symbols like C++, C#12, .NET, HTTP/3, Spring-Boot where \b fails.
func BuildKeywordRegex(rawKeyword string) *regexp.Regexp {
	cleaned := strings.ToLower(strings.TrimSpace(rawKeyword))
	if cleaned == "" {
		return nil
	}

	parts := wsCollapseRe.Split(cleaned, -1)
	escaped := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			escaped = append(escaped, regexp.QuoteMeta(p))
		}
	}
	if len(escaped) == 0 {
		return nil
	}

	body := strings.Join(escaped, `[\s\-_]+`)
	leftBoundary := `(?:^|[^a-z0-9_])`
	rightBoundary := `(?:$|[^a-z_])`
	if endsAlphaRe.MatchString(cleaned) {
		rightBoundary = `(?:$|[^a-z0-9_])`
	}

	re, err := regexp.Compile(`(?i)` + leftBoundary + body + rightBoundary)
	if err != nil {
		return nil
	}
	return re
}

// Compile pre-compiles FilterSettings into a thread-safe, read-only Compiled matcher.
func Compile(settings topics.FilterSettings) *Compiled {
	disabled := make(map[string]bool, len(settings.DisabledBuiltinTopics))
	for _, id := range settings.DisabledBuiltinTopics {
		disabled[id] = true
	}

	var customRules []customRule
	for _, ct := range settings.CustomTopics {
		if !ct.Enabled {
			continue
		}
		label := NormalizeText(ct.Label)
		re := BuildKeywordRegex(label)
		if re != nil {
			id := ct.ID
			if id == "" {
				id = strings.ToLower(label)
			}
			customRules = append(customRules, customRule{ID: id, Label: label, Re: re})
		}
	}

	var builtinRules []builtinRule
	for _, bt := range topics.BuiltinTopics {
		if disabled[bt.ID] {
			continue
		}
		var kwRules []keywordRule
		for _, kw := range bt.Keywords {
			if re := BuildKeywordRegex(kw); re != nil {
				kwRules = append(kwRules, keywordRule{Keyword: kw, Re: re})
			}
		}
		if len(kwRules) > 0 {
			builtinRules = append(builtinRules, builtinRule{
				ID:       bt.ID,
				Name:     bt.Name,
				Keywords: kwRules,
			})
		}
	}

	var trusted []trustedChannelRule
	for _, ch := range settings.TrustedChannels {
		if !ch.Enabled {
			continue
		}
		norm := NormalizeChannelName(ch.Name)
		if norm != "" {
			id := ch.ID
			if id == "" {
				id = norm
			}
			trusted = append(trusted, trustedChannelRule{ID: id, Name: ch.Name, Normalized: norm})
		}
	}

	var noiseRules []keywordRule
	if settings.ExcludeGamingNoise {
		for _, kw := range topics.NoiseExclusionKeywords {
			if re := BuildKeywordRegex(kw); re != nil {
				noiseRules = append(noiseRules, keywordRule{Keyword: kw, Re: re})
			}
		}
	}

	return &Compiled{
		Settings:        settings,
		customRules:     customRules,
		builtinRules:    builtinRules,
		trustedChannels: trusted,
		noiseRules:      noiseRules,
	}
}

// Evaluate checks whether a video is allowed while DevFocus strict mode is active.
func (c *Compiled) Evaluate(video VideoInfo) Decision {
	if video.IsShort && c.Settings.HideShorts {
		return Decision{Allow: false, Reason: "shorts_hidden"}
	}

	title := NormalizeText(video.Title)
	channel := NormalizeText(video.Channel)
	// Strip URLs from descriptions so social links (https://...) never trigger "http"/"https" networking rules
	desc := NormalizeText(urlStripRe.ReplaceAllString(video.Description, " "))

	if title == "" && channel == "" && desc == "" {
		return Decision{Allow: true, Reason: "pending_metadata"}
	}

	parts := make([]string, 0, 3)
	if title != "" {
		parts = append(parts, title)
	}
	if channel != "" {
		parts = append(parts, channel)
	}
	if desc != "" {
		parts = append(parts, desc)
	}
	combined := strings.Join(parts, " | ")
	normChannel := NormalizeChannelName(channel)

	// 1. Trusted channels whitelist (exact normalized channel name)
	if normChannel != "" {
		for _, ch := range c.trustedChannels {
			if normChannel == ch.Normalized {
				return Decision{
					Allow:     true,
					Reason:    "trusted_channel",
					MatchedBy: ch.Name,
				}
			}
		}
	}

	// 2. Custom topics (highest priority; overrides gaming/noise exclusions)
	for _, ct := range c.customRules {
		if ct.Re.MatchString(combined) {
			return Decision{
				Allow:          true,
				Reason:         "custom_topic",
				MatchedBy:      ct.Label,
				MatchedKeyword: ct.Label,
			}
		}
	}

	// 3. Gaming / non-dev false-positive exclusion
	for _, n := range c.noiseRules {
		if n.Re.MatchString(combined) {
			return Decision{
				Allow:          false,
				Reason:         "noise_excluded",
				MatchedKeyword: n.Keyword,
			}
		}
	}

	// 4. Built-in programming & CS topics
	for _, bt := range c.builtinRules {
		for _, kw := range bt.Keywords {
			if kw.Re.MatchString(combined) {
				return Decision{
					Allow:          true,
					Reason:         "builtin_topic",
					MatchedBy:      bt.Name,
					MatchedKeyword: kw.Keyword,
				}
			}
		}
	}

	// 5. Default deny non-programming content
	return Decision{Allow: false, Reason: "not_programming"}
}
