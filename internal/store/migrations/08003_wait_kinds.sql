-- Slice 2c (slice 2c plan, section 3; appendix A5): waits of every kind,
-- in the columns 06001 made. Go's wait.Kinds lists the seven kinds. A
-- ticket wait's target is the ticket's id, a question wait's the
-- question's entry id, an actor wait's the actor's id, a role wait's the
-- role's label, and an approval wait's its state's name; an external wait
-- holds its condition ({ref, event, status}) as JSON. owed_by is stored for
-- actor and role waits (actor:<id> or role:<label>), and owed_to names an
-- actor by id; every other kind's party is read from its target. No data,
-- no event (I1).

-- +goose Up
-- A ticket waits on a ticket, a question and an approval at most once at a
-- time, as on a decision.
CREATE UNIQUE INDEX wait_target_open ON wait (workspace_id, ticket_id, kind, target)
    WHERE state = 'open' AND kind IN ('ticket', 'question', 'approval');
CREATE INDEX wait_owed_by ON wait (workspace_id, owed_by, state);

-- +goose Down
DROP INDEX wait_owed_by;
DROP INDEX wait_target_open;
