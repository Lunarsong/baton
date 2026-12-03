-- Slice 2c (slice 2c plan, sections 2 and 3; ruling 20): whom an event is
-- addressed to, written by core in the command that records the event. A
-- party is actor:<id>, role:<label> or any_human. The rows sit outside the
-- hash chain: a route, not history, which addressed_to=me reads; they only
-- narrow what a party may read, never grant a read. Events recorded before
-- this table have none. No foreign key ties a row to its event: event's
-- own triggers refuse every change to it, TRUNCATE included, and a key
-- would refuse a TRUNCATE before them. No data, no event (I1).

-- +goose Up
CREATE TABLE event_audience (
    workspace_id BIGINT NOT NULL,
    seq          BIGINT NOT NULL,
    party        TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, party, seq)
);

-- +goose Down
DROP TABLE event_audience;
