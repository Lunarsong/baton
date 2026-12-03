-- Slice 2b (slice 2b plan, sections 3 and 4; appendix A5, E2, E6): a
-- ticket's waits, why it cannot move and who owes the next step, in E2's
-- full shape. Slice 2b writes kind decision only; slice 2c adds its kinds
-- (Go's wait.Kinds; no CHECK constrains kind), filling condition, owed_by
-- and owed_to for them, and changes no column. A decision wait stores only
-- its target, the decision's id: who owes it is read from the decision.
-- state is open, satisfied or cancelled; satisfied_by_seq is the event
-- that met its condition, cancel_reason why it was cancelled; closed_at
-- and closed_by say when and by whom it closed; parked_by is who parked
-- the ticket on it; created_seq is wait.added. Its version covers every
-- column (E3).

-- +goose Up
CREATE TABLE wait (
    id               TEXT   NOT NULL PRIMARY KEY,
    workspace_id     BIGINT NOT NULL,
    ticket_id        TEXT   NOT NULL,
    kind             TEXT   NOT NULL,
    target           TEXT   NOT NULL DEFAULT '',
    condition        TEXT,
    reason           TEXT,
    owed_by          TEXT,
    owed_to          TEXT,
    state            TEXT   NOT NULL,
    satisfied_by_seq BIGINT,
    cancel_reason    TEXT,
    due_at           BIGINT,
    closed_at        BIGINT,
    closed_by        TEXT,
    parked_by        TEXT,
    created_seq      BIGINT NOT NULL,
    version          BIGINT NOT NULL DEFAULT 1,
    created_at       BIGINT NOT NULL,
    created_by       TEXT   NOT NULL,
    updated_at       BIGINT NOT NULL,
    updated_by       TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id)
);
CREATE INDEX wait_ticket_state ON wait (workspace_id, ticket_id, state);
CREATE INDEX wait_target_state ON wait (workspace_id, kind, target, state);
-- A ticket waits on a decision at most once at a time.
CREATE UNIQUE INDEX wait_decision_open ON wait (workspace_id, ticket_id, kind, target)
    WHERE state = 'open' AND kind = 'decision';

-- +goose Down
DROP TABLE wait;
