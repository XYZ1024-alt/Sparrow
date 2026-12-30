package gateway

import (
	"net/http"
	"strings"
	"time"

	"github.com/XYZ1024-alt/Sparrow/internal/access"
	"github.com/XYZ1024-alt/Sparrow/internal/provider"
)

// limitClock is the time a gateway key's limit is checked at: the window
// a request counts in and when its 429 says the key resets. A variable for
// the tests.
var limitClock = time.Now

// remoteKeyLimitHeader marks a 429 as the gateway key's own limit, not a
// provider's: a magpie that uses this one as a remote rests its key on it,
// and only its model on any other refusal (#2077).
const remoteKeyLimitHeader = "X-Sparrow-Limit-Reset"

// keyLimited holds a gateway key's requests to its limit (#585, see
// package budget for the rules): one that would go over is refused with a
// 429 before any provider is asked, saying the key, the limit and when it
// resets; one let in holds a reservation until it ends. A realtime
// session's upgrade (a GET) is held as a request is, its reservation for
// as long as the session lasts. A key with a limit
// while plugins/budget is off is refused with a 503, and nothing is sent. Reads, the
// bridge's tool callbacks and counting tokens cost nothing and pass.
//
// A limit of some models (access.Limit.Models) holds a request that names
// one of them here, and its spent ones are put on the request's caller
// (access.Identity.Spent), for every route to leave their models out of
// its candidates: a routing group's request goes on to the others, and
// counting tokens on a spent one is refused as serving it would be.
func keyLimited(next http.Handler) http.Handler { return next }

// geminiPathModel is the model of a call to /v1beta/models/{model}:{method},
// as gemini reads it: up to the last colon, since a model's id may hold one
// (an ollama tag) and a method never does.
func geminiPathModel(path string) (string, bool) {
	call, ok := strings.CutPrefix(path, "/v1beta/models/")
	if !ok {
		return "", false
	}
	i := strings.LastIndex(call, ":")
	if i <= 0 {
		return "", false
	}
	return call[:i], true
}

// protoOfPath is the API a path is of, for an error said its way.
func protoOfPath(path string) provider.Protocol {
	switch {
	case strings.HasSuffix(path, "/messages"):
		return provider.Anthropic
	case strings.HasPrefix(path, "/v1beta/"):
		return provider.Gemini
	case strings.HasSuffix(path, "/responses"), strings.HasSuffix(path, "/responses/compact"):
		return provider.Responses
	}
	return provider.Chat
}

// keyLimit answers GET /v1/sparrow/limit: the calling gateway key's limit,
// what it has used and when it resets; {"limited":false} for a key with
// none or a request without one. "limits" is each of a key's limits
// (#2227), and "limit" the one holding it most (budget.Binding), which is
// what a magpie from before them reads.
//
// A key held to a budget, models or accounts is told so as well, so this
// agrees with the quotas and the status line (steven_4422: a key held to
// Claude's models read {"limited":false} here and 403 gateway_key_held
// there): "heldTo" what holds it ("budget", "models", "accounts"),
// "models" the models it may use, and "quotas" whether it is told any
// quota, with "quotaProviders" the providers it is told those of
// (scopeQuotas). An account is not named: a key its owner tells no quota
// is told no account either. A key held to nothing has none of these.
// "mcp" is the MCP servers and tools a key may use, when its owner chose
// some. "full" says the caller may use all of this magpie (fullCaller).
func (s *Server) keyLimit(w http.ResponseWriter, r *http.Request) {
	// the key's own hold, not its agent's choice of account (#8635)
	who := access.Caller(r.Context()).BeforeAgent()
	out := map[string]any{"limited": false, "key": who.KeyName}
	if fullCaller(r, who) {
		out["full"] = true
	}
	if heldKey(who) {
		var heldTo []string
		if who.Limited() {
			heldTo = append(heldTo, "budget")
		}
		if len(who.Models) > 0 && !who.AccountModels {
			heldTo = append(heldTo, "models")
		}
		if len(who.Accounts) > 0 {
			heldTo = append(heldTo, "accounts")
		}
		out["heldTo"], out["quotas"] = heldTo, who.Quotas
		if len(who.Models) > 0 {
			out["models"] = who.Models
		}
		if who.Quotas {
			out["quotaProviders"] = newQuotaScope(who, provider.Catalog()).providers()
		}
	}
	// "mcp", the MCP servers and tools a key is held to (access.Key.MCP)
	if who.KeyID != "" && len(who.MCP) > 0 {
		out["mcp"] = who.MCP
	}
	if !who.Expires.IsZero() {
		out["expires"] = who.Expires
	}
	if who.KeyID != "" && who.MaxConcurrency > 0 {
		out["maxConcurrency"] = who.MaxConcurrency
		if who.NoQueue {
			out["noQueue"] = true
		}
	}
	if who.KeyID != "" && who.Issuer != nil && who.Issuer.MaxConcurrency > 0 {
		out["issuerMaxConcurrency"] = who.Issuer.MaxConcurrency
		if who.Issuer.NoQueue {
			out["issuerNoQueue"] = true
		}
	}
	if who.KeyID != "" && who.MaxSessions > 0 {
		out["maxSessions"] = who.MaxSessions
	}
	if who.KeyID != "" && who.Issuer != nil && who.Issuer.MaxSessions > 0 {
		out["issuerMaxSessions"] = who.Issuer.MaxSessions
	}
	writeJSON(w, 200, out)
}

// fullCaller: the caller may use all of this magpie, as its owner does:
// this computer with no key, or a key held to no budget, model, account
// or MCP server, neither read-only nor the Magpie Browser extension's,
// not issued under another, never expiring and with no cap on requests or
// conversations at once, while magpie is shared. Another magpie adding this one as its
// Remote sparrow with such a key takes its MCP servers, skills and prompts
// too (library.AddedRemote; starballl on X: a hub's, set up once there);
// a key held to anything was made to give someone a part, and is not.
func fullCaller(r *http.Request, who access.Identity) bool {
	if who.KeyID == "" {
		return local(r)
	}
	return (local(r) || sharedWith(r)) && !heldKey(who) && len(who.MCP) == 0 && !who.ReadOnly && !who.Browser &&
		who.Issuer == nil && who.Expires.IsZero() && who.MaxConcurrency == 0 && who.MaxSessions == 0
}
