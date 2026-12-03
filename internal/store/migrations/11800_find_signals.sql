-- The find step (find-step plan, section 3): a ticket's signals, and the
-- three tables derived from it that the similar package writes in the
-- command, outside the hash, as event_audience is. ticket_profile holds a
-- ticket's field-tagged terms, up to 16 KB, and the sequence that last
-- wrote it; ticket_signal its signal rows, each with the field, entry,
-- link or merged ticket it came from; similar_pair a pair judged distinct
-- (not_duplicate_of's because) or dismissed (similar.dismiss's reason).
-- No data, no event (I1): the indexer builds the derived rows at the first
-- start, under the instance lock.

-- +goose Up
ALTER TABLE ticket ADD COLUMN signals TEXT;

CREATE TABLE ticket_profile (
    workspace_id BIGINT NOT NULL,
    ticket_id    TEXT   NOT NULL,
    terms        TEXT   NOT NULL,
    term_count   BIGINT NOT NULL,
    updated_seq  BIGINT NOT NULL,
    PRIMARY KEY (workspace_id, ticket_id)
);
CREATE INDEX ticket_profile_seq ON ticket_profile (workspace_id, updated_seq);

CREATE TABLE ticket_signal (
    workspace_id BIGINT NOT NULL,
    ticket_id    TEXT   NOT NULL,
    kind         TEXT   NOT NULL,
    value        TEXT   NOT NULL,
    source       TEXT   NOT NULL,
    source_id    TEXT   NOT NULL
);
CREATE INDEX ticket_signal_value ON ticket_signal (workspace_id, kind, value);
CREATE INDEX ticket_signal_ticket ON ticket_signal (workspace_id, ticket_id);

CREATE TABLE similar_pair (
    id           TEXT   NOT NULL PRIMARY KEY,
    workspace_id BIGINT NOT NULL,
    ticket_a_id  TEXT   NOT NULL,
    ticket_b_id  TEXT   NOT NULL,
    judged       TEXT   NOT NULL,
    because      TEXT,
    reason       TEXT,
    actor_id     TEXT   NOT NULL,
    seq          BIGINT NOT NULL
);
CREATE UNIQUE INDEX similar_pair_key ON similar_pair (workspace_id, ticket_a_id, ticket_b_id, judged);

-- +goose Down
DROP TABLE similar_pair;
DROP TABLE ticket_signal;
DROP TABLE ticket_profile;
ALTER TABLE ticket DROP COLUMN signals;
