-- Automatic assignment (BAT-225): a ticket filed with assign auto keeps
-- the board's pick and why, so its view can say who decided and why. One
-- row per ticket, keyed as ticket_assignee is, written in ticket.create's
-- command; the ticket's version covers it, as it covers ticket_assignee.
-- to_actor_id is the pick, absent
-- with no fit; best_actor_id the agent that led when there was none;
-- reason and detail say why (assignee.suggest's codes); ticket_ids the
-- similar tickets it worked on, at most 3 ids as a JSON array; n how many.
-- A change of the assignees sets cleared_at and cleared_by. asked_entry_id
-- is the question asking the workspace's assign.unsure_to role to assign
-- it, when the board was not sure.

-- +goose Up
CREATE TABLE ticket_auto_assign (
    workspace_id   BIGINT NOT NULL,
    ticket_id      TEXT   NOT NULL,
    to_actor_id    TEXT,
    best_actor_id  TEXT,
    reason         TEXT   NOT NULL,
    detail         TEXT,
    ticket_ids     TEXT   NOT NULL DEFAULT '[]',
    n              BIGINT NOT NULL DEFAULT 0,
    picked_at      BIGINT NOT NULL,
    cleared_at     BIGINT,
    cleared_by     TEXT,
    asked_entry_id TEXT,
    PRIMARY KEY (workspace_id, ticket_id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id)
);
CREATE INDEX ticket_auto_assign_to ON ticket_auto_assign (workspace_id, to_actor_id);

-- +goose Down
DROP TABLE ticket_auto_assign;
