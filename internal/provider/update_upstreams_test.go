package provider

import (
	"slices"
	"testing"

	"github.com/XYZ1024-alt/Sparrow/internal/update"
)

// The other magpies an update is asked of are the Remote sparrows switched
// on, each address once, with their keys; nothing else.
func TestUpdateUpstreamsAreRemoteMagpies(t *testing.T) {
	azureHome(t)
	for _, p := range []Provider{
		{ID: "nas", Name: "NAS", Preset: RemoteMagpiePreset, Anthropic: "http://nas.local:3425", Chat: "http://nas.local:3425/v1",
			Addresses: []string{"http://NAS.local:3425/", "http://100.64.0.7:3425/v1"}, Key: "sk-sparrow-nas"},
		{ID: "off", Name: "Off", Preset: RemoteMagpiePreset, Anthropic: "http://off.local:3425", Key: "sk-sparrow-off", Off: true},
		{ID: "keys", Name: "Keys", Preset: RemoteMagpiePreset, Chat: "http://studio.local:3425/v1",
			Keys: []KeyAccount{{Name: "a", Key: "sk-sparrow-old", Off: true}, {Name: "b", Key: "sk-sparrow-b"}}},
		{ID: "openrouter", Name: "OpenRouter", Chat: "https://openrouter.ai/api/v1", Key: "sk-or"},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	got := update.Upstreams()
	want := []update.Upstream{
		{Root: "http://nas.local:3425", Key: "sk-sparrow-nas"},
		{Root: "http://100.64.0.7:3425", Key: "sk-sparrow-nas"},
		{Root: "http://studio.local:3425", Key: "sk-sparrow-b"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
