package ticket

import (
	"strings"
	"testing"

	"baton/internal/core"
)

// TestArcBlockBudget (CMA-G1; R238, R240, R245): a child's arc block at
// its largest in 2d's four texts, a 29-character key, each text at 120
// bytes and the place at its widest, "Next #50, <key>", is held within
// 460 bytes by cutting the goal, which ends in "…"; the no-gos, the
// done-when and the place are kept whole. With a key of five characters
// nothing past the 120-byte cut is cut. When the goal cannot hold the
// block alone, the no-gos are cut from the last line back, never the
// done-when: no input through the API reaches that, so a key longer than
// its pattern allows forces it.
func TestArcBlockBudget(t *testing.T) {
	for _, text := range []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "漢"}, {"quote-heavy", `"`}, {"six-byte", "\x01"}} {
		t.Run(text.name, func(t *testing.T) {
			x := func(n int) string { return strings.Repeat(text.fill, n) }
			b := largestArcBlock(x)
			want := *b
			before := core.EncodedLen(b)
			fitArcBlock(b)
			n := core.EncodedLen(b)
			t.Logf("the block at its widest: %d bytes before the hold, %d after; the goal %d bytes", before, n, strLen(b.Goal)-2)
			if n > ArcBlockBudget || !strings.HasSuffix(b.Goal, core.Ellipsis) || b.NoGos != want.NoGos || b.DoneWhen != want.DoneWhen ||
				b.Place != want.Place || b.Key != want.Key {
				t.Errorf("the block at its widest is %d bytes, goal %q, no-gos %d bytes, done-when %d bytes; want within %d, the goal cut and marked, the rest whole",
					n, b.Goal, strLen(b.NoGos)-2, strLen(b.DoneWhen)-2, ArcBlockBudget)
			}
			short := largestArcBlock(x)
			short.Key, short.Place = "PA-20", "Next #50, PA-20"
			whole := *short
			fitArcBlock(short)
			if *short != whole {
				t.Errorf("a block with a short key was cut: %d bytes", core.EncodedLen(short))
			}
			// The key leaves the block 20 bytes over once the goal is cut
			// to its mark.
			long := largestArcBlock(x)
			line, _ := cutBytes(x(40), 40)
			long.NoGos = line + "\n" + line
			probe := *long
			probe.Key, probe.Goal = "", core.Ellipsis
			long.Key = strings.Repeat("K", ArcBlockBudget+20-core.EncodedLen(&probe))
			fitArcBlock(long)
			if n := core.EncodedLen(long); n > ArcBlockBudget || long.Goal != core.Ellipsis || !strings.HasPrefix(long.NoGos, line+"\n") ||
				!strings.HasSuffix(long.NoGos, core.Ellipsis) || long.DoneWhen != want.DoneWhen {
				t.Errorf("a block the goal cannot hold is %d bytes, goal %q, no-gos %q, done-when %d bytes; want the goal and then the last no-go cut and marked, the done-when whole",
					n, long.Goal, long.NoGos, strLen(long.DoneWhen)-2)
			}
		})
	}
}
