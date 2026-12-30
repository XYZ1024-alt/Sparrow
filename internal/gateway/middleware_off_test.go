package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/gwmw"
	"github.com/XYZ1024-alt/Sparrow/internal/middleware"
	"github.com/XYZ1024-alt/Sparrow/internal/plugin"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
)

// echoing is a vendor that keeps what it was sent and says the last
// message back.
type echoing struct {
	mu   sync.Mutex
	sent []string
}

func (e *echoing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	e.mu.Lock()
	e.sent = append(e.sent, string(b))
	e.mu.Unlock()
	var req struct {
		Messages []struct{ Content string } `json:"messages"`
	}
	json.Unmarshal(b, &req)
	said := ""
	if n := len(req.Messages); n > 0 {
		said = req.Messages[n-1].Content
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"id": "x", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": "you said " + said}, "finish_reason": "stop"}}})
}

func (e *echoing) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.sent)
}

func (e *echoing) last() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sent[len(e.sent)-1]
}


// The middleware point's agent middleware with plugins/middleware on and
// off: on, a JS middleware in plugins.json rewrites the request; off, the
// gateway runs none, and the request is routed as the agent sent it.
func TestMiddlewareOnAndOff(t *testing.T) {
	fresh(t)
	v := &echoing{}
	serveOn(t, "pa", "ka", []string{"m"}, v)
	t.Cleanup(plugin.Settle)
	mw := filepath.Join(t.TempDir(), "alias.middleware.js")
	os.WriteFile(mw, []byte(`
export function onRequest(body, ctx) {
  if (body.model === "fast") body.model = "pa/m";
  return body;
}`), 0o644)
	b, _ := json.Marshal(plugin.List{Plugins: []plugin.Entry{{Spec: mw}}})
	os.MkdirAll(settings.Dir(), 0o755)
	os.WriteFile(filepath.Join(settings.Dir(), "plugins.json"), b, 0o644)
	middleware.Reload()
	defer middleware.Reload()
	if middleware.On() != 1 {
		t.Fatalf("middleware on: %d", middleware.On())
	}
	s := New()
	ask := `{"model":"fast","messages":[{"role":"user","content":"hi"}]}`
	if code, body := postAs(t, s, "", ask); code != 200 {
		t.Fatalf("on: %d %s", code, body)
	}
	t.Run("off", func(t *testing.T) {
		withoutMiddleware(t)
		calls := middleware.States()[mw].Calls
		n := v.count()
		if code, body := postAs(t, s, "", ask); code == 200 || v.count() != n {
			t.Fatalf("off: %d %s, the vendor was sent %d", code, body, v.count()-n)
		}
		if got := middleware.States()[mw].Calls; got != calls {
			t.Fatalf("off, the middleware ran: %d calls, was %d", got, calls)
		}
	})
	// off while plugins.json has a middleware on: the gateway asks a
	// refresh, which turns the plugin on for this request (the gateway's is
	// pluginrt.Refresh), not after KeepFresh's next look
	t.Run("off, then a refresh turns it on", func(t *testing.T) {
		withoutMiddleware(t)
		gwmw.ForgetRefreshForTest()
		var remove func()
		stop := gwmw.Refresh(func() { remove = gwmw.Use(middleware.Chain{}) })
		defer stop()
		if code, body := postAs(t, s, "", ask); code != 200 || remove == nil {
			t.Fatalf("refreshed: %d %s", code, body)
		}
		remove()
	})
	if code, body := postAs(t, s, "", ask); code != 200 {
		t.Fatalf("on again: %d %s", code, body)
	}
}
