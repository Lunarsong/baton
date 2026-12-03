-- Workspace-level tables (plan section 3, appendix E2). Workspace ids are
-- integers assigned under the instance lock from instance.next_workspace_id;
-- every other row carries its workspace_id, and foreign keys include it, so
-- a row never references another workspace's (I18).

-- +goose Up
CREATE TABLE workspace (
    id             BIGINT NOT NULL PRIMARY KEY,
    key            TEXT   NOT NULL,
    name           TEXT   NOT NULL,
    config         TEXT   NOT NULL,
    config_version BIGINT NOT NULL DEFAULT 1,
    next_ticket_no BIGINT NOT NULL DEFAULT 1,
    event_seq      BIGINT NOT NULL DEFAULT 0,
    head_hash      TEXT   NOT NULL DEFAULT '',
    lock_count     BIGINT NOT NULL DEFAULT 0,
    last_now       BIGINT NOT NULL DEFAULT 0,
    version        BIGINT NOT NULL DEFAULT 1,
    created_at     BIGINT NOT NULL,
    created_by     TEXT   NOT NULL,
    updated_at     BIGINT NOT NULL,
    updated_by     TEXT   NOT NULL
);
CREATE UNIQUE INDEX workspace_key ON workspace (key);

CREATE TABLE membership (
    workspace_id BIGINT NOT NULL REFERENCES workspace (id),
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    access       TEXT   NOT NULL,
    role_labels  TEXT   NOT NULL DEFAULT '[]',
    version      BIGINT NOT NULL DEFAULT 1,
    created_at   BIGINT NOT NULL,
    created_by   TEXT   NOT NULL,
    updated_at   BIGINT NOT NULL,
    updated_by   TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, actor_id)
);
CREATE INDEX membership_actor ON membership (actor_id);

-- The ticket's version covers its labels and assignees (appendix E3), which
-- live in side tables so that filters are the same SQL on both engines.
CREATE TABLE ticket (
    id               TEXT   NOT NULL PRIMARY KEY,
    workspace_id     BIGINT NOT NULL REFERENCES workspace (id),
    number           BIGINT NOT NULL,
    type             TEXT   NOT NULL,
    title            TEXT   NOT NULL,
    state            TEXT   NOT NULL,
    priority         TEXT   NOT NULL,
    fields           TEXT   NOT NULL DEFAULT '{}',
    state_entered_at BIGINT NOT NULL,
    updated_seq      BIGINT NOT NULL,
    version          BIGINT NOT NULL DEFAULT 1,
    created_at       BIGINT NOT NULL,
    created_by       TEXT   NOT NULL,
    updated_at       BIGINT NOT NULL,
    updated_by       TEXT   NOT NULL,
    UNIQUE (workspace_id, id)
);
CREATE UNIQUE INDEX ticket_number ON ticket (workspace_id, number);
CREATE INDEX ticket_state ON ticket (workspace_id, state);
CREATE INDEX ticket_updated ON ticket (workspace_id, updated_seq);

CREATE TABLE ticket_label (
    workspace_id BIGINT NOT NULL,
    ticket_id    TEXT   NOT NULL,
    label        TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, ticket_id, label),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id)
);
CREATE INDEX ticket_label_label ON ticket_label (workspace_id, label);

CREATE TABLE ticket_assignee (
    workspace_id BIGINT NOT NULL,
    ticket_id    TEXT   NOT NULL,
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    PRIMARY KEY (workspace_id, ticket_id, actor_id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id)
);
CREATE INDEX ticket_assignee_actor ON ticket_assignee (workspace_id, actor_id);

-- +goose Down
DROP TABLE ticket_assignee;
DROP TABLE ticket_label;
DROP TABLE ticket;
DROP TABLE membership;
DROP TABLE workspace;
