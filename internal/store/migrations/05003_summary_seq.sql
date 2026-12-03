-- Slice 2a (slice 2a plan, sections 4 and 5): two sequence numbers the
-- 2a guards and flags read, columns only and no data rewrite.
--
-- summary.edited_seq is the event of the summary's last edit (ticket.created
-- for a summary sent at creation, else summary.updated); NULL until the
-- first. requires_summary_edit counts an edit since the ticket entered its
-- state as edited_seq > ticket.state_entered_seq (ruling 2), and the summary
-- view names its editor from that event.
--
-- ticket.unsummarised_seq is the event that set unsummarised_since: the
-- first state change, or status, evidence or hand-off entry, after the
-- summary's last edit. The "summary behind" flag names it and its cause
-- (ruling 4); an edit clears both. Outside the ticket's version (E3).

-- +goose Up
ALTER TABLE summary ADD COLUMN edited_seq BIGINT;
ALTER TABLE ticket ADD COLUMN unsummarised_seq BIGINT;

-- +goose Down
ALTER TABLE ticket DROP COLUMN unsummarised_seq;
ALTER TABLE summary DROP COLUMN edited_seq;
