-- Slice 3 (slice 3 plan, sections 2 and 3; ruling 10): a person's saved
-- views of the board, at most 50 per person per workspace. filter holds
-- the filters, changed_since, the lanes and the sort as JSON, at most 1 KB;
-- shared marks a view an admin shared with the workspace. Its version
-- covers every column. No data, no event (I1).

-- +goose Up
CREATE TABLE saved_view (
    id           TEXT    NOT NULL PRIMARY KEY,
    workspace_id BIGINT  NOT NULL,
    owner        TEXT    NOT NULL,
    name         TEXT    NOT NULL,
    filter       TEXT    NOT NULL DEFAULT '{}',
    shared       BOOLEAN NOT NULL DEFAULT FALSE,
    version      BIGINT  NOT NULL DEFAULT 1,
    created_at   BIGINT  NOT NULL,
    created_by   TEXT    NOT NULL,
    updated_at   BIGINT  NOT NULL,
    updated_by   TEXT    NOT NULL,
    UNIQUE (workspace_id, owner, name)
);

-- +goose Down
DROP TABLE saved_view;
