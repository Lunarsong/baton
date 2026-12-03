-- A security event names the operation refused, and the key of the
-- ticket, decision or workspace its path named, so Needs me's Check rows
-- say what an agent tried and on what. Empty for every row before it.
-- security_event is bookkeeping, outside the event log: no data, no event.

-- +goose Up
ALTER TABLE security_event ADD COLUMN operation TEXT NOT NULL DEFAULT '';
ALTER TABLE security_event ADD COLUMN object TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE security_event DROP COLUMN object;
ALTER TABLE security_event DROP COLUMN operation;
