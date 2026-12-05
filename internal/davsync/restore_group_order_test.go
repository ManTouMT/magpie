package davsync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/backup"
	"github.com/yetone/magpie/internal/provider"
)

func TestUndoClearsGroupOrderWhenSnapshotHadDefaultOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	if err := provider.Save(provider.Provider{ID: "a", Name: "A", Chat: "http://127.0.0.1:1/v1", Key: "k", Models: []string{"m"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "alpha", Name: "Alpha", Members: []string{"a/m"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{ID: "beta", Name: "Beta", Members: []string{"a/m"}}); err != nil {
		t.Fatal(err)
	}

	on := true
	cfg := Config{URL: "http://127.0.0.1:1/dav", Passphrase: "secret-pass", Providers: &on}
	rawCfg, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path("sync.json")), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path("sync.json"), rawCfg, 0o600); err != nil {
		t.Fatal(err)
	}

	// Capture pre-restore snapshot while GroupOrder is unset (default order).
	pre, err := collect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(pre.GroupOrder) != 0 {
		t.Fatalf("expected empty pre-restore GroupOrder, got %v", pre.GroupOrder)
	}
	sealed, err := backup.Seal(pre, "secret-pass")
	if err != nil {
		t.Fatal(err)
	}
	undoPath := filepath.Join(home, "undo.magpie")
	if err := os.WriteFile(undoPath, sealed, 0o600); err != nil {
		t.Fatal(err)
	}

	// Simulate Restore applying remote order [beta, alpha].
	if err := provider.MirrorGroupOrder([]string{"beta", "alpha"}); err != nil {
		t.Fatal(err)
	}
	gotOrder, err := provider.StoredGroupOrder()
	if err != nil || !slices.Equal(gotOrder, []string{"beta", "alpha"}) {
		t.Fatalf("after restore GroupOrder = %v (%v), want [beta alpha]", gotOrder, err)
	}

	saveState(state{Key: stateKey(cfg), Undo: undoPath})

	if _, err := Undo(); err != nil {
		t.Fatal(err)
	}
	afterOrder, err := provider.StoredGroupOrder()
	if err != nil {
		t.Fatal(err)
	}
	if len(afterOrder) != 0 {
		t.Fatalf("after Undo GroupOrder = %v, want empty (default order)", afterOrder)
	}
}
