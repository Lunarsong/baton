-- BAT-143: a step's detail, Markdown of at most 4,096 bytes that item.add
-- and item.update set and item.get returns; NULL for none. Its version
-- covers it with every other column (E3). No data, no event (I1).

-- +goose Up
ALTER TABLE item ADD COLUMN detail TEXT;

-- +goose Down
ALTER TABLE item DROP COLUMN detail;
