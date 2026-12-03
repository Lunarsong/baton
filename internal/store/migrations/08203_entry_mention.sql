-- Hotfix batch 7b (BAT-67): the members an entry mentions, @handle in its
-- text outside code, each a member of the entry's workspace when it was
-- written. FYI reads a person's mentions by actor_id. The entry's event
-- names the handles and is addressed to them. No data, no event.

-- +goose Up
CREATE TABLE entry_mention (
    workspace_id BIGINT NOT NULL,
    entry_id     TEXT   NOT NULL,
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    created_at   BIGINT NOT NULL,
    PRIMARY KEY (entry_id, actor_id)
);
CREATE INDEX entry_mention_actor ON entry_mention (actor_id, created_at);

-- +goose Down
DROP TABLE entry_mention;
