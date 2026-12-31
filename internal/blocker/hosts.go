package blocker

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

var hostsMu sync.Mutex

const (
	EtcHostsPath = "/etc/hosts"
	beginMarker  = "# BEGIN DEVFOCUS-OS MANAGED BLOCK"
	endMarker    = "# END DEVFOCUS-OS MANAGED BLOCK"
)

// SyncEtcHosts atomically updates the managed DevFocus OS block in /etc/hosts and flushes macOS DNS cache when changed.
func SyncEtcHosts(settings SiteBlockSettings) error {
	domains := EffectiveBlockedDomains(settings)
	changed, err := syncHostsFile(EtcHostsPath, domains)
	if err != nil {
		return err
	}
	if changed {
		flushMacOSDNSCache()
	}
	return nil
}

// RemoveEtcHostsBlock cleanly strips the managed DevFocus OS block from /etc/hosts (used on uninstall).
func RemoveEtcHostsBlock() error {
	changed, err := syncHostsFile(EtcHostsPath, nil)
	if err != nil {
		return err
	}
	if changed {
		flushMacOSDNSCache()
	}
	return nil
}

func syncHostsFile(hostsPath string, domains []string) (bool, error) {
	hostsMu.Lock()
	defer hostsMu.Unlock()

	// Refuse to follow symlinks on /etc/hosts (symlink-attack defense)
	if info, err := os.Lstat(hostsPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("refusing to modify symlink %s", hostsPath)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	existingBytes, err := os.ReadFile(hostsPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", hostsPath, err)
	}

	cleaned := stripManagedBlock(string(existingBytes))

	var out strings.Builder
	out.WriteString(strings.TrimRight(cleaned, "\n"))
	out.WriteString("\n")

	if len(domains) > 0 {
		out.WriteString("\n")
		out.WriteString(beginMarker)
		out.WriteString("\n")
		for _, d := range domains {
			valid, ok := ValidateDomain(d)
			if !ok {
				continue
			}
			out.WriteString("0.0.0.0 " + valid + "\n")
			out.WriteString(":: " + valid + "\n")
			if !strings.HasPrefix(valid, "www.") {
				out.WriteString("0.0.0.0 www." + valid + "\n")
				out.WriteString(":: www." + valid + "\n")
			}
			if !strings.HasPrefix(valid, "m.") {
				out.WriteString("0.0.0.0 m." + valid + "\n")
				out.WriteString(":: m." + valid + "\n")
			}
		}
		out.WriteString(endMarker)
		out.WriteString("\n")
	}

	newContent := out.String()
	if newContent == string(existingBytes) {
		return false, nil // No changes needed — avoid unnecessary disk writes & DNS flushes
	}

	dir := filepath.Dir(hostsPath)
	f, err := os.CreateTemp(dir, ".devfocus-hosts-*")
	if err != nil {
		return false, fmt.Errorf("create temp hosts: %w", err)
	}
	tmpName := f.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		cleanup()
		return false, err
	}
	_ = f.Chown(0, 0)
	if _, err := f.WriteString(newContent); err != nil {
		_ = f.Close()
		cleanup()
		return false, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return false, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return false, err
	}
	if err := os.Rename(tmpName, hostsPath); err != nil {
		cleanup()
		return false, err
	}
	return true, nil
}

func stripManagedBlock(content string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	inBlock := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == beginMarker {
			inBlock = true
			continue
		}
		if trimmed == endMarker {
			inBlock = false
			continue
		}
		if !inBlock {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func flushMacOSDNSCache() {
	_ = exec.Command("/usr/bin/dscacheutil", "-flushcache").Run()
	_ = exec.Command("/usr/bin/killall", "-HUP", "mDNSResponder").Run()
}
