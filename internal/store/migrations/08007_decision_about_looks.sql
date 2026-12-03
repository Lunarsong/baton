-- Slice 2c (slice 2c plan, section 3; R105; ruling 33): the tickets a
-- decision is about, with no wait, whose answer is written on each; and a
-- decision's looks, a JSON list of {url, label, kind} under the decision's
-- version, beside evidence. An option's look sits in options, with its
-- label. Every decision starts with no looks. No data, no event (I1).

-- +goose Up
CREATE TABLE decision_about (
    workspace_id BIGINT NOT NULL,
    decision_id  TEXT   NOT NULL,
    ticket_id    TEXT   NOT NULL,
    PRIMARY KEY (workspace_id, decision_id, ticket_id),
    FOREIGN KEY (workspace_id, decision_id) REFERENCES decision (workspace_id, id),
    FOREIGN KEY (workspace_id, ticket_id) REFERENCES ticket (workspace_id, id)
);
CREATE INDEX decision_about_ticket ON decision_about (workspace_id, ticket_id);
ALTER TABLE decision ADD COLUMN looks TEXT NOT NULL DEFAULT '[]';

-- +goose Down
ALTER TABLE decision DROP COLUMN looks;
DROP TABLE decision_about;
