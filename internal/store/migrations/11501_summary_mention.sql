-- Mentions in a summary (R376): the members a summary's change mentions
-- that the field's text before it did not, @handle outside code, as
-- entry_mention holds an entry's and document_comment_mention a comment's.
-- A row is keyed by the summary's version the change made and the field
-- its text is in; created_seq is the change's event (summary.updated, or
-- ticket.created for a new ticket's summary), which FYI's row is named by.
-- No data, no event (I1).

-- +goose Up
CREATE TABLE summary_mention (
    workspace_id BIGINT NOT NULL,
    ticket_id    TEXT   NOT NULL,
    version      BIGINT NOT NULL,
    field        TEXT   NOT NULL,
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    author_id    TEXT   NOT NULL,
    created_at   BIGINT NOT NULL,
    created_seq  BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, ticket_id, version, field, actor_id)
);
CREATE INDEX summary_mention_actor ON summary_mention (actor_id, workspace_id);

-- +goose Down
DROP TABLE summary_mention;
