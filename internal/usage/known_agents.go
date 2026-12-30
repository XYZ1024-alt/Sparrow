package usage

import (
	"slices"
	"strings"
)

// DefaultKnownAgents is the static catalog of known coding agents and clients
// used to classify requests by User-Agent, label usage rows, and pick icons
// without requiring live agent config inspection.
func DefaultKnownAgents() []Known {
	return defaultKnownAgents
}

// KnownAgents returns magpie's known agents (built-in plus any plugin-provided).
func KnownAgents() []Known { return knownAgents() }

// FindKnownAgent looks up an agent by id or alias (case-insensitive).
func FindKnownAgent(q string) (Known, bool) {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return Known{}, false
	}
	for _, k := range knownAgents() {
		if strings.EqualFold(k.ID, q) {
			return k, true
		}
		for _, n := range k.Names {
			if strings.EqualFold(n, q) {
				return k, true
			}
		}
	}
	return Known{}, false
}

// AgentIcon returns the bundled icon name for agent id, or "generic" if unknown.
func AgentIcon(id string) string {
	if k, ok := FindKnownAgent(id); ok && k.Icon != "" {
		return k.Icon
	}
	return "generic"
}

var defaultKnownAgents = []Known{
	{ID: "claude", Name: "Claude Code", Icon: "claudecode-color", Names: []string{"claude", "cc", "claude-code"}, UA: []string{"claude-cli", "claude-code"}},
	{ID: "claude-desktop", Name: "Claude Desktop", Icon: "claude-color", Names: []string{"claude-desktop", "claude-app"}},
	{ID: "codex", Name: "Codex", Icon: "codex-color", Names: []string{"codex"}, UA: []string{"codex", "acp-extension-codex"}},
	{ID: "gemini", Name: "Gemini CLI", Icon: "geminicli-color", Names: []string{"gemini", "gemini-cli"}, UA: []string{"geminicli", "gemini-cli"}},
	{ID: "agy", Name: "Antigravity CLI", Icon: "antigravity-color", Names: []string{"agy", "antigravity-cli"}},
	{ID: "antigravity", Name: "Antigravity", Icon: "antigravity-color", Names: []string{"antigravity", "antigravity-app", "agy-app"}},
	{ID: "opencode", Name: "OpenCode", Icon: "opencode", Names: []string{"opencode"}, UA: []string{"opencode"}},
	{ID: "openchamber", Name: "OpenChamber", Icon: "openchamber", Names: []string{"openchamber", "chamber"}},
	{ID: "pi", Name: "Pi", Icon: "pi", Names: []string{"pi"}},
	{ID: "pi-desktop", Name: "PI-Desktop", Icon: "pi-desktop", Names: []string{"pi-desktop"}, UA: []string{"pi-desktop"}},
	{ID: "omp", Name: "omp", Icon: "omp", Names: []string{"omp", "oh-my-pi"}, UA: []string{"oh-my-pi"}},
	{ID: "cursor", Name: "Cursor CLI", Icon: "cursor", Names: []string{"cursor", "cursor-agent"}, UA: []string{"cursor"}},
	{ID: "copilot", Name: "Copilot CLI", Icon: "githubcopilot", Names: []string{"copilot", "gh-copilot"}, UA: []string{"copilot", "github-copilot"}},
	{ID: "copilot-app", Name: "GitHub Copilot", Icon: "copilot-app", Names: []string{"copilot-app"}, UA: []string{"github-app"}},
	{ID: "droid", Name: "Droid", Icon: "factory", Names: []string{"droid", "factory", "factory-droid"}, UA: []string{"factory-cli"}},
	{ID: "cline", Name: "Cline", Icon: "cline", Names: []string{"cline", "cline-cli"}, UA: []string{"cline"}},
	{ID: "qoder", Name: "Qoder", Icon: "qoder", Names: []string{"qoder"}},
	{ID: "qoder-cn", Name: "Qoder CN", Icon: "qoder", Names: []string{"qoder-cn"}},
	{ID: "grok", Name: "Grok", Icon: "grok", Names: []string{"grok", "grokbuild"}},
	{ID: "grok-app", Name: "Grok App", Icon: "grok", Names: []string{"grok-app", "grokapp"}},
	{ID: "zcode", Name: "ZCode", Icon: "zcode", Names: []string{"zcode", "z-code"}, UA: []string{"zcode"}},
	{ID: "workbuddy", Name: "WorkBuddy", Icon: "workbuddy-color", Names: []string{"workbuddy"}, UA: []string{"workbuddy"}},
	{ID: "workbuddy-ai", Name: "WorkBuddy AI", Icon: "workbuddy-color", Names: []string{"workbuddy-ai"}, UA: []string{"workbuddy-ai"}},
	{ID: "codebuddy", Name: "CodeBuddy", Icon: "codebuddy-color", Names: []string{"codebuddy", "codebuddy-code", "cbc"}, UA: []string{"codebuddy"}},
	{ID: "kimi", Name: "Kimi Code", Icon: "kimi", Names: []string{"kimi", "kimi-code", "kimi-cli"}, UA: []string{"kimicli", "kimi-code-cli"}},
	{ID: "kimi-code-desktop", Name: "Kimi Code Desktop", Icon: "kimi-code-desktop", Names: []string{"kimi-code-desktop"}, UA: []string{"kimi-code-desktop"}},
	{ID: "qwen", Name: "Qwen Code", Icon: "qwen-color", Names: []string{"qwen", "qwen-code", "qwen-cli"}, UA: []string{"qwencode"}},
	{ID: "minimax-code", Name: "MiniMax Code", Icon: "minimax-color", Names: []string{"minimax-code", "mcode"}, UA: []string{"minimax-code", "minimaxcode"}},
	{ID: "devin", Name: "Devin", Icon: "devin", Names: []string{"devin"}},
	{ID: "hermes", Name: "Hermes Agent", Icon: "hermes", Names: []string{"hermes", "hermes-agent"}, UA: []string{"hermes-agent"}},
	{ID: "zed", Name: "Zed", Icon: "zed", Names: []string{"zed"}, UA: []string{"zed"}},
	{ID: "vscode", Name: "VS Code", Icon: "vscode", Names: []string{"vscode"}},
	{ID: "goose", Name: "Goose", Icon: "goose", Names: []string{"goose"}, UA: []string{"goose"}},
	{ID: "crush", Name: "Crush", Icon: "crush", Names: []string{"crush"}, UA: []string{"crush"}},
	{ID: "dsh", Name: "DSH", Icon: "generic", Names: []string{"dsh"}},
	{ID: "alma", Name: "Alma", Icon: "generic", Names: []string{"alma"}},
	{ID: "dim", Name: "Dim", Icon: "dim-color", Names: []string{"dim", "dima", "dimcode-alpha"}},
	{ID: "dimcode", Name: "DimCode", Icon: "dim-color", Names: []string{"dimcode"}, UA: []string{"dimagent", "dimcode"}},
	{ID: "cindy", Name: "Cindy", Icon: "cindy", Names: []string{"cindy"}, UA: []string{"cindy"}},
	{ID: "stepcode", Name: "StepCode", Icon: "stepfun", Names: []string{"stepcode"}, UA: []string{"stepcode"}},
	{ID: "commandcode", Name: "Command Code", Icon: "commandcode", Names: []string{"commandcode", "command-code", "cmd"}, UA: []string{"command-code", "commandcode"}},
	{ID: "openclaw", Name: "OpenClaw", Icon: "openclaw", Names: []string{"openclaw"}},
	{ID: "openmausbot", Name: "OpenMausBot", Icon: "openmausbot-color", Names: []string{"openmausbot", "omb", "openmaus", "open-maus-bot"}},
	{ID: "catpaw", Name: "CatPaw", Icon: "catpaw", Names: []string{"catpaw"}},
	{ID: "liveagent", Name: "LiveAgent", Icon: "liveagent-color", Names: []string{"liveagent", "live-agent", "k-brain", "kbrain"}},
	{ID: "kirocrew", Name: "Kiro Crew", Icon: "generic", Names: []string{"kirocrew", "kiro-crew", "crew"}},
	{ID: "orca", Name: "Orca", Icon: "orca", Names: []string{"orca"}, UA: []string{"orca_desktop"}},
	{ID: "cherrystudio", Name: "Cherry Studio", Icon: "cherrystudio-color", Names: []string{"cherrystudio"}},
	{ID: "raycast", Name: "Raycast", Icon: "raycast", Names: []string{"raycast", "raycast-ai"}},
	{ID: "obsidian", Name: "Obsidian", Icon: "obsidian", Names: []string{"obsidian", "obsidian-copilot"}},
	{ID: "craft-agents", Name: "Craft Agents", Icon: "craft-agents-color", Names: []string{"craft-agents", "craft", "craftagents", "craft-agent"}},
	{ID: "t3code", Name: "T3 Code", Icon: "t3code", Names: []string{"t3code", "t3", "t3-code"}},
	{ID: "aionui", Name: "AionUi", Icon: "aionui", Names: []string{"aionui"}},
	{ID: "air", Name: "JetBrains Air", Icon: "air", Names: []string{"air", "jetbrains-air"}},
	{ID: "air-ide", Name: "Air (JetBrains IDEs)", Icon: "air", Names: []string{"air-ide"}},
	{ID: "aside", Name: "Aside", Icon: "aside", Names: []string{"aside"}},
	{ID: "astrbot", Name: "AstrBot", Icon: "astrbot", Names: []string{"astrbot"}},
	{ID: "atomcode", Name: "AtomCode", Icon: "atomcode", Names: []string{"atomcode"}, UA: []string{"atomcode"}},
	{ID: "avibe", Name: "Avibe", Icon: "avibe", Names: []string{"avibe", "vibe", "vibey", "avibe-os"}, UA: []string{"mistral-vibe"}},
	{ID: "empryo", Name: "Empryo", Icon: "empryo-color", Names: []string{"empryo", "soulforge"}},
	{ID: "fx", Name: "fx", Icon: "fx", Names: []string{"fx"}},
	{ID: "hanako", Name: "OpenHanako", Icon: "hanako", Names: []string{"hanako", "openhanako", "hana", "hanaagent"}, UA: []string{"hanaagent"}},
	{ID: "infinitary", Name: "Infinitary", Icon: "infinitary-color", Names: []string{"infinitary"}},
	{ID: "jcode", Name: "jcode", Icon: "jcode", Names: []string{"jcode"}},
	{ID: "juggler", Name: "Juggler", Icon: "juggler", Names: []string{"juggler"}},
	{ID: "kun", Name: "Kun", Icon: "kun", Names: []string{"kun"}},
	{ID: "lody", Name: "Lody", Icon: "lody", Names: []string{"lody"}, UA: []string{"lody"}},
	{ID: "miniq", Name: "miniQ", Icon: "miniq-color", Names: []string{"miniq"}},
	{ID: "morph", Name: "Mister Morph", Icon: "mistermorph-color", Names: []string{"morph", "mistermorph", "mister-morph"}},
	{ID: "mothx", Name: "MothX", Icon: "mothx", Names: []string{"mothx"}},
	{ID: "muse", Name: "Muse Code", Icon: "meta-color", Names: []string{"muse", "muse-code", "musecode"}, UA: []string{"muse-build", "muse-code"}},
	{ID: "nanobot", Name: "nanobot", Icon: "nanobot-color", Names: []string{"nanobot", "nanobot-ai"}},
	{ID: "newmax", Name: "NewMax", Icon: "generic", Names: []string{"newmax", "newmax-ai", "newmaxai"}},
	{ID: "nowledge-mem", Name: "Nowledge Mem", Icon: "nowledge-mem", Names: []string{"nowledge-mem"}},
	{ID: "openbot", Name: "OpenBot", Icon: "openbot", Names: []string{"openbot", "open-bot"}},
	{ID: "openpencil", Name: "OpenPencil", Icon: "generic", Names: []string{"openpencil", "open-pencil", "openpencil-desktop"}},
	{ID: "paimon", Name: "Paimon", Icon: "paimon", Names: []string{"paimon"}, UA: []string{"paimon/"}},
	{ID: "paseo", Name: "Paseo", Icon: "paseo", Names: []string{"paseo", "getpaseo"}},
	{ID: "pencil", Name: "Pencil", Icon: "generic", Names: []string{"pencil", "pen.dev", "pen-dev", "pendev"}},
	{ID: "penguin", Name: "PenguinHarness", Icon: "penguin-color", Names: []string{"penguin"}},
	{ID: "popagent", Name: "PopAgent", Icon: "popagent", Names: []string{"popagent", "pop-agent", "popagent-ai"}, UA: []string{"popagent"}},
	{ID: "qwenpaw", Name: "QwenPaw", Icon: "qwenpaw", Names: []string{"qwenpaw"}},
	{ID: "reasonix", Name: "Reasonix Studio", Icon: "reasonix-color", Names: []string{"reasonix", "reasonix-studio"}, UA: []string{"reasonix"}},
	{ID: "shelley", Name: "Shelley", Icon: "shelley-color", Names: []string{"shelley"}, UA: []string{"shelley"}},
	{ID: "snow", Name: "Snow CLI", Icon: "snow", Names: []string{"snow", "snow-cli", "snow-ai", "snow-app"}},
	{ID: "tinycast", Name: "Tinycast", Icon: "tinycast", Names: []string{"tinycast"}, UA: []string{"tinycast"}},
	{ID: "wox", Name: "Wox", Icon: "wox", Names: []string{"wox"}, UA: []string{"wox"}},
	{ID: "zoo-code", Name: "Zoo Code", Icon: "zoo-code", Names: []string{"zoo-code"}},
	{ID: "sparrow", Name: "sparrow", Icon: "sparrow", Names: []string{"sparrow"}, UA: []string{"sparrow"}},
	{ID: "curl", Name: "curl", Icon: "curl", Names: []string{"curl"}, UA: []string{"curl"}},
	{ID: "lobehub", Name: "LobeHub", Icon: "lobehub-color", Names: []string{"lobehub"}, UA: []string{"lobehub"}},
	{ID: "flowdown", Name: "FlowDown", Icon: "flowdown-color", Names: []string{"flowdown"}, UA: []string{"flowdown"}},
	{ID: "bob", Name: "Bob", Icon: "bob-color", Names: []string{"bob"}, UA: []string{"bob/"}},
	{ID: "kettu", Name: "Kettu", Icon: "kettu-color", Names: []string{"kettu"}, UA: []string{"kettu"}},
	{ID: "raft", Name: "Raft", Icon: "generic", Names: []string{"raft"}},
	{ID: "amp", Name: "Amp", Icon: "amp-color", Names: []string{"amp"}},
	{ID: "proval", Name: "Proval", Icon: "proval-color", Names: []string{"proval"}},
	{ID: "delta", Name: "Delta", Icon: "delta", Names: []string{"delta"}},
	{ID: "hindsight", Name: "Hindsight", Icon: "hindsight", Names: []string{"hindsight", "hindsight-agent"}, UA: []string{"hindsight"}},
}

var _ = slices.Contains[[]string]
