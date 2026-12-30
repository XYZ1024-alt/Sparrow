package sessions

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/XYZ1024-alt/Sparrow/internal/appdir"
	"github.com/XYZ1024-alt/Sparrow/internal/edit"
	"github.com/XYZ1024-alt/Sparrow/internal/filememo"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
)

// ClaudeMagpie is the agent id for Claude Code launched on magpie's gateway.
const ClaudeMagpie = "claude-sparrow"

const gatewayTitleLines = 16

var (
	gatewayTitles         sync.Map // path -> string
	gatewayIdentityTitles sync.Map // "root\x00firstDay\x00ident" -> string
)

func dirOK(dir string) bool { st, err := os.Stat(dir); return err == nil && st.IsDir() }

func claudeSlug(p string) string {
	var b strings.Builder
	for _, c := range utf16.Encode([]rune(p)) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteByte(byte(c))
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func parsed(path string) *state { return cache[path] }

func savable() map[string]*state { return maps.Clone(cache) }

func idInFile(agent string) bool {
	switch agent {
	case "codex", "pi", "raft", "cindy", "stepcode", "omp", "dsh", "grok", "droid", "zcode":
		return true
	}
	return false
}

func readFor(all []file, want func(*file) bool, _ bool) (pending map[string]bool, done func()) {
	var stale []file
	for i := range all {
		if f := &all[i]; want(f) && !f.cold {
			if s := parsed(f.path); unread(f, s) || unnamed(f, s) {
				stale = append(stale, *f)
			}
		}
	}
	refresh(stale, all)
	return nil, func() {}
}

func listed(s *Session) {
	if s.Resume == "" && !s.ReadOnly {
		s.Resume = resumeFor(s.WSL, s.Agent, s.ID, s.Cwd, s.Path)
	}
	s.Transcript = readable(*s)
}

func GatewayHidden() func(agent, id string, last time.Time) bool {
	return func(string, string, time.Time) bool { return false }
}

func GatewayTitler() func(agent, id string) string {
	root := gatewayDir()
	if _, err := os.Stat(root); err != nil {
		return func(string, string) string { return "" }
	}
	cutoff := gatewayCutoff(settings.Shared(), time.Now())
	var once sync.Once
	var where map[string][]string
	return func(agent, id string) string {
		if agent == "" || id == "" {
			return ""
		}
		once.Do(func() { where = gatewayWhere(root, cutoff) })
		return gatewayTitleIn(root, where[gatewayIdentity(agent, id)], agent, id)
	}
}

func gatewayWhere(root string, cutoff time.Time) map[string][]string {
	gatewayIndexReads.Add(1)
	where := map[string][]string{}
	days, _ := gatewayDays(root, cutoff)
	for i := len(days) - 1; i >= 0; i-- {
		entries, _ := os.ReadDir(filepath.Join(root, days[i]))
		for _, e := range entries {
			if e.IsDir() {
				where[e.Name()] = append(where[e.Name()], days[i])
			}
		}
	}
	return where
}

func gatewayTitleIn(root string, days []string, agent, id string) string {
	if len(days) == 0 {
		return ""
	}
	ident := gatewayIdentity(agent, id)
	idKey := root + "\x00" + days[0] + "\x00" + ident
	if t, ok := gatewayIdentityTitles.Load(idKey); ok {
		return t.(string)
	}
	gatewayMu.Lock()
	defer gatewayMu.Unlock()
	for _, day := range days {
		dir := filepath.Join(root, day, ident)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var names []string
		for _, e := range entries {
			if e.Type().IsRegular() && (strings.HasSuffix(e.Name(), ".json") || e.Name() == "turns.jsonl") {
				names = append(names, e.Name())
			}
		}
		sort.Slice(names, func(i, j int) bool {
			if (names[i] == "turns.jsonl") != (names[j] == "turns.jsonl") {
				return names[j] == "turns.jsonl"
			}
			return names[i] < names[j]
		})
		for _, name := range names {
			path := filepath.Join(dir, name)
			if t, ok := gatewayTitles.Load(path); ok {
				if ts := t.(string); ts != "" {
					gatewayIdentityTitles.Store(idKey, ts)
					return ts
				}
				continue
			}
			t, whole := gatewayFileTitle(path, agent, id)
			if t != "" || whole {
				gatewayTitles.Store(path, t)
			}
			if t != "" {
				gatewayIdentityTitles.Store(idKey, t)
				return t
			}
		}
	}
	return ""
}

func gatewayFileTitle(path, agent, id string) (title string, whole bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", false
	}
	end, err := gatewayCompleteSize(f, info.Size())
	if err != nil {
		return "", false
	}
	scan := bufio.NewScanner(io.LimitReader(f, end))
	scan.Buffer(make([]byte, 64<<10), gatewayTurnMax+1)
	lines := 0
	for scan.Scan() {
		lines++
		var turn GatewayTurn
		if json.Unmarshal(scan.Bytes(), &turn) == nil && turn.Agent == agent && turn.Session == id {
			if t := firstAsked(turn.Input); t != "" {
				return t, true
			}
		}
		if lines >= gatewayTitleLines {
			return "", true
		}
	}
	return "", !strings.HasSuffix(path, ".jsonl")
}

func firstAsked(parts []Part) string {
	for _, p := range parts {
		if p.Role != "user" || p.Kind != "text" {
			continue
		}
		s := strings.TrimSpace(p.Text)
		if typed, _, ok := wbTyped(s); ok && strings.HasPrefix(s, "<") {
			s = typed
		}
		if s == "" || strings.HasPrefix(s, "<") || strings.HasPrefix(s, "# AGENTS.md") || s == "[image]" {
			continue
		}
		if t := untagged(s); t != "" {
			return t
		}
	}
	return ""
}

func sqliteURL(path, q string) string {
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: q}
	if len(u.Path) >= 2 && u.Path[1] == ':' {
		u.Path = "/" + u.Path
	}
	return u.String()
}

func codexHomeOf(path string) string {
	for d := filepath.Dir(path); ; {
		up := filepath.Dir(d)
		if up == d {
			return ""
		}
		if b := filepath.Base(d); b == "sessions" || b == "archived_sessions" {
			return up
		}
		d = up
	}
}

type codexConfig struct {
	Provider   string `toml:"model_provider"`
	Profile    string `toml:"profile"`
	SQLiteHome string `toml:"sqlite_home"`
	Profiles   map[string]struct {
		Provider string `toml:"model_provider"`
	} `toml:"profiles"`
}

func readCodexConfig(home string) codexConfig {
	c, _ := filememo.Read("sessions codex config", filepath.Join(home, "config.toml"), func(b []byte) (codexConfig, error) {
		var c codexConfig
		edit.UnmarshalTOML(edit.TOMLWithout(b, "projects"), &c)
		return c, nil
	})
	return c
}

func codexStateDBs(home string) []string {
	dir := home
	if c := readCodexConfig(home); c.SQLiteHome != "" && home == CodexDir() {
		dir = c.SQLiteHome
	}
	if d := appdir.Getenv("CODEX_SQLITE_HOME"); d != "" && home == CodexDir() {
		dir = d
	}
	out, _ := filepath.Glob(filepath.Join(dir, "state_*.sqlite"))
	return out
}

func firstLine(path string) []byte {
	r, err := openLines(path)
	if err != nil {
		return nil
	}
	defer r.Close()
	line, _ := bufio.NewReaderSize(r, 64<<10).ReadBytes('\n')
	return line
}

func eachLine(path string, fn func([]byte)) error {
	f, err := openLines(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	for {
		b, err := r.ReadBytes('\n')
		if len(b) > 0 {
			fn(b)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

const wholeDepth = 64

type sessionAt struct{ agent, wsl, id string }

func tops(n int, of func(int) (at sessionAt, parent string)) []int {
	out := make([]int, n)
	var at map[sessionAt]int
	for i := range n {
		out[i] = i
		if s, p := of(i); p != "" {
			if at == nil {
				at = map[sessionAt]int{}
			}
			at[sessionAt{s.agent, s.wsl, p}] = -1
		}
	}
	if at == nil {
		return out
	}
	for i := range n {
		k, _ := of(i)
		if _, ok := at[k]; ok {
			at[k] = i
		}
	}
	for i := range n {
		j := i
		for depth := 0; ; depth++ {
			k, p := of(j)
			up := -1
			if p != "" && p != k.id {
				up = at[sessionAt{k.agent, k.wsl, p}]
			}
			if up < 0 {
				out[i] = j
				break
			}
			if depth >= wholeDepth {
				break
			}
			j = up
		}
	}
	return out
}

func orphanSubagents(n int, of func(int) (id, parent string)) []bool {
	var at map[string]int
	for i := range n {
		if _, p := of(i); p != "" {
			if at == nil {
				at = map[string]int{}
			}
			at[p] = -1
		}
	}
	if at == nil {
		return nil
	}
	for i := range n {
		id, _ := of(i)
		if _, ok := at[id]; ok {
			at[id] = i
		}
	}
	gone := make([]bool, n)
	for dropped := true; dropped; {
		dropped = false
		for i := range n {
			_, p := of(i)
			if p == "" || gone[i] {
				continue
			}
			if j := at[p]; j < 0 || gone[j] {
				gone[i], dropped = true, true
			}
		}
	}
	return gone
}

func aliasModels(ms []Model, alias func(string) string) []Model {
	if !slices.ContainsFunc(ms, func(m Model) bool { return alias(m.Model) != m.Model }) {
		return ms
	}
	out := make([]Model, 0, len(ms))
	at := make(map[string]int, len(ms))
	for _, m := range ms {
		name := alias(m.Model)
		i, ok := at[name]
		if !ok {
			at[name] = len(out)
			m.Model = name
			out = append(out, m)
			continue
		}
		o := &out[i]
		o.Tokens.add(m.Tokens)
		o.Cost += m.Cost
		o.Priced = o.Priced && m.Priced
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Input+a.Output != b.Input+b.Output {
			return a.Input+a.Output > b.Input+b.Output
		}
		return a.Model < b.Model
	})
	return out
}

func aliasSession(s *Session, alias func(string) string) {
	if len(s.Models) == 0 {
		return
	}
	n := len(s.Models)
	s.Models = aliasModels(s.Models, alias)
	if len(s.Models) < n {
		s.Unpriced = 0
		for _, m := range s.Models {
			if !m.Priced {
				s.Unpriced++
			}
		}
	}
	s.ModelEffort = aliasEffort(s.ModelEffort, alias)
}

func aliasOwned(st *Stats, alias func(string) string) {
	for i := range st.Days {
		st.Days[i].Usage = aliasUsage(st.Days[i].Usage, alias)
	}
	for i := range st.Sessions {
		s := &st.Sessions[i]
		s.Models = aliasNames(s.Models, alias)
		s.ModelEffort = aliasEffort(s.ModelEffort, alias)
	}
}

func aliasUsage(us []Usage, alias func(string) string) []Usage {
	if !slices.ContainsFunc(us, func(u Usage) bool { return alias(u.Model) != u.Model }) {
		return us
	}
	type key struct{ agent, cwd, model string }
	out := make([]Usage, 0, len(us))
	at := make(map[key]int, len(us))
	for _, u := range us {
		u.Model = alias(u.Model)
		k := key{u.Agent, u.Cwd, u.Model}
		i, ok := at[k]
		if !ok {
			at[k] = len(out)
			out = append(out, u)
			continue
		}
		o := &out[i]
		o.Tokens.add(u.Tokens)
		o.Cost += u.Cost
		o.Priced = o.Priced && u.Priced
	}
	return out
}

func aliasNames(names []string, alias func(string) string) []string {
	if !slices.ContainsFunc(names, func(n string) bool { return alias(n) != n }) {
		return names
	}
	out := make([]string, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		n = alias(n)
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func aliasEffort(es []ModelEffort, alias func(string) string) []ModelEffort {
	if !slices.ContainsFunc(es, func(e ModelEffort) bool { return alias(e.Model) != e.Model }) {
		return es
	}
	type key struct{ model, effort string }
	out := make([]ModelEffort, 0, len(es))
	at := make(map[key]int, len(es))
	for _, e := range es {
		e.Model = alias(e.Model)
		k := key{e.Model, e.Effort}
		i, ok := at[k]
		if !ok {
			at[k] = len(out)
			out = append(out, e)
			continue
		}
		o := &out[i]
		o.Tokens.add(e.Tokens)
		o.Reasoning += e.Reasoning
		o.Cost += e.Cost
		o.Priced = o.Priced && e.Priced
	}
	return out
}

// WSL session scanning removed in the slim build.
func wslFound() []string            { return nil }
func wslDirs() []string             { return nil }
func wslFiles(...string) []file     { return nil }
func wslCallFiles(...string) []file { return nil }
func wslCold(string) bool           { return false }
