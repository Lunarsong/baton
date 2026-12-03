-- Mentions in a step's detail (R390): the members an item's change
-- mentions in its detail that the detail before it did not, @handle
-- outside code, as summary_mention holds a summary's. A row is keyed by
-- the item's version the change made; created_seq is the change's event
-- (item.added or item.updated), which FYI's row is named by. No data, no
-- event (I1).

-- +goose Up
CREATE TABLE item_mention (
    workspace_id BIGINT NOT NULL,
    item_id      TEXT   NOT NULL,
    version      BIGINT NOT NULL,
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    author_id    TEXT   NOT NULL,
    created_at   BIGINT NOT NULL,
    created_seq  BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, item_id, version, actor_id)
);
CREATE INDEX item_mention_actor ON item_mention (actor_id, workspace_id);

-- +goose Down
DROP TABLE item_mention;
