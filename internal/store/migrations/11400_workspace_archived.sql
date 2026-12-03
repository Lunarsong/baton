-- R364 (BAT-133): when an operator archived a workspace, NULL while it is
-- live. workspace.archive sets it and workspace.restore clears it, each
-- with its event on the instance stream (workspace.archived,
-- workspace.restored), so the audit replays it.

-- +goose Up
ALTER TABLE workspace ADD COLUMN archived_at BIGINT;

-- +goose Down
ALTER TABLE workspace DROP COLUMN archived_at;
