package tuidrive

import (
	"io"
	"strings"
	"testing"
)

// Terminal reads can split a request across chunks, or coalesce several
// requests into one read. The child expects one answer per request, in
// the order they arrive.
func TestRepliesAcrossTerminalReads(t *testing.T) {
	for _, tc := range []struct {
		name, ask, answer string
		extra             []Reply
	}{
		{name: "cursor", ask: "\x1b[6n", answer: "\x1b[1;1R"},
		{name: "primary", ask: "\x1b[c", answer: "\x1b[?62;c"},
		{name: "primary-zero", ask: "\x1b[0c", answer: "\x1b[?62;c"},
		{name: "driver", ask: "\x1b[>c", answer: "\x1b[>0;0;0c", extra: []Reply{
			{Ask: "\x1b[>c", Answer: "\x1b[>0;0;0c"},
			{Answer: "an empty ask never matches"},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, chunks := range [][]string{
				{tc.ask},
				{tc.ask, "ordinary output"},
				{tc.ask[:1], tc.ask[1:2], tc.ask[2:]},
				{tc.ask + tc.ask},
				{tc.ask[:len(tc.ask)-1], ""},
				{"", "ordinary output"},
			} {
				want := tc.answer
				switch {
				case chunks[0] == tc.ask+tc.ask:
					want += tc.answer
				case chunks[0] == "" || chunks[len(chunks)-1] == "":
					want = ""
				}
				var reads []io.Reader
				for _, chunk := range chunks {
					reads = append(reads, strings.NewReader(chunk))
				}
				var answers strings.Builder
				s := New()
				s.Replies = tc.extra
				s.pty = struct {
					io.Reader
					io.Writer
				}{io.MultiReader(reads...), &answers}
				s.read()
				if got := answers.String(); got != want {
					t.Errorf("reads %q: terminal sent %q, agent expected %q", chunks, got, want)
				}
			}
		})
	}

	// Mixed queries split across reads are answered in completion order
	// without duplicating the bytes kept in the overlap tail.
	t.Run("mixed-order", func(t *testing.T) {
		chunks := []string{"\x1b[", "c\x1b[6", "n\x1b[", ">c", "ok"}
		var reads []io.Reader
		for _, chunk := range chunks {
			reads = append(reads, strings.NewReader(chunk))
		}
		var answers strings.Builder
		s := New()
		s.Replies = []Reply{{Ask: "\x1b[>c", Answer: "\x1b[>0;0;0c"}}
		s.pty = struct {
			io.Reader
			io.Writer
		}{io.MultiReader(reads...), &answers}
		s.read()
		want := "\x1b[?62;c\x1b[1;1R\x1b[>0;0;0c"
		if got := answers.String(); got != want {
			t.Errorf("mixed reads %q: terminal sent %q, agent expected %q", chunks, got, want)
		}
		if got := s.Now(); !strings.Contains(got, "ok") {
			t.Errorf("screen missing trailing text: %q", got)
		}
	})
}
