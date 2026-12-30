package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/settings"
	"github.com/XYZ1024-alt/Sparrow/internal/update"
)

// `magpie update` on a version newer than its channel's (realfxw on X:
// 0.1.4445 on Daily, whose pick was 0.1.4395) said it was up to date, and
// nothing came until Daily passed it. It now says it is newer than the
// channel's, and how to update now. On the channel's own version it is up
// to date as before.
func TestUpdateAheadOfChannelSaysSo(t *testing.T) {
	groupsHome(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := "0.1.4472"
		if r.URL.Query().Get("channel") == "daily" {
			v = "0.1.4395"
		}
		json.NewEncoder(w).Encode(update.Release{Version: v})
	}))
	defer srv.Close()
	t.Setenv("SPARROW_UPDATE_FEED", srv.URL)
	if err := settings.Save(settings.Settings{UpdateChannel: settings.UpdateDaily}); err != nil {
		t.Fatal(err)
	}
	was := version
	t.Cleanup(func() { version = was })

	version = "0.1.4445"
	out, err := stdoutOf(t, func() error { return updateCmd([]string{"update", "check"}) })
	if err != nil || !strings.Contains(out, "is newer than the daily channel's 0.1.4395") || !strings.Contains(out, "sparrow update channel every") || strings.Contains(out, "up to date") {
		t.Fatalf("ahead of daily: %v %q", err, out)
	}
	version = "0.1.4395"
	out, err = stdoutOf(t, func() error { return updateCmd([]string{"update", "check"}) })
	if err != nil || !strings.Contains(out, "is up to date on the daily channel") {
		t.Fatalf("daily's own version: %v %q", err, out)
	}
}

func TestUpdateFromSourceIncludesReleaseURL(t *testing.T) {
	groupsHome(t)
	var relURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(update.Release{Version: "0.2.0", URL: relURL})
	}))
	defer srv.Close()
	t.Setenv("SPARROW_UPDATE_FEED", srv.URL)
	was := version
	t.Cleanup(func() { version = was })
	oldSite := update.Site
	t.Cleanup(func() { update.Site = oldSite })
	version = "0.1.0-3-g0bcb2cc"

	update.Site = ""
	relURL = "https://github.com/XYZ1024-alt/Sparrow/releases/tag/v0.2.0"
	_, err := stdoutOf(t, func() error { return updateCmd([]string{"update"}) })
	if err == nil || !strings.Contains(err.Error(), relURL) {
		t.Fatalf("with release URL: %v", err)
	}

	relURL = ""
	_, err = stdoutOf(t, func() error { return updateCmd([]string{"update"}) })
	if err == nil || !strings.Contains(err.Error(), update.DownloadPage()) {
		t.Fatalf("without release URL: %v", err)
	}

	update.Site = "https://updates.example"
	_, err = stdoutOf(t, func() error { return updateCmd([]string{"update"}) })
	if err == nil || !strings.Contains(err.Error(), update.Site) {
		t.Fatalf("with custom Site: %v", err)
	}
}
