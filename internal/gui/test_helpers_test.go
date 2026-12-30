package gui

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/XYZ1024-alt/Sparrow/internal/provider"
)

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func leastAlloc(prep, measure func()) uint64 {
	least := ^uint64(0)
	for range 5 {
		prep()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		measure()
		runtime.ReadMemStats(&after)
		least = min(least, after.TotalAlloc-before.TotalAlloc)
	}
	return least
}

func skyJWT(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "h." + base64.RawURLEncoding.EncodeToString(b) + ".s"
}

func skyAccounts(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	auth := func(user, plan string) map[string]any {
		return map[string]any{"auth_mode": "chatgpt", "tokens": map[string]any{"account_id": "acct-" + plan, "refresh_token": "r-" + plan,
			"access_token": skyJWT(map[string]any{"exp": time.Now().Add(time.Hour).Unix()}),
			"id_token":     skyJWT(map[string]any{"email": user, "https://api.openai.com/auth": map[string]any{"chatgpt_plan_type": plan}})}}
	}
	saved, _ := json.Marshal([]map[string]any{
		{"agent": "codex", "user": "a@example.com", "on": true, "seen": time.Now(), "plan": "pro", "auth": auth("a@example.com", "pro")},
		{"agent": "codex", "user": "b@example.com", "on": false, "seen": time.Now(), "plan": "plus", "auth": auth("b@example.com", "plus")},
	})
	if err := errors.Join(os.MkdirAll(filepath.Dir(provider.Path()), 0o700), os.WriteFile(filepath.Join(filepath.Dir(provider.Path()), "logins.json"), saved, 0o600),
		provider.SetAccountName("codex", "a@example.com", "Work")); err != nil {
		t.Fatal(err)
	}
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)
}
