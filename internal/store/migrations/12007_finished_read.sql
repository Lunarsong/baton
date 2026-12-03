-- Finished's Dismiss (BAT-249): a person's read marks on the Dashboard's
-- Finished rows, a touch table written outside execute by
-- finished.dismiss, unversioned and without events (I1's bookkeeping), as
-- read_marker is. A row is the event that satisfied an approval wait by
-- review, by workspace and sequence number; dismissing it changes nothing
-- on its ticket.

-- +goose Up
CREATE TABLE finished_read (
    actor_id     TEXT   NOT NULL REFERENCES actor (id),
    workspace_id BIGINT NOT NULL,
    event_seq    BIGINT NOT NULL,
    read_at      BIGINT NOT NULL,
    PRIMARY KEY (actor_id, workspace_id, event_seq)
);

-- +goose Down
DROP TABLE finished_read;
