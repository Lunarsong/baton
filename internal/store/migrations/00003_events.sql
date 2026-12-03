-- Events and idempotency records (plan section 3, appendix E2, E7).
--
-- workspace_id 0 is the instance stream. The actor column holds the actor's
-- whole identity as canonical JSON, as at write time (I4); the four actor_*
-- columns copy values from it for later filtering. The chain hash covers the
-- actor column and the four copies. No index on the copies: no slice 1 query
-- filters by actor.

-- +goose Up
CREATE TABLE event (
    workspace_id         BIGINT NOT NULL,
    seq                  BIGINT NOT NULL,
    at                   BIGINT NOT NULL,
    actor_id             TEXT   NOT NULL,
    actor_kind           TEXT   NOT NULL,
    actor_session_id     TEXT   NOT NULL DEFAULT '',
    actor_connection_id  TEXT   NOT NULL DEFAULT '',
    actor                TEXT   NOT NULL,
    type                 TEXT   NOT NULL,
    object_type          TEXT   NOT NULL,
    object_id            TEXT   NOT NULL,
    version_after        BIGINT NOT NULL,
    ticket_ids           TEXT   NOT NULL DEFAULT '[]',
    payload              TEXT   NOT NULL,
    payload_hash         TEXT   NOT NULL,
    prev_hash            TEXT   NOT NULL,
    hash                 TEXT   NOT NULL,
    lint_ruleset_version BIGINT NOT NULL DEFAULT 0,
    idempotency_key      TEXT   NOT NULL DEFAULT '',
    redacted             BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, seq)
);
CREATE INDEX event_object ON event (workspace_id, object_id, seq);

-- Keys are scoped to (workspace, actor) and last 7 days (appendix A8).
-- response_body never holds a secret shown once: those fields are withheld.
CREATE TABLE idempotency (
    workspace_id    BIGINT NOT NULL,
    actor_id        TEXT   NOT NULL,
    key             TEXT   NOT NULL,
    op              TEXT   NOT NULL,
    target          TEXT   NOT NULL,
    request_hash    TEXT   NOT NULL,
    response_status BIGINT NOT NULL,
    response_body   TEXT   NOT NULL,
    event_seq       BIGINT NOT NULL,
    expires_at      BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, actor_id, key)
);

-- +goose Down
DROP TABLE idempotency;
DROP TABLE event;
