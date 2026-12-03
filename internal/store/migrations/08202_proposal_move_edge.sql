-- Hotfix batch 12 (R251): a move's proposal keeps the edge it was made
-- along. move_from is the state the ticket.transition proposal's ticket
-- stood in when it was proposed, and move_roles the roles that edge named,
-- as a JSON list; who reads, approves or denies the proposal is judged by
-- them, never by where the ticket is now. Any other proposal has '' and
-- '[]'. Neither is in the proposal's hash. No data, no event.

-- +goose Up
ALTER TABLE proposal ADD COLUMN move_from TEXT NOT NULL DEFAULT '';
ALTER TABLE proposal ADD COLUMN move_roles TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE proposal DROP COLUMN move_roles;
ALTER TABLE proposal DROP COLUMN move_from;
