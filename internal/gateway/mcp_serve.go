package gateway

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/XYZ1024-alt/Sparrow/internal/access"
)

// Shared Streamable HTTP MCP transport helpers (retained from search_mcp.go/memory_mcp.go/image_mcp.go/browser.go
// for tools_mcp.go, sessions_mcp.go, and hub_mcp.go).

var searchMCPVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

var OwnMCPServers = []struct{ Name, Path string }{
	{"tools", ToolsMCPPath},
}

type mcpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

func mcpServes(w http.ResponseWriter, r *http.Request, what, server string) bool {
	if !local(r) && !sharedWith(r) {
		http.Error(w, what+" is served to another machine only when sparrow is shared on the local network and the request carries a gateway key (Authorization: Bearer <key>)", http.StatusForbidden)
		return false
	}
	if o := r.Header.Get("Origin"); o != "" && !corsAllowed(o) {
		http.Error(w, what+" MCP server answers agents, not web pages", http.StatusForbidden)
		return false
	}
	return mcpKeyServe(w, r, server)
}

var utf8BOM = []byte("\xef\xbb\xbf")

func keyMCPServerRefused(who access.Identity, server string) string {
	return "the gateway key \"" + who.KeyName + "\" may not use the MCP server " + server + ": its owner picks the MCP servers it may use in Gateway → Gateway keys"
}

func keyMCPToolRefused(who access.Identity, server, tool string) string {
	return "the gateway key \"" + who.KeyName + "\" may not use the tool " + tool + " of the MCP server " + server + ": its owner picks the MCP tools it may use in Gateway → Gateway keys"
}

func mcpCallName(params json.RawMessage) string {
	var p struct {
		Name string `json:"name"`
	}
	json.Unmarshal(params, &p)
	return p.Name
}

func mcpKeyServe(w http.ResponseWriter, r *http.Request, server string) bool {
	who := access.Caller(r.Context())
	if ok, _ := who.MCPServer(server); ok {
		return true
	}
	log.Printf("refused %s %s: gateway key %q may not use the MCP server %s", r.Method, r.URL.Path, who.KeyName, server)
	http.Error(w, keyMCPServerRefused(who, server), http.StatusForbidden)
	return false
}

func mcpKeyCall(r *http.Request, server string, m mcpMessage) map[string]any {
	who := access.Caller(r.Context())
	if tool := mcpCallName(m.Params); !who.MCPAllows(server, tool) {
		return map[string]any{"code": -32602, "message": keyMCPToolRefused(who, server, tool)}
	}
	return nil
}

func mcpKeyList(r *http.Request, server string, result any) any {
	who := access.Caller(r.Context())
	if _, every := who.MCPServer(server); every {
		return result
	}
	b, err := json.Marshal(map[string]any{"result": result})
	if err != nil {
		return map[string]any{"tools": []any{}}
	}
	out, changed := keepTools(b, func(tool string) bool { return who.MCPAllows(server, tool) })
	if !changed {
		return result
	}
	var m struct {
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal(out, &m) != nil {
		return map[string]any{"tools": []any{}}
	}
	return m.Result
}

func keepTools(b []byte, keep func(string) bool) ([]byte, bool) {
	return editListedTools(b, func(raw json.RawMessage) (json.RawMessage, bool) {
		var tools []json.RawMessage
		json.Unmarshal(raw, &tools)
		kept := make([]json.RawMessage, 0, len(tools))
		for _, tool := range tools {
			var named struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(tool, &named) == nil && named.Name != "" && keep(named.Name) {
				kept = append(kept, tool)
			}
		}
		if len(kept) == len(tools) && len(tools) > 0 || string(bytes.TrimSpace(raw)) == "[]" {
			return raw, false
		}
		out, _ := json.Marshal(kept)
		return out, true
	})
}

func editListedTools(b []byte, edit func(tools json.RawMessage) (json.RawMessage, bool)) ([]byte, bool) {
	t := bytes.TrimSpace(bytes.TrimPrefix(b, utf8BOM))
	if len(t) > 0 && t[0] == '[' {
		var msgs []json.RawMessage
		if json.Unmarshal(t, &msgs) != nil {
			return b, false
		}
		changed := false
		for i, m := range msgs {
			if m = bytes.TrimSpace(m); len(m) > 0 && m[0] == '[' {
				msgs[i], changed = json.RawMessage("null"), true
			} else if out, ok := editListedTools(m, edit); ok {
				msgs[i], changed = out, true
			}
		}
		if !changed {
			return b, false
		}
		out, err := json.Marshal(msgs)
		if err != nil {
			return []byte("[]"), true
		}
		return out, true
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(t, &m) != nil || len(m["result"]) == 0 {
		return b, false
	}
	var res map[string]json.RawMessage
	if json.Unmarshal(m["result"], &res) != nil {
		return b, false
	}
	raw, ok := res["tools"]
	if !ok {
		return b, false
	}
	if res["tools"], ok = edit(raw); !ok {
		return b, false
	}
	m["result"], _ = json.Marshal(res)
	out, err := json.Marshal(m)
	if err != nil {
		return b, false
	}
	return out, true
}

func serveMCP(w http.ResponseWriter, r *http.Request, what, server string, limit int64, call func(*http.Request, mcpMessage) (any, map[string]any)) {
	if mcpServes(w, r, what, server) {
		answerMCP(w, r, server, limit, call)
	}
}

const (
	mcpBatchMost = 100
	mcpBatchHeld = 64 << 20
)

var errMCPBatchLong = fmt.Errorf("a batch of over %d messages: send them as several", mcpBatchMost)

func mcpBatch(body []byte) ([]mcpMessage, error) {
	d := json.NewDecoder(bytes.NewReader(body))
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	var msgs []mcpMessage
	for d.More() {
		if len(msgs) == mcpBatchMost {
			return nil, errMCPBatchLong
		}
		var m mcpMessage
		if err := d.Decode(&m); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("more after the batch")
	}
	return msgs, nil
}

func answerMCP(w http.ResponseWriter, r *http.Request, server string, limit int64, call func(*http.Request, mcpMessage) (any, map[string]any)) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "POST JSON-RPC messages here (MCP Streamable HTTP)", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readMCPBody(w, r, limit)
	if !ok {
		return
	}
	body = bytes.TrimSpace(body)
	batch := len(body) > 0 && body[0] == '['
	var msgs []mcpMessage
	var err error
	if batch {
		msgs, err = mcpBatch(body)
	} else {
		var m mcpMessage
		err = json.Unmarshal(body, &m)
		msgs = []mcpMessage{m}
	}
	if err == errMCPBatchLong {
		writeJSON(w, http.StatusBadRequest, map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32600, "message": err.Error()}})
		return
	}
	if err != nil || len(msgs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32700, "message": "parse error: the body isn't a JSON-RPC message"}})
		return
	}
	if r.Header.Get("Mcp-Session-Id") == "" && slices.ContainsFunc(msgs, func(m mcpMessage) bool { return m.Method == "initialize" }) {
		w.Header().Set("Mcp-Session-Id", rand.Text())
	}
	var one any
	var out bytes.Buffer
	for i, m := range msgs {
		if len(m.ID) == 0 || bytes.Equal(m.ID, []byte("null")) || m.Method == "" {
			continue
		}
		var result any
		var rpcErr map[string]any
		switch {
		case i > 0 && r.Context().Err() != nil:
			rpcErr = map[string]any{"code": -32000, "message": "not run: the request ended before this call's turn"}
		case out.Len() > mcpBatchHeld:
			rpcErr = map[string]any{"code": -32000, "message": fmt.Sprintf("not run: this batch's answers are over %d MB already: send the call on its own", mcpBatchHeld>>20)}
		case m.Method == "tools/call":
			if rpcErr = mcpKeyCall(r, server, m); rpcErr == nil {
				result, rpcErr = call(r, m)
			}
		case m.Method == "tools/list":
			if result, rpcErr = call(r, m); rpcErr == nil {
				result = mcpKeyList(r, server, result)
			}
		default:
			result, rpcErr = call(r, m)
		}
		reply := map[string]any{"jsonrpc": "2.0", "id": m.ID}
		if rpcErr != nil {
			reply["error"] = rpcErr
		} else {
			reply["result"] = result
		}
		one = untoldIn(r.Context()).rpcSaid(reply)
		if !batch {
			continue
		}
		if out.Len() == 0 {
			out.WriteByte('[')
		} else {
			out.WriteByte(',')
		}
		e := json.NewEncoder(&out)
		e.SetEscapeHTML(false)
		if err := e.Encode(one); err != nil {
			e.Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32603, "message": "the answer couldn't be written: " + err.Error()}})
		}
	}
	if one == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if batch {
		out.WriteString("]\n")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(out.Bytes())
		return
	}
	writeJSON(w, http.StatusOK, one)
}

func mcpVersion(m mcpMessage) string {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	json.Unmarshal(m.Params, &p)
	if slices.Contains(searchMCPVersions, p.ProtocolVersion) {
		return p.ProtocolVersion
	}
	return searchMCPVersions[0]
}

func toolResult(text string, isError bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isError}
}

func readMCPBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	if r.Body == nil {
		return nil, true
	}
	tooLarge := func() ([]byte, bool) {
		w.Header().Set("Connection", "close")
		http.Error(w, "the request body is longer than this server takes", http.StatusRequestEntityTooLarge)
		return nil, false
	}
	if r.ContentLength > limit {
		return tooLarge()
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, false
	}
	if int64(len(body)) > limit {
		return tooLarge()
	}
	return body, true
}

func searchCountArg(raw json.RawMessage) *int {
	if t := bytes.TrimSpace(raw); len(t) == 0 || bytes.Equal(t, []byte("null")) {
		return nil
	}
	var f float64
	if json.Unmarshal(raw, &f) != nil {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		var err error
		if f, err = strconv.ParseFloat(strings.TrimSpace(s), 64); err != nil {
			return nil
		}
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	n := int(max(min(f, 1e6), -1e6))
	return &n
}

type flexCount int

func (c *flexCount) UnmarshalJSON(b []byte) error {
	if n := searchCountArg(b); n != nil {
		*c = flexCount(*n)
	}
	return nil
}

func keyedSession(id, session string) string { return "key:" + id + "/" + session }

func imageMCPBase(r *http.Request) string {
	if u := publicURL(); u != "" {
		return u
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
