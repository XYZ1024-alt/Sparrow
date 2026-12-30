package iconproxy

import (
	"net/url"
	"testing"
)

func TestURLDirectByDefault(t *testing.T) {
	t.Setenv("SPARROW_ICON_PROXY", "")
	pic := "https://github.com/magpie-community.png?size=96&x=a b#c"
	if got := URL(pic); got != pic {
		t.Fatalf("URL(%q) = %q, want direct %q", pic, got, pic)
	}
}

func TestURLUsesConfiguredProxy(t *testing.T) {
	const proxy = "https://icons.example.com/api/icon"
	t.Setenv("SPARROW_ICON_PROXY", proxy)
	pic := "https://github.com/magpie-community.png?size=96&x=a b#c"
	got := URL(pic)
	u, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme+"://"+u.Host+u.Path != proxy {
		t.Fatalf("URL(%q) = %q, not on %s", pic, got, proxy)
	}
	if q := u.Query(); len(q) != 1 || q.Get("url") != pic {
		t.Fatalf("URL(%q) = %q: query %v", pic, got, q)
	}
}
