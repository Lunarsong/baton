-- The slice 2b follow-up (follow-up plan, section 3; rulings 5 to 7):
-- proposals of admin operations, which an agent writes and a human
-- approves by sending the operation itself with the body as proposed.
-- Foreign keys include workspace_id, so a row never references another
-- workspace's (I18). Nothing is rewritten and no event is written (I1).

-- +goose Up

-- A workspace numbers its proposals as it numbers its tickets and
-- decisions: PA-P1, PA-P2, ...
ALTER TABLE workspace ADD COLUMN next_proposal_no BIGINT NOT NULL DEFAULT 1;

-- A proposal. operation is the proposed operation's name; params its path
-- parameters as JSON; body its body as canonical JSON, without proposal
-- and idempotency_key; body_hash the SHA-256 of the params and body
-- (core.ProposalHash), hexadecimal, which an approval must match. reason
-- is plain text. state is pending, approved, denied or withdrawn; expiry
-- is derived on read from expires_at (7 days). The proposer's identity is
-- copied as at the proposal (I4); created_seq is proposal.created.
-- decided_by and decided_at say who approved, denied or withdrew it and
-- when, decide_reason why it was denied or withdrawn; result_seq is the
-- approval's event in the operation's stream; collected_at is when the
-- proposer collected an approved connection's enrolment code.
CREATE TABLE proposal (
    id                     TEXT   NOT NULL PRIMARY KEY,
    workspace_id           BIGINT NOT NULL REFERENCES workspace (id),
    number                 BIGINT NOT NULL,
    operation              TEXT   NOT NULL,
    params                 TEXT   NOT NULL DEFAULT '{}',
    body                   TEXT   NOT NULL,
    body_hash              TEXT   NOT NULL,
    reason                 TEXT   NOT NULL,
    state                  TEXT   NOT NULL,
    expires_at             BIGINT NOT NULL,
    proposed_by            TEXT   NOT NULL REFERENCES actor (id),
    proposed_by_kind       TEXT   NOT NULL,
    proposed_credential    TEXT   NOT NULL DEFAULT '',
    proposed_session_id    TEXT   NOT NULL DEFAULT '',
    proposed_connection_id TEXT   NOT NULL DEFAULT '',
    created_seq            BIGINT NOT NULL,
    decided_by             TEXT,
    decided_at             BIGINT,
    decide_reason          TEXT,
    result_seq             BIGINT,
    collected_at           BIGINT,
    version                BIGINT NOT NULL DEFAULT 1,
    created_at             BIGINT NOT NULL,
    created_by             TEXT   NOT NULL,
    updated_at             BIGINT NOT NULL,
    updated_by             TEXT   NOT NULL,
    UNIQUE (workspace_id, id)
);
CREATE UNIQUE INDEX proposal_number ON proposal (workspace_id, number);
CREATE INDEX proposal_state ON proposal (workspace_id, state);

-- +goose Down
DROP INDEX proposal_state;
DROP INDEX proposal_number;
DROP TABLE proposal;
ALTER TABLE workspace DROP COLUMN next_proposal_no;
