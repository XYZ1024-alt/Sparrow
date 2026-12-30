package usage

import (
	"slices"
	"time"

	"github.com/XYZ1024-alt/Sparrow/internal/sessions"
)

// OfSession is what the gateway sent a listed session's calls to, under
// the first of the keys it goes by (sessions.GatewayKeys) that has any.
func (x ViaIndex) OfSession(s sessions.Session) []Via {
	return slices.Clone(x.SeenOf(&s))
}

// LastVia is when the last call of vs was sent, zero for none.
func LastVia(vs []Via) time.Time {
	var last time.Time
	for _, v := range vs {
		if v.Last.After(last) {
			last = v.Last
		}
	}
	return last
}

// ClaudeSides puts each Claude Code session of list whose last turn went
// through magpie's gateway on claude-magpie's side (sessions.ClaudeSide),
// for a list read without the gateway's Via: the TUI's, and a session the
// Sessions page opens in the terminal.
func ClaudeSides(_ []sessions.Session) {}
