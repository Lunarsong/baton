-- R406 part 2 (BAT-184): a decision may ask several people and roles.
-- addressees is a JSON list of handles, role:<label> or any_human, the
-- first being addressee, which keeps the first so that older readers keep
-- working. A decision from before the list asks its addressee alone: the
-- addressee pattern admits no quote or backslash, so it is quoted as is.

-- +goose Up
ALTER TABLE decision ADD COLUMN addressees TEXT NOT NULL DEFAULT '[]';
UPDATE decision SET addressees = '["' || addressee || '"]';

-- +goose Down
ALTER TABLE decision DROP COLUMN addressees;
