package identity

import (
	"fmt"

	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

var guardCodeReissued = guard.Declare("code_reissued",
	"proposal.collect after an admin reissued the approved connection's code tries to issue a second live code, and fails as a server error")

// IssueCode issues an approved connection's enrolment code, for
// proposal.collect (follow-up plan, section 10's fixed interfaces): the
// approval of a connection.add proposal withholds the code from the approver,
// and the proposer collects it once. The command holds the instance lock,
// where credential.issued is recorded. The code is single use, valid 15
// minutes and void after 5 failed attempts, as connection.add's; a connection
// revoked or already enrolled since its approval has none to issue (409
// request_closed). Collecting it once is the caller's to enforce.
func IssueCode(c *core.Cmd, connectionID string) (code string, expires int64, err error) {
	m, err := connectionByID(c.Ctx, c.Q, connectionID)
	if err != nil {
		return "", 0, err
	}
	switch {
	case m == nil:
		return "", 0, fmt.Errorf("identity.IssueCode: no connection %s", connectionID)
	case m.RevokedAt.Valid:
		return "", 0, problem.RequestClosed(fmt.Sprintf("Connection %s was revoked since its approval; it has no code to collect.", clock.ShortID(m.ID)), "revoked")
	case m.EnrolledAt.Valid:
		return "", 0, problem.RequestClosed(fmt.Sprintf("Connection %s is enrolled already; it has no code to collect.", clock.ShortID(m.ID)), "enrolled")
	}
	// An admin who issued the connection a code since its approval
	// (connection.reissue_code) holds it: the proposer gets no second one, and
	// the admin's is not voided (finding r-15; the plan's F4).
	var live int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM credential WHERE connection_id = ? AND kind = 'enrolment_code' AND revoked_at IS NULL",
		m.ID).Scan(&live); err != nil {
		return "", 0, err
	}
	if live > 0 && !guardCodeReissued.Off() {
		return "", 0, problem.RequestClosed(fmt.Sprintf("An admin issued connection %s's enrolment code with connection.reissue_code since its approval, so there is none to collect; ask that admin for it.",
			clock.ShortID(m.ID)), "code_reissued")
	}
	code, expires, _, err = issueCodeFor(c, m)
	return code, expires, err
}
