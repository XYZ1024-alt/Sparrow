package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/tidwall/gjson"

	"github.com/XYZ1024-alt/Sparrow/internal/provider"
)

// turnOff turns models off for the test.
func turnOff(t *testing.T, models ...string) {
	t.Helper()
	if err := provider.SetDisabledModels(models); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = provider.SetDisabledModels(nil) })
}

// A model the user turned off isn't named to the vendor in any field of a
// request beside its own model, by a key held to nothing either: the vendor
// would run it on the user's account. What names none stays.
func TestOffModelIsNamedInNoField(t *testing.T) {
	const (
		chat = "/v1/chat/completions"
		msgs = "/v1/messages"
		resp = "/v1/responses"
	)
	fn := `{"type":"function","function":{"name":"pick","parameters":{"type":"object","properties":{"model":{"type":"string","enum":["evil-word"]}}}}}`
	for _, c := range []struct {
		name, path, fields string
		kept, gone         []string
	}{
		{"models", chat, `"models":["plan-x","evil","m3"]`, []string{`"models":["plan-x","m3"]`}, nil},
		{"models, by magpie's id", chat, `"models":["plan/evil","m3"]`, []string{`"models":["m3"]`}, nil},
		{"models alone", chat, `"models":["evil"],"preset":"mine"`, []string{`"preset":"mine"`}, []string{`"models"`}},
		{"models, another case", chat, `"Models":["evil"]`, nil, nil},
		{"models, escaped", chat, `"model\u0073":["evi\u006c"]`, nil, []string{"model\\u0073"}},
		{"fallbacks", msgs, `"fallbacks":[{"model":"evil"},{"model":"m3","max_tokens":5}]`, []string{`"fallbacks":[{"model":"m3","max_tokens":5}]`}, nil},
		{"litellm", chat, `"fallbacks":[{"m1":["evil"]}],"context_window_fallbacks":[{"m1":["evil"]}]`, nil, nil},
		{"vercel", chat, `"providerOptions":{"gateway":{"order":["azure"],"models":["evil"]}}`, []string{`"providerOptions":{"gateway":{"order":["azure"]}}`}, nil},
		{"extra_body", chat, `"extra_body":{"model":"evil","top_k":3,"models":["evil"]}`, []string{`"extra_body":{"top_k":3}`}, nil},
		{"a field nobody knows", chat, `"router":{"judge-model":"evil","panelModels":["evil","m1"],"on":true}`, []string{`"router":{"panelModels":["m1"],"on":true}`}, nil},
		{"fusion's panel", chat, `"plugins":[{"id":"fusion","analysis_models":["m1","evil"]},{"id":"fusion"}]`, []string{`"plugins":[{"id":"fusion"}]`}, nil},
		{"advisor tool", chat, `"tools":[` + fn + `,{"type":"openrouter:advisor","parameters":{"model":"evil"}}],"tool_choice":{"type":"openrouter:advisor"}`, []string{fn}, []string{"openrouter", "tool_choice"}},
		{"a type twice", chat, `"tools":[{"type":"function","type":"openrouter:advisor","parameters":{"model":"evil"}}],"tool_choice":"required"`, nil, []string{"openrouter", "tool_choice", `"tools"`}},
		{"image tool", resp, `"tools":[{"type":"image_generation","model":"evil","size":"auto"}]`, []string{`"type":"image_generation"`, `"size":"auto"`}, nil},
		{"tools given on the way", resp, `"input":[{"type":"message","role":"user","content":"hi"},{"type":"additional_tools","tools":[{"type":"openrouter:advisor","parameters":{"model":"evil"}}]}]`, nil, []string{"openrouter"}},
		{"tools given on the way, escaped", resp, `"input":[{"type":"message","role":"user","content":"hi"},{"typ\u0065":"additional\u005ftools","tools":[{"type":"openrouter:advisor","parameters":{"model":"evil"}}]}]`, nil, []string{"openrouter"}},
		{"advisor on messages", msgs, `"tools":[{"type":"advisor_20260301","name":"advisor","model":"evil"}]`, nil, []string{"advisor_"}},
		{"advisor on messages, escaped", msgs, `"tools":[{"type":"advi\u0073or_20260301","name":"advisor","Model":"m1","model":"evil"}]`, nil, []string{"or_20260301"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, secrets := heldPlan(t, heldReply)
			turnOff(t, "plan/evil")
			body := `{"model":"plan/m1","max_tokens":10,"messages":[{"role":"user","content":"hi, models"}],` + c.fields + `}`
			if c.path == resp {
				body = `{"model":"plan/m1","store":false,` + c.fields + `}`
				if !strings.Contains(c.fields, `"input"`) {
					body = `{"model":"plan/m1","store":false,"input":"hi",` + c.fields + `}`
				}
			}
			w := askWith(New().Handler(), secrets[2], c.path, "application/json", body)
			if w.Code != 200 || f.calls == 0 {
				t.Fatalf("%d %s, asked %d times", w.Code, w.Body, f.calls)
			}
			if !json.Valid(f.got) || !bytes.Contains(f.got, []byte(`"model":"m1"`)) {
				t.Fatalf("sent %s", f.got)
			}
			left := strings.ReplaceAll(string(f.got), "evil-word", "")
			for _, no := range append([]string{"evi"}, c.gone...) {
				if strings.Contains(left, no) {
					t.Errorf("the vendor was told %s: %s", no, f.got)
				}
			}
			for _, yes := range c.kept {
				if !strings.Contains(string(f.got), yes) {
					t.Errorf("the vendor wasn't sent %s: %s", yes, f.got)
				}
			}
		})
	}
}

// Turning a model off changes nothing of a request that doesn't name it,
// though the request leaves the vendor to choose a model.
func TestOffModelLeavesOtherRequestsAsTheyCame(t *testing.T) {
	const chat, msgs, resp = "/v1/chat/completions", "/v1/messages", "/v1/responses"
	for _, c := range []struct{ name, path, fields string }{
		{"others", chat, `"messages":[{"role":"user","content":"evil"}],"models":["m1", "m3"],"provider":{"order":["a"], "allow_fallbacks":true}`},
		{"a preset", chat, `"messages":[{"role":"user","content":"hi"}],"preset":"p"`},
		{"a panel of the vendor's", chat, `"messages":[{"role":"user","content":"hi"}],"plugins":[{"id":"fusion"}, {"id":"web"}]`},
		{"an advisor of any model", chat, `"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"openrouter:advisor"}, {"type":"openrouter:image_generation"}]`},
		{"the vendor's own fallback", msgs, `"max_tokens":10,"messages":[{"role":"user","content":"hi"}],"fallbacks":[{"max_tokens":5}, "default"]`},
		{"a schema's word", chat, `"messages":[{"role":"user","content":"hi"}],"response_format":{"type":"json_schema","json_schema":{"name":"n","schema":{"type":"object","properties":{"model":{"const":"evil"}}}}}`},
		{"tools given on the way", resp, `"store":false,"input":[{"type":"message","role":"user","content":"hi"}, {"type":"additional_tools","tools":[{"type":"image_generation"}]}]`},
	} {
		t.Run(c.name, func(t *testing.T) {
			var sent [2]string
			for i, off := range [][]string{nil, {"plan/evil"}} {
				f, secrets := heldPlan(t, heldReply)
				turnOff(t, off...)
				w := askWith(New().Handler(), secrets[2], c.path, "application/json", `{"model":"plan/m1",`+c.fields+`}`)
				if w.Code != 200 || f.calls != 1 {
					t.Fatalf("%d %s, asked %d times", w.Code, w.Body, f.calls)
				}
				sent[i] = string(f.got)
			}
			if sent[0] != sent[1] {
				t.Errorf("sent\n%s\nand with a model turned off\n%s", sent[0], sent[1])
			}
		})
	}
}

// The routes beside a chat: a token count, embeddings, a transcription's
// form, images and videos.

// A Claude provider that runs the advisor itself isn't asked for one the
// user turned off, whatever the id the agent names it by.
func TestOffModelIsNoAdvisor(t *testing.T) {
	fresh(t)
	u, url := newBillingUpstream(t)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k", Anthropic: url, Models: []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-fable-5-2"}}); err != nil {
		t.Fatal(err)
	}
	turnOff(t, "relay/claude-opus-5-5")
	_, secrets := newCaller(t, "Free")
	for advisor, sent := range map[string]bool{"relay/claude-opus-5-5": false, "claude-opus-5-5": false, "relay/claude-opus-5-5[1m]": false, "relay/claude-fable-5-2": true} {
		if rec := sendAs(t, New(), secrets[0], advisorTurn("relay/claude-sonnet-5-5", advisor)); rec.Code != 200 {
			t.Fatalf("%s: %d %s", advisor, rec.Code, rec.Body)
		}
		if b := u.last(t); strings.Contains(b, `"advisor_`) != sent {
			t.Errorf("advisor %s: sent upstream %t, want %t: %s", advisor, !sent, sent, b)
		}
	}
}

// A plugin that is sent the agent's request as it came isn't sent a model
// the user turned off, and is sent the rest as it came.
func TestOffModelIsNotSentAsSent(t *testing.T) {
	pid, seen := asSentFake(t, true, "application/json", asSentWhole)
	h := New().Handler()
	n := 0
	ask := func(tools, fallback string) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/messages?beta=true", strings.NewReader(strings.Replace(claudeCodeBody(pid+"/fake-claude", false),
			`"tools":[]`, `"tools":[`+tools+`],"fallbacks":[{"model":"`+fallback+`"}]`, 1)))
		for k, v := range ccAsSentHeaders {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		got := seen()
		if n++; w.Code != 200 || len(got) != n {
			t.Fatalf("%d %s, asked %d times", w.Code, w.Body, len(got))
		}
		return got[n-1].body
	}
	advisor := func(model string) string {
		return `{"type":"advisor_20260301","name":"advisor","model":"` + model + `"}`
	}
	before := ask(advisor("claude-fine"), "claude-fine")
	turnOff(t, pid+"/claude-evil")
	if after := ask(advisor("claude-fine"), "claude-fine"); after != before {
		t.Errorf("sent\n%s\nand with a model turned off\n%s", before, after)
	}
	for _, c := range [][2]string{{advisor("claude-evil"), "claude-fine"}, {advisor("claude-fine") + "," + advisor("claude-evil"), "claude-fine"}, {advisor("claude-fine"), "claude-evil"}} {
		if b := ask(c[0], c[1]); strings.Contains(b, "claude-evil") || !strings.Contains(b, "claude-fine") {
			t.Errorf("%s, falling back to %s: sent %s", c[0], c[1], b)
		}
	}
}

// Nor does an event of a realtime session name one.
func TestOffModelIsNamedInNoRealtimeEvent(t *testing.T) {
	_, _, ts := rtServe(t)
	t.Setenv("SPARROW_ADDR", "")
	t.Setenv("SPARROW_PUBLIC_URL", "")
	turnOff(t, "oa/evil")
	_, secrets := newCaller(t, "Free")
	c, resp, err := rtDial(t, ts, "/v1/realtime?model=oa/gpt-realtime", http.Header{"X-Test-Remote": {"192.168.1.9:5000"}, "Authorization": {"Bearer " + secrets[0]}})
	if err != nil {
		t.Fatalf("%v %v", err, resp)
	}
	for _, e := range []struct{ name, event, want string }{
		{"the session's model", `{"type":"session.update","session":{"model":"evil","voice":"a"}}`, `{"type":"session.update","session":{"voice":"a"}}`},
		{"a transcription", `{"type":"session.update","session":{"input_audio_transcription":{"model":"evil","language":"en"},"voice":"a"}}`, `{"type":"session.update","session":{"voice":"a"}}`},
		{"escaped", `{"type":"session.update","s\u0065ssion":{"mod\u0065l":"\u0065vil"}}`, `{"type":"session.update","s\u0065ssion":{}}`},
		{"others", `{"type":"session.update", "session":{"model":"other","preset":"p","input_audio_transcription":{"model":"listen"}}}`, ""},
		{"what was said", `{"type":"conversation.item.create","item":{"type":"function_call_output","output":"x","model":"evil"}}`, ""},
		{"audio", `{"type":"input_audio_buffer.append","audio":"QUJD"}`, ""},
	} {
		rtSend(t, c, websocket.MessageText, e.event)
		_, b := rtRead(t, c)
		if got, want := gjson.Get(b, "got").Raw, cmpOr(e.want, e.event); got != want {
			t.Errorf("%s: the vendor was sent\n%s\nwant\n%s", e.name, got, want)
		}
	}
	c.Close(websocket.StatusNormalClosure, "")
}
