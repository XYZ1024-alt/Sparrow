// Package signinpage is the page a browser lands on at the end of a sign-in
// magpie runs: a provider account's and an MCP server's alike. It is
// magpie's, in its own quiet black and white, never the vendor's "return
// to the CLI".
package signinpage

import (
	_ "embed"
	"fmt"
	"html"
	"net/http"

	"github.com/XYZ1024-alt/Sparrow/internal/lazyre"
)

// logo is sparrow's mark (build/icon/sparrow-small.svg), signing the page.
//
//go:embed sparrow.svg
var logo string

// hyphened is a short word with a hyphen in it, such as sign-in, which a
// browser would otherwise break after its hyphen. A long one (an id) is
// left free to wrap, so it can't push out of the card.
var hyphened = lazyre.New(`[\p{L}\p{N}]+(?:-[\p{L}\p{N}]+)+`)

// text escapes s and keeps each short hyphened word on one line.
func text(s string) string {
	return hyphened.ReplaceAllStringFunc(html.EscapeString(s), func(w string) string {
		if len(w) > 20 {
			return w
		}
		return `<span class="nb">` + w + `</span>`
	})
}

// Write answers with the page: a check when ok, a cross when not, the
// title over msg. Both are escaped.
func Write(w http.ResponseWriter, status int, ok bool, title, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	mark := `<path d="M5 12.5l4.5 4.5L19 7.5"/>`
	state := "ok"
	if !ok {
		mark = `<path d="M7 7l10 10M17 7L7 17"/>`
		state = "err"
	}
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark">
<title>sparrow · %[1]s</title><style>
:root{--bg:#f4f4f6;--card:#ffffff;--line:#e3e3e8;--line-2:#ececf0;--fg:#1c1c21;--muted:#68686f;--ok:#189a58;--ok-soft:#e4f6ec;--err:#c13232;--err-soft:#fbe9e9;color-scheme:light dark}
@media (prefers-color-scheme:dark){:root{--bg:#1a1a1e;--card:#232327;--line:#333339;--line-2:#2c2c32;--fg:#ededf1;--muted:#9c9ca6;--ok:#6fd99b;--ok-soft:#1e3a2b;--err:#f28b82;--err-soft:#45272a}}
*{box-sizing:border-box}html,body{height:100%%;margin:0}
body{background:var(--bg);color:var(--fg);font:14px/1.5 -apple-system,BlinkMacSystemFont,"SF Pro Text","Segoe UI",system-ui,sans-serif;-webkit-font-smoothing:antialiased;display:grid;place-items:center;padding:16px}
.card{width:100%%;max-width:380px;background:var(--card);border:1px solid var(--line);border-radius:10px;padding:28px 24px 22px;text-align:center;animation:in .22s ease-out}
.mark{width:40px;height:40px;margin:0 auto 16px;border-radius:8px;display:grid;place-items:center;border:1px solid var(--line)}
.card[data-state="ok"] .mark{background:var(--ok-soft);color:var(--ok);border-color:color-mix(in srgb,var(--ok) 28%%,var(--line))}
.card[data-state="err"] .mark{background:var(--err-soft);color:var(--err);border-color:color-mix(in srgb,var(--err) 28%%,var(--line))}
.mark svg{width:20px;height:20px;fill:none;stroke:currentColor;stroke-width:2.2;stroke-linecap:round;stroke-linejoin:round}
h1{font-size:16px;font-weight:600;margin:0 0 6px;letter-spacing:-.015em}p{margin:0;color:var(--muted);font-size:13px;line-height:1.55;overflow-wrap:anywhere}
.by{margin-top:22px;padding-top:16px;border-top:1px solid var(--line-2);display:flex;align-items:center;justify-content:center;gap:7px;font-size:12px;font-weight:550;color:var(--muted);letter-spacing:-.005em}
.by svg{width:16px;height:16px;fill:currentColor}
.nb{white-space:nowrap}
@media (prefers-reduced-motion:reduce){.card{animation:none}}
@keyframes in{from{opacity:0;transform:translateY(4px)}}
</style></head><body><div class="card" data-state="%[6]s"><div class="mark"><svg viewBox="0 0 24 24">%[4]s</svg></div>
<h1>%[2]s</h1><p>%[3]s</p><div class="by">%[5]ssparrow</div></div></body></html>`, html.EscapeString(title), text(title), text(msg), mark, logo, state)
}
