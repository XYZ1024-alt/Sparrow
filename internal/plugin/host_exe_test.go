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
	env := hostEnv([]string{"PATH=/usr/bin", "SPARROW_EXE=/somewhere/else", "MAGPIE_EXE=/elsewhere"})
	for _, k := range []string{"SPARROW_EXE=", "MAGPIE_EXE="} {
		if !slices.Contains(env, k+exe) {
			t.Errorf("no %s%s in %q", k, exe, env)
		}
	}
	for _, bad := range []string{"SPARROW_EXE=/somewhere/else", "MAGPIE_EXE=/elsewhere"} {
		if slices.Contains(env, bad) {
			t.Errorf("the environment's own %s passed on: %q", bad, env)
		}
	}
}

// A plugin is told the small program a release runs tui-helper as
// (internal/helperexe) where there is one, and never one from magpie's
// own environment.
func TestHostToldHelperExe(t *testing.T) {
	old := helperExe
	t.Cleanup(func() { helperExe = old })
	helperExe = func() string { return "/tmp/sparrow-helper-501/0123456789abcdef/sparrow" }
	env := hostEnv([]string{"PATH=/usr/bin", "SPARROW_HELPER_EXE=/somewhere/else", "MAGPIE_HELPER_EXE=/elsewhere"})
	for _, k := range []string{"SPARROW_HELPER_EXE=", "MAGPIE_HELPER_EXE="} {
		if !slices.Contains(env, k+"/tmp/sparrow-helper-501/0123456789abcdef/sparrow") {
			t.Errorf("no %s in %q", k, env)
		}
	}
	for _, bad := range []string{"SPARROW_HELPER_EXE=/somewhere/else", "MAGPIE_HELPER_EXE=/elsewhere"} {
		if slices.Contains(env, bad) {
			t.Errorf("the environment's own %s passed on: %q", bad, env)
		}
	}
	helperExe = func() string { return "" }
	for _, e := range hostEnv([]string{"PATH=/usr/bin", "SPARROW_HELPER_EXE=/somewhere/else", "MAGPIE_HELPER_EXE=/elsewhere"}) {
		if strings.HasPrefix(e, "SPARROW_HELPER_EXE=") || strings.HasPrefix(e, "MAGPIE_HELPER_EXE=") {
			t.Errorf("a build without the small program passed %s", e)
		}
	}
}
