package gateway

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
)

// WSL networking glue has been removed in the slim build.
// Retained pure key-token rewriting helpers used by localkey.go, appkey.go, and goroutines.go.

var WSLNets = func() []*net.IPNet { return nil }
var WSLVia = func() []net.IP { return nil }

func OnWSLNet(string) bool                           { return false }
func SetWSLVia(_, _ []string) error                  { return nil }
func fromWSL(*http.Request) bool                     { return false }
func wslKeyHere(*http.Request) bool                  { return false }
func wslKeyOnLoopback(r *http.Request) *http.Request { return r }
func (s *Server) serveWSL(context.Context, *http.Server) {}

func wslToken(v, k string) string {
	v = strings.TrimSpace(v)
	if k == "" || len(v) < len(k) {
		return ""
	}
	head, rest := v[:len(k)], v[len(k):]
	if subtle.ConstantTimeCompare([]byte(head), []byte(k)) != 1 {
		return ""
	}
	if rest == "" {
		return Token
	}
	if id, ok := strings.CutPrefix(rest, "-"); ok && id != "" {
		return Token + "-" + id
	}
	return ""
}

func keyAsToken(r *http.Request, k string) *http.Request {
	r2 := r.Clone(r.Context())
	keysAsTokens(r2, k)
	return r2
}

func keysAsTokens(r *http.Request, k string) {
	swapKeys(r, func(v string) string { return wslToken(v, k) })
}

func swapKeys(r *http.Request, token func(string) string) {
	if a := strings.TrimSpace(r.Header.Get("Authorization")); len(a) >= 7 && strings.EqualFold(a[:7], "Bearer ") {
		if t := token(a[7:]); t != "" {
			r.Header.Set("Authorization", "Bearer "+t)
		}
	}
	for _, h := range []string{"x-api-key", "x-goog-api-key"} {
		if t := token(r.Header.Get(h)); t != "" {
			r.Header.Set(h, t)
		}
	}
	if q := r.URL.Query(); q.Has("key") {
		if t := token(q.Get("key")); t != "" {
			q.Set("key", t)
			r.URL.RawQuery = q.Encode()
		}
	}
}
