-- Slice 2c (slice 2c plan, section 3; appendix C3, E2): a person's read
-- markers, a touch table written outside execute, unversioned and without
-- events (I1's bookkeeping). scope is workspace, ticket, fyi, check or
-- notify; object is the ticket for scope ticket, and '' otherwise;
-- workspace_id is 0 for check, which spans every workspace. seq is the
-- sequence number read to, previous_seq where the marker stood before, for
-- show again; check moves to the last acknowledged row's time and id
-- (check_at, check_id), never past a row not shown. No data, no event.

-- +goose Up
CREATE TABLE read_marker (
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    workspace_id BIGINT NOT NULL,
    scope        TEXT   NOT NULL,
    object       TEXT   NOT NULL DEFAULT '',
    seq          BIGINT,
    previous_seq BIGINT,
    check_at     BIGINT,
    check_id     TEXT,
    updated_at   BIGINT NOT NULL,
    PRIMARY KEY (actor_id, workspace_id, scope, object)
);

-- +goose Down
DROP TABLE read_marker;
