package gateway

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/tidwall/gjson"
)

// Pure JSON-body splicing helpers retained from placeholder_note.go and mcp_defaults.go
// for model_system.go, codex_backend.go, codex_tier.go, commandcode_history.go,
// ref_loops.go, and xai_body.go.

func isSystemRole(m gjson.Result) bool { return systemRole(m.Get("role").String()) }

func systemRole(role string) bool { return role == "system" || role == "developer" }

func noteQuoted(s string) []byte { return noteJSON(s) }

func noteJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

func rawString(b json.RawMessage) string {
	var s string
	json.Unmarshal(b, &s)
	return s
}

func at(body []byte, r gjson.Result) bool {
	return r.Index > 0 && r.Index+len(r.Raw) <= len(body) && string(body[r.Index:r.Index+len(r.Raw)]) == r.Raw
}

func spliced(body []byte, r gjson.Result, v []byte) []byte {
	return splice(body, r, v).in(body)
}

func splice(body []byte, r gjson.Result, v []byte) bodySplice {
	if !at(body, r) {
		return bodySplice{}
	}
	return bodySplice{at: r.Index, old: len(r.Raw), now: bytesStr(v)}
}

func appending(body []byte, r gjson.Result, item []byte) bodySplice {
	if !at(body, r) {
		return bodySplice{}
	}
	end := r.Index + len(r.Raw) - 1
	sep := ","
	if firstByte(body[r.Index+1:]) == ']' {
		sep = ""
	}
	return bodySplice{at: end, now: sep + string(item)}
}

func prepending(body []byte, r gjson.Result, item []byte) bodySplice {
	if !at(body, r) {
		return bodySplice{}
	}
	sep := ","
	if firstByte(body[r.Index+1:]) == ']' {
		sep = ""
	}
	return bodySplice{at: r.Index + 1, now: string(item) + sep}
}

func withTopField(body []byte, key string, v []byte) []byte {
	return topField(body, key, v).in(body)
}

func topField(body []byte, key string, v []byte) bodySplice {
	i := bytes.IndexByte(body, '{')
	if i < 0 {
		return bodySplice{}
	}
	sep := ","
	if firstByte(body[i+1:]) == '}' {
		sep = ""
	}
	return bodySplice{at: i + 1, now: string(noteQuoted(key)) + ":" + string(v) + sep}
}

func firstByte(b []byte) byte {
	for _, c := range b {
		switch c {
		case ' ', '\t', '\n', '\r':
		default:
			return c
		}
	}
	return 0
}

func insertAt(body []byte, i int, s string) []byte {
	return bodySplice{at: i, now: s}.in(body)
}

type bodySplice struct {
	at, old int
	now     string
}

func (s bodySplice) in(body []byte) []byte {
	if s.now == "" {
		return body
	}
	out := make([]byte, 0, len(body)-s.old+len(s.now))
	out = append(out, body[:s.at]...)
	out = append(out, s.now...)
	return append(out, body[s.at+s.old:]...)
}

func (s bodySplice) known(body, out []byte) *heldLong {
	was, held := heldLongOf(body)
	if !held || !was.valid || len(out) < validMemoMin {
		return nil
	}
	pos, end := s.at-skipJSONSpace(body, 0), len(s.now)-s.old
	i := slices.IndexFunc(was.members, func(m memberSpan) bool {
		return m.v0 == pos && m.v1 == pos+s.old || m.v0 < pos && pos+s.old < m.v1
	})
	if i < 0 {
		return nil
	}
	m := was.members[i]
	e := longAfter(body, out, shiftMembers(was.members, m.v0, m.v1-m.v0, m.v1-m.v0+end),
		bodyEdit{at: s.at, old: s.old, now: len(s.now)})
	if was.indexed && !e.indexed && out[was.list] == '[' {
		if _, talk, ok := checkTalk(out, was.list); ok {
			e.talkRead = talk
			if e.seen != nil {
				e.seen.past, e.seen.list = talk.past, talk.list
			}
		}
	}
	return e
}
