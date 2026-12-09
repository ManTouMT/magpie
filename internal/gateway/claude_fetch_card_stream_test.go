package gateway

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// KFetch cards are only rendered on Anthropic Messages streams. For Chat and
// Responses streams, a pre-output 429 after KFetch must still return HTTP 429
// instead of committing an HTTP 200 SSE stream, while KAlive and visible text
// continue to start the stream as before.
func TestFetchCardDoesNotStartNonAnthropicStream(t *testing.T) {
	for _, tc := range []struct {
		name   string
		proto  provider.Protocol
		events []Event
		want   int
		body   string
	}{
		{
			name:  "chat/control-429",
			proto: provider.Chat,
			events: []Event{
				{Kind: KStart, Model: "fixture"},
				{Kind: KError, Status: 429, Text: "rate limited"},
			},
			want: 429,
		},
		{
			name:  "chat/fetch-then-429",
			proto: provider.Chat,
			events: []Event{
				{Kind: KStart, Model: "fixture"},
				fetchCardEvent(fetchArgs{URL: "https://example.test/docs"}, "", errors.New("unavailable")),
				{Kind: KError, Status: 429, Text: "rate limited"},
			},
			want: 429,
		},
		{
			name:  "responses/fetch-then-429",
			proto: provider.Responses,
			events: []Event{
				{Kind: KStart, Model: "fixture"},
				fetchCardEvent(fetchArgs{URL: "https://example.test/docs"}, "", errors.New("unavailable")),
				{Kind: KError, Status: 429, Text: "rate limited"},
			},
			want: 429,
		},
		{
			name:  "messages/fetch-card-visible-then-429",
			proto: provider.Anthropic,
			events: []Event{
				{Kind: KStart, Model: "fixture"},
				fetchCardEvent(fetchArgs{URL: "https://example.test/docs"}, "", errors.New("unavailable")),
				{Kind: KError, Status: 429, Text: "rate limited"},
			},
			want: 200,
			body: "web_fetch_tool_result",
		},
		{
			name:  "chat/fetch-then-text",
			proto: provider.Chat,
			events: []Event{
				{Kind: KStart, Model: "fixture"},
				fetchCardEvent(fetchArgs{URL: "https://example.test/docs"}, "", errors.New("unavailable")),
				{Kind: KText, Text: "hello"},
				{Kind: KStop, Stop: "stop"},
			},
			want: 200,
			body: "hello",
		},
		{
			name:  "chat/fetch-then-alive-then-429",
			proto: provider.Chat,
			events: []Event{
				{Kind: KStart, Model: "fixture"},
				fetchCardEvent(fetchArgs{URL: "https://example.test/docs"}, "", errors.New("unavailable")),
				{Kind: KAlive},
				{Kind: KError, Status: 429, Text: "rate limited"},
			},
			want: 200,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ch := make(chan Event, len(tc.events))
				for _, ev := range tc.events {
					ch <- ev
				}
				close(ch)
				var u Usage
				relayFailing(w, r, tc.proto, "Claude Code", &Request{Model: "fixture", Stream: true}, ch, &u,
					func(int, string) {}, nil, func(string, string, bool) {})
			}))
			defer server.Close()
			resp, err := server.Client().Get(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			raw, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.want {
				t.Errorf("status = %d, want %d (body: %s)", resp.StatusCode, tc.want, raw)
			}
			if tc.body != "" && !strings.Contains(string(raw), tc.body) {
				t.Errorf("body missing %q: %s", tc.body, raw)
			}
		})
	}
}
