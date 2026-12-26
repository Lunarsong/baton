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

// resultPictureWarning is the warning of a ticket on its way into review,
// from a state of another category, by an agent: nil unless an answered
// decision's options show pictures attached to the ticket and every image
// it holds is one a decision cites. The options are what might have been
// built, never what was. It never refuses.
func resultPictureWarning(ctx context.Context, q store.Queryer, a *core.Actor, ws int64, wsKey, ticketID, key, from, to string) (*problem.Violation, error) {
	if a.Kind != core.KindAgent || to != workflow.CategoryReview || from == to || guardResultPicture.Off() {
		return nil, nil
	}
	// The ticket's own images, few, each with how often a decision cites it
	// and the newest answered decision with it on an option.
	var number, results int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(chosen), 0), COALESCE(SUM(CASE WHEN cited = 0 THEN 1 ELSE 0 END), 0) FROM (
		SELECT (SELECT COUNT(*) FROM attachment_ref r WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.object = 'decision') AS cited,
			(SELECT MAX(d.number) FROM attachment_ref r JOIN decision d ON d.workspace_id = r.workspace_id AND d.id = r.object_id
				WHERE r.workspace_id = a.workspace_id AND r.attachment_id = a.id AND r.object = 'decision' AND r.place LIKE 'options%' AND d.effective_answer_id IS NOT NULL) AS chosen
		FROM attachment a WHERE a.workspace_id = ? AND a.ticket_id = ? AND a.kind = 'image' AND a.withdrawn_at IS NULL AND a.redacted_at IS NULL) x`, ws, ticketID).Scan(&number, &results)
	if err != nil || number == 0 || results > 0 {
		return nil, err
	}
	return &problem.Violation{Code: WarnResultPicture, Field: "attachments",
		Detail: fmt.Sprintf("A look was chosen in %s-D%d, and %s has no picture of what was built. Attach one, so the people who read it see the result: baton attach %s FILE --caption \"After\".", wsKey, number, key, key)}, nil
}
