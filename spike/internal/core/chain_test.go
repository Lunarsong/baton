package core

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

// The chain hash's coverage is pinned by a vector computed outside Go: the
// canonical JSON below is the encoding appendix E7 describes (every actor
// column, type, object, version, tickets, key, lint rule-set version, payload
// hash and previous hash; keys in RFC 8785 order), and goldenHash is its
// SHA-256 as `printf '%s' "$json" | shasum -a 256` prints it. Leaving a field
// out of chainHash, or adding one, changes the hash and fails this test.
const (
	goldenJSON = `{"actor":{"credential":"session_token","kind":"agent","machine":"m_01","principal":"impl-1","session":"s_01"},` +
		`"at":1791536400000,"idempotency_key":"PA-3:create","lint_ruleset_version":2,"object_id":"t_01","object_type":"ticket",` +
		`"payload_hash":"44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",` +
		`"prev_hash":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",` +
		`"seq":3,"ticket_ids":["t_01"],"type":"ticket.created","version_after":1,"workspace_id":1}`
	goldenHash = "ce0d2f220a23f69bc1d7d8148b5344bff974b5b1014d4d480dc98d2ad27c07a7"
)

func TestChainHashGoldenVector(t *testing.T) {
	// The hash does not depend on the engine; it runs on both like every test.
	testenv.ForEach(t, func(t *testing.T, _ store.Engine) {
		sum := sha256.Sum256([]byte(goldenJSON))
		if got := hex.EncodeToString(sum[:]); got != goldenHash {
			t.Fatalf("the vector itself: sha256 = %s, want %s", got, goldenHash)
		}
		e := Event{WS: 1, Seq: 3, At: 1791536400000, ActorPrincipal: "impl-1", ActorKind: "agent", ActorCredential: "session_token",
			ActorMachine: "m_01", ActorSession: "s_01", Type: "ticket.created", ObjectType: "ticket", ObjectID: "t_01", VersionAfter: 1,
			TicketIDs: `["t_01"]`, Payload: `{}`, PayloadHash: "44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a",
			PrevHash: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", IdempotencyKey: "PA-3:create", LintRulesetVersion: 2}
		if got := chainHash(&e); got != goldenHash {
			t.Fatalf("chainHash = %s, want %s: the hash no longer covers what appendix E7 lists", got, goldenHash)
		}
	})
}
