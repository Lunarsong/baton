-- R297 (BAT-102): each agent-check warning a write kept, ask_as_question
-- on an entry or a summary and pictures_not_in_decision on a decision,
-- by the agent that wrote it. The Lint page counts them per agent over
-- the last 7 days, newest first, through the workspace's time index.
-- Written once with the write, never changed, so it has no version. No
-- data, no event (I1).

-- +goose Up
CREATE TABLE agent_check (
    workspace_id BIGINT NOT NULL,
    actor_id     TEXT   NOT NULL,
    code         TEXT   NOT NULL,
    object       TEXT   NOT NULL,
    object_id    TEXT   NOT NULL,
    ticket_id    TEXT   NOT NULL,
    created_at   BIGINT NOT NULL
);
CREATE INDEX agent_check_time ON agent_check (workspace_id, created_at);

-- +goose Down
DROP TABLE agent_check;
