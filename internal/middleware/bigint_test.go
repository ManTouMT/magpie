package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/gwmw"
)

// Integers beyond Number.MAX_SAFE_INTEGER (±9007199254740991) survive JS
// middleware hooks unmodified across onRequest, onProvider, onResponse,
// onEvent, chained hooks, and array shifts (ZeroX2017 on X).
func TestMiddlewarePreservesUnsafeIntegers(t *testing.T) {
	use(t,
		file(t, `export default {
			onRequest(body) {
				body.messages.unshift({ role: "user", content: "prepended" });
				body.touched = true;
				return body;
			},
			onProvider(body) {
				body.provider_tag = "ok";
				return body;
			},
			onResponse(body) {
				body.mw_resp = true;
				return body;
			},
			onEvent(ev) {
				ev.mw_ev = true;
				return ev;
			}
		}`),
		file(t, `export default {
			onRequest(body) {
				body.second_mw = true;
				return body;
			}
		}`),
	)

	r := Begin(info())
	defer r.End()

	reqBody := []byte(`{
		"model":"m1",
		"messages":[
			{"role":"assistant","content":[
				{"type":"tool_use","id":"toolu_1","name":"db_get","input":{
					"order_id":9007199254740993,
					"neg_id":-9007199254740993,
					"u64_max":18446744073709551615,
					"huge":1000000000000000000001,
					"pair":[9007199254740992,9007199254740993],
					"safe":9007199254740991
				}}
			]}
		]
	}`)

	out, rej := r.Request(reqBody)
	if rej != nil {
		t.Fatalf("unexpected reject: %+v", rej)
	}
	if !json.Valid(out) {
		t.Fatalf("onRequest output is invalid JSON: %s", out)
	}
	for _, want := range []string{
		`"order_id":9007199254740993`,
		`"neg_id":-9007199254740993`,
		`"u64_max":18446744073709551615`,
		`"huge":1000000000000000000001`,
		`"pair":[9007199254740992,9007199254740993]`,
		`"safe":9007199254740991`,
		`"touched":true`,
		`"second_mw":true`,
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("onRequest lost %s:\n%s", want, out)
		}
	}

	provOut := r.Tried(out, gwmw.To{ID: "ollama-cloud", Name: "Ollama Cloud", Model: "deepseek-v4.1-flash"})
	if !strings.Contains(string(provOut), `"order_id":9007199254740993`) || !strings.Contains(string(provOut), `"provider_tag":"ok"`) {
		t.Fatalf("onProvider lost unsafe integer: %s", provOut)
	}

	// Whole JSON response (onResponse)
	rec := httptest.NewRecorder()
	w, done := r.Wrap(rec)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"id":"msg_1","content":[{"type":"tool_use","id":"toolu_2","name":"db_get","input":{"id":9007199254740993,"big":1000000000000000000001}}]}`))
	done()
	if got := rec.Body.String(); !strings.Contains(got, `"id":9007199254740993`) || !strings.Contains(got, `"big":1000000000000000000001`) || !strings.Contains(got, `"mw_resp":true`) {
		t.Fatalf("onResponse lost unsafe integer: %s", got)
	}

	// Streamed SSE event (onEvent)
	rec2 := httptest.NewRecorder()
	w2, done2 := r.Wrap(rec2)
	w2.Header().Set("Content-Type", "text/event-stream")
	w2.WriteHeader(http.StatusOK)
	w2.Write([]byte("event: content_block_start\ndata: {\"type\":\"content_block_start\",\"content_block\":{\"type\":\"tool_use\",\"input\":{\"id\":9007199254740993}}}\n\n"))
	done2()
	if got := rec2.Body.String(); !strings.Contains(got, `"id":9007199254740993`) || !strings.Contains(got, `"mw_ev":true`) {
		t.Fatalf("onEvent lost unsafe integer: %s", got)
	}
}

// Intentional edits by a middleware (changing a field to a different number,
// a string, or null) are never overwritten by the restoration pass.
func TestMiddlewareUnsafeIntRespectsEdits(t *testing.T) {
	use(t, file(t, `export default {
		onRequest(body) {
			body.changed_small = 42;
			body.changed_str = "9007199254740993";
			body.changed_other_big = 9007199254740994;
			return body;
		}
	}`))

	r := Begin(info())
	defer r.End()

	in := []byte(`{"kept":9007199254740993,"changed_small":9007199254740993,"changed_str":9007199254740993,"changed_other_big":9007199254740993}`)
	out, _ := r.Request(in)
	for _, want := range []string{
		`"kept":9007199254740993`,
		`"changed_small":42`,
		`"changed_str":"9007199254740993"`,
		`"changed_other_big":9007199254740994`,
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("want %s in %s", want, out)
		}
	}
}

// Normal JSON without 16+ digit runs takes the zero-allocation fast path.
func TestHasLongDigitsFastPath(t *testing.T) {
	normal := []byte(`{"model":"claude-sonnet-4","max_tokens":8192,"messages":[{"role":"user","content":"hello 123456789012345"}]}`)
	if hasLongDigits(normal) {
		t.Fatal("15 digits tripped fast path")
	}
	if scanUnsafeInts(normal) != nil {
		t.Fatal("normal payload returned unsafe ints")
	}
	// 16 digits inside a string triggers hasLongDigits, but scanUnsafeInts
	// sees no unsafe numeric literal and returns nil.
	inStr := []byte(`{"id":"9007199254740993","n":123}`)
	if scanUnsafeInts(inStr) != nil {
		t.Fatal("string digits should not produce unsafe int entries")
	}
}

func TestMiddlewareUnsafeIntFollowsToolUse(t *testing.T) {
	const input = `{"messages":[
		{"role":"user","content":"first"},
		{"role":"assistant","content":[{"type":"tool_use","name":"get","input":{"id":"same-user","order_id":9007199254740993},"id":"a"}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"a","content":"ok"}]},
		{"role":"user","content":"second"},
		{"role":"assistant","content":[{"type":"tool_use","name":"get","id":"b","input":{"id":"same-user","order_id":9007199254740992}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"b","content":"ok"}]}
	]}`
	for _, x := range []struct {
		name, edit, want string
	}{
		{"delete first", "body.messages.splice(0, 3);", "b:9007199254740992"},
		{"delete second", "body.messages.splice(3, 3);", "a:9007199254740993"},
		{"swap", "body.messages = body.messages.slice(3).concat(body.messages.slice(0, 3));", "b:9007199254740992 a:9007199254740993"},
		{"prepend", `body.messages.unshift({role:"system",content:"hello"});`, "a:9007199254740993 b:9007199254740992"},
		{"unchanged", "", "a:9007199254740993 b:9007199254740992"},
	} {
		t.Run(x.name, func(t *testing.T) {
			use(t, file(t, "export default { onRequest(body) { "+x.edit+" return body; } }"))
			r := Begin(info())
			defer r.End()
			out, rej := r.Request([]byte(input))
			if rej != nil {
				t.Fatal(rej)
			}
			var got []string
			for _, m := range gjson.GetBytes(out, "messages").Array() {
				if m.Get("role").Str == "assistant" {
					p := m.Get("content.0")
					got = append(got, p.Get("id").Str+":"+p.Get("input.order_id").Raw)
				}
			}
			if strings.Join(got, " ") != x.want {
				t.Fatalf("got %v, want %s", got, x.want)
			}
		})
	}
}

func TestUnsafeIntAmbiguousDeletion(t *testing.T) {
	src := scanUnsafeInts([]byte(`[9007199254740993,9007199254740992]`))
	const out = `[9007199254740992]`
	if got := restoreUnsafeInts([]byte(out), src); string(got) != out {
		t.Fatalf("restored deleted literal: %s", got)
	}
}

func TestMiddlewareUnsafeIntEditedID(t *testing.T) {
	for _, prefix := range []string{"", "input."} {
		t.Run(prefix+"id", func(t *testing.T) {
			use(t, file(t, `export default { onRequest(body) { body.`+prefix+`id = "new"; return body; } }`))
			r := Begin(info())
			defer r.End()
			in := `{"id":"old","order_id":9007199254740993}`
			if prefix != "" {
				in = `{"id":"call","input":` + in + `}`
			}
			out, rej := r.Request([]byte(in))
			if rej != nil || gjson.GetBytes(out, prefix+"id").Str != "new" || gjson.GetBytes(out, prefix+"order_id").Raw != "9007199254740993" {
				t.Fatalf("output %s, reject %v", out, rej)
			}
		})
	}
}

func TestUnsafeIntCallAnchors(t *testing.T) {
	for _, key := range []string{"call_id", "tool_use_id"} {
		t.Run(key, func(t *testing.T) {
			a := `{"` + key + `":"a","n":9007199254740993}`
			rounded := strings.Replace(a, "993", "992", 1)
			b := strings.Replace(rounded, `"a"`, `"b"`, 1)
			src := scanUnsafeInts([]byte("[" + a + "," + b + "]"))
			for _, x := range []struct{ out, want string }{
				{"[" + b + "]", "[" + b + "]"},
				{"[" + rounded + "]", "[" + a + "]"},
				{"[" + b + "," + rounded + "]", "[" + b + "," + a + "]"},
			} {
				if got := restoreUnsafeInts([]byte(x.out), src); string(got) != x.want {
					t.Fatalf("got %s, want %s", got, x.want)
				}
			}
		})
	}
}

func TestUnsafeIntLeftovers(t *testing.T) {
	for _, x := range []struct{ in, out, want string }{
		{`[9007199254740993]`, `[9007199254740992,9007199254740992]`, `[9007199254740992,9007199254740992]`},
		{`[9007199254740993,9007199254740993]`, `[9007199254740992]`, `[9007199254740993]`},
		{`[9007199254740993,9007199254740992]`, `[0,9007199254740992,9007199254740992]`, `[0,9007199254740993,9007199254740992]`},
		{`[{"id":"a","n":9007199254740993}]`, `[{"id":"b","n":9007199254740992},{"id":"a","n":9007199254740992}]`, `[{"id":"b","n":9007199254740992},{"id":"a","n":9007199254740993}]`},
	} {
		if got := restoreUnsafeInts([]byte(x.out), scanUnsafeInts([]byte(x.in))); string(got) != x.want {
			t.Errorf("got %s, want %s", got, x.want)
		}
	}
}
