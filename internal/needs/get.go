package needs

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/claim"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/identity"
	"baton/internal/item"
	"baton/internal/merge"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/secevent"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
)

var (
	guardNeedsSections = guard.Declare("needs_sections",
		"the one count adds FYI and what the caller asked of someone else to what waits on it")
	guardCheckMarker = guard.Declare("check_marker",
		"Check counts every row of its 30 days, acknowledged or not")
	guardCheckOneRow = guard.Declare("check_one_row_per_ticket",
		"a Not moved ticket that is also stale makes two Check rows, and its stale row comes back once the Not moved one is acknowledged")
	guardFyiMarker = guard.Declare("fyi_marker",
		"FYI shows every row of its 30 days, dismissed or not")
	guardCheckScope = guard.Declare("check_scope",
		"a Check row from a workspace the person is not in shows its key and its words")
	guardCheckDecision = guard.Declare("check_decision",
		"Check and FYI show nothing of decisions: no default applied, no agent's answer, nothing gone moot")
	guardCheckSecurity = guard.Declare("check_security",
		"Check shows nothing of an agent's refused human-only attempts or connection_mismatch")
	guardCheckGrants = guard.Declare("check_grants",
		"Check shows nothing of a grant's uses or a refused pickup")
	guardFyiWaits = guard.Declare("fyi_waits",
		"FYI shows nothing of waits satisfied on the person's tickets, or of items a close dropped")
	guardCheckClaims = guard.Declare("check_claims",
		"Check shows nothing of the person's agents' claims: no forced takeover, stranded or stopped claim, or stale ticket")
	guardNeedsReview = guard.Declare("needs_review",
		"Review shows nothing: no ticket in a review state waits on the caller, and none counts")
	guardReviewPart = guard.Declare("needs_review_part",
		"Review is read with the owed rows, so one that runs out of time fails the whole read")
	guardAskedAccept = guard.Declare("asked_accept",
		"an answer the asker accepted stays counted in You asked")
	guardAskedReplyAside = guard.Declare("asked_reply_aside",
		"a reply the asker set aside stays on its open You asked question")
	guardAskedFit = guard.Declare("asked_fit",
		"a You asked question row fits an owed row's 420 bytes, its answer cut with a newest entry's, and keeps by")
	guardFyiReplyDays = guard.Declare("fyi_reply_days",
		"FYI shows replies on the person's tickets for Check's 30 days, not 7")
	guardAskedAgent = guard.Declare("asked_agent",
		"an agent's answered questions are counted in its total, as a person's are")
	guardAskedOrder = guard.Declare("asked_order",
		"You asked lists the caller's decisions first, ahead of its questions")
	guardFitCounted = guard.Declare("fit_counted",
		"needs.get's fit cuts You asked's rows, answered questions too, before FYI's")
	guardAskedCursor = guard.Declare("asked_cursor",
		"section=asked's cursor holds the row's key alone, not the run it is in")
	guardFyiMentionOnce = guard.Declare("fyi_mention_once",
		"FYI shows an entry that mentions the person on a ticket it filed twice, as a mention and as a reply")
	guardFyiAgent = guard.Declare("fyi_agent_mention",
		"an agent's FYI and the digest show the document comments that mention it (R365)")
	guardFyiAgentEntry = guard.Declare("fyi_agent_entry_mention",
		"an agent's FYI and the digest show no entry that mentions it (R376)")
)

// The action sections, in needs.get's order (slice 2c plan, section 0;
// R226's Review after Unblock).
var actionSections = []string{api.SectionDecide, api.SectionRatify, api.SectionApprove, api.SectionAnswer, api.SectionUnblock,
	api.SectionReview}

// fyiSources are the Check rows that are FYI's: shown, never counted.
var fyiSources = map[string]bool{"moot": true, "superseded": true, "overridden": true, "stood": true, "wait_satisfied": true,
	"item_dropped": true, "not_duplicate": true, api.CheckReply: true, api.CheckMention: true, api.CheckReplied: true}

// replyDays is how far back FYI reads replies on the person's tickets and
// mentions of the person (D71; R254), not checkDays.
const replyDays = api.ReplyDays * 24 * time.Hour

// checkDays is how far back Check and FYI read.
const checkDays = api.CheckDays * 24 * time.Hour

// needs.get's parts (R225): the owed rows (Decide to Unblock), Review, You
// asked, and Check and FYI, and the sections each fills. An agent's Check is its
// own Not moved tickets, each with the move it needs (R382, R384), and its
// FYI is the document comments that mention it (R365).
const (
	partOwed   = "owed"
	partReview = "review"
	partAsked  = "asked"
	partCheck  = "check"
	// partNews is News (BAT-240), a part only of a read with since.
	partNews = "news"
)

var partSections = map[string][]string{
	partOwed:   {api.SectionDecide, api.SectionRatify, api.SectionApprove, api.SectionAnswer, api.SectionUnblock},
	partReview: {api.SectionReview},
	partAsked:  {api.SectionAsked},
	partCheck:  {api.SectionCheck, api.SectionFYI},
	partNews:   {api.SectionNews},
}

// partsOf orders the parts a read reads: the owed rows, Review, You asked,
// then Check and FYI; a section read reads its own part first, so a section a
// busy server left unread is read again ahead of the rest.
func partsOf(section string, human bool) []string {
	human = human || !guardFyiAgent.Off()
	parts := []string{partOwed, partReview, partAsked}
	if human {
		parts = append(parts, partCheck)
	}
	first := partOwed
	switch section {
	case api.SectionReview:
		first = partReview
	case api.SectionAsked:
		first = partAsked
	case api.SectionCheck, api.SectionFYI:
		if human {
			first = partCheck
		}
	}
	out := []string{first}
	for _, p := range parts {
		if p != first {
			out = append(out, p)
		}
	}
	return out
}

// slowPart, when set (by tests), runs at the start of each part.
var slowPart atomic.Pointer[func(ctx context.Context, q store.Queryer, part string) error]

// needsGet is needs.get: the Dashboard's Waiting on you, in one read of every workspace the
// caller is in, each workspace's head read first (P-14): every section's
// count and first rows, within 16 KB; with fields=counts the counts alone,
// within 1 KB; with section= one section paged. Its parts read in order,
// the later ones on what is left of the read limit: a part that runs out is
// named in unread, its sections counting 0 (R225).
func needsGet(ctx context.Context, c *core.ReadCmd, in *api.NeedsGetIn) (*api.NeedsGetOut, error) {
	var after *rowKey
	if in.Others && (in.Section != api.SectionDecide && in.Section != api.SectionApprove || in.Fields != "") {
		return nil, problem.Validation("others", "others pages Decide's or Approve's quiet line: send it with section=decide or section=approve, without fields.")
	}
	if in.Cursor != "" {
		if in.Section == "" {
			return nil, problem.Validation("cursor", "cursor pages one section: send it with section.")
		}
		k, err := decodeCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		after = k
	}
	if in.Group != "" && in.Section != api.SectionCheck {
		return nil, problem.Validation("group", "group lists one Check line's tickets: send it with section=check.")
	}
	if err := checkNews(in); err != nil {
		return nil, err
	}
	out := &api.NeedsGetOut{}
	withNews := in.Since != "" && in.Fields != "counts"
	var at newsCursor
	if in.Since != "" {
		var err error
		if at, err = parseNews(in.Since); err != nil {
			return nil, err
		}
	}
	if withNews {
		// Where the caller stands until its news is read.
		out.NextSince, out.Epoch = in.Since, in.Epoch
	}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		spaces, err := scopeOf(ctx, q, c.Actor)
		if err != nil {
			return err
		}
		// Read before the parts, so a busy server never leaves it out: an
		// open page takes a number that comes back for one that grew.
		if in.Fields == "counts" {
			if out.Redactions, out.LastRedaction, err = redactionsIn(ctx, q, spaces); err != nil {
				return errorf("needs.get: redactions", err)
			}
		}
		if in.Fields == "" {
			out.Heads = map[string]int64{}
			for i, s := range spaces {
				if i < api.NeedsWorkspacesMax {
					out.Heads[s.key] = s.head
				} else {
					out.HeadsMore++
				}
			}
		}
		p := partyOf(c.Actor, spaces)
		var rows, review, asked, quiet []api.OwedRow
		var checks, fyis, members []api.CheckRow
		elsewhere, answers := 0, 0
		var news *newsRead
		owedRead := false
		days := checkSince(c.Now)
		acts := actsOnce(c.Actor, spaces, days)
		read := map[string]func(ctx context.Context, q store.Queryer) error{
			partOwed: func(ctx context.Context, q store.Queryer) (err error) {
				p, movesAt := p, int64(0)
				p.MovesAt = &movesAt
				if rows, err = owedRows(ctx, q, p, api.OwedDirBy, c.Now); err != nil {
					return errorf("needs.get", err)
				}
				if rows, err = coordinatorRows(ctx, q, c.Actor, p, rows, c.Now); err != nil {
					return errorf("needs.get: coordinator", err)
				}
				if movesAt > 0 {
					// Rounded up, so that the time has come when it is read again.
					out.LookAgainS = max((movesAt-c.Now+999)/1000, 1)
				}
				if in.Fields != "counts" {
					if err = mayTake(ctx, q, c.Actor, spaces, rows, c.Now); err != nil {
						return errorf("needs.get: may take", err)
					}
				}
				owedRead = true
				// R406: what the caller may still answer or approve, asked
				// of someone else; read only where a quiet line shows.
				if in.Fields != "counts" && (in.Section == "" || in.Section == api.SectionDecide || in.Section == api.SectionApprove) {
					if quiet, err = quietRows(ctx, q, p, c.Now); err != nil {
						return errorf("needs.get: others", err)
					}
				}
				return nil
			},
			// R226: the tickets in a review state that wait on the caller;
			// needs.get's alone, so owed.list and the board's "for you" stay
			// as they are.
			partReview: func(ctx context.Context, q store.Queryer) (err error) {
				if guardNeedsReview.Off() {
					return nil
				}
				if review, err = ticket.Review(ctx, q, c.Actor, p.Workspaces, c.Now); err != nil {
					return errorf("needs.get: review", err)
				}
				sortRows(review)
				return nil
			},
			partAsked: func(ctx context.Context, q store.Queryer) (err error) {
				asked, answers, err = askedRows(ctx, q, c, p)
				return errorf("needs.get: you asked", err)
			},
			partCheck: func(ctx context.Context, q store.Queryer) (err error) {
				// A read that shows no Check or FYI row counts them without their words.
				words := in.Fields != "counts" && (in.Section == "" || in.Section == api.SectionCheck || in.Section == api.SectionFYI)
				answer, err := answering(ctx, q, c, p, rows, owedRead)
				if err != nil {
					return errorf("needs.get: check", err)
				}
				checks, fyis, elsewhere, err = checkRows(ctx, q, c, spaces, words, true, answer, days, acts)
				if err == nil && c.Actor.Kind == core.KindHuman {
					// R403: a person's rows of one agent and situation are one
					// line; an agent's own Check keeps a row per ticket.
					checks, members, err = groupChecks(ctx, q, c.Actor.ID, spaces, checks, in.Group, words)
				}
				if err != nil || in.Since == "" {
					return errorf("needs.get: check", err)
				}
				own, err := lapsing(ctx, q, c.Actor, spaces, c.Now)
				checks = append(checks, own...)
				sortChecks(checks)
				return errorf("needs.get: claims about to lapse", err)
			},
			partNews: func(ctx context.Context, q store.Queryer) (err error) {
				limit := api.NewsRows
				if in.Section == api.SectionNews && in.Limit > 0 {
					limit = in.Limit
				}
				got, err := readNews(ctx, q, c.Actor, spaces, at, in, limit)
				if err == nil {
					news = got
				}
				return errorf("needs.get: news", err)
			},
		}
		// The first part fails the read as a whole; each later one reads
		// on what is left of the read limit, or is named unread (R225).
		// Beside a section's own rows, the others' counts take none of the
		// time a long read asked for (core's longread.go).
		later := c.Part
		if in.Section != "" && in.Section != api.SectionFinished {
			later = c.PartAside
		}
		parts := partsOf(in.Section, c.Actor.Kind == core.KindHuman)
		if withNews {
			// News is read first for its own section, else second: it is
			// short, and nothing else tells the caller of it.
			i := 1
			if in.Section == api.SectionNews {
				i = 0
			}
			parts = slices.Insert(parts, i, partNews)
		}
		for i, part := range parts {
			run := func(ctx context.Context, q store.Queryer) error {
				if slow := slowPart.Load(); slow != nil {
					if err := (*slow)(ctx, q, part); err != nil {
						return err
					}
				}
				return read[part](ctx, q)
			}
			if i == 0 || part == partReview && guardReviewPart.Off() {
				if err := run(ctx, q); err != nil {
					return err
				}
				continue
			}
			ok, err := later(ctx, q, run)
			if err != nil {
				return err
			}
			if !ok {
				out.Unread = append(out.Unread, partSections[part]...)
			}
		}
		rows = append(rows, review...)
		// Before the rows are fitted, so the mark is inside their budget.
		news.mark(rows, checks, fyis)
		news.place(out)
		// R465, R472: each row's project or effort, and its ticket's type
		// and state, before the rows are paged and fitted. It reads as a
		// later part does: a busy server, or a part it stopped (which ends
		// the read's transaction on PostgreSQL), leaves them out (R225).
		var arcs ticket.ArcIndex
		if in.Fields != "counts" {
			if _, err := c.Part(ctx, q, func(ctx context.Context, q store.Queryer) (err error) {
				arcs, err = rowArcs(ctx, q, spaces, [][]api.OwedRow{rows, asked, quiet}, [][]api.CheckRow{checks, fyis, members})
				return err
			}); err != nil {
				return errorf("needs.get: arcs", err)
			}
		}
		// Finished (BAT-249): a person's, read as a later part is, never
		// counted in the one count.
		var finished []api.FinishedRow
		if c.Actor.Kind == core.KindHuman {
			ok, err := later(ctx, q, func(ctx context.Context, q store.Queryer) (err error) {
				finished, err = finishedRows(ctx, q, c.Actor, spaces, days, acts)
				return err
			})
			if err != nil {
				return errorf("needs.get: finished", err)
			}
			if !ok {
				out.Unread = append(out.Unread, api.SectionFinished)
			}
		}
		bySection := map[string][]api.OwedRow{}
		for _, r := range rows {
			bySection[r.Section] = append(bySection[r.Section], r)
		}
		n := &out.Counts
		n.Finished = len(finished)
		if guardFinishedUncounted.Off() {
			n.Total += n.Finished
		}
		n.Decide, n.Ratify, n.Approve = len(bySection[api.SectionDecide]), len(bySection[api.SectionRatify]), len(bySection[api.SectionApprove])
		n.Answer, n.Unblock, n.Review, n.Check, n.FYI, n.Asked, n.Answers = len(bySection[api.SectionAnswer]), len(bySection[api.SectionUnblock]),
			len(bySection[api.SectionReview]), len(checks), len(fyis), len(asked)-answers, answers
		for _, r := range bySection[api.SectionApprove] {
			if r.Kind == "enrolment_request" || r.Kind == "proposal" {
				n.Requests++
			}
		}
		n.Total += n.Decide + n.Ratify + n.Approve + n.Answer + n.Unblock + n.Review + n.Check + n.Answers
		if guardNeedsSections.Off() {
			n.Total += n.FYI + n.Asked
		}
		if in.Fields == "counts" {
			return nil
		}
		if in.Section == api.SectionFinished {
			if len(finished) > api.FinishedMax {
				finished, out.FinishedMore = finished[:api.FinishedMax], len(finished)-api.FinishedMax
			}
			out.Finished = finished
			return nil
		}
		if in.Others {
			// The quiet line's rows, paged as the section's are, never
			// counted (R406).
			var mine []api.OwedRow
			for _, r := range quiet {
				if r.Section == in.Section {
					mine = append(mine, r)
				}
			}
			sortRows(mine)
			out.Sections = []api.NeedsSection{pageSection(in, after, map[string][]api.OwedRow{in.Section: mine}, nil, nil, nil, 0, arcs)}
			withOthers(out.Sections, quiet)
			out.Sections[0].Count, out.Sections[0].Asked = 0, nil
			listArcs(out, arcs)
			return nil
		}
		if in.Section == api.SectionNews {
			out.Sections = []api.NeedsSection{news.section()}
			fitNews(out, nil, news)
			return nil
		}
		if in.Section != "" {
			// A group's read pages its tickets in place of Check's lines;
			// the counts stay the lines'.
			if in.Group != "" {
				checks, elsewhere = members, 0
			}
			out.Sections = []api.NeedsSection{pageSection(in, after, bySection, asked, checks, fyis, elsewhere, arcs)}
			withOthers(out.Sections, quiet)
			sayAnswerWith(out)
			listArcs(out, arcs)
			return nil
		}
		// Start here (R464, R469), picked from every action row before
		// paging; a busy server leaves it out, as it does a later part
		// (R225).
		if _, err := c.Part(ctx, q, func(ctx context.Context, q store.Queryer) (err error) {
			out.Start, err = pickStart(ctx, q, c.Now, in, spaces, bySection)
			return err
		}); err != nil {
			return errorf("needs.get: start", err)
		}
		out.Sections = firstRows(in, bySection, asked, checks, fyis, elsewhere)
		withOthers(out.Sections, quiet)
		sayAnswerWith(out)
		if withNews {
			out.Sections = slices.Insert(out.Sections, 0, news.section())
		}
		fitNews(out, arcs, news)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// sayAnswerWith says how Answer's questions are answered, when one is listed.
func sayAnswerWith(out *api.NeedsGetOut) {
	for _, s := range out.Sections {
		if s.Section == api.SectionAnswer && len(s.Rows) > 0 {
			out.AnswerWith = api.AnswerWith("object")
		}
	}
}

// firstRows builds every section with its first rows: five of each action
// section, then every weigh-in past them (R427), five of Check, ten of
// FYI, and five of You asked under Decide; the workspace and urgency
// filters narrow the rows, never the counts.
func firstRows(in *api.NeedsGetIn, bySection map[string][]api.OwedRow, asked []api.OwedRow, checks, fyis []api.CheckRow, elsewhere int) []api.NeedsSection {
	var out []api.NeedsSection
	for _, s := range actionSections {
		all := bySection[s]
		shown := filterRows(all, "", in.Workspace, in.Urgency)
		sec := api.NeedsSection{Section: s, Count: len(all)}
		if len(shown) > api.NeedsRows {
			n := len(shown)
			shown = withLeans(shown[:api.NeedsRows], shown[api.NeedsRows:])
			sec.More = n - len(shown)
		}
		sec.Rows = fitted(shown)
		if s == api.SectionDecide || s == api.SectionAnswer {
			a := filterRows(askedOf(asked, s), "", in.Workspace, in.Urgency)
			if len(a) > api.NeedsRows {
				a = a[:api.NeedsRows]
			}
			sec.Asked = fittedAsked(a)
		}
		out = append(out, sec)
	}
	check := api.NeedsSection{Section: api.SectionCheck, Count: len(checks), Elsewhere: elsewhere}
	shown := filterChecks(checks, in.Workspace)
	if len(shown) > api.NeedsRows {
		check.More = len(shown) - api.NeedsRows
		shown = shown[:api.NeedsRows]
	}
	check.Checks = fittedChecks(shown)
	fyi := api.NeedsSection{Section: api.SectionFYI, Count: len(fyis)}
	shown = filterChecks(fyis, in.Workspace)
	if len(shown) > api.NeedsFYIRows {
		fyi.More = len(shown) - api.NeedsFYIRows
		shown = shown[:api.NeedsFYIRows]
	}
	fyi.Checks = fittedChecks(shown)
	return append(out, check, fyi)
}

// pageSection pages one section after the cursor; an action section's
// page counts the arcs its rows name within the read's budget.
func pageSection(in *api.NeedsGetIn, after *rowKey, bySection map[string][]api.OwedRow, asked []api.OwedRow, checks, fyis []api.CheckRow, elsewhere int,
	arcs ticket.ArcIndex) api.NeedsSection {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	sec := api.NeedsSection{Section: in.Section}
	switch in.Section {
	case api.SectionCheck, api.SectionFYI:
		list := checks
		if in.Section == api.SectionFYI {
			list = fyis
		} else {
			sec.Elsewhere = elsewhere
		}
		sec.Count = len(list)
		list = filterChecks(list, in.Workspace)
		start := 0
		if after != nil {
			for start < len(list) && !afterCheck(list[start], api.CheckCursor{At: after.Since, ID: after.Tie}) {
				start++
			}
		}
		list = list[start:]
		if len(list) > limit {
			sec.More = len(list) - limit
			list = list[:limit]
			last := list[len(list)-1]
			sec.NextCursor = encodeCursor(rowKey{Since: last.At, Tie: last.ID})
		}
		sec.Checks = fittedChecks(list)
		return sec
	}
	all := bySection[in.Section]
	if in.Section == api.SectionAsked {
		all = asked
	}
	sec.Count = len(all)
	rows := filterRows(all, "", in.Workspace, in.Urgency)
	key := keyOf
	if in.Section == api.SectionAsked {
		rows, key = fittedAsked(rows), askedKey
	} else {
		rows = fitted(rows)
		// The first page carries every weigh-in (R427), so a page after a
		// cursor leaves them out.
		if after != nil {
			rows = slices.DeleteFunc(rows, func(r api.OwedRow) bool { return r.Lean })
		}
	}
	left := len(rows)
	if after != nil {
		left = 0
		for _, r := range rows {
			if less(*after, key(r)) {
				left++
			}
		}
	}
	page, next := pageRows(rows, key, after, limit, func(rs []api.OwedRow, next string) int {
		s := sec
		s.Rows, s.NextCursor = rs, next
		return encodedPage(&s) + arcsSize(arcs, &api.NeedsGetOut{Sections: []api.NeedsSection{s}})
	}, api.NeedsMax)
	if after == nil && in.Section != api.SectionAsked && len(page) < len(rows) {
		rest := rows[len(page):]
		page = withLeans(page, rest)
		if !slices.ContainsFunc(rest, func(r api.OwedRow) bool { return !r.Lean }) {
			next = ""
		}
	}
	sec.Rows, sec.NextCursor, sec.More = page, next, left-len(page)
	if in.Section == api.SectionDecide || in.Section == api.SectionAnswer {
		a := askedOf(asked, in.Section)
		if len(a) > api.NeedsRows {
			a = a[:api.NeedsRows]
		}
		sec.Asked = fittedAsked(a)
	}
	return sec
}

// askedRows is You asked (ruling 30; D66 B; R241): the caller's answered
// questions to others, then its open ones, then the decisions it asked of
// someone else, so a page of section=asked never crowds out an answer. An
// answer is counted until the caller accepts it (its
// question read marker at or past the answer), replies or reopens; an
// accepted one leaves the list. An open question's reply is never
// counted, and a question read marker at or past it sets it aside. An agent's answers are listed and never
// counted: it acts on an answer through its wait and its next move, and
// Accept is a person's (R243).
func askedRows(ctx context.Context, q store.Queryer, c *core.ReadCmd, p api.Party) (rows []api.OwedRow, answers int, err error) {
	if rows, err = decision.AskedOf(ctx, q, p); err != nil {
		return nil, 0, err
	}
	sortRows(rows)
	qs, err := entry.Asked(ctx, q, p, c.Now-checkDays.Milliseconds())
	if err != nil || len(qs) == 0 {
		return rows, 0, err
	}
	accepted, err := questionMarkers(ctx, q, c.Actor.ID)
	if err != nil {
		return nil, 0, err
	}
	sortRows(qs)
	var waiting, open []api.OwedRow
	for _, r := range qs {
		switch {
		case r.State != api.EntryAnswered:
			// An open question's reply its asker set aside (Reopen, R306)
			// leaves the row until a newer one comes.
			if r.Answer != nil && accepted[r.Object] >= r.Answer.At && !guardAskedReplyAside.Off() {
				r.Answer, r.Truncated = nil, false
			}
			open = append(open, r)
		case r.Answer != nil && accepted[r.Object] >= r.Answer.At && !guardAskedAccept.Off():
		default:
			waiting = append(waiting, r)
		}
	}
	if answers = len(waiting); c.Actor.Kind != core.KindHuman && !guardAskedAgent.Off() {
		answers = 0
	}
	if guardAskedOrder.Off() {
		return append(append(rows, waiting...), open...), answers, nil
	}
	return append(append(waiting, open...), rows...), answers, nil
}

// askedOf is section's part of You asked: Answer's questions, Decide's
// decisions.
func askedOf(asked []api.OwedRow, section string) []api.OwedRow {
	var out []api.OwedRow
	for _, r := range asked {
		if (r.Kind == "question") == (section == api.SectionAnswer) {
			out = append(out, r)
		}
	}
	return out
}

// questionMarkers are the caller's question read markers: by question,
// the answered time of the answer it accepted.
func questionMarkers(ctx context.Context, q store.Queryer, actor string) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT object, COALESCE(check_at, 0) FROM read_marker WHERE actor_id = ? AND scope = ?", actor, scopeQuestion)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var at int64
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

// fitNeeds keeps needs.get within its 16 KB, cutting rows that count last:
// FYI's go first, then You asked's uncounted ones (its decisions, then its
// open questions), then Check's and each action section's from the last,
// Answer's rows and its answered questions in turn, the longer first.
// Every section keeps one row, and a row cut from Rows or Checks is
// counted under its section's more. The read's arcs follow the rows it
// keeps (R465).
func fitNeeds(out *api.NeedsGetOut, arcs ticket.ArcIndex) { fitNews(out, arcs, nil) }

// fitNews is fitNeeds for an answer that gives news. News's rows go after
// You asked's uncounted ones: a news row cut is not lost, since next_since
// stands before it and the next read gives it.
func fitNews(out *api.NeedsGetOut, arcs ticket.ArcIndex, news *newsRead) {
	news.place(out)
	listArcs(out, arcs)
	if guardNeedsFit.Off() {
		return
	}
	idx := map[string]int{}
	for i, s := range out.Sections {
		idx[s.Section] = i
	}
	sec := func(name string) *api.NeedsSection {
		if i, ok := idx[name]; ok {
			return &out.Sections[i]
		}
		return nil
	}
	steps := []func() bool{
		func() bool { return cutRow(sec(api.SectionFYI)) },
		func() bool { return cutAsked(sec(api.SectionDecide), uncountedAsked, 0) },
		func() bool { return cutAsked(sec(api.SectionAnswer), uncountedAsked, 0) },
		func() bool { return cutRow(sec(api.SectionCheck)) },
		func() bool { return cutRow(sec(api.SectionReview)) },
		func() bool { return cutRow(sec(api.SectionUnblock)) },
		func() bool {
			s := sec(api.SectionAnswer)
			if s != nil && countAsked(s, answeredAsked) > len(s.Rows) && cutAsked(s, answeredAsked, 1) {
				return true
			}
			return cutRow(s) || cutAsked(s, answeredAsked, 1)
		},
		func() bool { return cutRow(sec(api.SectionApprove)) },
		func() bool { return cutRow(sec(api.SectionRatify)) },
		func() bool { return cutRow(sec(api.SectionDecide)) },
	}
	if guardFitCounted.Off() {
		every := func(api.OwedRow) bool { return true }
		steps = []func() bool{
			func() bool { return cutAsked(sec(api.SectionDecide), every, 0) },
			func() bool { return cutAsked(sec(api.SectionAnswer), every, 0) },
			steps[0], steps[3], steps[4], steps[5],
			func() bool { return cutRow(sec(api.SectionAnswer)) },
			steps[7], steps[8], steps[9],
		}
	}
	steps = slices.Insert(steps, 3, func() bool {
		ok := cutRow(sec(api.SectionNews))
		news.place(out)
		return ok
	})
	for encodedPage(out) > api.NeedsMax {
		cut := false
		for _, step := range steps {
			if cut = step(); cut {
				break
			}
		}
		if !cut {
			fitArcTitles(out)
			return
		}
		listArcs(out, arcs)
	}
}

// cutRow cuts a section's last check or row, keeping one, and counts it
// under the section's more. A weigh-in goes last (R427): the last row
// that is not one is cut first.
func cutRow(s *api.NeedsSection) bool {
	switch {
	case s == nil:
		return false
	case len(s.Checks) > 1:
		s.Checks = s.Checks[:len(s.Checks)-1]
	case len(s.Rows) > 1:
		i := len(s.Rows) - 1
		for j := i; j >= 0; j-- {
			if !s.Rows[j].Lean {
				i = j
				break
			}
		}
		s.Rows = slices.Delete(s.Rows, i, i+1)
	default:
		return false
	}
	s.More++
	return true
}

// answeredAsked is a You asked row that counts: an answered question.
// uncountedAsked is one that does not: a decision, or an open question.
func answeredAsked(r api.OwedRow) bool { return r.Kind == "question" && r.State == api.EntryAnswered }

func uncountedAsked(r api.OwedRow) bool { return !answeredAsked(r) }

func countAsked(s *api.NeedsSection, of func(api.OwedRow) bool) int {
	n := 0
	for _, r := range s.Asked {
		if of(r) {
			n++
		}
	}
	return n
}

// cutAsked cuts the last of a section's You asked rows that are of a kind,
// keeping keep of them.
func cutAsked(s *api.NeedsSection, of func(api.OwedRow) bool, keep int) bool {
	if s == nil || countAsked(s, of) <= keep {
		return false
	}
	for i := len(s.Asked) - 1; i >= 0; i-- {
		if of(s.Asked[i]) {
			s.Asked = append(s.Asked[:i:i], s.Asked[i+1:]...)
			break
		}
	}
	return true
}

func fitted(rows []api.OwedRow) []api.OwedRow {
	out := make([]api.OwedRow, len(rows))
	copy(out, rows)
	for i := range out {
		fitRow(&out[i])
	}
	return out
}

// fittedAsked fits You asked's rows, a question's to its own 640 bytes.
func fittedAsked(rows []api.OwedRow) []api.OwedRow {
	out := make([]api.OwedRow, len(rows))
	copy(out, rows)
	for i := range out {
		fitAsked(&out[i])
	}
	return out
}

func fittedChecks(rows []api.CheckRow) []api.CheckRow {
	out := make([]api.CheckRow, len(rows))
	copy(out, rows)
	for i := range out {
		fitCheck(&out[i])
	}
	return out
}

// filterChecks keeps the rows of the workspace, when set; a row from a
// workspace the person is not in, which names none, stays.
func filterChecks(rows []api.CheckRow, workspace string) []api.CheckRow {
	if workspace == "" {
		return rows
	}
	var out []api.CheckRow
	for _, r := range rows {
		if r.Workspace == "" || r.Workspace == workspace {
			out = append(out, r)
		}
	}
	return out
}

// afterCheck reports whether row r comes after cursor m: by time, then id.
func afterCheck(r api.CheckRow, m api.CheckCursor) bool {
	return r.At > m.At || r.At == m.At && r.ID > m.ID
}

// answering is the questions the caller's Answer lists, by entry id,
// which FYI's replies leave out (BAT-212), and FYI's mentions, a
// person's and an agent's (BAT-228): the owed rows' once they are read, else read here,
// for a read whose Check part comes first.
func answering(ctx context.Context, q store.Queryer, c *core.ReadCmd, p api.Party, rows []api.OwedRow, read bool) (map[string]bool, error) {
	if !read {
		return entry.Answering(ctx, q, p)
	}
	ids := map[string]bool{}
	for _, r := range rows {
		if r.Section == api.SectionAnswer && r.Kind == "question" {
			ids[r.Object] = true
		}
	}
	return ids, nil
}

// checkRows reads a person's Check and FYI rows of the last 30 days
// (slice 2c plan, section 2): Check's after its marker with cursor, else
// all of them (for read_marker.set to mark the lines it passes), oldest first, those
// from a workspace the person is not in kept with no key and no words and
// counted under elsewhere (P-03); FYI's after each workspace's marker. An
// agent's are its own Not moved tickets (ticket.BehindRows), those it lost
// (ticket.LostRows) and its FYI's document comments that mention it (Mentions). A person's FYI replies
// and entry mentions leave out the questions in answer, those their
// Answer lists (BAT-212, BAT-228). days is when those days start
// (checkSince), and acted reads the acts coordinators did for them in those
// days.
func checkRows(ctx context.Context, q store.Queryer, c *core.ReadCmd, spaces []space, words, cursor bool, answer map[string]bool, days *store.Since, acted actsRead) (checks, fyis []api.CheckRow, elsewhere int, err error) {
	human := c.Actor.ID
	since := api.CheckCursor{At: days.At}
	mine := map[string]bool{}
	var ids []int64
	for _, s := range spaces {
		mine[s.key] = true
		ids = append(ids, s.id)
	}
	// An agent's Check is its own Not moved tickets (R382, R384) and those
	// it lost; its FYI
	// is what mentions it: document comments (R365), entries and
	// summaries' changes (R376).
	if c.Actor.Kind != core.KindHuman {
		if checks, err = ticket.BehindRows(ctx, q, c.Actor, ids, c.Now, words); err != nil {
			return nil, nil, 0, err
		}
		// R408: the arcs it planned or holds, being built, whose open steps
		// have no ticket, or whose every ticket is closed (BAT-283).
		arcs, err := ticket.ArcRows(ctx, q, c.Actor, ids, c.Now, words)
		if err != nil {
			return nil, nil, 0, err
		}
		checks = append(checks, arcs...)
		// The tickets it lost when its claim ran out or its session ended,
		// each with the command that takes it again (BAT-D121).
		lost, err := ticket.LostRows(ctx, q, c.Actor, ids, c.Now)
		if err != nil {
			return nil, nil, 0, err
		}
		checks = append(checks, lost...)
		sortChecks(checks)
		fyis, err = Mentions(ctx, q, c.Actor, ids, c.Now, words)
		// A question its Answer lists is no mention as well (BAT-228).
		fyis = slices.DeleteFunc(fyis, func(r api.CheckRow) bool { return r.Read == "entry.get" && answer[r.Object] })
		return checks, fyis, 0, err
	}
	// Decisions the person's agents answered may be in workspaces the
	// person is not in: read those too, to count them.
	wide, err := agentSpaces(ctx, q, human, ids)
	if err != nil {
		return nil, nil, 0, err
	}
	var all []api.CheckRow
	add := func(rows []api.CheckRow, err error) error {
		all = append(all, rows...)
		return err
	}
	if !guardCheckDecision.Off() {
		if err := add(decision.Check(ctx, q, human, wide, days)); err != nil {
			return nil, nil, 0, err
		}
	}
	if !guardFyiWaits.Off() {
		if err := add(wait.Check(ctx, q, human, ids, days, words)); err != nil {
			return nil, nil, 0, err
		}
		if err := add(item.Check(ctx, q, human, ids, since)); err != nil {
			return nil, nil, 0, err
		}
	}
	replies := c.Now - replyDays.Milliseconds()
	if guardFyiReplyDays.Off() {
		replies = since.At
	}
	mentions, err := entry.MentionRows(ctx, q, human, c.Actor.Handle, ids, days, replies, words, func([]string) (map[string]bool, error) { return answer, nil })
	// A question their Answer lists, to a role they hold, say, is no
	// mention as well (BAT-228).
	mentions = slices.DeleteFunc(mentions, func(r api.CheckRow) bool { return answer[r.Object] })
	if err := add(mentions, err); err != nil {
		return nil, nil, 0, err
	}
	// A document comment's mentions sit beside entries' (R316 F).
	if err := add(docMentionRows(ctx, q, human, ids, replies, words)); err != nil {
		return nil, nil, 0, err
	}
	// So do a summary's changes' (R376) and a step's detail's (R390).
	if err := add(summaryMentionRows(ctx, q, human, ids, replies, words)); err != nil {
		return nil, nil, 0, err
	}
	if err := add(stepMentionRows(ctx, q, human, ids, replies, words)); err != nil {
		return nil, nil, 0, err
	}
	// A mention on a ticket the person filed is shown once, as a mention,
	// and a reply to an entry of theirs as one.
	mentioned := map[string]bool{}
	for _, r := range mentions {
		mentioned[r.ID] = !guardFyiMentionOnce.Off()
	}
	reps, err := entry.Replies(ctx, q, human, answer, ids, days, replies, words)
	if err != nil {
		return nil, nil, 0, err
	}
	for _, r := range reps {
		if !mentioned[r.ID] {
			all = append(all, r)
		}
	}
	// R106: the tickets the person's agents made Not moved a day ago or
	// more (a claimed one, half the idle limit ago, R313), in any workspace
	// they work in, counted when not the person's.
	if err := add(ticket.Check(ctx, q, human, wide, since, c.Now, words)); err != nil {
		return nil, nil, 0, err
	}
	// R408: the arcs being built that they or their agents planned or
	// hold, whose open steps have no ticket, or whose every ticket is
	// closed (BAT-283).
	if err := add(ticket.ArcCheck(ctx, q, c.Actor, wide, c.Now, words)); err != nil {
		return nil, nil, 0, err
	}
	// The find step (find-step plan, section 2): an agent's merge or
	// unmerge, with Undo; a ticket a done fixer may have fixed (R413.2);
	// and, as an FYI, a ticket filed as distinct from the person's.
	if err := add(merge.Check(ctx, q, human, wide, since)); err != nil {
		return nil, nil, 0, err
	}
	if err := add(ticket.FixedByCheck(ctx, q, human, wide, since, words)); err != nil {
		return nil, nil, 0, err
	}
	if err := add(similar.Check(ctx, q, human, ids, since)); err != nil {
		return nil, nil, 0, err
	}
	// R226: the person's agents' claims taken over by force, stranded by a
	// session's end or stopped at 8 hours, and their stale tickets.
	if !guardCheckClaims.Off() {
		if err := add(claim.Check(ctx, q, human, wide, since, c.Now)); err != nil {
			return nil, nil, 0, err
		}
	}
	if !guardCheckSecurity.Off() {
		if err := add(secevent.Check(ctx, q, human, ids, since)); err != nil {
			return nil, nil, 0, err
		}
	}
	if !guardCheckGrants.Off() {
		if err := add(identity.Check(ctx, q, human, ids, since)); err != nil {
			return nil, nil, 0, err
		}
	}
	// A person whose own agent is the coordinator sees each of its acts
	// once (the 02 Dec ruling): its answer's agent_answer row, by the same
	// event, gives way to the act's row in Finished (BAT-D54 C), dismissed
	// there or not.
	acts, err := acted(ctx, q)
	if err != nil {
		return nil, nil, 0, err
	}
	done := map[string]bool{}
	for _, y := range acts {
		done["e"+strconv.FormatInt(y.s.id, 10)+"."+strconv.FormatInt(y.a.seq, 10)] = true
	}
	all = slices.DeleteFunc(all, func(r api.CheckRow) bool { return r.Source == "agent_answer" && done[r.ID] })
	// R403: one row per ticket, before the marker, so an acknowledged Not
	// moved row can't bring its ticket's stale row back.
	if !guardCheckOneRow.Off() {
		all = foldStale(all)
	}
	marker, fyiMarks, err := markers(ctx, q, human)
	if err != nil {
		return nil, nil, 0, err
	}
	ws := spaceIDs(spaces)
	ends := lineEnds(all, ws)
	for _, r := range all {
		if fyiSources[r.Source] {
			if r.Workspace != "" && !mine[r.Workspace] {
				continue
			}
			if ws, seq, ok := eventOf(r.ID); ok && !guardFyiMarker.Off() && seq <= fyiMarks[ws] {
				continue
			}
			fyis = append(fyis, r)
			continue
		}
		// Check's cursor passes a row of a person's Check line (R403) by the
		// line's newest row, all of the line at once (P-15).
		end := r
		if e, ok := ends[groupOf(r, ws)]; ok {
			end = e
		}
		if cursor && !guardCheckMarker.Off() && !afterCheck(end, marker) && !ownLine(r, ws) {
			continue
		}
		if r.Workspace != "" && !mine[r.Workspace] && !guardCheckScope.Off() {
			r = api.CheckRow{ID: r.ID, At: r.At, Source: r.Source}
			elsewhere++
		}
		checks = append(checks, r)
	}
	sortChecks(checks)
	sortChecks(fyis)
	return checks, fyis, elsewhere, nil
}

// foldStale folds each stale row whose ticket also has a Not moved row
// into that row, as its stale_at (R403): a ticket handed off and not
// picked up, which is stale too, makes one row, the hand-off's.
func foldStale(all []api.CheckRow) []api.CheckRow {
	type ticketOf struct{ ws, id string }
	behind := map[ticketOf]bool{}
	for _, r := range all {
		if r.Source == api.CheckBehind && r.Of.Ticket != "" {
			behind[ticketOf{r.Workspace, r.Of.Ticket}] = true
		}
	}
	staleAt := map[ticketOf]int64{}
	out := make([]api.CheckRow, 0, len(all))
	for _, r := range all {
		if k := (ticketOf{r.Workspace, r.Of.Ticket}); r.Source == api.CheckStale && behind[k] {
			staleAt[k] = r.At
			continue
		}
		out = append(out, r)
	}
	for i, r := range out {
		if r.Source == api.CheckBehind {
			out[i].StaleAt = staleAt[ticketOf{r.Workspace, r.Of.Ticket}]
		}
	}
	return out
}

// sortChecks orders Check and FYI rows oldest first, then by id.
func sortChecks(rows []api.CheckRow) {
	slices.SortStableFunc(rows, func(a, b api.CheckRow) int { return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.ID, b.ID)) })
}

// eventOf reads an event row's id, e<workspace>.<seq>.
func eventOf(id string) (ws, seq int64, ok bool) {
	rest, found := strings.CutPrefix(id, "e")
	if !found {
		return 0, 0, false
	}
	a, b, found := strings.Cut(rest, ".")
	if !found {
		return 0, 0, false
	}
	w, err1 := strconv.ParseInt(a, 10, 64)
	s, err2 := strconv.ParseInt(b, 10, 64)
	return w, s, err1 == nil && err2 == nil
}

// agentSpaces adds to ids the workspaces of the agents the person is
// responsible for.
func agentSpaces(ctx context.Context, q store.Queryer, human string, ids []int64) ([]int64, error) {
	out := append([]int64(nil), ids...)
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT m.workspace_id FROM connection c JOIN membership m ON m.actor_id = c.agent_id
		JOIN workspace w ON w.id = m.workspace_id
		WHERE c.responsible_human = ? AND c.revoked_at IS NULL AND `+core.LiveWorkspace("w"), human)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ws int64
		if err := rows.Scan(&ws); err != nil {
			return nil, err
		}
		if !containsID(out, ws) {
			out = append(out, ws)
		}
	}
	return out, rows.Err()
}

// markers reads a person's Check marker and FYI markers by workspace.
func markers(ctx context.Context, q store.Queryer, actor string) (api.CheckCursor, map[int64]int64, error) {
	var check api.CheckCursor
	fyi := map[int64]int64{}
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, scope, COALESCE(seq, 0), COALESCE(check_at, 0), COALESCE(check_id, '')
		FROM read_marker WHERE actor_id = ? AND scope IN ('check', 'fyi') AND object = ''`, actor)
	if err != nil {
		return check, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ws, seq, at int64
		var scope, id string
		if err := rows.Scan(&ws, &scope, &seq, &at, &id); err != nil {
			return check, nil, err
		}
		if scope == "check" {
			check = api.CheckCursor{At: at, ID: id}
		} else {
			fyi[ws] = seq
		}
	}
	return check, fyi, rows.Err()
}

// coordinatorRows adds to rows, each once, coordinator a's Decide, Approve
// and Answer rows (design section 5): the decisions it answers, the
// proposals it approves and the questions asked of any person it answers
// for people, each where its own credential holds the act's scope, counted
// for it, so it finds people's work through the API. needs.get's alone, as Review's are, so owed.list,
// the board and the digest stay as they are. An approval of a ticket it
// worked on is left out while own_work is off (ticket.WorkedOn).
func coordinatorRows(ctx context.Context, q store.Queryer, a *core.Actor, p api.Party, rows []api.OwedRow, now int64) ([]api.OwedRow, error) {
	if a.Kind != core.KindAgent {
		return rows, nil
	}
	decide, err := decision.CoordinatorOwed(ctx, q, a, p.Workspaces)
	if err != nil {
		return nil, err
	}
	approve, err := proposal.CoordinatorOwed(ctx, q, a, p.Workspaces, now)
	if err != nil {
		return nil, err
	}
	answer, err := entry.CoordinatorOwed(ctx, q, a, p.Workspaces)
	if err != nil {
		return nil, err
	}
	have := map[string]bool{}
	for _, r := range rows {
		have[r.Section+"/"+r.Object] = true
	}
	added := false
	for _, r := range slices.Concat(decide, approve, answer) {
		if k := r.Section + "/" + r.Object; !have[k] {
			have[k], added = true, true
			r.Overdue = r.DueAt > 0 && r.DueAt <= now
			rows = append(rows, r)
		}
	}
	if added {
		sortRows(rows)
	}
	return rows, nil
}
