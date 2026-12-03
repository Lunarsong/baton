-- Which of a project's steps its page folds for a person (BAT-D113):
-- workspace (the default) follows the workspace's fold_steps; finished or
-- all_but_active is their own choice, set by me.update as needs_group is.
-- An id the API validates, with no CHECK, as needs_group has none. Agents
-- carry it unused. The column comes with its default, so no row is
-- rewritten and no event is written (I1).

-- +goose Up
ALTER TABLE actor ADD COLUMN fold_steps TEXT NOT NULL DEFAULT 'workspace';

-- +goose Down
ALTER TABLE actor DROP COLUMN fold_steps;
