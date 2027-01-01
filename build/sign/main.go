// Command sign manages Sparrow release signing keys and signs SHA256SUMS
// files for GitHub Releases in the exact format verified by internal/update.
//
// Usage:
//
//	go run ./build/sign keygen
//	go run ./build/sign pubkey
//	go run ./build/sign sign -version 0.1.0 -sums dist/SHA256SUMS -out dist/SHA256SUMS.sig
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "keygen":
		if err := keygenCmd(); err != nil {
			fatal(err)
		}
	case "pubkey":
		if err := pubkeyCmd(); err != nil {
			fatal(err)
		}
	case "sign":
		if err := signCmd(os.Args[2:]); err != nil {
			fatal(err)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: sign <keygen|pubkey|sign -version V -sums FILE [-out SIG]>")
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "sign:", err)
	os.Exit(1)
}

func keygenCmd() error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	fmt.Printf("PUBLIC_KEY_B64=%s\n", base64.StdEncoding.EncodeToString(pub))
	fmt.Printf("PRIVATE_KEY_SEED_B64=%s\n", base64.StdEncoding.EncodeToString(priv.Seed()))
	fmt.Print(string(block))
	return nil
}

func loadPrivateKey() (ed25519.PrivateKey, error) {
	raw := strings.TrimSpace(os.Getenv("SPARROW_SIGNING_KEY"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("UPDATE_SIGNING_KEY"))
	}
	if raw == "" {
		return nil, errors.New("SPARROW_SIGNING_KEY (or UPDATE_SIGNING_KEY) is empty")
	}
	return parsePrivateKey(raw)
}

// parsePrivateKey accepts a PKCS#8 PEM private key, a base64-encoded 32-byte
// Ed25519 seed, or a base64-encoded 64-byte Ed25519 private key.
func parsePrivateKey(raw string) (ed25519.PrivateKey, error) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "BEGIN ") {
		block, _ := pem.Decode([]byte(raw))
		if block == nil {
			return nil, errors.New("invalid PEM private key")
		}
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parse PKCS#8 key: %w", err)
		}
		pk, ok := key.(ed25519.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("unexpected key type %T, want Ed25519", key)
		}
		return pk, nil
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("decode base64 private key: %w", err)
	}
	switch len(b) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(b), nil
	default:
		return nil, fmt.Errorf("unexpected Ed25519 key length %d bytes", len(b))
	}
}

func pubkeyCmd() error {
	priv, err := loadPrivateKey()
	if err != nil {
		return err
	}
	pub := priv.Public().(ed25519.PublicKey)
	fmt.Println(base64.StdEncoding.EncodeToString(pub))
	return nil
}

func signCmd(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	version := fs.String("version", "", "release version (with or without v)")
	sumsPath := fs.String("sums", "", "path to SHA256SUMS")
	outPath := fs.String("out", "", "path to output SHA256SUMS.sig (stdout if empty)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	v := strings.TrimPrefix(strings.TrimSpace(*version), "v")
	if v == "" || *sumsPath == "" {
		return errors.New("sign requires -version and -sums")
	}
	priv, err := loadPrivateKey()
	if err != nil {
		return err
	}
	sums, err := os.ReadFile(*sumsPath)
	if err != nil {
		return err
	}
	sig := signSums(priv, v, string(sums))
	if *outPath == "" {
		fmt.Println(sig)
		return nil
	}
	return os.WriteFile(*outPath, []byte(sig+"\n"), 0o644)
}

func signSums(priv ed25519.PrivateKey, version, sums string) string {
	msg := "sparrow release " + strings.TrimPrefix(strings.TrimSpace(version), "v") + "\n" + sums
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(msg)))
}
