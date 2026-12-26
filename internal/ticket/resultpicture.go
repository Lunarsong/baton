package ticket

import (
	"context"
	"fmt"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// WarnResultPicture is the code of the warning an agent's move into review
// gets when someone chose how the ticket's work should look and nothing
// shows how it came out (R216).
const WarnResultPicture = "result_picture_missing"

var guardResultPicture = guard.Declare("result_picture_warned",
	"an agent moves a ticket into review with no picture of the result, though a look was chosen on it from pictures, and hears nothing")

// resultPictureSQL reads a ticket's images for resultPictureWarning. r.seq,
// always above 0, is in no index: SQLite, which has no statistics, then
// reads a picture's own few references by attachment_ref_attachment, never
// every decision's in the workspace from the primary key alone.
const resultPictureSQL = `SELECT COALESCE(MAX(chosen), 0), COALESCE(MAX(COALESCE(cited, 9223372036854775807)), 0) FROM (
	SELECT (SELECT MIN(d.number) FROM attachment_ref r JOIN decision d ON d.workspace_id = r.workspace_id AND d.id = r.object_id
			WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.object = 'decision' AND r.seq > 0) AS cited,
		(SELECT MAX(d.number) FROM attachment_ref r JOIN decision d ON d.workspace_id = r.workspace_id AND d.id = r.object_id
			WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.object = 'decision' AND r.seq > 0 AND r.place LIKE 'options%' AND d.effective_answer_id IS NOT NULL) AS chosen
	FROM attachment a WHERE a.workspace_id = ? AND a.ticket_id = ? AND a.kind = 'image' AND a.withdrawn_at IS NULL AND a.redacted_at IS NULL) x`

// resultPictureWarning is the warning of a ticket on its way into review,
// from a state of another category, by an agent: nil unless an answered
// decision's options show pictures attached to the ticket and every image
// it holds is one that decision, or one raised before it, cites. The options
// are what might have been built, never what was; an image only a later
// decision cites is what was built, as that decision shows it. It never
// refuses.
func resultPictureWarning(ctx context.Context, q store.Queryer, a *core.Actor, ws int64, wsKey, ticketID, key, from, to string) (*problem.Violation, error) {
	if a.Kind != core.KindAgent || to != workflow.CategoryReview || from == to || guardResultPicture.Off() {
		return nil, nil
	}
	// The ticket's own images, few, each with the first decision that cites
	// it, past every one where none does, and the newest answered decision
	// with it on an option.
	var number, first int64
	err := q.QueryRowContext(ctx, resultPictureSQL, ws, ticketID).Scan(&number, &first)
	if err != nil || number == 0 || first > number {
		return nil, err
	}
	return &problem.Violation{Code: WarnResultPicture, Field: "attachments",
		Detail: fmt.Sprintf("A look was chosen in %s-D%d, and %s has no picture of what was built. Attach one, so the people who read it see the result: baton attach %s FILE --caption \"After\".", wsKey, number, key, key)}, nil
}
