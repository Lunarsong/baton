-- Two reads that every agent's needs.get makes (BAT-293), each from the
-- rows it is for. entry_ticket_author: when an author last wrote on a
-- ticket, by the clock, asked of each ticket on which someone answered the
-- caller's question and of each whose claim the caller lost; without it
-- both read the ticket's every entry. An entry's author and time never
-- change, so a write pays for it once. claim_parked: the claims an agent
-- parked, which the notices of every reply to an agent look for; it holds
-- those alone, so every other claim costs it a comparison and no page.
-- No data, no event (I1).

-- +goose Up
CREATE INDEX entry_ticket_author ON entry (workspace_id, ticket_id, author_id, created_at);
CREATE INDEX claim_parked ON claim (actor_id, workspace_id) WHERE end_reason = 'parked';

-- +goose Down
DROP INDEX claim_parked;
DROP INDEX entry_ticket_author;
