package gateway

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/codexsummary"
)

// Codex's request after a compaction, as Codex 0.179 sent it in a sandbox:
// its environment, the user's messages kept, magpie's compaction item and
// the user's newest message, each a message of its own. On a Chat upstream
// (a plugin such as agy-tui, a relay) they go as one user message, and the
// messages in it are apart, a blank line between them, the summary a
// paragraph of its own before the newest message. They ran into one
// another before ("…PINEAPPLESECOND…", "SUMMARY-OF-WORKTHIRD…"), so the
// model read the summary and the user's ask as one (GoldenLoaf12h on X).
func TestJoinedMessagesApartOnChat(t *testing.T) {
	summary := "Progress: the parser is fixed.\nNext: run the tests."
	user := func(parts ...string) map[string]any {
		var c []map[string]any
		for _, p := range parts {
			c = append(c, map[string]any{"type": "input_text", "text": p})
		}
		return map[string]any{"type": "message", "role": "user", "content": c}
	}
	env := "<environment_context>\n  <cwd>/work</cwd>\n</environment_context>"
	body, _ := json.Marshal(map[string]any{"model": "gemini-3.1-pro", "input": []any{
		map[string]any{"type": "message", "role": "developer", "content": []map[string]any{{"type": "input_text", "text": "You are a coding agent."}}},
		user("FIRST remember PINEAPPLE"),
		user(env),
		user("SECOND beta"),
		map[string]any{"type": "compaction", "id": "cmp_1", "encrypted_content": codexsummary.Encrypted(summary)},
		// one message of two parts: its parts go as they are, joined
		user("THIRD gamma", " (and more)"),
	}})
	in, _ := codexInputAs(body, true, false)
	r, err := parseResponses(in)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(buildChat(r, "gemini-3.1-pro", "", false), &out); err != nil {
		t.Fatal(err)
	}
	var users []string
	for _, m := range out.Messages {
		if m.Role == "user" {
			s, ok := m.Content.(string)
			if !ok {
				t.Fatalf("user content = %#v, want a string", m.Content)
			}
			users = append(users, s)
		}
	}
	if len(users) != 1 {
		t.Fatalf("user messages = %q, want one (some chat templates refuse two in a row)", users)
	}
	want := strings.Join([]string{"FIRST remember PINEAPPLE", env, "SECOND beta",
		codexsummary.Prefix + "\n" + summary, "THIRD gamma (and more)"}, "\n\n")
	if users[0] != want {
		t.Fatalf("user message =\n%q\nwant\n%q", users[0], want)
	}
}

// A user message joined after tool results, or an image's, needs no line
// before it: the results go as tool messages, and the image is a part of
// its own.
func TestJoinedMessageAfterResultsHasNoLeadingBlank(t *testing.T) {
	body, _ := json.Marshal(map[string]any{"model": "m", "input": []any{
		map[string]any{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "read it"}}},
		map[string]any{"type": "function_call", "call_id": "c1", "name": "read", "arguments": `{}`},
		map[string]any{"type": "function_call_output", "call_id": "c1", "output": "the file"},
		map[string]any{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": "now fix it"}}},
	}})
	r, err := parseResponses(body)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(buildChat(r, "m", "", false), &out); err != nil {
		t.Fatal(err)
	}
	last := out.Messages[len(out.Messages)-1]
	if last["role"] != "user" || last["content"] != "now fix it" {
		t.Fatalf("last message = %#v, want the user's words as written", last)
	}
}

// With an image among them the user messages go as a list of parts, and
// a joined message's text starts with the blank line; the mark that put
// it there is never sent.
func TestJoinedMessagesApartInParts(t *testing.T) {
	text := func(s string) map[string]any {
		return map[string]any{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_text", "text": s}}}
	}
	body, _ := json.Marshal(map[string]any{"model": "m", "input": []any{
		text("FIRST"),
		text("SECOND"),
		map[string]any{"type": "message", "role": "user", "content": []map[string]any{{"type": "input_image", "image_url": "data:image/png;base64,iVBORw0KGgo="}}},
	}})
	r, err := parseResponses(body)
	if err != nil {
		t.Fatal(err)
	}
	built := buildChat(r, "m", "", false)
	if strings.Contains(string(built), `apart`) {
		t.Fatalf("the mark was sent: %s", built)
	}
	var out struct {
		Messages []struct {
			Role    string           `json:"role"`
			Content []map[string]any `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(built, &out); err != nil {
		t.Fatalf("%v: %s", err, built)
	}
	if len(out.Messages) != 1 || len(out.Messages[0].Content) != 3 {
		t.Fatalf("messages = %s, want one user message of three parts", built)
	}
	c := out.Messages[0].Content
	if c[0]["text"] != "FIRST" || c[1]["text"] != "\n\nSECOND" || c[2]["type"] != "image_url" {
		t.Fatalf("parts = %#v", c)
	}
}

func TestChatMergedUserBreak(t *testing.T) {
	text := func(s string) any { return map[string]string{"type": "input_text", "text": s} }
	user := func(parts ...any) any { return map[string]any{"type": "message", "role": "user", "content": parts} }
	first := user(text("FIRST"))
	empty, next := text(""), text("NEXT")
	pdf := map[string]string{"type": "input_file", "file_data": "data:application/pdf;base64,JVBERg=="}
	image := map[string]string{"type": "input_image", "image_url": "data:image/png;base64,iVBORw0KGgo="}
	for _, tc := range []struct {
		name      string
		input     []any
		want      string
		wantEmpty bool
	}{
		{"ordinary", []any{first, user(next)}, "FIRST\n\nNEXT", false},
		{"empty", []any{first, user(empty, next)}, "FIRST\n\nNEXT", false},
		{"several empty", []any{first, user(empty, empty, next)}, "FIRST\n\nNEXT", false},
		{"fallback", []any{first, user(pdf, next)}, "FIRST\n\n[attachment application/pdf]NEXT", false},
		{"one message", []any{user(text("FIRST"), next)}, "FIRSTNEXT", false},
		{"empty only", []any{user(empty)}, "", true},
		{"image", []any{first, user(empty, image, next)}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"model": "m", "input": tc.input})
			if err != nil {
				t.Fatal(err)
			}
			r, err := parseResponses(body)
			if err != nil {
				t.Fatal(err)
			}
			var out struct {
				Messages []struct{ Content json.RawMessage }
			}
			if err := json.Unmarshal(buildChat(r, "m", "", false), &out); err != nil {
				t.Fatal(err)
			}
			if len(out.Messages) != 1 {
				t.Fatalf("messages = %d, want 1", len(out.Messages))
			}
			content := out.Messages[0].Content
			if tc.want != "" || tc.wantEmpty {
				var got string
				if json.Unmarshal(content, &got) != nil || got != tc.want {
					t.Fatalf("content = %s, want %q", content, tc.want)
				}
				return
			}
			var parts []map[string]any
			if json.Unmarshal(content, &parts) != nil || len(parts) != 3 || parts[0]["text"] != "FIRST" || parts[1]["type"] != "image_url" || parts[2]["text"] != "NEXT" {
				t.Fatalf("unexpected image parts: %s", content)
			}
		})
	}
}
