package davsync

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/usage"
)

func TestUsageRetryAfterOutage(t *testing.T) {
	for _, tc := range []struct {
		name string
		gap  int
	}{
		{"same day", 0}, {"three days", 3}, {"window edge", usage.SharedDays - 1}, {"expired", usage.SharedDays},
	} {
		t.Run(tc.name, func(t *testing.T) {
			newComputer(t).use(t)
			f, cfg := usageShortServer(t, 0)
			var st state
			at := time.Now().AddDate(0, 0, -tc.gap-1)
			old := usage.Clock
			usage.Clock = func() time.Time { return at }
			defer func() { usage.Clock = old }()
			syncNow := func() {
				shareUsage(t.Context(), cfg, &st, true)
				if st.Usage.Error != "" {
					t.Fatal(st.Usage.Error)
				}
			}
			usage.Append(call(at.UTC(), "deepseek-chat", 100))
			syncNow()
			at = at.AddDate(0, 0, 1)
			id, _ := usage.Computer()
			missed := id + "-" + at.Format(time.DateOnly) + usageExt
			usage.Append(call(at.UTC(), "deepseek-chat", 200))
			var allow int32
			if tc.gap == 0 {
				allow = 1
			}
			var attempts atomic.Int32
			down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "PUT" && strings.HasSuffix(r.URL.Path, usageExt) && attempts.Add(1) > allow {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				f.ServeHTTP(w, r)
			}))
			defer down.Close()
			// A late call changes yesterday too. Fail the second PUT regardless of map order.
			if tc.gap == 0 {
				usage.Append(call(at.AddDate(0, 0, -1).Add(time.Second).UTC(), "deepseek-chat", 300))
			}
			unavailable := cfg
			unavailable.URL = down.URL + "/dav"
			shareUsage(t.Context(), unavailable, &st, true)
			if st.Usage.Error == "" || attempts.Load() <= allow {
				t.Fatalf("expected partial failure: %+v", st.Usage)
			}
			at = at.AddDate(0, 0, tc.gap)
			syncNow()
			syncNow()
			f.mu.Lock()
			writes := f.writes
			f.mu.Unlock()
			want := 2 + int(allow)
			if tc.gap >= usage.SharedDays {
				want = 1
			}
			if slices.Contains(f.usageFiles(), missed) != (tc.gap < usage.SharedDays) {
				t.Errorf("remote days: %v", f.usageFiles())
			}
			if writes != want {
				t.Errorf("successful PUTs = %d, want %d", writes, want)
			}
		})
	}
}
