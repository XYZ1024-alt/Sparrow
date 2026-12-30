package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sync"

	"slices"
	"github.com/XYZ1024-alt/Sparrow/internal/access"
	"github.com/XYZ1024-alt/Sparrow/internal/catalog"
	"github.com/XYZ1024-alt/Sparrow/internal/plugin"
	"github.com/XYZ1024-alt/Sparrow/internal/provider"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
	"github.com/XYZ1024-alt/Sparrow/internal/testenv"
	"github.com/XYZ1024-alt/Sparrow/internal/uncpath"
	"github.com/XYZ1024-alt/Sparrow/internal/usage"
)

const (
	here      = "127.0.0.1:4000"
	fromHere  = "127.0.0.1:5000"
	fromThere = "192.168.1.9:5000"
	pngA      = "aGVsbG8="
	pngB      = "d29ybGQhIQ=="
	cherryUA  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) CherryStudio/2.1.2 Chrome/146.0.7680.65 Electron/44.2.0 Safari/537.36"
	hubInit   = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n fake")

func itoa(n int) string { return strconv.Itoa(n) }

func skillsGetAt(h http.Handler, path, addr, host string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.RemoteAddr, r.Host = addr, host
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func chatgptBase(t *testing.T, h http.Handler) {
	t.Helper()
	up := httptest.NewServer(h)
	t.Cleanup(up.Close)
	was := provider.CodexBase
	provider.CodexBase = up.URL + "/backend-api/codex"
	t.Cleanup(func() { provider.CodexBase = was })
}

func must(b []byte, _ error) []byte { return b }

func mustFind(t *testing.T, id string) provider.Provider {
	t.Helper()
	p, err := provider.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	return *p
}

func saveFetched(t *testing.T, p provider.Provider) provider.Provider {
	t.Helper()
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	found, err := provider.Find(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := found.Fetch(context.Background()); err != nil {
		t.Fatal(err)
	}
	return *found
}

func asKey(t *testing.T, h http.Handler, secret, method, path, body string) (int, map[string]any, []byte) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if secret != "" {
		r.Header.Set("Authorization", "Bearer "+secret)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var obj map[string]any
	json.Unmarshal(w.Body.Bytes(), &obj)
	return w.Code, obj, w.Body.Bytes()
}

func codexAccount() provider.Provider {
	return provider.Provider{ID: "codex", Account: &provider.Account{Agent: "codex", User: "me@example.com"}}
}

func pngHeader(w, h uint32, depth, colour byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'})
	be := func(v any) { _ = binary.Write(&b, binary.BigEndian, v) }
	var ihdr bytes.Buffer
	_ = binary.Write(&ihdr, binary.BigEndian, w)
	_ = binary.Write(&ihdr, binary.BigEndian, h)
	ihdr.Write([]byte{depth, colour, 0, 0, 0})
	for _, c := range []struct {
		kind string
		body []byte
	}{
		{"IHDR", ihdr.Bytes()},
		{"IDAT", []byte{0x78, 0x9c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01}},
		{"IEND", nil},
	} {
		be(uint32(len(c.body)))
		head := append([]byte(c.kind), c.body...)
		b.Write(head)
		be(crc32.ChecksumIEEE(head))
	}
	return b.Bytes()
}

func grokSignedIn(t *testing.T) {
	t.Helper()
	t.Setenv("FAKE_RESPONSES", "1")
	movedFake(t, "grok", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		to, err := url.Parse(provider.GrokBase + strings.TrimPrefix(r.URL.Path, "/v1"))
		if err == nil && to.Hostname() != "127.0.0.1" {
			err = fmt.Errorf("GrokBase %s isn't the test's: a test never reaches the network", provider.GrokBase)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		to.RawQuery = r.URL.RawQuery
		(&httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL, pr.Out.Host = to, to.Host
		}}).ServeHTTP(w, r)
	}))
	allowPrivate(t, "127.0.0.1")
}

func keysCall(h http.Handler, method, path, from, secret, body string, hdr ...string) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, path, rd)
	r.RemoteAddr = from
	r.Host = "127.0.0.1:3425"
	if !strings.HasPrefix(from, "127.") {
		r.Host = "192.168.1.2:3425"
	}
	if secret != "" {
		r.Header.Set("Authorization", "Bearer "+secret)
	}
	r.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			r.Host = hdr[i+1]
			continue
		}
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func issuedFrom(t *testing.T, w *httptest.ResponseRecorder) access.Issued {
	t.Helper()
	var k access.Issued
	if w.Code != http.StatusCreated || json.Unmarshal(w.Body.Bytes(), &k) != nil || k.Key == "" {
		t.Fatalf("not issued: %d %s", w.Code, w.Body.String())
	}
	return k
}

func limitedUpstream(t *testing.T, delay time.Duration) *atomic.Int64 {
	t.Helper()
	var calls atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(delay)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":300,"completion_tokens":50}}`)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "plan", Name: "Plan", Key: "upstream-secret", Chat: up.URL + "/v1", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	return &calls
}

func setLimit(t *testing.T, id string, l *access.Limit) {
	t.Helper()
	if _, err := access.Update("limit-key", access.Change{Key: id, Limit: l}); err != nil {
		t.Fatal(err)
	}
}

func mcpPostTo(h http.Handler, path, addr, body string, hdr ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.RemoteAddr = addr
	r.Host = "127.0.0.1:3425"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

type mcpReply struct {
	ID     json.RawMessage `json:"id"`
	Result struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct{ Name string }
		Tools           []struct {
			Name        string
			InputSchema struct {
				Required []string
			}
		}
		Content []struct{ Type, Text string }
		IsError bool
	}
	Error *struct {
		Code    int
		Message string
	}
}

func readMCP(t *testing.T, w *httptest.ResponseRecorder) mcpReply {
	t.Helper()
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("%d %s: %s", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	var m mcpReply
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("%v: %s", err, w.Body.String())
	}
	return m
}

func postOK(t *testing.T, s *Server, session, body string) (string, Route) {
	t.Helper()
	code, out := postAs(t, s, session, body)
	if code != 200 {
		t.Fatalf("%d %s", code, out)
	}
	return out, lastRoute(s)
}

func startFakeClaudeBridge(t *testing.T, script string) (*Server, *httptest.Server, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for Claude Code")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("the script makes its MCP calls with curl")
	}
	fresh(t)
	home := os.Getenv("HOME")
	_ = os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"sf@example.com","accountUuid":"u-sf"}}`), 0o600)
	_ = os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"tok-sf","expiresAt":9999999999999}}`), 0o600)
	dir := t.TempDir()
	testenv.Program(t, filepath.Join(dir, "claude"), script)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	runsEndWithTest(t, dir)
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)

	s := New()
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.subscription.abortAll)
	t.Setenv("SPARROW_ADDR", srv.Listener.Addr().String())
	return s, srv, dir
}

func postJSON(t *testing.T, s *Server, path, body string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	s.Handler().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func usageRows(t *testing.T, op string, n int) []usage.Record {
	t.Helper()
	var got []usage.Record
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		got = got[:0]
		for _, r := range usage.Load(time.Time{}) {
			if r.Operation == op {
				got = append(got, r)
			}
		}
		if len(got) >= n {
			break
		}
	}
	return got
}

func unroutedLimits(t *testing.T, show, most time.Duration) {
	t.Helper()
	s, m := unroutedShow, unroutedMost
	unroutedShow, unroutedMost = show, most
	t.Cleanup(func() { unroutedShow, unroutedMost = s, m })
}

func unknownLimit(t *testing.T, d time.Duration) {
	t.Helper()
	was := unroutedUnknown
	unroutedUnknown = d
	t.Cleanup(func() { unroutedUnknown = was })
}

func routesOf(s *Server, model string) []Route {
	var out []Route
	for _, r := range s.Trace(context.Background(), 0, 0).Routes {
		if r.Model == model {
			out = append(out, r)
		}
	}
	return out
}

func secret(t *testing.T, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func allowPrivate(t *testing.T, entries ...string) {
	t.Helper()
	was := settings.Load()
	st := was
	st.FetchPrivate = entries
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { settings.Save(was) })
}

func onWindows(t *testing.T) {
	was := uncpath.GOOS
	uncpath.GOOS = "windows"
	t.Cleanup(func() { uncpath.GOOS = was })
}

func bytesAllocated(f func()) uint64 {
	const runs = 20
	var before, after runtime.MemStats
	f()
	runtime.ReadMemStats(&before)
	for range runs {
		f()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / runs
}

func mostHeld(f func()) uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	before, most := m.HeapAlloc, uint64(0)
	done, seen := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(seen)
		for {
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			most = max(most, m.HeapAlloc)
			select {
			case <-done:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	f()
	close(done)
	<-seen
	return most - min(before, most)
}

func keyHeldToMCP(t *testing.T, name string, mcp ...string) string {
	t.Helper()
	keys, secrets := newCaller(t, name)
	if _, err := access.Update("mcp-key", access.Change{Key: keys[0].ID, MCP: mcp}); err != nil {
		t.Fatal(err)
	}
	return secrets[0]
}

func listedNames(t *testing.T, m mcpReply) []string {
	t.Helper()
	var out []string
	for _, x := range m.Result.Tools {
		out = append(out, x.Name)
	}
	return out
}

func mcpRows(t *testing.T) []usage.Record {
	t.Helper()
	all, _ := loggedRows(t)
	var out []usage.Record
	for _, r := range all {
		if r.Source == usage.SourceMCP {
			out = append(out, r)
		}
	}
	return out
}

func toolAudioChat(model, audio string) string {
	return `{"model":"` + model + `","messages":[` +
		`{"role":"user","content":"听一下录音"},` +
		`{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"record","arguments":"{}"}}]},` +
		`{"role":"tool","tool_call_id":"call_1","content":[{"type":"text","text":"recorded"},{"type":"input_audio","input_audio":{"data":"` + audio + `","format":"wav"}}]}]}`
}

func extractFinalAnthropicUsage(t *testing.T, stream bool, raw string) (startUsageMap, finalUsageMap map[string]any) {
	t.Helper()
	if !stream {
		var msg struct {
			Usage map[string]any `json:"usage"`
		}
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			t.Fatalf("unmarshal whole message: %v\nraw: %s", err, raw)
		}
		return nil, msg.Usage
	}
	for _, line := range strings.Split(raw, "\n") {
		data, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Usage map[string]any `json:"usage"`
			} `json:"message"`
			Usage map[string]any `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			startUsageMap = ev.Message.Usage
		case "message_delta":
			finalUsageMap = ev.Usage
		}
	}
	if finalUsageMap == nil {
		t.Fatalf("missing message_delta usage in stream:\n%s", raw)
	}
	return startUsageMap, finalUsageMap
}

func besideFakePlugin(t *testing.T, id string, chatOnly bool, up http.Handler) string {
	t.Helper()
	bun := testenv.Bun(t)
	fresh(t)
	t.Setenv("SPARROW_BUN", bun)
	t.Setenv("FAKE_ID", id)
	if chatOnly {
		t.Setenv("FAKE_CHAT_ONLY", "1")
		t.Setenv("FAKE_CHAT_SEARCHES", "1")
	} else {
		t.Setenv("FAKE_SEARCHES", "1")
	}
	t.Cleanup(plugin.Settle)
	testenv.FakeVendor(t, up)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	abs, _ := filepath.Abs("../plugin/testdata/fake/index.js")
	if _, err := plugin.Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.Providers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.APIKey(ctx, id, 0, nil, "k1", plugin.NewAccount); err != nil {
		t.Fatal(err)
	}
	return provider.PluginID(id)
}

func dsPresetProvider(nativeFetch bool) provider.Provider {
	return provider.Provider{
		ID:          "ds",
		Preset:      "deepseek",
		Name:        "DeepSeek",
		Key:         "sk-ds-secret-1234",
		KeyName:     "DS Primary",
		Chat:        "http://api.deepseek.com/v1",
		Responses:   "http://api.deepseek.com/v1",
		Anthropic:   "http://api.deepseek.com/anthropic",
		Models:      []string{"deepseek-flash", "deepseek-v4-pro"},
		NativeFetch: nativeFetch,
	}
}


func toolImageUp(t *testing.T, proto provider.Protocol) func() string {
	t.Helper()
	fresh(t)
	var mu sync.Mutex
	var sent string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		sent = string(body)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		if proto == provider.Responses {
			io.WriteString(w, sse(
				`data: {"type":"response.created","response":{"id":"r1"}}`,
				`data: {"type":"response.output_text.delta","delta":"ok"}`,
				`data: {"type":"response.completed","response":{"id":"r1","usage":{"input_tokens":1,"output_tokens":1}}}`))
			return
		}
		io.WriteString(w, sse(
			`data: {"id":"x","choices":[{"index":0,"delta":{"role":"assistant","content":"ok"}}]}`,
			`data: {"id":"x","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			`data: [DONE]`))
	}))
	t.Cleanup(up.Close)
	p := provider.Provider{ID: "probe", Key: "key", Models: []string{"eye"}}
	if proto == provider.Responses {
		p.Responses = up.URL + "/v1"
	} else {
		p.Chat = up.URL + "/v1"
	}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("probe", up.URL+"/v1", []catalog.Model{{ID: "eye", Images: true, ImageInput: new(true)}}); err != nil {
		t.Fatal(err)
	}
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		return sent
	}
}

func noVision(*testing.T) {}

func loggedRows(t *testing.T) ([]usage.Record, string) {
	t.Helper()
	b, err := os.ReadFile(usage.Path())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []usage.Record
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var r usage.Record
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			out = append(out, r)
		}
	}
	return out, string(b)
}

func postToolImages(t *testing.T, path, body string) {
	t.Helper()
	rec := httptest.NewRecorder()
	New().Handler().ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
	}
}

func initInstructions(t *testing.T, body string) string {
	t.Helper()
	var m struct {
		Result struct{ Instructions string }
	}
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return m.Result.Instructions
}

const notCutOffLimit = time.Second

type unroutedReply struct {
	code int
	body string
	err  error
}

func posted(srv *httptest.Server, body io.Reader) chan unroutedReply {
	got := make(chan unroutedReply, 1)
	go func() {
		code, b, err := postWhole(srv, body)
		got <- unroutedReply{code, b, err}
	}()
	return got
}

func postWhole(srv *httptest.Server, body io.Reader) (int, string, error) {
	c := &http.Client{Timeout: 30 * time.Second}
	resp, err := c.Post(srv.URL+"/v1/chat/completions", "application/json", body)
	if err != nil {
		return 0, "", err
	}
	b, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(b), err
}

type keyPageReq struct {
	method, path, from, host string
	header                   map[string]string
}

func (q keyPageReq) do(h http.Handler) *httptest.ResponseRecorder {
	r := httptest.NewRequest(q.method, q.path, nil)
	r.RemoteAddr = q.from
	if q.host != "" {
		r.Host = q.host
	}
	for k, v := range q.header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func parseResponsesFinalAndEvents(t *testing.T, stream bool, raw string) (map[string]any, []map[string]any) {
	t.Helper()
	if !stream {
		var body map[string]any
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("unmarshal responses json: %v\n%s", err, raw)
		}
		return body, nil
	}
	var events []map[string]any
	var final map[string]any
	for _, line := range strings.Split(raw, "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok || strings.TrimSpace(data) == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			t.Fatalf("unmarshal responses sse %q: %v", data, err)
		}
		events = append(events, ev)
		if ev["type"] == "response.completed" {
			final, _ = ev["response"].(map[string]any)
		}
	}
	if final == nil {
		t.Fatalf("no response.completed in stream:\n%s", raw)
	}
	return final, events
}

var factsHeads = map[provider.Protocol][]string{
	provider.Responses: {
		`{"model":"m","instructions":"You are an agent.","input":@,"tools":[{"type":"function","name":"shell","parameters":{"type":"object"}}],"stream":true}`,
		`{"model":"m","input":@}`,
		"{ \"instructions\" : \"<env>\\nWorking directory: /Users/kim/head\\n</env>\" ,\n \"input\" : @ , \"tool_choice\":\"required\",\"tools\":[] }",
		`{"input":@,"Input":[],"model":"m"}`,
		`{"model":"m","input":@,"tools":[{"type":"function","name":"shell"},{"type":"web_search"}],"tool_choice":"auto"}`,
	},
	provider.Chat: {
		`{"model":"m","messages":@,"tools":[{"type":"function","function":{"name":"shell","parameters":{"type":"object"}}}]}`,
		"\n{ \"messages\" : @ ,\"model\":\"m\"}",
		`{"model":"m","messages":[],"messages":@}`,
		`{"model":"m","tool_choice":"required","messages":@}`,
	},
	provider.Anthropic: {
		`{"model":"m","system":[{"type":"text","text":"You are an agent.\nWorking directory: /Users/kim/head\nIs directory a git repo: No"}],"messages":@,"tools":[{"name":"Bash","input_schema":{"type":"object"}}],"max_tokens":32000}`,
		`{"model":"m","messages":@,"max_tokens":10}`,
		`{"tools":[{"type":"advisor_20260301","name":"advisor","model":"x"}],"model":"m","messages":@,"system":"Be brief."}`,
		`{"model":"m","messages":@,"tools":[{"name":"Bash","input_schema":{"type":"object"}}],"tools":[]}`,
	},
}

func join(ms ...string) string { return strings.Join(ms, ",") }

func near(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

func ccUser(text string) string { return `{"role":"user","content":` + quote(text) + `}` }

func ccTool(id string) string {
	return `{"role":"assistant","content":[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"go test ./parser"}}]}`
}

func ccResult(id string, texts ...string) string {
	parts := []string{`{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}`}
	for _, x := range texts {
		parts = append(parts, `{"type":"text","text":`+quote(x)+`}`)
	}
	return `{"role":"user","content":[` + strings.Join(parts, ",") + `]}`
}

func watchedHold(t *testing.T, s *Server) *unroutedHold {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		s.active.mu.Lock()
		var u *unroutedHold
		for _, f := range s.active.m {
			f.mu.Lock()
			if f.unrouted != nil {
				u = f.unrouted
			}
			f.mu.Unlock()
		}
		s.active.mu.Unlock()
		if u != nil {
			t.Cleanup(func() { holdReported(t, u) })
			return u
		}
		if time.Now().After(deadline) {
			t.Fatal("no request was held before routing")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func mostFiredInMasking(t *testing.T, u *unroutedHold, got chan unroutedReply) *unroutedReply {
	t.Helper()
	return firedWhile(t, u, got, func(u *unroutedHold) bool { return u.mdue }, "unroutedMost never fired while masking")
}

func firedWhile(t *testing.T, u *unroutedHold, got chan unroutedReply, fired func(*unroutedHold) bool, never string) *unroutedReply {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		u.wmu.Lock()
		done := fired(u)
		u.wmu.Unlock()
		if done {
			return nil
		}
		select {
		case r := <-got:
			return &r
		case <-time.After(5 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s (held in known waits for %s)", never, u.excusedFor())
		}
	}
}

func holdReported(t *testing.T, u *unroutedHold) {
	t.Helper()
	u.f.mu.Lock()
	ended := u.ended
	u.f.mu.Unlock()
	if !ended {
		return
	}
	select {
	case <-u.saved:
	case <-time.After(30 * time.Second):
		t.Error("a held request's report was never written")
	}
}

type decideFleet struct {
	mu     sync.Mutex
	status map[string]int
	asked  []string
}

func (f *decideFleet) set(key string, code int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status[key] = code
}

func (f *decideFleet) took() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.asked
	f.asked = nil
	return out
}

func (f *decideFleet) serve() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/systemone" {
			http.NotFound(w, r)
			return
		}
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var q struct{ Model string }
		json.NewDecoder(r.Body).Decode(&q)
		f.mu.Lock()
		f.asked = append(f.asked, key)
		code := f.status[key]
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if code != 0 && code != 200 {
			w.WriteHeader(code)
			io.WriteString(w, `{"detail":{"message":"no capacity for `+key+`"}}`)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"model": q.Model, "answers": map[string]any{
			"levels": map[string]any{"type": "noul", "noul": 0},
			"intent": map[string]any{"type": "choice", "choice": "bug", "confidence": 0.9}},
			"usage": map[string]int{"input_tokens": 10, "output_tokens": 2}})
	}))
}

type modelsAsked struct {
	mu    sync.Mutex
	asked []string
	busy  map[string]bool
}

func (v *modelsAsked) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model string `json:"model"`
	}
	b, _ := io.ReadAll(r.Body)
	json.Unmarshal(b, &body)
	v.mu.Lock()
	v.asked = append(v.asked, body.Model)
	v.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if v.busy[body.Model] {
		w.WriteHeader(503)
		io.WriteString(w, `{"error":{"message":"the model is busy"}}`)
		return
	}
	io.WriteString(w, `{"id":"x","model":"`+body.Model+`","choices":[{"index":0,"message":{"role":"assistant","content":"from `+body.Model+`"},"finish_reason":"stop"}],`+
		`"usage":{"prompt_tokens":3000,"completion_tokens":5}}`)
}

func (v *modelsAsked) models() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.asked)
}
