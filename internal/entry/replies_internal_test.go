package entry

import (
	"encoding/json"
	"testing"
)

// TestHandoffWordsEndMarks (BAT-105): a hand-off's words keep a sentence's
// own end mark in any script, and an ellipsis, with no full stop added; a
// closing parenthesis still takes one; a step of only full stops is left out.
func TestHandoffWordsEndMarks(t *testing.T) {
	for _, c := range []struct {
		stopped string
		next    []string
		want    string
	}{
		{"Layout built", []string{"Merge (after review)"}, "Layout built. Next: Merge (after review)."},
		{"Layout built", []string{"Check the layout…"}, "Layout built. Next: Check the layout…"},
		{"レイアウト完了。", []string{"A5で印刷する？"}, "レイアウト完了。 Next: A5で印刷する？"},
		{"Layout built", []string{"出荷！"}, "Layout built. Next: 出荷！"},
		{"Layout built", []string{"...", " ", "Merge"}, "Layout built. Next: Merge."},
	} {
		b, _ := json.Marshal(map[string]any{"stopped_at": c.stopped, "next": c.next})
		if got := handoffWords(string(b), ""); got != c.want {
			t.Errorf("handoffWords(%q, %q) = %q; want %q", c.stopped, c.next, got, c.want)
		}
	}
}
