-- Instance-level tables (plan section 3, appendix E1), in the SQL subset
-- SQLite and PostgreSQL share: BIGINT and TEXT columns, times as UTC
-- milliseconds, canonical JSON as TEXT, booleans as BIGINT 0 or 1, partial
-- indexes. Dialect code lives only in Go migrations.
--
-- Every mutable table has version, created_at, created_by, updated_at and
-- updated_by (TestEveryMutableTableHasVersion).

-- +goose Up
CREATE TABLE instance (
    id                 BIGINT NOT NULL PRIMARY KEY,
    lock_count         BIGINT NOT NULL DEFAULT 0,
    event_seq          BIGINT NOT NULL DEFAULT 0,
    head_hash          TEXT   NOT NULL DEFAULT '',
    last_now           BIGINT NOT NULL DEFAULT 0,
    epoch              TEXT   NOT NULL DEFAULT '',
    next_workspace_id  BIGINT NOT NULL DEFAULT 1,
    min_client_version TEXT   NOT NULL DEFAULT ''
);
INSERT INTO instance (id) VALUES (1);

CREATE TABLE actor (
    id            TEXT   NOT NULL PRIMARY KEY,
    kind          TEXT   NOT NULL,
    handle        TEXT   NOT NULL,
    display_name  TEXT   NOT NULL DEFAULT '',
    operator      BIGINT NOT NULL DEFAULT 0,
    password_hash TEXT   NOT NULL DEFAULT '',
    theme         TEXT   NOT NULL DEFAULT 'dark',
    disabled_at   BIGINT,
    version       BIGINT NOT NULL DEFAULT 1,
    created_at    BIGINT NOT NULL,
    created_by    TEXT   NOT NULL,
    updated_at    BIGINT NOT NULL,
    updated_by    TEXT   NOT NULL
);
CREATE UNIQUE INDEX actor_handle ON actor (handle);

-- workspaces, scopes and expires_at hold what connection.add was given until
-- enrolment issues the connection token, which carries them from then on.
CREATE TABLE connection (
    id                       TEXT   NOT NULL PRIMARY KEY,
    agent_id                 TEXT   NOT NULL REFERENCES actor (id),
    install_id               TEXT,
    host_label               TEXT   NOT NULL,
    address_binding          TEXT   NOT NULL DEFAULT 'subnet',
    workspaces               TEXT   NOT NULL DEFAULT '[]',
    scopes                   TEXT   NOT NULL DEFAULT '[]',
    expires_at               BIGINT,
    responsible_human        TEXT   NOT NULL REFERENCES actor (id),
    responsible_confirmed_at BIGINT,
    enrolled_at              BIGINT,
    revoked_at               BIGINT,
    revoked_by               TEXT,
    revoke_reason            TEXT,
    version                  BIGINT NOT NULL DEFAULT 1,
    created_at               BIGINT NOT NULL,
    created_by               TEXT   NOT NULL,
    updated_at               BIGINT NOT NULL,
    updated_by               TEXT   NOT NULL
);
CREATE UNIQUE INDEX connection_install ON connection (agent_id, install_id);
CREATE INDEX connection_responsible ON connection (responsible_human);

-- session_id names the session a session token or web session belongs to;
-- it has no foreign key because session also names its credential.
CREATE TABLE credential (
    id              TEXT   NOT NULL PRIMARY KEY,
    kind            TEXT   NOT NULL,
    actor_id        TEXT   REFERENCES actor (id),
    connection_id   TEXT   REFERENCES connection (id),
    session_id      TEXT,
    label           TEXT   NOT NULL DEFAULT '',
    scopes          TEXT   NOT NULL DEFAULT '[]',
    workspaces      TEXT   NOT NULL DEFAULT '[]',
    issued_by       TEXT   NOT NULL,
    issued_at       BIGINT NOT NULL,
    expires_at      BIGINT,
    used_at         BIGINT,
    revoked_at      BIGINT,
    revoked_by      TEXT,
    secret_hash     TEXT   NOT NULL,
    bound_address   TEXT   NOT NULL DEFAULT '',
    failed_attempts BIGINT NOT NULL DEFAULT 0,
    version         BIGINT NOT NULL DEFAULT 1,
    created_at      BIGINT NOT NULL,
    created_by      TEXT   NOT NULL,
    updated_at      BIGINT NOT NULL,
    updated_by      TEXT   NOT NULL
);
CREATE UNIQUE INDEX credential_secret ON credential (secret_hash);
-- A connection holds one live connection token and one live enrolment code,
-- but any number of session tokens.
CREATE UNIQUE INDEX credential_live_per_connection ON credential (kind, connection_id)
    WHERE revoked_at IS NULL AND kind IN ('connection_token', 'enrolment_code');
CREATE INDEX credential_actor ON credential (actor_id, kind);
CREATE INDEX credential_session ON credential (session_id);

CREATE TABLE session (
    id                  TEXT   NOT NULL PRIMARY KEY,
    kind                TEXT   NOT NULL,
    actor_id            TEXT   NOT NULL REFERENCES actor (id),
    connection_id       TEXT   REFERENCES connection (id),
    credential_id       TEXT   REFERENCES credential (id),
    acting_roles        TEXT   NOT NULL DEFAULT '{}',
    responsible_human   TEXT,
    launched_by         TEXT,
    started_at          BIGINT NOT NULL,
    expires_at          BIGINT NOT NULL,
    ended_at            BIGINT,
    end_reason          TEXT,
    address             TEXT   NOT NULL DEFAULT '',
    client              TEXT   NOT NULL DEFAULT '',
    client_version      TEXT   NOT NULL DEFAULT '',
    model               TEXT   NOT NULL DEFAULT '',
    harness             TEXT   NOT NULL DEFAULT '',
    harness_version     TEXT   NOT NULL DEFAULT '',
    reported_install_id TEXT   NOT NULL DEFAULT '',
    reported_host_label TEXT   NOT NULL DEFAULT '',
    version             BIGINT NOT NULL DEFAULT 1,
    created_at          BIGINT NOT NULL,
    created_by          TEXT   NOT NULL,
    updated_at          BIGINT NOT NULL,
    updated_by          TEXT   NOT NULL
);
CREATE INDEX session_actor ON session (actor_id, ended_at);
CREATE INDEX session_connection ON session (connection_id, ended_at);

-- The security-event stream (appendix A3): one row per bucket (minute,
-- credential or attempted handle, address, code) with a count. Written
-- outside the workspace lock and the feed.
CREATE TABLE security_event (
    id            TEXT   NOT NULL PRIMARY KEY,
    minute        BIGINT NOT NULL,
    bucket        TEXT   NOT NULL,
    credential_id TEXT   NOT NULL DEFAULT '',
    actor_id      TEXT   NOT NULL DEFAULT '',
    address       TEXT   NOT NULL DEFAULT '',
    code          TEXT   NOT NULL,
    rule_id       TEXT   NOT NULL DEFAULT '',
    count         BIGINT NOT NULL DEFAULT 0,
    first_at      BIGINT NOT NULL,
    last_at       BIGINT NOT NULL
);
CREATE UNIQUE INDEX security_event_bucket ON security_event (bucket);
CREATE INDEX security_event_minute ON security_event (minute);

-- Touch tables (appendix E2): unversioned, without events, coalesced in
-- memory and flushed every 30 s.
CREATE TABLE session_seen (
    session_id   TEXT   NOT NULL PRIMARY KEY,
    last_seen_at BIGINT NOT NULL
);

CREATE TABLE credential_use (
    credential_id TEXT   NOT NULL PRIMARY KEY,
    last_used_at  BIGINT NOT NULL,
    address       TEXT   NOT NULL DEFAULT '',
    install_id    TEXT   NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE credential_use;
DROP TABLE session_seen;
DROP TABLE security_event;
DROP TABLE session;
DROP TABLE credential;
DROP TABLE connection;
DROP TABLE actor;
DROP TABLE instance;
