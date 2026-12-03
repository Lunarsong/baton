# The find step: results

The find step's figures against its [plan](find-step-plan.md) and [appendix](find-step-plan-appendix.md): what it does, the measurements of section 8, appendix C's acceptance, the soak and the demo. Every figure is from both engines unless a row says otherwise; times are p95 unless they say otherwise, and each run's load (the one-minute average) is given where another check shared the machine.

## What the find step does

- **Signals.** A ticket carries `signals`: repository-relative paths, tests, commits and an error's signature with its fingerprint (`baton call --error-file` reads a trace on the agent's host and sends only the signature). A hand-off's `work.paths` and `work.head`, a finding's `at` and a commit link add signal rows.
- **The find check.** Every agent's `ticket.create` is ranked against the workspace's tickets. A strong candidate refuses it with `422 possible_duplicate`, listing at most 5 candidates and `resend_with`: the resend adds a report to the open ticket (`duplicate_of`), files it linked (`relates_to`), or files it as distinct (`not_duplicate_of`, with a `because` for each strong key named). A possible candidate files it with a warning. The check has no setting; people's creates are not checked.
- **Finding.** `ticket.similar` and `baton similar` rank by text, paths, error, tests, commits and labels, or for a ticket, with up to 3 whys a row; `similar.dismiss` stops push suggestions for a pair.
- **Merging and its undo.** `ticket.mark_duplicate` merges a ticket into another: waits between the two are dropped, waits on it retarget and its own move, its open questions close and are listed in the merge note, items, decisions, children, links and signals move or are copied, and the claim ends. A move from `duplicate` to `ready` is the unmerge, which returns what its merge marked and leaves the questions closed. Arcs and design documents are never merged (`merge_kind`); a workflow without `duplicate` refuses with the prepared `config.change` (`duplicate_state_missing`).
- **Fixed by and related tickets.** A hand-off, a pull-request or commit link, or a move into review, done or closed lists open tickets sharing a structural signal (`related_open`). An agent links one `fixed-by`; when the fixer reaches done, the fixed ticket's people see it in *Check*.
- **Counts.** `similar.stats` gives each week's counts by creator kind; `agent_check.counts` adds `duplicates`.
- **Profiles.** A ticket's profile, the terms it ranks on, is rebuilt in every command that writes one of its parts.

## Acceptance (appendix C)

`BATON_FIND_ACCEPT=1 BATON_REQUIRE_PG=1 scripts/with-postgres.sh go test -count=1 -timeout 45m ./internal/similar`, check-all's step 10, run on 2026-11-18 at load 7.0: every test passes on both engines in 118 s. Each figure is the same on both engines.

| | Test | Target | Result |
|---|---|---|---|
| 1 | `TestBurstReports` | Five agents on five connections, one failing test, within 10 s: one ticket and four reports added | One ticket, four `ticket.report_added`; each refusal lists only the burst's ticket. Met |
| 2 | `TestCorpusRecall` | Recall@5 at least 0.9 for pairs sharing a fingerprint or test, 0.6 for text alone; strong-band precision at least 0.9; rankings byte-identical on both engines | Recall@5 25 of 25 structural pairs (1.000), 12 of 15 text pairs (0.800). Strong-band precision 18 of 21 (0.857): **missed**, reported as R90 asks, with the weights unchanged. Rankings identical (`TestSimilarParity`) |
| 3 | `TestFalseRefusals` | At most 5% of non-duplicate filings meet a strong candidate, on the corpus and on the scale fixture | Corpus 2 of 260 (0.8%); scale fixture 87 of 2,000 (4.3%). Met |
| 4 | `TestFixedWithoutKnowing` | The hand-off lists the fixed ticket; `fixed-by`; done raises lead's *Check* row, which the close clears | Met |
| 5 | `TestSimilarStats` | `similar.stats` reproduces the run's counts and its refusals' `agent_check` rows | Met |

The corpus is 300 tickets with 40 duplicate pairs (by fingerprint 18, test 7, text 15), 30 related and 30 neither. The three text pairs missed at 5 are c012 and c242, c020 and c173, and c161 and c196. The three strong pairs that are not duplicates are c042 and c153 (related: one validator, two country rules, different fingerprints), c093 and c144, and c153 and c300; the last two are the corpus's two false refusals. Strong candidates per create: on the corpus, 280 creates meet none and 20 meet one; on the scale fixture, 1,913 none, 51 one, 23 two, 7 three, 3 four, and one each five, six and seven.

## Measurements (plan section 8)

At 10,000 tickets (five scale fixtures), each over 100 calls.

| What | Budget | SQLite | PostgreSQL |
|---|---|---|---|
| `ticket.similar` (p50 / p95 / max) | 50 ms | 12.05 / 18.64 / 26.56 ms | 5.26 / 9.84 / 11.46 ms |
| `ticket.similar` at 2,000 tickets | 50 ms | 2.64 / 3.45 / 4.29 ms | 2.06 / 3.29 / 5.17 ms |
| The create's ranking, outside the lock | 30 ms | 17.94 ms | 7.76 ms |
| The create's re-score inside the lock, a listed ticket written since | 2 ms | 0.91 ms | 1.43 ms |
| The create's re-score inside the lock, nothing since | 2 ms | 10 µs | 40 µs |
| `related_open` inside the lock (p50 / p95 / max) | 5 ms | 0.41 / 1.23 / 1.62 ms | 0.56 / 3.38 / 6.27 ms |
| `related_open`'s ranking, before the lock | | 30.85 ms | 15.73 ms |
| *Check*'s `fixed_by` rows, 5,000 links, 100 due | | 18.81 ms; `needs.get` 36.36 ms | 14.02 ms; `needs.get` 19.76 ms |

The first `ticket.similar` after a start builds the postings: 65 ms on SQLite and 49 ms on PostgreSQL at 10,000 tickets, 5.0 MB. `baton similar rebuild` rebuilds every row in 1.71 s on SQLite and 3.39 s on PostgreSQL at 10,000.

**Re-indexing inside the lock.** `TestReindexLatency` (`BATON_MEASURE=1`) times entry.append, review.submit, a summary edit and the merge at 10,000 tickets, 100 runs each on tickets of their own, against the same test on the tree before every write re-indexed. On SQLite (load 4 to 7) the re-index's own time is 0.15 to 0.20 ms at p95, and 0.87 ms on a ticket with 100 notes; the lock's p95 is within noise of the tree before. On PostgreSQL, measured at a quiet load (3.3 to 3.6), before and after:

| What (PostgreSQL, 10,000 tickets) | Inside the lock to COMMIT, p50 / p95, before | After | The re-index's own p50 / p95 |
|---|---|---|---|
| entry.append, a plain note | 1.39 / 12.87 ms | 1.61 / 5.90 ms | 0.46 / 0.77 ms (the note's evidence, with its re-index) |
| entry.append, 100 notes in a row on one ticket | 0.79 / 4.55 ms | 2.32 / 8.53 ms | 1.12 / 1.90 ms (the same) |
| review.submit | 1.00 / 13.36 ms | 1.31 / 4.54 ms | 0.29 / 0.55 ms |
| A summary edit | 0.56 / 5.44 ms | 1.39 / 4.63 ms | 0.37 / 1.81 ms |
| The merge (ticket.mark_duplicate) | 3.03 / 8.74 ms | 4.62 / 11.09 ms | 0.25 / 2.59 ms, two tickets' profiles (about 1.3 ms each) |

Each profile's re-index is within 2 ms at p95 on both engines, so the re-index stays inside the command (R470), and `similar.Consistent` holds after every command. The 2 ms budget is a profile's: a command that rewrites two tickets' profiles, as the merge does, spends it twice.

## The soak

`tools/soak`, 1,000 rounds per engine, 16 workers, seed 1, passed with no violation and no internal error. Each round three agents race to file one failure by one new fingerprint, test and path: one files and the others are refused listing it; a person unmerges the previous round's merge and merges the race's ticket into an open one; `similar_consistent` holds after each, and in every round's snapshot.

| | SQLite | PostgreSQL |
|---|---|---|
| Races (one filed, the others refused listing it) | 1,000 | 1,000 |
| Merges / unmerges | 998 / 996 | 998 / 995 |
| `use_mark_duplicate`, each predicted | 85 | 81 |
| Commits / duration | 13,138 / 761 s | 13,446 / 909 s |

## The demo

`demo/find.sh` walks appendix E's eight steps on a fresh instance, and check-all runs it on both engines (step 8). The five agents' burst files one ticket and adds four reports; the paraphrase is refused, refused again without `because`, and filed, with an *FYI* quoting the `because`; `ticket.similar` gives the whys "same error fingerprint", a test and a path; the hand-off's `related_open` lists the fixed ticket, and its *Check* row clears with the close; the merge and its undo return the waits and the item and leave the question closed; the merge in a workspace without `duplicate` goes through after the prepared change; and `similar.stats` holds the run's counts: two tickets filed by agents, four reports added, six refusals and one filed as distinct, matching `agent_check`'s six.

## Install

Installed as candidate-50 (2d17fb77) at 2026-11-19 06:19, with hotfix-batch 49b, applying migrations 11800 (find signals) and 11801 (moved-from marks); the migration took its own backup first, and the first start built a profile for every ticket. The full check passed at 21cfbcf7 over candidate-50 runs 2 to 5:
- race tests on both engines (one set-up time-out in internal/core fixed and rerun alone);
- the API suite and fuzz;
- the guard check, 2,374 cases (two time-outs from a 41-minute freeze for another session's window, in ticket and apitest, passed alone: 367 cases);
- Playwright on SQLite (1,402) and PostgreSQL (1,402), the screens (228);
- every demo on both engines, the find demo included;
- the soaks and the find acceptance on both engines;
- the names check.

Before the last runs, three specs were brought to Basic's nine states (R431's duplicate column) and the Similar section stopped re-reading on a move, so five approvals in a row cost 103 requests against a budget of 105. It was rehearsed on a copy of live data (both migrations applied, events unchanged, audit ok, ready) and installed with a stopped backup.
