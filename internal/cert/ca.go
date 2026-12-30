package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	CAName       = "DevFocus OS Local Root CA"
	caCertFile   = "ca.crt"
	caKeyFile    = "ca.key"
	leafValidity = 30 * 24 * time.Hour
)

// PermittedYouTubeDomains cryptographically restricts the local Root CA via X.509 Name Constraints
// (RFC 5280 §4.2.1.10) so macOS & browsers will NEVER trust this CA for any non-YouTube domain.
var PermittedYouTubeDomains = []string{
	"youtube.com",
	"youtu.be",
	"youtube-nocookie.com",
}

// IsAllowedYouTubeHost returns true strictly for supported YouTube web hostnames.
func IsAllowedYouTubeHost(host string) bool {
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

// CA manages the Name-Constrained local Root CA and dynamically signs short-lived leaf certificates
// strictly for intercepted YouTube hostnames.
type CA struct {
	certPath    string
	keyPath     string
	rootCert    *x509.Certificate
	rootKey     *ecdsa.PrivateKey
	regenerated bool

	mu    sync.RWMutex
	cache map[string]*cachedLeaf
}

type cachedLeaf struct {
	cert      *tls.Certificate
	expiresAt time.Time
}

// LoadOrCreate loads an existing Name-Constrained Root CA from certDir, or creates a new one if absent
// or if an older legacy CA without X.509 Name Constraints is detected.
func LoadOrCreate(certDir string) (*CA, error) {
	if err := os.MkdirAll(certDir, 0o700); err != nil {
		return nil, fmt.Errorf("create cert dir: %w", err)
	}
	_ = os.Chmod(certDir, 0o700)

	certPath := filepath.Join(certDir, caCertFile)
	keyPath := filepath.Join(certDir, caKeyFile)
	regenerated := false

	needGenerate := false
	if _, err := os.Stat(certPath); errors.Is(err, os.ErrNotExist) {
		needGenerate = true
	} else if err == nil {
		// Check if existing CA has X.509 Name Constraints; regenerate legacy unconstrained CAs automatically
		if existing, parseErr := parseCertFile(certPath); parseErr != nil || !hasYouTubeNameConstraints(existing) {
			needGenerate = true
		}
	}

	if needGenerate {
		if err := generateRootCA(certPath, keyPath); err != nil {
			return nil, err
		}
		regenerated = true
	}

	rootCert, err := parseCertFile(certPath)
	if err != nil {
		return nil, err
	}

	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read CA key: %w", err)
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, errors.New("invalid CA key PEM")
	}
	rootKey, err := x509.ParseECPrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse CA key: %w", err)
	}

	return &CA{
		certPath:    certPath,
		keyPath:     keyPath,
		rootCert:    rootCert,
		rootKey:     rootKey,
		regenerated: regenerated,
		cache:       make(map[string]*cachedLeaf),
	}, nil
}

// WasRegenerated reports whether a fresh Name-Constrained Root CA was generated during LoadOrCreate.
func (c *CA) WasRegenerated() bool {
	return c.regenerated
}

// CertPath returns the absolute path to ca.crt (for macOS System Keychain trust).
func (c *CA) CertPath() string {
	return c.certPath
}

// RootCertificate returns the parsed X.509 Root CA certificate.
func (c *CA) RootCertificate() *x509.Certificate {
	return c.rootCert
}

// GetCertificate signs (or retrieves from cache) a TLS leaf certificate strictly for allowed YouTube hosts.
func (c *CA) GetCertificate(host string) (*tls.Certificate, error) {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if !IsAllowedYouTubeHost(host) {
		return nil, fmt.Errorf("refusing to sign certificate for non-YouTube host: %q", host)
	}

	now := time.Now()
	c.mu.RLock()
	if entry, ok := c.cache[host]; ok && now.Before(entry.expiresAt.Add(-24*time.Hour)) {
		c.mu.RUnlock()
		return entry.cert, nil
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if entry, ok := c.cache[host]; ok && now.Before(entry.expiresAt.Add(-24*time.Hour)) {
		return entry.cert, nil
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate leaf key: %w", err)
	}

	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}

	expiresAt := now.Add(leafValidity)
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   host,
			Organization: []string{"DevFocus OS Local Proxy"},
		},
		NotBefore:   now.Add(-5 * time.Minute),
		NotAfter:    expiresAt,
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{host},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, tmpl, c.rootCert, &leafKey.PublicKey, c.rootKey)
	if err != nil {
		return nil, fmt.Errorf("sign leaf cert: %w", err)
	}

	tlsCert := &tls.Certificate{
		Certificate: [][]byte{derBytes, c.rootCert.Raw},
		PrivateKey:  leafKey,
	}

	c.cache[host] = &cachedLeaf{
		cert:      tlsCert,
		expiresAt: expiresAt,
	}
	return tlsCert, nil
}

func parseCertFile(path string) (*x509.Certificate, error) {
	certPEM, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read CA cert: %w", err)
	}
	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil {
		return nil, errors.New("invalid CA cert PEM")
	}
	return x509.ParseCertificate(certBlock.Bytes)
}

func hasYouTubeNameConstraints(c *x509.Certificate) bool {
	if c == nil || !c.PermittedDNSDomainsCritical || len(c.PermittedDNSDomains) != len(PermittedYouTubeDomains) {
		return false
	}
	want := make(map[string]bool, len(PermittedYouTubeDomains))
	for _, d := range PermittedYouTubeDomains {
		want[d] = true
	}
	for _, d := range c.PermittedDNSDomains {
		if !want[d] {
			return false
		}
	}
	return true
}

func generateRootCA(certPath, keyPath string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate CA key: %w", err)
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}

	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   CAName,
			Organization: []string{"DevFocus OS"},
		},
		NotBefore:                   now.Add(-10 * time.Minute),
		NotAfter:                    now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage:                    x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid:       true,
		IsCA:                        true,
		MaxPathLen:                  0,
		MaxPathLenZero:              true,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         append([]string(nil), PermittedYouTubeDomains...),
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return fmt.Errorf("create CA cert: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyBytes, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return fmt.Errorf("marshal CA key: %w", err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	if err := writeFileAtomicSync(certPath, certPEM, 0o644); err != nil {
		return fmt.Errorf("write CA cert: %w", err)
	}
	if err := writeFileAtomicSync(keyPath, keyPEM, 0o600); err != nil {
		return fmt.Errorf("write CA key: %w", err)
	}
	return nil
}

func writeFileAtomicSync(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return err
	}
	return os.Rename(tmpName, path)
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return nil, fmt.Errorf("generate serial: %w", err)
	}
	return n, nil
}
