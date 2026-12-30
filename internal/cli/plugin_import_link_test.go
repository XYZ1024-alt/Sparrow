package cli

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	runErr := fn()
	_ = w.Close()
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), runErr
}

func TestImportCmdPluginLink(t *testing.T) {
	for _, tc := range []struct {
		link string
		want string
	}{
		{"sparrow://plugin?name=@magpie-community/opencode-zed-auth", "sparrow plugin add @magpie-community/opencode-zed-auth"},
		{"sparrow://plugin?name=github%3Amiaocell%2Fmagpie-doubao-work-auth", "sparrow plugin add github:miaocell/magpie-doubao-work-auth"},
	} {
		out, err := captureStdout(t, func() error { return importCmd([]string{tc.link}) })
		if err != nil {
			t.Fatalf("importCmd(%q): %v", tc.link, err)
		}
		if !strings.Contains(out, tc.want) {
			t.Fatalf("importCmd(%q) output = %q, want substring %q", tc.link, out, tc.want)
		}
	}
	for _, bad := range []string{
		"sparrow://plugin?name=github:owner/repo%23main",
		"sparrow://plugin?name=gitlab:owner/repo",
		"sparrow://plugin?name=foo@1.0.0",
	} {
		if _, err := captureStdout(t, func() error { return importCmd([]string{bad}) }); err == nil {
			t.Errorf("importCmd(%q) succeeded, want error", bad)
		}
	}
}
