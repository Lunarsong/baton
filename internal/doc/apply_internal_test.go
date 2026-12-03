package doc

import (
	"slices"
	"testing"
)

// TestApplyOnto (R350): applyOnto keeps two sections the proposal adds
// together after the section before them, moves a section to its place in
// the proposal, starts a section after one that ends without a newline on
// a line of its own, and names a moved section or its place when either
// was saved since.
func TestApplyOnto(t *testing.T) {
	const three = "# T\n\n## A\n\na\n\n## B\n\nb\n\n## C\n\nc\n\n"
	cases := []struct {
		name, base, prop, cur, want string
		conflict                    []string
	}{
		{name: "two added together", base: three, prop: "# T\n\n## A\n\na\n\n## X\n\nx\n\n## Y\n\ny\n\n## B\n\nb\n\n## C\n\nc\n\n",
			cur: "# T\n\n## A\n\na\n\n## B\n\nb\n\n## C\n\nc2\n\n", want: "# T\n\n## A\n\na\n\n## X\n\nx\n\n## Y\n\ny\n\n## B\n\nb\n\n## C\n\nc2\n\n"},
		{name: "a move", base: three, prop: "# T\n\n## C\n\nc\n\n## A\n\na\n\n## B\n\nb\n\n",
			cur: "# T\n\n## A\n\na\n\n## B\n\nb2\n\n## C\n\nc\n\n", want: "# T\n\n## C\n\nc\n\n## A\n\na\n\n## B\n\nb2\n\n"},
		{name: "a moved section saved", base: three, prop: "# T\n\n## C\n\nc\n\n## A\n\na\n\n## B\n\nb\n\n",
			cur: "# T\n\n## A\n\na\n\n## B\n\nb\n\n## C\n\nc2\n\n", conflict: []string{"h4"}},
		{name: "a move's place saved", base: three, prop: "# T\n\n## C\n\nc\n\n## A\n\na\n\n## B\n\nb\n\n",
			cur: "# T2\n\n## A\n\na\n\n## B\n\nb\n\n## C\n\nc\n\n", conflict: []string{"h1"}},
		{name: "no newline at a section's end", base: "# T\n\n## A\n\na\n", prop: "# T\n\n## A\n\na\n\n## Y\n\ny",
			cur: "# T\n\n## A\n\na\n## X\n\nx\n", want: "# T\n\n## A\n\na\n\n## Y\n\ny\n## X\n\nx\n"},
		{name: "the title changed by both", base: three, prop: "# T2\n\n## A\n\na\n\n## B\n\nb\n\n## C\n\nc\n\n",
			cur: "# T3\n\n## A\n\na\n\n## B\n\nb\n\n## C\n\nc\n\n", conflict: []string{"h1"}},
		{name: "a removed section moved since", base: three, prop: "# T\n\n## A\n\na\n\n## B\n\nb\n\n",
			cur: "# T\n\n## C\n\nc\n\n## A\n\na\n\n## B\n\nb\n\n", conflict: []string{"h4"}},
		{name: "added after a section another save added after", base: three, prop: "# T\n\n## A\n\na\n\n## X\n\nx\n\n## B\n\nb\n\n## C\n\nc\n\n",
			cur: "# T\n\n## A\n\na\n\n## N\n\nn\n\n## B\n\nb\n\n## C\n\nc\n\n", want: "# T\n\n## A\n\na\n\n## X\n\nx\n\n## N\n\nn\n\n## B\n\nb\n\n## C\n\nc\n\n"},
	}
	for _, tc := range cases {
		bs, bad := Split(tc.base, nil, "")
		cs, bad2 := splitFrom(tc.cur, bs, tc.base, maxID(bs))
		ps, bad3 := splitFrom(tc.prop, bs, tc.base, max(maxID(bs), maxID(cs)))
		if len(bad)+len(bad2)+len(bad3) > 0 {
			t.Fatalf("%s: split: %v %v %v", tc.name, bad, bad2, bad3)
		}
		text, conflict, err := applyOnto(tc.base, tc.prop, tc.cur, bs, ps, cs)
		if err != nil || text != tc.want || !slices.Equal(conflict, tc.conflict) {
			t.Errorf("%s: applyOnto = %q, %v, %v; want %q, %v", tc.name, text, conflict, err, tc.want, tc.conflict)
		}
	}
}
