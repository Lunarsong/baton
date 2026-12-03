-- Slice 2d (slice 2d plan, section 3; appendix F3): an item that item.settle
-- moved to another ticket names the item it came from, in the same
-- workspace. Existing items have none. No data, no event.

-- +goose Up
ALTER TABLE item ADD COLUMN source_item TEXT;

-- +goose Down
ALTER TABLE item DROP COLUMN source_item;
