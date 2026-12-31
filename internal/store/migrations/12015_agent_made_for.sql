-- Whom an agent was made for (BAT-322, BAT-D140 A). made_for is the
-- workspace it was made a member of in the write that made it, NULL when it
-- was made for none or for several; created_by is its maker. admin_made is
-- 1 when the maker did so as an admin of that workspace who didn't run the
-- server: it counts towards the workspace's limit, and each operator's
-- Check tells of it. Agents made before are NULL and 0.
-- No row is rewritten and no event is written (I1).

-- +goose Up
ALTER TABLE actor ADD COLUMN made_for BIGINT REFERENCES workspace (id);
ALTER TABLE actor ADD COLUMN admin_made BIGINT NOT NULL DEFAULT 0;
CREATE INDEX actor_made_for ON actor (made_for, created_at) WHERE made_for IS NOT NULL;

-- +goose Down
DROP INDEX actor_made_for;
ALTER TABLE actor DROP COLUMN admin_made;
ALTER TABLE actor DROP COLUMN made_for;
