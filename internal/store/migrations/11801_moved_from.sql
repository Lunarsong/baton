-- A merge (ticket.mark_duplicate, find-step plan, section 5) moves the
-- duplicate's waits and items onto the ticket it goes into, and an unmerge
-- moves back those still open and unchanged since. A wait or item has a
-- holder mark: moved_from is the ticket it was moved from, and moved_seq
-- the merge's sequence, replayed from wait.moved and item.moved. A ticket
-- wait also has a target mark (R443): retargeted_from is the ticket it
-- waited on before a merge of that ticket retargeted it, and
-- retargeted_seq that merge's sequence, replayed from wait.retargeted. No
-- data, no event (I1).

-- +goose Up
ALTER TABLE wait ADD COLUMN moved_from TEXT;
ALTER TABLE wait ADD COLUMN moved_seq BIGINT;
ALTER TABLE wait ADD COLUMN retargeted_from TEXT;
ALTER TABLE wait ADD COLUMN retargeted_seq BIGINT;
ALTER TABLE item ADD COLUMN moved_from TEXT;
ALTER TABLE item ADD COLUMN moved_seq BIGINT;
CREATE INDEX wait_moved_from ON wait (workspace_id, moved_from);
CREATE INDEX wait_retargeted_from ON wait (workspace_id, retargeted_from);
CREATE INDEX item_moved_from ON item (workspace_id, moved_from);

-- +goose Down
DROP INDEX item_moved_from;
DROP INDEX wait_retargeted_from;
DROP INDEX wait_moved_from;
ALTER TABLE item DROP COLUMN moved_seq;
ALTER TABLE item DROP COLUMN moved_from;
ALTER TABLE wait DROP COLUMN retargeted_seq;
ALTER TABLE wait DROP COLUMN retargeted_from;
ALTER TABLE wait DROP COLUMN moved_seq;
ALTER TABLE wait DROP COLUMN moved_from;
