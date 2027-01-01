-- Edits of lint rules that may have held redacted words (BAT-324). A rule
-- made of a redacted text keeps it in its pattern; an edit of that pattern
-- leaves the old one in the unused parts of the SQLite database's files, so
-- the workspace's latest redaction is then owed a clear again: its cleared_at
-- is NULL once more.
--
-- again_first and again_seq are the sequence numbers of the first and the
-- last event, since the redaction was last cleared, that left such a pattern
-- there, NULL for none: the clear waits for a pause after the last, and an
-- edit made while it runs is not among what it reached.
--
-- A rule or allow entry edited since its workspace's latest redaction may
-- have left an old pattern there, so that redaction is owed a clear. Its own
-- event stands for the edits', which makes it count as cleared before.
-- Bookkeeping: no event is written and no version changes (I1).

-- +goose Up
ALTER TABLE redaction ADD COLUMN again_first BIGINT;
ALTER TABLE redaction ADD COLUMN again_seq BIGINT;
UPDATE redaction SET cleared_at = NULL, again_first = seq, again_seq = seq
WHERE cleared_at IS NOT NULL
  AND seq = (SELECT MAX(l.seq) FROM redaction l WHERE l.workspace_id = redaction.workspace_id)
  AND (EXISTS (SELECT 1 FROM lint_rule e WHERE e.workspace_id = redaction.workspace_id AND e.updated_at >= redaction.created_at
         AND e.version > CASE e.state WHEN 'removed' THEN 2 ELSE 1 END)
    OR EXISTS (SELECT 1 FROM lint_allow e WHERE e.workspace_id = redaction.workspace_id AND e.updated_at >= redaction.created_at
         AND e.version > CASE e.state WHEN 'removed' THEN 2 ELSE 1 END));

-- +goose Down
ALTER TABLE redaction DROP COLUMN again_seq;
ALTER TABLE redaction DROP COLUMN again_first;
