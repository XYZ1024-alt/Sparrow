// Package iconproxy names where magpie downloads a remote picture from. A
// plugin's, an import link's or the library's icon sits on a host its author
// picked, and fetching it straight from there would hand that author the
// user's IP each time a page showed it. Every such fetch goes through
// usemagpie.ai's /api/icon instead (site/worker.js), which asks the host
// itself and passes on only an image; the host sees Cloudflare's address.
package iconproxy

import (
	"net/url"
	"os"
)

// Base is empty by default so icons are fetched directly unless SPARROW_ICON_PROXY is configured.
const Base = ""

// URL returns the icon address directly unless SPARROW_ICON_PROXY (or Base) is configured.
func URL(u string) string {
	base := Base
	if v := os.Getenv("SPARROW_ICON_PROXY"); v != "" {
		base = v
	}
	if base == "" {
		return u
	}
	return base + "?url=" + url.QueryEscape(u)
}
