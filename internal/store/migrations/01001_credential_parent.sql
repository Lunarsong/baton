-- Identity: the credential a session token was started from (a connection
-- token or a personal token), so that revoking a personal token ends the
-- human CLI sessions it started, and a session token's use counts as its
-- parent's last use (appendix E2). Empty for every other kind.

-- +goose Up
ALTER TABLE credential ADD COLUMN parent_id TEXT NOT NULL DEFAULT '';
CREATE INDEX credential_parent ON credential (parent_id);

-- +goose Down
DROP INDEX credential_parent;
ALTER TABLE credential DROP COLUMN parent_id;
