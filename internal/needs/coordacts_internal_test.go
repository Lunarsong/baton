package needs

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestFinishedActsCut: a Finished row's words, a reason of many-byte
// characters included, are cut to ActText characters, not bytes;
// a drop's undo is restore and a Won't fix's reopen.
func TestFinishedActsCut(t *testing.T) {
	long := strings.Repeat("ü", 300)
	what, undo := actWords(coordAct{typ: "ticket.transitioned", actor: "lead-coord"}, actPayload{Key: "PA-3", To: "dropped", Reason: long})
	if n := utf8.RuneCountInString(what); n != ActText || undo != "restore" || !strings.HasPrefix(what, "lead-coord dropped PA-3: üü") {
		t.Fatalf("a drop's row: %d characters, undo %q, %q", n, undo, what)
	}
	short, undo := actWords(coordAct{typ: "ticket.transitioned", actor: "lead-coord"},
		actPayload{Key: "PA-3", To: "wont-fix", Fields: map[string]any{"wont_fix_reason": "Out of scope."}})
	if undo != "reopen" || short != "lead-coord moved PA-3 to wont-fix: Out of scope." {
		t.Fatalf("a Won't fix's row: undo %q, %q", undo, short)
	}
}
