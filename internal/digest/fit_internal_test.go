package digest

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/identity"
	"baton/internal/similar"
)

// TestDigestFitAtLimits (slice 2d plan, sections 5 and 7; R170, CT2D-G9;
// guard digest_fit): with every part at 50 rows at the write limits, in
// each of section 5's four texts (Latin, a three-byte script, quote-heavy
// text and a six-byte escape), and the windows and claims lines of 12
// workspaces (slice 3's ruling 18: the claims part second), the digest
// is cut from the end to 6,144 bytes; each part keeps at least its first
// row, its count and its call, each row is within 160 bytes and a row
// whose text was cut at least 154, and used_bytes is its size. It logs the floor (every part at its first row) and the five
// ready rows' bytes.
func TestDigestFitAtLimits(t *testing.T) {
	for _, text := range []struct{ name, fill string }{{"latin", "x"}, {"three-byte", "界"}, {"quote-heavy", `"`}, {"six-byte", "\x01"}} {
		t.Run(text.name, func(t *testing.T) { digestFitAt(t, strings.Repeat(text.fill, 200)) })
	}
}

// digestFitAt is TestDigestFitAtLimits in one text; long is a title at its
// limit, 200 characters.
func digestFitAt(t *testing.T, long string) {
	rows := func(n int, row api.DigestRow) []api.DigestRow {
		out := make([]api.DigestRow, n)
		for i := range out {
			out[i] = row
		}
		return out
	}
	full := func() *api.Digest {
		d := &api.Digest{Warning: "baton 1.0.3 is older than this server's 1.1.0; update when you can."}
		for i := range 12 {
			ws := api.DigestWindow{Workspace: "WORKSPACE" + string(rune('A'+i)), Since: 999_999_999_999_999_999, AsOfSeq: 999_999_999_999_999_999}
			if i < MaxWindows {
				d.Header.Workspaces = append(d.Header.Workspaces, ws)
				d.Header.Claims = append(d.Header.Claims, api.DigestClaimsLine{Workspace: ws.Workspace, Held: 999, Limit: 999,
					Role: strings.Repeat("r", 40), RoleHeld: 999, RoleLimit: 999})
			} else {
				d.Header.More++
			}
		}
		lost := api.DigestRow{Ticket: "WORKSPACEA-999999999", Text: "lost: " + strings.Repeat("h", 40) + " took it over at 23:59, \"" + long + "\"",
			Why: WhyTakenOver, Seq: 999_999_999_999_999_999}
		other := api.DigestRow{Ticket: "WORKSPACEA-999999999", Text: "held by your session s_" + strings.Repeat("0", 26) + ", " + strings.Repeat("s", 40) +
			", lease 999 min left", Why: WhyResume}
		d.Claims = part(append(rows(25, lost), rows(25, other)...), CallClaims)
		po := api.DigestRow{Ticket: "WORKSPACEA-999999999", Entry: "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Read: "entry.get", Text: long,
			Why: WhyNotPickedUp, Seq: 999_999_999_999_999_999}
		d.PassedOn = part(rows(50, po), CallPassedOn)
		dec := api.DigestRow{Decision: "WORKSPACEA-D999999999", Ticket: "WORKSPACEA-999999999", Text: long, Why: "decide", Seq: 999_999_999_999_999_999}
		tk := api.DigestRow{Ticket: "WORKSPACEA-999999999", Text: long, Why: api.BehindHandoff, Seq: 999_999_999_999_999_999}
		item := api.DigestRow{Ticket: "WORKSPACEA-999999999", Item: "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Text: long, Why: "role " + strings.Repeat("r", 40)}
		ready := api.DigestRow{Ticket: "WORKSPACEA-999999999", Text: long, Why: "active, no open wait, last hand-off's role " + strings.Repeat("r", 40),
			Blocks: "to in-review: required_fields_missing, fields." + strings.Repeat("f", 64)}
		d.Answers = api.DigestAnswers{Answered: part(rows(50, dec), CallAnswered), Waiting: part(rows(50, dec), CallWaiting),
			Superseded: part(rows(50, dec), CallSuperseded)}
		d.Behind, d.Owed = part(rows(50, tk), CallBehind), part(rows(50, tk), CallOwed)
		d.MyOpenItems, d.ReadyForMe = part(rows(50, item), CallItems), part(rows(50, ready), CallReady)
		q := api.DigestRow{Ticket: "WORKSPACEA-999999999", Entry: "e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Read: "entry.get", Text: long, Why: api.SectionAnswer}
		d.ForPeople, d.AnswerWith = peoplePart(rows(50, q), 0), AnswerWith
		also := api.DigestRow{Ticket: "WORKSPACEA-999999999", Text: long, Why: similar.MayAlsoFix("WORKSPACEA-999999999")}
		d.MayAlsoResolve = part(rows(MayAlsoRows, also), "")
		d.MayAlsoResolve.Count = 50
		return d
	}
	d := full()
	readyBytes, _ := canon.Marshal(d.ReadyForMe)
	if err := fit(d, identity.DigestBudget); err != nil {
		t.Fatal(err)
	}
	b, err := canon.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > identity.DigestBudget || d.UsedBytes != len(b) {
		t.Fatalf("the digest at the limits is %d bytes, used_bytes %d; want at most %d", len(b), d.UsedBytes, identity.DigestBudget)
	}
	for name, p := range map[string]api.DigestPart{"answered": d.Answers.Answered, "waiting": d.Answers.Waiting,
		"superseded": d.Answers.Superseded, "claims": d.Claims, "behind": d.Behind, "owed": d.Owed, "my_open_items": d.MyOpenItems, "ready_for_me": d.ReadyForMe} {
		if len(p.Rows) == 0 || p.Count != 50 || p.Call == "" {
			t.Errorf("%s keeps %d rows, count %d, call %q; want its first row, 50 and its call", name, len(p.Rows), p.Count, p.Call)
		}
		for _, r := range p.Rows {
			rb, _ := canon.Marshal(r)
			if len(rb) > RowBudget {
				t.Errorf("a %s row is %d bytes", name, len(rb))
			}
			// A row whose text was cut keeps what fits: it ends within one
			// escape's width of the budget, whatever its text costs marshalled.
			if cut := strings.HasSuffix(r.Text, "…") || strings.HasSuffix(r.Why, "…") || strings.HasSuffix(r.Blocks, "…"); cut && len(rb) < RowBudget-6 {
				t.Errorf("a %s row with its text cut is %d bytes; want at least %d", name, len(rb), RowBudget-6)
			}
		}
	}
	if len(d.Answers.Answered.Rows) != PartRows {
		t.Errorf("the first part keeps %d rows; the cut runs from the end", len(d.Answers.Answered.Rows))
	}
	if d.ForPeople.Count != 50 || d.ForPeople.Call != CallForPeople {
		t.Errorf("for_people keeps count %d, call %q; want 50 and its call", d.ForPeople.Count, d.ForPeople.Call)
	}
	if len(d.MayAlsoResolve.Rows) != 0 || d.MayAlsoResolve.Count != 50 {
		t.Errorf("may_also_resolve keeps %d rows, count %d; want none, cut first, and 50", len(d.MayAlsoResolve.Rows), d.MayAlsoResolve.Count)
	}
	floor := full()
	for _, p := range []*api.DigestPart{&floor.Answers.Answered, &floor.Answers.Waiting, &floor.Answers.Superseded, &floor.Claims, &floor.Behind,
		&floor.Owed, &floor.MyOpenItems, &floor.ReadyForMe} {
		p.Rows = p.Rows[:1]
	}
	floor.ForPeople.Rows, floor.AnswerWith = []api.DigestRow{}, ""
	floor.MayAlsoResolve.Rows = []api.DigestRow{}
	fb, _ := canon.Marshal(floor)
	t.Logf("at the limits: %d bytes after the cut; the floor %d bytes; the 5 ready rows with their count and call %d bytes",
		len(b), len(fb), len(readyBytes))
}

// TestDigestFitCutsFocusFirst (arcs plan, sections 2 and 5; RA3-G1; R239,
// R240; guard digest_fit): the focus line is on the cut side, cut whole
// before any row, as the arc parts are; a digest within its budget keeps it.
func TestDigestFitCutsFocusFirst(t *testing.T) {
	row := api.DigestRow{Ticket: "PA-1", Text: strings.Repeat("x", 100)}
	digest := func() *api.Digest {
		return &api.Digest{Header: api.DigestHeader{Workspaces: []api.DigestWindow{}}, Focus: strings.Repeat("f", FocusBudget),
			ReadyForMe: part([]api.DigestRow{row, row, row}, CallReady)}
	}
	// used_bytes takes four digits here, as it does once fit sets it.
	d := digest()
	d.UsedBytes = 1000
	whole, _ := canon.Marshal(d)
	if err := fit(d, len(whole)); err != nil {
		t.Fatal(err)
	}
	if len(d.Focus) != FocusBudget {
		t.Errorf("a digest within its budget lost its focus line: %q", d.Focus)
	}
	d = digest()
	if err := fit(d, len(whole)-1); err != nil {
		t.Fatal(err)
	}
	if d.Focus != "" || len(d.ReadyForMe.Rows) != 3 {
		t.Errorf("a digest one byte over keeps the focus %q and %d ready rows; want the focus cut and 3 rows", d.Focus, len(d.ReadyForMe.Rows))
	}
}

// TestDigestFitCutsMayAlsoFirst (find-step plan, section 6; R447):
// may_also_resolve is on the cut side, its rows cut first, whole, before
// the focus line, its count kept; a digest within its budget keeps them.
func TestDigestFitCutsMayAlsoFirst(t *testing.T) {
	row := api.DigestRow{Ticket: "PA-12", Text: strings.Repeat("x", 100), Why: similar.MayAlsoFix("PA-7")}
	digest := func() *api.Digest {
		return &api.Digest{Header: api.DigestHeader{Workspaces: []api.DigestWindow{}}, Focus: strings.Repeat("f", FocusBudget),
			MayAlsoResolve: api.DigestPart{Rows: []api.DigestRow{row, row, row}, Count: 4}}
	}
	// used_bytes takes four digits here, as it does once fit sets it.
	d := digest()
	d.UsedBytes = 1000
	whole, _ := canon.Marshal(d)
	if err := fit(d, len(whole)); err != nil {
		t.Fatal(err)
	}
	if len(d.MayAlsoResolve.Rows) != 3 || len(d.Focus) != FocusBudget {
		t.Errorf("a digest within its budget keeps %d may_also_resolve rows and the focus %q; want 3 and the focus", len(d.MayAlsoResolve.Rows), d.Focus)
	}
	d = digest()
	if err := fit(d, len(whole)-1); err != nil {
		t.Fatal(err)
	}
	if len(d.MayAlsoResolve.Rows) != 0 || d.MayAlsoResolve.Count != 4 || len(d.Focus) != FocusBudget {
		t.Errorf("a digest one byte over keeps %d may_also_resolve rows, count %d, focus %q; want none, 4 and the focus",
			len(d.MayAlsoResolve.Rows), d.MayAlsoResolve.Count, d.Focus)
	}
}

// TestJoinFocus: the digest's one focus line holds each workspace's line
// whole, joined by " | " while they fit, the rest counted; the first line
// alone when the count does not fit beside it.
func TestJoinFocus(t *testing.T) {
	a, b, c := "PA-1 now", "PB-2 now", "Release 2.0: PC-3, PC-4, PC-5 now; PC-6 paused"
	two := a + " | " + b + " | 1 more workspace"
	for _, x := range []struct {
		lines  []string
		budget int
		want   string
	}{
		{nil, 200, ""},
		{[]string{a}, 200, a},
		{[]string{a, b, c}, 200, a + " | " + b + " | " + c},
		{[]string{a, b, c}, len(two), two},
		{[]string{a, b, c}, len(two) - 1, a + " | 2 more workspaces"},
		{[]string{a, b}, len(a), a},
	} {
		if got := joinFocus(x.lines, x.budget); got != x.want {
			t.Errorf("joinFocus(%q, %d) = %q; want %q", x.lines, x.budget, got, x.want)
		}
	}
}
