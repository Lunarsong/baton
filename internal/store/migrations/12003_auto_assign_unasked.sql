-- Automatic assignment's request (BAT-225, step 2): a ticket the board was
-- not sure of asks the workspace's assign.unsure_to role to assign it, by a
-- question whose id is asked_entry_id. asked_to is that role
-- (role:<label>) as it stood at the create, absent when the setting was
-- none; unasked says why no question was asked: none (assign.unsure_to is
-- none), no_holder (no member who can write holds the role), human_only
-- (an admin has made assignees a person's choice and every holder is an
-- agent) or self (the creator is the only holder of the role who could
-- set the assignee: a member who can write, and a person when
-- human_only_fields names assignees). No data, no event.

-- +goose Up
ALTER TABLE ticket_auto_assign ADD COLUMN asked_to TEXT;
ALTER TABLE ticket_auto_assign ADD COLUMN unasked TEXT;

-- +goose Down
ALTER TABLE ticket_auto_assign DROP COLUMN unasked;
ALTER TABLE ticket_auto_assign DROP COLUMN asked_to;
