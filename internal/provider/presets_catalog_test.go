package provider

import (
	"slices"
	"testing"
)

func TestPresetsCatalogCurated(t *testing.T) {
	list := Presets()
	var relays []string
	ids := map[string]bool{}
	for _, pr := range list {
		ids[pr.ID] = true
		if pr.Kind == KindRelay {
			relays = append(relays, pr.ID)
		}
	}
	if !slices.Equal(relays, []string{"openrouter", "siliconflow"}) {
		t.Fatalf("catalog relays = %v, want [openrouter siliconflow]", relays)
	}
	for _, want := range []string{"anthropic", "openai", "google", VertexPreset, "deepseek", "xai", "moonshot", "zhipu", "minimax", "qwen", "volcengine", "tencent-cloud", "mistral", "bedrock", AzurePreset, "ollama", "lmstudio", LlamaCppPreset} {
		if !ids[want] {
			t.Errorf("catalog missing %q", want)
		}
	}
	for _, hidden := range []string{"vercel", "aihubmix", "302ai", "yylx", "packyapi", "bailian-decision", "qwen-token-plan"} {
		if ids[hidden] {
			t.Errorf("catalog should omit %q", hidden)
		}
		if Preset(hidden) == nil {
			t.Errorf("Preset(%q) should still resolve for existing saved providers", hidden)
		}
	}
}
