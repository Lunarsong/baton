-- An approval's outcome (BAT-231): what the approved operation did of
-- what was proposed, as JSON, which proposal.get reads once the proposal
-- is approved. For arcs.move it is each move in order: made, skipped (its
-- approver unticked it) or refused (with the code and detail
-- ticket.transition would have answered alone), and the state the arc
-- stood in when it was approved. Any other proposal, and one not approved,
-- has ''. It is not in the proposal's hash. No data, no event (I1).

-- +goose Up
ALTER TABLE proposal ADD COLUMN outcome TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE proposal DROP COLUMN outcome;
