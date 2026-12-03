-- Slice 2b (slice 2b plan, section 3; appendix E2, E3, E6): decision
-- requests and their insert-only answers. Times are UTC milliseconds; JSON
-- columns hold canonical JSON as TEXT; booleans are 0 or 1; optional values
-- are NULL. Foreign keys include workspace_id, so a row never references
-- another workspace's (I18). What a decision blocks is not stored here: it
-- is its open decision waits (06001).

-- +goose Up

-- A workspace numbers its decisions as it numbers its tickets: PA-D1,
-- PA-D2, ...
ALTER TABLE workspace ADD COLUMN next_decision_no BIGINT NOT NULL DEFAULT 1;

-- A decision request. Its version covers the question, context, options,
-- recommendation, default, addressee, kind, state, ratification and the
-- supersession and reclassification markers (E3); taken_by, taken_until
-- and search_text are outside it. options is a JSON list of {key, label,
-- explanation, trade_off}; recommendation is {option, reason}; the default
-- is default_option, deadline and on_deadline, with on_deadline_sent the
-- action sent when apply_default was stored as escalate. addressee is a
-- member's handle (handles never change), role:<label> or any_human;
-- delegated_to and ratified_by a handle or role:<label>. ratification is
-- pending, ratified, overridden or stood, and ratification_due when a
-- non-blocking one stands. The raiser's
-- identity is copied as at the raise (I4); created_seq is decision.raised
-- (or decision.recorded). search_text is a case-folded text the search
-- reads (ruling 10).
CREATE TABLE decision (
    id                    TEXT   NOT NULL PRIMARY KEY,
    workspace_id          BIGINT NOT NULL REFERENCES workspace (id),
    number                BIGINT NOT NULL,
    kind                  TEXT   NOT NULL,
    question              TEXT   NOT NULL,
    context               TEXT   NOT NULL DEFAULT '',
    options               TEXT   NOT NULL DEFAULT '[]',
    recommendation        TEXT,
    default_option        TEXT,
    deadline              BIGINT,
    on_deadline           TEXT,
    on_deadline_sent      TEXT,
    addressee             TEXT   NOT NULL,
    urgency               TEXT   NOT NULL DEFAULT 'normal',
    evidence              TEXT   NOT NULL DEFAULT '[]',
    requires_ratification BIGINT NOT NULL DEFAULT 0,
    state                 TEXT   NOT NULL,
    ratification          TEXT,
    ratified_by           TEXT,
    ratification_due      BIGINT,
    effective_answer_id   TEXT,
    supersedes_id         TEXT,
    supersedes_version    BIGINT,
    superseded_by_id      TEXT,
    reclassified_to_id    TEXT,
    unrelated_to          TEXT   NOT NULL DEFAULT '[]',
    delegated_to          TEXT,
    escalated_at          BIGINT,
    source                TEXT,
    raised_by             TEXT   NOT NULL,
    raised_by_kind        TEXT   NOT NULL,
    raised_credential     TEXT   NOT NULL DEFAULT '',
    raised_session_id     TEXT   NOT NULL DEFAULT '',
    raised_connection_id  TEXT   NOT NULL DEFAULT '',
    created_seq           BIGINT NOT NULL,
    taken_by              TEXT,
    taken_until           BIGINT,
    search_text           TEXT   NOT NULL DEFAULT '',
    version               BIGINT NOT NULL DEFAULT 1,
    created_at            BIGINT NOT NULL,
    created_by            TEXT   NOT NULL,
    updated_at            BIGINT NOT NULL,
    updated_by            TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, supersedes_id) REFERENCES decision (workspace_id, id),
    FOREIGN KEY (workspace_id, superseded_by_id) REFERENCES decision (workspace_id, id),
    FOREIGN KEY (workspace_id, reclassified_to_id) REFERENCES decision (workspace_id, id)
);
CREATE UNIQUE INDEX decision_number ON decision (workspace_id, number);
-- Only one answer supersedes a decision (E6, appendix A6): of two
-- decisions superseding one, only one may be answered or defaulted.
CREATE UNIQUE INDEX decision_supersedes_once ON decision (workspace_id, supersedes_id)
    WHERE state IN ('answered', 'defaulted');
-- The deadline job's candidates: open decisions by deadline.
CREATE INDEX decision_state_deadline ON decision (workspace_id, state, deadline);

-- An answer, insert-only (06003's triggers; I13): its text, comment and
-- reasoning byte for byte; the answerer's full identity as at the answer
-- (I4); the addressee it answered for (ruling R49); whether it is
-- human-backed (given by a human on the web); the config version it was
-- judged under; seq is its event. version and the updated columns follow
-- the table conventions, and never change.
CREATE TABLE decision_answer (
    id                    TEXT   NOT NULL PRIMARY KEY,
    workspace_id          BIGINT NOT NULL,
    decision_id           TEXT   NOT NULL,
    seq                   BIGINT NOT NULL,
    kind                  TEXT   NOT NULL,
    option_key            TEXT,
    text                  TEXT,
    comment               TEXT,
    reasoning             TEXT,
    evidence              TEXT   NOT NULL DEFAULT '[]',
    delegate_to           TEXT,
    overrides_answer_id   TEXT,
    requests_ratification BIGINT NOT NULL DEFAULT 0,
    human_backed          BIGINT NOT NULL DEFAULT 0,
    config_version        BIGINT NOT NULL,
    addressee             TEXT,
    source                TEXT,
    answered_by           TEXT   NOT NULL,
    answered_by_kind      TEXT   NOT NULL,
    credential            TEXT   NOT NULL,
    credential_id         TEXT   NOT NULL DEFAULT '',
    session_id            TEXT   NOT NULL DEFAULT '',
    connection_id         TEXT   NOT NULL DEFAULT '',
    host_label            TEXT   NOT NULL DEFAULT '',
    acting_role           TEXT   NOT NULL DEFAULT '',
    client                TEXT   NOT NULL DEFAULT '',
    client_hint           TEXT,
    batch                 TEXT,
    at                    BIGINT NOT NULL,
    version               BIGINT NOT NULL DEFAULT 1,
    created_at            BIGINT NOT NULL,
    created_by            TEXT   NOT NULL,
    updated_at            BIGINT NOT NULL,
    updated_by            TEXT   NOT NULL,
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, decision_id) REFERENCES decision (workspace_id, id),
    FOREIGN KEY (workspace_id, overrides_answer_id) REFERENCES decision_answer (workspace_id, id)
);
CREATE INDEX decision_answer_decision ON decision_answer (workspace_id, decision_id, seq);

-- +goose Down
DROP TABLE decision_answer;
DROP TABLE decision;
ALTER TABLE workspace DROP COLUMN next_decision_no;
