# Hotfix batch 6: a path a reader needs, marked with its host (BAT-29, BAT-55, BAT-56, R209)

**Summary.** A writer marks a path a reader needs as a path on a host, `[C:\Dev\tools\clean-captures.ps1](host:win-1)`. Inside a mark only the path rules stop checking; every secret rule and the other rules still run. The host is one of the workspace's live connections' host labels; an agent's own is always accepted. A marked home path's account name is stored as the host's home variable. Each marked path is recorded in its entry's event and listed on the Lint page, and a reader sees it in a box under the sentence with its host and Copy. No allow entry covers a secret rule (BAT-55), and a home path's fix no longer offers a repository-relative path it cannot know (BAT-56). For every operator's Baton (R147), kept clear of slice 3's areas.

## Premise

Confirmed at 60ae1ceb.

**The path rules and their fixes.**
- The default rules, in order, are `home-path`, `abs-path`, `file-url`, `user-name`, `email`, then seven secret rules (`internal/lint/rules.go:46-59`, each with `secret: true` from `url-credentials` on).
- The path regexps: `internal/lint/paths.go:41-80`; a home path is `/home/NAME`, `/Users/NAME`, a WSL `/mnt/c/Users/NAME`, `C:\Users\NAME` or `~NAME/` (`homePaths`, `paths.go:107-134`). A path stops at white space, a quote, an angle or square bracket, a pipe, a comma, a semicolon or a colon (`pathRest`, `paths.go:20`), so the link text of `[PATH](host:LABEL)` ends at its `]`.
- `home-path` (`paths.go:137-149`) suggests `fixHome`, or `fixHomeRest`, "Use a repository-relative path (REST), or attach the file.", with the rest after the account name (`homeRest`, `paths.go:155-166`), whatever folder it is in: BAT-56. `abs-path` suggests `fixAbsPath`, `file-url` `fixFileURL`, and `user-name` in a home path `fixUserHome`, "write ~/ or $HOME" even for a Windows home (`people.go:33-38`; the fixes at `rules.go:89-103`). None suggests `%USERPROFILE%`.
- `checkField` (`internal/lint/lint.go:149-230`) runs every rule on the whole field, then a workspace's own rules and allow entries (`ownHits`, `internal/lint/workspace.go:303-334`); nothing knows a span the path rules should skip.

**Markdown links.**
- Server: goldmark reads markdown only to find `attachment:` image references (`internal/mdref/mdref.go:1-14`); a link's destination is not checked or kept anywhere else. The lint reads the raw string.
- Web: `web/src/lib/markdown.ts:109` lets markdown-it make a link only of an http or https address (`linkable`) or an `attachment:` reference, and the sanitiser keeps only an `https?://` href (`markdown.ts:312`). So `[PATH](host:win-1)` is drawn today as its typed text.

**Where an entry's text is linted, and its event.**
- Stage 4 lints every string of every write's input before its handler runs (`internal/core/stages.go:691-704`), and again under the lock when the ruleset moved (`relint`, `stages.go:745-763`). A match refuses with 422 `redaction_lint`, its matches cut to fit 1.5 KB (`lintRefusal`, `stages.go:798-831`; `internal/problem/constructors.go:164-168`).
- An entry's text is `EntryAppendBody.Body`, class text, format markdown (`internal/api/entry.go:234`). Entries are appended, never edited: a correction is a new entry (`internal/entry/module.go:35-38`). `appendApply` stores the body and emits `appendedPayload` (`internal/entry/append.go:427-500`; `internal/entry/payload.go:19-38`), which records the body but nothing about paths. `EntryAppendOut` is the entry and the event's seq (`internal/api/entry.go:245-248`).

**The host label, and a write's connection.**
- Each connection has `host_label` (`internal/store/migrations/00001_instance.sql:41-62`), the workspaces it serves as a JSON list of ids, and `revoked_at`; an admin enters the label (`internal/api/connection.go:23`, pattern `^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`). The enrolment's own query reads a workspace's labels this way (`internal/identity/enrolment.go:418-440`).
- The write's actor carries its connection's host label (`internal/core/types.go:64`), recorded in each event (`internal/core/events.go:50-53`); a person's CLI session's label is reported, a person on the web has none.
- A member reads only their own connections (`internal/auth/testdata/floor.json:14-15`), so the web cannot list the workspace's labels today.

**The allow entry's check.** `lint_allow.add`'s rules, also run when an agent proposes one (`internal/workspace/lint.go:95-112`), refuse only `token-baton` (`allowRuleKnown`, `lint.go:857-861`), and the lint ignores an entry for `token-baton` alone (`internal/lint/workspace.go:318`). `lint_allow.update` cannot change an entry's rule (`lint.go:919-974`); no other code stores one. So an admin may allow `private-key`, `jwt` and the other secret rules: BAT-55.

**The web composer's refusal.** `web/src/pages/ticket/Composer.tsx` shows a refused post through `ProblemNotice`, which lists each match as "FIELD characters S to E: RULE ("MATCH"); FIX" (`web/src/components/ProblemNotice.tsx:78-88`). The draft stays; there is no step.

**The Lint page** (`web/src/pages/AdminLint.tsx`, admins only, `:120`): this workspace's rules, Allowed, Baton's rules, Try a text, and Scan. No list of marked paths.

**`baton`.** `baton call` prints the problem document and exits 5 on `redaction_lint` (`internal/cli/exit.go:85`). `baton lint file` lints locally with Baton's defaults and prints "FILE:LINE:COL: RULE "MATCH". Fix: FIX" (`internal/cli/lintfile.go:80-143`), knowing no host.

**Plan.** `internal/lint` finds marks in a field that takes them (an entry's body), drops the path rules' hits inside a mark whose host is accepted, and offers the marked form and a portable form in the path rules' fixes. Stage 4 gives the lint the workspace's live host labels and the writer's own, and the refusal carries the workspace's labels for the web's step. `entry.append` refuses a mark naming an unknown host, rewrites a marked home path's account name, records each mark in its event and says what it rewrote in its reply. `lint_mark.list` reads the marks from the events, newest first. The allow entry's check refuses every secret rule.

**Verification standard.** Each behaviour has a test that is red without the change; the focused suites run on SQLite and PostgreSQL.

## Part 1: the server

**BAT-55.** Cause: `allowRuleKnown` refused `token-baton` alone. Fix: `lint.IsSecret` names the seven secret rules, and an allow entry for any of them is refused, added or proposed, naming the rule (guard `allow_not_secret`). Test: `TestLintAllowProposal` (`internal/workspace/lint_test.go`); red before the fix, `lint_allow.add` stored a `private-key` entry (201).

**The marks in the lint.** `internal/lint/marks.go` finds `[PATH](host:LABEL)` in a field that takes marks; a path rule's hit inside a mark whose host the rules accept is dropped, and every other rule still runs. A path rule's fix offers the marked form, with an agent's own host label or `LABEL` for a person, and for a home path the variable its account name is stored as and its portable form. A mark naming another host leaves the path refused, its fix naming the host. `StoreMarks` rewrites a marked home path's account name to `%USERPROFILE%` or `$HOME` and lists the path rules each mark passed. Stage 4 marks `entry.append`'s body, reads the workspace's live connections' host labels, accepts an agent's own, and a refusal with a path match in the body lists the hosts (`hosts`). Tests: `TestHostMarks`, `TestMarkFix`, `TestStoreMarks` (`internal/lint/marks_test.go`); red before: a marked home path still met `user-name`, and no mark was recorded with its rules; guards `lint_host_mark` and `lint_mark_rewrite` turn them red.

**BAT-56.** Cause: `fixHomeRest` offered the rest of any home path as repository-relative. Fix: a home path's fix offers the path from its home folder's variable in the host's own form (`portableOf`), and `user-name`'s fix on a Windows home names `%USERPROFILE%`. Tests: `TestHomeFixPortable`, `TestRewrites`; red before: "Use a repository-relative path (Dev\tools\clean-captures.ps1)".

**The mark in `entry.append`.** Cause: the lint let a marked path pass, but the write stored the body as written, recorded nothing and took any host. Fix (`internal/entry/marks.go`):
- `markHostProblem` refuses a body marking a path on a host that is none of the workspace's live connections' and not an agent's own: `422 invalid_reference`, field `body`, the detail naming `host:LABEL` and the fix listing the hosts (guard `entry_mark_host`). A path in such a mark still meets the path rules, its fix naming the agent's own host.
- `storedMarks` stores the body with each marked home path's account name written as its home variable (3b), in the entry's row, its `entry.appended` event (`body`, and `marks`: path as stored, host, `home`, the path rules it passed) and its reply's `marks`, so the writer reads what was rewritten. A path outside a home folder stays as written; a mark whose path meets no path rule is recorded with no rules.
- `lint_mark.list` (`GET /v1/workspaces/{ws}/lint/marks`, viewer, `internal/workspace/lintmarks.go`) lists the entries that mark a path, newest first, each with its entry, ticket, writer (handle, kind, host label), time, event seq and marks; paged by `limit` and a seq cursor, at most 8 KB a page. It reads the `entry.appended` events whose payload records marks, with no migration (ruling 1).
- OpenAPI and `schema.d.ts` regenerated; the API reference's `entry.append`, `lint_mark.list` and `lint_allow.get` rows and its redaction section say the above.

**Live hosts only (ruling 3).** Cause: `HostLabels` read enrolled, unrevoked connections, so an expired connection's label was accepted. Fix: it also needs `expires_at` unset or later than now (guard `mark_host_live`).

**Secrets never pass (ruling 2).** Cause: the lint honoured a stored allow entry for any rule but `token-baton`. Fix: `ownHits` ignores an allow entry for any secret rule (guard `lint_allow_secret`); nothing deletes the stored entry, and `lint_allow.list` and `lint_allow.get` read it with `no_effect`.

**One fix per home path (ruling 4).** Cause: a home path met `home-path` and, on its account name, `user-name`, two matches with two fixes, so two home paths in one body made four. Fix: in a field that takes marks (an entry's body), a `user-name` match inside a `home-path` match is not listed; the one fix covers both (guard `lint_home_one_fix`). A field that takes no marks, such as a ticket's title, still lists both. The owner's case, two home paths in one body, is one refusal naming both paths, nothing omitted.

**Tests and their red runs** (each red with its guard off, `-tags guardtest`, or as stated):

| Test | What it shows | Red run |
|---|---|---|
| `apitest.TestHostMarks` | an agent marks a path on its own host and a person on a workspace host (201); home paths rewritten on Windows, macOS and Linux, in the row, the event and the reply; a path outside the home folder kept; another host refused, naming `body` and the hosts; a JWT inside a mark refused as `jwt` alone; the owner's two home paths, one refusal naming both with `hosts`; `lint_mark.list` newest first over two pages | `entry_mark_host` off: the mark on `host:nas-9` is stored (201) |
| `apitest.TestHostMarkExpired` | an expired connection's label is refused | `mark_host_live` off: stored (201) |
| `lint.TestHomePathOneFix` | two home paths meet `home-path` twice, each fix with its marked and `%USERPROFILE%` forms | `lint_home_one_fix` off: `[home-path user-name home-path user-name]` |
| `lint.TestAllowNeverSecret` | an allow entry for `private-key` covers nothing; one for `abs-path` still does | `lint_allow_secret` off: the private key meets nothing |
| `workspace.TestLintAllowNoEffect` | a `private-key` entry stored earlier stays listed and reads `no_effect`; an `abs-path` entry does not | with `NoEffect` unset in `lintAllowView`: "reads no_effect false, want true" |
| `lint.TestHostMarks`, `lint.TestStoreMarks` (rerun at c9cc2190) | a marked path passes; a marked home path is stored with its variable | `lint_host_mark` off: "[abs-path], want it to pass"; `lint_mark_rewrite` off: stored with `sam` |

All kept. `TestHostMarks` is one end-to-end test of the brief's list (marked path, secret, unknown host, rewrites, kept path, event, list) on one ticket, so its cases share their setup.

**Checks (part 1, at c9cc2190 and the `no_effect` test).** PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, so every engine test ran on SQLite and PostgreSQL; counts are tests and subtests.

| Check | Result |
|---|---|
| `go build ./...`; `go vet ./internal/... ./cmd/...`; `gofmt -l internal cmd tools` | clean; 0 files |
| `go test` of `internal/lint`, `entry`, `core`, `workspace`, `api`, `httpapi`, SQLite alone first | all ok |
| the same, both engines | `lint` 513 passed; `entry` 76; `core` 152; `workspace` 102; `api` 22; `httpapi` 67 |
| `go test ./internal/apitest`, both engines | 85 passed, 1 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`, PostgreSQL only) |
| `workspace.TestLintAllowNoEffect`, both engines | 2 passed |
| `scripts/check-api-drift.sh` | no drift |
| `go test ./tools/namescan/` | ok |

## Part 2: the web

**The reader's box (4a).** Cause: the renderer refused a `host:` link, so a mark showed as typed in the sentence. Fix: `lib/markdown.ts` reads `[PATH](host:LABEL)` from its `[`, before a link, with the server's pattern, so the path is kept exactly as typed (a backslash before a dot stays) and a mark in a code span stays code; it becomes `<span data-host>`, allowed through the sanitiser, and `components/Markdown` draws it as a box under the sentence: the path in monospace, "on LABEL" with the host's mark, and Copy, which copies the path as stored (guard `ui_md_host_mark`).

**The line under the entry (2a, ruling 5).** `pages/ticket/HostMarksNote.tsx`, under an entry's text in the ticket's stream: "impl-2 marked 2 paths on win-1 · listed on the Lint page", the last words a link to the Lint page for an admin and words for anyone else (the page is an admin's).

**The composer's step.** `pages/ticket/HostMarkStep.tsx`, under the inline composer, when a refusal lists only path matches in the body (`home-path`, `abs-path`), leaves none out and lists hosts: "Mark them as paths on a host?", each path with "on HOST", a home path's "Stored as %USERPROFILE%\…" with Use this (its portable form written in the draft, a suggestion), the host from the refusal's `hosts` (chosen when there is one), and Mark and post, the one primary, which marks every written-out occurrence and posts. The paths are read once per refusal from the text that was posted, so Use this leaves the rest offered (guard `ui_host_mark_step`). No hosts, another rule's match, or a match left out: no step.

**The Lint page.** Paths on hosts: each entry that marks a path, newest first (`lint_mark.list`, which now names the entry's type), by place ("PA-7 · note", leading to the entry), host, how many paths and who, with Redact…, which takes the entry's text whole; Show more pages on. Allowed shows an entry for a secret rule with "No effect: secrets never pass" (`no_effect`; guard `ui_lint_no_effect`).

**Ruling 7.** The finding's Where hint reads "A file in the repository and its line, or a place in the product."; `lib/entries.ts`'s comment and `decisions.test.ts`'s fixtures no longer say "repository-relative".

**Tests and their red runs.**

| Test | What it shows | Red run |
|---|---|---|
| `lib/hostMarks.test.ts` renderMarkdown host marks | a mark renders as its slot with the path as typed; code spans and other schemes stay as typed; `hostMarks`, `plainText` | `ui_md_host_mark` off: "`[C:\Users\sam.ssh\config](host…`", the backslash lost |
| `lib/hostMarks.test.ts` markOffer, homeForm, markPaths | the offer (paths once, home form, hosts), none for another rule, an omitted match, no hosts or another field; the home forms; marking every written-out path; the portable form | (new functions; kept as unit cover of the step) |
| `lib/hostMarks.test.ts` allowEffect | "No effect: secrets never pass" for `no_effect`; the place of a marked entry | `ui_lint_no_effect` off: null |
| `components/MarkdownHostPaths.test.tsx` | the box: path, "on win-1", Copy copying the stored path; the step: its heading, Stored as, the one host chosen, Mark and post posting the marked draft; Use this leaving the other path offered; no step without hosts | `ui_host_mark_step` off: no step; the Use this case, with the offer read from the edited draft: two garbled paths |
| `e2e/114-host-paths.spec.ts` (3 cases, desktop and phone) | the reader's boxes, Copy, the line and its link to the Lint page's row; Mark and post storing `[%USERPROFILE%\…](host:win-1)` and `[D:\captures\run-3](host:win-1)`; Use this | red against 93e0c364's web (no box, no step): its before captures show the marks as typed |

All kept.

**Captures.** The lane's `shots/`, with its `INDEX.md`, before (93e0c364's web) and after, Slate light and Graphite dark at 1280 and 390, led by the reader's view (lead reading impl-2's note), then the composer's step, then the Lint page. All 44 are read; INDEX.md names whose view each is, and the capture artifacts (a fixed bar drawn part-way down a scrolled whole page).

**The coordinator's rulings on part 2.**
- `pages/ticket/Stream.tsx` gains one import and one line, the 2a line under an entry's text. It is the ticket's activity list, not slice 3's event stream, and is a merge point with slice 3.
- The composer's dialogs (an answer, a correction, Ask…) show a refusal of paths alone; the step is the inline composer's, where people post (a follow-up).
- The refusal stays above the composer, where every refusal shows, so this one reads as the others do; the step sits below the composer, as in the B mock-up.
- "Redact all of a host's paths" is a follow-up: R209 does not name it.
- The Lint page's Who reads "impl-2 · now": the app shows relative times.
- A finding's `at` is still described as "repository-relative", which is true of a finding.

## Part 3: the phone's Lint list, the command line and the README

**The phone's Lint list.** Cause: on a phone the Lint page stacks a table's row as a card and hides the header, so Paths on hosts read "win-1", "2", "impl-2 · now" with nothing saying what "2" is (the after phone captures). Fix: its Host, Paths and Who cells carry their column's name, which a phone shows before each value, as the shared table does. The page's other tables keep their bare values (a follow-up). Test: `e2e/114`'s reader case reads each cell by its name; red against 7808c992's build (`td[data-label="Host"]` not found, desktop and phone), green at `a878fb01`. The four phone Lint captures are retaken and read.

**`baton call`'s lint refusal.** Verified, not changed. `baton call` prints the answer's body before its error (`internal/cli/call.go:222-232`). A lint refusal's body lists each match with its fix, and an agent's fix offers the path marked on its own connection's host (stage 4's own label; `apitest.TestHostMarks`, a path on another host: its fix names `host:win-1`). `exit.go` maps `redaction_lint` to 5 after 401 and 409 and before the retryable and 422 cases, as `call_test.go`'s `redaction_lint` row pins. `TestCallPrintsTheLintsMarkedForm` shows a refusal's marked form reaching standard output whole, exit 5. It is cover of behaviour this batch did not change, so it has no red run (keep).

**`baton lint file`: not built (stop for the coordinator).** The brief asks the local lint to print the marked form with the session's own host label. `baton lint file` lints a file as an upload of it is linted (`internal/cli/lintfile.go:36-42`). A mark is read in `entry.append`'s body alone (`internal/api/entry.go:226`, the one `HostMarkFields`; ruling 1), and a refusal elsewhere offers none. Two ways, either a choice:
- the local lint stays an upload's lint and offers no mark, as the server does for an upload;
- a mode that lints a file as an entry's text: path rules give way inside a mark on the session's host, and the fix offers `[PATH](host:LABEL)`. The session's label is `creds.Connection.HostLabel` (`internal/cli/session.go:206`).
Offering the mark in the upload's lint would advise what the server then refuses.

**The README.** The lint rules' paragraph says secrets never pass (an allow entry for any of the seven secret rules is refused, naming the rule, and an earlier one reads `no_effect`, "No effect: secrets never pass" on the Lint page) and what `lint_mark.list` lists. The agent walkthrough gains "A path a reader needs":
- how to mark a path, `[PATH](host:LABEL)`, in an entry's body only, `file:` addresses excepted;
- which labels a mark may name: a live connection's, an agent's own always;
- that only the path rules stop inside a mark, so a secret never passes;
- what is rewritten when stored (`C:\Users\sam\…` to `%USERPROFILE%\…`, `/Users/sam/…` or `/home/sam/…` to `$HOME/…`) and what is kept: a path outside the home folder, and a WSL `/mnt/c/Users/sam/…`;
- the reply's `marks`, the fix's marked and portable forms, `baton call`'s exit 5, and the reader's box.

## Follow-ups

- A loopback address with no mark, boxed "on win-1 · a loopback address" from the writer's host label (the 4a and 2a mock-ups), is not built: R209 does not name it (ruling 6). The coordinator files a card.
- The composer's dialog (an answer, a correction, Ask…) shows a refusal of paths without the step; the inline composer has it.
- B's Lint page also redacts every path of one host at once ("Redact all of win-1's…"); Redact… here takes one entry's text.
- `lint_mark.list` scans the workspace's `entry.appended` events whose payload records marks, newest first; a large workspace reads many events for a page. An event index by workspace, type and seq serves it.
- The Lint page's other tables (its rules, Allowed, a scan's hits) show bare values on a phone, with no column names.
- `baton lint file` offers no mark (part 3): the coordinator chooses whether it gains a mode for an entry's text.

## R90 triage

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `hostMarks.test.ts`, its first run | Defect in the new test | `renderMarkdown` ends in a newline | the cases compare the trimmed HTML | 12 passed |
| `ui-guardcases.txt`'s three new cases, the first guard check | Defect in the new cases | a case's name is matched whole, so "(ui_md_host_mark; R209)" matched no test | the names alone | 153 cases as expected |
| `e2e/114`, first run: the step's paths | Defect in the new test | its `code` locator also matched "Stored as"'s code | the path's own test id | — |
| `e2e/114`, second run: Use this | Defect in this change | the step read the refusal's offsets against the edited draft, offering garbled paths | the offer is read once per refusal, from the posted text; a Vitest case, red without it | 114 whole: 10 passed |
| `e2e/114`, second run: the stored body | Defect in the new test | `entry.list` rows carry no body | reads `entry.get` | 114 whole: 10 passed |

## Checks (part 2, at 7808c992's tree)

| Check | Result |
|---|---|
| `npm run typecheck` | clean |
| Vitest, `--maxWorkers=2` | 90 files, 816 tests passed |
| `npm run build`; `npm run guard-check` | built, bundle checked; 153 cases as expected |
| Playwright, desktop and phone, `--workers=2`, against a baton built with part 2's web: `114`, `80`, `81`, `28`, `14` | 20 passed, 4 skipped (114's capture cases without `BATON_SCREENS`); captures: 4 passed against each build |
| `apitest.TestHostMarks`, `TestHostMarkExpired` (the entry's type), both engines; `go test` of `api`, `workspace`; `gofmt`, `go vet`; check-api-drift | passed; clean; no drift |

## Checks (the batch's head, `a878fb01`'s code, `2318d595`'s tests and README)

Each run gated by the load check, one group at a time. Counts are passed tests (top-level and subtests, `go test -json`), with none failed.

| Check | Result |
|---|---|
| `go build ./...`, `go vet` of `internal`, `cmd` and `tools`, `gofmt -l` of the batch's Go files | clean |
| `go test` on SQLite: `lint`, `entry`, `core`, `workspace`, `api`, `httpapi`, `cli`; then `apitest` | lint 513, entry 51, core 105, workspace 71, api 20, httpapi 46, cli 196; apitest 55 |
| the same on PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`) | lint 513, entry 76, core 152, workspace 105, api 22, httpapi 67, cli 207; apitest 85 |
| `scripts/check-api-drift.sh`; `go test ./tools/namescan/` | no drift; ok |
| `npm run typecheck`; Vitest, `--maxWorkers=2` | clean; 90 files, 816 tests passed |
| `npm run build`; `npm run guard-check` | built, bundle checked; 153 cases as expected |
| Playwright, desktop and phone, `--workers=2`, against a baton built at the head: `114`, `80`, `81`, `28`, `14` | 20 passed, 4 skipped (114's capture cases without `BATON_SCREENS`); 114 with `BATON_SCREENS`: 10 passed |

## Commits

| Commit | What |
|---|---|
| `095f18d3` | The premise note; no allow entry is added or proposed for a secret rule (BAT-55) |
| `35633d7c` | The lint reads host marks, offers the marked and portable forms; a home path's fix names no repository-relative path (BAT-56) |
| `bbfaf7e9` | gofmt |
| `d4bccb5d` | Stage 4 gives an entry's body the workspace's host labels and the agent's own; a path refusal lists the hosts |
| `ea8432f2` | The record's part 1 so far |
| `c9cc2190` | `entry.append` stores host marks (3b, the event, the reply) and refuses another host; `lint_mark.list`; live hosts only; secrets never pass an allow entry; one fix per home path; OpenAPI and the API reference |
| `93e0c364` | An allow entry for a secret rule reads `no_effect`, tested; the record's part 1 with its red runs and checks |
| `7808c992` | Part 2: the reader's box, the line naming who marked, the composer's step, the Lint page's Paths on hosts and No effect; `lint_mark.list` names the entry's type; ruling 7's strings; Vitest cases, guards and `e2e/114` |
| `c3ff89e7` | The record's part 2, its red runs, triage and checks |
| `a878fb01` | On a phone, the Lint page's Paths on hosts row names its Host, Paths and Who; `e2e/114` reads each cell by its name |
| `2318d595` | The README's lint rules and agent walkthrough (marking a path, what is rewritten, secrets never pass); `TestCallPrintsTheLintsMarkedForm` |
| `6a133f2b` | The record's part 3 and the rulings on part 2 |
| this commit | The checks at the head and the commits |

## Review round 1

**The coordinator's ruling on `baton lint file`.** It stays an upload's lint and offers no mark. Marks are honoured in `entry.append`'s body alone, and an agent gets the marked form from that refusal (`baton call` prints it whole, exit 5).

**The merge.** `phase-2-build` at `550d446a` (hotfix-batch-5b's warning fix, rulings R210 to R212) merged cleanly at `ea4333af`; `scripts/gen-api.sh` changed nothing, and `scripts/check-api-drift.sh` reports no drift.

**Applied in the review.**

| Commit | What | Red run |
|---|---|---|
| `6bfd8051` | `StoreMarks` rewrites every home path in a mark, wherever it stands, earliest first: a leading space, a word, a quote, a second path or `c:/Users/NAME/…` kept the account name in the row, the event, the reply and the Lint page's list, while the lint let the mark pass | `TestStoreMarks`' three new rows, red before |
| `378926f5` | `TestHostMarkExpired` also refuses a revoked connection's label | red with `HostLabels`' `revoked_at` filter dropped |
| `fa1362f3` | a marked path holding markup, a quote or an ampersand renders as its text | red with the host mark's path left unescaped |
| `b1fbc645` | the reader's box keeps its path when its effect runs twice (React's StrictMode, a development build); it drew an empty path | the new StrictMode case, red before |
| `1a9711fd` | the README's marked-path example posts `type`, not `kind`; a WSL path keeps its account name; `C:/Users/…` and every home path in a mark are rewritten | text |
| `f18ee0c5` | while the step shows, the refusal above it reads "2 paths need a host: mark them below, or edit the text.", its matches under Details | `e2e/114`'s new assertions, red against the lane's head build |
| `11a0e149` | the step gives the refusal its count before paint, so the long refusal is never drawn or announced first | (timing; `e2e/114` rerun at the head) |

The retaken captures of the composer's step are in the review's `shots/after/*/*/02-*`.

**Mutants** (each restored, `cmp` identical): `markHits` dropping a secret's hit inside a mark, killed by `lint.TestHostMarks` and `apitest.TestHostMarks`; `StoreMarks` not rewriting, killed by `lint.TestStoreMarks` and `apitest.TestHostMarks`; `HostLabels` counting an expired connection, killed by `apitest.TestHostMarkExpired` on both engines; the box's path unescaped, survived every test until `fa1362f3`.

**Checks at the merge** (`ea4333af`), through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, `-count=1 -p 4`, each group gated by the load check; counts are passed tests and subtests:

| Group | Result |
|---|---|
| `core`, `entry` | 228 passed |
| `workspace`, `httpapi`, `cli`, `api`, `lint` | 917 passed |
| `apitest` | 85 passed, 1 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`) |
| `item`, `ticket`, `decision`, `identity`, `store/...`, `workflow`, `proposal`, `needs`, `digest`, `feed`, `auth`, `link` | 657 passed; `ticket` and `identity` reached `go test`'s 10-minute limit beside 11 other packages under load, and passed alone with `-p 2`: 195 and 384 |
| the other 36 packages | 848 passed, 2 skipped |

3,314 passed, 3 skipped, none failed.

**Checks at the head** (`f18ee0c5`; at `11a0e149`, a rebuilt baton passed `114` again, desktop and phone: 6 passed, 4 skipped):

| Check | Result |
|---|---|
| `go build`, `go vet ./internal/... ./cmd/...`, `gofmt -l` | clean |
| `lint`, `entry`, `apitest`, `tools/namescan`, both engines | 694 passed, 2 skipped |
| `npm run typecheck`; Vitest, `--maxWorkers=2` | clean; 90 files, 818 tests passed |
| `npm run build`; `npm run guard-check` | built, bundle checked; 153 cases as expected |
| Playwright `114`, `80`, `81`, `28`, `14`, desktop and phone, `--workers=2`, against a baton built at the head with its UI | 20 passed, 4 skipped (114's captures without `BATON_SCREENS`); 114 with `BATON_SCREENS`: 10 passed |

**Open, for a fold.**
- A mark may hold any text up to 1,000 characters, not one path: `[see C:\Users\sam\x and D:\y](host:win-1)` passes the path rules for the whole span, and the reader's box shows and copies the sentence.
- The Lint page's Scan and the redaction scan read an entry's body without its marks (`internal/redact/scan.go`'s `fieldsOf`), so a marked path is a scan hit, though the page lists it under Paths on hosts.
- Use this reads as plain text, and "this" does not say what it writes.
- A mark in a code span is a mark to the server (stored, rewritten, listed) and code text to the reader.
- The step's "Stored as" names no form for `C:/Users/NAME/…` or `~NAME/…`, which the server rewrites.
- `D:\Users\NAME\…` is rewritten to `%USERPROFILE%\…`, a folder on another drive.
- `c:/Users/NAME/x` meets `home-path` twice, as itself and as `/Users/NAME/x` inside it: the first fix says the account name is stored as `%USERPROFILE%` but offers `$HOME/x` as the portable form, and the second offers to mark `/Users/NAME/x` alone.

## Review round 1 fold

The coordinator accepted every applied item: `6bfd8051`, `378926f5`, `fa1362f3`, `b1fbc645`, `1a9711fd`, `f18ee0c5` and `11a0e149`.

| Item | Cause | Fix | Test | Red run |
|---|---|---|---|---|
| A mark holds one path (review 4) | `markHits` dropped every path rule's hit inside an accepted mark, whatever else the mark held | a mark lets its path pass only when its text is one path a path rule finds (`home-path`, `abs-path`, `file-url`), alone or inside one pair of quotes (`holdsOnePath`); a path in a mark holding more is refused with "Mark the path alone: [PATH](host:LABEL)." on the mark's host (guard `lint_mark_alone`). A mark whose text meets no path rule, such as `[scripts/clean.ps1](host:win-1)`, is untouched. The web step marks each path alone (`markPaths`, its Vitest case unchanged and green) | `lint.TestHostMarks/a_mark_holds_one_path_alone` | `lint_mark_alone` off: the four mixed marks meet nothing |
| The stored-text scan reads marks (review 5) | `scanRows` and `scanEvents` linted an entry's body as plain text, with no host accepted | an entry's body is linted with `Marks`, its code ranges and the hosts its `entry.appended` event records (`markedHosts`), so a host since revoked or expired stays accepted for that entry; in the event, each `marks[N].path` passes the path rules (guard `scan_marks`) | `redact.TestScanReadsMarks`, both engines: rows and events, the entry's one hit is the later rule's `body:code-name`, after its host's connection is revoked | `scan_marks` off: rows `[body:code-name body:abs-path body:abs-path]`; events also `marks[0].path` and `marks[1].path` |
| Write … instead (review 6) | the portable form was a ghost "Use this" that did not say what it wrote | a secondary button, "Write %USERPROFILE%\Dev\tools\clean-captures.ps1 instead", the path cut with an ellipsis when long, on its own line under 700px | `MarkdownHostPaths.test.tsx` "Write … instead"; `e2e/114` finds the button by that name | Vitest against the old step: no such button |
| Overlapping home paths (review 7) | `homePaths` returned the Unix match `/Users/NAME/x` inside the Windows `c:/Users/NAME/x` | it sorts its matches and drops one overlapping an earlier one (guard `lint_home_overlap`); `c:/Users/sam/x.ps1` is one `home-path` whose fix offers `%USERPROFILE%/x.ps1` | `lint.TestHomePathOverlap` | `lint_home_overlap` off: `[home-path home-path]` |
| A mark in code (nit) | `lint.Marks` was a regular expression, so a mark in a code span or block was stored, rewritten, host-checked and let past the path rules while the web drew it as code | `mdref.Code` (goldmark set as the web's markdown-it) returns the code spans' and code blocks' ranges; `lint.Marks` and `StoreMarks` take them and skip a mark starting there (guard `lint_mark_code`), wired in `core`'s stage 4, `entry`'s host check and store, and the scan. The web's `hostMarks` counts the `host_mark` tokens the renderer draws | `lint.TestMarksInCode`; `mdref.TestCode` and the Vitest "reads no mark in a code span or code block" on the same inputs; `apitest.TestHostMarks`' code span (201, nothing recorded) and code block (`abs-path`) | `lint_mark_code` off: both marks read, nothing refused, the home path rewritten; `apitest` with `mdref.Code("")` in `core` and `entry`: the code span's `host:nas-9` refused (422); Vitest on the old `hostMarks`: the code span's mark read |
| Stored as (nit) | `homeForm` read `X:\Users\…`, `/Users/…` and `/home/…` alone | it also reads `C:/Users/…`, `C:\Documents and Settings\…` and `~NAME/…`, the rest as written, as `rewriteHome` stores them; a WSL path still has none | `hostMarks.test.ts` homeForm | Vitest against the old `homeForm`: `c:/Users/sam/x` undefined |

`D:\Users\NAME\…` is still stored as `%USERPROFILE%\…`: the account name is the leak, and the reply's `marks` says what was rewritten.

Found, not folded: a path with a space is not one path to the rules (`C:\Program Files\x` is `C:\Program`), so a mark of it is refused; a file URL in a mark is refused, since `file-url` reads past the mark's `](`; `\[x](host:win-1)` is a mark to the server and escaped text to the web.

**Checks at the head** (`a120f71b`), each gated by the load check:

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/... ./cmd/...`, `gofmt -l internal cmd tools` | clean; 0 files |
| `lint`, `entry`, `redact`, both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`) | 723 passed |
| `workspace`, `core`, both engines | 260 passed |
| `apitest`, `tools/namescan`, both engines | 105 passed, 2 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`, `TestRecordedPages`) |
| `go test -tags guardtest ./internal/lint -run TestGuardCases` | ok |
| `scripts/check-api-drift.sh` | no drift |
| `npm run typecheck`; Vitest, `--maxWorkers=2` | clean; 90 files, 819 tests passed |
| `npm run build`; `npm run guard-check` | built, bundle checked; 153 cases as expected |
| Playwright `114`, `80`, `81`, desktop and phone, `--workers=2`, against a baton built at the head with its UI | 10 passed, 4 skipped (114's captures without `BATON_SCREENS`); 114 with `BATON_SCREENS`: 10 passed |

The composer's step retaken at the head (`hotfix-13-work/fold/shots/after/*/*/02-*`) and read, desktop dark and phone light: the secondary "Write %USERPROFILE%\Dev\tools\clean-captures.ps1 instead" under the Stored as line; on the phone on its own line, cut to "Write %USERPROFILE%\Dev\too… instead".

**Commits.** `4b5b9baf` (overlap), `7f6f3a25` (one path), `8d7d2843` (code, the server), `36f0c613` (the scan), `2db5cea4` (code, the web), `eca5b4ed` (Stored as), `a120f71b` (Write … instead), `57cdb5d7` (the README and the API reference), and this record.

## Review round 1 fold, part 2

Two of round 1's findings, folded.

| Item | Cause | Fix | Test | Red run |
|---|---|---|---|---|
| A path with spaces is one path in a mark | `holdsOnePath` wanted one path rule's match to span the mark's whole text, and the path rules end a match at white space, so `[C:\Program Files\tool\run.exe](host:win-1)` was refused with "Mark the path alone: [C:\Program](host:win-1)." | a mark holds one path when its text, without matching quotes, is at most 400 characters (`maxMarkChars`) on one line (the mark's pattern reads no line break), starts with a path rule's match at its first character, and holds no other path rule's match starting after that one. Every secret rule still runs in it, and its home path is still stored from its variable (3b). A second path start after a space, a mark across a line, or one over 400 characters is refused as before | `lint.TestHostMarks/a_mark_holds_one_path_alone`: `[C:\Program Files\tool\run.exe]`, `["C:\Program Files (x86)\tool\run.exe"]`, `[C:\Users\sam\My Documents\x.txt]` and `[/Users/sam/My Files/a b.log]` pass; `[C:\x then run D:\y]`, `[C:\Program Files\x ~sam/y]`, 401 characters and a line break are refused. `apitest.TestHostMarks`: `[C:\Users\sam\My Documents\x.txt](host:win-1)` is 201, stored as `[%USERPROFILE%\My Documents\x.txt](host:win-1)`. Vitest `markPaths` "marks a path with spaces whole": the step's marked form is that one path, `hostMarks` reads it so, and its Stored as is `%USERPROFILE%\My Documents\x.txt` | at `da780fb9`'s code: the four spaced paths and `[D:\captures\run-3 now]` refused, the 401-character mark passed (`fold2/logs/red-lint.txt`); `apitest` 422, `home-path` `C:\Users\sam\My` (`fold2/logs/red-apitest.txt`). The Vitest case passes without a change: the web needed none |
| An escaped mark is not a mark | `lint.Marks` read `\[C:\x](host:win-1)` as a mark, which the web's renderer draws as the text typed (markdown-it's escape rule runs before `host_mark`) | `Marks` skips a mark whose `[` follows an odd run of backslashes, as it skips one in code (guard `lint_mark_escaped`); `\\[C:\x](host:win-1)`, its backslash escaped, is a mark on both sides | `lint.TestMarksEscaped`: `Marks`, `Check` (the escaped marks' paths meet `home-path` and `abs-path`) and `StoreMarks` (stored as written); Vitest "reads a mark whose [ is escaped as text" on the same input, and its render | `lint_mark_escaped` off: all three marks read, nothing refused, the home path rewritten (`fold2/logs/red-mark-escaped.txt`). The Vitest case passes without a change: the web already read it so |

`[D:\captures\run-3 now](host:win-1)`, refused in round 1, now passes: nothing tells " now" from " Files", so the mark is the path `D:\captures\run-3 now`.

Found, not folded: the step's offer comes from the refusal's match, which ends at the first space, so a written-out `C:\Program Files\tool\run.exe` is offered as `C:\Program` and marked `[C:\Program](host:win-1) Files\tool\run.exe`, which passes. The step's `unmarked` reads marks by the pattern, not as the renderer does, so a path in an escaped mark or in a mark in code is refused with no step; the refusal's fix still gives the marked form.

**Checks at the head** (`88222374`'s code), each gated by the load check:

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./internal/... ./cmd/...`, `gofmt -l internal cmd tools` | clean; 0 files |
| `lint`, `entry`, `redact`, both engines through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`) | 724 passed |
| `core`, `apitest`, both engines | 237 passed, 1 skipped (`TestRuntimeRoleCannotEditEvents/sqlite`) |
| `tools/namescan`, through `scripts/with-postgres.sh` | 20 passed, 1 skipped (`TestRecordedPages`) |
| `go test -tags guardtest ./internal/lint -run TestGuardCases` | ok |
| `npm run typecheck`; Vitest, `--maxWorkers=2` | clean; 90 files, 821 tests passed |
| `npm run build`; `npm run guard-check` | built, bundle checked; 153 cases as expected |
| Playwright `114`, desktop and phone, `--workers=2`, against a baton built at the head with its UI | 6 passed, 4 skipped (the captures, without `BATON_SCREENS`) |

**Commits.** `04c8183c` (a path with spaces), `88222374` (an escaped mark), `33ddf4c6` (the README), and this record.
