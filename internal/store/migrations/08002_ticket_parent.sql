-- Slice 2c (slice 2c plan, section 3; appendix E3): a ticket's parent, a
-- ticket of the same workspace, under the ticket's version. NULL for none.
-- No data, no event (I1).

-- +goose Up
ALTER TABLE ticket ADD COLUMN parent_id TEXT REFERENCES ticket (id);
CREATE INDEX ticket_parent ON ticket (workspace_id, parent_id);

-- +goose Down
DROP INDEX ticket_parent;
ALTER TABLE ticket DROP COLUMN parent_id;
