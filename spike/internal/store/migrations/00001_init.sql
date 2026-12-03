-- The spike's schema, in the SQL subset SQLite and PostgreSQL share:
-- BIGINT and TEXT columns, times as UTC milliseconds, canonical JSON as TEXT,
-- partial indexes and RETURNING. No dialect branches.

-- +goose Up
CREATE TABLE instance (
    id         BIGINT PRIMARY KEY,
    lock_count BIGINT NOT NULL DEFAULT 0,
    event_seq  BIGINT NOT NULL DEFAULT 0,
    head_hash  TEXT   NOT NULL DEFAULT '',
    last_now   BIGINT NOT NULL DEFAULT 0
);
INSERT INTO instance (id) VALUES (1);

CREATE TABLE workspace (
    id             BIGINT PRIMARY KEY,
    key            TEXT   NOT NULL UNIQUE,
    lock_count     BIGINT NOT NULL DEFAULT 0,
    event_seq      BIGINT NOT NULL DEFAULT 0,
    head_hash      TEXT   NOT NULL DEFAULT '',
    last_now       BIGINT NOT NULL DEFAULT 0,
    next_ticket_no BIGINT NOT NULL DEFAULT 1
);

CREATE TABLE principal (
    id     TEXT PRIMARY KEY,
    handle TEXT NOT NULL UNIQUE,
    kind   TEXT NOT NULL
);

CREATE TABLE membership (
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    principal_id TEXT   NOT NULL REFERENCES principal (id),
    role_labels  TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, principal_id)
);

CREATE TABLE machine (
    id           TEXT PRIMARY KEY,
    principal_id TEXT NOT NULL REFERENCES principal (id),
    install_id   TEXT NOT NULL,
    host_label   TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    revoked_at   BIGINT,
    UNIQUE (principal_id, install_id)
);

CREATE TABLE session (
    id           TEXT   PRIMARY KEY,
    principal_id TEXT   NOT NULL REFERENCES principal (id),
    machine_id   TEXT   NOT NULL REFERENCES machine (id),
    token_hash   TEXT   NOT NULL UNIQUE,
    started_at   BIGINT NOT NULL,
    expires_at   BIGINT NOT NULL,
    ended_at     BIGINT,
    end_reason   TEXT
);

CREATE TABLE session_role (
    session_id   TEXT   NOT NULL REFERENCES session (id),
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    acting_role  TEXT   NOT NULL,
    PRIMARY KEY (session_id, workspace_id)
);

CREATE TABLE wip_limit (
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    scope        TEXT   NOT NULL,
    subject      TEXT   NOT NULL,
    lim          BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, scope, subject)
);

CREATE TABLE ticket (
    id           TEXT   PRIMARY KEY,
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    number       BIGINT NOT NULL,
    title        TEXT   NOT NULL,
    state        TEXT   NOT NULL,
    version      BIGINT NOT NULL,
    created_at   BIGINT NOT NULL,
    UNIQUE (workspace_id, number)
);

CREATE TABLE summary (
    ticket_id    TEXT   PRIMARY KEY REFERENCES ticket (id),
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    status       TEXT   NOT NULL,
    version      BIGINT NOT NULL,
    updated_at   BIGINT NOT NULL
);

CREATE TABLE claim (
    id               TEXT   PRIMARY KEY,
    workspace_id     BIGINT NOT NULL REFERENCES workspace (id),
    ticket_id        TEXT   NOT NULL REFERENCES ticket (id),
    session_id       TEXT   NOT NULL REFERENCES session (id),
    principal_id     TEXT   NOT NULL,
    machine_id       TEXT   NOT NULL,
    acting_role      TEXT   NOT NULL,
    ttl_s            BIGINT NOT NULL,
    acquired_at      BIGINT NOT NULL,
    renewed_at       BIGINT NOT NULL,
    expires_at       BIGINT NOT NULL,
    last_progress_at BIGINT,
    progress_note    TEXT,
    version          BIGINT NOT NULL,
    state            TEXT   NOT NULL,
    ended_at         BIGINT,
    ended_by         TEXT,
    end_reason       TEXT,
    replaces         TEXT
);
-- I5: at most one active claim per ticket.
CREATE UNIQUE INDEX claim_one_active ON claim (workspace_id, ticket_id) WHERE state = 'active';
CREATE INDEX claim_active_session ON claim (session_id) WHERE state = 'active';
CREATE INDEX claim_active_expiry ON claim (expires_at) WHERE state = 'active';
CREATE INDEX claim_ticket ON claim (workspace_id, ticket_id, acquired_at);

-- workspace_id 0 is the instance stream (sessions, machines).
CREATE TABLE event (
    workspace_id         BIGINT NOT NULL,
    seq                  BIGINT NOT NULL,
    at                   BIGINT NOT NULL,
    actor_principal      TEXT   NOT NULL,
    actor_kind           TEXT   NOT NULL,
    actor_credential     TEXT   NOT NULL,
    actor_machine        TEXT   NOT NULL,
    actor_session        TEXT   NOT NULL,
    type                 TEXT   NOT NULL,
    object_type          TEXT   NOT NULL,
    object_id            TEXT   NOT NULL,
    version_after        BIGINT NOT NULL,
    ticket_ids           TEXT   NOT NULL,
    payload              TEXT   NOT NULL,
    payload_hash         TEXT   NOT NULL,
    prev_hash            TEXT   NOT NULL,
    hash                 TEXT   NOT NULL,
    idempotency_key      TEXT   NOT NULL DEFAULT '',
    lint_ruleset_version BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (workspace_id, seq)
);
CREATE INDEX event_object ON event (workspace_id, object_id, seq);

CREATE TABLE idempotency (
    workspace_id    BIGINT NOT NULL,
    principal_id    TEXT   NOT NULL,
    key             TEXT   NOT NULL,
    op              TEXT   NOT NULL,
    target          TEXT   NOT NULL,
    request_hash    TEXT   NOT NULL,
    response_status BIGINT NOT NULL,
    response_body   TEXT   NOT NULL,
    event_seq       BIGINT NOT NULL,
    expires_at      BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, principal_id, key)
);

-- +goose Down
DROP TABLE idempotency;
DROP TABLE event;
DROP TABLE claim;
DROP TABLE summary;
DROP TABLE ticket;
DROP TABLE wip_limit;
DROP TABLE session_role;
DROP TABLE session;
DROP TABLE machine;
DROP TABLE membership;
DROP TABLE principal;
DROP TABLE workspace;
DROP TABLE instance;
