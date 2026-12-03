# Hosting step results

This document records what the hosting step did, each check run with its result, and an R90 triage record for every failure. It follows the [hosting step plan](hosting-step-plan.md). Each stage adds its own section, in a commit of its own.

Runs are on one Apple laptop (arm64, macOS), with Go 1.27.1, shared with other sessions' heavy runs. Outside the Check phase and the review fix rounds, only light checks run (plan section 12, step 3): no `check-all` and no Playwright run. The owner's server on 8080, the design site on 8765, the owner's data, binaries and backups, launchd, the tunnel and its configuration were not touched.

## Plan

The plan turns the coordinator's stage 4 table (G4, G5, G8, G11, G13, G15), the section on agents on the owner's Windows computer and the security review's dispositions into a buildable, testable step. It is documents only.

| Commit | What |
|---|---|
| 87d9cb7 | `docs/phase-2/hosting-step-plan.md`: the Access service token file and `baton cf-access`; the headers on every client command, to one https server; the API hostname's block-list test, and the refusal of %-escaped API paths; plain Access refusals; the long-poll cap; Cloudflare's error pages; `cf-connecting-ip`; Linux and Windows builds; the README section; the confirmation's fake Access proxy; the owner's upgrade and Cloudflare steps |
| 592eb48 | The plan after its advisor review. A 401 means a held session has ended only when Baton sent it, so Access's 401 never makes `session end`, `session start` or `enroll` forget a live session (guard `cli_edge_401_kept`, PG13). `chooseCredential` returns the directory it opened, so a host that holds only its Access file sends the headers. `Response.Err` reads an edge answer plainly |
| 401c96e | The plan's 401 rule names the sign-in message above, not its own section |

This record is a commit of its own.

### What was read

- The coordinator's hosting plan, outside the repository: stage 4 (steps 14 to 17), sections 4, 5, 6 and 8, the Windows section and the record of what is live. Its Cloudflare study was read for Access's answers and the 125 s limit.
- The code at d2c7797:
  - `internal/cli`: `configdir.go`, `enroll.go`, `session.go`, `call.go`, `exit.go`, `serve.go`, `root.go`, `version.go`, the three lock files, and the tests' fake server;
  - `internal/client`: `client.go`, `ops.go` and `TestRetriesOnlyMarked`;
  - `internal/config/config.go`;
  - `internal/httpapi`: `credential.go`, `host.go`, `layers.go` and `huma.go`, and the forwarding-header tests;
  - `internal/feed`: `read.go` and `module.go`;
  - `internal/deps`, `internal/app` (the feed's wiring), `internal/registry/spec.go` (credential kinds) and `web/web.go` (the UI's embedding);
  - `go.mod`, which shows the pure-Go SQLite driver.
- The README's agent and security sections, and `docs/phase-1/api-reference.md`'s A3, A9 and A11.

### Checks

| Check | Result |
|---|---|
| `baton ops --json` (through `go run ./cmd/baton`), filtered for operations that take no Baton credential | Six: `setup.complete`, `auth.login`, `password.link_accept`, `connection.enroll`, `enrolment.request` and `enrolment.status`, as plan section 2.5 lists them. Every one but `connection.enroll` is under the block list |
| A scan of the plan and this record, after each commit, for the coordinator's real hostnames, tunnel and service names, the owner's name and handle, email addresses, absolute local paths, the two words the vocabulary rules forbid, and other projects' names | None found |
| `go build ./...`, `go vet ./...`, `gofmt -l .` on the tree at 592eb48 (401c96e changes one sentence of the plan) | Pass; `gofmt -l` prints nothing. These commits change no Go file, so this shows only that the tree builds as it did. They ran under another session's load (RT1) |
| `go test ./tools/namescan/`, which holds the history-note scan | Pass (10.5 s). `docs/phase-2/` is a dated record, outside the scan's scope (`DatedRecords`), so this shows only that the tree's product files pass as before |
| `GOOS=windows GOARCH=amd64 go vet ./...` and `GOOS=linux go vet ./...` | Not run. No Go file changed, and the load was over 100 when the step's documents were done. They start with the build's first Go commit (plan section 10, step 3) |

### The advisor's review

An advisor read the committed plan at 87d9cb7 against the code. Each of its three findings was checked in the code and taken in 592eb48:
1. **A session's record could be lost.** `newSessionEnd` (`session.go`, `case res.Status == http.StatusUnauthorized`) and `releaseHeld` take any 401 to mean the held session has ended, and remove `session.json`. Section 14 recommends the Access setting that answers 401 for a refused service token. With it, a wrong or expired token would have made `session end`, `session start` and `enroll` forget a session still live on the server. Plan section 3 now has a 401 mean "ended" only when it carries Baton's problem document, with guard `cli_edge_401_kept` and its tests (PG13).
2. **Headers missing before enrolment.** `chooseCredential` (`call.go`) returns no directory when it holds no credential, so a host with only `cf-access.json` would have sent no headers from `baton call`, and been told no token was stored. Plan section 2.3 now has it return the directory it opened.
3. **Raw HTML in messages.** `releaseHeld` quotes `res.Err()` directly, which for a proxy page holds up to 200 characters of HTML. Plan section 3 now has `Err()` return a short `*EdgeError` for an edge answer.

### R90 triage

| # | What | Kind | Evidence | Fix and re-run |
|---|---|---|---|---|
| RT1 | The light checks ran while another session's heavy build was going on | Tooling defect, in this stage's own wait command | The command waited up to 500 s for the one-minute load to fall under 8, then ran the checks whether or not it had. It printed `load at start: { 116.31 90.93 54.35 }`. At 16:30, `ps` showed several clang compilers and a virtualization process at about 670% CPU, both another session's | The checks were light (a build, a vet and a 10 s test, about a minute in all) and passed, so their results stand, and nothing was run again under that load. A wait now ends the command when its time runs out, with the checks not run, and the stage says so; it never falls through to them. The cross vets were left for the build (above) |

### Plan gaps

The plan settles thirteen gaps within itself (its section 15, PG1 to PG13) and asks for no ruling before the build. The review may send any of these to the coordinator:
- **PG2.** Access's sign-in exits 4 and its refusal 2. That is A11's own mapping of 401 and 403; a sign-in redirect exits 1 today.
- **PG3.** After a proxy's error page, a write is resent only when it carries an idempotency key, as A11 has it for `outcome_unknown`.
- **PG5.** Cloudflare's 429 page is retried like the error pages.
- **PG7.** Baton refuses a %-escaped `/v1/` path. The coordinator's table does not list it. The plan adds it because the block list is only as good as Access's and Baton's agreement on a path, and Go's router unescapes path segments.
- **PG8.** `golang.org/x/term` is a new module, for the hidden secret prompt. It has a cut line.

Two points of the coordinator's stage 4 the plan reads in a stated way:
- **The cap.** It answers the ordinary empty page, and the API's `wait` keeps its maximum of 600 (PG6). A change to `internal/api` would rewrite a file under `web/` through `scripts/gen-api.sh`.
- **The CLI's waits.** They do not rewrite `wait`. The server's cap is the one rule, and a 524 on a long-poll says to set it (plan section 4).

## Plan review

An adversarial review, security first, read the plan at 401c96e and returned fifteen findings: one blocker (H1), seven should-fix (H2 to H8) and seven nits (H9 to H15). This revision answers them. It is documents only.

The revision renumbers the plan's later sections. Its tests and guard cases, the order of work, the review, the confirmation, the upgrade, the Cloudflare steps, and the risks and gaps, sections 9 to 15 at 401c96e, are now sections 11 to 17. The record of the Plan stage above names them as they were then.

| Commit | What |
|---|---|
| ec73969 | `docs/phase-2/hosting-step-plan.md`, revised for H1 to H15: BAT-D29 (section 9) and G16 (section 10) join the plan; the web files the step changes are listed; the origin rule holds after a redirect with any HTTP client; `baton call --ca-file`; the prompt with echo off; the README's advice; the R114 text G8 makes untrue; and rulings RQ1 to RQ4 asked for |

This record is a commit of its own.

### Dispositions

| Finding | Severity | Disposition | Where in the plan |
|---|---|---|---|
| H1. The plan predates R142 and R143 | blocker | **Sections added; choices left to the coordinator and the owner.** Section 9 sets out BAT-D29: the constant, every text that gives the 200, C1 and H4 re-measured (expected about 2,281 for the row and 11,431 in all, against 12,288), and the golden-size tests. Section 10 sets out G16 with a threat model: the agents on the server's host run as its user, so no file mode keeps the builds from them, and a same-server checksum proves only transit. It gives three trust roots (A, the owner signs each upgrade off the server's host; B, the risk accepted; C, a step of its own) and recommends C with A. Whichever is chosen, it covers the downgrade refusal, the exact block-list exceptions, a streaming download outside `MaxBody` (builds measure 35 to 38 MB, against 32 MiB) that is never cached, the Windows rename-aside with its undo, and the refusal of a loopback server. Section 1's constraints and section 15's web check now list the web files. `TestAPIHostBlockList`'s rules 1, 3, 4 and 5 take more than one open route, and so does the README's sentence. README line 92 is rewritten. Section 17's "no rulings" is replaced by RQ1 to RQ4. G16's section has not been reviewed yet | Summary, status, sections 1, 2.5, 7, 8, 9, 10, 12 to 17 |
| H2. A caller's HTTP client can carry the Access headers through a redirect | should | **Fixed.** When the client keeps an Access token, `New` copies a caller's `http.Client` and forces `CheckRedirect` to `ErrUseLastResponse`. The guard's meaning and test gain the redirect case: a 302 to a TLS fake and on to a plain recorder, neither of which gets a request | 2.3, 11 |
| H3. `baton call` has no `--ca-file`, so several "sends neither" checks test nothing | should | **Fixed, by the first option.** `baton call --ca-file`, for a call with no credential held, stored nowhere (PG14). Every "sends neither" case checks that its server received the request. The http case uses a plain recorder on the port the token's https server names | 2.3, 14 (step 2) |
| H4. `internal/edgetest` and `tools/fakeaccess` fail `TestImportGraph` | should | **Fixed; placement asked of the coordinator (RQ3).** `allowed["internal/edgetest"] = {"api"}` and `toolExtra["tools/fakeaccess"] = {"edgetest"}`, and `clibuild` among the features with G16. `importgraph_test.go` joins the files touched. `go list`'s `.Imports` leaves out test files, so `internal/apitest`'s test import of `edgetest` needs no line | 2.6, 10.3, 14, 17 |
| H5. `cf-access set` at a terminal can show the secret | should | **Fixed, with one part declined.** The plan takes four parts. Detection by `term.IsTerminal`, not mode bits. Echo off before the first prompt, with both values read by `ReadPassword` and either prompt taking a bare value or a header line. Ctrl-C caught to restore echo. A pseudo-terminal test that pastes both lines at once. The README's `winpty` advice covers Git Bash. Declined: refusing a standard input that is neither a terminal nor a pipe. A file is a normal way to give the values, and `/dev/null` or `NUL` gives the empty-input refusal, which is already plain (PG18) | 2.2, 2.3, 8 |
| H6. The README's piping advice puts secrets in shell history | should | **Fixed.** The README says to use the prompt, and to pipe only from a secret store or from variables the environment already holds. It says never to type the secret into a command line or a pipeline, and names PSReadLine's history file and `$HISTFILE`. Stage 17 checks both for the Client Secret's first characters | 8, 16 |
| H7. The environment can steer and log the headers | should | **Fixed.** The plan's claims are scoped to Baton's own code. It states what Go reads: `os.UserConfigDir`'s variables, the proxy variables and Linux's certificate variables. The README's cloud section covers an egress proxy that decrypts TLS. The README says never to set `GODEBUG=http2debug`. Taken from the optional part: an Access client that builds its own transport speaks HTTP/1.1 only (PG15) | 2.1, 2.3, 8 |
| H8. R114: G8 makes doc, help and guard text untrue | should | **Fixed.** The package doc, `retryable`'s doc, `call.go`'s `Long`, `client_only_marked`'s meaning (narrowed to problem documents) and the README's and A11's row 6 are rewritten in present state. The README says agents on the server's host "use" loopback | 5, 8, 11 |
| H9. Name the decoded-path check and test an escaped `/v1` | nit | **Fixed.** The check is `isAPI(r.URL.Path) && strings.Contains(r.URL.EscapedPath(), "%")`. The test adds `GET /%76%31/auth/session` and `POST /v1%2Fauth%2Flogin`. Taken from the optional part: the refusal is recorded in the security-event stream as `path_escaped`. So the check moves to the start of the credential layer, the first that knows the client's address (PG16) | 2.5, 14 (step 8) |
| H10. The 403 message misleads for a wrong or revoked token, and says "the owner" | nit | **Fixed.** The block list moves into non-test code (`api.APIHostBlocked`, PG17). A 403 on a blocked path keeps its text. A 403 on any other path says Access's policy did not admit the token, with the sign-in's file-state fixes. Fixes name "whoever manages the Cloudflare account" | 2.5, 3 |
| H11. Interfaces that do not match the code | nit | **Fixed.** `Response.EdgeRetryable`, set by `Do`, for `exitCode`. `newClient(dir string, …)`, matching `heldCredential.dir`. `Edge.Location` resolved with `resp.Location()`. The claim that `ParseServer` normalizes is dropped, since `SameOrigin` ignores case and the default port. `go mod tidy` decides `// indirect` | 2.1, 2.2, 2.3, 3, 5 |
| H12. Formatting a `Client` shows the secret; the forged-header delete must ignore case | nit | **Fixed.** The client keeps `*Access`. `*Client` gains `String` and `GoString` naming its server only, which also stops `%+v` printing the bearer token it holds today. `once` skips `CF-Access-*` keys by `strings.EqualFold`, then sets the real headers. The tests format `*client.Client` and forge a lower-case key | 2.3, 2.4 |
| H13. Messages quote an unmeasured 125 s | nit | **Fixed by the first option.** No message quotes a number. Section 4 notes that the study says 125 s and other Cloudflare documentation 100 s, and that 90 is under both (PG19). No measurement is planned, since nothing depends on which is right | 4, 5, 14 |
| H14. Small inconsistencies; Windows tests on the owner's computer | nit | **Fixed.** The recipe builds six targets, macOS included. The light checks vet windows/arm64. The Ctrl-Z note is gone, since a console gets the prompt. The plan says "the build host" where tests run. At stage 17 the owner runs `cli.test.exe -test.run 'Lock|CFAccess|AccessHeaders'` on the Windows computer | 2.1, 7, 8, 12, 16 |
| H15. `cf-access remove` and the README's "never" list are incomplete | nit | **Fixed.** `remove` removes an open or damaged file too, exit 0. It and a replacing `set` say that this does not revoke the token in Access. The README adds "never Any Access Service Token" and "never Service Auth on `<host>`" | 2.2, 8 |

### Checks

| Check | Result |
|---|---|
| Three cross-builds without the UI at d2c7797 (`CGO_ENABLED=0 go build -trimpath`), to size a build for G16 | linux/arm64 35,032,639 bytes, darwin/arm64 36,273,922 and windows/amd64 37,687,808. Each is over `client.MaxBody`, which is 33,554,432 bytes. Built into the step's scratch folder outside the repository, not committed |
| `go build ./...`, `go vet ./...`, `gofmt -l .` | Pass; `gofmt -l` prints nothing. No Go file changed, so this shows only that the tree builds as before |
| `go test -count=1 ./tools/namescan/` | Pass (5.8 s). `docs/phase-2/` is a dated record, outside the scan |
| A scan of the plan and this record for real hostnames, the tunnel's and its service's names, the owner's name and handle, email addresses, absolute local paths, the two words the vocabulary rules forbid, and other projects' names | None found |
| The plan's section cross-references, after the renumbering | Each names the section it means |
| Load before the runs | 5.4 to 5.8. Another session's Playwright run was going on, and no clang, dotnet, cargo or Docker build was running |

### R90 triage

No check failed in this revision.

### Plan gaps

The revision settles six more gaps within the plan, PG14 to PG19:
- PG14, `baton call --ca-file`;
- PG15, an Access client speaks HTTP/1.1 and never follows a redirect;
- PG16, the %-escape refusal recorded;
- PG17, the block list in non-test code;
- PG18, a non-terminal read as a stream;
- PG19, no number for Cloudflare's time limit.

It also asks for four rulings before the build:
- **RQ1. BAT-D29's web files.** R114 needs `schema.d.ts`'s generated line, one comment in `web/src/api/queries.ts` and spec 25 to stop saying 200. R142 says "No web source changes", and the stage's instructions say no file under `web/` changes. The plan reads both as "no UI code".
- **RQ2. G16.**
  - Does it stay in this step or become its own? Recommended: its own.
  - The trust root, A or B, is the owner's. It turns on whether they approve a signature at each upgrade. Recommended: A.
  - The download as a registry file answer shared with slice 4.
  - The account page's drawing.
  - The label collision with the hosting plan's G16 (rate limits).
- **RQ3. The import graph's placements** for `edgetest`, `fakeaccess` and, with G16, `clibuild`.
- **RQ4. The step's web constraint.** Section 1 now lists the web files it changes, where the hosting plan's decision 6 had none.

## Build

One builder, on `hosting-step`, after `phase-2-build` was merged in with R142 to R144 (444bcec). It builds plan section 12's items 1 to 8 and this record (item 12). Items 9 to 11, G16, are not built: R144 made them the builds step. An earlier run of this stage committed items 1 and 2 and left item 3's code in the worktree uncommitted; this run read that code against the plan, ran its tests and its guard case, and committed it, and the checks below cover items 1 and 2 again.

| Commit | Item | What |
|---|---|---|
| c97afee | 1, G11 | `--trusted-proxy-header cf-connecting-ip`: one hop from a trusted proxy, nothing when it is missing, a list or on two lines; `TestOnlyTheConfiguredForwardingHeader` and `TestForgedForwardedForIgnored` gain section 6's rows |
| a9324ec | 2, G5 | `baton serve --max-poll-wait` (1 to 600, 600 by default): a longer wait is lowered and answers the empty page. Guard `poll_wait_cap`, `TestPollWaitCapped` on both engines, `TestMaxPollWaitFlag` |
| a2c073a | 3 | `internal/api/apihost.go`: `APIHostBlocked`, `APIHostOpen`, `BlockedOnAPIHost`, and `TestAPIHostBlockList` with its self-test; the README's Cloudflare section with the block-list paragraph the test reads |
| 008c180 | 3 | The %-escape refusal in the credential layer, recorded as `path_escaped`. Guard `api_path_unescaped`, `TestEscapedAPIPathRefused` on both engines |
| bcfe811 | 4 | The client: `Access` (no verb or JSON prints its secret, nor a `Client`'s bearer token), `SameOrigin`, the headers to one https origin, no redirect with any HTTP client, HTTP/1.1 for an Access client; `Response.Edge`, `EdgeError`, `EdgeRetryable`, G8's retries and `EdgeDelay`. Guards `client_access_origin`, `client_edge_retry`, `client_edge_unkeyed_write`, `client_edge_poll_524`; `client_only_marked` narrowed. A11's Retries line and `baton call`'s help |
| 4221882 | 5 | The CLI: `baton cf-access set`, `show` and `remove` (`internal/cli/cfaccess.go`), the terminal prompt with `golang.org/x/term`, `newClient` at the seven sites, `chooseCredential`'s directory, `baton call --ca-file`, the edge messages and exit codes (`internal/cli/edge.go`), the 401 rule in `newSessionEnd` and `releaseHeld`. Guards `cli_access_headers`, `cli_access_private`, `cli_edge_401_kept`. The README's and A11's exit-code rows. `gofmt` of bcfe811's `access_test.go` (RT2) |
| c9d42e3 | 6 | `internal/edgetest`, the fake of Cloudflare, Access and the tunnel, and `tools/fakeaccess`, its command with a control port; their places in `importgraph_test.go` as RQ3 rules; `TestAgentThroughAccessProxy` on both engines; the harness's `WithConfig` and `WithLog`, and its web client following the configured public URL (BG3) |
| 0118455 | 7 | BAT-D29: `ViewNotesChars = 400`; the notes' doc string and its two generated lines; the comments that gave the 200, the three web files R144 allows among them; `TestCurrentView`'s notes past the cut (RT5); appendix C1 and H4 re-measured |
| 33c8e93 | 8 | The README: *Behind a Cloudflare tunnel with Access* in full (plan section 8), *Builds for Linux, Windows and macOS* (section 7), and the quick start's and security notes' lines on slice 5. A3, A9, A11 and `baton call`'s help changed with items 1, 2, 4 and 5 |
| 318df8d | — | This record's draft, so that the six builds came from a clean tree |
| 82e5362 | 8 | The README gives the six builds' measured size, 35 to 39 MB |

This record is a commit of its own.

### Checks

| Check | Result |
|---|---|
| Items 1 to 3: `go test -count=1 ./internal/api ./internal/httpapi ./internal/feed ./internal/config` on both engines (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`, PostgreSQL 17), on the tree of 008c180 | Pass: api 3.0 s, httpapi 43.1 s, feed 34.1 s; config has no tests (its flags are tested in `internal/cli`). Load 1.2 at the start |
| Light checks on 008c180: `go build ./...`, `go vet ./...`, `gofmt -l` on the tracked Go files, `GOOS=windows GOARCH=amd64` and `GOARCH=arm64 go vet ./...`, `GOOS=linux go vet ./...`, `go test ./tools/namescan/` | Pass |
| Guard spot check: `api_path_unescaped` off (`-tags guardtest`, `BATON_GUARD_OFF`), `TestEscapedAPIPathRefused/sqlite` | Fails as it should: `/v1/%61uth/session` reaches `auth.session` (403 `human_only`) |
| Item 4 (bcfe811): light checks, with `GOOS=windows GOARCH=amd64 go test -c` of `internal/cli` and `internal/client`; `go test -count=1 ./internal/client ./internal/cli` on both engines | Pass: client 0.3 s, cli 11.7 s |
| Guard spot checks for item 4: `client_access_origin`, `client_edge_retry`, `client_edge_unkeyed_write`, `client_edge_poll_524` and the narrowed `client_only_marked`, each off with its test | Each test fails, as its guard case expects. With `client_access_origin` off, B, the plain recorder and the redirect's second server all receive the token's headers |
| Item 5 (4221882): light checks with both Windows test compiles (`GOARCH=amd64` and `arm64`); `go test -count=1 ./internal/client ./internal/cli ./internal/app` on both engines | Pass: client 0.5 s, cli 10.9 s, app 11.3 s (`TestImportGraph` with `golang.org/x/term`). Load 7.8 at the start, under another session's Playwright run |
| `TestCFAccessSetAtATerminal`, on this macOS host through `/dev/ptmx` | Pass: the dashboard's two lines in one write, and the two bare values, are stored and never shown; Ctrl-C in a child process whose controlling terminal is the pseudo-terminal exits 130, stores nothing and leaves echo on. With the interrupt handler's `term.Restore` removed by hand, the Ctrl-C case fails (echo stays off), so it tests the restore |
| Guard spot checks for item 5: `cli_access_headers`, `cli_access_private`, and `cli_edge_401_kept` with each of its three tests | Each test fails, as its guard case expects |
| Item 6 (c9d42e3): `TestAgentThroughAccessProxy` on both engines; then `go test -count=1 ./internal/apitest ./internal/app ./internal/edgetest ./tools/fakeaccess` on both engines; light checks with both Windows test compiles | Pass: the end-to-end test 25.7 s for both engines; apitest 44.6 s, app 12.4 s; edgetest and fakeaccess have no tests of their own. Load 7.1 and 5.8 at the starts. One earlier run of the end-to-end test, on SQLite alone, started at a load of 14 without waiting (RT4) |
| `tools/fakeaccess` by hand, in front of a throwaway loopback file server | A request without the token gets the 302 to the team's sign-in; a blocked path 403 with the token; a request with it is forwarded (200); `POST /fail` gives a 502 before and a 520 after forwarding, the upstream receiving the latter; `GET /log` lists each request without a token's value, and its standard output holds none |
| Item 7 (0118455): `go test -count=1 -v ./internal/ticket ./internal/decision ./internal/api ./tools/openapi` on both engines, before and after the change; `scripts/gen-api.sh` into the stage's scratch folder; light checks with both Windows test compiles | Pass, after RT5: ticket 165.3 s, decision 70.2 s, api 4.5 s, openapi 0.3 s. The generator changed exactly one line of `api/openapi.json` and one of `schema.d.ts`, and its own `tsc --strict` passed on the generated file; the two files were copied in from there |
| H4's script, taken from the appendix: as published, then with `"notes": t(400)` | As published it prints the appendix's figures exactly (2,081 for the header and summary, 10,737 in all). At 400: header and summary 2,281, total of parts 10,937, as one object 10,933. C1's row is 2,281 (2,300) and its total 11,431 (11,550 rounded, against 12,288); the overflow paragraph's 11,350 is 11,550. The script in the appendix, as committed, prints the new figures |
| The web's type check and unit tests | Not run: this worktree has no `node_modules`, and the build's instructions name no web check. The three web changes are two comments and the generated doc line, which `gen-api.sh` type-checked. The full check runs them, and spec 25, whose description assertions (at most 6.05 lines, and more than 5.95 at its cap) a 400-character list of one short item a line still meets |
| Item 8: `TestAPIHostBlockList` against the README as rewritten; `go test ./tools/namescan/`; light checks | Pass: the block-list paragraph keeps the shape the test reads |
| The README's recipe, taken from the README and run as written, on the clean tree of 318df8d (load 1.8) | All six build: linux/amd64 37,552,200 bytes, linux/arm64 35,061,103, windows/amd64 37,792,256, windows/arm64 34,936,832, darwin/amd64 38,548,736, darwin/arm64 36,361,698, so 35 to 39 MB (82e5362 corrects the plan's 35 to 38). `go version -m` on each: `vcs.revision=318df8d…`, `vcs.modified=false`, `CGO_ENABLED=0`, `-trimpath=true`. The darwin/arm64 build's `baton version --json` names the commit and its time, with no `modified`, and it runs `cf-access --help`. No build holds this host's home path, its user name or the worktree's path. `SHA256SUMS` is kept with the builds in the stage's scratch folder, outside the repository |
| Guard spot checks for the inherited items 1 and 2: `proxy_header`, `trusted_proxy` (each with section 6's new rows), `poll_wait_cap`, and `cli_exit_codes` with item 5's rows | Each test fails, as its guard case expects |
| The finished tree (82e5362 with this record): `go test -count=1` of every package the build touched, on both engines: `internal/client`, `cli`, `api`, `httpapi`, `apitest`, `app`, `ticket`, `feed`, `decision`, `config`, `edgetest`, `tools/openapi`, `tools/fakeaccess`, `tools/namescan` | Pass: client 0.5 s, cli 23.5 s, api 2.2 s, httpapi 94.8 s, apitest 88.2 s, app 33.7 s, ticket 228.0 s, feed 87.2 s, decision 143.0 s, openapi 2.7 s, namescan 9.1 s; config, edgetest and fakeaccess have no tests of their own. Load 7.5 at the start |
| `BATON_APITEST_REAL=1`, as `check-all` runs the API suite a second time, so that every world's lead signs in through `setup.complete` and its cookie comes back in `Set-Cookie`: `TestAgentThroughAccessProxy`, then the whole of `internal/apitest`, on both engines | Pass: 24.8 s, then 36.9 s. The harness's web client finds `__Host-baton_session` under the https public URL there too. Load 7.5 and 7.1 at the starts |
| Not run, as the build's instructions say: `scripts/check-all.sh`, the guard check as a whole, the drift check, Playwright, the soak and the demos | They are the Check phase's |
| A scan of the added lines of everything since the merge (444bcec), and of every untracked file, for real hostnames, the tunnel's names, the owner's name and handle, email addresses, absolute local paths, other projects' names and the two words the vocabulary rules forbid | Clean, after RT3's fix to the scan; `team.cloudflareaccess.com` and the fake's `%s.cloudflareaccess.com` are the stand-ins for `<team>` |

### BAT-D29's figures

The golden-size tests log the never-cut set of the current-state view. Each figure is the same on both engines.

| World | Never-cut at 200 | At 400 | Summary part at 200 | At 400 | Whole view at 400 (budget 16,384) |
|---|---|---|---|---|---|
| 2a, Latin | 4,329 | 4,529 | 2,212 | 2,412 | 16,090 |
| 2a, three-byte script | 9,493 | 10,093 | 4,996 | 5,596 | 16,232 |
| 2a, quote-heavy | 7,919 | 8,399 | 4,152 | 4,632 | 16,343 |
| 2a, control characters | 4,299 | 4,497 | 2,200 | 2,398 | 16,350 |
| 2b, with decisions in force (four worlds) | 4,426; 9,442; 7,897; 5,003 | the same | — | — | 5,167; 10,186; 8,638; 5,761 |

Every never-cut figure stays under the 12 KB bound (12,288), the largest the three-byte script's 10,093. The 2b worlds' figures do not move: their notes are under 200 characters.

**Every hit of the plan's grep** (`200 char`, `notes.*200`, `t(200)`, and `200-character` and `200 characters`) outside the dated records:
- **Changed, the notes' cut:** `internal/ticket/summary.go` (the constant); `internal/api/summary.go`'s doc on `SummaryView.Notes`, with `api/openapi.json` and `web/src/api/schema.d.ts` generated from it; the comments in `internal/api/entry.go` (`CurrentView`), `internal/ticket/slice2a_test.go` (`TestCurrentView`), `web/src/api/queries.ts` (`getSummary`) and `web/e2e/25-summary-first.spec.ts` (the at-cap world); appendix C1's row, total and overflow paragraph; H4's `"notes": t(200)`, its output and its run date.
- **Another limit, unchanged:** a decision's answer text and comment in the never-cut set, 200 each (`internal/api/decision.go`, `api/openapi.json`, `schema.d.ts`, H4's `"text": t(200), "comment": t(200)`); a decision option's trade-off (`decision.go`, `RaiseDecision.tsx`, spec p32); a finding's location (`internal/api/entry.go`'s `At`, `web/src/lib/entries.ts`, `internal/entry/fit_internal_test.go`); a reason (`entry.go`'s `Reason`, `internal/workflow/evaluate_test.go`, `internal/identity/size_test.go`, `web/src/pages/team/Connections.tsx`, the limits table's reason row); a proposal's diff values (`internal/api/proposal.go`); a ticket's title (C4's limits, `internal/ticket/size_test.go`, `web/src/pages/NewTicket.tsx`, `web/src/ui/TextField.tsx`, `docs/design/blend/index.html`); a claim's progress note and work pointer, an open item, a wait's condition and reason (the API reference's limits table and its section on progress, H4's `"note": t(200)`); a look's fragment (`docs/design/blend/decision-visuals.md`); `web/src/lib/workflow.test.ts`'s field limit; the review log's account of the decisions' 200-character quotes (`docs/phase-1/review-log.md`); SQLite's `busy_timeout(200)` in tests; the spike's copies; and text inside `internal/apitest/testdata`'s recorded worlds.

### R90 triage

| # | What | Kind | Evidence | Fix and re-run |
|---|---|---|---|---|
| RT2 | `gofmt -l` found `internal/client/access_test.go` unformatted after bcfe811 had committed it, though item 4's light checks had passed | Tooling defect, in this stage's light-check script | The script ran `gofmt -l` on `git ls-files '*.go'`, the tracked files only; the item's new files were untracked when the checks ran, and were added in the commit command | The script now formats the tracked and the untracked Go files. `gofmt -w` fixed `access_test.go` (two one-line closures) and `cfaccess_test.go` (a map's alignment), and the fix rides in 4221882. The light checks passed again |
| RT3 | The committed-file scan had not read item 4's new files, and printed a hit without failing the command | Tooling defect, in this stage's scan script | The script scanned `git diff HEAD`, which leaves out untracked files, and ran before item 4's `git add`; it always exited 0. After 4221882 it printed two lines holding `team.cloudflareaccess.com` | The script now also reads every untracked file and exits 1 on a hit. A scan of everything since the merge (444bcec) is clean. The two lines are the tests' stand-in for `<team>`, which must parse as a host name: no team name appears in the coordinator's notes at all, so the stand-in is no one's; the script allows `//team.cloudflareaccess.com/` |
| RT4 | The first run of `TestAgentThroughAccessProxy`, on SQLite alone, failed at its step 6: `400 validation_failed: after is 102, beyond PA's latest sequence number` | Product of this stage's test (a defect in the new test), and a slip in the run's timing | The test asked for `after` a hundred past the last head it had read; Baton refuses an `after` past the head. That run was started directly with `go test`, at a one-minute load of 14 under another session's Playwright run, instead of through the stage's waiting script | The test reads the head again just before the long-poll, and sets the proxy's cut only after that read. Every later test run went through the waiting script, which held one run for ten minutes while the load stayed over 8 and ran it once the load fell to 7.1; it passed on both engines |
| RT5 | `TestCurrentView` failed on both engines after `ViewNotesChars` became 400: `notes 300 characters, truncated false` | A plan gap, met as a test defect: plan section 9 says the cut test reads the constant and needs no change, but its fixture wrote 300 characters, which the 200 cut cut and the 400 cut does not | The check compares the view's notes with `ticket.ViewNotesChars` and wants `truncated`; the fixture's `strings.Repeat("n", 300)` was a number of its own | The fixture now writes `ticket.ViewNotesChars + 100` characters, so it follows the constant. The test passed on both engines, and the package's other tests with it |

### Plan gaps

Each is settled within the plan and the coordinator's rulings, and is open to the review:
- **BG1. The web files of BAT-D29.** The build's instructions say this is a Go-only step that changes no file under `web/`. R144 (RQ1) rules that BAT-D29's three web files may change: the generated line in `web/src/api/schema.d.ts`, one comment in `web/src/api/queries.ts`, and spec 25's expectation. R114 needs `internal/api/summary.go`'s doc string to say 400, and `scripts/check-api-drift.sh` then fails unless `schema.d.ts` is generated again. The build follows R144 for those three files and changes no other file under `web/`.
- **BG2. The 524 case of the end-to-end test** (plan section 11, step 6) uses the same server, whose cap is 2 s, with the fake's cut set to 1 s for that one long-poll (`Proxy.SetCut`), rather than a second server at 600. The CLI's session belongs to one server's URL, and a cut below the cap gives the same 524. The fake injects pages into "the next count admitted requests", as its control port's `count` says, rather than into a numbered one.
- **BG3. The harness.** The end-to-end test needs a public URL other than the loopback one the world listens on, the forwarding header and the cap, and the server's log. `internal/apitest` gains `WithConfig` and `WithLog`, and its web client sends the configured public URL's origin and the session cookie under the name that URL gives it (`__Host-baton_session` for https); with the default configuration nothing changes, as the package's own tests on both engines show. Plan section 2.6 does not list these files.
- **BG4. Echo at the prompt.** Plan section 2.2 has echo off before the first prompt. `golang.org/x/term` turns echo off only inside `ReadPassword`, which the command calls right after writing each prompt, so echo goes off a moment after the prompt appears, not before it. A paste answers the prompt it follows: `TestCFAccessSetAtATerminal` pastes the dashboard's two lines in one write once the first prompt shows, and the terminal shows neither value. Turning echo off sooner would take terminal code of the build's own for each system, which Windows could not test here.
- **BG5. `cf-access remove --json`.** Off a terminal the CLI prints JSON by default, and plan section 2.2 gives `remove` only its text. With JSON it prints `{"removed": …, "server": …, "file": …}`, the server only when the file named one.

**Beyond the plan, for the secret's sake.** `client.Access`, a `Client` (by value or pointer) and the CLI's file struct implement `fmt.Formatter`, so no verb prints the secret or a bearer token, not only `%v`, `%+v` and `%#v`; `client.Access` also marshals to JSON without it. A `Cf-Ray` value is quoted only when it is letters, digits and `-`, at most 64, so no message quotes whatever else a header holds. `TestAccessClientSpeaksHTTP1` shows an Access client speaks HTTP/1.1 to a server offering HTTP/2, where a client without one speaks HTTP/2.

## Full check

Plan section 12, step 4, on the finished tree: `scripts/check-all.sh` with `BATON_REQUIRE_PG=1` and `PG_BIN` naming PostgreSQL 17's `bin` directory; the cross vets and the Windows test compiles; and the six builds of section 7, with `go version -m` on each. The tree is 0cf6fff, the build's last commit, clean.

An earlier run of this stage ran the builds and `check-all` at 0cf6fff and ended before it recorded them. This run read that run's logs, then ran both again on the same commit. The record holds both runs:
- **Run 1** passed every step of `check-all`.
- **Run 2** stopped at Playwright on PostgreSQL: 472 passed and 1 failed, p19's enrol test on the phone project. That failure is a race in the spec. It predates this step, and its fix is under `web/`, which this step does not change (FT1, FG2).
- The failed step and every step after it were then run by hand with `check-all`'s own lines: each passed, Playwright on PostgreSQL with 473 passed.

No check found a fault in the hosting step's code, and no code changed. The logs, the builds, their `SHA256SUMS` and the failure's trace are kept in the stage's scratch folder, outside the repository.

| Commit | What |
|---|---|
| — | No fix: FT1's fix is outside this step (FG2) |

This record is a commit of its own.

### Checks

Both runs were on this Apple laptop (arm64, macOS, 16 cores) with Go 1.27.1, the screen kept awake (`caffeinate -dims`), and PostgreSQL 17 through `scripts/with-postgres.sh` on a free port. Run 1's log gives its start load: 3.58 over one minute and 8.17 over five, falling. Run 2's `check-all`, the repeats and the hand-run steps each started only after the load had stayed under 8 for a minute, with no heavy build and no other browser test above one core in `ps`. When run 2's builds started, another session's small browser test was running: one Chromium, using under half a core.

| Check | At | Result |
|---|---|---|
| The README's recipe as written, on the clean tree, with `web/dist` holding only `.keep` (run 1, 2026-10-26) | 0cf6fff | All six build: linux/amd64 37,552,200 bytes, linux/arm64 35,061,103, windows/amd64 37,792,256, windows/arm64 34,936,832, darwin/amd64 38,548,736, darwin/arm64 36,361,698. That is 35 to 39 MB, as the README says. `go version -m` on each: `vcs.revision=0cf6fff…`, `vcs.modified=false`, `CGO_ENABLED=0`, `-trimpath=true` |
| The same recipe (run 2, 2026-10-27), with `web/dist` holding the UI that run 1's `check-all` built from this commit | 0cf6fff | All six build, with the UI embedded: linux/amd64 38,903,856 bytes, linux/arm64 36,437,511, windows/amd64 39,142,400, windows/arm64 36,286,976, darwin/amd64 39,900,496, darwin/arm64 37,732,306. That is 36 to 40 MB, about 1.35 MB more each. `go version -m` on each as above, still `vcs.modified=false` (FG1) |
| Each run's darwin/arm64 build: `baton version --json`, and `baton cf-access --help` | 0cf6fff | The version gives the full commit and its time (2026-10-26T22:57:24Z), `go1.27.1`, `darwin` and `arm64`, with no `modified`. `cf-access --help` exits 0 |
| Each build of each run, searched for this host's home path, its user name and the worktree's name | 0cf6fff | None of the twelve holds any of them |
| `git status --porcelain` after the builds | 0cf6fff | Empty: git ignores `dist/`, and the builds were moved to the stage's scratch folder |
| `go build ./...` and `go vet ./...`; `go vet ./...` again with `GOOS=windows GOARCH=amd64`, `GOOS=windows GOARCH=arm64`, `GOOS=linux GOARCH=amd64` and `GOOS=linux GOARCH=arm64`. Each vet reads the test files too, `pty_linux_test.go` among them | 0cf6fff | Pass, in both runs |
| The Windows test compiles: `GOOS=windows GOARCH=amd64 go test -c ./internal/cli ./internal/client`, and the same with `GOARCH=arm64` | 0cf6fff | Pass, in both runs: `cli.test.exe` and `client.test.exe` for each architecture |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh`, run 1, started 2026-10-26 | 0cf6fff | **Every step ok, exit 0, in 3,607 s** |
| The same, run 2, started 2026-10-27 at a load of 3.06 (2.17 over five minutes) | 0cf6fff | **Exit 1 after 3,150 s.** Every step before Playwright on PostgreSQL passed. That step had 472 passed and 1 failed (FT1) |
| p19 alone, 30 times, on the phone project on PostgreSQL (`--repeat-each=30`), against a binary built from this tree with the same UI, at a load of 4.4 | 0cf6fff | 59 passed, 1 failed: the enrol test, the same way as in run 2 (FT1) |
| The failed step and every step after it, by hand with `check-all`'s own lines and its environment: Playwright on PostgreSQL, the eight demos, the two soaks and the names check | 0cf6fff | Every step ok. Playwright on PostgreSQL: 473 passed in 420 s, p19 among them on both projects. Each of the eight demos: "demo passed". Each soak passed 1,000 rounds: 17,837 requests on SQLite and 17,756 on PostgreSQL. The names check exits 3 with no list, which `check-all` counts as its usual warning. `git status --porcelain` was empty after |
| `go test -count=1 -run TestCFAccessSetAtATerminal -v ./internal/cli`. `check-all`'s `go test` prints no skips, and the guard check counts only PostgreSQL ones, so this shows the test runs on this host rather than skipping | 0cf6fff | Pass: its three cases, the two bare values, the dashboard's two lines, and Ctrl-C at the first prompt, each run, with no skip |
| The build stage's committed-file scan over the added lines of everything since the merge (444bcec). It looks for real hostnames and the tunnel's names, the owner's name and handle, email addresses, absolute local paths, and the two words the vocabulary rules forbid | 0cf6fff | Clean |
| The files the step changes under `web/` since the merge | 0cf6fff | Exactly R144's three: `web/src/api/schema.d.ts`, `web/src/api/queries.ts` and `web/e2e/25-summary-first.spec.ts` |

**`check-all` at 0cf6fff.** Each step, in both runs, and the steps run by hand after run 2's failure:

| Step | Run 1 | Run 2 |
|---|---|---|
| gofmt and go vet | ok, 0 s | ok, 0 s |
| with-postgres.sh self-test | ok, 2 s | ok, 2 s |
| go test -race on both engines: every package passes, and no PostgreSQL subtest skips. Among them are `internal/client`, `internal/cli`, `internal/apitest` (`TestAgentThroughAccessProxy`), `internal/httpapi`, `internal/feed`, `internal/ticket` and `tools/namescan` (`TestNoHistoryNotes`) | ok, 502 s | ok, 503 s |
| API suite on the real operations, both engines, with `TestAgentThroughAccessProxy` among them again | ok, 251 s | ok, 246 s |
| guard check: 946 cases in 24 packages, each as expected | ok, 1,720 s | ok, 1,420 s |
| API drift: none | ok, 4 s | ok, 2 s |
| web: npm ci, the type check, Vitest (52 files, 471 tests), the build, and the UI's 102 guard cases | ok, 54 s | ok, 52 s |
| build baton with the UI | ok, 1 s | ok, 1 s |
| name scan of the built bundle | ok, 0 s | ok, 1 s |
| Playwright: install the browsers | ok, 1 s | ok, 0 s |
| Playwright on SQLite: 473 passed | ok, 250 s | ok, 244 s |
| name scan of the recorded pages | ok, 1 s | ok, 1 s |
| Playwright screens on SQLite: 60 passed | ok, 179 s | ok, 180 s |
| Playwright on PostgreSQL | ok, 473 passed, 444 s | **failed**, 472 passed and 1 failed (FT1), 498 s; by hand: ok, 473 passed, 420 s |
| slice 1 demo, on SQLite and on PostgreSQL | ok, 3 s and 3 s | by hand: ok, 3 s and 3 s |
| slice 2a demo, on SQLite and on PostgreSQL | ok, 3 s and 4 s | by hand: ok, 3 s and 4 s |
| slice 2b demo, on SQLite and on PostgreSQL | ok, 21 s and 21 s | by hand: ok, 20 s and 21 s |
| slice 2b follow-up demo, on SQLite and on PostgreSQL | ok, 14 s and 14 s | by hand: ok, 14 s and 14 s |
| soak on SQLite: 1,000 rounds | ok, 61 s: 17,897 requests, 7,386 commits | by hand: ok, 59 s: 17,837 requests, 7,322 commits |
| soak on PostgreSQL: 1,000 rounds | ok, 53 s: 17,712 requests, 7,468 commits | by hand: ok, 54 s: 17,756 requests, 7,499 commits |
| names check | ok, 1 s, with its usual local warning: no list of names is available here, which the owner waived | by hand: ok, 1 s, with the same warning |

**The step's guards in the guard check.** In both runs, each of plan section 11's thirteen guards fails with its guard off, on the engines the plan gives. That is nineteen rows each run:
- `client_access_origin`, `cli_access_headers` and `cli_access_private`;
- `cli_edge_401_kept`, with each of its three tests;
- `api_path_unescaped` and `poll_wait_cap`, on SQLite and on PostgreSQL;
- `client_edge_retry`, `client_edge_unkeyed_write` and `client_edge_poll_524`;
- the existing `proxy_header` and `trusted_proxy`, on both engines with section 6's rows, `cli_exit_codes`, and the narrowed `client_only_marked`.

**`ok*` cases.** Each run marks the same 6 cases `ok*`: each fails as expected, but its first failure is a 500 or a panic. They are `read_detach` (SQLite), `text_validation` (PostgreSQL), `supersede_once` (both engines) and `code_reissued` (both engines). These are the guards the look and rename steps' full checks marked, and none is the hosting step's.

**What the full check settles from the build.** The build left two checks to this stage:
- the web's type check and unit tests;
- spec 25 at the 400-character cut (BAT-D29).

Both pass in each run. The type check and Vitest pass in the web step. Spec 25's cases pass in every Playwright run on both engines: every block at its cap in Latin and in a three-byte script, the 200-entry worlds, and 2,000 entries within 1 s and 16 KB.

### R90 triage

| # | What | Kind | Evidence | Fix and re-run |
|---|---|---|---|---|
| FT1 | Run 2, Playwright on PostgreSQL, phone: p19's "Enrol an agent with propose confirms once before the code is shown" waited 5 s for `permission-confirm` after Add connection, and it never appeared | Tooling defect, in the spec: a race older than this step. `web/e2e/p19-permissions.spec.ts` last changed at 2282589, and the dialog (`web/src/pages/team/Connections.tsx`, `AddConnectionDialog`) at 323f207. This step's changes under `web/` are R144's three files, none of them the dialog or p19. On the server, every request gains only the credential layer's check of the path for a %-escape, and the members read is unchanged | **The click came first.** In the failure's trace, Add connection was clicked about 340 ms into the page, and `GET /v1/workspaces/PA/members` answered at about 385 ms. **The code.** `AddConnectionDialog` chooses the first agent member in an effect only once that list has loaded. Until then `handle` is empty, so `onSubmit` returns without a confirmation and without a message (no field shows an error for an empty agent). The snapshot at the timeout shows the form with `coord-1` chosen by then, `box-p` and propose ticked, and no confirmation. **The other spec.** Spec 10 waits for the Agent field to read `impl-1` before Add; p19 does not wait. **The repeats.** p19 alone, 30 times on the phone project on PostgreSQL, failed once the same way, with Add clicked at 348 ms and the members list answering at 385 ms. The test passed in run 1 on both engines and both projects, and in run 2 on SQLite and on desktop PostgreSQL | **Not made here:** the fix is under `web/`, outside this Go-only step (FG2). The proposed fix: before Add, p19 waits for the Agent field to read `coord-1`, as spec 10 does. **A product observation for the UI's owner, not a claim of a defect:** pressed before the agent list loads, Add does nothing and says nothing; it could be held until the list loads, or say so under Agent. **Re-run:** the failed step and every step after it, by hand (above): Playwright on PostgreSQL passed, 473 tests with p19 on both projects among them, and then every later step passed |

### Plan gaps

- **FG1. A build with the UI.** Settled within the plan; open to the review. Plan section 7 sizes only a build without the UI, at 35 to 38 MB, and the README gives the measured 35 to 39 MB. Run 2's builds embed the UI and are 36 to 40 MB. The recipe's `git status --porcelain` and `vcs.modified` cannot see `web/dist`, which git ignores. So a build's commit does not say which UI it embeds. Section 7 and the README tell a builder to run the UI's build first for a binary that serves people. The hosts this step serves run agents and need the build without the UI. This step changes nothing here. The builds step, which serves builds to hosts, may want to say which UI a build holds.
- **FG2. R90's fix at the cause, and the Go-only rule.** For the coordinator. FT1's cause is a one-line wait in `web/e2e/p19-permissions.spec.ts`. The step's instructions say it changes no file under `web/` beyond R144's three. Who makes the fix, and whether a `check-all` end to end follows it on this branch, is the coordinator's call. Until then, every step of `check-all` has passed on 0cf6fff, across run 1 and the steps run by hand after run 2.

### Next

The review rounds of plan section 13 can start from this record's commit, once the coordinator rules on FG2.

### FT1's fix (coordinator, R151)

| Commit | What |
|---|---|
| 663ac4d | `web/e2e/p19-permissions.spec.ts` waits for the Agent field to read `coord-1` before Add connection, as spec 10 waits for `impl-1` |

Check: p19 with `--repeat-each=30` on phone with PostgreSQL, against the full check's build at 0cf6fff: 60 of 60 passed (log in the step's work directory under `check/p19-fixed-pg.log`). The silent Add connection is filed as BAT-22 for the next step that touches Team.

## Review round 1

The first review of the built step raised eleven findings: two shoulds, S1 and S2, and nine nits, N1 to N9. None was a blocker. This round fixed both shoulds at their causes, each with tests that fail without the fix. It fixed seven nits as well. N6 was fixed on a corrected premise, and N9 needed no change, though its optional assertion was added. The scripts, logs, drives and the clone the recipe was checked in are kept outside the repository, in the step's work directory for review fix round 1. Light checks ran outside `check-all`, through the build stage's waiting script, which holds a run while the load is over 8 or a heavy build is in `ps`.

| Commit | What |
|---|---|
| f324935 | **The client.** S2: `retryAfter` reads `Retry-After` as digits only, as RFC 9110's delay-seconds is, and reads a delay too large for a `time.Duration`, or for any integer, as the longest whole-second wait one holds (`maxDelay`). `retry_after_ms` is bounded the same way. `Do`'s budget check is `d > maxWait - waited`, which cannot wrap. S1: `TestSameOrigin`, and a case of `TestAccessHeadersOnlyToTheirOrigin` with a token for `https://localhost:P` and a client for `https://127.0.0.1:P`. N9: the plain http case checks that `New` holds no token. N1 and N2: `EdgeError` reads any other answer as "not an answer of Baton's API", and names a refusal as Cloudflare's. N3: `ShownClientID`, used by `Access`'s `String`, `GoString` and JSON |
| 5f676ab | **The CLI.** N1: its own message for any other answer that is not Baton's. N2: a 403 page on a path the API hostname does not block names Access's policy or a Cloudflare firewall rule, and the Cf-Ray id. N7: an unknown outcome of `baton session end` says to run it again. N3: `cf-access set` and `show` show a Client ID not ending in `.access` only by its length, and `set` says why. N4: UTF-16 input refused by name, a line on stderr when standard input has not ended within a second, and a PowerShell pipe in `set`'s help. N8: a command that only groups others exits 1 given none or a mistyped one (`TestGroupingCommandsNeedOne`). S1 at the CLI: a token for localhost and a call to 127.0.0.1 on the same port, and the plain http case on the token's own port |
| 0b5b37a | **N6.** `httpapi.Routes` lists every pattern `httpapi.New` mounts, from the same mux. `TestAPIHostBlockList` checks that the routes served beside the registry's operations are exactly the four forms of the API's description and `/`, the not-found answer |
| 736482d | **The README and A11.** The build recipe runs in a subshell that stops on a tree with changes, and uses `sha256sum` where there is one (N5). The block-list paragraph names the description's four forms, and the routes the test sees (N6). The Client ID shown by its length (N3), PowerShell's pipe and UTF-16 input (N4), and the exit codes of a 403 page and of any other answer that is not Baton's (N1, N2), in the README and in A11's exit-code table |

This record is a commit of its own.

### The findings

| Finding | Severity | Disposition |
|---|---|---|
| S1 | should | **Fixed** (f324935, 5f676ab), as the finding proposes. `TestSameOrigin` checks 19 pairs, each both ways. Host case is ignored. A missing port is 443 for https and 80 for http. The same port on another host differs, as do the same host and port over another scheme, and a trailing dot; empty, schemeless and unparseable URLs are never the same origin. The new client case gets the request at 127.0.0.1 with neither header. At the CLI, a token stored for `https://localhost:P` sends neither header on a call to `https://127.0.0.1:P`. The plain http case now runs on the port named in the token's https server. **Mutation:** with `strings.EqualFold(ua.Hostname(), ub.Hostname()) &&` removed from `SameOrigin`, `TestSameOrigin`, the new client case and `TestAccessHeadersOnEveryCommand` each fail. With guard `client_access_origin` off, the new case fails beside the three other "neither" cases |
| S2 | should | **Fixed** (f324935) at all three sites that converted a wait: `edgeDelay`'s `Retry-After`, `retryDelay`'s, and `retryDelay`'s `retry_after_ms`, which wrapped the same way. **Before the fix**, the new rows failed: `TestEdgeErrorsRetried` with `200 after 2 requests, waits [-2562047h47m16.709551616s]`, and `TestRetryWaitBounded` with `status 200, 2 requests, waits [-1ms]`. **The rows:** `Retry-After` 9223372037, 99999999999999 and 99999999999999999999999 on a 429 page are each the answer at once, after one request and no wait, with `NotRetried` set. A 502 then a 429 asking 9223372036 s waits 1 s once, then answers the 429 with `NotRetried`: without the subtraction, the sum would wrap. `retry_after_ms` at the largest int64, and `Retry-After` 9223372037 on a problem document, are the answer at once too. **Driven:** the reviewer's drive6 scenario against this round's build. With `Retry-After: 9223372037`, the CLI exits 6 in 0.03 s after one request, saying `(not retried: waiting 2562047h47m16s more would pass the client's 30s retry budget)`. 99999999999999 is the same. With `Retry-After: 1`, the CLI exits 6 in 3.05 s after four requests 1 s apart |
| N1 | nit | **Fixed** (f324935, 5f676ab). The CLI says `<server> answered GET /v1/tickets/PA-7 with 404 Not Found through Cloudflare (Cf-Ray …), not with a problem document, as Baton's API answers. Fix: check --server, which must be Baton's own origin, and that the tunnel's route, or any proxy in front of Baton, passes /v1/ to it`. It exits 1, as before. Without a Cloudflare marker, "through Cloudflare" is left out. `EdgeError` reads `GET /v1/tickets/PA-7: 404 Not Found through Cloudflare, not an answer of Baton's API, Cf-Ray …`. Rows in `TestEdgeMessages` (Cloudflare's 404, a proxy's 400) and `TestEdgeError` |
| N2 | nit | **Fixed** (f324935, 5f676ab), with the token fix kept. `Cloudflare refused GET /v1/workspaces at <server> (403, Cf-Ray …) before Baton saw it: Access's policy for the API hostname did not admit this host's service token, or a Cloudflare firewall rule blocked the request; whoever manages the Cloudflare account can look up its Cf-Ray id to see which. Fix: …`. Without a Cf-Ray, the lookup clause is left out. A 403 on a blocked path keeps "Cloudflare Access refused" and its own fix. `EdgeError` calls a refusal "Cloudflare's refusal". The README's and A11's exit-2 rows say the same |
| N3 | nit | **Fixed** (f324935, 5f676ab). `client.ShownClientID` shows a Client ID in full only when it ends in `.access`. Otherwise it shows `<hidden: N characters, not ending in .access>`, with no leading characters: such a value may be the secret, and no output shows any part of a line of standard input. It is used by `client.Access` (`String`, `GoString`, JSON), by the CLI's file struct, and by `set` and `show` in text and JSON. In that case `set` adds: `Its Client ID does not end in .access, as Cloudflare's do, so it is not shown: if the Client Secret came first, store the two again, the Client ID first.` Nothing is refused for lacking the suffix, so the plan's "no other format check" stands. **Tests:** `TestCFAccessSet` gains the swapped pair whose second line lacks `.access`. It is stored as given, exit 0, and neither line appears in `set` or `show`, in JSON or text. `TestAccessSecretNeverShown` gains that input, a swapped `client.Access` and a swapped file struct. `TestAccessNeverFormatted` gains a swapped `Access`. Each fails before the fix, showing the secret |
| N4 | nit | **Fixed** (5f676ab, 736482d). **PowerShell.** The README and `set`'s help pipe `$env:CF_ID, $env:CF_SECRET \| baton.exe cf-access set --server …`. The README also gives `(Get-Secret cf-id -AsPlainText), (Get-Secret cf-secret -AsPlainText) \| …`, and says that without `-AsPlainText` the pipe carries the words `System.Security.SecureString`. **UTF-16.** Input that starts with a UTF-16 mark, or holds a NUL byte, is refused with `standard input is UTF-16, as Notepad's "Unicode" and Windows PowerShell's > write a file: give the two lines as UTF-8 or ASCII; nothing was stored`. Rows cover both byte orders and no mark. **The hint.** When standard input is not a terminal and has not ended within a second, stderr gets one line: `baton: reading the Client ID and the Client Secret from standard input until it ends. It is not a terminal, so anything typed there is shown: press Ctrl-C, then pipe the two values from a secret store, or in Git Bash run winpty baton.exe cf-access set`. The line does not wait on stderr being a terminal: under mintty without `winpty`, Go sees all three handles as pipes, so the reviewer's condition would never hold where it is needed. A pipe from `printf` ends at once and gets no line; the test of valid input checks stderr is empty. **Untested here:** the PowerShell lines, since this Mac has no `pwsh`. They rest on PowerShell sending each string piped to a native command as one line; the owner's Windows computer runs them when the step is confirmed there |
| N5 | nit | **Fixed** (736482d). The recipe runs in `( set -e; … )`. A tree with changes stops it before any build, with `the tree has changes: build from a clean checkout`. The subshell, rather than a bare `exit 1`, keeps a pasted recipe from closing the person's shell. The checksum uses `sha256sum` where `command -v` finds it, else `shasum -a 256`. **Checked** in a fresh clone at 736482d, with the recipe taken from the README. With a stray file, bash and zsh each print the refusal, exit 1 and build nothing, and the zsh that sourced it carries on. On the clean tree, all six build in 14 s: 34,956,288 to 38,561,824 bytes, still the README's 35 to 39 MB. Each has `vcs.revision=736482d…` and `vcs.modified=false`. `SHA256SUMS` was written by `/sbin/sha256sum`, which macOS has. The darwin/arm64 build runs `version` and exits 1 on a bare `cf-access`. No build holds this host's home path or the worktree's name |
| N6 | nit | **Fixed** (0b5b37a, 736482d), on a corrected premise. The finding says the routes served outside the registry are `/v1/openapi.json` and `/v1/openapi.yaml`. The walk finds four: Huma also serves `/v1/openapi-3.0.json` and `/v1/openapi-3.0.yaml`, the description downgraded to OpenAPI 3.0. All four take no credential, hold no data and are not blocked. The test now pins all four, and the README names them. `httpapi.Routes` builds the same mux `New` serves (`newRouteMux`), recording each pattern. The test checks that the patterns beside the registry's operations are exactly the four and `/`, and that the counts add up. **Mutation:** a hand-mounted `GET /v1/made-up` fails it with the list. `internal/app` mounts `/healthz` and `/readyz` outside `/v1/`. The API hostname's tunnel route passes only `^/v1/`, so `httpapi`'s routes are every route that host serves |
| N7 | nit | **Fixed** (5f676ab). An error page on `POST /v1/sessions/{id}/end` ends: `Whether it took effect is unknown, so it was not sent again. Fix: run baton session end: if the session has already ended, Baton's 401 clears the record here`. `TestEdgeMessages` drives it and checks `session.json` is kept. With `--replace`, the same sentence appears inside `releaseHeld`'s `<dir> holds session …, which may still be live: …`, where it holds as well |
| N8 | nit | **Fixed** (5f676ab), CLI-wide now, since it is one function. `needSubcommand` covers the five commands that only group others: `admin`, `audit`, `cf-access`, `seed` and `session`. With none of their commands, they exit 1 with `baton cf-access needs a command: remove, set or show (baton cf-access --help says more)`. With a mistyped one, they exit 1 with `unknown command "sett" for baton cf-access: it takes remove, set or show`. `baton cf-access sett --server …` exits 1 on cobra's `unknown flag: --server`. `--help` still exits 0. No script, demo or test runs a grouping command bare |
| N9 | nit | **No change needed**, as the finding says. The optional assertion is added (f324935): `New` with an http base and a token for https on the same host and port holds no token. The https check in `once` stays as the second lock |

### Checks

| Check | At | Result |
|---|---|---|
| The new and changed tests against the code before each fix: the fix's files from HEAD, the tests from the working tree | before f324935 and 5f676ab | S2's rows, N1's and N2's rows, N3's cases and S1's mutation each fail as listed above |
| Light checks: `go build ./...`; `go vet ./...` natively and with `GOOS=windows` (amd64 and arm64) and `GOOS=linux`; `gofmt -l`; the Windows test compiles of `internal/cli` and `internal/client`; `go test ./tools/namescan/` | 736482d's tree | Pass |
| `go test -count=1` of `internal/client`, `internal/cli`, `internal/api` and `internal/httpapi` on both engines through `scripts/with-postgres.sh` (load 7.69 at the start) | 736482d's tree | Pass |
| `TestAgentThroughAccessProxy` on both engines: the real CLI through the fake Access proxy, which pipes into `cf-access set` and reads the refusal messages | 736482d | Pass: SQLite 12.3 s, PostgreSQL 13.8 s |
| Guard spot checks, `-tags guardtest`: `client_access_origin`, `client_edge_retry`, `cli_access_headers`, `cli_access_private` and `cli_exit_codes`, each off with its test | 736482d's tree | Each test fails, as its guard case expects |
| S2 driven through the reviewer's probe, and the recipe in a fresh clone (N5) | 736482d | As tabled under the findings |
| The committed-file scan over the round's added lines | 736482d | Clean |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh`, started 2026-10-27 07:45:50 at a load of 3.41 (5.05 over five minutes) | 736482d | **Every step ok, exit 0, in 3,802 s.** Below |

**`check-all` at 736482d**, step by step:
- gofmt and go vet, and the with-postgres.sh self-test: ok.
- `go test -race` on both engines: ok in 710 s. Every package passes with no PostgreSQL subtest skipped, among them `internal/client` (47), `internal/cli` (142), `internal/api` and `internal/apitest`.
- The API suite on the real operations, both engines: ok in 340 s.
- The guard check: ok in 1,684 s. All 946 cases in 24 packages were as expected, among them `client_access_origin`, `client_edge_retry` and `cli_access_headers` with the tests this round extends. 7 cases are marked `ok*`: the full check's six, and `read_detach` on PostgreSQL. Its test failed as expected, and its first failure this time was the cancelled read's 500, as it is on SQLite in every run. None of the seven is this step's guard.
- API drift: ok. The web step: ok, with Vitest's 52 files and 471 tests. The build with the UI, and the bundle's name scan: ok.
- Playwright: 473 passed on SQLite, 60 screens on SQLite, and 473 passed on PostgreSQL. The recorded pages' name scan: ok.
- The eight demos: each ok.
- The soaks: 1,000 rounds each, 17,892 requests on SQLite and 17,724 on PostgreSQL.
- The names check: ok, with its usual warning that no list of names is available here.

`git status --porcelain` was empty after.

### R90 triage

| # | What | Kind | Evidence | Fix and re-run |
|---|---|---|---|---|
| RR1 | Two ad hoc check loops gave false readings. The grouping-command loop passed `cf-access sett` as one argument, and the guard loop reported `[setup failed]` for every row | Tooling defect, in this round's own one-line loops | Both loops ran under zsh, which does not split an unquoted `$a` or `set -- $g` into words as bash does | Both ran again under `bash -c`. They gave the readings tabled above, and the stage's scripts are bash scripts already |
| RR2 | The first run of the new N3 case failed: `set's text` held JSON | Product of this round's test: it read the outputs list at the wrong index | The list keeps stdout and stderr for each of `set` and `show`, in JSON and then text; `set`'s text stdout is the fifth entry, not the third | The index is 4; the case passed, and it fails against the code before the fix |

`check-all` itself had no failure.

### Plan gaps

Each is settled within the plan and the review's findings, and is open to the next review. As in the build, the plan stays as written, and these record where the step now differs from it:
- **RG1. Section 3's message table.** The 403 on a path the API hostname does not block now names Access's policy or a Cloudflare firewall rule (N2). Any other answer that is not Baton's, which the table does not list, has a message of its own (N1). An error page on `session end` has its own fix (N7).
- **RG2. Section 2.2's output rule.** `set` and `show` name the Client ID by design. A Client ID that does not end in `.access` is now shown only by its length, so that no output shows any part of a line of standard input, even with the lines swapped (N3). The rule of no other format check stands.
- **RG3. Section 2.5's description route.** The section names `GET /v1/openapi.json` as allowed. Huma serves the description in four forms, and the test now walks every route served (N6).
- **RG4. Section 2.3's case lists** gain a same-port case: another host on the token's port, in `TestAccessHeadersOnlyToTheirOrigin` and `TestAccessHeadersOnEveryCommand`. The CLI's plain http case moves to the token's own host and port (S1).
- **RG5. N8 reaches beyond this step's commands.** `admin`, `audit`, `seed` and `session` predate the step. The finding offered a CLI-wide pass for later. This round makes it, since it is one function in `root.go` and the five commands share cobra's behaviour.

## Review round 2

The second review of the built step raised seven findings: one should, S1, and six nits, N1 to N6. None was a blocker. This round fixed S1 at its causes, both its necessary part and its plain-message part, with tests that fail without the fix. It fixed all six nits as well: N3 by keeping echo off rather than recording the limit, and N5 by reading the date as well as saying so in A11. `check-all` ran twice at d86a4e0: run 1 stopped on a web spec's focus race that predates this round (RV4), and run 2 passed every step. The scripts, drives, logs and the builds driven are kept outside the repository, in the step's work directory for review fix round 2.

| Commit | What |
|---|---|
| 294ef35 | **The client.** S1: `once` gives a 2xx whose Content-Type is not `application/json` an `Edge` (`EdgeOther`); `OK` is a 2xx with no `Edge`, so `Err` returns an `*EdgeError`, `Decode` refuses it and nothing retries it (guard `client_edge_2xx`). A problem document is read only on a status that is not 2xx. N4: `FillPath` refuses `.`, `..` and any value but letters, digits, `.`, `_` and `-`, naming the parameter (`PathValueError`). N5: `retryAfter` reads an HTTP date as well as seconds |
| 5dd9888 | **The CLI.** S1: a success the CLI cannot read exits 1 naming its decode error (`unreadable`); `session end` keeps `session.json`; `releaseHeld` forgets the held session on `--replace` only when ending it answered a success that decoded (guard `cli_unreadable_kept`); a proxy's 200 page has its own message; `refused` never wraps a nil error, an `Exit` error with none prints its code, and an error never exits 0. N1: a grouping command quotes a mistyped command only when it looks like one. N2: the slow-input hint. N3: echo off from the first prompt to the last read on Unix. N4: `call`'s message and help. N6: `TestClientCommandsUseNewClient` reads the syntax tree, and `releaseHeld`'s comment is rewrapped |
| d86a4e0 | **The README and A11.** A 200 page from a proxy that inspects https, and a success the CLI cannot read, each exit 1 and keep a session that may still be live (S1). A11 reads `Retry-After` in seconds or as a date (N5) |

This record is a commit of its own.

### The findings

| Finding | Severity | Disposition |
|---|---|---|
| S1 | should | **Fixed** (294ef35, 5dd9888, d86a4e0), both parts, at the four causes the finding names. **The necessary part**, whatever the Content-Type. `refused` never wraps a nil error: given a success of Baton's, it exits 1, saying the server's API and the CLI's differ. A success that does not decode goes to the new `unreadable`, which names the request, the status and the decode error and exits 1, at `session start` (adding that a session may have started with no record), `session end` (adding that `session.json` keeps the session), `enroll` (adding that the code may be spent), and `enroll --request`'s two reads. `exitError.Error` prints `failed (exit N)` when it holds no error, and `ExitCode` never returns 0 for an error. `releaseHeld` removes `session.json` on `--replace` only when `EndSession` returned no error; a success it cannot read is refused, exit 1, with "which may still be live" and what was not done. **The plain-message part.** A 2xx whose Content-Type is not `application/json` is not Baton's: Baton answers every success through `writeReply` (`internal/httpapi/huma.go`), its one success path, which sets `application/json`, as was checked before the change. The CLI says `<server> answered GET /v1/tickets/PA-7 with 200 OK through Cloudflare (Cf-Ray …), but not in JSON, as Baton's API answers: a proxy in front of Baton answered instead, such as one on this network that inspects https, or the tunnel's route passes /v1/ elsewhere. Fix: check --server, which must be Baton's own origin, and that any proxy in front of Baton, and the tunnel's route, pass /v1/ to it`, exit 1. `call` prints nothing, so README's "No proxy's page is printed on standard output" holds, and the README gains the case. **Tests.** `internal/client`: `TestEdge2xxNotJSON` gives four 2xx answers (an HTML 200 through Cloudflare, a plain-text 200 whose body is JSON, a 200 with no type, a 201 problem document) and checks each is an `EdgeOther`, not OK, sent once, with an `*EdgeError` quoting nothing of the body, which `Decode` returns. `TestEdgeClassified` checks `application/json; charset=utf-8` is still a success. `internal/cli`: `TestSuccessNotBatonsKeepsTheSession` runs a proxy's 200 page and a 200 of `[]` in JSON against `session end`, `session start --replace`, `enroll --replace`, `session start` and `enroll` with a session held, then `session start` and `enroll` with none. Each exits 1 naming the answer, prints nothing, sends only the end or the check, and leaves `session.json` and `credentials.json` as they were. The one exception is the check's 200 in JSON without `--replace`, which still means a live session (exit 2). `TestEdgeMessages` and `TestCallExitCodes` gain the 200 page, and `TestExitErrors` covers the `Exit` error. **Before the fix**, with HEAD's code and this round's tests, every one of those commands exited 0 with `baton: %!v(PANIC=Error method: runtime error: invalid memory address or nil pointer dereference)`. `start --replace` and `enroll --replace` deleted `session.json` and went on to send `POST /v1/sessions` or `POST /v1/enroll`, and `call` printed the page and exited 0. **Mutations.** With guard `cli_unreadable_kept` off, the JSON rows with `--replace` delete `session.json` and send the next request. With guard `client_edge_2xx` off, the page's rows read it as a decode failure, and `start` and `enroll` without `--replace` read the check's 200 page as a live session (exit 2). **Driven:** the reviewer's drive 3, against a build of d86a4e0 and the reviewer's probe on free loopback ports. `session end` exits 1 with the page's message and keeps `session.json`. `enroll --replace` exits 1, keeps `session.json` and does not send the code. `call` on the page exits 1 with nothing on standard output. `start` and `start --replace` stop before any request, as in the reviewer's run, since the drive's directories hold no `credentials.json`. No secret appears in any output |
| N1 | nit | **Fixed** (5dd9888), with the finding's alternative. `needSubcommand` quotes the argument only when it looks like a command's name, `^[a-z][a-z-]{0,19}$`; otherwise it says `unknown command for baton cf-access: it takes remove, set or show`. `TestGroupingCommandsNeedOne` gains the fake secret, the fake Client ID, a 32-character hex value and a `bt_s_` value: each exits 1 with that line, and none is echoed. `sett` is still quoted. Before the fix, each was quoted. Cobra's own `unknown shorthand flag` message is cobra's, as the finding says, and is unchanged: it needs a leading `-` before the value |
| N2 | nit | **Fixed** (5dd9888). The line now reads: `baton: reading the Client ID and the Client Secret from standard input until it ends. If a pipe is still producing them, as a secret store waiting to be unlocked may, wait. If you are typing them here, they are shown, since this is not a terminal: press Ctrl-C, then run it at a terminal (in Git Bash, winpty baton.exe cf-access set) or pipe the two values in`. The test of input that does not end at once checks it. The README's sentence, that it says it is reading until the input ends, still holds; `set`'s help does not repeat the line |
| N3 | nit | **Fixed** (5dd9888), the finding's first option. `echoOff` clears `ECHO` before the first prompt (`echo_unix.go`, with `echo_bsd.go` and `echo_linux.go` naming each system's requests). `term.ReadPassword` restores the settings it found as it returns, which are already silent, so echo stays off between the reads. `term.Restore` puts the original back at the end, and Ctrl-C's restore is unchanged. `echo_other.go` is a no-op for Windows, whose console echoes only during a read. **Test:** a subtest of `TestCFAccessSetAtATerminal` types the Client ID at the first prompt. A hook between the reads (`SetBetweenPrompts`, a test seam) then reads the terminal's settings and writes the secret's line to the terminal. **Before the fix**, with the `echoOff` call removed, it fails twice: `echo was on between the two reads`, and the terminal showed the fake secret, `Client ID (not shown): \r\n<the fake secret>\r\nClient Secret (not shown): \r\n`. With the fix, neither value is shown, both are stored and echo is on after. This also closes BG4 on Unix: echo goes off before the first prompt appears. The Linux files are vetted and cross-compiled; the pseudo-terminal test runs on this Mac only |
| N4 | nit | **Fixed** (294ef35, 5dd9888). `FillPath` refuses `.`, `..` and any value outside `[A-Za-z0-9._-]`, which is stricter than "what `PathEscape` would change" (that leaves `:`, `@`, `;` and others) and follows the message's own words. The API's path parameters are four names, `ws`, `key`, `id` and `handle`. Their declared patterns (workspace, ticket and proposal keys, ids, handles) all fall within that set, as does the decision key's example, `PA-D7`, in the one place it has no pattern. The message names the parameter and quotes nothing: `ticket.get: path parameter key may hold only letters, digits, '.', '_' and '-', and may not be . or ..; nothing was sent`, exit 1. No value is escaped now, since none needs it, and `call`'s help says what a path value holds. **Tests:** `TestFillPath` refuses 11 values (its "a b" to "a%20b" row is replaced, since that value is refused now). `TestCallRefusesPathValues` refuses 7, and no request reaches the fake. Before the fix, every value passed and 7 requests reached the fake. **Driven:** `key=..`, `.`, `a/b` and `a b` against the probe each exit 1, with no request |
| N5 | nit | **Fixed** (294ef35, d86a4e0), both ways. `retryAfter` reads an HTTP date with `http.ParseTime`, as `time.Until`, at least 0 and at most `maxDelay`. A11 and `retryDelay`'s comment say "in seconds or as a date". **Rows** on a page: a date an hour past waits nothing (before the fix, 10 s, the 429 default); one 3 s ahead waits over 1 s and at most 3 s; one a day ahead is not retried, saying why. **Driven:** the reviewer's dated 429 page, about 2 s ahead, takes four attempts in 5.16 s and exits 6, where the reviewer saw 30.1 s |
| N6 | nit | **Fixed** (5dd9888). The test parses every file of `internal/cli` that is not a test with `go/parser`. It reads the name each file imports `baton/internal/client` as, refuses a dot import, and finds every `<name>.New` in any declaration, a call or a function value, and `<name>.NewHTTPClient` outside `cfaccess.go`. It wants exactly one, in `cfaccess.go`'s `newClient`. No module is added: a package-qualified name can only name the import, so `go/types` is not needed. **Mutations:** a throwaway file with `bc.New(…)` under an alias, one with `var mk = client.New`, and one with a dot import's `New(…)` each fail it, and the old test passes the alias file. `releaseHeld`'s comment is rewrapped in 5dd9888 |

### Checks

| Check | At | Result |
|---|---|---|
| The new and changed tests against the code before each fix: HEAD's files at 4bb037d, this round's tests (`prefix.sh`), or one call removed for N3 | before 294ef35 and 5dd9888 | Each fails as tabled above |
| Light checks: `go build ./...`; `go vet ./...` natively and with `GOOS=windows` (amd64 and arm64) and `GOOS=linux`; `internal/cli` vetted for darwin/amd64 and linux/arm64 and built for FreeBSD; `gofmt -l`; the Windows test compiles of `internal/cli` and `internal/client`, and the Linux one of `internal/cli` | d86a4e0's tree | Pass |
| `go test -count=1` of `internal/client`, `internal/cli`, `internal/api`, `internal/httpapi`, `internal/app` and `tools/namescan` on both engines through `scripts/with-postgres.sh` (load 3.38 at the start) | d86a4e0's tree | Pass |
| `TestAgentThroughAccessProxy` on both engines: the real CLI through the fake Access proxy (`internal/apitest`), run apart after the light tests, at a one-minute load of 10.27 just after the RV4 stress runs | d86a4e0's tree | Pass: SQLite 12.2 s, PostgreSQL 12.8 s |
| Guard spot checks, `-tags guardtest`: `client_edge_2xx` with `TestEdge2xxNotJSON` and with `TestSuccessNotBatonsKeepsTheSession`; `cli_unreadable_kept` with the latter | d86a4e0's tree | Each test fails, as its guard case expects |
| S1, N4 and N5 driven through the reviewer's probe, and N1's secret-like argument | a build of d86a4e0 | As tabled under the findings |
| The committed-file scan over the round's added lines, the coordinator's real hostnames included | d86a4e0 | Clean |
| `BATON_REQUIRE_PG=1 PG_BIN=<PostgreSQL 17's bin> scripts/check-all.sh`, run 1, started 2026-10-27 09:39:40 at a load of 2.56 | d86a4e0 | **Failed** at "Playwright on SQLite" after 2,548 s, every earlier step ok (RV4) |
| The same, run 2, started 10:27:10 at a load of 6.17, with no other session's Playwright run going on | d86a4e0 | **Every step ok, exit 0, in 3,487 s.** Below |

**`check-all` run 2 at d86a4e0**, step by step:
- gofmt and go vet, and the with-postgres.sh self-test: ok.
- `go test -race` on both engines: ok in 609 s. Every package passes with no PostgreSQL subtest skipped, among them `internal/client` (52) and `internal/cli` (150), where round 1 counted 47 and 142.
- The API suite on the real operations, both engines: ok in 241 s.
- The guard check: ok in 1,472 s. All 949 cases in 24 packages were as expected, three more than round 1: `client_edge_2xx` with `TestEdge2xxNotJSON` and with `TestSuccessNotBatonsKeepsTheSession`, and `cli_unreadable_kept` with the latter. 6 cases are marked `ok*`, the full check's six: `read_detach` on SQLite, `text_validation` on PostgreSQL, and `supersede_once` and `code_reissued` on each engine. `read_detach` on PostgreSQL failed first on its pool's count this time, not on a 500, so it is plain `ok`. None of the six is this step's guard.
- API drift: ok. The web step: ok, with Vitest's 52 files and 471 tests. The build with the UI, and the bundle's name scan: ok.
- Playwright: 473 passed on SQLite, 60 screens on SQLite, and 473 passed on PostgreSQL. The recorded pages' name scan: ok.
- The eight demos: each ok.
- The soaks: 1,000 rounds each, 17,883 requests on SQLite and 17,834 on PostgreSQL.
- The names check: ok, with its usual warning that no list of names is available here.

`git status --porcelain` was empty after. Run 1 matched run 2 up to its failure: the race step in 579 s, the API suite in 230 s, and the guard check in 1,431 s with the same 949 cases, 7 marked `ok*` as in round 1 (the six, and `read_detach` on PostgreSQL).

### R90 triage

| # | What | Kind | Evidence | Fix and re-run |
|---|---|---|---|---|
| RV1 | The first before-the-fix run swapped no file: the loop's list of files was one word | Tooling defect, in this round's one-line loop | zsh does not split an unquoted `$FILES`, as RR1 found last round: `mkdir` and `git show` named the whole list as one path. `git status` then showed only the round's own changes, so nothing was swapped or lost | The swap became `prefix.sh`, a bash script that copies HEAD's files in, runs the tests, puts the working files back, and warns if they still equal HEAD. Every before-the-fix reading above came through it, a guard switch, or N3's one-call removal |
| RV2 | `TestEdge2xxNotJSON` with guard `client_edge_2xx` off ended in a nil-pointer panic, not a plain failure | Product of this round's test | Its last assertion called `Error()` on `Err()`'s nil | It checks for nil first. With the guard off it fails on each row and on the message, and with it on it passes |
| RV3 | `GOOS=solaris` builds of `internal/cli` failed | The environment: not a target | Go has no solaris/arm64, and `modernc.org/libc` has no Solaris files for amd64. Baton's six builds are Linux, Windows and macOS. The build was an extra check of `echo_other.go`'s tag, beyond the light checks | `echo_other.go` is the file Windows builds, and the `GOOS=windows` vets pass on amd64 and arm64. FreeBSD's build, with `echo_bsd.go`, passes |
| RV4 | `check-all` run 1 failed at "Playwright on SQLite": 472 passed and 1 failed, `05-keyboard`'s desktop test at line 60 (`Expected: "PA-1"`, `Received: null`), so after the keyboard move no card held focus. Every earlier step passed, and the steps after it did not run | The environment, under load, exposing a timing race that predates this round, in `05-keyboard`'s focus assertions or in the board's return of focus to a moved card | This round changes no file under `web/`, and none that the server or the browser runs: its 25 files are in `internal/client` and `internal/cli`, plus the README and A11. The failure's page snapshot shows the move done ("PA-1 moved to ready.") with no card focused. Another session's Playwright run was going on during the run (seen in `ps` at 09:39 and at 10:22), and the one-minute load was 9.49 as the step began. Alone, the spec passed 20 times of 20. With 12 workers and 80 repeats, d86a4e0's build failed once in 80, at line 51 (the picker's first button not yet focused). Round 1's tree (4bb037d) with the same web bundle failed once in 80 in each of two runs, both at line 60, as here | Not fixed here: the fix is under `web/`, which this Go-only step does not change, as with FT1 in the full check. It is left to the coordinator. `check-all` ran again from the start (run 2, below) once the one-minute load was under 8 and no other session's Playwright run was going on (it waited 60 s). Every step passed, Playwright on SQLite's 473 included |

### Plan gaps

Each is settled within the plan and the review's findings, and is open to the next review. As in round 1, the plan stays as written, and these record where the step now differs from it:
- **R2G1. Section 3's rule for an edge.** An answer is from something in front of Baton when it is not 2xx and holds no problem document, as the section says, and also when it is a 2xx whose Content-Type is not `application/json` (S1). `OK` is a 2xx with no edge. The section's message table gains the 200 page's message, and, outside edges, the message of a success the CLI cannot read. A11's exit-1 row and the README say both.
- **R2G2. `pollApproval`.** Section 3 leaves `baton enroll --request`'s polling unchanged for the 401 rule. It now reads a success by `OK`, so a 200 page reaches the edge's message and a success that does not decode `unreadable`'s, where it used to read status 200 and stop on a bare decode error.
- **R2G3. Section 2.2 and BG4.** On Unix, echo goes off before the first prompt and stays off to the last read (N3), so BG4's gap is closed there. On Windows, the console echoes only during a read.
- **R2G4. Sections 2.3 and 2.5.** The client refuses a path parameter's value outside letters, digits, `.`, `_` and `-`, and `.` and `..`, before anything is sent (N4). The server's own handling of such paths, the %-escape refusal and ServeMux's clean-path redirect, is unchanged.
- **R2G5. Exit codes.** An error never exits 0, CLI-wide: an `Exit` error carrying 0 exits 1 (S1's necessary part).


### The plan's split, recorded (coordinator)

| Commit | What |
|---|---|
| a45b20b | The plan's section 10 marks G16 split out into the builds step (R144); documentation only |

The fresh confirmer, at 1511724, confirmed the step and named this one missing row.

## Hotfix: BAT-24, HTTP/1.1 only in the TLS offer

**Cause.** `client.New` builds its transport with `newTransport`, a clone of `http.DefaultTransport`. `Clone` first sets up the default transport's HTTP/2, so the clone's TLS configuration offers `h2` and `http/1.1` in ALPN. For a client holding an Access token, `New` set `Transport.Protocols` to HTTP/1.1 only. That kept the transport from speaking HTTP/2 but left `h2` in the offer. Cloudflare's edge picks `h2` and opens with an HTTP/2 SETTINGS frame, which the HTTP/1.1 reader rejects: `net/http: HTTP/1.x transport connection broken: malformed HTTP response`. Every request to `<api-host>` from a client holding an Access token failed, on every OS, and `GODEBUG=http2client=0` worked around it. The `--ca-file` branch replaces the TLS configuration with one that has no `NextProtos`, so it offered no ALPN at all and the server fell back to HTTP/1.1. The fakes either spoke HTTP/1.1 only or, in `TestAccessClientSpeaksHTTP1`, were reached through `--ca-file` only, so no test caught it.

**Fix** (4682252). `New` calls `http1Only` (`internal/client/client.go`) whenever it restricts its transport to HTTP/1.1. Besides `Protocols`, it gives the transport a clone of its own TLS configuration, or a new one requiring TLS 1.2 or later when it has none, with `NextProtos` set to `["http/1.1"]`. The clone keeps the `--ca-file` branch's authorities and minimum version. HTTP/1.1 stays the Access client's only protocol, since Go's HTTP/2 transport prints every request header under `GODEBUG=http2debug=2`. `Options.Access`'s comment now says the client offers only http/1.1 in the TLS handshake.

**Tests.**
- `TestAccessClientSpeaksHTTP1` (`internal/client`) runs against an httptest TLS server with `EnableHTTP2` that offers `h2` before `http/1.1`, as Cloudflare's edge does. The recorder notes each request's HTTP version and the protocol its handshake negotiated. It has four cases: the system's authorities and `--ca-file`, each with and without a token. For the system's authorities, the test trusts httptest's certificate on the transport `New` built, setting only `RootCAs`. With a token, each request must be HTTP/1.1, negotiated as `http/1.1`. Without one, it must be HTTP/2, negotiated as `h2`, which shows the server prefers h2.
- `TestAccessCommandsSpeakHTTP1` (`internal/cli`) does the same through the CLI against `newH2TLSFake`. A call without a token speaks h2. With a token stored, a call before enrolling, enroll, session start, a read and session end each speak HTTP/1.1, negotiated as `http/1.1`, and carry the token's headers. The CLI's fakes are trusted through `--ca-file`, so this test covers that branch only. `internal/client` covers the system's authorities.
- Before the fix, at 9227043, the system's authorities with a token failed with `Get "https://127.0.0.1:<port>/v1/workspaces": net/http: HTTP/1.x transport connection broken: malformed HTTP response "\x00\x00$\x04…"`, and the server logged `http2: server: error reading preface from client …: bogus greeting "GET /v1/workspaces HTTP/"`. `--ca-file` with a token failed on the offer: `HTTP/1, negotiated "" in the TLS handshake; want HTTP/1, negotiated "http/1.1"`. The CLI test failed the same way on its first call: `GET /v1/tickets/PA-7 over HTTP/1, negotiated "" in the TLS handshake`. After the fix, all of them pass.

**Guard.** With `client_access_alpn` off, `http1Only` sets `Protocols` and leaves the TLS offer as it was. It has two cases. `./internal/client TestAccessClientSpeaksHTTP1` fails first with the malformed-response error. `./internal/cli TestAccessCommandsSpeakHTTP1` fails on the `--ca-file` branch's empty offer.

**Checks**, at 4682252:
- `go build ./...`, `go vet ./...` (and `-tags guardtest` for the two packages), `GOOS=windows` `go vet ./...` on amd64 and arm64, `GOOS=linux go vet ./...` and gofmt: ok.
- `go test ./tools/namescan/`: ok.
- `BATON_REQUIRE_PG=1 PG_BIN=<postgresql bin> scripts/with-postgres.sh go test -count=1 ./internal/client ./internal/cli`: ok on both engines. `go test -race` of the two packages' Access tests: ok.
- `scripts/with-postgres.sh scripts/guard-check.sh ./internal/client ./internal/cli`: "45 cases in 2 packages; every case as expected", including the two new cases.

**Docs.** The README's line "The CLI speaks HTTP/1.1 to a server it holds an Access token for" is now exact, so it stays as it is. The API reference says nothing about HTTP versions. The plan's section 2.3 names `Transport.Protocols` as the means. The plan stays as written, as with the plan gaps above, and this section records where the step differs from it.
