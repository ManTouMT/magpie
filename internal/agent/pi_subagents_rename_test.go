package agent

import (
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

func TestPiRenameFallbackProviderKeepsSubagentGone(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	noKeychain(t)

	piDir := filepath.Join(home, ".pi", "agent")
	writeFile(t, filepath.Join(piDir, "settings.json"), `{"packages":["npm:pi-subagents"]}`)

	first := provider.Provider{ID: "first", Name: "First", Chat: "http://127.0.0.1:1/v1", Key: "k1", Models: []string{"lead", "small"}}
	second := provider.Provider{ID: "second", Name: "Second", Chat: "http://127.0.0.1:1/v1", Key: "k2", Models: []string{"small"}}
	if err := provider.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(second); err != nil {
		t.Fatal(err)
	}

	a := pi(home)
	if err := a.Apply("model", "magpie/first/lead"); err != nil {
		t.Fatal(err)
	}
	if err := a.Apply("subagent", "magpie/first/small:high"); err != nil {
		t.Fatal(err)
	}

	// Remove small from first so sync falls back to second and remembers first/small:high.
	first.Models = []string{"lead"}
	if err := provider.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if got := a.Field("subagent").Get(); got != "magpie/second/small:high" {
		t.Fatalf("fallback subagent = %q, want magpie/second/small:high", got)
	}
	if got := a.Field("subagent").Gone(); got != "magpie/first/small:high" {
		t.Fatalf("remembered gone = %q, want magpie/first/small:high", got)
	}

	// Renaming the fallback provider must keep the remembered original pick.
	if _, err := RenameProvider("second", "backup"); err != nil {
		t.Fatal(err)
	}
	a = pi(home)
	if got := a.Field("subagent").Get(); got != "magpie/backup/small:high" {
		t.Fatalf("after rename subagent = %q, want magpie/backup/small:high", got)
	}
	if got := a.Field("subagent").Gone(); got != "magpie/first/small:high" {
		t.Fatalf("after rename remembered gone = %q, want magpie/first/small:high", got)
	}

	// Restoring small on first brings subagent back to magpie/first/small:high.
	first.Models = []string{"lead", "small"}
	if err := provider.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := a.Sync(); err != nil {
		t.Fatal(err)
	}
	if got := a.Field("subagent").Get(); got != "magpie/first/small:high" {
		t.Fatalf("restored subagent = %q, want magpie/first/small:high", got)
	}
}
