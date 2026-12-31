package blocker

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"
)

// SiteBlockSettings controls user-visible distraction blocking categories.
// Note: Adult/NSFW blocking is permanently enforced internally and intentionally omitted from settings/UI.
type SiteBlockSettings struct {
	BlockSocialMedia     bool     `json:"blockSocialMedia"`
	BlockOTT             bool     `json:"blockOtt"`
	BlockDistractions    bool     `json:"blockDistractions"`
	CustomBlockedDomains []string `json:"customBlockedDomains"`
}

// DefaultSiteBlockSettings enables Social Media, OTT, and Distraction blocking by default.
func DefaultSiteBlockSettings() SiteBlockSettings {
	return SiteBlockSettings{
		BlockSocialMedia:     true,
		BlockOTT:             true,
		BlockDistractions:    true,
		CustomBlockedDomains: []string{},
	}
}

var domainRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+$`)

// Protected domains that must never be added to custom blocklists.
var protectedDomains = map[string]bool{
	"localhost":           true,
	"youtube.com":         true,
	"youtu.be":            true,
	"youtube-nocookie.com": true,
	"github.com":          true,
}

// SocialMediaDomains lists major social media platforms & mobile/API hosts.
var SocialMediaDomains = []string{
	"instagram.com",
	"facebook.com",
	"fb.com",
	"messenger.com",
	"threads.net",
	"threads.com",
	"x.com",
	"twitter.com",
	"tiktok.com",
	"snapchat.com",
	"reddit.com",
	"old.reddit.com",
	"pinterest.com",
	"tumblr.com",
	"quora.com",
	"sharechat.com",
	"mojapp.in",
	"bsky.app",
	"mastodon.social",
}

// OTTDomains lists major OTT & entertainment streaming platforms.
var OTTDomains = []string{
	"netflix.com",
	"primevideo.com",
	"hotstar.com",
	"jiocinema.com",
	"sonyliv.com",
	"zee5.com",
	"disneyplus.com",
	"hulu.com",
	"max.com",
	"hbomax.com",
	"peacocktv.com",
	"paramountplus.com",
	"twitch.tv",
	"kick.com",
	"crunchyroll.com",
	"mxplayer.in",
	"altbalaji.com",
	"aha.video",
	"voot.com",
	"appletv.apple.com",
	"tv.apple.com",
	"tubitv.com",
	"pluto.tv",
}

// DistractionDomains lists gaming/meme/gossip/short-form distraction portals.
var DistractionDomains = []string{
	"9gag.com",
	"imgur.com",
	"buzzfeed.com",
	"boredpanda.com",
	"cricbuzz.com",
	"espncricinfo.com",
	"dream11.com",
	"my11circle.com",
	"poki.com",
	"crazygames.com",
	"miniclip.com",
	"chess.com",
	"lichess.org",
	"dailymotion.com",
	"vimeo.com",
	"rumble.com",
	"bilibili.com",
}

// ValidateDomain strictly validates and normalizes a hostname to prevent injection into /etc/hosts or PAC.
func ValidateDomain(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	if idx := strings.IndexAny(s, "/:?#"); idx != -1 {
		s = s[:idx]
	}
	s = strings.TrimPrefix(s, "www.")
	s = strings.Trim(s, ".")
	if s == "" || len(s) > 253 {
		return "", false
	}
	if !domainRe.MatchString(s) {
		return "", false
	}
	if net.ParseIP(s) != nil {
		return "", false
	}
	// Require a valid alphabetic TLD (blocks IPv4/numeric hostnames)
	lastDot := strings.LastIndexByte(s, '.')
	if lastDot == -1 || len(s)-lastDot-1 < 2 {
		return "", false
	}
	tld := s[lastDot+1:]
	hasLetter := false
	for i := 0; i < len(tld); i++ {
		if tld[i] >= 'a' && tld[i] <= 'z' {
			hasLetter = true
			break
		}
	}
	if !hasLetter {
		return "", false
	}
	if protectedDomains[s] {
		return "", false
	}
	for p := range protectedDomains {
		if strings.HasSuffix(s, "."+p) {
			return "", false
		}
	}
	return s, true
}

// SanitizeCustomDomains filters, normalizes, and deduplicates user-provided custom domains (capped at 200).
func SanitizeCustomDomains(raw []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		d, ok := ValidateDomain(item)
		if !ok || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
		if len(out) >= 200 {
			break
		}
	}
	sort.Strings(out)
	return out
}

// EffectiveBlockedDomains returns all domains to enforce at the OS layer (including internal hidden adult domains).
// Never serialize this slice to user-facing JSON APIs.
func EffectiveBlockedDomains(s SiteBlockSettings) []string {
	seen := make(map[string]bool)
	add := func(list []string) {
		for _, raw := range list {
			if d, ok := ValidateDomain(raw); ok && !seen[d] {
				seen[d] = true
			}
		}
	}

	// Internal adult/NSFW domains are ALWAYS active regardless of settings
	add(internalAdultDomains)

	if s.BlockSocialMedia {
		add(SocialMediaDomains)
	}
	if s.BlockOTT {
		add(OTTDomains)
	}
	if s.BlockDistractions {
		add(DistractionDomains)
	}
	add(s.CustomBlockedDomains)

	out := make([]string, 0, len(seen))
	for d := range seen {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// IsBlockedHost checks if host matches any active blocked category or internal adult domain/pattern.
func IsBlockedHost(host string, s SiteBlockSettings) (bool, string) {
	h := normalizeHost(host)
	if h == "" {
		return false, ""
	}
	// 1. Always enforce hidden internal adult filter first
	if isInternalAdultHost(h) {
		return true, "restricted"
	}
	// 2. Social Media
	if s.BlockSocialMedia && matchesAnyDomain(h, SocialMediaDomains) {
		return true, "social_media"
	}
	// 3. OTT / Streaming
	if s.BlockOTT && matchesAnyDomain(h, OTTDomains) {
		return true, "ott_streaming"
	}
	// 4. Distractions
	if s.BlockDistractions && matchesAnyDomain(h, DistractionDomains) {
		return true, "distraction"
	}
	// 5. Custom blocked domains
	if matchesAnyDomain(h, s.CustomBlockedDomains) {
		return true, "custom_blocked"
	}
	return false, ""
}

func normalizeHost(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if idx := strings.IndexByte(h, ':'); idx != -1 {
		h = h[:idx]
	}
	return strings.Trim(h, ".")
}

func matchesAnyDomain(host string, domains []string) bool {
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// BuildPACScript builds a strict, injection-safe PAC script.
// YouTube routes to proxyAddr for topic filtering; blocked domains route to proxyAddr (which returns 403 immediately
// without dialing upstream or performing MITM); all other internet traffic goes DIRECT.
func BuildPACScript(proxyAddr string, s SiteBlockSettings) string {
	// Validate proxyAddr contains only safe host:port characters
	safeProxy := "127.0.0.1:8787"
	if regexp.MustCompile(`^[a-zA-Z0-9.\-]+:[0-9]{1,5}$`).MatchString(proxyAddr) {
		safeProxy = proxyAddr
	}

	// Only embed user-configured / standard blocked domains in PAC; internal adult filtering uses
	// /etc/hosts + obfuscated host/keyword check so adult domains aren't listed in plaintext in the PAC file.
	var pacDomains []string
	if s.BlockSocialMedia {
		pacDomains = append(pacDomains, SocialMediaDomains...)
	}
	if s.BlockOTT {
		pacDomains = append(pacDomains, OTTDomains...)
	}
	if s.BlockDistractions {
		pacDomains = append(pacDomains, DistractionDomains...)
	}
	pacDomains = append(pacDomains, SanitizeCustomDomains(s.CustomBlockedDomains)...)

	var b strings.Builder
	b.WriteString("function FindProxyForURL(url, host) {\n")
	b.WriteString("  host = (host || \"\").toLowerCase();\n")
	b.WriteString("  if (\n")
	b.WriteString("    host === \"youtube.com\" ||\n")
	b.WriteString("    host === \"www.youtube.com\" ||\n")
	b.WriteString("    host === \"m.youtube.com\" ||\n")
	b.WriteString("    host === \"music.youtube.com\" ||\n")
	b.WriteString("    host === \"youtu.be\" ||\n")
	b.WriteString("    host === \"www.youtube-nocookie.com\"\n")
	b.WriteString("  ) {\n")
	b.WriteString(fmt.Sprintf("    return \"PROXY %s\";\n", safeProxy))
	b.WriteString("  }\n")

	if len(pacDomains) > 0 {
		b.WriteString("  var blocked = [\n")
		for i, d := range pacDomains {
			comma := ","
			if i == len(pacDomains)-1 {
				comma = ""
			}
			b.WriteString(fmt.Sprintf("    %q%s\n", d, comma))
		}
		b.WriteString("  ];\n")
		b.WriteString("  for (var i = 0; i < blocked.length; i++) {\n")
		b.WriteString("    var d = blocked[i];\n")
		b.WriteString("    if (host === d || host.endsWith(\".\" + d)) {\n")
		b.WriteString(fmt.Sprintf("      return \"PROXY %s\";\n", safeProxy))
		b.WriteString("    }\n")
		b.WriteString("  }\n")
	}

	// Route adult-TLD & known adult host tokens to proxy 403 block without exposing domain lists in Dashboard
	b.WriteString("  if (host.endsWith(\".xxx\") || host.endsWith(\".adult\") || host.endsWith(\".porn\") || host.endsWith(\".sex\") || /(porn|xvideos|xnxx|xhamster|redtube|youporn|spankbang|eporner|chaturbate|onlyfans|brazzers|hentai|rule34|cam4|stripchat|bongacams|livejasmin|youjizz|beeg|tnaflix|fansly|fapello|erome|literotica|tube8)/.test(host)) {\n")
	b.WriteString(fmt.Sprintf("    return \"PROXY %s\";\n", safeProxy))
	b.WriteString("  }\n")

	b.WriteString("  return \"DIRECT\";\n")
	b.WriteString("}\n")
	return b.String()
}
