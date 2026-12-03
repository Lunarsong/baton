-- Slice 2a (slice 2a plan, section 3): two ticket columns outside its
-- version (E3). state_entered_seq is the event that moved the ticket into
-- its state: requires_summary_edit and requires_handoff count from it. It
-- is filled for existing tickets from each one's latest ticket.created or
-- ticket.transitioned event. unsummarised_since is when the first change
-- the summary does not reflect was made (a state change, or a status,
-- evidence or hand-off entry); an edit clears it, and 30 minutes after it
-- the summary is behind. NULL: nothing unreflected.

-- +goose Up
ALTER TABLE ticket ADD COLUMN state_entered_seq BIGINT NOT NULL DEFAULT 0;
ALTER TABLE ticket ADD COLUMN unsummarised_since BIGINT;
UPDATE ticket SET state_entered_seq = COALESCE((
    SELECT MAX(e.seq) FROM event e
    WHERE e.workspace_id = ticket.workspace_id AND e.object_id = ticket.id
      AND e.type IN ('ticket.created', 'ticket.transitioned')), 0);

-- +goose Down
ALTER TABLE ticket DROP COLUMN unsummarised_since;
ALTER TABLE ticket DROP COLUMN state_entered_seq;
