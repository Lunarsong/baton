-- Pick-up records (BAT-243, R481): one row per item addressed to an agent
-- (a question to its handle, a ticket assigned to it and not claimed, a
-- decision to it with no deadline, a review that waits on it), keyed by
-- the item and the agent. clock_from is the item's own time (the ask, the
-- assignment, the raise or the move into review); due_at is when the
-- sweep acts: the workspace's pickup time, or the default time when
-- pick-up is off. heard_at is the first time a session of the agent
-- listened after clock_from; it never counts as picked up. picked_up_at,
-- picked_up_how (claim, review or take) and take_until are
-- written only by the agent's own commands; past take_until with no
-- answer the item is due again. person_id is the agent's person, found again at the due time; passed_at
-- is when the item was also sent to that person (pick-up on), told_at
-- when the person was told it was not picked up (pick-up off, or a
-- decision with no deadline). note says what the sweep did to an
-- assigned ticket. state is waiting, taken, passed, told or
-- closed.
--
-- ticket_assignee.assigned_at is when the actor was assigned (0 for an
-- assignment made before it was kept): an assigned record's clock runs
-- from the latest of that, the ticket's entry into its current state and
-- the end of its last claim, so an unrelated edit does not restart it.

-- +goose Up
CREATE TABLE pickup (
    workspace_id   BIGINT NOT NULL,
    id             TEXT   NOT NULL,
    item_kind      TEXT   NOT NULL,
    object_id      TEXT   NOT NULL,
    ticket_id      TEXT   NOT NULL DEFAULT '',
    agent_id       TEXT   NOT NULL,
    person_id      TEXT   NOT NULL DEFAULT '',
    clock_from     BIGINT NOT NULL,
    due_at         BIGINT NOT NULL,
    heard_at       BIGINT NOT NULL DEFAULT 0,
    picked_up_at   BIGINT NOT NULL DEFAULT 0,
    picked_up_how  TEXT   NOT NULL DEFAULT '',
    take_until     BIGINT NOT NULL DEFAULT 0,
    passed_at      BIGINT NOT NULL DEFAULT 0,
    told_at        BIGINT NOT NULL DEFAULT 0,
    note           TEXT   NOT NULL DEFAULT '',
    state          TEXT   NOT NULL,
    version        BIGINT NOT NULL DEFAULT 1,
    created_at     BIGINT NOT NULL,
    created_by     TEXT   NOT NULL,
    updated_at     BIGINT NOT NULL,
    updated_by     TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, id),
    UNIQUE (workspace_id, item_kind, object_id, agent_id)
);
CREATE INDEX pickup_due ON pickup (state, due_at);
CREATE INDEX pickup_person ON pickup (person_id, state);
CREATE INDEX pickup_agent ON pickup (agent_id, state);
-- The sweep's read of the open questions with no record yet, in every
-- workspace, each tick.
CREATE INDEX entry_type_state ON entry (type, state);
ALTER TABLE ticket_assignee ADD COLUMN assigned_at BIGINT NOT NULL DEFAULT 0;
-- started_at is when pick-up began in a workspace: its first sweep there.
-- Only an item that came at or after it gets a record: a question asked,
-- a decision raised, or an assigned ticket whose clock starts then.
CREATE TABLE pickup_start (
    workspace_id BIGINT NOT NULL PRIMARY KEY,
    started_at   BIGINT NOT NULL,
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL
);

-- +goose Down
DROP TABLE pickup_start;
ALTER TABLE ticket_assignee DROP COLUMN assigned_at;
DROP INDEX entry_type_state;
DROP TABLE pickup;
