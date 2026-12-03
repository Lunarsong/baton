-- Slice 2d (slice 2d plan, section 3 and ruling 6; appendix E2): the last
-- sequence number a session's digest and event.read delivered, per
-- workspace, so the next digest starts its window there. A touch table,
-- the fifth bookkeeping write outside execute (R76): unversioned, without
-- events, coalesced in memory and flushed every 30 s and at session end,
-- so a lost flush only widens the window. It is not session_seen, which
-- holds a session's last-seen time. No data, no event.

-- +goose Up
CREATE TABLE session_seq (
    session_id   TEXT   NOT NULL,
    workspace_id BIGINT NOT NULL,
    seq          BIGINT NOT NULL,
    updated_at   BIGINT NOT NULL,
    PRIMARY KEY (session_id, workspace_id)
);

-- +goose Down
DROP TABLE session_seq;
