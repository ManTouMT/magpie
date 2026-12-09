package sessions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// When retaining calls from a deleted session fails on a sweep, the pack
// holding those calls must stay on disk so the next sweep can retain them
// once writes succeed again, and then remove the pack without duplicating
// the calls.
func TestPackedUsageSurvivesFailedKeep(t *testing.T) {
	claude, _ := manageSetup(t)
	Reset()
	t.Cleanup(Reset)
	path := filepath.Join(claude, "projects", "-work-app", mgCC+".jsonl")
	var src file
	for _, f := range callSources() {
		if f.path == path {
			src = f
			break
		}
	}
	if src.path == "" {
		t.Fatal("fixture was not listed")
	}
	ride := callsAlong(src, nil)
	if ride == nil || !ride.claude {
		t.Fatal("fixture did not use the Claude scan path")
	}
	if parseWith(src, nil, ride) == nil {
		t.Fatal("fixture did not parse")
	}
	flushCallPack()
	root := callCacheDir()
	matches, err := filepath.Glob(filepath.Join(root, "*.pack"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected one pack, got %v (%v)", matches, err)
	}
	pack := matches[0]
	if _, err := os.Stat(callCachePath(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected a packed-only fixture; shard stat error=%v", err)
	}
	old := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(pack, old, old); err != nil {
		t.Fatal(err)
	}
	st := loadGoneCalls(src)
	if st == nil || len(st.Calls) == 0 {
		t.Fatal("pack does not provide the fixture's calls")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	// Block keptCallsDir so keepCallNumbers fails on the first sweep.
	if err := os.MkdirAll(filepath.Dir(keptCallsDir()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keptCallsDir(), []byte("blocker"), 0600); err != nil {
		t.Fatal(err)
	}
	pruneCalls(nil)
	if _, err := os.Stat(pack); err != nil {
		t.Fatalf("pack was deleted despite failed keep: %v", err)
	}
	if got := len(keptCallsOf(time.Time{}, "claude")); got != 0 {
		t.Fatalf("got %d kept calls while blocked, want 0", got)
	}
	// Unblock and retry sweep: calls are retained and the pack is swept.
	if err := os.Remove(keptCallsDir()); err != nil {
		t.Fatal(err)
	}
	callsMu.Lock()
	callSwept = time.Time{}
	callsMu.Unlock()
	pruneCalls(nil)
	if got := len(keptCallsOf(time.Time{}, "claude")); got != len(st.Calls) {
		t.Fatalf("after retry: got %d kept calls, want %d", got, len(st.Calls))
	}
	if _, err := os.Stat(pack); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pack still exists after successful keep: err=%v", err)
	}
	// A third sweep does not duplicate retained calls.
	callsMu.Lock()
	callSwept = time.Time{}
	callsMu.Unlock()
	pruneCalls(nil)
	if got := len(keptCallsOf(time.Time{}, "claude")); got != len(st.Calls) {
		t.Fatalf("after third sweep: got %d kept calls, want %d", got, len(st.Calls))
	}
}
