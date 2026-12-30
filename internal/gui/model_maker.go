package gui

import (
	"strings"

	"github.com/XYZ1024-alt/Sparrow/internal/catalog"
)

var makerByFamily = []struct{ prefix, icon string }{
	{"claude", "claude-color"},
	{"gpt", "openai"}, {"o1", "openai"}, {"o3", "openai"}, {"o4", "openai"}, {"codex", "openai"},
	{"gemini", "gemini-color"}, {"gemma", "gemini-color"},
	{"deepseek", "deepseek-color"},
	{"grok", "xai"},
	{"kimi", "kimi"}, {"moonshot", "kimi"},
	{"glm", "zhipu-color"},
	{"qwen", "qwen-color"}, {"qwq", "qwen-color"},
	{"mistral", "mistral-color"}, {"codestral", "mistral-color"}, {"devstral", "mistral-color"}, {"magistral", "mistral-color"},
	{"minimax", "minimax-color"},
	{"mimo", "mimocode"}, {"xiaomi", "mimocode"},
	{"step", "stepfun"},
}

var makerByVendor = map[string]string{
	"anthropic": "claude-color", "openai": "openai", "google": "gemini-color", "deepseek": "deepseek-color", "xai": "xai",
	"moonshotai": "kimi", "moonshot": "kimi", "zai": "zhipu-color", "qwen": "qwen-color", "mistral": "mistral-color", "minimax": "minimax-color",
}

func modelIcon(modelID string) string {
	id := strings.ToLower(modelID)
	if _, rest, ok := strings.Cut(id, "/"); ok {
		id = rest
	}
	for _, f := range makerByFamily {
		if strings.HasPrefix(id, f.prefix) {
			return f.icon
		}
	}
	if rest, ok := catalog.Unprofiled(id); ok {
		id = rest
	}
	vendor, _, _ := strings.Cut(id, ".")
	return makerByVendor[vendor]
}

// modelMaker is the logo of a model's maker, known by its id else by its name.
func modelMaker(id, name string) string {
	if m := modelIcon(id); m != "" || name == "" {
		return m
	}
	return modelIcon(name)
}
