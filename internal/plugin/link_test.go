package plugin

import (
	"strings"
	"testing"
)

func TestParseLink(t *testing.T) {
	good := map[string]string{
		"sparrow://plugin?name=%40magpie-community%2Fopencode-zed-auth":     "@magpie-community/opencode-zed-auth",
		"sparrow://plugin?name=@magpie-community/opencode-zed-auth":         "@magpie-community/opencode-zed-auth",
		"SPARROW://Plugin?name=opencode-foo":                                "opencode-foo",
		"sparrow:plugin?name=opencode-foo":                                  "opencode-foo",
		"sparrow:///plugin?name=opencode-foo":                               "opencode-foo",
		"  sparrow://plugin/?name=a.b_c~d-e  ":                              "a.b_c~d-e",
		"sparrow://plugin?name=github%3Amiaocell%2Fmagpie-doubao-work-auth": "github:miaocell/magpie-doubao-work-auth",
		"sparrow://plugin?name=github:Owner/My.Plugin_1":                    "github:Owner/My.Plugin_1",
	}
	for link, want := range good {
		got, err := ParseLink(link)
		if err != nil || got != want {
			t.Errorf("ParseLink(%q) = %q, %v; want %q", link, got, err, want)
		}
		if !IsLink(link) {
			t.Errorf("IsLink(%q) = false", link)
		}
	}
	// a link names an npm package or github:owner/repo and nothing else:
	// no version, ref, path, other git host, URL, upper-case npm name or
	// anything npm or GitHub wouldn't take
	bad := []string{
		"sparrow://plugin",
		"sparrow://plugin?name=",
		"sparrow://plugin?name=opencode-foo@1.2.3",
		"sparrow://plugin?name=opencode-foo%40latest",
		"sparrow://plugin?name=..%2F..%2Fetc",
		"sparrow://plugin?name=%2Ftmp%2Fevil",
		"sparrow://plugin?name=.%2Fevil",
		"sparrow://plugin?name=C%3A%5Cevil",
		"sparrow://plugin?name=github%3Aowner%2Frepo%23main",
		"sparrow://plugin?name=github%3Aowner%2Frepo%401.0.0",
		"sparrow://plugin?name=github%3Aowner%2Frepo.git",
		"sparrow://plugin?name=github%3Aowner%2Frepo%2Fsub",
		"sparrow://plugin?name=github%3A..%2Frepo",
		"sparrow://plugin?name=github%3Aowner%2F..",
		"sparrow://plugin?name=github%3Aowner%2F.",
		"sparrow://plugin?name=github%3Aowner",
		"sparrow://plugin?name=GITHUB%3Aowner%2Frepo",
		"sparrow://plugin?name=gitlab%3Aowner%2Frepo",
		"sparrow://plugin?name=owner%2Frepo",
		"sparrow://plugin?name=https%3A%2F%2Fevil.example%2Fx.tgz",
		"sparrow://plugin?name=file%3A%2F%2F%2Ftmp%2Fx",
		"sparrow://plugin?name=OpenCode-Foo",
		"sparrow://plugin?name=.hidden",
		"sparrow://plugin?name=_under",
		"sparrow://plugin?name=%40scope%2F",
		"sparrow://plugin?name=%40%2Fx",
		"sparrow://plugin?name=a%20b",
		"sparrow://plugin?name=a%0Ab",
		"sparrow://plugin?name=" + strings.Repeat("a", 215),
	}
	for _, link := range bad {
		if got, err := ParseLink(link); err == nil {
			t.Errorf("ParseLink(%q) = %q, want an error", link, got)
		}
		if !IsLink(link) {
			t.Errorf("IsLink(%q) = false: a bad plugin link is still one, for the dialog to say why", link)
		}
	}
	for _, link := range []string{"sparrow://import?preset=deepseek", "https://plugin?name=x", "sparrow://plugins?name=x", "ccswitch://plugin?name=x"} {
		if IsLink(link) {
			t.Errorf("IsLink(%q) = true", link)
		}
		if _, err := ParseLink(link); err == nil {
			t.Errorf("ParseLink(%q) took it", link)
		}
	}
	if !NPMName(strings.Repeat("a", 214)) || NPMName(strings.Repeat("a", 215)) {
		t.Error("npm's 214-character limit")
	}
	if !GitHubSpec("github:miaocell/magpie-doubao-work-auth") || GitHubSpec("github:miaocell/magpie-doubao-work-auth#main") {
		t.Error("GitHubSpec check")
	}
	if !LinkName("@magpie-community/opencode-zed-auth") || !LinkName("github:miaocell/magpie-doubao-work-auth") || LinkName("gitlab:a/b") {
		t.Error("LinkName check")
	}
}
