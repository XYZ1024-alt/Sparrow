package tui

import (
	"slices"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/provider"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
)

// d on the Routing page keeps a group a setting is on, saying where (QingLong-C, #11568).
func TestRoutingPageRemovesAGroupInUse(t *testing.T) {
	home(t)
	if err := provider.Save(provider.Provider{ID: "pa", Name: "pa", Key: "k", Models: []string{"luna"}, Chat: "http://127.0.0.1:1/v1"}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "mine", Name: "Mine", Members: []string{"pa/luna"}}); err != nil {
		t.Fatal(err)
	}
	set := func(vision string) {
		t.Helper()
		s := settings.Load()
		s.Vision = vision
		if err := settings.Save(s); err != nil {
			t.Fatal(err)
		}
	}
	remove := func() model {
		t.Helper()
		m := press(t, model{w: 160, h: 40}, "2")
		m.grow = slices.IndexFunc(m.groups, func(g provider.Group) bool { return g.ID == "mine" })
		if m.grow < 0 {
			t.Fatal("no row for the group")
		}
		return press(t, m, "d", "d")
	}
	set("group/mine")
	wantFlash(t, remove(), false, "Mine is used by Settings › Models › Image recognition: pick another model there first")
	if g := group(t, "mine"); g.Hidden {
		t.Fatal("removed under a setting")
	}
	set("")
	m := remove()
	wantFlash(t, m, true, "removed Mine")
	if slices.ContainsFunc(provider.Groups(), func(g provider.Group) bool { return g.ID == "mine" }) {
		t.Error("mine still exists after delete")
	}
}

// d on the Providers page keeps a provider a setting is on a model of,
// saying where (#11601).
func TestProvidersPageKeepsAProviderInUse(t *testing.T) {
	home(t)
	if err := provider.Save(provider.Provider{ID: "pa", Name: "Relay", Key: "k", Models: []string{"luna"}, Chat: "http://127.0.0.1:1/v1"}); err != nil {
		t.Fatal(err)
	}
	remove := func() model {
		t.Helper()
		m := press(t, model{w: 160, h: 40}, "1")
		m.prow = slices.IndexFunc(m.provs, func(p provider.Provider) bool { return p.ID == "pa" })
		if m.prow < 0 {
			t.Fatal("no row for the provider")
		}
		return press(t, m, "d", "d")
	}
	s := settings.Load()
	s.Vision = "pa/luna"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	wantFlash(t, remove(), false, "Relay is used by Settings › Models › Image recognition: pick another model there first")
	if _, err := provider.Find("pa"); err != nil {
		t.Fatal("removed under a setting")
	}
	s.Vision = ""
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	wantFlash(t, remove(), true, "removed Relay")
	if _, err := provider.Find("pa"); err == nil {
		t.Error("still there")
	}
}
