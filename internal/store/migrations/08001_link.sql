-- Slice 2c (slice 2c plan, section 3; appendix E2, E3): a ticket's typed
-- links. kind is duplicates, relates-to, supersedes or external, with no
-- CHECK: the kinds live in Go, as a wait's do. A link between tickets names
-- target_ticket_id, drawn from the obsolete ticket to the canonical one,
-- and relates-to is stored once; an external link names url and url_kind
-- (pull_request, commit, branch, build or ci_run). live_status is set by
-- inbound events, and is NULL until then. A removed link keeps its row,
-- with removed_at and removed_by. created_seq is link.added. Its version
-- covers every column (E3). No data, no event (I1).

-- +goose Up
CREATE TABLE link (
    id               TEXT   NOT NULL PRIMARY KEY,
    workspace_id     BIGINT NOT NULL,
    ticket_id        TEXT   NOT NULL,
    kind             TEXT   NOT NULL,
    target_ticket_id TEXT,
    url              TEXT,
    url_kind         TEXT,
    live_status      TEXT,
    removed_at       BIGINT,
    removed_by       TEXT,
    created_seq      BIGINT NOT NULL,
    version          BIGINT NOT NULL DEFAULT 1,
    created_at       BIGINT NOT NULL,
    created_by       TEXT   NOT NULL,
    updated_at       BIGINT NOT NULL,
    updated_by       TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id),
    FOREIGN KEY (workspace_id, target_ticket_id) REFERENCES ticket (workspace_id, id)
);
-- A live link is stored once: to a ticket, or to an address.
CREATE UNIQUE INDEX link_ticket_live ON link (workspace_id, ticket_id, kind, target_ticket_id)
    WHERE removed_at IS NULL AND target_ticket_id IS NOT NULL;
CREATE UNIQUE INDEX link_url_live ON link (workspace_id, ticket_id, kind, url)
    WHERE removed_at IS NULL AND url IS NOT NULL;
CREATE INDEX link_target ON link (workspace_id, target_ticket_id);

-- +goose Down
DROP TABLE link;
