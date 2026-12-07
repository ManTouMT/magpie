package usage

import "testing"

func TestAppendMsgKeysDistinguishesDifferentRequestIDs(t *testing.T) {
	c := &rowChunk{}
	c.add(Row{Record: Record{RequestID: "req-first", Input: 100}}, "msg_shared", 1, false)
	c.add(Row{Record: Record{RequestID: "req-second", Input: 200}}, "msg_shared", 2, false)
	c.add(Row{Record: Record{RequestID: "req-first", Input: 100}}, "msg_shared", 3, false)

	keys := appendMsgKeys(nil, c)
	if len(keys) != 3 {
		t.Fatalf("len(keys) = %d, want 3", len(keys))
	}
	if keys[0].id() == keys[1].id() {
		t.Fatalf("distinct request IDs with same message ID produced identical msgKey")
	}
	if keys[0].id() != keys[2].id() {
		t.Fatalf("same message ID and request ID produced different msgKeys")
	}
}
