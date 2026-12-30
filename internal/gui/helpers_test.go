package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/agentenv"
)

type folderOnly struct{ Windows }

func (folderOnly) OpenFolder(string) error { return nil }

type webTab struct{ folderOnly }

func (webTab) browserTab() {}

type pickFolder struct {
	folderOnly
	dir string
}

func (p pickFolder) ChooseFolder(string) (string, error) { return p.dir, nil }

func sandboxHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("PATH", "")
	for _, v := range agentenv.Vars {
		t.Setenv(v, "")
	}
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(h, "AppData", "Local"))
	webPage.Store(false)
	return h
}

type importWindows struct {
	Windows
	opened string
}

func (w *importWindows) OpenURL(u string) error { w.opened = u; return nil }

type sinkWriter struct {
	h    http.Header
	keep bool
	body bytes.Buffer
	n    int
}

func (w *sinkWriter) Header() http.Header {
	if w.h == nil {
		w.h = http.Header{}
	}
	return w.h
}

func (w *sinkWriter) WriteHeader(int) {}

func (w *sinkWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	if w.keep {
		w.body.Write(p)
	}
	return len(p), nil
}

func chatReply(text, finish string) string {
	b, _ := json.Marshal(map[string]any{"id": "c1", "object": "chat.completion", "model": "m",
		"choices": []map[string]any{{"index": 0, "message": map[string]any{"role": "assistant", "content": text}, "finish_reason": finish}},
		"usage":   map[string]any{"prompt_tokens": 9, "completion_tokens": 3, "total_tokens": 12}})
	return string(b)
}
