package cert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"testing"
	"time"
)

func TestRootCANameConstraints(t *testing.T) {
	dir := t.TempDir()
	ca, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if !ca.WasRegenerated() {
		t.Fatal("expected fresh CA to report WasRegenerated=true")
	}

	root := ca.RootCertificate()
	if !root.PermittedDNSDomainsCritical || len(root.PermittedDNSDomains) != 3 {
		t.Fatalf("expected critical YouTube Name Constraints, got critical=%v domains=%v",
			root.PermittedDNSDomainsCritical, root.PermittedDNSDomains)
	}

	// Refuses to sign certs for non-YouTube domains
	for _, bad := range []string{"google.com", "chase.com", "127.0.0.1", "evil-youtube.com", "youtube.com.evil.com"} {
		if _, err := ca.GetCertificate(bad); err == nil {
			t.Fatalf("expected GetCertificate(%q) to be rejected", bad)
		}
	}

	// Allowed YouTube hosts pass full X.509 chain verification against the Name-Constrained Root CA
	pool := x509.NewCertPool()
	pool.AddCert(root)
	for _, good := range []string{"www.youtube.com", "youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be", "www.youtube-nocookie.com"} {
		tlsCert, err := ca.GetCertificate(good)
		if err != nil {
			t.Fatalf("GetCertificate(%q) failed: %v", good, err)
		}
		leaf, err := x509.ParseCertificate(tlsCert.Certificate[0])
		if err != nil {
			t.Fatalf("parse leaf: %v", err)
		}
		if _, err := leaf.Verify(x509.VerifyOptions{DNSName: good, Roots: pool}); err != nil {
			t.Fatalf("leaf.Verify(%q) failed: %v", good, err)
		}
	}

	// Cryptographic proof: even if a leaf cert for "chase.com" were forged with the Root CA key,
	// X.509 Name Constraints cause chain verification to REJECT it!
	forgedKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	forgedTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(99999),
		Subject:      pkix.Name{CommonName: "chase.com"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"chase.com"},
	}
	forgedDER, err := x509.CreateCertificate(rand.Reader, forgedTmpl, ca.rootCert, &forgedKey.PublicKey, ca.rootKey)
	if err != nil {
		t.Fatalf("create forged test cert: %v", err)
	}
	forgedLeaf, _ := x509.ParseCertificate(forgedDER)
	if _, err := forgedLeaf.Verify(x509.VerifyOptions{DNSName: "chase.com", Roots: pool}); err == nil {
		t.Fatal("SECURITY FAILURE: forged non-YouTube leaf cert was NOT rejected by X.509 Name Constraints!")
	}
}
