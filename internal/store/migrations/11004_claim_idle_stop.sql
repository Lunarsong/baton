-- Slice 3 (appendix A4, Idle rules): a claim's stop at an idle limit. A
-- renewal past the 2-hour clock records idle_stop 'no_progress', one past
-- the 8-hour clock 'no_change', with idle_stopped_at; the claim keeps its
-- state until its lease runs out. After a 'no_change' stop the same agent
-- starts no new run on the ticket until someone else changes it, however
-- long after. No data, no event (I1).

-- +goose Up
ALTER TABLE claim ADD COLUMN idle_stop TEXT;
ALTER TABLE claim ADD COLUMN idle_stopped_at BIGINT;

-- +goose Down
ALTER TABLE claim DROP COLUMN idle_stopped_at;
ALTER TABLE claim DROP COLUMN idle_stop;
