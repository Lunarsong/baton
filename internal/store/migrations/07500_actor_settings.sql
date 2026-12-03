-- The look step (look step plan, section 2.2): a person's palette and
-- their single-key shortcuts switch, stored on the account beside theme.
-- palette is an id the API validates (slate or graphite), with no CHECK,
-- as theme has none; shortcuts is on (1) or off (0), as operator is.
-- Agents carry both unused. Each column comes with its default, so no row
-- is rewritten and no event is written (I1).

-- +goose Up
ALTER TABLE actor ADD COLUMN palette TEXT NOT NULL DEFAULT 'slate';
ALTER TABLE actor ADD COLUMN shortcuts BIGINT NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE actor DROP COLUMN shortcuts;
ALTER TABLE actor DROP COLUMN palette;
