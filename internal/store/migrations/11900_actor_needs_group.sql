-- The readability step (R464, R469): how a person's Needs me groups its
-- rows, kind (its sections, the default) or project, remembered for the
-- person on every device and set by me.update as the palette is. An id the
-- API validates, with no CHECK, as palette has none, so the set can grow.
-- Agents carry it unused. The column comes with its default, so no row is
-- rewritten and no event is written (I1).

-- +goose Up
ALTER TABLE actor ADD COLUMN needs_group TEXT NOT NULL DEFAULT 'kind';

-- +goose Down
ALTER TABLE actor DROP COLUMN needs_group;
