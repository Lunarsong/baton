-- Slice 2a (slice 2a plan, section 3; appendix E2, E3, E6): the living
-- summary and the typed entries. Times are UTC milliseconds; JSON columns
-- hold canonical JSON as TEXT; optional values are NULL. Foreign keys
-- include workspace_id, so a row never references another workspace's
-- (I18).

-- +goose Up

-- One summary per ticket, keyed by it; its version covers every field
-- (E3). edited_at and edited_by name its last edit: NULL until the first.
-- status_evidence is a JSON list of evidence references ({"url", "url_kind"}
-- or {"entry"}), at most 10.
CREATE TABLE summary (
    workspace_id      BIGINT NOT NULL,
    ticket_id         TEXT   NOT NULL,
    goal              TEXT   NOT NULL DEFAULT '',
    status            TEXT   NOT NULL DEFAULT '',
    status_confidence TEXT,
    status_evidence   TEXT   NOT NULL DEFAULT '[]',
    next_step         TEXT   NOT NULL DEFAULT '',
    notes             TEXT   NOT NULL DEFAULT '',
    edited_at         BIGINT,
    edited_by         TEXT,
    version           BIGINT NOT NULL DEFAULT 1,
    created_at        BIGINT NOT NULL,
    created_by        TEXT   NOT NULL,
    updated_at        BIGINT NOT NULL,
    updated_by        TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, ticket_id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id)
);

-- Entries: body and fields never change (I13, E7); only the state moves,
-- raising the version (E3). fields holds a type's own fields (a hand-off's
-- stopped_at, next and work; a finding's severity and at). evidence is a
-- JSON list of evidence references. created_seq is the entry.appended
-- event. The author's id, kind, session and connection are copied as at
-- write time (I4). decision_answer_id, template_version_id and
-- imported_from are reserved for slices 2b, 4 and 5.
CREATE TABLE entry (
    id                   TEXT   NOT NULL PRIMARY KEY,
    workspace_id         BIGINT NOT NULL,
    ticket_id            TEXT   NOT NULL,
    type                 TEXT   NOT NULL,
    body                 TEXT   NOT NULL DEFAULT '',
    fields               TEXT   NOT NULL DEFAULT '{}',
    confidence           TEXT,
    evidence             TEXT   NOT NULL DEFAULT '[]',
    evidence_key         TEXT,
    addressee            TEXT,
    target_entry_id      TEXT,
    state                TEXT   NOT NULL,
    resolution           TEXT,
    reason               TEXT,
    superseded_by        TEXT,
    finding_no           BIGINT,
    created_seq          BIGINT NOT NULL,
    author_id            TEXT   NOT NULL,
    author_kind          TEXT   NOT NULL,
    author_session_id    TEXT   NOT NULL DEFAULT '',
    author_connection_id TEXT   NOT NULL DEFAULT '',
    closed_at            BIGINT,
    closed_by            TEXT,
    decision_answer_id   TEXT,
    template_version_id  TEXT,
    imported_from        TEXT,
    version              BIGINT NOT NULL DEFAULT 1,
    created_at           BIGINT NOT NULL,
    created_by           TEXT   NOT NULL,
    updated_at           BIGINT NOT NULL,
    updated_by           TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id),
    FOREIGN KEY (workspace_id, target_entry_id) REFERENCES entry (workspace_id, id),
    FOREIGN KEY (workspace_id, superseded_by) REFERENCES entry (workspace_id, id)
);
CREATE INDEX entry_ticket_seq ON entry (workspace_id, ticket_id, created_seq);
CREATE INDEX entry_ticket_type_state ON entry (workspace_id, ticket_id, type, state);
CREATE INDEX entry_target ON entry (workspace_id, target_entry_id);
-- At most one current evidence entry per key and ticket (E6).
CREATE UNIQUE INDEX entry_evidence_current ON entry (workspace_id, ticket_id, evidence_key)
    WHERE type = 'evidence' AND state = 'current';
-- A finding's number (F1, F2, …) is unique in its ticket.
CREATE UNIQUE INDEX entry_finding_no ON entry (workspace_id, ticket_id, finding_no)
    WHERE finding_no IS NOT NULL;

-- +goose Down
DROP TABLE entry;
DROP TABLE summary;
