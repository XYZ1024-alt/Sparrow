package redact

import (
	"strings"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/lazyre"
)

func TestAllCompile(t *testing.T) {
	if n := lazyre.MustAll(); n == 0 {
		t.Fatal("expected lazyre patterns to register")
	}
}

func TestSecretNameAndHeader(t *testing.T) {
	for _, want := range []string{"api_key", "apiKey", "access_token", "password", "db_pass", "client_secret", "Authorization", "cookie", "key"} {
		if !SecretName(want) {
			t.Errorf("SecretName(%q) = false, want true", want)
		}
	}
	for _, skip := range []string{"max_tokens", "input_tokens", "token_count", "nextPageToken", "continuation_token", "cache_key", "public_key", "model"} {
		if SecretName(skip) {
			t.Errorf("SecretName(%q) = true, want false", skip)
		}
	}
	if !SecretHeader("X-Api-Key") || !SecretHeader("Authorization") || !SecretHeader("Copilot-Session-Token") {
		t.Fatal("expected credential headers to be marked secret")
	}
	if SecretHeader("Idempotency-Key") || SecretHeader("anthropic-ratelimit-tokens-remaining") {
		t.Fatal("expected non-credential headers not to be marked secret")
	}
	if got := ScrubHeader("X-Custom", "Bearer eyJabc1234567890"); got != Scrubbed {
		t.Fatalf("ScrubHeader bearer = %q, want %q", got, Scrubbed)
	}
}

func TestScrubAndScrubJSON(t *testing.T) {
	in := "key=sk-ant-api03-1234567890abcdefghij123456 and redis://user:s3cr3t@10.0.0.1:6379"
	got := Scrub(in)
	if strings.Contains(got, "sk-ant-") || strings.Contains(got, "s3cr3t") {
		t.Fatalf("Scrub leaked secret: %q", got)
	}
	if !strings.Contains(got, "[REDACTED:API_KEY]") || !strings.Contains(got, "[REDACTED:PASSWORD]") {
		t.Fatalf("Scrub output unexpected: %q", got)
	}

	raw := []byte(`{"access_token":"opaque","max_tokens":1024,"img":"data:image/png;base64,iVBORw0KGgo=","text":"Bearer sk-proj-1234567890abcdefghij123456"}`)
	out := string(ScrubJSON(raw))
	if !strings.Contains(out, `"access_token":"[REDACTED]"`) {
		t.Fatalf("secret field not scrubbed: %s", out)
	}
	if !strings.Contains(out, `"img":"data:image/png;base64,iVBORw0KGgo="`) {
		t.Fatalf("data URL altered: %s", out)
	}
	if strings.Contains(out, "sk-proj-") {
		t.Fatalf("embedded API key not scrubbed: %s", out)
	}
	if !strings.Contains(out, `"max_tokens":1024`) {
		t.Fatalf("non-secret field altered: %s", out)
	}

	clean := []byte(`{"model":"gpt-5","max_tokens":100}`)
	if res := ScrubJSON(clean); &res[0] != &clean[0] {
		t.Fatal("ScrubJSON allocated a copy for clean JSON")
	}
}
