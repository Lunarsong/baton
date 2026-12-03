-- Slice 2c (slice 2c plan, section 3; appendix C1, E2, E3): a ticket's
-- items, the checklist its owner ticks. state is open, done or dropped;
-- owner is a member's handle or role:<label>, NULL for none; done_when says
-- what done means; confidence and evidence (a JSON list, as an entry's) say
-- what shows it done, and an agent's done without evidence is stored
-- assumed (F2). source_decision_id names the decision it comes from, and
-- source_entry_id that decision's entry. position orders the open items.
-- drop_reason says why it was dropped. touched_seq is the event of its last
-- change; created_seq is item.added; closed_seq the event that made it done
-- or dropped, so a reopen restores what its close dropped (F1). Its version
-- covers every column (E3). No data, no event (I1).

-- +goose Up
CREATE TABLE item (
    id                 TEXT   NOT NULL PRIMARY KEY,
    workspace_id       BIGINT NOT NULL,
    ticket_id          TEXT   NOT NULL,
    text               TEXT   NOT NULL,
    state              TEXT   NOT NULL,
    owner              TEXT,
    done_when          TEXT,
    confidence         TEXT,
    evidence           TEXT   NOT NULL DEFAULT '[]',
    source_decision_id TEXT,
    source_entry_id    TEXT,
    position           BIGINT NOT NULL,
    drop_reason        TEXT,
    touched_seq        BIGINT NOT NULL,
    created_seq        BIGINT NOT NULL,
    closed_seq         BIGINT,
    closed_at          BIGINT,
    closed_by          TEXT,
    version            BIGINT NOT NULL DEFAULT 1,
    created_at         BIGINT NOT NULL,
    created_by         TEXT   NOT NULL,
    updated_at         BIGINT NOT NULL,
    updated_by         TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id),
    FOREIGN KEY (workspace_id, source_decision_id) REFERENCES decision (workspace_id, id)
);
CREATE INDEX item_ticket_state ON item (workspace_id, ticket_id, state, position);
CREATE INDEX item_owner_state ON item (workspace_id, owner, state);

-- +goose Down
DROP TABLE item;
