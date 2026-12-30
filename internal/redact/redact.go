// Package redact scrubs secrets from strings, HTTP headers, and JSON/SSE bodies
// written to logs, error messages, and request archives.
package redact

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/XYZ1024-alt/Sparrow/internal/lazyre"
)

// Scrubbed is what a field or header named for a secret holds once scrubbed.
const Scrubbed = "[REDACTED]"

type secretRule struct {
	kind    string
	re      *lazyre.RE
	markers []string // exact-case substrings required before matching
	fold    []string // lowercase substrings required before matching
	group   int      // submatch index to replace (0 = whole match)
}

var secretRules = []secretRule{
	{kind: "PRIVATE_KEY", re: lazyre.New(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----[\s\S]+?-----END (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`), markers: []string{"PRIVATE KEY"}},
	{kind: "API_KEY", re: lazyre.New(`sk-(?:ant-|proj-|or-|svcacct-|admin-)?[A-Za-z0-9_-]{20,}`), markers: []string{"sk-"}},
	{kind: "API_KEY", re: lazyre.New(`[a-z]{2,4}_sk_[A-Za-z0-9_-]{20,}`), markers: []string{"_sk_"}},
	{kind: "API_KEY", re: lazyre.New(`ark-[A-Za-z0-9][A-Za-z0-9_-]{15,}`), markers: []string{"ark-"}},
	{kind: "API_KEY", re: lazyre.New(`(?:gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{40,}|glpat-[A-Za-z0-9_-]{20,})`), markers: []string{"gh", "github_pat_", "glpat-"}},
	{kind: "API_KEY", re: lazyre.New(`AIza[0-9A-Za-z_-]{35}`), markers: []string{"AIza"}},
	{kind: "API_KEY", re: lazyre.New(`xox[abposr]-[0-9A-Za-z-]{10,}`), markers: []string{"xox"}},
	{kind: "API_KEY", re: lazyre.New(`(?:sk|rk)_live_[0-9A-Za-z]{20,}`), markers: []string{"_live_"}},
	{kind: "API_KEY", re: lazyre.New(`(?:AKIA|ASIA)[0-9A-Z]{16}`), markers: []string{"AKIA", "ASIA"}},
	{kind: "API_KEY", re: lazyre.New(`(?:hf_[A-Za-z0-9]{30,}|gsk_[A-Za-z0-9]{40,}|xai-[A-Za-z0-9]{40,}|npm_[A-Za-z0-9]{36}|pypi-[A-Za-z0-9_-]{50,}|dop_v1_[a-f0-9]{64}|SG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43})`),
		markers: []string{"hf_", "gsk_", "xai-", "npm_", "pypi_", "dop_v1_", "SG."}},
	{kind: "API_KEY", re: lazyre.New(`cf(?:ut|at|k|oat)_[A-Za-z0-9_-]{40,}`), markers: []string{"cfut_", "cfat_", "cfk_", "cfoat_"}},
	{kind: "API_KEY", re: lazyre.New(`v1\.0-[A-Za-z0-9]{16,}-[A-Za-z0-9]{40,}`), markers: []string{"v1.0-"}},
	{kind: "TOKEN", re: lazyre.New(`ya29\.[A-Za-z0-9_.-]{19,}[A-Za-z0-9_-]`), markers: []string{"ya29."}},
	{kind: "TOKEN", re: lazyre.New(`(?:^|[^A-Za-z0-9_:/.-])(1//0[A-Za-z0-9_-]{20,})`), markers: []string{"1//0"}, group: 1},
	{kind: "TOKEN", re: lazyre.New(`ao[ar]A{4}[A-Za-z0-9_-]{40,}(?::[A-Za-z0-9+/=]{20,})?`), markers: []string{"aoaAAAA", "aorAAAA"}},
	{kind: "TOKEN", re: lazyre.New(`eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), markers: []string{"eyJ"}},
	{kind: "TOKEN", re: lazyre.New(`eyJhIjoi[A-Za-z0-9+/_-]{40,}={0,2}`), markers: []string{"eyJhIjoi"}},
	{kind: "PASSWORD", re: lazyre.New(`[A-Za-z][A-Za-z0-9+.-]*://[^\s:@/?#"'<>]*:([^\s/?#"'<>]{3,})@`), markers: []string{"://"}, group: 1},
	{kind: "SECRET", re: lazyre.New(`(?i)x-auth-(?:user-service-)?key["']?[ \t]*[:=][ \t]*["']?([A-Za-z0-9._-]{16,})`), fold: []string{"x-auth-"}, group: 1},
	{kind: "SECRET", re: lazyre.New(`(?im)^[ \t]*(?:[<>][ \t]*)?(?:proxy-)?(?:authorization|cookie)[ \t]*:[ \t]*(\S[^\r\n]{7,})`), fold: []string{"authorization", "cookie"}, group: 1},
	{kind: "SECRET", re: lazyre.New(`(?im)^[ \t]*(?:[<>][ \t]*)?set-cookie2?[ \t]*:[ \t]*[^=;\s]+[ \t]*=[ \t]*"?([^;\s"]{8,})`), fold: []string{"set-cookie"}, group: 1},
	{kind: "SECRET", re: lazyre.New(`(?i)(?:password|passwd|passphrase|api[_-]?key|access[_-]?key|private[_-]?key|priv[_-]?key|client_secret|secret_key|auth_token|access_token|refresh_token)["']?[ \t]*[:=][ \t]*["']?([A-Za-z0-9_\-./+=~!@#%^&*]{8,})`),
		fold: []string{"pass", "key", "secret", "token"}, group: 1},
}

const (
	maskPass       = uint32(1)<<('p'-'a') | 1<<('a'-'a') | 1<<('s'-'a')
	maskSecret     = uint32(1)<<('s'-'a') | 1<<('e'-'a') | 1<<('c'-'a') | 1<<('r'-'a') | 1<<('t'-'a')
	maskToken      = uint32(1)<<('t'-'a') | 1<<('o'-'a') | 1<<('k'-'a') | 1<<('e'-'a') | 1<<('n'-'a')
	maskKey        = uint32(1)<<('k'-'a') | 1<<('e'-'a') | 1<<('y'-'a')
	maskCredential = uint32(1)<<('c'-'a') | 1<<('r'-'a') | 1<<('e'-'a') | 1<<('d'-'a') | 1<<('n'-'a') | 1<<('t'-'a') | 1<<('i'-'a') | 1<<('a'-'a') | 1<<('l'-'a')
	maskAuthori    = uint32(1)<<('a'-'a') | 1<<('u'-'a') | 1<<('t'-'a') | 1<<('h'-'a') | 1<<('o'-'a') | 1<<('r'-'a') | 1<<('i'-'a') | 1<<('n'-'a')
	maskCookie     = uint32(1)<<('c'-'a') | 1<<('o'-'a') | 1<<('k'-'a') | 1<<('i'-'a') | 1<<('e'-'a')
)

var secretNameRe = lazyre.New(`(?i)password|passwd|passphrase|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|priv[_-]?key|credential|authori[sz]ation|cookie|^key$|^pass$|_pass$`)

// SecretName reports whether a field or header called name holds a secret
// (token, key, password, cookie) rather than a token count or pagination cursor.
func SecretName(name string) bool {
	if len(name) < 3 {
		return false
	}
	var stack [128]byte
	var buf []byte
	if len(name) <= len(stack) {
		buf = stack[:len(name)]
	} else {
		buf = make([]byte, len(name))
	}
	var letters uint32
	for i := range len(name) {
		c := name[i]
		if c >= 0x80 {
			n := strings.ToLower(name)
			return secretNameRe.MatchString(n) && !strings.HasSuffix(n, "tokens") && !strings.HasSuffix(n, "token_count") && !cursorTokenField(name)
		}
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c >= 'a' && c <= 'z' {
			letters |= 1 << (c - 'a')
		}
		buf[i] = c
	}
	if letters&maskKey != maskKey &&
		letters&maskPass != maskPass &&
		letters&maskToken != maskToken &&
		letters&maskSecret != maskSecret &&
		letters&maskCookie != maskCookie &&
		letters&maskAuthori != maskAuthori &&
		letters&maskCredential != maskCredential {
		return false
	}
	n := unsafe.String(unsafe.SliceData(buf), len(buf))
	if strings.HasSuffix(n, "tokens") || strings.HasSuffix(n, "token_count") {
		return false
	}
	if letters&maskKey == maskKey && (n == "key" || hasPrefixedKey(n)) {
		return true
	}
	if letters&maskPass == maskPass && (n == "pass" || strings.HasSuffix(n, "_pass") ||
		strings.Contains(n, "password") || strings.Contains(n, "passwd") || strings.Contains(n, "passphrase")) {
		return true
	}
	if letters&maskToken == maskToken && strings.Contains(n, "token") && !cursorTokenField(name) {
		return true
	}
	if letters&maskSecret == maskSecret && strings.Contains(n, "secret") {
		return true
	}
	if letters&maskCookie == maskCookie && strings.Contains(n, "cookie") {
		return true
	}
	if letters&maskAuthori == maskAuthori && (strings.Contains(n, "authorization") || strings.Contains(n, "authorisation")) {
		return true
	}
	if letters&maskCredential == maskCredential && strings.Contains(n, "credential") {
		return true
	}
	return false
}

func hasPrefixedKey(n string) bool {
	for off := 0; off < len(n); {
		k := strings.Index(n[off:], "key")
		if k < 0 {
			return false
		}
		pos := off + k
		p := pos
		if p > 0 && (n[p-1] == '_' || n[p-1] == '-') {
			p--
		}
		pre := n[:p]
		if strings.HasSuffix(pre, "api") || strings.HasSuffix(pre, "access") || strings.HasSuffix(pre, "private") || strings.HasSuffix(pre, "priv") {
			return true
		}
		off = pos + 3
	}
	return false
}

func nameWords(name string) []string {
	var out []string
	var w []byte
	flush := func() {
		if len(w) > 0 {
			out = append(out, string(w))
			w = w[:0]
		}
	}
	for i := range len(name) {
		c := name[i]
		switch {
		case c == '_' || c == '-' || c == '.':
			flush()
		case c >= 'A' && c <= 'Z':
			if i > 0 && name[i-1] >= 'a' && name[i-1] <= 'z' {
				flush()
			}
			w = append(w, c+'a'-'A')
		default:
			w = append(w, c)
		}
	}
	flush()
	return out
}

func cursorTokenField(name string) bool {
	words := nameWords(name)
	if len(words) < 2 || words[len(words)-1] != "token" {
		return false
	}
	switch words[len(words)-2] {
	case "page", "pagination", "next", "prev", "previous", "cursor", "continuation", "sync", "resume":
	default:
		return false
	}
	for _, w := range words[:len(words)-1] {
		switch w {
		case "access", "refresh", "auth", "authentication", "authorization", "authorisation",
			"api", "apikey", "session", "bearer", "secret", "private", "priv",
			"oauth", "jwt", "csrf", "xsrf", "login", "signin", "signing",
			"verify", "verification", "reset", "recovery", "invite",
			"password", "passwd", "pass", "passphrase", "key", "cookie",
			"credential", "credentials", "id":
			return false
		}
		if strings.Contains(w, "secret") || strings.Contains(w, "pass") ||
			strings.Contains(w, "auth") || strings.Contains(w, "cookie") ||
			strings.Contains(w, "cred") || strings.Contains(w, "key") {
			return false
		}
	}
	return true
}

var headerKeyNotSecret = map[string]bool{
	"idempotency": true, "cache": true, "public": true, "sort": true, "partition": true,
}

// SecretHeader reports whether an HTTP header name carries a credential.
func SecretHeader(name string) bool {
	n := strings.ToLower(name)
	words := strings.FieldsFunc(n, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	kept := words[:0:0]
	for i, w := range words {
		switch w {
		case "authorization", "authorisation", "auth", "cookie", "token", "secret", "password", "passwd",
			"pass", "credential", "credentials", "signature", "apikey", "csrf", "xsrf":
			return true
		case "key":
			if i == 0 || !headerKeyNotSecret[words[i-1]] {
				return true
			}
		case "tokens":
			continue
		}
		for _, end := range []string{"token", "secret", "cookie", "apikey", "password"} {
			if strings.HasSuffix(w, end) {
				return true
			}
		}
		kept = append(kept, w)
	}
	return SecretName(strings.Join(kept, "-"))
}

// ScrubHeader scrubs an HTTP header value.
func ScrubHeader(name, value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	if SecretHeader(name) || strings.HasPrefix(v, "bearer ") || strings.HasPrefix(v, "basic ") {
		return Scrubbed
	}
	return Scrub(value)
}

const (
	scrubMemoMin     = 256
	scrubMemoEntries = 1 << 15
	scrubMemoBytes   = 32 << 20
)

type scrubEntry struct {
	same bool
	out  string
}

type memo struct {
	sync.Mutex
	cur, old map[[32]byte]scrubEntry
	bytes    int
}

var scrubMemo memo

func (m *memo) get(k [32]byte, s string) (string, bool) {
	m.Lock()
	defer m.Unlock()
	e, ok := m.cur[k]
	if !ok {
		if e, ok = m.old[k]; ok {
			m.add(k, e)
		}
	}
	if !ok {
		return "", false
	}
	if e.same {
		return s, true
	}
	return e.out, true
}

func (m *memo) put(k [32]byte, s, out string) {
	e := scrubEntry{same: out == s}
	if !e.same {
		e.out = strings.Clone(out)
	}
	m.Lock()
	defer m.Unlock()
	m.add(k, e)
}

func (m *memo) add(k [32]byte, e scrubEntry) {
	if m.cur == nil || len(m.cur) >= scrubMemoEntries || m.bytes+len(e.out) > scrubMemoBytes {
		m.old, m.cur, m.bytes = m.cur, make(map[[32]byte]scrubEntry), 0
	}
	m.bytes += len(e.out) - len(m.cur[k].out)
	m.cur[k] = e
}

// Scrub replaces recognized secrets in s with [REDACTED:KIND].
func Scrub(s string) string {
	if s == "" {
		return s
	}
	if len(s) < scrubMemoMin {
		return scrub(s)
	}
	k := sha256.Sum256(unsafe.Slice(unsafe.StringData(s), len(s)))
	if out, ok := scrubMemo.get(k, s); ok {
		return out
	}
	out := scrub(s)
	scrubMemo.put(k, s, out)
	return out
}

func hasAny(s string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func scrub(s string) string {
	out := s
	var lower string
	lowerReady := false
	for i := range secretRules {
		r := &secretRules[i]
		if len(r.markers) > 0 && !hasAny(out, r.markers) {
			continue
		}
		if len(r.fold) > 0 {
			if !lowerReady {
				lower = strings.ToLower(out)
				lowerReady = true
			}
			if !hasAny(lower, r.fold) {
				continue
			}
		}
		repl := "[REDACTED:" + r.kind + "]"
		var next string
		if r.group == 0 {
			next = r.re.ReplaceAllString(out, repl)
		} else {
			next = replaceGroup(out, r.re, r.group, repl)
		}
		if next != out {
			out = next
			lowerReady = false
		}
	}
	return out
}

func replaceGroup(s string, re *lazyre.RE, group int, repl string) string {
	locs := re.FindAllStringSubmatchIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	changed := false
	for _, loc := range locs {
		if len(loc) <= 2*group+1 || loc[2*group] < 0 {
			continue
		}
		gs, ge := loc[2*group], loc[2*group+1]
		if gs < last || strings.HasPrefix(s[gs:ge], "[REDACTED") {
			continue
		}
		if !changed {
			b.Grow(len(s))
			changed = true
		}
		b.WriteString(s[last:gs])
		b.WriteString(repl)
		last = ge
	}
	if !changed {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}

// ScrubJSON scrubs secrets from a JSON body, an SSE stream of JSON data lines,
// or plain text fallback, leaving base64 data: URLs untouched.
func ScrubJSON(body []byte) []byte {
	if out, ok := scrubJSON(body); ok {
		return out
	}
	lines := strings.SplitAfter(string(body), "\n")
	changed := false
	for i, l := range lines {
		if rest, ok := strings.CutPrefix(l, "data:"); ok {
			trimmed := strings.TrimSpace(rest)
			if out, ok := scrubJSON([]byte(trimmed)); ok && trimmed != "" {
				lines[i] = "data: " + string(out) + l[len(strings.TrimRight(l, "\r\n")):]
				changed = changed || lines[i] != l
				continue
			}
		}
		lines[i] = Scrub(l)
		changed = changed || lines[i] != l
	}
	if !changed {
		return body
	}
	return []byte(strings.Join(lines, ""))
}

func scrubJSON(b []byte) ([]byte, bool) {
	return walkNoPath(b, func(key, s string) string {
		switch {
		case dataURL(s):
			return s
		case key != "" && SecretName(key):
			return Scrubbed
		}
		return Scrub(s)
	})
}

func dataURL(s string) bool {
	const pre = "data:"
	if !strings.HasPrefix(s, pre) {
		return false
	}
	comma := -1
	for i := len(pre); i < len(s); i++ {
		c := s[i]
		if c == ',' {
			comma = i
			break
		}
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("!#$&^_.+-/;=", c) >= 0) {
			return false
		}
	}
	if comma < 0 || !strings.HasSuffix(s[len(pre):comma], ";base64") {
		return false
	}
	for i := comma + 1; i < len(s); i++ {
		c := s[i]
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '+' || c == '/' || c == '=' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

const maxScanDepth = 10000

func walkNoPath(b []byte, fn func(key, s string) string) ([]byte, bool) {
	w := walkerNoPath{in: b, fn: fn}
	i, good := w.value(w.ws(0), "", 0)
	if !good || w.ws(i) != len(b) {
		return b, false
	}
	if w.last == 0 {
		return b, true
	}
	w.out.Write(b[w.last:])
	out := w.out.Bytes()
	if cap(out)-len(out) > len(out)/8 {
		out = bytes.Clone(out)
	}
	return out, true
}

type walkerNoPath struct {
	in   []byte
	out  bytes.Buffer
	last int
	fn   func(key, s string) string
}

func (w *walkerNoPath) ws(i int) int {
	for i < len(w.in) && (w.in[i] == ' ' || w.in[i] == '\t' || w.in[i] == '\n' || w.in[i] == '\r') {
		i++
	}
	return i
}

func (w *walkerNoPath) value(i int, key string, depth int) (int, bool) {
	if i >= len(w.in) || depth > maxScanDepth {
		return i, false
	}
	switch w.in[i] {
	case '{':
		i = w.ws(i + 1)
		if i < len(w.in) && w.in[i] == '}' {
			return i + 1, true
		}
		for {
			if i >= len(w.in) || w.in[i] != '"' {
				return i, false
			}
			end, esc, ok := scanStr(w.in, i)
			if !ok {
				return i, false
			}
			var k string
			if !esc {
				raw := w.in[i+1 : end-1]
				k = unsafe.String(unsafe.SliceData(raw), len(raw))
			} else if k, ok = unquoteJSONString(w.in[i:end]); !ok {
				return i, false
			}
			i = w.ws(end)
			if i >= len(w.in) || w.in[i] != ':' {
				return i, false
			}
			if i, ok = w.value(w.ws(i+1), k, depth+1); !ok {
				return i, false
			}
			i = w.ws(i)
			if i < len(w.in) && w.in[i] == ',' {
				i = w.ws(i + 1)
				continue
			}
			if i < len(w.in) && w.in[i] == '}' {
				return i + 1, true
			}
			return i, false
		}
	case '[':
		i = w.ws(i + 1)
		if i < len(w.in) && w.in[i] == ']' {
			return i + 1, true
		}
		for {
			var ok bool
			if i, ok = w.value(i, key, depth+1); !ok {
				return i, false
			}
			i = w.ws(i)
			if i < len(w.in) && w.in[i] == ',' {
				i = w.ws(i + 1)
				continue
			}
			if i < len(w.in) && w.in[i] == ']' {
				return i + 1, true
			}
			return i, false
		}
	case '"':
		end, esc, ok := scanStr(w.in, i)
		if !ok {
			return i, false
		}
		var s string
		if !esc {
			raw := w.in[i+1 : end-1]
			s = unsafe.String(unsafe.SliceData(raw), len(raw))
		} else if s, ok = unquoteJSONString(w.in[i:end]); !ok {
			return i, false
		}
		if t := w.fn(key, s); t != s {
			if w.out.Cap() == 0 {
				w.out.Grow(len(w.in) + len(w.in)/16 + 64)
			}
			w.out.Write(w.in[w.last:i])
			w.out.WriteByte('"')
			writeJSONEscaped(&w.out, t)
			w.out.WriteByte('"')
			w.last = end
		}
		return end, true
	default:
		j := i
		for j < len(w.in) {
			c := w.in[j]
			if c == ',' || c == ']' || c == '}' || c == ' ' || c == '\t' || c == '\r' || c == '\n' {
				break
			}
			j++
		}
		if j == i {
			return i, false
		}
		return j, true
	}
}

func scanStr(in []byte, i int) (end int, escaped, ok bool) {
	j := i + 1
	for j < len(in) {
		k := bytes.IndexByte(in[j:], '"')
		if k < 0 {
			return 0, false, false
		}
		q := j + k
		bs := 0
		for p := q - 1; p > i && in[p] == '\\'; p-- {
			bs++
		}
		if bs > 0 {
			escaped = true
		}
		if bs%2 == 0 {
			if !escaped {
				escaped = bytes.IndexByte(in[i+1:q], '\\') >= 0
			}
			return q + 1, escaped, true
		}
		j = q + 1
	}
	return 0, false, false
}

func plainTo(s []byte, i int) int {
	for i < len(s) {
		c := s[i]
		if c == '\\' || c == '"' || c < ' ' || c >= utf8.RuneSelf {
			return i
		}
		i++
	}
	return i
}

func hex4(b []byte) rune {
	if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
		return -1
	}
	var r rune
	for _, c := range b[2:6] {
		r <<= 4
		switch {
		case '0' <= c && c <= '9':
			r |= rune(c - '0')
		case 'a' <= c && c <= 'f':
			r |= rune(c - 'a' + 10)
		case 'A' <= c && c <= 'F':
			r |= rune(c - 'A' + 10)
		default:
			return -1
		}
	}
	return r
}

func unquoteJSONString(raw []byte) (string, bool) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", false
	}
	s := raw[1 : len(raw)-1]
	buf := make([]byte, 0, len(s))
	for r := 0; r < len(s); {
		start := r
		r = plainTo(s, r)
		if r > start {
			buf = append(buf, s[start:r]...)
			if r >= len(s) {
				break
			}
		}
		switch c := s[r]; {
		case c == '\\':
			r++
			if r >= len(s) {
				return "", false
			}
			switch s[r] {
			case '"', '\\', '/':
				buf = append(buf, s[r])
				r++
			case 'b':
				buf = append(buf, '\b')
				r++
			case 'f':
				buf = append(buf, '\f')
				r++
			case 'n':
				buf = append(buf, '\n')
				r++
			case 'r':
				buf = append(buf, '\r')
				r++
			case 't':
				buf = append(buf, '\t')
				r++
			case 'u':
				rr := hex4(s[r-1:])
				if rr < 0 {
					return "", false
				}
				r += 5
				if utf16.IsSurrogate(rr) {
					if dec := utf16.DecodeRune(rr, hex4(s[r:])); dec != unicode.ReplacementChar {
						r += 6
						buf = utf8.AppendRune(buf, dec)
						break
					}
					rr = unicode.ReplacementChar
				}
				buf = utf8.AppendRune(buf, rr)
			default:
				return "", false
			}
		case c == '"', c < ' ':
			return "", false
		default:
			rr, size := utf8.DecodeRune(s[r:])
			if rr == utf8.RuneError && size == 1 {
				buf = utf8.AppendRune(buf, unicode.ReplacementChar)
			} else {
				buf = append(buf, s[r:r+size]...)
			}
			r += size
		}
	}
	if len(buf) == 0 {
		return "", true
	}
	return unsafe.String(unsafe.SliceData(buf), len(buf)), true
}

func writeJSONEscaped(b *bytes.Buffer, s string) {
	const hex = "0123456789abcdef"
	start := 0
	sb := unsafe.Slice(unsafe.StringData(s), len(s))
	for i := plainTo(sb, 0); i < len(s); i = plainTo(sb, i) {
		if c := s[i]; c < utf8.RuneSelf {
			b.WriteString(s[start:i])
			switch c {
			case '\\', '"':
				b.WriteByte('\\')
				b.WriteByte(c)
			case '\b':
				b.WriteString(`\b`)
			case '\f':
				b.WriteString(`\f`)
			case '\n':
				b.WriteString(`\n`)
			case '\r':
				b.WriteString(`\r`)
			case '\t':
				b.WriteString(`\t`)
			default:
				b.WriteString(`\u00`)
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&0xF])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteString(s[start:i])
			b.WriteString(`\ufffd`)
			i++
			start = i
			continue
		}
		if r == '\u2028' || r == '\u2029' {
			b.WriteString(s[start:i])
			b.WriteString(`\u202`)
			b.WriteByte(hex[r&0xF])
			i += size
			start = i
			continue
		}
		i += size
	}
	b.WriteString(s[start:])
}
