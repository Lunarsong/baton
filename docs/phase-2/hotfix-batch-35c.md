# Hotfix batch 35c: an agent connects from the website

Product-wide: every operator's server gets it. A person can give an agent the server's address, or one message from the code's dialog, and the agent finds the CLI and the steps on the server itself.

## Premise (at b0ffe8f2)

- The server served no CLI and no page for agents. `internal/httpapi/ui.go:57` handed every path outside `/v1/` to the web UI, so `/agents` was the UI's page, and under a loopback alias of `public_url` a 308 to it; the CLI builds were only in the README's release recipe (`README.md`, *Builds for Linux, Windows and macOS*).
- `baton enroll` takes `--server URL --code CODE --host-label LABEL`, or `--request` (`internal/cli/enroll.go:60`). The command the web shows once is built with `public_url` (`internal/identity/connection.go:172`, `internal/proposal/collect.go:126`), and the code's dialog is `CodeDialog` (`web/src/pages/team/Connections.tsx:353`), drawn by Team and Server admin.
- The content security policy allows no inline style (`internal/httpapi/headers.go:17`), so a page the server writes is styled by a file of its own.
- The CLI reads no environment variable for an access proxy's service token: `baton cf-access set` stores it (`internal/cli/cfaccess.go`), and `BATON_CONFIG_DIR` names the configuration directory (`internal/cli/root.go:27`). The page names those.
- The session-start digest prints each workspace's agent rules (`internal/cli/digest.go:224`), which is where the page says an agent's rules come from.
- Behind Cloudflare Access, `<host>` admits only named people and `<api-host>` routes only `^/v1/` (`README.md`, *The tunnel's routes*), so an agent reaches `/agents` and `/cli/` there only once the operator publishes them; the README says how.

## The change

- `baton serve --cli-dir DIR` (or `BATON_CLI_DIR`; a path that is not a directory refuses the start) serves `/cli/` with no sign-in: the list of the files `SHA256SUMS` names that DIR holds as regular files, with size and SHA-256 (text, or a table for a browser), each one as a download, and `SHA256SUMS`. Names are plain file names, DIR is opened as an `os.Root`, and nothing `SHA256SUMS` does not list is served (guard `cli_listed_only`). DIR is read at each request. Without it, `/cli/` answers 404 in plain words.
- `GET /agents`: Markdown by default, HTML when the Accept header prefers it, styled by `/agents.css`. It says what Baton is, links the builds (or says to ask for the CLI), how to check one against `SHA256SUMS`, where a person makes a code, the `baton enroll` commands and `baton session start` with `public_url`, where the agent rules come from, and the service token behind an access proxy. The agent pages are served before the loopback redirect, so an agent on the host reads them under any loopback name.
- The web: the UI's head has `<link rel="alternate" type="text/markdown" href="/agents" title="For agents">`; the sign-in page says *Connecting an agent? Give it <server>/agents*; the code's dialog adds *Message for the agent*, with Copy: the page's address, the enrol command with its code, and the expiry in UTC (`web/src/lib/agentMessage.ts`).
- `baton help enroll` names `SERVER/agents`. The README documents `--cli-dir`, how to fill it from the release recipe, the page, and how to publish both paths behind Cloudflare Access.

## Pictures

In the lane's `shots/` (INDEX.md there): the sign-in page and the code's dialog before and after, desktop 1280 and phone, lead's look Graphite dark; the message scrolled into view; `/agents` in a browser; `/agents` as Markdown and `/cli/` as text.

## Commits

- `3f129227` serve: --cli-dir serves CLI builds at /cli/, and GET /agents says how an agent connects
- `6eb429d9` web: the sign-in page and the code's dialog point an agent at /agents, and the UI's head names it
- this record

## Checks

- Go, both engines (`scripts/with-postgres.sh`): `./internal/httpapi` (35 tests), `./internal/config` (2), `./internal/cli` (110), all pass; `go vet` on the three, clean; `TestAPIHostBlockList` passes with the README's new paragraph.
- Red runs: `TestAgentsPage` on b0ffe8f2 fails (`/agents: 308`); `TestCLIServedFromDir` with `cli_listed_only` off fails (`/cli/notes.txt: 200 "unlisted"`); `TestCLIDir` does not build on b0ffe8f2 (no `EnvCLIDir`).
- guard-check `./internal/httpapi`: 44 cases, every case as expected; 81 tests passed with every guard on, no PostgreSQL subtest skipped.
- Web: typecheck clean; Vitest whole (`--maxWorkers=2`), 175 files, 1615 tests pass, `agentMessage.test.ts` (2) among them; `npm run build` and a binary with the UI.
- Playwright `--workers=1`, desktop and phone: `209-agents-page.spec.ts` 6 failed on b0ffe8f2's build (no `/agents`, no sign-in line, no message) and 6 passed after; with the specs that pin sign-in and Team's dialog (`02-signin`, `10-connections`, `14-csp`, `18-accounts`, `22-loopback`, `97-connections`, `115-add-agent`, `p18-team`), 41 tests on desktop, phone and WebKit's tagged ones, all pass.
- `scripts/check-api-drift.sh` not run: the registry did not change.

## Notes

- `/agents` writes `public_url` into its commands, as the code's command does. Behind Cloudflare Access an agent uses the API hostname for `--server`; the page says so.
- Whether the owner's server publishes `/agents` and `/cli/` (and fills `--cli-dir`) is the operator's choice, made in its Access and tunnel settings.

## Review

Round 1, on a536c00a. Direction fit: the change does what the card asks, for every operator: `--cli-dir` and `/cli/`, a public `/agents` written with `public_url`, the UI head's link, the sign-in line and the code dialog's message. Verdict: install.

An agent with only the address and a code followed `/agents` end to end against a scratch server: section 1's commands downloaded the build from `/cli/` and `sha256sum -c` said OK; section 3's `baton enroll` and section 4's `baton session start` exited 0, and the digest held the workspace's agent rules. `baton cf-access set`, as the page writes it, stored the token owner-only.

Safety of `/cli/` and `/agents`, probed: unlisted, directory, missing and escaping-link names, case variants, `..%2f`, `%2e%2e`, `%5c`, backslashes and `%00` all answer 404 without the file; `//`, `./` and `sub/..` redirect (307) to the clean same-origin path; HEAD and Range work (206); a build has `application/octet-stream`, `attachment` and `nosniff`; POST answers 404; a missing, escaping or oversized `SHA256SUMS` serves nothing, saying so; a foreign Host is refused (400). The page names no member and no secret.

Findings:

- should, applied: `/agents` did not say where `WS=ROLE` comes from, and `baton session start` needs it (exit 1 without `--role`). The page now says the person gives the role, `WS` is a workspace `baton enroll` listed, and a wrong role is refused naming the labels held. Red: `TestAgentsPage` lacked the sentence.
- should, applied: behind an access proxy with only the API host's route, the page's download links name `public_url`, which Access blocks, and the page said nothing of downloading with the token; its section came after enrolling. The page now points at that section first and gives the `curl` with the token's headers. Red: `TestAgentsPage` lacked the command.
- should, applied: no test held `/agents`'s links to what `/cli/` serves when DIR has no Linux build (mutant M2b survived). `TestAgentsLinksServedBuilds` fetches every `/cli/` address the page names.
- should, open (coordinator): no rate limit reaches `/agents` or `/cli/`: the UI layer serves them before the credential layer, and 700 anonymous reads of `/agents` all answered 200. The UI's assets are the same, but a build is a 60 MB body. Behind Cloudflare the zone's rate rule covers it; a bare server has none. The README could say so, or `/cli/` could take a per-address limit (design).
- nit, applied: the README's API-host route `^/(agents|cli)` also matched `/agentsX` and `/clix`; it is now `^/(agents|agents\.css|cli/.*)$`.
- nit, applied: `Secret.tsx` had no space between `className` and `data-testid`.
- nit, open: `/agents/` and `/AGENTS` get the web UI's shell, not the page.
- nit, open: the code's message names no role; the page now says the person gives it.

Applied: 5f727c81 (test), f442877c (page text, with its test), 4bfd5389 (README), c8758374 (web).

Mutants, each restored and proved with `cmp`:

- M1, `/cli/` serves an unlisted file (`false &&` before the listed check): killed by `TestCLIServedFromDir` (`/cli/notes.txt: 200 "unlisted"`).
- M2, `/agents` links a build `/cli/` lacks (the no-builds branch links `baton-linux-amd64`): killed by `TestAgentsPage`. M2b, the example hard-coded to `baton-linux-amd64`: survived `TestCLIServedFromDir` and `TestAgentsPage`, killed by `TestAgentsLinksServedBuilds`.
- M3, the dialog's message drops the code (`Enrol with: baton enroll --server …`): killed by `agentMessage.test.ts` (1 failed, 1 passed); the end-to-end spec's message pattern holds it too (not rerun).

Checks run in review: `./internal/httpapi` whole on both engines (36 tests), pass; `TestAPIHostBlockList`, pass; `go vet ./internal/httpapi`, clean; web typecheck, clean; `agentMessage.test.ts`, 2 pass. The lane's recorded results agree with its logs (Go 35, 2 and 110 tests, guard-check 44 cases, Vitest 1615, Playwright 6 red then 6 green, 41 pinned); its diff disables no test.

## Fold: the agent asks first

The owner's answer to BAT-D93 asked that an agent given only the page fetch the CLI and enrol, showing them the code as usual; BAT-D94 settled the access proxy (R401: Baton keeps no service token and hands none out).

- **`/agents` leads with the request:** 1 get the CLI; 2 ask to enrol (`baton enroll --request --server URL --host-label LABEL --agent HANDLE --new-agent --role WS=ROLE`, each flag explained, with `--note`); 3 tell the person the code and the approval link, and wait (a narrowed or changed role, the expiry, a shell that holds output, exits 2 and 3); 4 start a session; then "If a person gave you an enrolment code instead", the code's own command.
- **The access-proxy section** opens by saying the operator lets the enrolment request through, or the agent holds the proxy's service token, which it asks its person for and stores with `baton cf-access set`; an agent on the server's own host, or on a server with no proxy, needs only the page and the person's approval.

Commit: a4858b19 (`internal/httpapi/agents.go`, `agents_test.go`, `web/e2e/209-agents-page.spec.ts`).

Checks: `TestAgentsPage` and `TestAgentsLinksServedBuilds` pass on SQLite, and both fail against the page before the fold (`go test -overlay` with the old `agents.go`); `go vet ./internal/httpapi` is clean. The full check follows in run 2.

## Check and install

Installed with hotfix-batches 35b and 35g as e403c036 (the merge of candidate-35 at b580b854 into phase-2-build; no code outside docs differs from b580b854) at 2026-11-12 08:37, with ~/Baton/cli served at /cli/. The check ran in parts on a host shared with other heavy work (load often 60 to 150), each part on the commit named:

- **go test -race on both engines:** every package at 4f06c060 (run 1); core, httpapi, identity and ticket again at a4858b19 after run 1's time-outs under load (run 2); app, core, deps, httpapi, cli, config and ratelimit at 2970daac (run 6); httpapi, tools/namescan and app at b580b854.
- **API suite on the real operations and the fuzz targets:** pass at a35af9a1 (run 3).
- **Guard check:** 2,084 cases in 44 packages, every one as expected, at 2970daac (run 6).
- **Web** (type-check, 1,618 unit tests, build, guard cases) at b580b854 (run 11, unit tests on two workers).
- **Playwright on SQLite:** 1,256 passed, 155 skipped, at a042b30c (run 10), with the name scan of the recorded pages; screens at b580b854 (run 11).
- **Playwright on PostgreSQL:** 1,255 passed, 155 skipped, 1 failed, at b580b854 (run 12c, in a low-load slot). The failure, e2e 124's "Another ticket" on the phone, presses q before the page listens for it; it passed 9 times in 9 alone on PostgreSQL with the release binary, and on the desktop in the same run.
- **Demos** (21, both engines, S3), **soak** (1,000 rounds per engine, pass) and **names check** at b580b854 (run 12b).
- **Found and fixed on the way:** httpapi imported auth and ratelimit, which the import graph forbids (the allowance now comes from app through deps, 2970daac); the agents page's wording met the name scan's vocabulary (b580b854); and three tests that failed only under load: the stress test's set-up (a2451d40), the markdown linear-time cases (a3244ce5) and e2e 151's wait for the check of the paused draft (a042b30c).

The rehearsal on a copy of live data and the install each kept 15,450 events, with no migration, the audit verified and readyz ready.
