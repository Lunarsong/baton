-- Slice 2b (slice 2b plan, section 3; I13): a decision entry names its
-- decision and answer. 2a reserved decision_answer_id; decision_id is new.
-- Only an answer writes a decision entry: its body is the answer's text,
-- byte for byte, and fields hold the key, answer id, kinds, option, comment
-- and reasoning. No row is rewritten: slice 2a refused every decision
-- entry, so none exists.

-- +goose Up
ALTER TABLE entry ADD COLUMN decision_id TEXT;
CREATE INDEX entry_decision ON entry (workspace_id, decision_id);

-- +goose Down
DROP INDEX entry_decision;
ALTER TABLE entry DROP COLUMN decision_id;
