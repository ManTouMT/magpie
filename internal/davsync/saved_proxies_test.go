package davsync

import (
	"context"
	"testing"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// Pulling the "providers" part in sync must restore Bundle.Proxies into
// settings.json before mirroring providers, carrying proxy credentials when
// providers sync with keys and keeping local passwords when keyless.
func TestSyncBringsSavedProxies(t *testing.T) {
	t.Run("with-keys", func(t *testing.T) {
		f, srv := newFakeS3(t)
		cfg := f.config(srv)
		cfg.Keys, cfg.Agents = true, false
		a, b := newComputer(t), newComputer(t)
		use := func(c computer) {
			t.Helper()
			c.use(t)
			appdir.UseExecutable("")
			provider.ForgetAccounts()
		}
		t.Cleanup(provider.ForgetAccounts)
		now := func() {
			t.Helper()
			if err := Now(context.Background()); err != nil {
				t.Fatal(err)
			}
		}

		// Machine A saves a named proxy and a provider referencing it, then syncs up.
		use(a)
		sa := settings.Load()
		sa.Theme = "dark"
		sa.Proxies = []settings.NamedProxy{{
			ID: "px1", Name: "Home Proxy", URL: "http://127.0.0.1:7890", User: "alice", Pass: "proxy-secret",
		}}
		if err := settings.Save(sa); err != nil {
			t.Fatal(err)
		}
		if err := provider.Save(provider.Provider{
			ID: "relay", Name: "Relay", Chat: "https://relay.example.invalid/v1",
			Key: "fixture-a-key", Models: []string{"m1"}, Proxy: "@px1",
		}); err != nil {
			t.Fatal(err)
		}
		if err := Configure(cfg); err != nil {
			t.Fatal(err)
		}
		now()

		// Machine B already has its own local proxy, then joins sync and pulls providers + settings.
		use(b)
		sb := settings.Load()
		sb.Proxies = []settings.NamedProxy{{
			ID: "pxlocal", Name: "Local Only", URL: "http://127.0.0.1:1080",
		}}
		if err := settings.Save(sb); err != nil {
			t.Fatal(err)
		}
		if err := Configure(cfg); err != nil {
			t.Fatal(err)
		}
		now()

		p, err := provider.Find("relay")
		if err != nil {
			t.Fatalf("machine B missing synced provider: %v", err)
		}
		if p.Proxy != "@px1" {
			t.Fatalf("machine B provider proxy = %q, want @px1", p.Proxy)
		}
		gotB := settings.Load()
		if gotB.Theme != "dark" {
			t.Fatalf("machine B theme = %q, want dark", gotB.Theme)
		}
		byID := map[string]settings.NamedProxy{}
		for _, px := range gotB.Proxies {
			byID[px.ID] = px
		}
		px1, ok := byID["px1"]
		if !ok {
			t.Fatalf("machine B settings.json missing synced proxy px1; got %+v", gotB.Proxies)
		}
		if px1.Name != "Home Proxy" || px1.URL != "http://127.0.0.1:7890" || px1.User != "alice" || px1.Pass != "proxy-secret" {
			t.Fatalf("machine B synced proxy px1 = %+v", px1)
		}
		if _, ok := byID["pxlocal"]; !ok {
			t.Fatalf("machine B local proxy pxlocal was dropped; got %+v", gotB.Proxies)
		}
	})

	t.Run("keyless-keeps-local-password", func(t *testing.T) {
		f, srv := newFakeS3(t)
		cfg := f.config(srv)
		cfg.Keys, cfg.Agents = false, false
		a, b := newComputer(t), newComputer(t)
		use := func(c computer) {
			t.Helper()
			c.use(t)
			appdir.UseExecutable("")
			provider.ForgetAccounts()
		}
		t.Cleanup(provider.ForgetAccounts)
		now := func() {
			t.Helper()
			if err := Now(context.Background()); err != nil {
				t.Fatal(err)
			}
		}

		use(a)
		sa := settings.Load()
		sa.Proxies = []settings.NamedProxy{{
			ID: "px1", Name: "Home Proxy", URL: "http://127.0.0.1:7891", User: "alice", Pass: "remote-secret",
		}}
		if err := settings.Save(sa); err != nil {
			t.Fatal(err)
		}
		if err := provider.Save(provider.Provider{
			ID: "relay", Name: "Relay", Chat: "https://relay.example.invalid/v1",
			Key: "fixture-a-key", Models: []string{"m1"}, Proxy: "@px1",
		}); err != nil {
			t.Fatal(err)
		}
		if err := Configure(cfg); err != nil {
			t.Fatal(err)
		}
		now()

		// Machine B has px1 with its own local password and joins a keyless sync.
		use(b)
		sb := settings.Load()
		sb.Proxies = []settings.NamedProxy{{
			ID: "px1", Name: "Home Proxy", URL: "http://127.0.0.1:7890", User: "alice", Pass: "local-pass",
		}}
		if err := settings.Save(sb); err != nil {
			t.Fatal(err)
		}
		if err := Configure(cfg); err != nil {
			t.Fatal(err)
		}
		now()

		gotB := settings.Load()
		if len(gotB.Proxies) != 1 {
			t.Fatalf("machine B proxies = %+v, want 1 entry", gotB.Proxies)
		}
		if gotB.Proxies[0].URL != "http://127.0.0.1:7891" {
			t.Fatalf("keyless sync did not update px1 URL: %+v", gotB.Proxies[0])
		}
		if gotB.Proxies[0].Pass != "local-pass" {
			t.Fatalf("keyless sync overwrote local password: %+v", gotB.Proxies[0])
		}
	})
}
