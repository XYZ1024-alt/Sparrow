package plugin

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// A plugin is told this magpie's executable, for `tui-helper`, and one
// set in magpie's own environment is not passed on in its place.
func TestHostToldMagpieExe(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	env := hostEnv([]string{"PATH=/usr/bin", "SPARROW_EXE=/somewhere/else"})
	if !slices.Contains(env, "SPARROW_EXE="+exe) {
		t.Errorf("no SPARROW_EXE=%s in %q", exe, env)
	}
	if slices.Contains(env, "SPARROW_EXE=/somewhere/else") {
		t.Errorf("the environment's own SPARROW_EXE passed on: %q", env)
	}
}

// A plugin is told the small program a release runs tui-helper as
// (internal/helperexe) where there is one, and never one from magpie's
// own environment.
func TestHostToldHelperExe(t *testing.T) {
	old := helperExe
	t.Cleanup(func() { helperExe = old })
	helperExe = func() string { return "/tmp/sparrow-helper-501/0123456789abcdef/magpie" }
	env := hostEnv([]string{"PATH=/usr/bin", "SPARROW_HELPER_EXE=/somewhere/else"})
	if !slices.Contains(env, "SPARROW_HELPER_EXE=/tmp/sparrow-helper-501/0123456789abcdef/magpie") {
		t.Errorf("no SPARROW_HELPER_EXE in %q", env)
	}
	if slices.Contains(env, "SPARROW_HELPER_EXE=/somewhere/else") {
		t.Errorf("the environment's own SPARROW_HELPER_EXE passed on: %q", env)
	}
	helperExe = func() string { return "" }
	for _, e := range hostEnv([]string{"PATH=/usr/bin", "SPARROW_HELPER_EXE=/somewhere/else"}) {
		if strings.HasPrefix(e, "SPARROW_HELPER_EXE=") {
			t.Errorf("a build without the small program passed %s", e)
		}
	}
}
