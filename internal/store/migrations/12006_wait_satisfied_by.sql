-- The waits an event satisfied, by its seq: Done for you finds the waits
-- a coordinator's act closed or satisfied (wait.ClosedOwedBy), which is
-- otherwise a scan of every wait in the workspace. No row is rewritten and
-- no event is written (I1).

-- +goose Up
CREATE INDEX wait_satisfied_by ON wait (workspace_id, satisfied_by_seq);

-- +goose Down
DROP INDEX wait_satisfied_by;
