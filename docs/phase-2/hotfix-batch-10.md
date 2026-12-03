# Hotfix batch 10: agents' pictures and refusals made easy (BAT-69)

R223, for every operator's server (R147): an agent's connection lacked `attach`, its decisions were linked to no ticket, so their pictures on another ticket were refused, and its notes named pictures by bare id, which the web shows as text. This record holds the premise, each part's cause, fix and tests, the checks, the captures and the commits.

## Premise note

Checked against the code at 1e31eedf. The lines this batch changes:

| What | Today | Where |
|---|---|---|
| A decision's picture on another ticket | Refused (`invalid_reference`, guard `decision_picture_ticket`): before resolving, when the decision blocks and is about no ticket; after, when the picture's ticket is neither blocked nor in `about`; on an amendment, when a kept picture's ticket was dropped. | `internal/decision/pictures.go:131-137`, `:163-176`, `:286-301` |
| Where `about` is fixed | Loaded in each command's Load phase, carried in the event's payload, then written before the pictures are resolved. | raise `internal/decision/raise.go:414`, `:589`, `:597`, `:538`; amend `internal/decision/lifecycle.go:246`, `:443-446`, `:505-509`, `:303`; record `:1146`, `:1302-1305` |
| An acknowledgement's budget | 512 bytes (`api.DecisionAckMax`); no `warnings` on any decision write. | `internal/decision/fit.go:9-66`; `internal/api/decision.go:94`, `:326-335` |
| `scope_missing` | "X needs the attach scope; the token has read, write." The fix names a token; `who_can` is a human admin on the web, its actors the connection's responsible person. A scope added waits for the next session. | `internal/core/stages.go:508-515`; `internal/problem/constructors.go:59-63`; `internal/identity/connection.go:557-563` |
| What a reference is | Only an image whose destination is `attachment:at_…`; a bare `at_…` in text is nothing. Reads list in `refs` only what `attachment_ref` records. | `internal/mdref/mdref.go:1-14`, `:103-145`; `internal/ticket/refs.go:100-124`; `internal/entry/read.go:172-181`, `:292`; `internal/decision/pictures.go:419-441`, `:456-479` |
| The web | A placeholder is made only for an `attachment:` image its read's refs list; any other `at_…` is text. | `web/src/lib/markdown.ts:232-241`; `web/src/components/Markdown.tsx:85-128` |
| `entry.append`'s reply | No `warnings` (batch 7a adds `warnings` with `question_open`, assigned). | `internal/api/entry.go:254-260`; `internal/entry/append.go:542` |
| `baton attach` | Prints "at_… on PA-7: NAME, N bytes, sha256 …, STATE"; `--json` passes the server's body through. | `internal/cli/attach.go:136-148` |
| The agent docs | The README's "A decision with pictures" raises a decision with pictures; no worked example reads it back. There is no agent guide under `docs/`: the README is the agent documentation (hotfix batch 3). | `README.md:326-333` |

**The plan.**
1. A decision's pictures link their ticket: in the Load phase of raise, amend and record, the options' and looks' pictures are looked up; each one's ticket, of the workspace, not blocked and not in `about`, joins `about` before the event, with one `pictures_linked` warning naming the tickets. A picture of another workspace is unknown there and stays refused.
2. `scope_missing` names the connection, its host, that an added permission applies from the next session, who may add it, and for an agent the sentence to give its person, within 1,536 bytes.
3. A bare id: `mdref.Bare` finds `at_…` in text outside an image, a link, an autolink or code (the parity corpus holds the web to it). Writes warn `bare_attachment` with the line to cite it. Reads list a bare id's attachment in `refs` straight from the workspace's attachments, nothing stored, so `attachment_ref` and its check are unchanged; an id the reader cannot read is not listed and stays text. The web draws a listed bare id as the attachment's chip.
4. `baton attach` prints the cite line and adds `cite` to `--json`; `--caption` sets the words.
5. The README's agent walkthrough gets the worked example.

**The verification standard.** Each behaviour ships with a test that fails without it (the run named); go build, vet and gofmt; the touched packages and `internal/app` on SQLite and PostgreSQL; gen-api and check-api-drift; namescan; the web typecheck, the full Vitest, the build and guard-check; the Playwright specs added or touched, desktop and phone; captures in Slate light and Graphite dark at 1280 and 390, each read.

Red runs by mutant use the guards (`BATON_GUARD_OFF=<guard> go test -tags guardtest`, each test's SQLite subtest), since the code is in place; a package with no guard gets a sed mutant, restored and proved with `cmp`.

## Part 1: a decision's pictures link their ticket (R223.3)

**Cause.** A picture had to live on a ticket the decision blocks or is about; an agent whose decision was about no ticket had every picture refused (`pictures.go:131-137`), and one on a second ticket was refused too (`:163-176`).

**Fix.** `linkPictures` (`internal/decision/pictures.go`) runs in the Load of raise, amend and record, after `about` is read: each picture's ticket of the workspace that the decision will neither block nor be about joins `about`, in the pictures' order, while `about` holds fewer than its 20. The event carries that `about`, so the replay stores the same. The reply's `warnings` holds one `pictures_linked` on `fields.about`, naming the tickets. An amendment that drops such a ticket from `about` keeps it while the picture stays, and stores `about` when only the link changed it. A picture of another workspace is unknown to the workspace and stays `422 invalid_reference`; so does a picture whose ticket would take `about` past 20 (the old refusal, guard `decision_picture_ticket`, now only there). Guard `decision_pictures_link` turns the link off, which brings back the refusal. `DecisionRaiseOut`, `DecisionAmendOut` and `DecisionRecordOut` gain `warnings` (gen-api); the README's *Pictures on decisions* and the slice 4 demo, which showed the refusal, now show the link.

**Tests** (`internal/decision/pictures_test.go`, each graded keep):

| Test | What | Red run |
|---|---|---|
| `TestDecisionPicturesLinkTheirTicket` | Raised about nothing, pictures on PA-9 and PA-7: both join about, one warning naming both; blocking PA-7 with a look's picture on PA-9: only PA-9 joins; about both: no warning; an amend dropping PA-9 keeps it; an amend adding a picture on PA-11 adds PA-11 and its event carries it; record on PA-7 with a picture on PA-9: PA-9 joins and gets the decision's entry; the audit passes. | guard `decision_pictures_link` off: `decision.raise: 422 invalid_reference … names a picture, and the decision blocks and is about no ticket` |
| `TestDecisionPicturesAboutFull` | About 20 tickets with a picture on a 21st: refused naming the field; an amend dropping the picture's ticket for a 20th other: refused. | guard `decision_picture_ticket` off: raise 201; guard `decision_picture_amend` off: amend 200 |
| `TestDecisionPictureRefusals` (changed) | Another workspace's picture (also on a decision about no ticket), a PDF and a redacted picture refused; nothing recorded, no decision stored. | kept guard `decision_picture_ref` |

## Part 2: scope_missing names the way out (R223.4)

**Cause.** `scope_missing` said only "X needs the attach scope; the token has read, write." (`internal/core/stages.go:508-515`): not which connection, that a scope added waits for the next session, nor who may add it.

**Fix.** `Engine.scopeMissing` (`internal/core/stages.go`): for a connection's token the detail names the connection's short id and host label (`connection.update`'s words), the members `connection` and `host_label` carry both, the fix reads "Ask lead or dana to add attach to connection 01JB… on Team; a scope added applies from the next session.", and `who_can` lists the humans who are admins of every workspace the connection lists (who may run `connection.update`), its person first, at most `MaxWhoCan`; with none found it names the connection's person, as before. An agent's refusal adds `ask`, the sentence to give its person. A token with no connection keeps the old words. Guard `scope_missing_way_out`.

**Tests** (`internal/identity/scope_missing_test.go`, keep):

| Test | What | Red run |
|---|---|---|
| `TestScopeMissingNamesTheWayOut` | An agent whose connection lacks `decide`, with a 40-character host label and handle and five more admins to name: the connection and host in the members and the detail, "next session" in the fix, `who_can` an admin on the web with lead first, `ask` naming the scope, connection, host and next session; the refusal is 959 bytes, within the 1,536-byte budget. | guard `scope_missing_way_out` off: the 358-byte old refusal fails each check |
| `TestTokenScopeMissing` (core, unchanged) | A connection listing no workspace still names its person. | red on the first build (`who_can.actors []`), which the fallback fixed |

## Part 3, server: bare attachment ids (R223.2)

**Cause.** Only an image whose destination is `attachment:at_…` is a reference (`internal/mdref/mdref.go:103-145`); an id written in prose, as "after.png (at_…)", was stored as text, warned of nothing, and no read listed it, so the web showed text.

**Fix.**
- `mdref.Bare` finds the ids markdown writes bare: in text, never in an image, a link, an autolink, code or raw HTML, and never touching a letter, a digit or an underscore; adjacent text is read as one run, so an id the parser splits at its underscore is still found. `mdref.BarePlain` reads plain text (a decision's option) as it is. The corpus `internal/mdref/testdata/bare.json` holds the cases the web's parity test reads too.
- `ticket.BareWarning`: `entry.append`, `decision.raise`, `.amend` and `.record` reply with one `bare_attachment` warning naming the first field, the ids and the line that cites the first, `![<file name>](attachment:at_…)` (`api.AttachmentCite`, its words escaped to one line). Never a refusal.
- `ticket.BareRefs`: `entry.get`, `entry.list` and `decision.get` (and its card) list in `refs`, after what `attachment_ref` records, each bare id's attachment of the workspace, read straight from `attachment`; nothing is stored, so `attachment_ref` and the audit are unchanged. An id of another workspace, or none, is not listed and stays text.
- Guards `bare_attachment_warning` and `bare_attachment_refs`, cased in `internal/entry` and `internal/decision`.

**Tests** (each keep):

| Test | What | Red run |
|---|---|---|
| `mdref.TestBareParity` | The corpus: each text's bare ids, once each, in order. | sed mutant (`Bare` reads the source as plain text): 11 failures |
| `mdref.TestBarePlain` | Plain text: an id in backticks or after a link's words is bare there. | merge candidate with `TestBareParity`; kept for the plain path |
| `mdref.TestCiteIsOneReference` | `AttachmentCite` for eight awkward captions is exactly one reference and names no id bare. | the same mutant |
| `entry.TestBareAttachmentIDs` | A note naming three ids bare: one warning on `body` naming all three and citing the first by its file's name; no `attachment_ref`; entry.get and entry.list list the two of the workspace, never PB's; code, a link and an image warn nothing; the audit passes. | guard `bare_attachment_warning` off: `warnings []`; guard `bare_attachment_refs` off: `entry.get refs []` |
| `decision.TestDecisionBareAttachmentIDs` | raise (context and option), amend (trade-off) and record (context) each warn once on the first field; decision.get lists the workspace's two ids, never PB's; a cited picture and an id in code warn nothing. | guard `bare_attachment_warning` off: `raise: warnings []`; guard `bare_attachment_refs` off: `decision.get refs []` |

## Part 3, web: a bare id is its chip (R223.2)

**Cause.** The renderer made a placeholder only for an `attachment:` image its read's refs list (`web/src/lib/markdown.ts:232-241`); any other `at_…` was text.

**Fix.** `lib/markdown.ts`: `bareOf` and `bareIn` read bare ids as `mdref.Bare` does (adjacent text as one run, outside links; an image, code and a marked path are tokens of their own). A core rule after linkify turns each bare id the read's refs list into `<span data-bare="at_…">` (allowed by the sanitiser); an id the refs do not list stays text. `components/Markdown.tsx`: `bareSlots` turns each into a slot that `AttachmentRef` fills through a portal: a picture's small thumbnail, its name opening the viewer, and its size, or a file's mark, name (a download) and size; `drawPictures` never redraws inside a slot. `AttachmentRef` drops its kind label when given none. Guard `ui_md_bare_chip`.

**Tests** (each keep):

| Test | What | Red run |
|---|---|---|
| `MarkdownBare.test.tsx` *bareOf parity* | The 25 cases of `internal/mdref/testdata/bare.json` through markdown-it, the corpus the server's `TestBareParity` reads. | written with the reader; no mutant (the server's mutant covers the corpus) |
| `MarkdownBare.test.tsx` *renderMarkdown bare ids* | Two listed ids marked in place; an unlisted one, a code span and a link's address left as they are. | `BATON_GUARD_OFF=ui_md_bare_chip`: `expected [] to deeply equal [ …(2) ]` |
| `MarkdownBare.test.tsx` *Markdown bare chips* | A picture's chip with its thumbnail path and viewer button, a file's with its download link, an unlisted id as text. | the same guard: failed |
| `e2e/116-bare-attachments.spec.ts` | An agent's note naming two pictures and a log bare: the reply's `bare_attachment` cites the picture; three chips, names shown, the viewer opens and Esc closes; an id of no file stays text. A decision about no ticket with each option's picture on PA-7: warnings `pictures_linked`, `bare_attachment`; about is PA-7; the card shows both pictures and the context's chip. | a guardtest binary with `BATON_GUARD_OFF=bare_attachment_refs`: the note case failed on desktop and phone (`toHaveCount(3)`, received 0) |

**Checks at this part:** web typecheck ok; full Vitest `--maxWorkers=2` 95 files, 868 tests passed; build ok (check-bundle: 8 files, no inline script or style); guard-check 156 cases as expected; Playwright 116 desktop and phone `--workers=2`, 4 passed, 4 skipped (the captures without `BATON_SCREENS`), and 8 passed with them.

**Captures** (the lane's `shots/`, with `INDEX.md`): the owner's view, lead reading impl-1's note and decision, Slate light and Graphite dark at 1280 and 390. Before (reads listing no bare id): the three ids as text. After: two picture chips and a file chip in the sentence, the unknown id as text; the decision's options each with their picture, About PA-7, the context's chip. Each was read.

## Checks (parts 1 to 3)

- gofmt clean; go build and `go vet ./...` clean.
- `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), `-count=1 -timeout 30m`, both engines: `internal/core` ok (85.1s, after the fallback), `identity` ok (417.6s), `decision` ok (367.5s), `entry` ok (94.3s), `mdref` ok, `ticket` ok (394.6s), `api` ok, `app` ok (41.1s), `apitest` ok (95.6s), `tools/namescan` ok.
- gen-api wrote `api/openapi.json` and `web/src/api/schema.d.ts`; check-api-drift: none.
- The Go guard-check was not run whole; each new guard's case was run by hand (the red runs above).
- `demo/slice-4.sh --engine sqlite` stops at step 7, before the changed step, on the user-name rule (`home-path` alone matched): untouched by parts 1 to 3, and fixed in the next section.

## The slice 4 demo's step 7 (the coordinator's ruling)

**Cause.** Batch 6 folds a home path's account name into its one `home-path` match, so `/home/app/config.yml` no longer meets `user-name`. Step 7 still expected both rules and allow-listed the path under each, so the demo stopped there, before step 10, which part 1 changed.

**Fix.** `demo/slice-4.sh` step 7 expects the lint as it stands: one `home-path` match whose fix names `$HOME`, the path allow-listed under `home-path` alone, and one `lint_allow.added`. The lint is unchanged.

**Run.** The demo whole on both engines, `demo/slice-4.sh --engine sqlite` and `scripts/with-postgres.sh demo/slice-4.sh --engine postgres`: "demo passed" on each, step 7 and step 10 ("a picture from PA-9 links PA-9 into about") among the steps that passed.

## A bare id's chip names its file with no request of its own (the coordinator's ruling, R223.2)

**Cause.** Part 3's chip asked `attachment.get` for each bare id's name, size and kind, so a note with many bare ids made one request per id.

**Fix.** `AttachmentInfo` (`internal/api/attachment.go`, filled in `internal/core/refs.go`) gains `filename`, `size` and `kind`. A full read carries the whole name. Cards, rows and the current-state view carry its first 45 characters, with … where it was cut. A redacted file carries none. A decision card over its budget drops them first (`unnamed` in `internal/decision/pictures.go`, `read.go`), so it shows what it did without them. `AttachmentRef.tsx` reads them from the refs and calls no `attachment.get`. gen-api updated `api/openapi.json` and `web/src/api/schema.d.ts`.

**Tests** (each graded keep):

| Test | What | Red run |
|---|---|---|
| `entry.TestRefsNameTheFile` (new) | `entry.get`'s refs carry each file's name, size and kind; `entry.list`'s carry the name cut at 45 with …. | without the change: filename `""` |
| `TestDecisionBareAttachmentIDs` (the card's refs added) | The decision card's refs name the file. | without the change: no name |
| `TestGoldenSizes4Pictures` (unchanged) | A card at the write limits stays within 8 KB. | without the card's `unnamed` step: 8539 > 8192 |
| `MarkdownBare.test.tsx` *names each file from the read's refs, with no attachment.get of its own* | A note with twelve bare ids makes no `attachment.get`. | without the change: 12 `attachment.get` calls |

## Part 4: `baton attach` prints the line that cites the file (R223.1)

**Cause.** `baton attach` printed the attachment's id and state, so an agent wrote the id bare or as "NAME.png (at_…)", which shows as text.

**Fix.** `internal/cli/attach.go` prints, after each upload, the line that cites the file, `![caption or name](attachment:at_…)` (`api.AttachmentCite`). `--caption` sets its words, which default to the file's name. With `--json` the server's reply gains `cite`, last. The README's paragraph on attaching shows `--caption`.

**Test.** `TestAttachCite` (`internal/cli/attach_cite_test.go`, keep): the cite line under the file's name, with `--caption`, and `cite` in `--json`. Red without the change: no cite line.

## Part 5: the README's worked example (R223.5)

**Fix.** The README's agent walkthrough attaches three pictures with `--caption`, raises a decision whose options each cite their own picture, then reads it back with `decision.get`. The refs paragraph says what each ref carries, and the slice 4 demo's line says the container's path is allowed under its one rule. The text says only what is true now (R114).

**Check.** A scratch test ran the example's calls against a test server and passed. It was deleted after.

## Playwright 112: a picture on another ticket (found at the final checks)

**Cause.** 112's second case still expected the refusal that part 1 removed: a picture on a ticket that the decision neither blocks nor is about answered 422 `invalid_reference`.

**Fix.** The case expects R223.3: 201, one `pictures_linked` warning naming that ticket, and `about` holding the first ticket, then that one, on `decision.get`. It is the browser-level case of a decision whose `about` already holds a ticket. 116 covers a decision about no ticket. Graded keep.

**Red run.** A guardtest binary with `BATON_GUARD_OFF=decision_pictures_link`, desktop: `Expected: 201, Received: 422`. The run at 759926ec, before the fix: 65 passed, 1 failed (this case).

## Final checks at 42847379

- gofmt clean; `go build ./...` and `go vet ./...` clean.
- `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`), `-count=1 -timeout 30m`, both engines. At 759926ec: `decision` (389s), `core` (290s), `api`, `mdref`, `identity` (325s), `entry` (224s), `cli` (131s) and `app` (206s) passed. At the head: `ticket` passed (193.7s) and so did `apitest` (87.0s). The commit after 759926ec changed only a Playwright spec.
- `scripts/with-postgres.sh scripts/guard-check.sh` for `api`, `cli`, `core`, `decision`, `entry`, `identity`, `mdref` and `ticket`: every test with every guard on passed, with no PostgreSQL subtest skipped (api 22, cli 210, core 152, decision 217, entry 82, identity 408, mdref 83, ticket 195), and "708 cases in 8 packages; every case as expected". Six cases are marked `ok*` because they failed first on a 500: `read_detach`, `text_validation`, `supersede_once` (both engines) and `request_single_use` (both engines). None of their lines changed in this batch.
- gen-api: no change. check-api-drift: none.
- namescan (`tools/namescan`, under `scripts/with-postgres.sh` with `BATON_REQUIRE_BUNDLE=1`): 20 passed. `TestRecordedPages` was skipped, since it needs a full Playwright run's recorded pages.
- The web typecheck passed. Full Vitest `--maxWorkers=2`: 95 files, 869 tests passed. The build passed (check-bundle: 8 files, no inline script or style). guard-check: 156 cases as expected.
- Playwright, desktop and phone, `--workers=2`, on SQLite: 116, 110, 111, 112, 33 to 39, 52, p13, p20 and p32 gave 66 passed and 4 skipped. The skipped four are 116's captures without `BATON_SCREENS`.
- The slice 4 demo passed whole on both engines (above).
- Not run: the full Playwright suite, Playwright on PostgreSQL or webkit, and `scripts/check-all.sh`.

## Commits

| Commit | What |
|---|---|
| bfc3e470 | Part 2: scope_missing names the connection, the next session, who may add the scope, and a sentence for an agent's person (R223.4) |
| e14f2270 | Parts 1 and 3, server: a decision's pictures link their ticket; bare attachment ids warn and are listed (R223.3, R223.2) |
| f3f81299 | Part 3, web: an attachment id written bare shows as its chip (R223.2) |
| e72eb533 | The slice 4 demo's step 7 expects the lint as it stands |
| 9cceddfb | A read's refs name each file, so a bare id's chip makes no request of its own |
| c5dc1e1b | Part 4: `baton attach` prints the cite line, `--caption`, `cite` in its JSON (R223.1) |
| 759926ec | Part 5: the README's worked example (R223.5) |
| 42847379 | Playwright 112 expects part 1's link in place of the refusal |
| the record's commit | This record's later sections: the demo fix, the chip's names, parts 4 and 5, 112, the final checks, and this table |

## Review round 1

**The merge.** phase-2-build at 105e4fda (batch 7a, rulings to R227) merged as 5c91e727. Conflicts only in `internal/api/entry.go` (the doc of `warnings`, now naming both), `internal/entry/append.go` (`question_open` is appended, then `bare_attachment`; neither assigns), `api/openapi.json` and `web/src/api/schema.d.ts` (regenerated with gen-api; check-api-drift: none). `TestImportGraph` passed; go vet clean. Logs in `hotfix-18-work/review/logs/`.

**The checks at 5c91e727.**

| Check | Result |
|---|---|
| go test `-count=1 -p 4 -timeout 30m`, whole packages in four groups, through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17), so each package on SQLite and PostgreSQL | 45 packages ok, 12 with no test files, none failing: all 57 `go list ./...` names, `internal/app` included (`go-A.log` to `go-D.log`) |
| web typecheck | clean |
| Vitest `--maxWorkers=2` | 101 files, 905 passed |
| npm run build, check-bundle | ok |
| web guard-check | 157 cases as expected |
| Playwright, desktop and phone, `--workers=2`, the UI built at the head and the binary built by the run's global setup: 110, 111, 112, 116 to 121, 33 to 39, 52, p13, p20, p32 | 131 tests: 95 passed, 36 skipped, 0 failed. The skipped are the screens cases run only under `BATON_SCREENS` (116-bare-attachments 4, batch 7a's 32) |
| demo/slice-4.sh, SQLite and PostgreSQL | "demo passed" on each |

Against the lane: its 70 Playwright tests (66 passed, 4 skipped) plus batch 7a's 116 to 121 at 61 (58 at its review, 3 added by its fold) make the 131. The prefix `e2e/116-` runs both specs numbered 116.

**The mutants** (each restored and proved with `cmp` and a clean `git diff`; `hotfix-18-work/review/mutants/run.sh`, logs beside it).

| Mutant | Killed by |
|---|---|
| linkPictures resolves each picture in the workspace that holds it, not the caller's (`pictures.go`) | Survived: `TestDecisionPictureRefusals` still sees another workspace's picture refused, by the resolver after the link (`decision_picture_ref`), so the outcome is unchanged; nothing pins linkPictures' own scoping |
| BareRefs lists each bare id from the workspace that holds it (`ticket/bare.go`) | `entry.TestBareAttachmentIDs` (`bare_test.go:69-70`: entry.get and entry.list list PB's file) and `decision.TestDecisionBareAttachmentIDs` (`bare_test.go:66`), both engines |
| mdref.Bare reads a code span's text as prose (`mdref.go`) | `TestBareParity` (`bare_test.go:38`: a code span's id found) |
| baton attach prints no cite line (`cli/attach.go`) | `TestAttachCite` (`attach_cite_test.go:36`), both engines |

**The walk** (`hotfix-18-work/review/walk/`, the CLI against a test server on a loopback port): three uploads each print the cite line (`cite` in the JSON an agent gets off a terminal); a decision about no ticket with its pictures on PA-1 is raised with PA-1 in `about` and `pictures_linked`; a note naming two pictures, an unknown id and one in code gets one `bare_attachment` and entry.get lists the two; an upload on a connection without attach gets `scope_missing` naming that connection, its host, lead, the next session and `ask`.

**Findings.**
- **Blocker: the warning on an option sends the agent round in a loop.** An option's text is plain, so the cite line written in an option's explanation is read as a bare id, and the warning asks for the same line again (walk2: PA-D2, `options[0].explanation` holding `![one-page.png](attachment:at_…)` answers "To show the picture in place, write ![one-page.png](attachment:at_…)"). Not rendered in this review: the web most likely shows the line's characters around the chip, and a picture is owed. An option's picture goes in its `images`. R223.2's words, "with the line to cite it", cover an option too, so the batch did as ruled: the option's words want the coordinator's ruling. Fix: for a plain field, the warning's words name `{"image":"attachment:at_…"}` in that option's `images`; a decision test, red without it. (The attach help and the README told agents to cite in an option: applied at e9cf6d4a.)
- **Should: the warning puts every id under the first field.** "fields.context names A1, A2 and A3 bare" when A2 and A3 were in two options (walk step 2). Fix: name each field with its ids, or "fields.context and 2 more fields name …"; a decision test.
- **Should: the API reference has no rows for this batch.** `docs/phase-1/api-reference.md`'s entry.append row names `question_open` only; nothing names `bare_attachment`, the decision writes' `warnings` and `pictures_linked`, the refs' `filename`, `size` and `kind` and a bare id's ref, scope_missing's `connection`, `host_label` and `ask`, or attach's `cite`. A text fold.
- **Nit: "the web shows it as a small chip"** is said of an id that is no file of the workspace, which stays text (walk step 3), and "it" of several ids. Fix: "each file of this workspace shows as a small chip".
- **Nit: two specs are numbered 116** (`116-bare-attachments`, `116-peek-whole-entry`): rename this batch's to the next free number.
- **Nit: scope_missing at a terminal** (`--json=false`) prints the detail and the fix but not `ask`; "on Team" reads as a place named Team ("on the Team page").
- **Nit: tests.** linkPictures' own workspace scoping is unpinned (the surviving mutant). entry.get's refs have no count budget, as before; bare ids raise the most a 16 KB body can list from about 330 cited to about 546, each with its whole name.

**Applied.** e9cf6d4a: `baton attach`'s help and the README's *Attaching files* say the cite line goes in a note, an entry, a summary or a decision's context, and an option's picture in its `images`.

## Review round 1 fold

R228 settled the blocker and the rest (2026-11-04). The coordinator accepted e9cf6d4a. Logs in `hotfix-18-work/fold/logs/`.

**The items.**

| Item | Change | Test (grade) | Red run |
|---|---|---|---|
| Blocker: an option's bare id names the option's images | `ticket.BareWarning` (`internal/ticket/bare.go`) gives one warning for each field that names an id. In an option's label, explanation or trade-off, which are plain text, the fix is the entry to add to that option's `images`, such as `{"image":"attachment:at_…","caption":"one-page.png"}`. Its caption is the file's name cut to 24 characters, and it is never a cite line. A file that is no picture is cited in `fields.context`. Markdown fields (a body, a decision's context) keep the cite line for the first picture. `bareTexts` now reads an option's label too | `decision.TestDecisionBareAttachmentIDs` (keep, rewritten): it follows the warning with `decision.amend` and gets no warning, with the picture in option A's images and its caption cut to 24 characters | Red on the old code: `red-1-decision.log`, raise warnings on `fields.context` alone |
| Each id under its own field | Options are named by key, as `options[B].explanation` | The same test: three warnings, on `fields.context`, `options[A].trade_off` and `options[B].explanation`. On amend, `options[A].trade_off`. On record, `options[A].label` | The same run |
| An id that is no file of the workspace | Named as text that stays text, with no chip promised. A field naming only such ids gets no fix | The same test, on record's context. `entry.TestBareAttachmentIDs` (keep): "each file of this workspace shows as a small chip", and the other workspace's id "is no file of this workspace and stays text" | `red-1-entry.log` |
| linkPictures' own workspace scope | None: the code was right | `TestDecisionPicturesAboutFull` (keep, one case added). About holds 19 tickets; another workspace's picture comes first, then a picture on a 20th ticket, which joins. Only the other workspace's picture is refused | The review's mutant A (`fold/mutants/A-red.log`, both engines): the foreign picture loads PA's ticket by number and takes about's 20th place, so `options[1].images[0].image` is refused too. Restored: `cmp` equal, `git diff` clean |
| The API reference | `docs/phase-1/api-reference.md` (text) covers: `entry.append`'s `bare_attachment`; `decision.raise`, `amend` and `record`'s `warnings` (`pictures_linked`, `bare_attachment` per field); the refs' `filename`, `size` and `kind`, and a bare id's ref; scope_missing's `connection`, `host_label`, place and `ask`; `baton attach`'s cite line and `cite`. The *Pictures* bullet now says a picture's ticket joins `about`, and is refused only when `about` is full. The README's *References to files* and its worked example name the option's `images` entry | None (text) | None |
| Spec number | `116-bare-attachments` becomes `122-bare-attachments`. 110 to 121 are each taken, on this branch or another | Playwright 122 (keep, one test added): following each option's warning leaves no warning, and each picture shows in its option's strip | Against the review's binary (`BATON_BIN`, `red-1-e2e.log`): "no images entry under options[A].explanation" |
| scope_missing at a terminal keeps `ask` | `refused` (`internal/cli/exit.go`) prints " Ask: …" after the fix | `cli.TestAttachScopeMissingAsk` (keep) | `red-6-cli.log`: the detail and the fix, but no ask |
| "on Team" names the place | The fix reads "…to connection c_…, on the web: Team, then impl-1, then its connections; a scope added applies from the next session." | `identity.TestScopeMissingNamesTheWayOut` (keep, one assertion added). With the longest handles, 1,038 bytes against the 1,536-byte envelope | `red-6-identity.log` |

**The walk** (`hotfix-18-work/fold/walk/walk3.sh`, the fold's binary on a copy of the review's walk data, with a new idempotency key). It repeated walk2's step: `![one-page.png](attachment:at_…)` in option A's explanation. The reply now has one `bare_attachment`, on `options[A].explanation`: "an option's text is plain, so the id shows as text. To show the picture in option A's card, take the id out of its text and add {"image":"attachment:at_…","caption":"one-page.png"} to the option's images." The decision, amended as that says, replied with `warnings: []`. decision.get lists the picture in option A's images. A context naming the picture and an unknown id gets the chip, the unknown id as text and the cite line.

**The pictures** (`hotfix-18-work/fold/shots/`, with `INDEX.md`), as the owner sees them: lead reading the agent's decision after the amendment. In `desktop/slate-light/03-reader-options-followed.png` and `phone/graphite-dark/03-reader-options-followed.png`, option A shows receipt-after.png in its strip and option B shows receipt-before.png. Both explanations are plain sentences.

**The checks at 5f5a6d6b.**

| Check | Result |
|---|---|
| go build, go vet `./...`, gofmt | clean |
| go test `-count=1 -timeout 30m` through `scripts/with-postgres.sh` (`BATON_REQUIRE_PG=1`, PostgreSQL 17): decision, entry, mdref, cli, problem, auth, identity, api, app | 9 packages ok, none failing (`go-test.log`) |
| gen-api, check-api-drift | no change; drift none |
| namescan (`tools/namescan`, `BATON_REQUIRE_BUNDLE=1`) | 20 passed, 1 skipped (`TestRecordedPages`, which needs a full Playwright run's pages) |
| web typecheck | clean |
| Vitest `--maxWorkers=2` | 101 files, 905 passed |
| npm run build, check-bundle | ok |
| web guard-check | 157 cases as expected |
| Playwright 110, 111, 112, 116 to 122, desktop and phone, `--workers=2`, with the binary the global setup built from the tree after the UI build | 81 tests: 45 passed, 36 skipped (the screens cases), 0 failed |
| The screens, `BATON_SCREENS`, 122 on desktop and phone | 4 passed |

**Commits.**

| Commit | What |
|---|---|
| 505a818c | The warning for each field, an option's images entry, an id of no file, the label, and the mutant A test |
| b02ad784 | scope_missing's ask at a terminal; the fix names the place |
| 83df4e13 | The API reference's rows; the README |
| 5f5a6d6b | Spec 122; the option case and its screens |
