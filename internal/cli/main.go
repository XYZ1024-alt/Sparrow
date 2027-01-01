// Package cli is magpie's command line: every command, and the app, tray
// and TUI it opens (the root's main.go only calls Main).
package cli

import (
	"context"
	"errors"
	fmt "github.com/XYZ1024-alt/Sparrow/internal/termsafe/termfmt"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/XYZ1024-alt/Sparrow/internal/appdir"
	"github.com/XYZ1024-alt/Sparrow/internal/applog"
	"github.com/XYZ1024-alt/Sparrow/internal/catalog"
	"github.com/XYZ1024-alt/Sparrow/internal/claudecode"
	"github.com/XYZ1024-alt/Sparrow/internal/claudetui"
	"github.com/XYZ1024-alt/Sparrow/internal/codexrelay"
	"github.com/XYZ1024-alt/Sparrow/internal/gateway"
	"github.com/XYZ1024-alt/Sparrow/internal/netproxy"
	"github.com/XYZ1024-alt/Sparrow/internal/notices"
	"github.com/XYZ1024-alt/Sparrow/internal/plugin"
	"github.com/XYZ1024-alt/Sparrow/internal/pluginrt"
	"github.com/XYZ1024-alt/Sparrow/internal/proc"
	"github.com/XYZ1024-alt/Sparrow/internal/provider"
	"github.com/XYZ1024-alt/Sparrow/internal/sessions"
	"github.com/XYZ1024-alt/Sparrow/internal/settings"
	"github.com/XYZ1024-alt/Sparrow/internal/termsafe"
	"github.com/XYZ1024-alt/Sparrow/internal/tui"
	"github.com/XYZ1024-alt/Sparrow/internal/tuihelper"
	"github.com/XYZ1024-alt/Sparrow/internal/tuitools"
	"github.com/XYZ1024-alt/Sparrow/internal/update"
	stats "github.com/XYZ1024-alt/Sparrow/internal/usage"
)

// version is the root main package's, set at build time
// (-ldflags "-X main.version=…") and handed over by Main.
var version = "dev"

// mainUsage is usage as this build has it: magpie drive's line only in a
// build with a Google client (davsync.GDriveAvailable).
func mainUsage() string { return usage }

const usage = `sparrow — local AI gateway, provider pool, and usage hub

  sparrow                          open the app: a window plus a menu bar icon
  sparrow tray                     start in the menu bar only
  sparrow panel                    open the menu bar icon's quick panel, or close it
  sparrow autostart [on|off]       open sparrow (in the menu bar) when you log in, or say whether it does
  sparrow tui                      open sparrow in the terminal (providers, routing, usage)
  sparrow web [--addr host:port] [--lan] [--no-open] [--tls-cert <file> --tls-key <file>]
                                   the app's window in a browser, with the gateway
                                   a new key each run, signed in until the next; SPARROW_WEB_KEY (16+ letters, digits, - . _ ~) keeps one, signed in for 400 days
                                   behind a reverse proxy, SPARROW_WEB_URL=https://<the page there> prints the link through it
                                   --tls-cert/--tls-key: the page and the gateway over https:// to other computers
  sparrow <command> --help         what a command takes; -h or --help anywhere does nothing else
  sparrow data [move <folder>|move --home]   where sparrow keeps its files and cache, and moving them to another disk

  sparrow providers                list your providers: host, key, models
  sparrow presets                  the vendors sparrow knows: add one with just a key
  sparrow provider add <preset> <key|-> e.g. sparrow provider add deepseek sk-…
  sparrow provider add <name> k=v…      a custom vendor (sparrow provider for the fields)
  sparrow provider key|models|test|rm <id>
  sparrow provider fallback <id> <provider/model>…   use these when it's out of quota or down
  sparrow import [-y] <link>       add the provider a sparrow://import?… link describes
  sparrow models [<agent>]         every model sparrow serves, as provider/model
  sparrow model name <provider/model> <name>|--reset       the name a model goes by, everywhere
  sparrow model efforts <provider/model> <l>,<l>|--reset   the reasoning levels a model offers (sparrow model help)
  sparrow model api <provider/model> chat|responses|anthropic|gemini|auto   the API a model is asked on
  sparrow groups                   routing groups: several models served as one, group/<id>
  sparrow group add <name> models=<m1>,<m2> [routing=smart|order|rotate|usage|pace|weight|free|fast|cheap|drain|pace-drain|expiring|free-cheap|fit] [stays=auto|session|turn|off]
  sparrow group <id> | set <id> k=v… | rm <id>   show, change or remove one (sparrow group help for more)
  sparrow accounts [agent] [--json]  every subscription sparrow knows, with each one's allowance used and when it resets
  sparrow accounts add <agent>     sign in to one more Claude, ChatGPT or Google (Gemini CLI) subscription
  sparrow accounts add copilot [--host <name>.ghe.com]   one more Copilot account, on github.com or an enterprise's GHE.com
  sparrow accounts discovery [on|off]   read agents' sign-ins (default on; SPARROW_NO_ACCOUNTS=1 disables too)
  sparrow accounts import <codex|claude|antigravity|factory|<plugin>> <file>... [--yes]   bring in accounts from other tools' files
  sparrow accounts export <codex|claude> [<email>...] [--format sub2api|cliproxyapi] [--to <folder>] [--yes]   export accounts (0600)
  sparrow accounts switch <agent> <email|name>   switch the active account
  sparrow accounts refresh         renew the saved ChatGPT and Claude sign-ins now
  sparrow accounts alias <agent> <email> [<name>|--clear]   a name of your own for an account
  sparrow claude-code [install [--yes]|remove]   the Claude Code a Claude subscription runs
  sparrow plugin [add <package>|rm|update|on|off|login <provider>|logout <provider>]
                                   OpenCode provider plugins and pi packages: subscriptions and JS middleware

  sparrow serve [--web[=host:port]] [--tls-cert <file> --tls-key <file>]
                                   run the gateway alone (the app runs it too); --web serves sparrow web's page too
  sparrow daemon [install|uninstall|start|stop|restart|status]
                                   sparrow serve as a service of yours (systemd --user on Linux, launchd on macOS)
  sparrow healthcheck [--addr host:port]   exit 0 when the gateway answers
  sparrow status [--json] [--addr host:port]   which sparrow serves the gateway
  sparrow lan [on|off]             share the gateway with other computers on this network, or keep it on loopback
  sparrow heap|cpu|goroutines [<file>]   profiles of the running sparrow
  sparrow doctor [--json] [--accounts]   diagnose gateway, providers, accounts, keys, models and usage log
  sparrow log [--path] [-n N] [-f]  where sparrow's logs are
  sparrow gateway-key list|add <name> [--read-only]|rotate <id> [--key -]|remove <id>   manage gateway keys
  sparrow tools [<name>]           the tools sparrow's MCP servers expose
  sparrow tool <name> [--<param> <value>…] [<words>] [-o <file|folder>] [--json]   call a tool through the running sparrow
  sparrow usage [today|7d|30d|all]  tokens and cost per agent, model and subscription account (30d)
  sparrow usage --csv [today|7d|30d|all]   every request as CSV
  sparrow route <route id> [--json] [--accounts]   inspect why a request routed where it did
  sparrow quota [<provider>] [--json]  what is left of every subscription, plan and key balance
  sparrow quota wait|history       wait for quota or view quota history
  sparrow statusline [<provider|account>]   one line for Claude Code's status line
  sparrow sync                     refresh the model catalog and vendor model lists
  sparrow settings [list|get <key>|set <key> <value>|reset <key>] [--json]   read and set sparrow settings
  sparrow update [check] [--proxy <url>] [--mirror <prefix>] [--addr host:port] [--force]   update sparrow
  sparrow licenses                 third-party notices
`

var (
	bold  = lipgloss.NewStyle().Bold(true)
	muted = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#8B8F98", Dark: "#7C8290"})
	faint = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#C4C7CE", Dark: "#4A4F5A"})
	green = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0F9D58", Dark: "#7EE2A8"})
)

// Main runs magpie with os.Args, at the version the build was stamped with.
func Main(v string) {
	version, catalog.Build = v, v
	log.SetOutput(applog.Stderr())
	if len(os.Args) > 1 && os.Args[1] == tuihelper.Command {
		// internal: a plugin's terminal for an agent's interactive mode. It
		// runs before magpie reads its environment: the plugin starts it
		// with the agent's HOME (an account's own), where magpie has no
		// folders and makes none
		if err := tuihelper.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "sparrow:", termsafe.Text(err.Error()))
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == tuitools.Command {
		// internal: the tool server an agent a plugin drives starts (the
		// MCP server tui-helper names). Like the helper, it runs with the
		// agent's HOME, where magpie makes nothing
		if err := tuitools.RunMCP(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "sparrow:", termsafe.Text(err.Error()))
			os.Exit(1)
		}
		os.Exit(0)
	}
	// before anything reads or writes a file: no home, or a relative one,
	// would put the agents' configs and magpie's keys under the working
	// folder. What needs no file still answers (magpie version in a
	// container or a script without HOME): run makes magpie's folders first.
	ignored, err := appdir.CheckEnv()
	if err != nil {
		if len(os.Args) > 1 {
			switch os.Args[1] {
			case "-v", "--version", "version":
				fmt.Println("sparrow", version)
				return
			case "-h", "--help", "help":
				fmt.Print(mainUsage())
				return
			case "licenses":
				fmt.Print(notices.Text)
				return
			}
		}
		fmt.Fprintln(os.Stderr, "sparrow:", err)
		os.Exit(1)
	}
	// moved to a disk that isn't connected: never an empty magpie in its place
	unreachableStop(os.Args[1:])
	slices.Sort(ignored)
	for _, v := range ignored {
		fmt.Fprintf(os.Stderr, "sparrow: ignoring %s: not an absolute path (the programs sparrow starts still get it)\n", v)
	}
	if provider.TookOpenedURL(os.Args[1:]) {
		// Claude Code, signing in for magpie, handed over the page to open
		return
	}
	endProbesOnSignal()
	gateway.Version = version
	plugin.SparrowVersion = version
	netproxy.Install()
	update.GUI = hasGUI
	err = run(os.Args[1:])
	proc.EndProbes() // a CLI still being asked something isn't left to init
	sessions.Saved() // the session index kept, for the next run
	if err != nil {
		// a command with exit codes of its own (quota wait) says which
		code := 1
		var e exitError
		if errors.As(err, &e) {
			code = e.code
		}
		if msg := err.Error(); msg != "" {
			fmt.Fprintln(os.Stderr, "sparrow:", termsafe.Text(msg))
		}
		exit(code)
	}
	exit(0)
}

// exit ends magpie with code, every plugin host it started ended and
// waited for first: a host whose stdin closes leaves only once its calls
// are answered, and one still asking a browser-backed plugin for its
// models outlived the command that started it, its Chrome profiles held
// (#7146).
func exit(code int) {
	endHosts()
	provider.FlushQuotaHistory()                    // readings a command noted, not yet written
	provider.FlushServed()                          // and the answers a gateway it ran noted
	provider.FlushClientShapes()                    // and the headers its agents' requests went with
	applog.Ended(fmt.Sprintf("exit code %d", code)) // the app's run, when this is one
	endProcess(code)
}

// runTUI runs the TUI, which quits on Ctrl+C and SIGTERM itself once it
// has started; it asks CLIs first, and a signal then ends those.
func runTUI() error {
	// the terminal closing (SIGHUP) drains the gateway it serves first
	defer stopGatewayOnSignal(tuiStop)()
	return tuiRun(ownSignals)
}

func tuiCmd(args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("sparrow tui: unknown %q · sparrow tui", args[0])
	}
	return runTUI()
}

// tuiRun is tui.Run; a var so tests can stand in for it.
var tuiRun = tui.Run

// tuiStop is tui.StopGateway; a var so tests can stand in for it.
var tuiStop = tui.StopGateway

// startUp brings the files magpie and its agents keep up to what this
// magpie reads, before a command that may read them; a var so a test can
// tell it ran.
var startUp = func() {
	// started by an update, the magpie it replaces goes first: the moves
	// below write the files it may still be writing
	update.AwaitPredecessor()
	makeDirs()
	settings.Migrate()
	// every built-in plugin starts on (plugins.yml), on a new install too
	if _, err := pluginrt.Settle(); err != nil {
		fmt.Fprintf(os.Stderr, "sparrow: plugins.yml: %v\n", err)
	}
	// the folder is there now: no other account may open it
	appdir.KeepPrivate()
	// nor put another program in this one's place
	update.KeepProgram()
	if _, err := pluginrt.Refresh(); err != nil {
		fmt.Fprintf(os.Stderr, "sparrow: plugins.yml: %v\n", err)
	}
	// a vendor's keys saved a provider each ("NVIDIA #001"…) are one
	// provider with those keys, before anything lists them
	if _, err := provider.FoldCopies(); err != nil {
		fmt.Fprintf(os.Stderr, "sparrow: providers.json: %v\n", err)
	}
	// what was picked by a provider's id before it was renamed or folded
	// names it by the one it has now (#8934)
	if err := provider.HealRenamed(); err != nil {
		fmt.Fprintf(os.Stderr, "sparrow: renamed providers: %v\n", err)
	}
	// Settings' search fetch, which turned DeepSeek's native web tools on
	// before they had a switch of their own, turns that switch on once
	// (#9689)
	if _, err := provider.CarryNativeFetch(); err != nil {
		fmt.Fprintf(os.Stderr, "sparrow: DeepSeek web fetch: %v\n", err)
	}
}

// servesPages is whether magpie run with args serves plugins' pages,
// and so runs the services they talk to (plugin.ServePages): the app,
// tray, web, serve and the TUI do; a command that does its work and
// ends doesn't.
func servesPages(args []string) bool {
	if len(args) == 0 {
		return true
	}
	if strings.HasPrefix(strings.ToLower(args[0]), "sparrow:") {
		return hasGUI
	}
	switch args[0] {
	case "tui", "web", "serve", "tray", "app", "gui", "panel", "-Embedding":
		return true
	}
	return false
}

func run(args []string) error {
	// a command that saved a provider or a group ends with the agents'
	// files written, which its save no longer waits for; and a test's run
	// leaves catalog.Changed as it found it
	was := catalog.Changed
	// a command that does its work and ends asks no plugin for its list
	// in the background: that ask started a plugin host the command left
	// behind as it exited, beside the running gateway's (#7146)
	listed := plugin.ListInBackground(servesPages(args))
	// nor does it leave a new catalog's prices to be asked behind it
	aside := stats.PricesAside(servesPages(args))
	defer func() {
		catalog.Changed = was
		plugin.ListInBackground(listed)
		stats.PricesAside(aside)
	}()
	// before anything is read, moved or started: --help on any command
	// prints its usage and does nothing else
	if helpAsked(args) {
		fmt.Println(strings.TrimRight(helpFor(args), "\n"))
		return nil
	}
	// nor is a flag no command takes ever read as a name, a key or a
	// model: `magpie gateway-key add --readonly` made a full-access key
	// named "--readonly" (#8932)
	if f := strayFlag(args); f != "" {
		return fmt.Errorf("unknown flag %s: nothing was changed\n\n%s", f, strings.TrimRight(helpFor(args), "\n"))
	}
	// nor is anything for the version or the notices: startUp read the
	// providers, which started a plugin host beside the running gateway's
	// (#7146)
	if len(args) > 0 {
		switch args[0] {
		case "-v", "--version", "version":
			fmt.Println("sparrow", version)
			return nil
		case "help":
			fmt.Print(mainUsage())
			return nil
		case "licenses":
			fmt.Print(notices.Text)
			return nil
		}
	}
	if len(args) > 0 && args[0] == "healthcheck" {
		return healthcheck(args[1:]) // every few seconds in a container: nothing else
	}
	if len(args) > 0 && args[0] == "heap" {
		// the running magpie's heap profile: asks it, and moves nothing here
		return heapCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "lan" {
		// Share on local network: the setting, which the serving gateway
		// follows, nothing else
		return lanCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "cpu" {
		// the running magpie's CPU profile: asks it, and moves nothing here
		return cpuCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "goroutines" {
		// the running magpie's goroutines: asks it, and moves nothing here
		return goroutinesCmd(args[1:])
	}
	if len(args) > 0 && args[0] == "doctor" {
		// what the running magpie finds of its own setup: asks it, and
		// changes no file
		return doctorCmd(args[1:])
	}
	if len(args) > 0 && (args[0] == "log" || args[0] == "logs") {
		// where magpie's logs are, and the app log's last lines: reads
		// files, and moves nothing
		return logCmd(args[1:])
	}
	if len(args) > 1 && (args[0] == "accounts" || args[0] == "account") && args[1] == "discovery" {
		return accountsDiscoveryCmd(args[2:])
	}
	// what an agent starts for each session or message talks to the
	// running gateway and nothing else: the moves below list every
	// provider and account, which starts the plugin host and asks claude,
	// cursor-agent and devin who is signed in — five processes and a
	// Claude /usage for each Claude Code session's image MCP (#3318)
	if len(args) > 0 {
		switch args[0] {
		case "claude-mcp-helper": // internal: stdio MCP subprocess spawned by Claude Code
			return tuitools.RunMCP(args[1:])
		case claudetui.Command: // internal: Claude Code's interactive mode for the bridge
			// it ends its Claude Code and removes its files on SIGINT,
			// SIGTERM and SIGHUP itself: magpie dying of the signal first
			// left them behind
			leaveSignals()
			return claudetui.Run(args[1:])
		case claudetui.StatusCommand: // internal: the status line of the bridge's Claude Code
			return claudetui.RunStatus(args[1:])
		case "statusline":
			return statuslineCmd(args)
		case codexrelay.Command: // internal: what a quitting magpie leaves for Codex's open threads
			return codexrelay.Main(args[1:], gateway.CodexRelay())
		case "data": // where magpie's files are, and moving them: before anything is made in them
			return dataCmd(args[1:])
		}
	}
	// magpie serve beside another magpie serving the gateway (the app, a
	// service, the copy an update left) waits for the port before it moves
	// or starts anything, rather than doing it all to fail to bind (#4938)
	if len(args) > 0 && args[0] == "serve" && plainServe(args[1:]) {
		from := serveProgram()
		awaitGatewayFree(gatewayFreeEvery)
		if from.updatedWaiting() {
			return nil
		}
	}
	// a command that serves no pages starts a plugin host beside the
	// app's, whose page services it leaves to the app (#5187)
	plugin.ServePages(servesPages(args))
	// the app started again to move magpie's folders (Settings › General)
	if servesPages(args) {
		movePending()
	}
	startUp()
	gateway.WhileServing = append(gateway.WhileServing, func(ctx context.Context) {
		provider.KeepTimedOffWoken(ctx, nil)
	})
	gateway.WhileServing = append(gateway.WhileServing, claudecode.KeepCurrent)
	if len(args) == 0 {
		if hasGUI {
			return runOpened()
		}
		gateway.Serves = "tui"
		return runTUI()
	}
	// a sparrow:// link the system handed over (Windows, Linux): the app
	// opens it for the user to confirm
	if strings.HasPrefix(strings.ToLower(args[0]), "sparrow:") {
		if !hasGUI {
			return importCmd(args)
		}
		return runGUI(false, args[0])
	}
	// how this process was started, for the Routing page of another magpie on
	// this computer to name the one that serves the gateway (#2606)
	switch args[0] {
	case "tui", "web", "serve", "tray":
		gateway.Serves = args[0]
	case "app", "gui", "panel", "-Embedding":
		gateway.Serves = "app"
	}
	switch args[0] {
	case "tui":
		return tuiCmd(args[1:])
	case "web":
		return webCmd(args[1:])
	case "app", "gui":
		// `magpie gui settings`: the window on that tab, as a restart to
		// update from it comes back (update.RelaunchArgs)
		if len(args) > 1 {
			return runWindow(args[1])
		}
		return runGUI(true, "")
	case "tray":
		return runGUI(false, "")
	case "-Embedding":
		// Windows starting magpie for a click on one of its notifications
		// (a usage alert, #368) left in the Action Center after it quit:
		// the window, on the Usage page
		return runWindow("usage")
	case "panel":
		return runPanel()
	case "autostart":
		return autostartCmd(args[1:])
	case "daemon":
		return daemonCmd(args[1:])
	case "-h", "--help", "help":
		fmt.Print(mainUsage())
		return nil
	case "sync":
		return refreshLive(context.Background())
	case "import":
		return importCmd(args[1:])
	case "providers":
		return providers()
	case "presets":
		return presets()
	case "provider":
		return providerCmd(args)
	case "models":
		return models(args[1:])
	case "model":
		return modelCmd(args[1:])
	case "groups":
		return groups()
	case "group":
		return groupCmd(args)
	case "serve":
		return serveCmd(args[1:])
	case "gateway-key":
		return gatewayKeys(args)
	case "accounts", "account":
		return accountsCmd(args)
	case "usage":
		return usageCmd(args)
	case "route":
		return routeCmd(args[1:])
	case "quota", "quotas":
		return quotaCmd(args)
	case "status":
		return statusCmd(args[1:])
	case "update":
		return updateCmd(args)
	case "plugin", "plugins":
		return pluginCmd(args)
	case "claude-code":
		return claudeCodeCmd(args[1:])
	case "settings":
		return settingsCmd(args[1:])
	}
	return fmt.Errorf("unknown command %q\n\n%s", args[0], mainUsage())
}

func tilde(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + p[len(home):]
	}
	return p
}

func pad(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}
