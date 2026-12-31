-- When a redaction's old text was gone from the SQLite database's own files
-- (BAT-32, BAT-D139 A): once the file is written anew and its log emptied.
-- NULL while that is still to be done, so a crash, a stop or a full disk
-- leaves it owed, and so it is of every redaction from before this column.
-- On PostgreSQL it stays NULL: Baton cannot tell when that server's files
-- lose the text. The index holds only what is owed: the server looks each
-- second.
-- Bookkeeping: no event is written and no version changes (I1).

-- +goose Up
ALTER TABLE redaction ADD COLUMN cleared_at BIGINT;
CREATE INDEX redaction_uncleared ON redaction (created_at) WHERE cleared_at IS NULL;

-- +goose Down
DROP INDEX redaction_uncleared;
ALTER TABLE redaction DROP COLUMN cleared_at;
