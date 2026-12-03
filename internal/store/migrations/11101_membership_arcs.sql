-- Arcs (arcs plan, section 3; ruling 6; BAT-D40): a person's level of the
-- arcs permission, '' (none), propose or edit. An admin reads as edit
-- whatever is stored. No data, no event (I1).

-- +goose Up
ALTER TABLE membership ADD COLUMN arcs TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE membership DROP COLUMN arcs;
