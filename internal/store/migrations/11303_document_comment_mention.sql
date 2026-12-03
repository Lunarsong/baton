-- Design documents (design-docs plan, section 3; R316 F): the members a
-- document comment mentions, @handle in its body outside code, as
-- entry_mention holds an entry's. FYI reads a person's mentions by
-- actor_id. No data, no event (I1).

-- +goose Up
CREATE TABLE document_comment_mention (
    workspace_id BIGINT NOT NULL,
    comment_id   TEXT   NOT NULL,
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    PRIMARY KEY (comment_id, actor_id)
);
CREATE INDEX document_comment_mention_actor ON document_comment_mention (actor_id);

-- +goose Down
DROP TABLE document_comment_mention;
