package blocker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateDomainSecurity(t *testing.T) {
	good := map[string]string{
		"instagram.com":               "instagram.com",
		"https://www.Netflix.com/foo": "netflix.com",
		"  reddit.com  ":              "reddit.com",
	}
	for in, want := range good {
		got, ok := ValidateDomain(in)
		if !ok || got != want {
			t.Fatalf("ValidateDomain(%q) = (%q, %v), want (%q, true)", in, got, ok, want)
		}
	}

	// Reject injection attempts, whitespace, quotes, protected domains, and invalid hostnames
	bad := []string{
		"",
		"localhost",
		"youtube.com",
		"www.youtube.com",
		"github.com",
		"evil.com\n127.0.0.1 google.com",
		`evil.com"; alert(1); //`,
		"not a domain",
		"127.0.0.1",
		"-bad.com",
	}
	for _, in := range bad {
		if got, ok := ValidateDomain(in); ok {
			t.Fatalf("SECURITY FAILURE: ValidateDomain(%q) accepted as %q", in, got)
		}
	}
}

func TestHiddenAdultAndCategoryBlocking(t *testing.T) {
	// Even with all user-visible toggles OFF, internal adult filter MUST stay active!
	offSettings := SiteBlockSettings{
		BlockSocialMedia:  false,
		BlockOTT:          false,
		BlockDistractions: false,
	}
	for _, adult := range []string{"pornhub.com", "www.xvideos.com", "sub.xnxx.com", "site.xxx", "my-hentai-hub.net"} {
		blocked, cat := IsBlockedHost(adult, offSettings)
		if !blocked || cat != "restricted" {
			t.Fatalf("expected adult host %q blocked as restricted even when toggles OFF, got (%v, %q)", adult, blocked, cat)
		}
	}
	if blocked, _ := IsBlockedHost("instagram.com", offSettings); blocked {
		t.Fatal("expected instagram.com allowed when BlockSocialMedia is false")
	}

	onSettings := DefaultSiteBlockSettings()
	onSettings.CustomBlockedDomains = []string{"custom-distraction.example"}
	for _, host := range []string{"www.instagram.com", "netflix.com", "cricbuzz.com", "sub.custom-distraction.example"} {
		if blocked, _ := IsBlockedHost(host, onSettings); !blocked {
			t.Fatalf("expected %q to be blocked", host)
		}
	}
	for _, safe := range []string{"docs.spring.io", "github.com", "stackoverflow.com", "www.youtube.com"} {
		if blocked, _ := IsBlockedHost(safe, onSettings); blocked {
			t.Fatalf("expected safe host %q NOT to be site-blocked", safe)
		}
	}
}

func TestSyncHostsFileAtomicAndCleanRemoval(t *testing.T) {
	dir := t.TempDir()
	hosts := filepath.Join(dir, "hosts")
	orig := "127.0.0.1 localhost\n::1 localhost\n"
	if err := os.WriteFile(hosts, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}

	// Refuse symlink target
	sym := filepath.Join(dir, "hosts-link")
	_ = os.Symlink(hosts, sym)
	if _, err := syncHostsFile(sym, []string{"instagram.com"}); err == nil {
		t.Fatal("expected symlink /etc/hosts to be rejected")
	}

	// Sync domains cleanly
	changed, err := syncHostsFile(hosts, []string{"instagram.com", "netflix.com"})
	if err != nil || !changed {
		t.Fatalf("syncHostsFile add: changed=%v err=%v", changed, err)
	}
	// Idempotent second call returns changed=false
	changed2, err := syncHostsFile(hosts, []string{"instagram.com", "netflix.com"})
	if err != nil || changed2 {
		t.Fatalf("expected idempotent second syncHostsFile to return changed=false, got changed=%v err=%v", changed2, err)
	}
	raw, _ := os.ReadFile(hosts)
	s := string(raw)
	if !strings.Contains(s, "127.0.0.1 localhost") || !strings.Contains(s, "0.0.0.0 instagram.com") || !strings.Contains(s, "0.0.0.0 www.netflix.com") {
		t.Fatalf("unexpected hosts content:\n%s", s)
	}

	// Clean removal restores original lines intact
	if changed, err := syncHostsFile(hosts, nil); err != nil || !changed {
		t.Fatalf("syncHostsFile remove: changed=%v err=%v", changed, err)
	}
	rawAfter, _ := os.ReadFile(hosts)
	after := string(rawAfter)
	if strings.Contains(after, "DEVFOCUS-OS") || strings.Contains(after, "instagram.com") {
		t.Fatalf("managed block not cleanly removed:\n%s", after)
	}
	if !strings.Contains(after, "127.0.0.1 localhost") {
		t.Fatalf("original hosts entries lost:\n%s", after)
	}
}
