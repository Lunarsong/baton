# Rename step plan, amended for R113: completeness review

**Summary.** The amended map is close to complete for what is stored. Every key and value that names either word in the four fixtures traces to a row of 2.2 to 2.4 or 2.11, or is user text. The schema's names are counted exactly: 2 tables, 17 columns, 11 indexes and 14 PostgreSQL constraint names. The size table's counts match the tree, except the guard descriptions (RC2-12).

No finding is a blocker: each miss either fails a scan or a test loudly, or is a gap in a document. But eleven should-fixes would make the build stop, or would make builders invent words:
- two outward values the map never names: `decision.list`'s `waiting_on=principal:<handle>`, and the wait kind `principal` that workspace configs may name today;
- W2 still writes `principal.` as a new name;
- the residue scan's allowlist misses user text the follow-up fixture holds, so the scan fails on a correct conversion. It also misses whole classes of user text that the owner's database holds;
- demos check id and token letters that ruling 21 changes. The plan says no such check exists, and one of them would pass vacuously;
- Playwright 98 and a Vitest case would have to name the words, which the tree scan and R114c forbid;
- the tree scan's exception for `internal/apitest/testdata/` lets the converted configuration directory fall between the two scans;
- R3 leaves `kind` in stored response bodies undecided;
- `configdir`'s `.bak` copies keep both old keys, and nobody is named to delete another session's copies;
- section 10's list of edits to the proposals plan misses places that name 07100 or a kept name;
- section 10 says R113 changes nothing in 2c, but 2c reuses the two grammar values above. And T11 rewrites the design's future names with no map.

- **Lens.** Completeness and consistency against the code and schema: every outward or stored `machine` or `principal`, in any case or form. The checks: one word per concept, nothing invented, the counts, no alias, dual read or fallback, whether `TestNoOldNames` and the residue scan fail on a miss, every fixture converted, and the other plans kept consistent.
- **Method.** Read R97, R98, R109, R111 to R114 and the plan at b51cbce, on `rename-step`. Used `git grep`, `rg`, `jq`, `wc` and a short Python walk over every row, column and JSON value of the four fixtures. That walk found every key and value naming either word, by table, column, event type and path. An existing `web/dist` bundle was also grepped, read-only, in the main checkout. **Nothing was built or run.** Every statement about behaviour is **inferred from code, not run**.
- **Overlap.** The other R113 reviewer covers the tool and the live cutover. This review touches them only where a name is missed or kept: RC2-08's response bodies and RC2-09's `.bak` files.
- **Ids.** RC2-01 to RC2-15. Plan references are to `docs/phase-2/rename-step-plan.md` at b51cbce, by section, row or line.

| Id | Severity | Finding |
|---|---|---|
| RC2-01 | should | `decision.list`'s `waiting_on=principal:<handle>` is in no row |
| RC2-02 | should | The wait kind `principal`, which `no_open_waits` accepts today, is in no row |
| RC2-03 | should | W2 still writes `principal.` as a new name |
| RC2-04 | should | The residue allowlist misses user text the follow-up fixture holds, and more classes the owner's data holds |
| RC2-05 | should | Demos check id and token letters that ruling 21 changes; one check would pass vacuously |
| RC2-06 | should | Playwright 98 and a Vitest case would have to name the words |
| RC2-07 | should | The tree scan passes over a whole directory, so the converted configuration directory falls between the scans |
| RC2-08 | should | R3 does not say what happens to `kind` in stored `principal.create` bodies |
| RC2-09 | should | `configdir`'s `.bak` files keep both old keys, with no owner for another session's copies |
| RC2-10 | should | Section 10's list of the proposals plan's edits misses places that name 07100 or a kept name |
| RC2-11 | should | "R113 changes nothing" in 2c is wrong, and T11 picks words for unbuilt features with no map |
| RC2-12 | nit | Counts and stale claims: guard descriptions, L4, F14, two stored-key readers, derived names |
| RC2-13 | nit | Two words for the physical computer; "virtual machines" fits neither |
| RC2-14 | nit | 2.0b leaves out the system actor, and the access levels `member` and `agent` |
| RC2-15 | nit | `spike/`, `docs/phase-0/` and `review-log.md` are excluded "as R114d's", but R114d names only `docs/phase-2/` |

## 1. Outward names the map misses

### RC2-01 · should · `decision.list`'s `waiting_on=principal:<handle>` is in no row

**Evidence.**
- `internal/api/common.go:63` to `:65`: `PatternWaitingOn = ^(me|principal:[a-z0-9]…|role:…)$`.
- `internal/api/decision.go:659`: the query parameter, with the doc "me, principal:<handle> or role:<label>".
- `internal/decision/read.go:617` to `:630`: `partyOf` strips `principal:` and looks the handle up.
- `api/openapi.json:10926` to `:10936`.
- Tests: `internal/api/api_test.go:501`, `internal/decision/queue_test.go:34` and `:74`.
- `docs/phase-1/api-reference.md:88`.

No row of 2.0b, 2.5, 2.6 or the count names it. The count's "Values" lists four, and this is a fifth.

**Why it matters.** It is a value clients send. The tree scan will fail on the literal, so the build cannot ship it. But the builder then picks the new prefix alone, and 2c's plan reuses the same grammar for `ticket.list` and `owed.list` (`slice-2c-plan.md:34`, `:36`; RC2-11).

**Fix.** Add a row to 2.0b and to 2.5 or 2.6: `principal:<handle>` becomes `actor:<handle>`, by 2.0b's own rule, since the party can be a person or an agent. Name the pattern, the parser, the two tests and the api-reference line. Add it to the count's values.

### RC2-02 · should · The wait kind `principal`, which `no_open_waits` accepts today, is in no row

**Evidence.**
- `internal/workflow/validate.go:29` to `:31`: `WaitKinds = ["ticket", "decision", "question", "approval", "principal", "role", "external"]`, the kinds a `no_open_waits` guard may name in a workspace config.
- `:153` to `:154`: the 422 detail lists them ("the wait kind %q is not one of …").
- `internal/wait/wait.go:34` to `:35` says slice 2c appends the kind.
- The design defines it: `docs/phase-1/design.md:151`, `:250`; `api-reference.md:73`, `:166`, `:558`.
- 2c's plan builds it: `slice-2c-plan.md:23` to `:25`, `:44`, `:170` (`KindPrincipal`).

No row of 2.0b names it. Ruling 18 keeps `human` because user configs hold it. This value sits in the same config grammar, and the plan is silent on it.

**Why it matters.** A config that names it today validates. After the rename it would be refused, or kept as user text that PS-03 protects and R113a forbids. The four fixtures never name it: every `no_open_waits` there is `["decision","ticket","approval"]`. Whether the owner's configs name it is unchecked.

**Fix.**
- Name the new kind. By 2.0b's rule it is `actor`, since the wait is owed by a named person or agent. The name holds for `WaitKinds`, the 422 text, the design and 2c.
- Have the tool's `check` count configs (`workspace.config`, `config.changed`'s `$.config`, and a proposal's `$.body.config`) whose `no_open_waits` names `principal`. If any does, stop for a ruling before R7.

### RC2-03 · should · W2 still writes `principal.` as a new name

**Evidence.** 2.9, W2 (line 407), the "New" column: "the invalidation names `connection.`, `principal.` and `agent.`". The code is `web/src/pages/approve/requests.ts:87`. W2 was not amended for R113, while W12 renames `principal.*`'s words to `person.*`.

**Why it matters.** It is the only place where the map tells a builder to write an old word. The tree scan would fail on it, so the plan contradicts its own scan.

**Fix.** W2's new column: "names `connection.`, `person.` and `agent.`".

## 2. Whether the scans can fail, and fail only on a miss

### RC2-04 · should · The residue allowlist misses user text the follow-up fixture holds, and more classes the owner's data holds

**Evidence.**
- **In the fixture now.** The `machine.revoke` proposal `pr_01M50KM7CNVZC4NX7FCWB4NMA8` has `body = {"reason":"The machine is retired"}` (`internal/apitest/testdata/followup-world.json:592`). Its `proposal.created`, PA seq 94 (`:345`), carries the same `$.body.reason`. Section 4's allowlist (line 757) names a proposal body's `config` subtree, but not its `reason`.
- **Every other hit is covered.** Under R113 the scan matches any substring outside user text, so the converted follow-up fixture fails it. Every other user-text hit the walk found is covered: labels, config, ticket titles and summaries, entry bodies, decision text, answer comments, `search_text`, revoke reasons and idempotency keys.
- **In the schema, so possibly in the owner's data.** The allowlist does not name these free-text columns: `proposal.reason`; `decision.recommendation` and `decision.evidence`; `decision_answer.text`, `.reasoning` and `.evidence`; `entry.evidence` and `entry.resolution`; `summary.next_step`, `.notes` and `.status_evidence`, unless "summaries" covers them; `wait.reason` and `wait.cancel_reason`; and `enrolment_request.requested` and `.granted`, which hold host labels and handles.
- **Their payload paths.** The allowlist also misses the same text in payloads: `decision.raised`'s `$.recommendation`, `decision.answered`'s `$.text` and `$.reasoning`, `entry.appended`'s `$.evidence`, and `wait.added`'s `$.reason`.
- **A proposal body's other user fields.** These are `display_name`, `host_label`, `handle` and `roles`.
- **Role labels outside a config.** The exclusions table (2.10) says roles are user text. But the allowlist names roles only inside a config. The places are `membership.role_labels`, `session.acting_roles`, `provisioning_grant.roles`, the actor record's `role` and `roles`, `member.*`'s `$.roles`, and the `role:<label>` in `decision.addressee`, `entry.addressee`, `decision_answer.addressee` and `delegate_to`.
- **Handles.** Handles are listed as a category, but their places are not: `idempotency.target`'s `handle`, and `security_event.bucket`'s `handle:<h>`.

**Why it matters.** B2's residue test fails on the converted follow-up fixture for a correct conversion. R10 runs the same scan on the owner's converted copy. The owner's board discusses this very rename: BAT-D4's and BAT-D7's questions, options and answers, the rename tickets, agents' reasoning and evidence. So any class missing here stops the rehearsal for the owner (R90), and "adding an entry needs the coordinator" then happens mid-rehearsal.

**Fix.**
- Write the allowlist as an exact table, not categories. It lists (table, column, JSON path) for rows, and (event type, payload path) for events, derived from the free-text columns above and from each event type's writer.
- Add `proposal.body`'s `reason`, `display_name`, `host_label`, `handle` and `roles`, and the same paths under `proposal.created`'s `$.body`.
- Check the table at contract stage 1 against all four converted fixtures.
- Have the tool's `check`, which may name the words, print a count of user-text values containing either word, by path. R2 then shows the owner's numbers before any copy is converted.

### RC2-05 · should · Demos check id and token letters that ruling 21 changes; one check would pass vacuously

**Evidence.** 2.11 (line 555) says: "Two places check a letter … No code checks an actor id's letter." These do too:

| Where | Check | After ruling 21 |
|---|---|---|
| `demo/slice-1.sh:260` | `.machine.id \| startswith("m_")` | Fails: new ids are `c_` |
| `demo/slice-1.sh:281` | `grep -q 'bt_m_'`, failing with "baton enroll printed the machine token" | Never matches a `bt_c_` token, so it passes whatever `baton enroll` prints |
| `demo/slice-2b-followup.sh:495` | `.machine.id \| startswith("m_")` | Fails |
| `demo/slice-2b-followup.sh:591` | `proposed_by \| startswith("p_")` | Fails: new ids are `a_` |
| `scripts/make-upgrade-fixture.sh:1144` | `startswith("m_")` | Right for the old worlds moved into the tool; wrong in the generic half T10 keeps |
| `internal/cli/configdir_test.go:233`, `enroll_request_test.go:140` | Output must not contain `bt_m_` | Holds only while the fakes (`fake_test.go:90`, `enroll_request_test.go:60`) issue `bt_m_` |

**Why it matters.** None of these contains either word, so neither the tree scan nor the residue scan can find them. Four fail loudly in `check-all`. The `bt_m_` grep in `slice-1.sh` turns a token-secrecy check into one that cannot fail, which is RS-C08's kind of vacuous check.

**Fix.** Add them to T3, T5 and T10 by line. Make each not-printed check look for the issued token itself, or for any `bt_[a-z]+_`, never one letter. Change the positive checks to `c_` and `a_`. Correct 2.11's sentence.

### RC2-06 · should · Playwright 98 and a Vitest case would have to name the words

**Evidence.**
- Section 7, Playwright `98-no-old-names` (line 989), "asserts that none holds `machine` or `principal`, as any substring". It does not say how it matches.
- Vitest `lib/problem.test.ts` (line 1001) checks for "no `machine_revoked` or `principal_disabled` key left".
- The tree scan (lines 959 to 963) reads every tracked file outside the tool's directory, the dated records and the four fixtures.
- R114c: "The one-off conversion tool and its tests are the only things that name the old words."

**Why it matters.** Written plainly, `web/e2e/98-no-old-names.spec.ts` and `web/src/lib/problem.test.ts` fail `TestNoOldNames`, or need an exception R114c forbids. Section 9's risk row lists Playwright 98 beside the three scans as a mitigation for a missed name.

**Fix.**
- Playwright 98 matches by fingerprint. Either it imports a small TypeScript port of `tools/namescan`'s matcher, which stores lengths and SHA-256s, with its own seeded case. Or it writes what it recorded to the run's temporary directory, and a Go test in `tools/namescan` scans that file.
- The Vitest case asserts only the new keys' words. The tree scan already forbids the old keys in `problem.ts`.

### RC2-07 · should · The tree scan passes over a whole directory, so the converted configuration directory falls between the scans

**Evidence.**
- Section 7 (line 961): "the converted fixtures in `internal/apitest/testdata/` are read by the residue scan instead".
- Section 4 (line 726) says that directory then also holds `guardcases.txt`, and keeps the converted `followup-configdir/` (`credentials.json`, `install-id`).
- The residue scan reads database fixtures after loading, plus their JSON table keys and `meta` (line 751). It never reads a configuration directory.

**Why it matters.** Read as a directory, the exception lets a `machine` or `machine_token` key left in the converted `credentials.json` pass both scans. `TestConvertedConfigDirStarts` would catch only a key the new CLI needs, not an extra one.

**Fix.** The tree scan passes over exactly `slice1-world.json`, `slice2a-world.json`, `slice2b-world.json` and `followup-world.json` in that directory, and reads everything else there as any file. The converted directory holds no user text with either word: its host label is `box-k` and its agent `coord-1`.

## 3. Stored names the map leaves undecided

### RC2-08 · should · R3 does not say what happens to `kind` in stored `principal.create` bodies

**Evidence.**
- The stored bodies hold `kind`. The follow-up fixture's `principal.create` record answers `{"principal":{"handle":"pat","kind":"human","version":1}}`. Slices 1, 2a and 2b each hold one with `"kind":"agent"`.
- F8 (line 337) removes `kind` from `PersonCreated` and `PersonView`.
- F16 (line 345) lists `AgentCreated` and `AgentView` without saying whether they keep `kind`.
- R3 (line 318) renames "each property the old API declared under an old name … as 2.5 renames it, by walking the body with the old OpenAPI document's schema". It says nothing of a property 2.5 removes. It also does not say that the object key's new name (`person` or `agent`, F7 and F20) follows R3's choice of operation rather than the old schema.

**Why it matters.** B2 writes the oracle and B3 the tool, apart from each other (section 4). One will drop `kind` and the other keep it, so `TestToolMatchesOracle` fails on a plan gap. If both keep it, every converted `person.create` record answers with a field the current schema does not declare.

**Fix.** R3 says:
- the object key follows the new operation (`person` for `person.create`, `agent` for `agent.create`);
- a property 2.5 removes is dropped from the stored body, or kept, whichever the coordinator rules.

F16 says whether `AgentCreated` and `AgentView` carry `kind`.

### RC2-09 · should · `configdir`'s `.bak` files keep both old keys, with no owner for another session's copies

**Evidence.**
- 5.2 (line 818): `configdir` "keeps the old file beside it as `<name>.bak`, deleted when the cutover is recorded (R114c)".
- Section 8, step 7 (line 1065) deletes `tools/oneoff/rename/` "and the `.bak` files' mention", not the files.
- Another session converts its own directory with one command (5.2), and the coordinator never touches it.

**Why it matters.** Each `credentials.json.bak` keeps the keys `machine` and `machine_token`, and a copy of the live token. R113a says configuration files hold neither word. Nothing in the plan ever deletes another session's copy.

**Fix.**
- Name who deletes each copy, and when. The coordinator deletes its own once C10's new sessions start. The notice (5.3) gives the other session a second line, to delete its two `.bak` files once its first new session starts.
- `configdir` writes each `.bak` at 0600.

## 4. The other plans

### RC2-10 · should · Section 10's list of the proposals plan's edits misses places that name 07100 or a kept name

**Evidence.** Section 10 (lines 1221 to 1227) lists R113's edits to `proposals-step-plan.md`: its migrations, line 84's sentence, the pins, `TestRenameToolChains`, the fixture, and its words. These lines are left out:

| Line | Text |
|---|---|
| 16 | "Table and Go names stay internal" |
| 27 | Scope row 5: "migration 07100 and its fixture" |
| 66 | "migration 07100 rewrites the stored history once" |
| 72 | A new column `proposal.machine_id` (the request's connection) and its index (`machine_id`, `origin`, `state`). It is new, so 2.11 does not name it |
| 78 | "renumbered for the rename step's 07100" |
| 184 | "the 07100 tests" |
| 197 | "four principals" |
| 221 | The README step: "`migrate --plan` … These migrations are not explicit" |
| 242 | "The rename step adds the first half, `store/migrations → canon`" |
| 265 | Ruling 1: "(07100 is the rename step's)" |
| 276 | Ruling 12: "Migration 07100 there rewrites every proposal and re-hashes it" |

**Why it matters.** Section 10 says its reviser makes the edits "in one commit" from this list. A stale 07100 or "names stay internal" would then contradict R113 in the next step's plan.

**Fix.** List each line. Name line 72's column `connection_id`, beside the existing `proposed_connection_id`, with its index.

### RC2-11 · should · "R113 changes nothing" in 2c is wrong, and T11 picks words for unbuilt features with no map

**Evidence.**
- Section 10 (line 1234): "R113 changes nothing there."
- 2c's plan builds the wait kind `principal` and the `principal:<h>` party grammar for `ticket.list` and `owed.list` (`slice-2c-plan.md:23` to `:25`, `:34`, `:36`, `:44`, `:170`). This step renames both values where they already exist (RC2-01, RC2-02).
- T11 rewrites `api-reference.md` "as if always so", and it defines names for later slices:
  - `claim.principal_id` and `.machine_id` (`:560`), `watcher.principal_id` (`:554`) and `read_marker.principal_id` (`:574`);
  - the digest's `my_principal_claims` (`:422`, `:638`);
  - rate limits "per principal, across machines" (`:267` to `:270`);
  - `owed.list`'s `party=principal:<handle>` (`:75`).
- The unbuilt plans use their own names:
  - slice 3: `api.Holder{…Principal, Machine…}` (`:171`), the config key `limits.principals` (`:57`), and the guards `wip_principal` and `rate_principal` (`:69`, `:126`);
  - slice 5: `/v1/principals/{handle}/oidc` and `principal.oidc_linked` (`:35`), and `watcher`'s principal (`:55`);
  - GitHub: `integration.principal_id` and `principal.integration_id` (`:70`, `:78`).

**Why it matters.** R82 lets each plan take the new words at its contract. But T11 will have written a word into the design first, sentence by sentence. A later contract can then pick another word, for example `actor` against `agent` for slice 3's claim limits, which count agents only. That breaks one word per concept between the design and the build.

**Fix.**
- 2.0b gains a table of the names the design defines for later slices, each with its word by 2.0b's rule. T11 writes those words.
- Section 10 tells 2c, slice 3, slice 5 and the GitHub plan to take them at their contracts.
- Section 10's 2c paragraph names RC2-01's and RC2-02's values.

## 5. Nits

### RC2-12 · nit · Counts and stale claims: guard descriptions, L4, F14, two stored-key readers, derived names

- **Guard descriptions.** 2.0a (line 114) and T12 (line 439) say 20 guard descriptions name either word. The tree holds **54**:
  - 52 in Go: identity 28, decision 5, proposal 6, auth 3, cli 2, core 2, feed 2, ticket 2, client 1, entry 1;
  - 2 in the web: `ui_proposal_approver` and `ui_access_by_kind`.

  The tree scan finds them all, but the size and T12's list are understated.
- **L4's claim is stale.** L4 (line 391) says "This list is the whole set: no scan reads the CLI's runtime errors". That no longer holds, since the tree scan reads every source file. The list also misses `internal/client/client.go:146` ("a host that is not this machine"), which the CLI prints.
- **F14 is stale.** F14's "Where" (line 343) still says `PrincipalView`; F24 renames it `PersonView`.
- **Two stored-key readers are missing.** Neither 3.5's list of sites nor the contract commit's list names `internal/check/verify.go:145` to `:165` (`actorAgrees` decodes the actor record's `principal` and `machine`, and names both columns in its errors) or `internal/workspace/check.go:257` (decodes `member.*`'s `principal`). Both fail loudly if missed, but they belong in the contract commit beside `identity/check.go`.
- **Derived names are not stated.** Two names follow 2.1 implicitly, and 2.1 does not say so. The OpenAPI tags come from the operation's prefix (`httpapi/huma.go:423`; today 8 `machine` and 5 `principal`). The registry's `Reissue` hints name operations ("machine.revoke then machine.add", `api/register.go:245`).

### RC2-13 · nit · Two words for the physical computer; "virtual machines" fits neither

F18 (line 347) and L4 say *computer* ("Enrol this computer as a connection"). The struck exclusion (line 457) says *computer* or *host*. The field is `host_label`, the flag `--host-label`, and R97 says "the host label it reported". One concept, so one word: *host* matches the field. `docs/phase-1/design.md:466` and `api-reference.md:1003` say "clean virtual machines", which neither word fits; "fresh VMs" spells neither old word.

### RC2-14 · nit · 2.0b leaves out the system actor, and the access levels `member` and `agent`

- **The system actor.** 2.0b defines *actor* as "a field that can name a person or an agent". But `event.actor_id`, `created_by`, `updated_by` and `closed_by` also hold `system`, the first-start and sweep actor (`core/types.go:96`; the fixture's first event has `actor_principal_id: "system"`). Say "a person, an agent or the system".
- **The access levels.** `member` and `agent` are also access levels (`enum:"admin,member,viewer,agent"`, `api/workspace.go:62`, `:183`, `:219`). 2.0b should say that the payload key `member` names a membership's holder, not `access: member`.

### RC2-15 · nit · `spike/`, `docs/phase-0/` and `review-log.md` are excluded "as R114d's", but R114d names only `docs/phase-2/`

The exclusions table (line 448) cites ruling 25 and R114d. R114d covers "the rulings, owner-sync, the plans, reviews and results under `docs/phase-2/`". `spike/` (57 files, its own Go module with `json:"principal"` tags) and phase 0's documents are a reading the plan makes, and ruling 25 asks the coordinator. The table should cite ruling 25 alone until it is ruled, not R114d.

## 6. Checked and clean

- **The size (2.0a).** At this commit the counts are exactly as stated:
  - Go non-test 1,190 and 1,405 in 113 of 209 files; Go tests 589 and 1,141;
  - migrations 46 and 54; fixtures and the configuration directory 4,318 and 3,360;
  - `web/src` 277 and 518, of which `schema.d.ts` holds 89 and 234; `web/e2e` 42 and 174;
  - soak 42 and 118; `scripts/` 72 and 207; `demo/` 29 and 94;
  - `api/openapi.json` 113 and 331; README 4 and 51; `design.md` 66; `api-reference.md` 159;
  - 44 distinct Go tokens with `principal`.

  `docs/` has grown since 9da91cf, with records only.
- **The schema (2.11).**
  - The tables, columns and indexes are as listed: 2 tables, 9 columns named for `principal` and 8 for `machine`, 11 indexes.
  - Nine foreign keys point at `principal` and three at `machine`.
  - 14 PostgreSQL names are derived, three of them made by 07003's `ADD COLUMN … REFERENCES`.
  - No trigger, function or other constraint names either word.
  - 11 of the 18 migration files change, 7 do not, and 14 are pinned today.
  - No later migration reads a payload key or value that the tool rewrites.
- **The API (2.5, 2.6).**
  - OpenAPI has 21 `Machine*` and 11 `Principal*` schemas, and 3 and 6 property names. Each property maps to an F row.
  - Its enums hold `machine_mismatch`, the four proposable names and `provision.machine_add`, each mapped.
  - Its one query parameter named for a word (`session.list`'s `machine`) is F10's. No path parameter names either word. The only unmapped pattern is RC2-01's.
  - `x-baton.credentials` and `secret_fields` hold `machine_token`, which C3 and F3 map.
- **The floor (section 11).**
  - 35 floor operations today, and 39 after.
  - `api/floor_test.go` pins 12 old names.
  - The values compared (`web_session`, `human`, `web`) are untouched by every row.
- **Stored data.** Every key and value naming either word in the four fixtures maps to E1 to E13, P1 to P20, R1 to R7 or 2.11, or is user text (RC2-04 has the one gap).
  - No actor record holds `machine_token`; 1,308 of 1,316 hold `principal`.
  - No column other than `event.actor` stores an actor record; decision entries' `fields` hold none.
  - `idempotency` stores only 200 and 201 answers, so no refusal's `who_can` is stored.
  - `wait.owed_by` is empty everywhere.
- **Tests and names.**
  - 13 Go test functions; 4 guard names; 8 file paths; web test ids 2 and 8.
  - The chain hash's golden vector (`core/chain_test.go:25` to `:34`) is the only pinned hash over either word, and ruling 19 re-pins it.
- **How the words read.** The main mappings read naturally where one kind is meant and where either is:
  - `person.*` for what only a person does: sign-in, passwords, reset links, `SignedIn`;
  - `agent.*`, `connection.agent_id` and `agent_created` for agents only;
  - `actor` for the table that holds both, for `actor_id` and for `actor_disabled`, since either kind can be disabled;
  - `member` for `member.*`'s own object.

  One split is old, not new: `actor` names a handle in `SessionView` and `SessionRow` (F22), and an id in `session.started` and `credential.issued` (P15). `principal` had the same split. It is worth knowing, not a finding.
- **Aliases and dual reads.**
  - None remains in the map but W2's (RC2-03).
  - The two letters that F25 and `auth`'s `rowKinds` accept are issued ids, which R113a keeps.
  - R3's fallback by handle lives only in the tool.
- **The bundle.** An existing `web/dist` build's 105 `machine` and 93 `principal` hits all come from Baton's own source: no third-party string matches. So the bundle scan can pass once the source is clean.
- **Fixtures.** Every fixture is converted (section 4): the four worlds and the configuration directory. The old oracle moves into the tool's directory as a record. Go and web test fixtures (`internal/core/fixture_test.go`, `internal/feed/fixture_test.go`, `web/src/lib/fixtures.test-util.ts`, `web/e2e/support/fixtures.ts`) are source, which the tree scan reads.

## Disposition

Revised on 2026-10-16 by the plan's reviser. Each finding was checked against the code at 4a03976 before it was acted on; nothing was built or run. **All 15 are accepted**: the 11 should findings and the 4 nits. None is declined. Where the plan resolves a choice the finding left open, the row says which way. Plan references are to [rename-step-plan.md](rename-step-plan.md) by section, row id or ruling number; ruling numbers are that plan's current ones (section 9), not the older reviews'.

| Id | Severity | Disposition | Where the plan changed |
|---|---|---|---|
| RC2-01 | should | **Accepted.** Confirmed: `api/common.go:63` to `:65`, `api/decision.go:659`, `decision/read.go:617` to `:630` (`partyOf` strips the prefix), the two tests and `api-reference.md:88`. `principal:<handle>` becomes `actor:<handle>`; the pattern keeps its name, which holds neither word | 2.0a (grammar values); 2.0b (a row, and the later-slices table for 2c's `ticket.list` and `owed.list`); F27; the count's grammar values; ruling 28 |
| RC2-02 | should | **Accepted, with the rewrite rather than a stop.** Confirmed: `workflow/validate.go:31` lists `principal` among `WaitKinds`, and the 422 at `:153` lists them. A further fact decided it: the workspace module's check re-validates every stored config (`workspace/check.go:197`) and compares it with its last `config.changed` (`:191`), so a config left naming `principal` would fail `audit verify` under the new code. So the tool rewrites that one value at its exact path, in `workspace.config`, `config.changed`'s `$.config` and a proposal's body, and `check` counts such configs first. None of the four fixtures names it; a hand-built case covers it | 2.0b (a row; 2c's names); C7; P21; R8; 3.2 step 4; 3.9 `check`; section 4's allowlist carves `no_open_waits` out of configs; 7 `TestToolWaitKindInConfig`; ruling 28; owner item |
| RC2-03 | should | **Accepted.** Confirmed at `web/src/pages/approve/requests.ts:87` | W2: `connection.`, `person.` and `agent.` |
| RC2-04 | should | **Accepted.** Confirmed: `followup-world.json` holds the `machine.revoke` proposal whose body reason is "The machine is retired", and its `proposal.created` carries it. The allowlist is now an exact table of (table, column, path) and (event type, path), built from the schema's free-text columns (every TEXT column of the 16 SQL migrations) and a walk of every payload path in the four fixtures, covering every class the finding names: proposal reasons and body fields, decision, answer, entry, summary, wait and enrolment-request text, role labels everywhere they are stored, and handles in `idempotency.target` and `security_event.bucket`. It is checked against the oracle's statement of all four fixtures at contract stage 1, and `check` prints the owner's user-text counts by path before any conversion | Section 4 "Its allowlist is an exact table"; 3.9 `check`; 5.1 R6; 8 contract stage 1; 9 risk row; ruling 14 |
| RC2-05 | should | **Accepted, wider than listed.** Confirmed every site. The search also found `identity/machine_test.go:52` and `enrolment_test.go:237`, which expect a new token's `bt_m_`, and `httpapi/harness_test.go:57`'s `machineDead`, which the tree scan reads. Not-printed checks look for the issued token itself and any `bt_[a-z]+_` secret, never one letter; positive checks expect `c_`, `a_` and `bt_c_` | T3, T5, T10; 2.11's sentence on letter checks |
| RC2-06 | should | **Accepted, the second option.** Playwright 98 records what it saw to a file in the run's temporary directory, and `tools/namescan`'s `TestRecordedPages` scans it by fingerprint, so there is one matcher, not a TypeScript port. No user-text exception is needed there: the e2e world is seeded only from tracked source, which the tree scan keeps clean. `lib/problem.test.ts` asserts only the new keys | 7 Playwright 98, Vitest, `tools/namescan`'s other tests; ruling 11 |
| RC2-07 | should | **Accepted.** Confirmed: the converted `followup-configdir/credentials.json` would hold `connection` and `connection_token`, and neither scan read it. The tree scan now passes over exactly the four world files | 7 `TestNoOldNames`; 2.10 exclusions; ruling 11 |
| RC2-08 | should | **Accepted.** Confirmed: `PrincipalCreated` holds `kind` (`api/identity.go:190` to `:193`), and 21 stored `principal.create` answers across the four fixtures carry it. Ruled: the object key follows the operation R3 chose; a property the new schema removes is dropped; and the agent schemas carry no `kind` either (F16), as F8 for people | 2.4 R3 and "R3's schema table"; F16; 7 `TestToolResponseBodies`; rulings 3 and 6 |
| RC2-09 | should | **Accepted, with a different end for the files.** RT2-03 lets the owner choose a rollback after the point of no return, which puts every directory back from its `.bak`, so the files cannot go when new sessions start. Each owner deletes its own at the commit that records the cutover; the other session is asked in the last note, and its reply is recorded. Each `.bak` is written at 0600 | 5.2 "The `.bak` files"; 5.3 (the last note); 8 step 8; ruling 31 |
| RC2-10 | should | **Accepted.** Every line listed was confirmed in `proposals-step-plan.md`. The new column is `proposal.connection_id`, beside `proposed_connection_id`, with its index. The edits are made in the commit after this disposition's | 10 "R113's further edits", by line; [proposals-step-plan.md](proposals-step-plan.md) |
| RC2-11 | should | **Accepted.** Confirmed in `slice-2c-plan.md`, `slice-3-plan.md`, `slice-5-plan.md`, `github-plan.md` and the API reference. 2.0b gains a table of the names the design defines for later slices, with one split by meaning: slice 3's claim limits count agents only (`limits.agents`, `wip_agent`), while rate limits cover people too (`rate_actor`). The digest's `my_principal_claims` becomes `my_other_claims`, which names no kind. 2c, slices 3, 4 and 5 and the GitHub plan gain a footer line | 2.0b's later-slices table; T11; 10 (2c corrected, the later plans); ruling 29 |
| RC2-12 | nit | **Accepted.** Counted 52 Go guard descriptions of 357 (identity 28, proposal 6, decision 5, auth 3, and 10 more in six packages) and 2 web ones. L4's "whole set" claim is struck and `client/client.go:146` added; F14 says `PersonView`; the two stored-key readers join the contract commit; 2.1 states the derived names (OpenAPI tags, `Reissue` hints) | 2.0a; T12; L4; C4; F14; 8 contract commit; 2.1 |
| RC2-13 | nit | **Accepted.** *Host* throughout, and *VMs* for virtual machines (also `api-reference.md:995`) | 2.0b; F18; C4; L4; T11; ruling 16 |
| RC2-14 | nit | **Accepted** | 2.0b (the system actor; `member` as a key, not the access level); ruling 16 |
| RC2-15 | nit | **Accepted.** The exclusions table and ruling 25 now cite ruling 25 for `docs/phase-0/`, `docs/phase-1/review-log.md` and `spike/`, as a reading for the coordinator to rule | 2.10 exclusions; ruling 25 |

**What needs the owner.** None of these reverses an owner decision, so the coordinator can rule on all of them. One is for the owner to be told: if the owner's workflow configs name the wait kind `principal`, the conversion changes that value to `actor`, and the rehearsal's `check` gives the count first (RC2-02; ruling 28).
