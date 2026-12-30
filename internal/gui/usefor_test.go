package gui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/pluginrt"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
)

func TestUseForHidesNothingUntilPicked(t *testing.T) {
	if h, b := useForHidden(settings.Settings{UseFor: []string{"own"}}, nil); h != nil || b != nil {
		t.Fatalf("not picked yet, yet hidden %v back %v", h, b)
	}
	all := settings.Settings{UseForChosen: true, UseFor: []string{useForAll}}
	if h, b := useForHidden(all, nil); h != nil || b != nil {
		t.Fatalf("everything shown, yet hidden %v back %v", h, b)
	}
}

func TestUseForPicksShowTheirPages(t *testing.T) {
	// direct page picks: routing and groups toggle independently
	direct := settings.Settings{UseForChosen: true, UseFor: []string{"groups", "usage"}}
	h, b := useForHidden(direct, nil)
	wantDirect := []string{"routing", "gateway"}
	if !slices.Equal(h, wantDirect) || len(b) != 0 {
		t.Fatalf("direct hidden %v back %v, want hidden %v", h, b, wantDirect)
	}
	// legacy saved goal picks still map cleanly
	s := settings.Settings{UseForChosen: true, UseFor: []string{"sub", "pool"}}
	h, b = useForHidden(s, nil)
	want := []string{"routing", "groups", "gateway"}
	if !slices.Equal(h, want) || len(b) != 0 {
		t.Fatalf("legacy hidden %v back %v, want hidden %v", h, b, want)
	}
	// none picked: the base pages alone
	h, _ = useForHidden(settings.Settings{UseForChosen: true}, nil)
	if !slices.Equal(h, useForPages) {
		t.Fatalf("no picks hid %v, want every page that can be: %v", h, useForPages)
	}
	// a page kept after the pick stays
	s.UseForShown = []string{"gateway"}
	if h, _ = useForHidden(s, nil); slices.Contains(h, "gateway") {
		t.Fatalf("a kept page hidden: %v", h)
	}
}

// a page whose built-in comes into use after the pick comes back by
// itself, said once: what the user made there would otherwise go on
// working with only More to find it
func TestUseForBringsBackWhatComesIntoUse(t *testing.T) {
	s := settings.Settings{UseForChosen: true, UseFor: []string{"sub"}}
	list := []builtinJSON{
		{ID: "routing", On: true, InUse: 2},
		{ID: "gateway", On: true, InUse: 0},
		{ID: "warmups", On: false, InUse: 3}, // off: its switch hides it already
	}
	h, b := useForHidden(s, list)
	for _, p := range []string{"routing", "groups"} {
		if slices.Contains(h, p) {
			t.Fatalf("%s is in use, yet hidden: %v", p, h)
		}
		if !slices.Contains(b, p) {
			t.Fatalf("%s back in the sidebar unsaid: back %v", p, b)
		}
	}
	if !slices.Contains(h, "gateway") || !slices.Contains(h, "usage") {
		t.Fatalf("unused pages shown: hidden %v", h)
	}
	// told once: kept, it isn't back again
	s.UseForShown = b
	if _, b2 := useForHidden(s, list); len(b2) != 0 {
		t.Fatalf("said again: %v", b2)
	}
}

// a page in use when the user picks goes where the picks say: leaving it
// out is the user's call (the owner ticked only their data, and the
// sidebar kept every page they use, so nothing changed). One that comes
// into use after the pick still comes back by itself.
func TestUseForPickLeavesOutWhatIsInUse(t *testing.T) {
	list := []builtinJSON{
		{ID: "routing", On: true, InUse: 2},
		{ID: "gateway", On: true, InUse: 1},
		{ID: "warmups", On: true, InUse: 4},
		{ID: "library", On: true, InUse: 3},
	}
	var s settings.Settings
	useForPick(&s, []string{"sub"}, list)
	h, b := useForHidden(s, list)
	if len(b) != 0 {
		t.Fatalf("pages the pick left out came back: %v", b)
	}
	for _, p := range []string{"routing", "groups", "gateway", "usage"} {
		if !slices.Contains(h, p) {
			t.Fatalf("%s left out by the pick, yet shown: hidden %v", p, h)
		}
	}
	// a pick again starts over: what is in use then and left out stays out
	useForPick(&s, []string{"sub", "share"}, list)
	if h, b := useForHidden(s, list); len(b) != 0 || slices.Contains(h, "gateway") {
		t.Fatalf("picked again: hidden %v, back %v", h, b)
	}
	// "all" leaves nothing out
	useForPick(&s, []string{useForAll}, list)
	if h, b := useForHidden(s, list); len(h)+len(b)+len(s.UseForLeft) != 0 {
		t.Fatalf("all: hidden %v, back %v, left %v", h, b, s.UseForLeft)
	}
}

func useForHome(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(h, ".local", "share"))
}

func useForPost(t *testing.T, path, body string, code int) string {
	t.Helper()
	rec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
	if rec.Code != code {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func TestUseForRoutes(t *testing.T) {
	useForHome(t)
	useForPost(t, "/api/usefor", `{"pages":["routing","nope"]}`, http.StatusBadRequest)
	if settings.Load().UseForChosen {
		t.Fatal("a bad pick was kept")
	}
	// direct page picks: routing and groups are independent
	body := useForPost(t, "/api/usefor", `{"pages":["routing","gateway","routing"]}`, http.StatusOK)
	if !strings.Contains(body, `"useForHidden":["groups","usage"]`) {
		t.Fatalf("the answer's hidden pages: %s", body)
	}
	s := settings.Load()
	if !s.UseForChosen || !slices.Equal(s.UseFor, []string{"routing", "gateway"}) || !s.UseForHintOff {
		t.Fatalf("kept %+v", s)
	}
	// empty selection hides all optional pages
	body = useForPost(t, "/api/usefor", `{"pages":[]}`, http.StatusOK)
	if !strings.Contains(body, `"useForHidden":["routing","groups","gateway","usage"]`) {
		t.Fatalf("empty pages: %s", body)
	}
	// legacy goals payload remains accepted
	body = useForPost(t, "/api/usefor", `{"goals":["sub","route","sub"]}`, http.StatusOK)
	if !strings.Contains(body, `"useForHidden":["gateway","usage"]`) {
		t.Fatalf("legacy goals hidden pages: %s", body)
	}
	useForPost(t, "/api/usefor/show", `{"pages":["agents"]}`, http.StatusBadRequest)
	useForPost(t, "/api/usefor/show", `{"pages":["usage","usage"]}`, http.StatusOK)
	if s = settings.Load(); !slices.Equal(s.UseForShown, []string{"usage"}) {
		t.Fatalf("shown %v", s.UseForShown)
	}
	// a save of the Settings page keeps all of it
	useForPost(t, "/api/settings", `{"theme":"dark"}`, http.StatusOK)
	if s = settings.Load(); !s.UseForChosen || len(s.UseFor) != 2 || len(s.UseForShown) != 1 || s.Theme != "dark" {
		t.Fatalf("after a Settings save: %+v", s)
	}
	// a new pick starts the kept pages again
	useForPost(t, "/api/usefor", `{"pages":["all"]}`, http.StatusOK)
	if s = settings.Load(); len(s.UseForShown) != 0 || !slices.Equal(s.UseFor, []string{"all"}) {
		t.Fatalf("after Show everything: %+v", s)
	}
}

func TestUseForHint(t *testing.T) {
	useForHome(t)
	useForPost(t, "/api/usefor/hint", ``, http.StatusOK)
	if s := settings.Load(); !s.UseForHintOff || s.UseForChosen {
		t.Fatalf("after the line put away: %+v", s)
	}
}

// which pages come back with each built-in: its own, the one it opens and
// what goes with them; none for one used on a page that always shows
func TestBuiltinPages(t *testing.T) {
	want := map[string][]string{
		"gateway": {"gateway"},
		"groups":  {"routing", "groups"},
		"routing": {"routing", "groups"},
		"usage":   {"usage"},
	}
	got := map[string]bool{}
	for _, m := range pluginrt.Registered() {
		if p := builtinPages(m); !slices.Equal(p, want[m.ID]) {
			t.Errorf("%s: %v, want %v", m.ID, p, want[m.ID])
		} else if len(p) > 0 {
			got[m.ID] = true
		}
	}
	if len(got) != len(want) {
		t.Errorf("checked %v, want each of %v", got, want)
	}
}

// A built-in turned on brings back the pages the picks left out with it
// (chaine_ye on X: 打开了路由组、路由，界面上没有路由页), one in use at the
// pick too. Turning it off changes no pick, and nothing is kept for a user
// who has picked nothing or everything.
func TestBuiltinOnBringsItsPagesBack(t *testing.T) {
	h := builtinHome(t)
	flip := func(id string, on bool) {
		t.Helper()
		body := `{"id":"` + id + `","on":false}`
		if on {
			body = `{"id":"` + id + `","on":true}`
		}
		if rec := postBuiltin(h, body); rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
		} else if on && id == "groups" && !strings.Contains(rec.Body.String(), `"pages":["routing","groups"]`) {
			t.Fatalf("the answer doesn't say the pages: %s", rec.Body)
		}
	}
	hidden := func() []string {
		h, _ := useForHidden(settings.Load(), builtinsState())
		return h
	}
	// nothing picked: nothing hidden, nothing kept
	flip("groups", false)
	flip("groups", true)
	if s := settings.Load(); len(s.UseForShown) != 0 {
		t.Fatalf("no pick, yet kept %v", s.UseForShown)
	}
	useForPost(t, "/api/usefor", `{"goals":["sub"]}`, http.StatusOK)
	s := settings.Load()
	s.UseForLeft = []string{"routing", "usage"} // in use as the user picked
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"groups", "warmups"} {
		flip(id, false)
	}
	if h := hidden(); !slices.Equal(h, useForPages) {
		t.Fatalf("turning built-ins off showed pages: hidden %v", h)
	}
	flip("warmups", true) // used on Providers
	if h := hidden(); !slices.Equal(h, useForPages) {
		t.Fatalf("warm-ups brought a page: hidden %v", h)
	}
	flip("groups", true)
	if h := hidden(); !slices.Equal(h, []string{"gateway", "usage"}) {
		t.Fatalf("routing groups on, yet hidden %v", h)
	}
	if s := settings.Load(); !slices.Equal(s.UseForLeft, []string{"usage"}) {
		t.Fatalf("left %v", s.UseForLeft)
	}
	was := settings.Load().UseForShown
	flip("groups", false)
	if s := settings.Load(); !slices.Equal(s.UseForShown, was) {
		t.Fatalf("turned off: kept %v, before %v", s.UseForShown, was)
	}
	useForPost(t, "/api/usefor", `{"goals":["all"]}`, http.StatusOK)
	flip("groups", true)
	if s := settings.Load(); len(s.UseForShown) != 0 {
		t.Fatalf("everything shows, yet kept %v", s.UseForShown)
	}
}
