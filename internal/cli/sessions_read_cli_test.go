package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/settings"
)

// magpie sessions read (RustCats on X): a fresh install reads no agent's
// sessions, so the list is empty and the agents found are off until
// `read on` allows them; `read off all` turns every one off again. A flag
// or an unknown agent is refused, never saved.
func TestSessionsRead(t *testing.T) {
	now := sessionsHome(t)
	// a fresh install as SettleReads leaves it: decided, not asked
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{}
	}); err != nil {
		t.Fatal(err)
	}
	read := func(args ...string) (string, error) {
		var b bytes.Buffer
		err := sessionReadsTo(&b, args)
		return b.String(), err
	}
	out, err := read()
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "Not asked yet", "off  Claude Code (claude)", "off  Codex (codex)")
	if l := runSessions(t, now); strings.Contains(l, "Fix login bug") || strings.Contains(l, "Add a README") {
		t.Fatalf("not asked, the list read sessions:\n%s", l)
	}

	out, err = read("on", "claude")
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "Agents found later: not read", "on   Claude Code (claude)", "off  Codex (codex)")
	l := runSessions(t, now)
	if !strings.Contains(l, "Fix login bug") || strings.Contains(l, "Add a README") {
		t.Fatalf("claude allowed, the list:\n%s", l)
	}

	if _, err := read("off", "all"); err != nil {
		t.Fatal(err)
	}
	if l := runSessions(t, now); strings.Contains(l, "Fix login bug") {
		t.Fatalf("off all, the list still read claude:\n%s", l)
	}

	before := settings.Load().SessionReads
	for _, bad := range [][]string{{"--help"}, {"on"}, {"on", "--help"}, {"on", "no-such-agent"}, {"maybe", "claude"}} {
		if _, err := read(bad...); err == nil || !strings.Contains(err.Error(), "usage: magpie sessions read") {
			t.Errorf("read %v: %v, want the usage", bad, err)
		}
	}
	if after := settings.Load().SessionReads; after.All != before.All || len(after.Agents) != len(before.Agents) {
		t.Errorf("a refused command changed the choice: %+v to %+v", before, after)
	}
}

// `magpie sessions read off all` (and `on all`) must update agents already
// saved in SessionReads.Agents even when their session directory is absent,
// without turning off-all into per-agent Kept entries or altering GUI SetReads.
func TestSessionsReadAllIncludesAbsentSavedAgents(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	claudeDir := filepath.Join(home, "claude-absent")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", claudeDir)
	t.Setenv("CODEX_HOME", filepath.Join(home, "codex-absent"))
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{}
	}); err != nil {
		t.Fatal(err)
	}
	read := func(args ...string) (string, error) {
		var b bytes.Buffer
		err := sessionReadsTo(&b, args)
		return b.String(), err
	}

	// Grant claude while its projects/ directory does not exist.
	out, err := read("on", "claude")
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "on   Claude Code (claude)")

	// Revoke all while claude is still absent from sessions.Found().
	out, err = read("off", "all")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "off  Claude Code (claude)") || strings.Contains(out, "on   Claude Code (claude)") {
		t.Fatalf("off all left absent claude enabled:\n%s", out)
	}
	sr := settings.Load().SessionReads
	if sr.Reads("claude") {
		t.Fatalf("SessionReads still allows claude after off all: %+v", sr)
	}
	if sr.Kept["claude"] {
		t.Fatalf("bulk off all must not mark claude as per-agent Kept: %+v", sr)
	}

	// Put a Claude session back on disk: sessions.Reads must still refuse it.
	proj := filepath.Join(claudeDir, "projects", "-work-app")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	const sid = "33333333-2222-3333-4444-555555555555"
	line := `{"type":"user","timestamp":"2026-09-20T10:00:00Z","message":{"role":"user","content":"secret session"},"cwd":"/work/app","sessionId":"` + sid + `","uuid":"u0"}` + "\n"
	if err := os.WriteFile(filepath.Join(proj, sid+".jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if sessions.Reads("claude") {
		t.Fatalf("sessions.Reads(claude) returned true after directory reappeared")
	}

	// Symmetric check: remove projects/, mark claude explicitly off (Kept), then `on all` must re-enable it.
	if err := os.RemoveAll(filepath.Join(claudeDir, "projects")); err != nil {
		t.Fatal(err)
	}
	if _, err := read("off", "claude"); err != nil {
		t.Fatal(err)
	}
	out, err = read("on", "all")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "on   Claude Code (claude)") {
		t.Fatalf("on all left absent claude disabled:\n%s", out)
	}
	if sr = settings.Load().SessionReads; !sr.Reads("claude") || sr.Kept["claude"] {
		t.Fatalf("on all did not re-enable absent claude or clear Kept: %+v", sr)
	}

	// GUI SetReads(all=false, nil) must still preserve explicit per-agent allows.
	off := false
	if err := sessions.SetReads(&off, nil); err != nil {
		t.Fatal(err)
	}
	if sr = settings.Load().SessionReads; sr.All || !sr.Reads("claude") {
		t.Fatalf("SetReads(&false, nil) should only change All, got %+v", sr)
	}
}
