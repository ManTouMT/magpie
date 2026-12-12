package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestSyncV2RequiresRequestedModels(t *testing.T) {
	const old = `{"host":{"models":{"jev":{"type":"decision","cost":{"text":{"input":{"price":1}}}}}}}`
	for _, tc := range []struct {
		name, body string
		accept     bool
	}{
		{"error", `{"error":{"message":"try again"}}`, false},
		{"empty provider", `{"host":{"models":{}}}`, false},
		{"null models", `{"host":{"models":null}}`, false},
		{"other kind", `{"host":{"models":{"voice":{"type":"speech"}}}}`, false},
		{"empty provider alongside decision", `{"empty":{"models":{}},"host":{"models":{"jev":{"type":"decision"}}}}`, true},
		{"free decision", `{"host":{"models":{"free":{"type":"decision","cost":{"text":{"input":{"price":0},"output":{"price":0}}}}}}}`, true},
		{"unpriced embedding", `{"host":{"models":{"embed":{"type":"embedding"}}}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			useCatalogs(t, "", "")
			if _, err := keepFetched(V2Path(), []byte(old)); err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			url, tried := modelsDevURL, v2Tried.Load()
			defer func() { modelsDevURL = url; v2Tried.Store(tried) }()
			modelsDevURL = srv.URL + "/api.json"
			changed, err := syncV2(context.Background())
			if changed != tc.accept || (err == nil) != tc.accept {
				t.Errorf("changed=%v err=%v, accept=%v", changed, err, tc.accept)
			}
			want := old
			if tc.accept {
				want = tc.body
			}
			if got, err := os.ReadFile(V2Path()); err != nil || string(got) != want {
				t.Errorf("v2.json = %s, %v; want %s", got, err, want)
			}
		})
	}
}
