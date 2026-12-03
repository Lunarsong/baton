-- Slice 3 (plan section 4, ruling 5): the move a person in a web session
-- confirmed past review_by_other, by its event's sequence number, so the
-- card says self-reviewed. A later move that passes review_by_other on a
-- READY review clears it. Outside the version, as state_entered_seq is;
-- ticket.transitioned records both, so the replay check derives it. No
-- data, no event (I1).

-- +goose Up
ALTER TABLE ticket ADD COLUMN self_reviewed_seq BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE ticket DROP COLUMN self_reviewed_seq;
