# Candidate-54

## What it does

- **The coordinator for the unsure cases (BAT-236, BAT-225 step 2, R476, R479):** when an `assign: auto` create is not sure who fits (not_sure, busy, no_agent or no_history), the server appends a question on the new ticket, inside the create, addressed to the workspace's `assign.unsure_to` role (role:coordinator unless an admin sets another or none), asked by the creator and marked `assign_request`. Nothing waits on it (D35 A); any agent whose role may start the ticket can still take it. Setting an assignee, by ticket.update or a claim, withdraws the request with who assigned whom. Nobody is asked, and the record says why (`unasked`), when the setting is none, nobody who can write holds the role, only agents hold it while assignees are a person's choice, or the creator is the only holder who could set the assignee. Disabled members never count as holders.
- **The ticket's line:** "Not sure who fits (best match impl-2, 1 similar ticket) · Waiting for the coordinator to assign it · plan-1"; when the holder has no live session it adds "plan-1 assigns it when it next starts a session", and admins also see when it was last used. Once someone is assigned it reads "Assigned to impl-2 by plan-1", linked to the answer or to the request. The request's question is captioned "asked automatically"; New ticket's preview says when the coordinator will be asked; admins with nobody in the role see how to give an agent the coordinator role.
- **member.list and member.get** mark disabled members.
- **Migration:** 12003 adds asked_to and unasked to ticket_auto_assign.

## Checks

The server lane and the web lane were each built red first with mutants; a fold took the server's rulings; separate server and web reviews applied their small items with their own mutants; a fold took both reviews' items. The full check passed in one run: gofmt and vet, the self-test, race and the API suite on both engines, fuzz, the guard check, API drift, the web build and unit tests, Playwright on SQLite and PostgreSQL, the screens, every demo, both soaks and find acceptance.

## Install

Installed as 2d95e842 at 2026-11-21 15:31 (migration 12003).
