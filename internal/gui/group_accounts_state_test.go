package gui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// groupAccounts includes User on signed-in accounts so Routing group
// quota rows can match Usage cards (q.user) to LoginIDs in Group.Accounts
// and Member.Account even when an account has an alias or stored LoginID.
func TestGroupAccountsCarryUserForSignedInAccounts(t *testing.T) {
	codexSignedInSandbox(t)
	dir := filepath.Dir(provider.Path())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logins.json"), []byte(`[{"agent":"codex","user":"a@x.y","id":"acct-1111","on":true},{"agent":"codex","user":"work@example.com","id":"acct-2222","on":true}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := provider.SetAccountName("codex", "a@x.y", "Personal"); err != nil {
		t.Fatal(err)
	}

	idFirst := "codex/" + provider.LoginID("codex", "a@x.y")
	out := groupAccounts([]provider.Group{{
		ID:       "g1",
		Members:  []string{"codex/gpt-5.4"},
		Accounts: []string{idFirst},
	}})
	accts := out["codex"]
	if len(accts) != 2 {
		t.Fatalf("codex groupAccounts len = %d (%+v), want 2", len(accts), accts)
	}
	if accts[0].ID != idFirst || !accts[0].Account || accts[0].User != "a@x.y" || accts[0].Name != "Personal" {
		t.Fatalf("first codex account = %+v, want ID=%s Name=Personal User=a@x.y Account=true", accts[0], idFirst)
	}
	if accts[1].ID != "codex/acct-2222" || !accts[1].Account || accts[1].User != "work@example.com" {
		t.Fatalf("second codex account = %+v, want ID=codex/acct-2222 User=work@example.com Account=true", accts[1])
	}

	if err := provider.Save(provider.Provider{
		ID: "relay", Name: "Relay", Chat: "http://127.0.0.1:1/v1",
		Keys: []provider.KeyAccount{{Key: "sk-key-1", Name: "First"}, {Key: "sk-key-2", Name: "Second"}},
	}); err != nil {
		t.Fatal(err)
	}
	keyOut := groupAccounts([]provider.Group{{ID: "g2", Members: []string{"relay/m1"}}})["relay"]
	if len(keyOut) != 2 || !keyOut[0].Key || keyOut[0].User != "" || keyOut[1].User != "" {
		t.Fatalf("relay key groupAccounts = %+v, want Key=true and empty User", keyOut)
	}
}
