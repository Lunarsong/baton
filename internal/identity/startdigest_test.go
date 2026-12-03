package identity_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/identity"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSessionStartDigestAfterCommit (slice 2d plan, section 2; R173):
// session.start reads the digest once its command commits, through the
// hook identity holds, and the digest sees the committed session. The
// built digest, or one within 6,144 bytes, is in the answer; with a failed
// read or a digest over budget, the answer says digest_omitted and the
// session stands.
func TestSessionStartDigestAfterCommit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		m := w.Agent("impl-1", "box-a", "implementer").Connection()
		start := func() api.SessionStartOut {
			var out api.SessionStartOut
			m.Call("session.start", nil, startBody(m, implementerInPA)).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		if out := start(); out.DigestOmitted || out.Digest == nil || out.Session.ID == "" {
			t.Errorf("the built digest: digest_omitted %v, digest %+v", out.DigestOmitted, out.Digest)
		}

		built := identity.DigestHook()
		t.Cleanup(func() { identity.UseDigest(built) })
		var warning string
		var fail error
		var ref identity.SessionRef
		identity.UseDigest(func(ctx context.Context, q store.Queryer, s identity.SessionRef) (*api.Digest, error) {
			ref = s
			var n int
			if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM session WHERE id = ?", s.SessionID).Scan(&n); err != nil || n != 1 {
				return nil, fmt.Errorf("session %s: %d rows (%v)", s.SessionID, n, err)
			}
			return &api.Digest{Warning: warning}, fail
		})

		warning = "within budget"
		out := start()
		if out.DigestOmitted || out.Digest == nil || out.Digest.Warning != warning || ref.SessionID != out.Session.ID || ref.ActorID == "" {
			t.Errorf("a digest within budget: digest_omitted %v, digest %+v, read for %+v (session %s)", out.DigestOmitted, out.Digest, ref, out.Session.ID)
		}
		warning = strings.Repeat("x", identity.DigestBudget)
		if out := start(); !out.DigestOmitted || out.Digest != nil {
			t.Errorf("a digest over budget: digest_omitted %v", out.DigestOmitted)
		}
		warning, fail = "", errors.New("the digest's read failed")
		if out := start(); !out.DigestOmitted || out.Digest != nil || out.Session.ID == "" {
			t.Errorf("a failed read: digest_omitted %v", out.DigestOmitted)
		}
	})
}
