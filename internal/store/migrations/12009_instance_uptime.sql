-- When the server was away, stopped or asleep (BAT-289): a quiet ticket has
-- an hour from when it came back, and the next start has to know of it. JSON
-- that internal/app writes; the default is a server that was never away.
-- No event is written (I1): it is the server's own, no one's act.

-- +goose Up
ALTER TABLE instance ADD COLUMN uptime TEXT NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE instance DROP COLUMN uptime;
