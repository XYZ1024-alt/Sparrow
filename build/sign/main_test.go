package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func TestParsePrivateKeyAndSignSums(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	pemText := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	seedB64 := base64.StdEncoding.EncodeToString(priv.Seed())
	fullB64 := base64.StdEncoding.EncodeToString(priv)

	for name, raw := range map[string]string{
		"pem":  pemText,
		"seed": seedB64,
		"full": fullB64,
	} {
		parsed, err := parsePrivateKey(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := base64.StdEncoding.EncodeToString(parsed.Public().(ed25519.PublicKey)); got != base64.StdEncoding.EncodeToString(pub) {
			t.Fatalf("%s: pubkey mismatch", name)
		}
	}

	dir := t.TempDir()
	sumsPath := filepath.Join(dir, "SHA256SUMS")
	sigPath := filepath.Join(dir, "SHA256SUMS.sig")
	const sums = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef  sparrow-linux-amd64\n"
	if err := os.WriteFile(sumsPath, []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPARROW_SIGNING_KEY", seedB64)
	if err := signCmd([]string{"-version", "v0.1.0", "-sums", sumsPath, "-out", sigPath}); err != nil {
		t.Fatal(err)
	}
	sigBytes, err := os.ReadFile(sigPath)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigBytes)))
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(pub, []byte("sparrow release 0.1.0\n"+sums), sig) {
		t.Fatal("signature did not verify against expected release message")
	}
}
