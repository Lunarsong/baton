-- Staying reachable: when each session last listened, that is held a
-- long-poll (event.read with wait, which baton wait makes), and when its
-- responsible person was last told it had stopped. Both are touch-table
-- bookkeeping beside last_seen_at: listened_at is coalesced in memory and
-- written with the 30 s touch flush, and lapse_told_at by the session sweep
-- once per lapse. The columns come with their defaults, so no row is
-- rewritten and no event is written (I1).

-- +goose Up
ALTER TABLE session_seen ADD COLUMN listened_at BIGINT NOT NULL DEFAULT 0;
ALTER TABLE session_seen ADD COLUMN lapse_told_at BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE session_seen DROP COLUMN lapse_told_at;
ALTER TABLE session_seen DROP COLUMN listened_at;
