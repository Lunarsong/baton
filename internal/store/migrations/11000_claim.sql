-- Slice 3 (slice 3 plan, section 3; appendix A4, E2): a ticket's claims.
-- A claim is held by one session of one actor, through one connection
-- (none for a person's claim, taken on the web), acting in one role, and
-- renewed by heartbeat until its lease runs out at expires_at. state is
-- active, released, expired, revoked, taken_over or broken; a claim ends
-- only on the record, with ended_at, ended_by and end_reason. progress_note,
-- work and quiet_until are the newest progress a renewal reported;
-- run_started_at and run_active_at are A4's run and its idle clocks. human,
-- forced (taken while the holder was still renewing) and resumed (taken
-- over by the same actor's next session) mark how it was taken; replaces
-- names the claim a takeover ended. I5: at most one active claim per
-- ticket, by the lock and by the unique index migration 11003 creates,
-- each alone sufficient.
-- No claim is invented on upgrade (ruling 8). No data, no event (I1).

-- +goose Up
CREATE TABLE claim (
    id               TEXT    NOT NULL PRIMARY KEY,
    workspace_id     BIGINT  NOT NULL,
    ticket_id        TEXT    NOT NULL,
    session_id       TEXT    NOT NULL,
    actor_id         TEXT    NOT NULL,
    connection_id    TEXT,
    acting_role      TEXT    NOT NULL,
    human            BOOLEAN NOT NULL DEFAULT FALSE,
    forced           BOOLEAN NOT NULL DEFAULT FALSE,
    resumed          BOOLEAN NOT NULL DEFAULT FALSE,
    state            TEXT    NOT NULL,
    ttl_s            BIGINT  NOT NULL,
    taken_at         BIGINT  NOT NULL,
    renewed_at       BIGINT  NOT NULL,
    expires_at       BIGINT  NOT NULL,
    progress_at      BIGINT,
    progress_note    TEXT,
    work             TEXT,
    quiet_until      BIGINT,
    run_started_at   BIGINT,
    run_active_at    BIGINT,
    ended_at         BIGINT,
    ended_by         TEXT,
    end_reason       TEXT,
    replaces         TEXT,
    version          BIGINT  NOT NULL DEFAULT 1,
    created_at       BIGINT  NOT NULL,
    created_by       TEXT    NOT NULL,
    updated_at       BIGINT  NOT NULL,
    updated_by       TEXT    NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id)
);
CREATE INDEX claim_session_state ON claim (workspace_id, session_id, state);
CREATE INDEX claim_state_expiry ON claim (state, expires_at);
CREATE INDEX claim_ticket ON claim (workspace_id, ticket_id, taken_at);

-- +goose Down
DROP TABLE claim;
