package gateway

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tidwall/gjson"

	"github.com/XYZ1024-alt/Sparrow/internal/access"
	"github.com/XYZ1024-alt/Sparrow/internal/catalog"
	"github.com/XYZ1024-alt/Sparrow/internal/lazyre"
	"github.com/XYZ1024-alt/Sparrow/internal/proc"
	"github.com/XYZ1024-alt/Sparrow/internal/provider"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
	"github.com/XYZ1024-alt/Sparrow/internal/usage"
)

// Retained internal agent / protocol constants.
const (
	CheckAgent        = "check"
	SearchAgent       = "sparrow-search/1"
	VisionAgent       = "sparrow-vision/1"
	RouterAgent       = "sparrow-router/1"
	DrawAgent         = "sparrow-image/1"
	arkHost           = "ark.cn-beijing.volces.com"
	srvtoolPrefix     = "srvtoolu_"
	budgetUnreadRetry = time.Minute
)

var (
	idPart      = lazyre.New(`^[A-Za-z0-9_-]+$`)
	arkIncludes = map[string]bool{"reasoning.encrypted_content": true}
)

var isArk = func(p provider.Provider) bool {
	for _, base := range []string{p.Base(provider.Chat), p.Base(provider.Responses)} {
		if h := provider.HostOf(base); strings.HasPrefix(h, "ark.") && strings.HasSuffix(h, ".volces.com") {
			return true
		}
	}
	return false
}

func arkMedia(p provider.Provider) bool {
	switch p.MediaAPI {
	case provider.MediaArk:
		return !p.IsRemoteMagpie()
	case provider.MediaOpenAI:
		return false
	}
	return isArk(p)
}

func arkRoot(p provider.Provider) string {
	return cmp.Or(p.MediaBase(), strings.TrimRight(p.Base(provider.Responses), "/"), strings.TrimRight(p.Base(provider.Chat), "/"))
}

func includeTaken(host, v string) bool {
	return host != arkHost || arkIncludes[v]
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func shellWord(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:@=+,", r))
	}) < 0 {
		return s
	}
	return proc.ShellQuote(s)
}

func bareModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	return m
}

func dashScopeSaid(b []byte) string {
	var e struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &e) != nil || e.Code == "" && e.Message == "" {
		return ""
	}
	if e.Code == "" {
		return e.Message
	}
	return e.Message + " (" + e.Code + ")"
}

func fromWSLNet(c net.Conn) bool {
	r, ok := c.RemoteAddr().(*net.TCPAddr)
	l, ok2 := c.LocalAddr().(*net.TCPAddr)
	if !ok || !ok2 {
		return false
	}
	return slices.ContainsFunc(WSLNets(), func(n *net.IPNet) bool { return n.IP.Equal(l.IP) && n.Contains(r.IP) })
}

type cantServe struct{ error }

type chatFailed struct {
	error
	code int
	body []byte
}

func answeredTokens(b []byte) int {
	var a struct {
		Usage struct {
			Output int `json:"output_tokens"`
		} `json:"usage"`
	}
	if json.Unmarshal(b, &a) != nil {
		return 0
	}
	return a.Usage.Output
}

//go:noinline
func keyTurnedAway(r *http.Request, at time.Time, model string, status int, errType, msg string) {
	c := callerOf(r)
	appendUsage(r, usage.Record{Time: at, Agent: c.agent, Via: c.via, Requested: model, Status: status, Rejected: true,
		Error: msg, ErrType: errType, Endpoint: r.URL.Path, Session: sessionOf(r.Header), NativeSession: nativeSessionOf(r.Header)})
}

func textCallRound(ask round) round {
	return func(ctx context.Context, req *Request) (<-chan Event, int, string) {
		names := textCallNames(req.Tools)
		in, status, msg := ask(ctx, req)
		if in == nil || names == nil {
			return in, status, msg
		}
		out := make(chan Event, 16)
		t := &textCallSee{names: names, see: func(ev Event) {
			select {
			case out <- ev:
			case <-ctx.Done():
			}
		}}
		go func() {
			defer close(out)
			defer brokeOn(ctx.Done(), "a reply with calls in its text", out)
			for ev := range in {
				select {
				case <-ctx.Done():
				default:
					t.event(ev)
				}
			}
			t.release()
		}()
		return out, status, msg
	}
}

// Native search citation & tally helpers (retained for anthropic.go, sniff.go, continuation.go).
const citedTextMost = 150

type citer struct {
	hits         []Hit
	line, held   string
	lines, helds growing
}

func (c *citer) on() bool { return len(c.hits) > 0 }

func (c *citer) feed(text string, say func(text string, cites []map[string]any, tail bool)) {
	for {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			c.line = c.lines.add(c.line, "", text)
			return
		}
		line := c.line + text[:i+1]
		c.line, text = "", text[i+1:]
		c.end(line, say)
	}
}

func (c *citer) end(line string, say func(string, []map[string]any, bool)) {
	if strings.TrimSpace(line) == "" {
		c.held = c.helds.add(c.held, "", line)
		return
	}
	line, c.held = c.held+line, ""
	say(line, citesOf(line, c.hits), false)
}

func (c *citer) flush(say func(string, []map[string]any, bool)) {
	line := c.line
	c.line = ""
	if strings.TrimSpace(line) != "" {
		c.end(line, say)
		return
	}
	if rest := c.held + line; rest != "" {
		c.held = ""
		say(rest, nil, true)
	}
}

func citesOf(line string, hits []Hit) []map[string]any {
	type at struct {
		i int
		h Hit
	}
	var found []at
	seen := map[string]bool{}
	for _, h := range hits {
		u := strings.TrimSuffix(h.URL, "/")
		if u == "" || seen[u] {
			continue
		}
		if i := urlIn(line, u); i >= 0 {
			seen[u] = true
			found = append(found, at{i, h})
		}
	}
	if len(found) == 0 {
		return nil
	}
	for i := 1; i < len(found); i++ {
		for j := i; j > 0 && found[j].i < found[j-1].i; j-- {
			found[j], found[j-1] = found[j-1], found[j]
		}
	}
	cites := make([]map[string]any, 0, len(found))
	for _, f := range found {
		cites = append(cites, map[string]any{"type": "web_search_result_location", "url": f.h.URL, "title": f.h.Title,
			"encrypted_index": "", "cited_text": firstRunes(strings.TrimSpace(f.h.Cited), citedTextMost)})
	}
	return cites
}

func urlIn(line, u string) int {
	for from := 0; ; {
		i := strings.Index(line[from:], u)
		if i < 0 {
			return -1
		}
		i += from
		rest := line[i+len(u):]
		if urlEnds(strings.TrimPrefix(rest, "/")) {
			return i
		}
		from = i + 1
	}
}

func firstRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func urlEnds(rest string) bool {
	rest = strings.TrimLeft(rest, ".,;:!?*_")
	return rest == "" || rest[0] >= 0x80 || strings.IndexByte(" \t\r\n)]}>\"'`|", rest[0]) >= 0
}

type searchTally struct {
	said int
}

func (t *searchTally) see(_ provider.Protocol, b []byte) {
	if bodyHas(b, "sparrow_searches") {
		v := gjson.ParseBytes(b)
		for _, u := range []gjson.Result{v.Get("usage"), v.Get("message.usage"), v.Get("response.usage")} {
			t.said = max(t.said, int(u.Get("sparrow_searches").Int()))
		}
	}
}

func (t *searchTally) count() int { return t.said }

// Shared image-download helpers (retained from draw.go for claude_subscription.go).
var (
	ImageStall   = time.Minute
	ImageLongest = 5 * time.Minute
)

const maxImageBytes = 64 << 20

var errImageStalled = errors.New("the download stalled")

func mb(n int) string { return fmt.Sprintf("%.1f MB", float64(n)/(1<<20)) }

// FetchImage downloads the image at url with c: its bytes and sniffed MIME type.
func FetchImage(ctx context.Context, c *http.Client, url string) ([]byte, string, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return nil, "", fmt.Errorf("%q isn't an http(s) URL", url)
	}
	longest := ImageLongest
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	stall := time.AfterFunc(ImageStall, func() { stop(errImageStalled) })
	defer stall.Stop()
	got := 0
	why := func(err error) error {
		if ctx.Err() == nil {
			return err
		}
		switch context.Cause(ctx) {
		case errImageStalled:
			return fmt.Errorf("nothing came for %s, after %s", ImageStall, mb(got))
		case context.DeadlineExceeded:
			return fmt.Errorf("only %s came in %s", mb(got), longest)
		}
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, "", why(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return nil, "", errors.New(res.Status)
	}
	var buf bytes.Buffer
	chunk := make([]byte, 256<<10)
	for {
		stall.Reset(ImageStall)
		n, err := res.Body.Read(chunk)
		buf.Write(chunk[:n])
		if got = buf.Len(); got > maxImageBytes {
			return nil, "", fmt.Errorf("it is over %s", mb(maxImageBytes))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", why(err)
		}
	}
	b := buf.Bytes()
	mt, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if sniffed := http.DetectContentType(b); strings.HasPrefix(sniffed, "image/") || !strings.HasPrefix(mt, "image/") {
		mt = sniffed
	}
	return b, mt, nil
}

// Shared vendor error / host helpers (retained from draw.go).
func vendorMessage(b []byte) string {
	var e struct {
		Error  json.RawMessage `json:"error"`
		Errors struct {
			Message string `json:"message"`
		} `json:"errors"`
		Code json.RawMessage `json:"code"`
		Msg  string          `json:"msg"`
	}
	if json.Unmarshal(b, &e) == nil && e.Errors.Message != "" {
		return e.Errors.Message
	}
	if json.Unmarshal(b, &e) == nil && len(e.Error) == 0 && e.Msg != "" {
		if code := strings.Trim(string(e.Code), `"`); code != "" && code != "0" && code != "null" {
			return e.Msg + " (" + code + ")"
		}
	}
	if json.Unmarshal(b, &e) == nil && len(e.Error) > 0 {
		var m struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &m) == nil && m.Message != "" {
			return m.Message
		}
		var s string
		if json.Unmarshal(e.Error, &s) == nil {
			return s
		}
	}
	if said, ok := provider.WebPage(b); ok {
		return said
	}
	return string(b)
}

func vendorSaid(text string) string {
	if text = strings.TrimSpace(text); text == "" {
		return ""
	}
	if len(text) > 300 {
		text = text[:300] + "…"
	}
	return ": " + text
}

func errorSaid(b []byte) string {
	if said, ok := provider.Unsaid(b); ok {
		return ": " + said
	}
	return vendorSaid(vendorMessage(b))
}

func isOpenRouter(p provider.Provider) bool {
	return provider.HostOf(p.Base(provider.Chat)) == "openrouter.ai"
}

func isGoogle(p provider.Provider) bool {
	return provider.HostOf(p.Base(provider.Chat)) == "generativelanguage.googleapis.com"
}

// HostName returns this machine's hostname.
func HostName() string { return hostName() }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func quoteName(s string) string { return "\"" + s + "\"" }

type agentTurnKey struct{}

func agentTurn(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), agentTurnKey{}, true))
}

func loopbackHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Shared translation / provider helpers (retained from search.go).
type round func(ctx context.Context, req *Request) (<-chan Event, int, string)

func (s *Server) askTranslated(p provider.Provider, to provider.Protocol, model string, in http.Header, reply http.Header) round {
	first := true
	var has replyKept
	return func(ctx context.Context, req *Request) (<-chan Event, int, string) {
		q := *req
		q.Stream = true
		res, actual, err := s.forwardTranslated(ctx, p, to, &q, model, in)
		if err != nil {
			return nil, 502, nameOnce(p, err.Error())
		}
		if res.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
			res.Body.Close()
			if first {
				keepRetry(reply, res.Header, b)
			}
			return nil, res.StatusCode, providerError(p, res.Status, b)
		}
		first = false
		to = actual
		rd, sse := eventStream(res)
		if !sse {
			b, _ := io.ReadAll(io.LimitReader(rd, 1<<20))
			res.Body.Close()
			return nil, 502, p.Name + " " + didNotStream + ": " + provider.APIError(b, "unexpected reply")
		}
		events := make(chan Event, 16)
		every, gap := keepaliveEvery, keepaliveGap
		go func() {
			defer close(events)
			defer res.Body.Close()
			defer brokeOn(ctx.Done(), "a reply's stream", events)
			dec := has.of(decoderFor(p, actual, q.Tools))
			send := func(ev Event) error {
				select {
				case events <- ev:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			var failed error
			told := time.Now()
			var mu sync.Mutex
			heard, stopKeep := keepThroughSilence(every, &mu, func() {
				if failed == nil && time.Since(told) >= every/2 {
					failed = send(Event{Kind: KAlive})
					told = time.Now()
				}
			})
			stopKeep = sync.OnceFunc(stopKeep)
			defer stopKeep()
			err := readSSEAlive(rd, func(_, data string) error {
				mu.Lock()
				defer mu.Unlock()
				heard()
				if err := dec(data, func(ev Event) {
					if failed == nil {
						failed = send(ev)
						told = time.Now()
					}
				}); err != nil {
					return err
				}
				return failed
			}, func() {
				mu.Lock()
				defer mu.Unlock()
				heard()
				if failed == nil && time.Since(told) >= gap {
					failed = send(Event{Kind: KAlive})
					told = time.Now()
				}
			})
			stopKeep()
			if err != nil && failed == nil && ctx.Err() == nil {
				send(Event{Kind: KError, Text: nameOnce(p, err.Error())})
			}
		}()
		return events, 0, ""
	}
}

func googleAccount(p provider.Provider) bool {
	return p.Account != nil && (p.Account.Agent == "gemini" || p.Account.Agent == "antigravity") && !p.IsPlugin()
}

func googlePlugin(p provider.Provider) bool {
	if !p.IsPlugin() || p.Base(provider.CodeAssist) == "" {
		return false
	}
	h := strings.ToLower(provider.HostOf(p.PluginAPI()))
	return h == "googleapis.com" || strings.HasSuffix(h, ".googleapis.com")
}

func freeToolName(tools []Tool, name, sep string) string {
	if !slices.ContainsFunc(tools, func(t Tool) bool { return t.Name == name }) {
		return name
	}
	taken := make(map[string]bool, len(tools))
	for i := range tools {
		taken[tools[i].Name] = true
	}
	for n := 2; ; n++ {
		if free := name + sep + strconv.Itoa(n); !taken[free] {
			return free
		}
	}
}

// Shared message-text & decision helpers (retained from classify.go for rules/prompt/decide/claude_check).
var classifyUnit = time.Second

func classifyTimeout() time.Duration {
	return settings.Ref().ClassifyWait() / time.Second * classifyUnit
}

func classifyAllTimeout() time.Duration {
	return settings.ClassifyTimeoutMost * classifyUnit
}

type classifier func(held access.Identity, model string, intents []string, prev before, effort bool, text string) (verdict, error)

type before struct {
	Intent string
	Effort string
	User   string
	Reply  string
	Task   string
	Tools  string
	Images int
	Thumb  string
	Then   int
	Prompt string
}

type verdict struct {
	Intent string
	Said   string
	Topic  bool
	Effort string
	Score  float64
	Sure   float64
}

type answerError struct{ error }
type waitSpent struct{ error }
type notForAsker struct{ error }
type effortFailed struct{ error }

func (e effortFailed) Unwrap() error { return e.error }

type intentFailed struct{ error }

func (e intentFailed) Unwrap() error { return e.error }

func cutShort(model string, wait time.Duration) error {
	return waitSpent{fmt.Errorf("%s gave no answer in the %s left of the request's classifier wait, the %s its classifiers are given together, spent by the routing group above or a classifier before it",
		model, wait.Round(time.Millisecond), classifyAllTimeout())}
}

func userText(req *Request) string {
	_, text := lastSaid(req, len(req.Messages))
	const head, tail = 3000, 1000
	return cutMiddle(text, head, tail)
}

func lastSaid(req *Request, end int) (int, string) {
	for i := min(end, len(req.Messages)) - 1; i >= 0; i-- {
		if m := req.Messages[i]; m.Role == "user" {
			if text := userSaid(m); text != "" {
				return i, text
			}
		}
	}
	return -1, ""
}

func cutMiddle(text string, head, tail int) string {
	if r := []rune(text); len(r) > head+tail {
		return string(r[:head]) + "\n…\n" + string(r[len(r)-tail:])
	}
	return text
}

func assistantSaid(m Message) string {
	var said []string
	for _, p := range m.Parts {
		if p.Kind == Text {
			if t := strings.TrimSpace(p.Text); t != "" {
				said = append(said, t)
			}
		}
	}
	return strings.Join(said, "\n")
}

func redoKind(intents []string, prev before) string {
	if strings.TrimSpace(prev.Prompt) != "" || prev.Reply == "" ||
		!slices.Contains(intents, provider.IntentHard) || !slices.Contains(intents, provider.IntentEasy) {
		return ""
	}
	return provider.IntentHard
}

func classifierEffortField(model string) string { return "classifier effort\x00" + model }

func classifyEffort(model string) string {
	p, m, ok := provider.Resolve(model)
	if !ok || provider.Reasonless(p.ID, m) {
		return ""
	}
	return "none"
}

// CallFor records which agent/model an internal gateway call was made for.
type CallFor struct {
	Agent        string `json:"agent"`
	Model        string `json:"model"`
	Unknown      bool   `json:"unknown,omitempty"`
	Missing      string `json:"missing,omitempty"`
	MCP          bool   `json:"mcp,omitempty"`
	Instead      string `json:"instead,omitempty"`
	Why          string `json:"why,omitempty"`
	NothingFound bool   `json:"nothingFound,omitempty"`
	NotSearched  bool   `json:"notSearched,omitempty"`
	Picked       bool   `json:"picked,omitempty"`
}

// Native web-search detection helpers (retained from search.go so provider-native search works).
var searchHosts = map[provider.Protocol][]string{
	provider.Responses: {"api.openai.com", "api.x.ai", "api.deepseek.com", "open.bigmodel.cn", "api.z.ai", arkHost},
	provider.Anthropic: {"api.anthropic.com", "api.deepseek.com"},
	provider.Chat:      {"openrouter.ai"},
	provider.Gemini:    {"generativelanguage.googleapis.com"},
}

func oneCallARound(p provider.Provider) bool {
	return p.PluginProvider() == "agy-cli"
}

func saidToSearch(p provider.Provider) bool {
	return p.Searches || provider.PresetSearches(p)
}

func chatPluginSearches(p provider.Provider) bool {
	return p.IsPlugin() && p.Searches && p.Base(provider.Chat) != "" &&
		p.Base(provider.Anthropic) == "" && p.Base(provider.Responses) == "" &&
		p.Base(provider.Gemini) == "" && p.Base(provider.CodeAssist) == ""
}

func searchesItself(p provider.Provider, proto provider.Protocol) bool {
	saidTo := saidToSearch(p) && (proto == provider.Anthropic || proto == provider.Responses) && p.Base(proto) != "" ||
		proto == provider.Chat && chatPluginSearches(p)
	if p.Account != nil {
		return (p.Account.Agent == "codex" || p.Account.Agent == "copilot" || p.ID == "grok" || p.PluginProvider() == "grok") && proto == provider.Responses ||
			p.IsPlugin() && saidTo
	}
	if saidTo {
		return true
	}
	return slices.Contains(searchHosts[proto], provider.HostOf(p.Base(proto)))
}

func searchModel(model string) bool {
	l := strings.ToLower(model)
	return strings.Contains(l, "gemini") && !catalog.DrawsID(l)
}

func codeAssistSearches(p provider.Provider, proto provider.Protocol, model string) bool {
	return proto == provider.CodeAssist && (googleAccount(p) || googlePlugin(p)) && searchModel(model)
}

func geminiKeySearches(p provider.Provider) bool {
	return p.Account == nil && !p.IsPlugin() && !p.IsVertex() && searchesItself(p, provider.Gemini)
}

func searchesModel(p provider.Provider, proto provider.Protocol, model string) bool {
	return searchesItself(p, proto) || provider.PluginSearchTool(p, proto, model)
}

func searchesFor(p provider.Provider, proto provider.Protocol, model string, req *Request) bool {
	if proto == provider.Gemini && geminiKeySearches(p) {
		return searchModel(model) && (len(req.Tools) == 0 || req.ToolChoice == "none")
	}
	if searchesModel(p, proto, model) {
		return true
	}
	return codeAssistSearches(p, proto, model) && (len(req.Tools) == 0 || req.ToolChoice == "none")
}

// Text-only / image refusal tracking (retained from vision.go without the vision fallback model).
var imageRefusedWords = lazyre.New("(?i)unknown variant [`'\"\\\\]*(?:image_url|input_image|image)\\b|image_url is only supported by certain models|no endpoints found that support image|not a multi-?modal model|not an? (?:vlm|vision[- ]language model)\\b|(?:does not|doesn't|do not|don't|cannot|can't|unable to) (?:support|accept|process|handle|take|read) (?:the )?(?:image|images|vision|multi-?modal)|\\b(?:image|images|vision|multi-?modal|image_url|input_image)(?: (?:input|inputs|content|parts?))? (?:is |are )?(?:not supported|unsupported|not enabled|not allowed)|不支持(?:图片|图像|多模态|视觉|识图)")

func imageRefused(status int, body []byte) bool {
	switch status {
	case http.StatusBadRequest, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
	default:
		return false
	}
	return imageRefusedWords.Match(wordsOf(body))
}

func (s *Server) refuseSight(pid, model string) { s.blind.Store(pid+"/"+model, true) }

func (s *Server) sightRefused(pid, model string) bool {
	_, ok := s.blind.Load(pid + "/" + model)
	return ok
}

func (s *Server) blindTo(pid, model string, in *bool) bool {
	if s.sightRefused(pid, model) {
		return true
	}
	if in != nil {
		return !*in
	}
	e, ok := provider.ServedEntryOf(pid + "/" + model)
	return ok && !e.Images
}

// Native retrieval types (retained for vertex_embeddings.go and embeddings_dashscope.go).
type nativeRetrieval interface {
	nativeAt(p provider.Provider, model string) (*vendorAsk, string)
}

type vendorAsk struct {
	url      string
	body     []byte
	ctype    string
	accept   string
	proto    provider.Protocol
	answer   func(ctx context.Context, b []byte) (out []byte, ctype string, in, outTokens int, err error)
	sign     func(http.Header)
	exchange func(ctx context.Context, client *http.Client) ([]byte, int, error)
}

// Key spend-cap helpers (retained for fallback.go).
func orUnread(ws []Weighed) string {
	for _, w := range ws {
		if w.Capped > 0 && w.SpendUnread != "" {
			return ", or has one that can't be checked right now"
		}
	}
	return ""
}

func spendUnreadOnly(ws []Weighed) bool {
	for _, w := range ws {
		if w.Capped > 0 && w.SpendCap > 0 && w.SpendUnread == "" {
			return false
		}
	}
	return true
}

// advisorReply serves Claude Code's advisor tool loop (slimmed from searchReplyWith).
func (s *Server) advisorReply(w http.ResponseWriter, r *http.Request, from provider.Protocol, p provider.Provider, req *Request, usage *Usage, ask round) (int, string) {
	ctx, cancel := context.WithCancel(withAdviseFor(r.Context(), r.Header))
	defer cancel()
	q := *req
	q.Tools = slices.Clone(q.Tools)
	if q.Advisor != "" {
		withAdvisorTool(&q)
	}
	q.Messages = slices.Clone(q.Messages)
	ask = textCallRound(ask)
	first, status, msg := ask(ctx, &q)
	if first == nil {
		return writeError(w, from, status, msg), msg
	}
	events := make(chan Event, 16)
	go func() {
		defer close(events)
		defer brokeOn(ctx.Done(), "an advisor reply", events)
		s.advisorRounds(ctx, &q, first, ask, events)
	}()
	req.toldTo(r, p)
	return relay(w, r, from, p.Name, req, events, usage, cancel, nil, func(string, string, bool) {})
}

func (s *Server) advisorRounds(ctx context.Context, q *Request, in <-chan Event, ask round, out chan<- Event) {
	const maxRounds = 6
	send := func(ev Event) bool {
		select {
		case out <- ev:
			return true
		case <-ctx.Done():
			return false
		}
	}
	var before, this Usage
	started, said := false, false
	advised := 0
	for n := 1; ; n++ {
		var col collector
		mine, theirs, gap := false, false, said
		var stop string
		for ev := range in {
			if ev.Kind == KAlive {
				if !send(ev) {
					return
				}
				continue
			}
			col.add(ev)
			switch ev.Kind {
			case KServerBlock:
				continue
			case KStart:
				this = ev.Usage
				ev.Usage = ev.Usage.after(before, false)
				ev.Usage.restart = started
				if started {
					ev = Event{Kind: KUsage, Usage: ev.Usage}
				}
				started = true
			case KUsage:
				this.add(ev.Usage)
				ev.Usage = ev.Usage.carryUpdate(this, before)
			case KText:
				if gap && ev.Text != "" {
					ev.Text = "\n\n" + strings.TrimLeft(ev.Text, "\n")
					gap = false
				}
				said = said || ev.Text != ""
			case KToolStart:
				mine = q.Advisor != "" && ev.Name == advisorTool
				theirs = theirs || !mine
				if mine {
					continue
				}
			case KToolArgs:
				if mine {
					continue
				}
			case KStop:
				stop = ev.Stop
				continue
			case KError:
				send(ev)
				return
			}
			if !send(ev) {
				return
			}
		}
		res := col.finish()
		var calls []Part
		var at []int
		for i, p := range res.Parts {
			if p.Kind == ToolCall && q.Advisor != "" && p.Name == advisorTool {
				if p.ID == "" {
					res.Parts[i].ID = fmt.Sprintf("call_%s_%d_%d", advisorTool, n, i)
				}
				calls = append(calls, res.Parts[i])
				at = append(at, i)
			}
		}
		if len(calls) == 0 || theirs || n > maxRounds+1 {
			if stop == "" || (len(calls) > 0 && !theirs) {
				stop = "stop"
			}
			send(Event{Kind: KStop, Stop: stop})
			return
		}
		results := make([]Part, len(calls))
		evs := make([]Event, len(calls))
		for i, c := range calls {
			advised++
			results[i], evs[i] = s.adviceRound(ctx, q, res.Parts[:at[i]], c, advised)
		}
		if ctx.Err() != nil {
			return
		}
		for _, ev := range evs {
			if ev.Kind == KAdvice && !send(ev) {
				return
			}
		}
		q.Messages = append(q.Messages, Message{Role: "assistant", Parts: res.Parts}, Message{Role: "user", Parts: results})
		before, this = before.plus(this, false), Usage{}
		var status int
		var msg string
		if in, status, msg = ask(ctx, q); in == nil {
			send(Event{Kind: KError, Text: fmt.Sprintf("%s (%d)", msg, status)})
			return
		}
	}
}
