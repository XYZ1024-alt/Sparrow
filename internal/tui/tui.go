// Package tui is magpie in the terminal: pages for providers (pages.go),
// routing groups (routing.go), and usage (pages.go), 1–3 to go between them.
package tui

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/XYZ1024-alt/Sparrow/internal/catalog"
	"github.com/XYZ1024-alt/Sparrow/internal/gateway"
	"github.com/XYZ1024-alt/Sparrow/internal/provider"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
	"github.com/XYZ1024-alt/Sparrow/internal/termsafe"
	"github.com/XYZ1024-alt/Sparrow/internal/uilang"
	"github.com/XYZ1024-alt/Sparrow/internal/usage"
)

// ---- styling ---------------------------------------------------------------

var (
	cAccent = lipgloss.AdaptiveColor{Light: "#4F46E5", Dark: "#A5B4FC"}
	cText   = lipgloss.AdaptiveColor{Light: "#1F2328", Dark: "#E6E6E6"}
	cMuted  = lipgloss.AdaptiveColor{Light: "#8B8F98", Dark: "#7C8290"}
	cFaint  = lipgloss.AdaptiveColor{Light: "#C4C7CE", Dark: "#4A4F5A"}
	cOK     = lipgloss.AdaptiveColor{Light: "#0F9D58", Dark: "#7EE2A8"}
	cBad    = lipgloss.AdaptiveColor{Light: "#D93025", Dark: "#FF8A80"}
	cPill   = lipgloss.AdaptiveColor{Light: "#EEF0FF", Dark: "#2C2E4A"}

	sTitle  = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	sCrumb  = lipgloss.NewStyle().Foreground(cMuted)
	sText   = lipgloss.NewStyle().Foreground(cText)
	sMuted  = lipgloss.NewStyle().Foreground(cMuted)
	sFaint  = lipgloss.NewStyle().Foreground(cFaint)
	sName   = lipgloss.NewStyle().Bold(true).Foreground(cText)
	sNameOn = lipgloss.NewStyle().Bold(true).Foreground(cAccent)
	sPill   = lipgloss.NewStyle().Foreground(cAccent).Background(cPill).Padding(0, 1)
	sValue  = lipgloss.NewStyle().Foreground(cText).Padding(0, 1)
	sOK     = lipgloss.NewStyle().Foreground(cOK)
	sBad    = lipgloss.NewStyle().Foreground(cBad)
	sKey    = lipgloss.NewStyle().Foreground(cText)
	sCursor = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
)

const pad = "  "

// ---- model -----------------------------------------------------------------

type mode int

const (
	modeList mode = iota
	modePick
	modeAsk
	modeGroup
)

type option struct {
	Value string
	Note  string
}

type picker struct {
	crumbs []string
	input  textinput.Model
	items  []option
	// relist, on a picker of models, lists them again when an account's
	// list or the models.dev catalog arrives while it is open
	relist func() []option
	match  []int
	cursor int
	custom bool
	onPick func(string) tea.Cmd
	onDel  func(string) tea.Cmd
	// toggle, when set, is what enter does instead of onPick: it changes
	// the item and the list stays open, with its items anew.
	toggle func(string) (items []option, done string, ok bool)
	// read, on a list to read: enter only goes back, and isn't offered
	read bool
	// refetch, on a provider's models, asks its vendor for the list again
	// (ctrl+r): a free model list changes often (#2113)
	refetch func() tea.Cmd
	empty   string
}

type model struct {
	mode    mode
	pk      picker
	flash   string
	flashOK bool
	w, h    int
	syncing bool

	page     page
	back     mode // where esc goes from a picker or a line to type
	ask      ask
	confirm  string // what a second d removes
	provs    []provider.Provider
	provsErr error // providers.json can't be read: said, not "none yet"
	prow     int
	bal      map[string]string
	asked    bool // balances were asked for
	groups   []provider.Group
	provOff  map[string]bool // providers switched off, read with the groups
	grow     int
	shown    int    // groups from here on were removed: listed last, to bring back
	gid      string // the group open
	gsel     int    // its member or rule picked: the members, then the rules
	period   usage.Period
	sum      usage.Summary
	direct   usage.Summary                // the agents' own calls, read from their session files
	unread   *usage.LogFault              // why the usage log couldn't be read for the two, nil when it could
	quotas   []provider.SubscriptionQuota // nil while the vendors are asked
	qasked   bool                         // quotas were asked for
	qaskedAt time.Time                    // when they were last asked for (an asked read)
	qgen     int                          // the quotas load the page waits for
	qtries   int                          // that load's asks again while a read was under way
	qsentAt  time.Time                    // when the last load went out, asked or not
	qleft    bool                         // windows read as what is left, not what is used
}

type flashMsg struct {
	text string
	ok   bool
}

type syncedMsg struct{ err error }

// Run starts magpie in the terminal. ready is called once the model is
// made: making it asks agents' CLIs (claude auth status, up to seconds),
// and a signal then is the caller's to handle, as bubbletea starts
// listening only as the program runs.
func Run(ready func()) error {
	lang = speak(uilang.Pick(settings.Load().Lang, uilang.System))
	m := newModel()
	if ready != nil {
		ready()
	}
	ctx, stop := context.WithCancel(context.Background())
	// a reading made here while another magpie serves is told to that
	// one, where its rests are (gateway.ToldPath)
	gateway.TellOwner()
	wait := serveGateway(ctx)
	halt := func() { stop(); wait() }
	serving.Store(&halt)
	defer serving.Store(nil)
	p := tea.NewProgram(m, tea.WithAltScreen())
	stopLooking := lookForQuotas(p)
	_, err := p.Run()
	stopLooking()
	served := gw.here.Load()
	stop()
	wait()
	if served {
		fmt.Fprintln(os.Stderr, keepGateway(false))
	}
	return err
}

func newModel() model {
	s := settings.Load()
	m := model{page: pageProviders, asked: true, period: usage.Week, qleft: s.QuotaLeft}
	// no model catalog yet: Init syncs it. Set here, as Init's receiver is
	// a copy the program never sees.
	m.syncing = catalog.Source() == ""
	m.reload()
	return m
}

func (m *model) reload() {
	switch m.page {
	case pageProviders:
		m.reloadProviders()
	case pageGroups:
		m.reloadGroups()
		if _, ok := m.group(); !ok && m.mode == modeGroup {
			m.mode = modeList
		}
		if g, ok := m.group(); ok {
			m.gsel = clamp(m.gsel, len(g.Members)+len(g.Rules))
		}
	case pageUsage:
		m.reloadUsage()
	}
}

// goTo shows a page, as it is now.
func (m *model) goTo(p page) tea.Cmd {
	m.page, m.mode, m.confirm = p, modeList, ""
	m.reload()
	if p == pageProviders && !m.asked {
		m.asked = true
		return balancesCmd(m.provs)
	}
	if p == pageUsage {
		// opened: an asked read, or what is kept within quotasOpenGap of
		// the last ask (going to another page and back)
		return m.loadQuotas(!m.qasked || time.Since(m.qaskedAt) >= quotasOpenGap)
	}
	return nil
}

func (m model) Init() tea.Cmd {
	// a signed-in account's list exists only at its vendor: asked for at
	// start, as the app does, or Cursor offered its fallback Auto alone
	// until m on the Providers page asked for it (#1789)
	cmds := []tea.Cmd{fetchModelsCmd}
	if m.syncing {
		cmds = append(cmds, syncCmd)
	}
	// opened on the Providers page: its balances asked for, as going to
	// it does (newModel marked them asked)
	if m.page == pageProviders {
		cmds = append(cmds, balancesCmd(m.provs))
	}
	if len(cmds) == 1 {
		return cmds[0]
	}
	return tea.Batch(cmds...)
}

// modelsMsg says FetchNew is done; missing, that an account is left
// without its list.
type modelsMsg struct{ missing bool }

func fetchModelsCmd() tea.Msg {
	return modelsMsg{missing: provider.FetchNewAtStart(20 * time.Second)}
}

// modelsRetry is how long the terminal waits to ask again for a list it
// couldn't get (the network not up yet at start, a vendor slow to answer),
// while it stays open: the app asks again each time its page is read.
var modelsRetry = time.Minute

// modelsChanged shows the models as they are now: the page, and a picker
// of models open meanwhile, its filter and the model on its cursor kept.
func (m *model) modelsChanged() {
	m.reload()
	if m.mode != modePick || m.pk.relist == nil {
		return
	}
	on, _ := m.pk.choice()
	m.pk.items = m.pk.relist()
	m.pk.refilter()
	for i, j := range m.pk.match {
		if m.pk.items[j].Value == on {
			m.pk.cursor = i
			break
		}
	}
}

func syncCmd() tea.Msg {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return syncedMsg{err: catalog.Sync(ctx)}
}

// ---- update ----------------------------------------------------------------

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case flashMsg:
		m.flash, m.flashOK = msg.text, msg.ok
		// and a picker of models open shows what was done to them (a list
		// fetched again from it)
		m.modelsChanged()
		return m, nil
	case balanceMsg:
		m.bal = msg
		if m.flash == tr("asking the vendors for balances…") {
			m.flash = ""
		}
		return m, nil
	case quotaMsg:
		return m, m.gotQuotas(msg)
	case quotaTickMsg:
		return m, m.quotasDue()
	case cardActionMsg:
		m.flash, m.flashOK = msg.text, msg.ok
		// the card shows what the action did: read again (the plugin's
		// card was, after it ran)
		if m.page == pageUsage {
			return m, m.loadQuotas(false)
		}
		return m, nil
	case checkinMsg:
		m.flash, m.flashOK = msg.text, msg.ok
		// the accounts' lines say today's check-in now, with nothing asked
		if m.quotas != nil {
			m.quotas = provider.WithCheckins(m.quotas)
		}
		return m, nil
	case askMsg:
		m.openAsk(msg.a)
		return m, nil
	case pickMsg:
		m.openMemberPicker(msg)
		return m, nil
	case renamedMsg:
		if m.gid == msg.from {
			m.gid = msg.to
		}
		m.flash, m.flashOK = trf("group/%s is group/%s now", msg.from, msg.to), true
		m.reload()
		return m, nil
	case modelsMsg:
		m.modelsChanged()
		if msg.missing {
			return m, tea.Tick(modelsRetry, func(time.Time) tea.Msg { return fetchModelsCmd() })
		}
		return m, nil
	case syncedMsg:
		m.syncing = false
		m.modelsChanged()
		if msg.err != nil {
			m.flash, m.flashOK = trf("catalog sync failed: %s", msg.err.Error()), false
		} else {
			m.flash, m.flashOK = tr("model catalog synced from models.dev"), true
		}
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		switch m.mode {
		case modeList:
			if p, ok := m.pageKey(msg.String()); ok {
				m.flash = ""
				return m, m.goTo(p)
			}
			if s := msg.String(); s == "q" || s == "esc" {
				return m, tea.Quit
			}
			if msg.String() == "r" {
				m.reload()
				m.flash, m.flashOK = tr("reloaded"), true
				if m.page == pageUsage {
					m.quotas = nil
					// every account read again, a saved Claude
					// account's /usage run too, as the app's
					// Refresh does (#5380)
					provider.AskEveryClaudeUsage()
					return m, m.loadQuotas(true)
				}
				return m, nil
			}
			if msg.String() == "S" && !m.syncing {
				m.syncing = true
				return m, syncCmd
			}
			switch m.page {
			case pageProviders:
				m.flash = ""
				return m.updateProviders(msg)
			case pageGroups:
				m.flash = ""
				return m.updateGroups(msg)
			case pageUsage:
				return m.updateUsage(msg)
			}
		case modeAsk:
			return m.updateAsk(msg)
		case modeGroup:
			m.flash = ""
			return m.updateGroup(msg)
		case modePick:
			return m.updatePicker(msg)
		}
	}
	return m, nil
}

// pages are the pages shown, in order.
func (m model) pages() []page {
	ps := make([]page, len(pageNames))
	for i := range pageNames {
		ps[i] = page(i)
	}
	return ps
}

// pagesKeys is the keys that go to the pages, for the hints: "1–6".
func (m model) pagesKeys() string { return fmt.Sprintf("1–%d", len(m.pages())) }

// pageKey is the page a key goes to: its number among the pages shown, or
// ] and [ for the next and the one before.
func (m model) pageKey(k string) (page, bool) {
	ps := m.pages()
	n := len(ps)
	at := max(0, slices.Index(ps, m.page))
	switch {
	case len(k) == 1 && k[0] >= '1' && int(k[0]-'1') < n:
		return ps[k[0]-'1'], true
	case k == "]":
		return ps[(at+1)%n], true
	case k == "[":
		return ps[(at+n-1)%n], true
	}
	return 0, false
}

func (m model) updatePicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = m.back
		m.reload()
		return m, nil
	case "down", "ctrl+n":
		if len(m.pk.match) > 0 {
			m.pk.cursor = (m.pk.cursor + 1) % len(m.pk.match)
		}
		return m, nil
	case "up", "ctrl+p":
		if len(m.pk.match) > 0 {
			m.pk.cursor = (m.pk.cursor + len(m.pk.match) - 1) % len(m.pk.match)
		}
		return m, nil
	case "ctrl+r":
		if m.pk.refetch != nil {
			m.flash, m.flashOK = tr("asking for the models again…"), true
			return m, m.pk.refetch()
		}
		return m, nil
	case "enter":
		v, ok := m.pk.choice()
		if !ok {
			return m, nil
		}
		if m.pk.toggle != nil {
			items, done, ok := m.pk.toggle(v)
			m.flash, m.flashOK = done, ok
			if ok {
				cur := m.pk.cursor
				m.pk.items = items
				m.pk.refilter()
				m.pk.cursor = clamp(cur, len(m.pk.match))
			}
			return m, nil
		}
		m.mode = m.back
		return m, m.pk.onPick(v)
	}
	var cmd tea.Cmd
	m.pk.input, cmd = m.pk.input.Update(msg)
	m.pk.refilter()
	return m, cmd
}

// ---- picker logic ----------------------------------------------------------

func newInput(placeholder string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.Prompt = ""
	ti.PlaceholderStyle = sFaint
	ti.TextStyle = sText
	ti.Cursor.Style = sCursor
	ti.CharLimit = 200
	ti.Focus()
	return ti
}

type scored struct {
	idx, score int
}

func (p *picker) refilter() {
	q := strings.ToLower(strings.TrimSpace(p.input.Value()))
	p.match = p.match[:0]
	if q == "" {
		for i := range p.items {
			p.match = append(p.match, i)
		}
		p.cursor = clamp(p.cursor, len(p.match))
		return
	}
	var hits []scored
	for i, it := range p.items {
		if s, ok := score(strings.ToLower(it.Value), strings.ToLower(it.Note), q); ok {
			hits = append(hits, scored{i, s})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].score < hits[b].score })
	for _, h := range hits {
		p.match = append(p.match, h.idx)
	}
	p.cursor = 0
}

// score ranks prefix < substring < subsequence < note match; lower is better.
// A query of several words matches when each word does, in the value or
// the note: "mistral glm" finds magpie/mistral/zai-glm-5-3, whose id has
// no space for the whole query to match (#9274).
func score(value, note, q string) (int, bool) {
	if s, ok := scoreWord(value, note, q); ok {
		return s, true
	}
	words := strings.Fields(q)
	if len(words) < 2 {
		return 0, false
	}
	total := 0
	for _, w := range words {
		s, ok := scoreWord(value, note, w)
		if !ok {
			return 0, false
		}
		total += s
	}
	// below every whole-query match of the same kind
	return 3000 + total, true
}

// scoreWord is score for a query taken whole.
func scoreWord(value, note, q string) (int, bool) {
	if strings.HasPrefix(value, q) {
		return 0, true
	}
	if i := strings.Index(value, q); i >= 0 {
		return 1 + i, true
	}
	if subseq(value, q) {
		return 1000, true
	}
	if strings.Contains(note, q) {
		return 2000, true
	}
	return 0, false
}

func subseq(s, q string) bool {
	j := 0
	for i := 0; i < len(s) && j < len(q); i++ {
		if s[i] == q[j] {
			j++
		}
	}
	return j == len(q)
}

func (p *picker) choice() (string, bool) {
	if len(p.match) > 0 {
		return p.items[p.match[p.cursor]].Value, true
	}
	if v := strings.TrimSpace(p.input.Value()); p.custom && v != "" {
		return v, true
	}
	return "", false
}

func clamp(i, n int) int {
	if n == 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	if i < 0 {
		return 0
	}
	return i
}

// plural is an English plural's "s"; a language without one (Chinese)
// gets none.
func plural(n int) string {
	if n == 1 || lang != "en" {
		return ""
	}
	return "s"
}

// ---- view ------------------------------------------------------------------

func (m model) View() string {
	var body string
	var footer string
	switch m.mode {
	case modeList:
		switch m.page {
		case pageProviders:
			body = m.viewProviders()
			footer = hints("↑↓", "provider", "↵", "models", "e", "key", "w", "address", "g", "quota groups", "a", "add", "f", "family", "u", "agents' lists", "l", "rests", "o", "on/off", "m", "fetch models", "t", "test", "b", "balances", "d", "remove", m.pagesKeys(), "pages")
		case pageGroups:
			body = m.viewGroups()
			footer = hints("↑↓", "group", "↵", "open", "n", "new", "o", "routing", "d", "remove", "u", "bring back", m.pagesKeys(), "pages", "q", "quit")
		case pageUsage:
			body = m.viewUsage()
			if hasCardActions(m.quotas) {
				footer = hints("←→", "period", "t w m A", "today · 7 days · 30 days · all", "u", "used / left", "c", "daily check-in", "a", "card actions", "r", "reload", m.pagesKeys(), "pages", "q", "quit")
			} else {
				footer = hints("←→", "period", "t w m A", "today · 7 days · 30 days · all", "u", "used / left", "c", "daily check-in", "r", "reload", m.pagesKeys(), "pages", "q", "quit")
			}
		}
	case modePick:
		body = m.viewPicker()
		switch {
		case m.pk.refetch != nil:
			footer = hints("↑↓", "move", "↵", "on / off", "ctrl+r", "fetch models again", "esc", "back")
		case m.pk.toggle != nil:
			footer = hints("↑↓", "move", "↵", "on / off", "esc", "back")
		case m.pk.read:
			footer = hints("↑↓", "move", "esc", "back")
		default:
			footer = hints("↑↓", "move", "↵", "select", "esc", "back")
		}
	case modeAsk:
		body = m.viewAsk()
		footer = hints("↵", "save", "esc", "cancel")
	case modeGroup:
		body = m.viewGroup()
		// two lines: there is more to do to a group than one holds
		footer = hints("↑↓", "model / rule", "J K", "move", "a", "add model", "n", "new rule", "↵", "edit rule", "d", "take out", "esc", "back") + "\n" +
			pad + hints("E", "effort", "F", "fast", "c", "classifier", "o", "routing", "s", "stays", "x", "context", "l", "levels", "f", "family", "N", "note", "R", "rename")
	}

	status := ""
	switch {
	case m.flash != "" && m.flashOK:
		status = sOK.Render("✓ ") + sText.Render(m.flash)
	case m.flash != "":
		status = sBad.Render("✗ ") + sText.Render(m.flash)
	case m.syncing:
		status = sMuted.Render("… " + tr("syncing model catalog"))
	default:
		status = gatewayStatus()
	}

	lines := strings.Count(body, "\n") + 1
	fill := m.h - lines - 3 - strings.Count(footer, "\n")
	if fill < 1 {
		fill = 1
	}
	// a vendor's or relay's words drawn into it (a check-in message, an
	// error) never drive the terminal: only the styles' own sequences stay
	return termsafe.Frame(body + strings.Repeat("\n", fill) + pad + status + "\n" + pad + footer + "\n")
}

func (m model) header(crumbs ...string) string {
	s := pad + sTitle.Render("◉ magpie")
	if len(crumbs) == 0 {
		// the pages, this one marked
		s += "  "
		for i, p := range m.pages() {
			label := fmt.Sprintf("%d %s", i+1, tr(pageNames[p]))
			if p == m.page {
				s += sPill.Render(label) + " "
			} else {
				s += sMuted.Render(" "+label+" ") + " "
			}
		}
		return strings.TrimRight(s, " ")
	}
	for _, c := range crumbs {
		s += sCrumb.Render(" › ") + sText.Render(c)
	}
	return s
}

func (m model) viewPicker() string {
	p := m.pk
	var b strings.Builder
	b.WriteString(m.header(p.crumbs...))
	b.WriteString("\n\n")
	b.WriteString(pad + sCursor.Render("❯ ") + p.input.View())
	b.WriteString("\n\n")

	if len(p.match) == 0 {
		if v, ok := p.choice(); ok {
			b.WriteString(pad + "  " + sMuted.Render(trf("↵ use %s as a custom value", sText.Render(v))))
		} else if len(p.items) == 0 {
			b.WriteString(pad + "  " + sMuted.Render(p.empty))
		} else {
			b.WriteString(pad + "  " + sMuted.Render(tr("no match")))
		}
		return b.String()
	}

	valW := 0
	for _, i := range p.match {
		valW = max(valW, lipgloss.Width(p.items[i].Value))
	}
	valW = min(valW, max(24, m.w/2))

	visible := max(3, m.h-8)
	start := 0
	if p.cursor >= visible {
		start = p.cursor - visible + 1
	}
	end := min(len(p.match), start+visible)
	for k := start; k < end; k++ {
		it := p.items[p.match[k]]
		marker, val := "  ", sText.Render(padRight(it.Value, valW))
		if k == p.cursor {
			marker, val = sCursor.Render("▸ "), sNameOn.Render(padRight(it.Value, valW))
		}
		line := pad + marker + val
		if it.Note != "" {
			line += "  " + sMuted.Render(it.Note)
		}
		b.WriteString(line)
		if k < end-1 {
			b.WriteString("\n")
		}
	}
	if end < len(p.match) || start > 0 {
		b.WriteString("\n" + pad + "  " + sFaint.Render(fmt.Sprintf("%d–%d of %d", start+1, end, len(p.match))))
	}
	return b.String()
}

func trunc(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if lipgloss.Width(s) <= n {
		return s
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if b.Len() > 0 && w+rw > n-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + "…"
}

func hints(kv ...string) string {
	var parts []string
	for i := 0; i+1 < len(kv); i += 2 {
		parts = append(parts, sKey.Render(kv[i])+" "+sMuted.Render(tr(kv[i+1])))
	}
	return strings.Join(parts, sFaint.Render("  ·  "))
}

func padRight(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

func dash(v string) string {
	if v == "" {
		return "—"
	}
	return v
}

