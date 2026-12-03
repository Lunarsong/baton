# Candidate-57

## What it does

- **The Dashboard (BAT-244):** the start page at / is the Dashboard, with three tabs: Waiting on you, Your tickets and Decisions. /decide opens its Decisions tab. ticket.list takes created_by and status filters, which Your tickets uses.
- **The audit leaves out pick-up's events:** pick-up's told, passed and taken events name a ticket without changing it. A ticket's updated_seq now leaves them out, as it already left out a claim's events. A server whose pick-up sweep had told someone about a ticket failed `baton audit verify` on that ticket. It now passes, and no migration is needed.
- **No migration.**

## Checks

- **Building and review:** each part was built red first with mutants and reviewed in a separate session. The hotfix was proved on a copy of a live server's data: its audit failed before the fix and passed after, with the data unchanged.
- **The full check** passed on the Dashboard over runs 1 to 5. Each run started from the step not yet passed.
- **The hotfix** passed in run 6:
  - gofmt and vet;
  - race and the API suite on both engines;
  - fuzz and API drift;
  - every demo, both soaks and find acceptance.
  The web and Playwright steps were not rerun, because the hotfix changes neither.
- **The candidate's own failures, fixed on the way:** two Playwright specs followed the Dashboard. Decide's link moved to its tab, and the Your tickets count's reads after an approval got their own cap.
- **The other reruns:**
  - timing tests under load, which passed alone;
  - one Playwright spec that passed nine times alone;
  - pauses for another session's quiet windows.

## Install

Installed as 46f0c68d at 2026-12-02 09:12 (no migration).
