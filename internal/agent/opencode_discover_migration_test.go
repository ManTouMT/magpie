package agent

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/provider"
)

func TestOpenCodeDiscoverMigrationKeepsUserModelFields(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	noKeychain(t)

	if err := provider.Save(provider.Provider{
		ID:     "relay",
		Name:   "Relay",
		Chat:   "http://127.0.0.1:1/v1",
		Key:    "k1",
		Models: []string{"m1"},
	}); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(home, ".config", "opencode", "opencode.json")
	writeFile(t, cfgPath, `{}`)

	// Seed an OpenCode 2.0.4 listed-mode model block with user edits.
	pure := map[string]any{
		"models": map[string]any{
			"relay/m1": map[string]any{
				"name":    "Relay / m1",
				"package": "@ai-sdk/openai",
				"limit":   map[string]any{"context": float64(131072), "output": float64(16384)},
			},
		},
	}
	edited := map[string]any{
		"models": map[string]any{
			"relay/m1": map[string]any{
				"name":    "My daily model",
				"package": "aisdk:@ai-sdk/openai-compatible",
				"limit":   map[string]any{"context": float64(65536), "output": float64(8000)},
			},
		},
	}
	if err := edit.SetJSON(cfgPath, edit.KV{Path: openCodeNativeKey, Value: edited}); err != nil {
		t.Fatal(err)
	}
	// kept simulates openCodeNativeKept, which preserves limit.output but resets other fields.
	kept := map[string]any{
		"models": map[string]any{
			"relay/m1": map[string]any{
				"name":    "Relay / m1",
				"package": "@ai-sdk/openai",
				"limit":   map[string]any{"context": float64(131072), "output": float64(8000)},
			},
		},
	}

	f := ocFile{path: cfgPath, two: true}
	if err := f.modelsLeft(openCodeNativeKey, kept, pure, false); err != nil {
		t.Fatal(err)
	}

	raw, ok := edit.GetJSONRaw(cfgPath, openCodeNativeKey+".models")
	if !ok {
		t.Fatal("models override was removed")
	}
	var got map[string]map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	m := got["relay/m1"]
	if m["name"] != "My daily model" {
		t.Fatalf("name = %v, want My daily model", m["name"])
	}
	if m["package"] != "aisdk:@ai-sdk/openai-compatible" {
		t.Fatalf("package = %v, want aisdk:@ai-sdk/openai-compatible", m["package"])
	}
	lim, _ := m["limit"].(map[string]any)
	if lim["context"] != float64(65536) || lim["output"] != float64(8000) {
		t.Fatalf("limit = %v, want context:65536 output:8000", lim)
	}
}
