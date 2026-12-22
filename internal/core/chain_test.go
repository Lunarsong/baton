package core_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The chain hash's coverage is pinned by a vector computed outside Go: the
// canonical JSON below is the encoding appendix E7 and plan section 3
// describe (the actor JSON and its four copied columns, the time, type,
// object, version, tickets, key, lint rule-set version, payload hash and
// previous hash; keys in RFC 8785 order), and goldenHash is its SHA-256 as
// `printf '%s' "$json" | shasum -a 256` prints it. Leaving a field out of
// the hash, or adding one, changes it and fails this test.
const (
	goldenActor = `{"connection":"m_01","credential":"session_token","handle":"impl-1","host_label":"box-b","id":"p_01",` +
		`"kind":"agent","role":"implementer","session":"s_01"}`
	goldenJSON = `{"actor":"{\"connection\":\"m_01\",\"credential\":\"session_token\",\"handle\":\"impl-1\",\"host_label\":\"box-b\",` +
		`\"id\":\"p_01\",\"kind\":\"agent\",\"role\":\"implementer\",\"session\":\"s_01\"}",` +
		`"actor_connection_id":"m_01","actor_id":"p_01","actor_kind":"agent","actor_session_id":"s_01",` +
		`"at":1791536400000,"idempotency_key":"PA:create:3","lint_ruleset_version":1,"object_id":"t_01","object_type":"ticket",` +
		`"payload_hash":"44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",` +
		`"prev_hash":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",` +
		`"seq":3,"ticket_ids":"[\"t_01\"]","type":"ticket.created","version_after":1,"workspace_id":1}`
	goldenHash = "cf98a0038364ccd6f77adde66433789885c0b3b6bdc0c3cd4555cda4ecd17ade"
)

func TestChainHashGoldenVector(t *testing.T) {
	// The hash does not depend on the engine, so this runs once, with no
	// engine subtests.
	sum := sha256.Sum256([]byte(goldenJSON))
	if got := hex.EncodeToString(sum[:]); got != goldenHash {
		t.Fatalf("the vector itself: sha256 = %s, want %s", got, goldenHash)
	}
	e := store.Event{WS: 1, Seq: 3, At: 1791536400000, Actor: goldenActor, ActorID: "p_01", ActorKind: "agent",
		ActorSessionID: "s_01", ActorConnectionID: "m_01", Type: "ticket.created", ObjectType: "ticket", ObjectID: "t_01", VersionAfter: 1,
		TicketIDs: `["t_01"]`, Payload: `{}`, PayloadHash: canon.SHA256([]byte(`{}`)), PrevHash: canon.SHA256(nil),
		IdempotencyKey: "PA:create:3", LintRulesetVersion: 1}
	if got := string(canon.MustMarshal(e.HashFields())); got != goldenJSON {
		t.Fatalf("the hashed encoding differs from appendix E7's:\n got %s\nwant %s", got, goldenJSON)
	}
	if got := core.ChainHash(&e); got != goldenHash {
		t.Fatalf("core.ChainHash = %s, want %s: the hash no longer covers what appendix E7 lists", got, goldenHash)
	}
	if got := check.ChainHash(&e); got != goldenHash {
		t.Fatalf("check.ChainHash = %s, want %s: the verifier and the writer disagree", got, goldenHash)
	}
}

// The verifier catches an edited event (I2's detection side, behind the
// append-only triggers, which an attacker with the database's owner role
// can drop): a change to any one column of an event, the four actor copies
// and the redaction flag included; a payload rewritten together with its
// payload_hash; and an event forged consistently (payload, payload_hash and
// hash recomputed) with the next event relinked to it. Only rewriting every
// later event and the head escapes the chain; anchors outside the database
// are for that (E7). workspace_id and seq are the key, covered by the gap
// check. A renamed handle or host label leaves old events as they were
// written (I4).
func TestHashChainDetectsTampering(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.skipFinalCheck = true
		for i := 0; i < 5; i++ {
			f.ticket()
		}
		on := ""
		if eng == store.Postgres {
			on = " ON event"
		}
		f.exec("DROP TRIGGER event_no_update" + on)
		f.exec("DROP TRIGGER event_no_delete" + on)
		verify := func() error { return check.NewVerifier().Verify(ctx, f.st.R, 1) }
		detected := func(what, at string) {
			t.Helper()
			if err := verify(); err == nil || !strings.Contains(err.Error(), at+":") {
				t.Fatalf("%s: not detected at %s (%v)", what, at, err)
			}
		}
		f.must(verify())
		rows, err := f.st.R.QueryContext(ctx, "SELECT "+store.EventColumns+" FROM event WHERE workspace_id = 1 AND seq = 3")
		f.must(err)
		evs, err := store.ScanEvents(rows)
		f.must(err)
		orig := evs[0]
		if orig.ActorSessionID == "" || orig.ActorConnectionID == "" || orig.IdempotencyKey == "" {
			t.Fatalf("the event lacks the columns the test edits: %+v", orig)
		}
		forgedActor := strings.Replace(orig.Actor, `"host_label":"box-`, `"host_label":"forged-`, 1)
		if forgedActor == orig.Actor {
			t.Fatalf("the actor JSON has no host label: %s", orig.Actor)
		}
		for _, c := range []struct {
			col       string
			val, orig any
		}{
			{"at", orig.At + 1, orig.At},
			{"actor", forgedActor, orig.Actor},
			{"actor_id", "p_forged", orig.ActorID},
			{"actor_kind", "human", orig.ActorKind},
			{"actor_session_id", "s_forged", orig.ActorSessionID},
			{"actor_connection_id", "m_forged", orig.ActorConnectionID},
			{"type", "ticket.deleted", orig.Type},
			{"object_type", "decision", orig.ObjectType},
			{"object_id", "t_forged", orig.ObjectID},
			{"version_after", orig.VersionAfter + 1, orig.VersionAfter},
			{"ticket_ids", `["t_forged"]`, orig.TicketIDs},
			{"payload", `{"title":"edited"}`, orig.Payload},
			{"payload_hash", canon.SHA256([]byte("x")), orig.PayloadHash},
			{"prev_hash", canon.SHA256([]byte("x")), orig.PrevHash},
			{"hash", canon.SHA256([]byte("x")), orig.Hash},
			{"lint_ruleset_version", int64(7), orig.LintRulesetVersion},
			{"idempotency_key", "forged", orig.IdempotencyKey},
			{"redacted", int64(1), orig.Redacted},
		} {
			f.exec("UPDATE event SET "+c.col+" = ? WHERE workspace_id = 1 AND seq = 3", c.val)
			detected(c.col, "seq 3")
			f.exec("UPDATE event SET "+c.col+" = ? WHERE workspace_id = 1 AND seq = 3", c.orig)
			f.must(verify())
		}

		// The payload replaced by the redaction marker, with redacted set:
		// the shape of a recorded redaction, but no redaction.applied event
		// names the event, so it is tampering (E7; guard redaction_named;
		// finding semantics-verifier-accepts-unnamed-redaction).
		marker := `{"at":1,"reason":"x","redacted_by":"p_x"}`
		earlier := check.NewVerifier() // has verified the event before it is redacted
		f.must(earlier.Verify(ctx, f.st.R, 1))
		f.exec("UPDATE event SET redacted = 1, payload = ? WHERE workspace_id = 1 AND seq = 3", marker)
		detected("an unnamed redaction marker", "seq 3")
		// Named, with its original payload hash, by a later
		// redaction.applied event, the same redaction verifies.
		rows, err = f.st.R.QueryContext(ctx, "SELECT "+store.EventColumns+" FROM event WHERE workspace_id = 1 ORDER BY seq DESC LIMIT 1")
		f.must(err)
		last, err := store.ScanEvents(rows)
		f.must(err)
		head := last[0]
		redaction := store.Event{WS: 1, Seq: head.Seq + 1, At: head.At, Actor: head.Actor, ActorID: head.ActorID,
			ActorKind: head.ActorKind, ActorSessionID: head.ActorSessionID, ActorConnectionID: head.ActorConnectionID, Type: check.RedactionApplied,
			ObjectType: orig.ObjectType, ObjectID: orig.ObjectID, VersionAfter: head.VersionAfter, TicketIDs: orig.TicketIDs,
			PrevHash: head.Hash, LintRulesetVersion: head.LintRulesetVersion}
		named := func(hash string) string {
			return fmt.Sprintf(`{"events":[{"payload_hash":%q,"seq":3}]}`, hash)
		}
		redaction.Payload = named(orig.PayloadHash)
		redaction.PayloadHash = canon.SHA256([]byte(redaction.Payload))
		redaction.Hash = core.ChainHash(&redaction)
		f.must(store.InsertEvent(ctx, f.st.W, &redaction))
		f.exec("UPDATE workspace SET event_seq = ?, head_hash = ? WHERE id = 1", redaction.Seq, redaction.Hash)
		f.must(verify())
		// So it does for a verifier that goes on from after the redacted
		// event, in a transaction, whose one connection its lookup of that
		// event shares with the read of the events after the redaction.
		next := redaction
		next.Seq, next.PrevHash, next.Type, next.Payload = redaction.Seq+1, redaction.Hash, head.Type, "{}"
		next.PayloadHash = canon.SHA256([]byte(next.Payload))
		next.Hash = core.ChainHash(&next)
		f.must(store.InsertEvent(ctx, f.st.W, &next))
		f.exec("UPDATE workspace SET event_seq = ?, head_hash = ? WHERE id = 1", next.Seq, next.Hash)
		tx, err := f.st.R.BeginTx(ctx, nil)
		f.must(err)
		defer tx.Rollback()
		f.must(earlier.Verify(ctx, tx, 1))
		f.must(tx.Rollback())
		if earlier.Verified(1) != next.Seq {
			t.Errorf("the verifier went on to seq %d, want %d", earlier.Verified(1), next.Seq)
		}
		f.exec("DELETE FROM event WHERE workspace_id = 1 AND seq = ?", next.Seq)
		// Named with another hash, it is a break at the redaction event.
		f.exec("UPDATE workspace SET event_seq = ?, head_hash = ? WHERE id = 1", head.Seq, head.Hash)
		f.exec("DELETE FROM event WHERE workspace_id = 1 AND seq = ?", redaction.Seq)
		redaction.Payload = named(canon.SHA256([]byte("x")))
		redaction.PayloadHash = canon.SHA256([]byte(redaction.Payload))
		redaction.Hash = core.ChainHash(&redaction)
		f.must(store.InsertEvent(ctx, f.st.W, &redaction))
		f.exec("UPDATE workspace SET event_seq = ?, head_hash = ? WHERE id = 1", redaction.Seq, redaction.Hash)
		detected("a redaction naming another hash", fmt.Sprintf("seq %d", redaction.Seq))
		f.exec("UPDATE workspace SET event_seq = ?, head_hash = ? WHERE id = 1", head.Seq, head.Hash)
		f.exec("DELETE FROM event WHERE workspace_id = 1 AND seq = ?", redaction.Seq)
		f.exec("UPDATE event SET redacted = 0, payload = ? WHERE workspace_id = 1 AND seq = 3", orig.Payload)
		f.must(verify())

		// The payload and its payload_hash rewritten together: the chain
		// hash covers payload_hash, so the event no longer matches its hash.
		forged := `{"key":"PA-3","title":"edited"}`
		f.exec("UPDATE event SET payload = ?, payload_hash = ? WHERE workspace_id = 1 AND seq = 3", forged, canon.SHA256([]byte(forged)))
		detected("payload with its payload_hash", "seq 3")

		// Seq 3 forged consistently, and seq 4 relinked to it: seq 3 now
		// verifies, but seq 4's hash covers its prev_hash.
		ev := orig
		ev.Payload, ev.PayloadHash = forged, canon.SHA256([]byte(forged))
		ev.Hash = core.ChainHash(&ev)
		f.exec("UPDATE event SET hash = ? WHERE workspace_id = 1 AND seq = 3", ev.Hash)
		f.exec("UPDATE event SET prev_hash = ? WHERE workspace_id = 1 AND seq = 4", ev.Hash)
		detected("a forged event with the next one relinked", "seq 4")
	})
}

// An event keeps its actor as at write time (I4): renaming the agent and
// relabelling its connection afterwards changes no recorded event, so old
// events still name the old handle and host label, and the chain verifies.
func TestEventActorSurvivesRename(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		tok := f.token("impl-1")
		r, err := f.create(tok, "PA", "before the rename", "")
		f.must(err)
		seq := r.Value.(*ticketOut).EventSeq
		var before string
		f.must(f.st.R.QueryRowContext(ctx, "SELECT actor FROM event WHERE workspace_id = 1 AND seq = ?", seq).Scan(&before))
		f.exec("UPDATE actor SET handle = 'impl-renamed' WHERE id = 'p_impl-1'")
		f.exec("UPDATE connection SET host_label = 'box-renamed' WHERE agent_id = 'p_impl-1'")
		r2, err := f.create(tok, "PA", "after the rename", "")
		f.must(err)
		var after, later string
		f.must(f.st.R.QueryRowContext(ctx, "SELECT actor FROM event WHERE workspace_id = 1 AND seq = ?", seq).Scan(&after))
		f.must(f.st.R.QueryRowContext(ctx, "SELECT actor FROM event WHERE workspace_id = 1 AND seq = ?", r2.Value.(*ticketOut).EventSeq).Scan(&later))
		if after != before || !strings.Contains(before, `"handle":"impl-1"`) || !strings.Contains(before, `"host_label":"box-`) {
			t.Fatalf("the earlier event's actor changed or lacks the handle and host label it was written with:\nbefore %s\nafter  %s", before, after)
		}
		if !strings.Contains(later, `"handle":"impl-renamed"`) || !strings.Contains(later, `"host_label":"box-renamed"`) {
			t.Fatalf("the new event does not name the new handle and host label: %s", later)
		}
		for _, k := range []string{`"credential":"session_token"`, `"role":"implementer"`, `"session":"s_`, `"connection":"c_`, `"kind":"agent"`} {
			if !strings.Contains(before, k) {
				t.Fatalf("the actor lacks %s: %s", k, before)
			}
		}
	})
}
