-- Slice 3 (R207, B3-G11): notification.list reads a workspace's newest
-- events of four kinds, newest first; this index bounds that read to the
-- events of those kinds instead of the workspace's whole history. No data,
-- no event (I1).

-- +goose Up
CREATE INDEX event_type ON event (workspace_id, type, seq);

-- +goose Down
DROP INDEX event_type;
