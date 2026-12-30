# <img src="build/icon/sparrow-logo.svg" width="320" alt="Sparrow">

Multi-protocol local LLM gateway with Desktop GUI (Wails), Web UI, TUI, and CLI.

## Included Components

- **Gateway**: OpenAI Chat / Responses, Anthropic Messages, and Gemini translation, streaming, failover, routing groups, and API key access control (`internal/gateway`, `internal/access`, `internal/routes`)
- **Providers & Subscriptions**: API-key providers, Claude / Codex / Copilot / Gemini subscription support, and OpenCode / pi plugin host (`internal/provider`, `internal/plugin`, `internal/middleware`)
- **Usage**: Request tracking, quota views, and local agent log accounting (`internal/usage`, `internal/usageapi`, `internal/sessions`)
- **Interfaces**: Desktop GUI (`internal/gui`), Web UI, TUI (`internal/tui`), and CLI (`internal/cli`)

## Build

```sh
# Terminal-only (CLI + TUI + Web UI)
make cli

# Desktop GUI + CLI
make build
```

## License

[MIT](LICENSE) — derived from [yetone/magpie](https://github.com/yetone/magpie).
Third-party notices are listed in [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
