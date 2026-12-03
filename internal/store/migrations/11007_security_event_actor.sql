-- Slice 3 (R207, B3-G7): an account's sign-in activity (me.signins) and
-- the bell's failed sign-ins read one account's security_event rows over
-- 90 days, newest minute first; this index bounds that read to the
-- account's rows. No data, no event (I1).

-- +goose Up
CREATE INDEX security_event_actor ON security_event (actor_id, minute);

-- +goose Down
DROP INDEX security_event_actor;
