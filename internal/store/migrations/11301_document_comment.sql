-- Design documents (design-docs plan, section 3): a comment on a section
-- of a document, with a quote of its words, on the version it was made
-- on; reply_to makes a thread, and resolved_seq and resolved_by close it
-- until it is reopened. No data, no event (I1).

-- +goose Up
CREATE TABLE document_comment (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL,
    ticket_id    TEXT   NOT NULL,
    section_id   TEXT   NOT NULL,
    reply_to     TEXT,
    on_version   BIGINT NOT NULL,
    quote        TEXT,
    body         TEXT   NOT NULL,
    actor_id     TEXT   NOT NULL,
    created_seq  BIGINT NOT NULL,
    resolved_seq BIGINT,
    resolved_by  TEXT,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL
);
CREATE INDEX document_comment_ticket ON document_comment (ticket_id, section_id);

-- +goose Down
DROP TABLE document_comment;
