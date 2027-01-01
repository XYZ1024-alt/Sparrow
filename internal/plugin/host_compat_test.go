package plugin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHostEnvAliasesMagpieVars(t *testing.T) {
	hk := HostKey
	HostKey = func() string { return "local-0123456789abcdef0123456789abcdef0123456789abcdef" }
	t.Cleanup(func() { HostKey = hk })

	env := hostEnv([]string{
		"PATH=/usr/bin",
		"HTTPS_PROXY=http://127.0.0.1:7890",
		"NO_PROXY=localhost,127.0.0.1",
		"MAGPIE_ADDR=127.0.0.1:9999",
		"SPARROW_ADDR=127.0.0.1:3425",
		"MAGPIE_LOCAL_KEY=stale-local",
	})
	for _, want := range []string{
		"SPARROW_ADDR=127.0.0.1:3425",
		"MAGPIE_ADDR=127.0.0.1:3425",
		"SPARROW_KEY=local-0123456789abcdef0123456789abcdef0123456789abcdef",
		"MAGPIE_KEY=local-0123456789abcdef0123456789abcdef0123456789abcdef",
		"SPARROW_LOCAL_KEY=local-0123456789abcdef0123456789abcdef0123456789abcdef",
		"MAGPIE_LOCAL_KEY=local-0123456789abcdef0123456789abcdef0123456789abcdef",
		"SPARROW_HTTPS_PROXY=http://127.0.0.1:7890",
		"MAGPIE_HTTPS_PROXY=http://127.0.0.1:7890",
		"SPARROW_NO_PROXY=localhost,127.0.0.1",
		"MAGPIE_NO_PROXY=localhost,127.0.0.1",
	} {
		if !slices.Contains(env, want) {
			t.Errorf("missing %q in %q", want, env)
		}
	}
	for _, stale := range []string{"MAGPIE_ADDR=127.0.0.1:9999", "MAGPIE_LOCAL_KEY=stale-local"} {
		if slices.Contains(env, stale) {
			t.Errorf("stale %q leaked into hostEnv: %q", stale, env)
		}
	}
}

// Upstream @magpie-community/* plugins (such as opencode-agy-tui-auth) expect
// MAGPIE_EXE/MAGPIE_HELPER_EXE, read x-magpie-* request headers, and signal
// back via X-Magpie-Sign-In / X-Magpie-Shape-Refused.
func TestPluginHostMirrorsMagpieHeadersAndStripsThemUpstream(t *testing.T) {
	sandbox(t)

	var mu sync.Mutex
	var upstreamHeaders http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		upstreamHeaders = r.Header.Clone()
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	dir := filepath.Join(t.TempDir(), "magpie-compat")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"package.json": `{"name": "magpie-compat", "version": "0.0.1", "type": "module", "main": "./index.mjs"}`,
		"index.mjs": `export default async function () {
  return {
    auth: {
      provider: "compatco",
      methods: [{ type: "api", label: "API Key" }],
      async loader() {
        return {
          apiKey: "k",
          baseURL: ` + "`" + upstream.URL + `/v1` + "`" + `,
          async fetch(url, init) {
            const h = new Headers(init?.headers)
            const seen = {
              magpieExe: Boolean(process.env.MAGPIE_EXE),
              sparrowExe: Boolean(process.env.SPARROW_EXE),
              magpieEffort: h.get("x-magpie-effort") ?? "",
              sparrowEffort: h.get("x-sparrow-effort") ?? "",
              magpieSession: h.get("x-magpie-session") ?? "",
              magpieConversation: h.get("x-magpie-conversation") ?? "",
            }
            const up = await fetch(url, { method: init?.method ?? "POST", headers: h, body: init?.body })
            const body = await up.text()
            return new Response(JSON.stringify({ seen, upstream: JSON.parse(body) }), {
              status: 401,
              headers: {
                "content-type": "application/json",
                "X-Magpie-Sign-In": "kept",
                "X-Magpie-Shape-Refused": "1",
              },
            })
          },
        }
      },
    },
  }
}
`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := Add(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Providers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := APIKey(ctx, "compatco", 0, nil, "k1", NewAccount); err != nil {
		t.Fatal(err)
	}

	res, err := Fetch(ctx, FetchRequest{
		Provider: "compatco",
		Model:    "m1",
		NPM:      "@ai-sdk/openai-compatible",
		URL:      upstream.URL + "/v1/chat/completions",
		Method:   "POST",
		Session:  "conv-1",
		Headers: map[string]string{
			"content-type":      "application/json",
			"x-sparrow-effort":  "high",
			"x-sparrow-session": "ses-1",
		},
		Body: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Seen struct {
			MagpieExe          bool   `json:"magpieExe"`
			SparrowExe         bool   `json:"sparrowExe"`
			MagpieEffort       string `json:"magpieEffort"`
			SparrowEffort      string `json:"sparrowEffort"`
			MagpieSession      string `json:"magpieSession"`
			MagpieConversation string `json:"magpieConversation"`
		} `json:"seen"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if !got.Seen.MagpieExe || !got.Seen.SparrowExe {
		t.Fatalf("missing exe env: %+v", got.Seen)
	}
	if got.Seen.MagpieEffort != "high" || got.Seen.SparrowEffort != "high" || got.Seen.MagpieSession != "ses-1" || got.Seen.MagpieConversation != "conv-1" {
		t.Fatalf("unexpected seen headers: %+v", got.Seen)
	}
	if res.Header.Get("X-Sparrow-Sign-In") != "kept" || res.Header.Get("X-Sparrow-Shape-Refused") != "1" {
		t.Fatalf("response headers not normalized: %v", res.Header)
	}
	if res.Header.Get("X-Magpie-Sign-In") != "" || res.Header.Get("X-Magpie-Shape-Refused") != "" {
		t.Fatalf("X-Magpie-* leaked in response headers: %v", res.Header)
	}
	mu.Lock()
	defer mu.Unlock()
	for k := range upstreamHeaders {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "x-sparrow-") || strings.HasPrefix(lk, "x-magpie-") {
			t.Fatalf("internal header %s leaked upstream: %v", k, upstreamHeaders)
		}
	}
}
