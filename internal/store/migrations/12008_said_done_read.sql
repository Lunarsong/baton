-- Not done on a said-done Check row (BAT-251): a person's dismissals of
-- the done_unmoved rows of the agents they are responsible for, a touch
-- table written outside execute by said_done.dismiss, unversioned and
-- without events (I1's bookkeeping), as finished_read is. A row is the
-- agent's note or hand-off that said the work is done, by workspace and
-- sequence number; dismissing it changes nothing on its ticket, and a
-- later note saying it is done makes a row again.

-- +goose Up
CREATE TABLE said_done_read (
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    workspace_id BIGINT NOT NULL,
    event_seq    BIGINT NOT NULL,
    read_at      BIGINT NOT NULL,
    PRIMARY KEY (actor_id, workspace_id, event_seq)
);

-- +goose Down
DROP TABLE said_done_read;
