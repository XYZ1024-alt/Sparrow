package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/XYZ1024-alt/Sparrow/internal/lazyre"
	"github.com/XYZ1024-alt/Sparrow/internal/plugin"
	"github.com/XYZ1024-alt/Sparrow/internal/update"
)

// QoderCNID is the Qoder CN subscription's id.
const (
	QoderCNID     = "qoder-cn"
	cursorCLIMark = "cursor-agent"
)

var qoderAgents = []string{"qoder", QoderCNID}

// A migration's states (retained for API compatibility; built-in movers are removed).
const (
	MoveMoving  = "moving"
	MovePlugin  = "plugin"
	MovedBack   = "back"
	MoveFailed  = "failed"
	MoveRemoved = "removed"
)

// Migration is where one built-in's move stands.
type Migration struct {
	State     string          `json:"state"`
	Package   string          `json:"package,omitempty"`
	At        time.Time       `json:"at"`
	Err       string          `json:"error,omitempty"`
	Kept      json.RawMessage `json:"kept,omitempty"`
	Installed bool            `json:"installed,omitempty"`
	Host      string          `json:"host,omitempty"`
	Why       *MoveWhy        `json:"why,omitempty"`
}

// MoveWhy is why a move didn't go through.
type MoveWhy struct {
	Code string            `json:"code"`
	Args map[string]string `json:"args,omitempty"`
}

type moveError struct {
	why MoveWhy
	msg string
	err error
}

func (e *moveError) Error() string { return e.msg }
func (e *moveError) Unwrap() error { return e.err }

// WhyOf is the reason a move or plugin install failed, nil when unknown.
func WhyOf(err error) *MoveWhy {
	var me *moveError
	if errors.As(err, &me) {
		w := me.why
		return &w
	}
	return nil
}

var (
	errPluginOff   = errors.New("turned off in Plugins")
	errUpdateWaits = errors.New("the update waits for the plugins to be quiet")
)

type unaskedKey struct{}
type heldPlugin string

func (h heldPlugin) Error() string { return string(h) }

var (
	installPlugin = func(ctx context.Context, pkg, min string) error {
		found, older, held := pkg, false, false
		l, err := plugin.LoadNow()
		if err != nil {
			return err
		}
		for _, e := range l.Plugins {
			if plugin.PackageName(e.Spec) != pkg {
				continue
			}
			if e.Off {
				return fmt.Errorf("%s is %w", pkg, errPluginOff)
			}
			v := plugin.Version(e.Spec)
			if min == "" || !update.Newer(min, v) {
				return nil
			}
			if plugin.IsPath(e.Spec) {
				return heldPlugin(fmt.Sprintf("%s at %s is %s; moving needs %s or newer", pkg, e.Spec, v, min))
			}
			if plugin.Pinned(e.Spec) {
				return heldPlugin(fmt.Sprintf("%s is pinned at %s; moving needs %s or newer", pkg, e.Spec, min))
			}
			found, older = e.Spec, !plugin.IsGit(e.Spec)
			held = older && e.AutoUpdate == plugin.AutoUpdateOff
			if ctx.Value(unaskedKey{}) != nil && plugin.UpdateWaits(pkg, min) {
				return errUpdateWaits
			}
			break
		}
		if held {
			err = raisePlugin(ctx, pkg, min)
		} else if older {
			err = upgradePlugin(ctx, pkg)
		} else {
			_, err = addPlugin(ctx, found)
		}
		if err == nil {
			plugin.UpdateGoes(pkg)
		}
		if err == nil && min != "" {
			if v := plugin.Version(pkg); update.Newer(min, v) {
				return fmt.Errorf("%s %s is installed; moving needs %s or newer", pkg, v, min)
			}
		}
		return err
	}
	pluginProviders = plugin.Providers
	addPlugin       = plugin.Add
	upgradePlugin   = plugin.Upgrade
	raisePlugin     = plugin.InstallVersion
	addPluginExact  = plugin.AddExact
)

var unreachable = lazyre.New(`(?i)ConnectionRefused|ConnectionClosed|FailedToOpenSocket|ENOTFOUND|ETIMEDOUT|ECONNRESET|ECONNREFUSED|EAI_AGAIN|Unable to connect|network|no such host|dial tcp|i/o timeout|TLS handshake`)

func installFailed(pkg string, err error) error {
	var newest *plugin.NewestUnknownError
	if errors.As(err, &newest) || errors.As(err, new(*plugin.NoAnswerError)) || unreachable.MatchString(err.Error()) {
		return &moveError{MoveWhy{Code: "offline"}, "sparrow couldn't reach npm to install the plugin. Check the network or proxy, then try again.", err}
	}
	line := strings.TrimSpace(err.Error())
	if ls := strings.Split(line, "\n"); len(ls) > 1 {
		line = strings.TrimSpace(ls[len(ls)-1])
	}
	return &moveError{MoveWhy{Code: "install", Args: map[string]string{"line": line}}, fmt.Sprintf("npm couldn't install %s: %s", pkg, line), err}
}

// MoveCandidate is a built-in with accounts its plugin could run instead.
type MoveCandidate struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Package  string   `json:"package"`
	Accounts int      `json:"accounts"`
	Error    string   `json:"error,omitempty"`
	Why      *MoveWhy `json:"why,omitempty"`
}

// retiredPackages maps each retired built-in subscription id to its community plugin.
var retiredPackages = map[string]string{
	"antigravity":     "@magpie-community/opencode-antigravity-auth",
	CommandCodePlanID: "@magpie-community/opencode-commandcode-auth",
	"cursor":          "@magpie-community/opencode-cursor-auth",
	"devin":           "@magpie-community/opencode-devin-auth",
	"factory":         "@magpie-community/opencode-factory-auth",
	"grok":            "@magpie-community/opencode-grok-auth",
	"kiro":            "@magpie-community/opencode-kiro-auth",
	MiMoID:            "@magpie-community/opencode-mimo-auth",
	"qoder":           "@magpie-community/opencode-qoder-auth",
	QoderCNID:         "@magpie-community/opencode-qoder-auth",
	"workbuddy":       "@magpie-community/opencode-workbuddy-auth",
	WorkBuddyAIID:     "@magpie-community/opencode-workbuddy-auth",
	"zcode":           "@magpie-community/opencode-zcode-auth",
	"zed":             "@magpie-community/opencode-zed-auth",
}

func init() { plugin.SubscriptionPlugin = MovePackage }

var antigravityBuiltinForTest atomic.Int32

// AntigravityBuiltinForTest serves the built-in Antigravity again until the
// returned func runs.
func AntigravityBuiltinForTest() func() {
	antigravityBuiltinForTest.Add(1)
	var once sync.Once
	return func() { once.Do(func() { antigravityBuiltinForTest.Add(-1) }) }
}

// BuiltinRetired is whether magpie's built-in id is retired and served by a community plugin.
func BuiltinRetired(id string) bool {
	if id == "antigravity" && antigravityBuiltinForTest.Load() > 0 {
		return false
	}
	return retiredPackages[id] != ""
}

// PluginServes is whether the built-in id is served by its community plugin.
func PluginServes(id string) bool { return BuiltinRetired(id) }

// MovePackage is the community plugin package for a retired built-in id.
func MovePackage(id string) string { return retiredPackages[id] }

func Movable(string) bool                             { return false }
func MovableIDs() []string                            { return nil }
func MoveCandidates() []MoveCandidate                 { return nil }
func MigrationOf(string) (Migration, bool)            { return Migration{}, false }
func Moved(string) bool                               { return false }
func OnPlugins() []string                             { return nil }
func MovedOnto(string) []string                       { return nil }
func movingNow(string) bool                           { return false }
func movedAgent(string) bool                          { return false }
func MoveRetiring(context.Context) map[string]error   { return nil }
func HandOver(context.Context, bool) map[string]error { return nil }
func KeepRetiringMoved(context.Context)               {}

func Move(_ context.Context, id string) error {
	return fmt.Errorf("%s: built-in migration is removed; install the community plugin directly", id)
}

func Adopt(_ context.Context, id string) error {
	return fmt.Errorf("%s: built-in migration is removed; install the community plugin directly", id)
}

// PluginAgentGoing takes magpie out of an agent config added by a plugin before
// removing or turning off that plugin.
var PluginAgentGoing func(spec string) error

func agentGoing(name, left string) error {
	spec := installedSpec(name)
	if spec == "" || PluginAgentGoing == nil {
		return nil
	}
	if err := PluginAgentGoing(spec); err != nil {
		return fmt.Errorf("%s is left %s: sparrow couldn't put back its agent's config as it was (%w); switch the agent off sparrow first", name, left, err)
	}
	return nil
}

// RemovePlugin removes the plugin named and sets aside its model picks.
func RemovePlugin(ctx context.Context, name string) error {
	if err := agentGoing(name, "installed"); err != nil {
		return err
	}
	spec := installedSpec(name)
	ids, known := pluginRecordIDs(spec)
	pkg := plugin.PackageName(spec)
	if err := plugin.Remove(ctx, name); err != nil {
		return err
	}
	if spec == "" || !known {
		return nil
	}
	if err := setAside(pkg, ids); err != nil {
		return fmt.Errorf("%s is removed; its model picks were left in providers.json: %w", name, err)
	}
	return nil
}

// SetPluginOff turns the plugin named off, or back on.
func SetPluginOff(_ context.Context, name string, off bool) error {
	if off {
		if err := agentGoing(name, "on"); err != nil {
			return err
		}
	}
	return plugin.SetOff(name, off)
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func num(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

func ownUser(ls []savedLogin, agent, user string) string {
	for _, l := range ls {
		if l.Agent == agent && l.own() && l.User != "" {
			return l.User
		}
	}
	return user
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return filepath.Clean(a) == filepath.Clean(b)
}
