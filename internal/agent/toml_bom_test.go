package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/provider"
)

// Every TOML config reader in internal/agent must tolerate a leading UTF-8 BOM
// (EF BB BF), matching internal/edit/toml.go and codex.go/kimi.go.
func TestTOMLAgentsAcceptUTF8BOM(t *testing.T) {
	const bom = "\xef\xbb\xbf"

	t.Run("grok", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
		t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
		t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
		t.Setenv("GROK_HOME", filepath.Join(home, "grok"))
		if err := provider.Save(provider.Provider{
			ID: "deepseek", Name: "DeepSeek", Chat: "https://api.deepseek.com/v1",
			Key: "k", Models: []string{"pro"},
		}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(home, "grok", "config.toml")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(bom+"[session]\nauto_compact = true\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		a := grok(home)
		if err := a.Field("model").Set("magpie/deepseek/pro"); err != nil {
			t.Fatalf("grok Set on UTF-8 BOM config.toml failed: %v", err)
		}
		if err := a.Sync(); err != nil {
			t.Fatalf("grok Sync after BOM config.toml failed: %v", err)
		}
		if got := a.Field("model").Get(); got != "magpie/deepseek/pro" {
			t.Fatalf("grok model = %q, want magpie/deepseek/pro", got)
		}
		sess, err := edit.GetTOMLTable(path, "session")
		if err != nil || sess["auto_compact"] != "true" {
			t.Fatalf("grok [session] lost: %v %v", sess, err)
		}
	})

	t.Run("siblings", func(t *testing.T) {
		dir := t.TempDir()

		if st := codexStatusParse([]byte(bom + "[features]\nstatus_line = true\n")); !st.readable {
			t.Errorf("codexStatusParse failed on UTF-8 BOM")
		}

		jpath := filepath.Join(dir, "jcode.toml")
		if err := os.WriteFile(jpath, []byte(bom+"[provider]\ndefault = \"x\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := jcodeRead(jpath); err != nil {
			t.Errorf("jcodeRead failed on UTF-8 BOM: %v", err)
		}

		spath := filepath.Join(dir, "stepcode.toml")
		if err := os.WriteFile(spath, []byte(bom+"defaultModel = \"m\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := readStepcodeTOML(spath); err != nil || got.Model == nil || *got.Model != "m" {
			t.Errorf("readStepcodeTOML failed on UTF-8 BOM: %+v %v", got, err)
		}

		if _, err := tomlWhole([]byte(bom + "a = 1\n")); err != nil {
			t.Errorf("tomlWhole failed on UTF-8 BOM: %v", err)
		}

		if _, err := kimiHooksOnly([]byte(bom + "[[hooks]]\nevent = \"Stop\"\n")); err != nil {
			t.Errorf("kimiHooksOnly failed on UTF-8 BOM: %v", err)
		}

		vpath := filepath.Join(dir, "vibe.toml")
		if err := os.WriteFile(vpath, []byte(bom+"active_model = \"m\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := vibeRead(vpath); err != nil {
			t.Errorf("vibeRead failed on UTF-8 BOM: %v", err)
		}
	})
}
