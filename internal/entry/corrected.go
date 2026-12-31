package entry

import (
	"context"
	"database/sql"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

// A correction reaches whoever the entry it corrects was for (BAT-316): the
// one that entry replies to or answers, and those it mentions, so that who
// was told of it hears what holds now. A correction of a correction is for
// those of every entry down to the one at its root. Its event is addressed
// to them, but not to its own writer; baton wait says what it corrects; and
// FYI shows it in the place of what it corrects (MentionRows). A correction
// of an entry that was for nobody is for nobody. The ticket's assigned get
// its event as they get every entry's.

var (
	guardCorrectedAudience = guard.Declare("corrected_audience",
		"a correction is not addressed to whoever the entry it corrects was for, so their wait does not wake")
	guardCorrectedFyi = guard.Declare("corrected_fyi",
		"FYI goes on showing a reply's words after they were corrected, and shows no correction of an answer")
	guardCorrectedOnce = guard.Declare("corrected_once",
		"FYI shows a corrected entry beside its correction, and each of two corrections of it")
	guardCorrectedForMe = guard.Declare("corrected_for_me",
		"FYI shows everyone assigned to a ticket each correction on it, whoever the entry it corrects was for")
	guardCorrectedAsked = guard.Declare("corrected_asked",
		"a question's row and its news give an answer's words after they were corrected")
)

// Root is the entry at the root of a correction: the one it corrects, or
// that the correction it corrects does.
type Root struct {
	ID, Type string
	// To is whoever the root replies to or answers, by actor id: "" when it
	// does neither, or for its own writer or the server.
	To string
	// Mentions says that the root, or a correction between, mentions the
	// actor asked about.
	Mentions bool
	// chain is the entries from the one corrected to the root.
	chain []string
}

// ToldAs says how the root was for actor: as a reply or an answer to it,
// or else as a mention of it; "" when it was not.
func (r *Root) ToldAs(actor string) string {
	switch {
	case r == nil:
		return ""
	case r.To == actor:
		return api.CheckReplied
	case r.Mentions:
		return api.CheckMention
	}
	return ""
}

// Roots finds the root of each of the corrections ids of workspace ws, by
// the correction's id, for actor: a statement for each step down, which few
// corrections have more than one of.
func Roots(ctx context.Context, q store.Queryer, ws int64, actor string, ids []string) (map[string]*Root, error) {
	out := map[string]*Root{}
	at := map[string][]string{} // the corrections whose root lies under this entry
	for _, id := range ids {
		if out[id] == nil {
			out[id], at[id] = &Root{}, []string{id}
		}
	}
	for next := slices.Clone(ids); len(next) > 0; {
		var down []string
		under := map[string][]string{}
		if err := store.EachIn(ctx, q, `SELECT c.id, y.id, y.type, y.author_id, COALESCE(z.author_id, ''), COALESCE(z.author_kind, ''),
			CASE WHEN EXISTS (SELECT 1 FROM entry_mention m WHERE m.workspace_id = y.workspace_id AND m.entry_id = y.id AND m.actor_id = ?) THEN 1 ELSE 0 END
			FROM entry c JOIN entry y ON y.workspace_id = c.workspace_id AND y.id = c.target_entry_id
			LEFT JOIN entry z ON z.workspace_id = y.workspace_id AND z.id = y.target_entry_id AND y.type IN (?, ?)
			WHERE c.workspace_id = ? AND c.id IN (?...)`, []any{actor, api.EntryNote, api.EntryAnswer, ws}, next, func(rows *sql.Rows) error {
			var from, id, typ, author, to, kind string
			var mentions bool
			if err := rows.Scan(&from, &id, &typ, &author, &to, &kind, &mentions); err != nil {
				return err
			}
			if to == author || kind == core.KindSystem {
				to = ""
			}
			for _, c := range at[from] {
				r := out[c]
				r.ID, r.Type, r.To = id, typ, to
				r.Mentions, r.chain = r.Mentions || mentions, append(r.chain, id)
			}
			if typ == api.EntryCorrection {
				if under[id] == nil {
					down = append(down, id)
				}
				under[id] = append(under[id], at[from]...)
			}
			return nil
		}); err != nil {
			return nil, err
		}
		next, at = down, under
	}
	return out, nil
}

// Corrects is what a correction corrects, for why (feed.Corrects).
func Corrects(ctx context.Context, q store.Queryer, ws int64, id, actor string) (typ, as string, err error) {
	roots, err := Roots(ctx, q, ws, actor, []string{id})
	if err != nil {
		return "", "", err
	}
	return roots[id].Type, roots[id].ToldAs(actor), nil
}

// correctedAudience is the parties a correction of target is for, its own
// writer left out.
func correctedAudience(c *core.Cmd, target *entry) ([]string, error) {
	if target == nil || guardCorrectedAudience.Off() {
		return nil, nil
	}
	root := &Root{chain: []string{target.ID}}
	if target.Type == api.EntryCorrection {
		roots, err := Roots(c.Ctx, c.Q, c.WS, "", []string{target.ID})
		if err != nil {
			return nil, err
		}
		root = roots[target.ID]
		root.chain = append(root.chain, target.ID)
	} else if target.answersTo() {
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT author_id FROM entry WHERE workspace_id = ? AND id = ? AND author_kind <> ?",
			c.WS, target.Target, core.KindSystem).Scan(&root.To); err != nil && !store.IsNoRows(err) {
			return nil, err
		}
		if root.To == target.AuthorID {
			root.To = ""
		}
	}
	var out []string
	add := func(id string) {
		if id != "" && id != c.Actor.ID && !slices.Contains(out, core.AudienceActor+id) {
			out = append(out, core.AudienceActor+id)
		}
	}
	add(root.To)
	err := store.EachIn(c.Ctx, c.Q, "SELECT DISTINCT actor_id FROM entry_mention WHERE workspace_id = ? AND entry_id IN (?...) ORDER BY actor_id",
		[]any{c.WS}, root.chain, func(rows *sql.Rows) error {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			add(id)
			return nil
		})
	return out, err
}

// Correction is an entry's newest correction: its id, its words, and when
// it was written.
type Correction struct {
	ID, Body string
	At       int64
	seq      int64
}

// Corrections finds the newest correction, not withdrawn, of each of the
// entries ids that has one, a correction of its correction among them.
func Corrections(ctx context.Context, q store.Queryer, ids []string) (map[string]Correction, error) {
	out := map[string]Correction{}
	if guardCorrectedAsked.Off() {
		return out, nil
	}
	of := map[string][]string{} // the entries of ids an entry is or corrects
	for _, id := range ids {
		of[id] = []string{id}
	}
	for next := slices.Clone(ids); len(next) > 0; {
		var up []string
		over := map[string][]string{}
		if err := store.EachIn(ctx, q, `SELECT x.id, c.id, c.body, c.created_at, c.created_seq, c.state FROM entry x
			JOIN entry c ON c.workspace_id = x.workspace_id AND c.target_entry_id = x.id AND c.type = ?
			WHERE x.id IN (?...)`, []any{api.EntryCorrection}, next, func(rows *sql.Rows) error {
			var on, state string
			var c Correction
			if err := rows.Scan(&on, &c.ID, &c.Body, &c.At, &c.seq, &state); err != nil {
				return err
			}
			for _, x := range of[on] {
				if state != api.EntryWithdrawn && c.seq > out[x].seq {
					out[x] = c
				}
			}
			up, over[c.ID] = append(up, c.ID), of[on]
			return nil
		}); err != nil {
			return nil, err
		}
		next, of = up, over
	}
	return out, nil
}
