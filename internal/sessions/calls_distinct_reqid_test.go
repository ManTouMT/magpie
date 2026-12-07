package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCallsKeepsDistinctRequestIDsSharingMessageID(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))

	proj := filepath.Join(home, ".claude", "projects", "demo")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	// Same message ID, two distinct request IDs: must both remain after merge.
	line1 := claudeUsageLine(at, "msg_shared", "req-first", "claude-sonnet-4-5", Tokens{Input: 100, Output: 10}, "", true)
	line2 := claudeUsageLine(at.Add(2*time.Second), "msg_shared", "req-second", "claude-sonnet-4-5", Tokens{Input: 200, Output: 20}, "", true)
	p1 := filepath.Join(proj, "s1.jsonl")
	if err := os.WriteFile(p1, append(append(line1, '\n'), append(line2, '\n')...), 0o600); err != nil {
		t.Fatal(err)
	}
	// Copy of req-first in a resumed session file: must still be deduplicated.
	p2 := filepath.Join(proj, "s2.jsonl")
	if err := os.WriteFile(p2, append(line1, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	on := true
	SetReads(&on, nil)
	got := Calls(at.Add(-time.Hour))
	if len(got) != 2 {
		t.Fatalf("Calls returned %d rows (%+v), want 2 distinct requests", len(got), got)
	}
	totalIn := got[0].Input + got[1].Input
	if totalIn != 300 {
		t.Fatalf("total input = %d, want 300", totalIn)
	}
}
