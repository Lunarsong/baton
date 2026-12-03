-- Slice 2a (slice 2a plan, section 3): every existing ticket gets an empty
-- summary at version 1, created by the system actor at the ticket's own
-- creation time. It records no event (I1): the summaries' rows-against-
-- events check replays ticket.created and summary.updated from this empty
-- version-1 baseline. A ticket that has a summary already keeps it.

-- +goose Up
INSERT INTO summary (workspace_id, ticket_id, version, created_at, created_by, updated_at, updated_by)
SELECT t.workspace_id, t.id, 1, t.created_at, 'system', t.created_at, 'system'
FROM ticket t
WHERE NOT EXISTS (SELECT 1 FROM summary s WHERE s.workspace_id = t.workspace_id AND s.ticket_id = t.id);

-- +goose Down
DELETE FROM summary
WHERE version = 1 AND created_by = 'system' AND edited_at IS NULL
  AND goal = '' AND status = '' AND next_step = '' AND notes = '';
