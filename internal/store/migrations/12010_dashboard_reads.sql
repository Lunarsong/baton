-- Six reads of needs.get that start from what is few (BAT-293), not from
-- a workspace's every event of a type, decision, claim, question or ticket:
-- the events a coordinator marked, the decisions that still ask something
-- of someone, the claims stopped for idleness, a person's own questions,
-- the tickets they filed and the refusals Check shows. Each index but the
-- tickets' holds only the rows its read is for, so every other write costs
-- it a comparison and no page. The statements hold the same words as each
-- index's WHERE. No data, no event (I1).

-- +goose Up
CREATE INDEX event_as_coordinator ON event (workspace_id, seq) WHERE payload LIKE '%"as_coordinator":true%';
CREATE INDEX decision_pending ON decision (workspace_id, number)
    WHERE state IN ('open', 'delegated') OR ratification = 'pending';
CREATE INDEX claim_idle_stop ON claim (workspace_id, idle_stop, idle_stopped_at) WHERE idle_stop IS NOT NULL;
CREATE INDEX entry_question_author ON entry (author_id, state) WHERE type = 'question';
CREATE INDEX ticket_created_by ON ticket (created_by, workspace_id);
CREATE INDEX security_event_refused ON security_event (last_at) WHERE code IN ('human_only', 'connection_mismatch');

-- +goose Down
DROP INDEX security_event_refused;
DROP INDEX ticket_created_by;
DROP INDEX entry_question_author;
DROP INDEX claim_idle_stop;
DROP INDEX decision_pending;
DROP INDEX event_as_coordinator;
