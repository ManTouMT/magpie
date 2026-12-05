package agent

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"gopkg.in/yaml.v3"
)

func TestDshPutProvidersRegroupKeepsHandMaxTokens(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	providers := &yaml.Node{Kind: yaml.MappingNode}
	m := catalog.Model{ID: "relay/example", Name: "Example", Context: 200000, Output: 100000}
	if err := dshPutProviders(providers, true, []catalog.Model{m}, srv.URL); err != nil {
		t.Fatal(err)
	}
	modelNode := func(route string) *yaml.Node {
		t.Helper()
		ms := yamlKey(yamlKey(providers, route), "models")
		if ms == nil || len(ms.Content) != 1 || yamlKey(ms.Content[0], "id").Value != m.ID {
			t.Fatalf("model %s missing under route %s", m.ID, route)
		}
		return ms.Content[0]
	}

	// Simulate the user typing a custom maxTokens into cordis.patch.yml.
	yamlSetKey(modelNode(dshRouteOf(m)), "maxTokens", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: "12000"})
	if err := dshPutProviders(providers, true, []catalog.Model{m}, srv.URL); err != nil {
		t.Fatal(err)
	}
	if got := yamlKey(modelNode(dshRouteOf(m)), "maxTokens"); got == nil || got.Value != "12000" {
		t.Fatalf("ordinary sync maxTokens = %v, want 12000", got)
	}

	// Toggle "Provider before model names" so the route key changes from magpie to magpie-by-relay.
	m.Heading = "Relay"
	m.HeadingKey = "relay"
	if err := dshPutProviders(providers, true, []catalog.Model{m}, srv.URL); err != nil {
		t.Fatal(err)
	}
	if got := yamlKey(modelNode(dshRouteOf(m)), "maxTokens"); got == nil || got.Value != "12000" {
		t.Fatalf("regrouped sync maxTokens = %v, want 12000", got)
	}
}
