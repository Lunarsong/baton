# Hosting step build plan

**Summary.** Baton runs on its host at loopback `127.0.0.1:8080`, behind a Cloudflare tunnel. People reach it at `<host>` through Cloudflare Access. This step lets agents on other hosts (a Windows computer, a Linux host, a cloud sandbox) reach it at `<api-host>`, where Access admits only named service tokens:
- **G4.** The CLI keeps one Access service token, owner-only, in its configuration directory. `baton cf-access set` writes it from standard input. The CLI sends its two headers on every request to that one https server, `baton enroll` included, and to no other. A test keeps the API hostname's block list complete. Baton refuses a percent-escaped API path, so Access and Baton read every path alike.
- **Access refusals.** When Access answers instead of Baton, the CLI says so plainly and exits 4 or 2.
- **G5.** `baton serve --max-poll-wait 90` caps every long-poll under the time Cloudflare waits for an answer.
- **G8.** Cloudflare's error pages are retried on reads and on writes that carry an idempotency key, and reported plainly otherwise.
- **G11.** `--trusted-proxy-header cf-connecting-ip`.
- **G13.** Build recipes for Linux, Windows and macOS, amd64 and arm64, with or without the UI.
- **G15.** A README section on running behind a Cloudflare tunnel with Access.
- **BAT-D29** (ruling R142). The ticket's current-state view keeps 400 characters of the description, not 200 (section 9).
- **G16** (ruling R143). Baton serves its own command-line builds, and `baton update` installs the server's build. Section 10 sets out its shape and its threat model. Its trust root is a choice for the owner, and whether it stays in this step is the coordinator's (section 17).

The step is Go, with three web files changed by BAT-D29, none of them UI code. G16 adds the account page's builds section, if it stays in the step. One builder does it.

- **Status:** proposed on 2026-10-26 and reviewed adversarially, security first (findings H1 to H15). This revision answers that review. BAT-D29 and G16 joined the step at R142 and R143, after the review's base. The G16 section has not been reviewed yet: a security-first round reads it before the ruling. Branch `hosting-step`, from d2c7797 on `phase-2-build`. It merges into `phase-2-build` before 2c (R143's order).
- **Inputs:**
  - the coordinator's hosting plan, kept outside the repository: stage 4 (steps 14 to 17, with the G4, G5, G8, G11, G13 and G15 table), section 4 (how agents use it), section 5 (security), section 6 (a lost device or a leaked secret), section 8 (the security review's dispositions), the section on agents on the owner's Windows computer, and the record of what is live;
  - rulings R142 (BAT-D29) and R143 (G16 and the build order), in `docs/phase-2/coordinator-rulings-2026-10-13.md` on `phase-2-build` after d2c7797;
  - the review's findings H1 to H15;
  - the code at d2c7797:
    - `internal/cli`: `configdir.go`, `enroll.go`, `session.go`, `call.go`, `exit.go`, `serve.go`, `root.go`, `version.go`, `lock_windows.go`;
    - `internal/client`: `client.go`, `ops.go`;
    - `internal/config/config.go`;
    - `internal/httpapi`: `credential.go`, `host.go`, `layers.go`, `huma.go`;
    - `internal/feed`: `read.go`, `module.go`;
    - `internal/ticket`: `summary.go`, `view.go` and the size tests;
    - `internal/api` and `internal/registry/spec.go`, for the operations and their credential kinds;
    - `internal/app/importgraph_test.go`, for where new packages go;
  - the README's *Enrolling an agent* and *Security notes*;
  - `docs/phase-1/api-reference.md`: A3 (trusted proxies), A9 (waiting), A11 (retries and exit codes), C1 (the never-cut set) and H4 (its measurement);
  - the coordinator's Cloudflare study, for Access's answers and Cloudflare's time limit.
- **Names.**
  - `<host>` is the hostname people use in a browser, and `<api-host>` the one agents on other hosts use. `<team>` is the Access team name. Examples use `baton.example.org` and `baton-api.example.org`.
  - "The server's host" is the computer Baton and the tunnel run on. "The build host" is where the step's checks run: a macOS computer.
  - Words are the product's: person, agent, connection, member, actor.
  - G16 is the label R143 gives Baton's own builds. The coordinator's hosting plan uses G16 for per-credential rate limits (its stage 5); in this plan G16 means R143's.
- **What was run:**
  - `baton ops --json`, to list the operations that take no Baton credential (section 2.5).
  - Three cross-builds without the UI at d2c7797, with Go 1.27.1, to size a build for G16: linux/arm64 35,032,639 bytes, darwin/arm64 36,273,922 and windows/amd64 37,687,808.

  Every statement here about Cloudflare's behaviour is read from the coordinator's study and the Cloudflare documentation it cites, not tried. The confirmation tries the behaviour against a fake (section 14), and stage 17 tries it against Cloudflare itself (section 16).

## 1. Scope

| In this step | Left for later |
|---|---|
| G4: `cf-access.json`, `baton cf-access set`, `show` and `remove`, and the two headers on every client command (section 2) | Baton reading `Cf-Access-Jwt-Assertion` and refusing sign-in to a service-token identity, a third lock behind the block list |
| The block-list test, and Baton refusing a percent-escaped API path (section 2.5) | — |
| What the CLI says when Access refuses it (section 3) | G14: the UI saying "your Access session ended; reload", which is a web change |
| G5: `--max-poll-wait` (section 4) | Slice 3: the server-sent events' keep-alive under Cloudflare's time limit |
| G8: Cloudflare's error pages (section 5) | Slice 5: MCP over HTTP through Cloudflare (G18), which uses the same client |
| G11: `--trusted-proxy-header cf-connecting-ip` (section 6) | G10: the proxy on its own Unix socket, the only fix for a local process that names any address |
| G13: build recipes (section 7) | Slice 5: release binaries and a compose file |
| G15: the README section, and the product docs the step makes untrue (section 8) | Baton showing two enrolment commands beside a code, one for the server's host and one for `<api-host>` (a web change); a Cloudflare recipe beside Caddy and nginx (slice 5) |
| BAT-D29: the view's 400 characters of the description (section 9) | — |
| G16: Baton's own command-line builds and `baton update` (section 10), unless the coordinator splits it into a step of its own | — |
| — | A Windows ACL check of the configuration directory (section 2.1) |

**Owner decisions, kept:**
- Go and Apache-2.0.
- The human-only web-session floor. Nothing here touches the floor's check. No Access token and no agent token passes it. G16's operations take no credential and change nothing.
- The name rule.
- Agents on the server's host use `http://127.0.0.1:8080`, with no service token. The CLI never sends Access headers over http, so it never sends them to a loopback server, and nothing here makes them needed there.

**The step's constraints:**
- **The web files that change are listed, and none is UI code without G16.** BAT-D29 changes three:
  - `web/src/api/schema.d.ts`, one generated line, which `scripts/gen-api.sh` rewrites from `internal/api/summary.go`'s doc string on the notes;
  - `web/src/api/queries.ts`, one comment that gives the 200;
  - `web/e2e/25-summary-first.spec.ts`, whose at-cap world's comment, and any assertion of the 200-character cut, R142 lets change.

  With G16, also:
  - `schema.d.ts` again, for the two new operations;
  - the account page's builds section (`web/src/pages/Me.tsx`, `Me.module.css`, `Me.test.tsx`, and a query in `queries.ts`);
  - a new Playwright spec;
  - the blend's `docs/design/blend/account.html`, which draws the section first.

  No other file under `web/` changes. R142 says "No web source changes", and the stage's instructions say no file under `web/` changes. The plan reads both as "no UI code changes for BAT-D29", since R114 needs the generated line and the comment to say 400. That reading is the coordinator's to confirm (RQ1, section 17).
- **API types.** Only the notes' doc string changes, and with G16 the two operations' types. `scripts/check-api-drift.sh` at the full check shows that `api/openapi.json` and `schema.d.ts` match the code.
- **No migration.** `baton migrate --plan` lists none at the upgrade (section 15).
- **Baton still listens on loopback only.** The README's loopback rule holds. Cloudflare reaches Baton through the tunnel's connector on the server's host.

## 2. G4: the Access service token

### 2.1 The file

**Name and place.** `cf-access.json`, in the client's configuration directory: `--config-dir`, else `BATON_CONFIG_DIR`, else the operating system's per-user configuration directory plus `baton/` (`Globals.configDir`). It sits beside `credentials.json` and is named for Cloudflare Access, since "access" alone is a member's access in Baton (an *agent* member's access, for one).

**Format.** One JSON object:

```json
{
  "server": "https://baton-api.example.org",
  "client_id": "<the Client ID>.access",
  "client_secret": "<the Client Secret>"
}
```

- `server` is one https origin, as `client.ParseServer` returns it. `SameOrigin` (section 2.3) compares hosts ignoring case and treats a missing port as 443, so the file is stored as given.
- `client_id` and `client_secret` are 1 to 1,024 bytes each of visible ASCII (0x21 to 0x7E), so each fits a header and holds no space or line break.

**Written** as `credentials.json` is: `configDir.writeJSON`, then `writeFile`. That is a temporary file made 0600 and synced, then renamed over the old one. `baton cf-access set` makes the directory owner-only if it is missing (`configDir.open(true)`).

**Read** by its own loader, `readAccess` in the new `internal/cli/cfaccess.go`, not by `readJSON`. The two differ in two ways:
- It checks the mode itself, under its own guard (section 11).
- A file that is not valid JSON, or fails a check above, is reported as `<file> is damaged: store the token again with baton cf-access set` (exit 1). The decoder's own message is left out, because a JSON syntax error quotes a character of the input, and that character may be the secret's.

A file that other users may read is refused with `checkPrivate`'s message, `<file> is open to other users (mode 0644) and Baton keeps tokens there, so it refuses to use it: run chmod 600 <file>`, exit 2, as `credentials.json` is.

**From the file only.** Baton's own code never reads a token, a secret or this file's path from the environment. Of Baton's own variables, only `BATON_CONFIG_DIR` picks the directory, as it does for `credentials.json`. Two things outside Baton's code also read the environment:
- Go's `os.UserConfigDir`, which finds the default directory from `HOME`, `XDG_CONFIG_HOME` or `AppData`.
- Go's HTTP transport, which reads `HTTPS_PROXY` and `NO_PROXY`, and on Linux `SSL_CERT_FILE` and `SSL_CERT_DIR`. With them, the environment can choose a proxy, or add an authority the client trusts.

Section 8's README text says what that means for a cloud environment. A test pins Baton's own reads (section 2.3).

**Listed** in `configdir.go`'s constant block of the directory's files, with a comment.

**On Windows.** `checkPrivate` checks nothing there, since it reads Unix permission bits. So nothing in Baton checks who may read the file. What protects it is the profile's ACL:
- The default directory is `%AppData%\baton`, under the account's profile. By default only that account, SYSTEM and the Administrators group may read the profile, and files made in it inherit that.
- The README says to keep the default directory on Windows, or another under the account's own profile. It must never be a shared folder: not `C:\ProgramData`, not a network share, not a folder other accounts can open.
- On a domain with roaming profiles, `%AppData%` is copied to the domain's server at sign-out. Such a host passes `--config-dir` under `%LocalAppData%`.
- Administrators and SYSTEM can read the file, as they can read anything on that host.

**What can be tested on the build host:**
- `GOOS=windows go vet` on amd64 and arm64.
- Compiling the Windows test binaries of `internal/cli` and `internal/client` (`GOOS=windows GOARCH=amd64 go test -c`), which catches a build-tag or API mistake.

Running those tests needs a Windows host. At stage 17 (section 16), the coordinator asks the owner to do two things on the Windows computer, and records both:
- run the compiled `cli.test.exe -test.run 'Lock|CFAccess|AccessHeaders'`;
- run `icacls "%AppData%\baton\cf-access.json"`, which must list only that account, SYSTEM and Administrators.

A Windows ACL check in the CLI (with `golang.org/x/sys/windows`' `GetNamedSecurityInfo`) is left for later. It could not be run or tested here, and security code that never runs is a risk of its own.

### 2.2 The command

**Shape.** `baton cf-access set --server URL`, `baton cf-access show` and `baton cf-access remove`, in the new `internal/cli/cfaccess.go`. `root.go` adds them beside the other client commands.

**`baton cf-access set --server URL`:**
- `--server` is required: the API hostname's https URL, as `baton enroll --server` names it. There is no `--allow-plain-http`.
- It takes no positional argument and no other flag of its own. The two values come from standard input only.
- **The two values' forms.** Input is split into lines. A UTF-8 byte-order mark and each `\r` are dropped, since PowerShell and Notepad add them, and empty lines are skipped. Two forms are accepted:
  - the two header lines the Cloudflare dashboard shows for the token, in either order: `CF-Access-Client-Id: <id>` and `CF-Access-Client-Secret: <secret>`, with the names in any case;
  - two bare lines: the Client ID, then the Client Secret.

  Anything else is refused. In the bare form, a first line that does not end in `.access` with a second line that does is refused as swapped, since Cloudflare's Client IDs end in `.access`. There is no other format check, so a change in Cloudflare's format cannot lock anyone out.
- **On a terminal.** Standard input is a terminal when it is an `*os.File` and `term.IsTerminal` says so. A file's mode bits are not used: `/dev/null` and `NUL` are character devices, and are not terminals.
  - Echo is off before the first prompt. Both values are read with `golang.org/x/term`'s `ReadPassword`, which works in Windows' console and in Unix terminals.
  - The prompts go to standard error: `Client ID (not shown): ` and then `Client Secret (not shown): `.
  - At either prompt, a bare value or either of the dashboard's header lines is accepted. The two lines then go through the rules above.
  - A person who pastes the dashboard's two lines at the first prompt sees neither. The paste reaches the terminal while echo is off, so its second line waits in the terminal's input, unshown, and the second `ReadPassword` reads it at once.
  - Ctrl-C at a prompt restores echo and stores nothing. Go's default exit on an interrupt runs no deferred function, so the command saves the terminal's state (`term.GetState`) and catches the interrupt while it prompts (`signal.Notify`), restoring the state before it exits.
- **Not a terminal.** Standard input is read whole, up to 4 KiB, whatever it is: a pipe, a file, `/dev/null` or `NUL`. The last two give the empty-input refusal below.
- **Git Bash (mintty) on Windows.** Its terminal reaches a native program as a pipe. So the command reads it as a pipe and waits for end of input, and mintty shows what is typed. The CLI cannot turn that echo off. The README says to run `winpty baton.exe cf-access set …` in Git Bash, or to pipe from a secret store (section 8).
- **`golang.org/x/term`** is new to `go.mod`. It is the Go project's own, under the BSD-3-Clause licence like Go, and it needs only `golang.org/x/sys`, which `go.mod` already holds. `go mod tidy` decides which requirements are marked `// indirect`. Cut line (section 17): without x/term, a terminal is refused and the README shows only the pipe.
- **It writes** `cf-access.json` (section 2.1), replacing any token stored before for any server. A directory holds one Access token, for one server.
- **It prints** (text):

  ```
  Stored the Cloudflare Access service token for https://baton-api.example.org (Client ID <id>) owner-only in <file>.
  baton enroll, session and call send it to that server only, over https.
  ```

  - When it replaced a token for another server, a third line says `It replaces the token stored for <old server>; replacing the file does not revoke that token in Access.`
  - With `--json`, it prints `{"server": …, "client_id": …, "file": …}`, and `"replaced_server"` when there was one.
- **Never shown.** No message, and no output in either form, holds the secret or any line of standard input.

`set`'s refusals. A local failure exits 1 (A11). An open directory exits 2, as `checkPrivate` does for `credentials.json`.

| Case | Message, after `baton: ` | Exit |
|---|---|---|
| No `--server` | `--server is required: the https URL of the API hostname, such as https://baton-api.example.org` | 1 |
| Not an origin | `--server: ` and `client.ParseServer`'s message | 1 |
| An `http://` server | `--server http://… is not https: Cloudflare Access headers are sent only over https, so a token is stored only for an https server` | 1 |
| A positional argument | `baton cf-access set takes no argument: it reads the Client ID and Client Secret from standard input, so that the secret is never on a command line` | 1 |
| Empty input, or neither form | `standard input must hold the service token's Client ID and Client Secret: two lines, or the dashboard's CF-Access-Client-Id: and CF-Access-Client-Secret: lines; nothing was stored` | 1 |
| Swapped | `the second line ends in .access, as a Client ID does, and the first does not: give the Client ID first; nothing was stored` | 1 |
| A value too long, empty, or not visible ASCII | `the Client ID and the Client Secret must each be 1 to 1,024 visible ASCII characters, with no space; nothing was stored` | 1 |
| Over 4 KiB | `standard input is over 4,096 bytes: it must hold only the Client ID and the Client Secret; nothing was stored` | 1 |
| The directory is open to other users | `checkPrivate`'s message | 2 |

**`baton cf-access show`:**
- It prints `Cloudflare Access service token for <server> (Client ID <id>), stored in <file>. Its secret is not shown.` With `--json`, it prints `{"server": …, "client_id": …, "file": …}`.
- With no file, it exits 1 with `no Cloudflare Access service token is stored in <dir>: baton cf-access set --server URL stores one from standard input`.
- An open file exits 2, and a damaged one exits 1, with the messages of section 2.1.

**`baton cf-access remove`:**
- It removes the file whatever its state: owner-only, open to other users, or damaged. Removing it is the safe action, so it is never refused.
- It prints `Removed the Cloudflare Access service token for <server> from <dir>. Removing it does not revoke it: if it may have leaked, revoke it in Access.` For a damaged file, `Removed <file>.` and the same second sentence.
- With no file: `No Cloudflare Access service token is stored in <dir>.`
- All three exit 0.

### 2.3 Where the headers go

**`internal/client`:**
- New: `type Access struct { Server, ClientID, ClientSecret string }`, a Cloudflare Access service token. Its `String` and `GoString` name the server and the Client ID only, so `%v`, `%+v` and `%#v` never print the secret.
- `Options.Access *Access`.
- The `Client` keeps it as `*Access`. Inside another value, fmt prints a pointer as an address, and it does not call `String` on an unexported field.
- `*Client` gains `String` and `GoString`, which name its server only. So `%v`, `%+v` and `%#v` of a client print neither the secret nor the bearer token it holds today.
- In `New`:
  - An `Access` whose `Server` is not an https origin is an error: `the Cloudflare Access token's server <server> is not an https origin`.
  - The client keeps the `Access` only when its own server is the same origin, by `SameOrigin(a, b)`: same scheme, same host ignoring case, and same port (443 when https names none). Otherwise it drops it.
  - **When it keeps one, it never follows a redirect, whatever HTTP client it was given.** With `Options.HTTP` set, `New` copies that `http.Client` and sets the copy's `CheckRedirect` to return `http.ErrUseLastResponse`. Go's redirect code strips only `Authorization`, `Cookie` and a few others on a redirect to another host. It copies `CF-Access-Client-Secret` to wherever the redirect points, over http as well. `tools/soak` passes its own client today, and slice 5's MCP server will reuse this client.
  - **When it keeps one and builds its own transport** (no `Options.HTTP`), the transport speaks HTTP/1.1 only (`Transport.Protocols`). Go's HTTP/2 transport prints every request header under `GODEBUG=http2debug=2`, and a token belongs in no log. Cloudflare's edge serves HTTP/1.1 as well.
- In `once`:
  - It copies `Options.Header` and `Request.Header` as today, but skips every key that equals `CF-Access-Client-Id` or `CF-Access-Client-Secret` ignoring case. `Header.Del` would remove only the canonical key, and a key set directly in lower case would survive it.
  - After that, when the client kept an `Access` and the request's URL is https, it sets the two headers.

  So the headers go only to that origin, only over https, and come from no other source. They never follow a redirect.
- **Nothing in Baton's code logs them.** The client logs nothing, no error it returns quotes a request header, and net/http's errors do not either. The HTTP/2 debug output above is Go's, and an Access client does not use HTTP/2.
- **Guard `client_access_origin`:** "the client sends a Cloudflare Access token's headers to any server, over http too, and after a redirect". Test `TestAccessHeadersOnlyToTheirOrigin` uses fakes that record each request's headers. Each case also checks that the fake it names received the request, so that no case passes because nothing arrived. The cases:
  - a client for the token's origin, a TLS fake A, sends both on every request;
  - a client for a second TLS fake B, holding A's token: B gets the request, with neither header;
  - plain http, with a token whose server is `https://127.0.0.1:P`, where P is a plain recorder's port: a client for `http://127.0.0.1:P` reaches the recorder, which gets neither header;
  - `New` refuses a token whose server is `http://`;
  - a client without a token, whose `Header` holds forged `CF-Access-*` headers under canonical and lower-case keys: the fake gets neither;
  - a client with A's token, whose `Options.Header` and `Request.Header` hold forged values under either case: A gets exactly the token's two values, once each;
  - redirects: a caller-supplied `http.Client` that follows redirects, with A's token. A answers 302 to B, then 302 to a plain recorder C. Neither B nor C gets a request, and the answer is A's 302, read as `EdgeRedirect` (section 3). With the guard off, the copy keeps the caller's `CheckRedirect`, and B gets the secret.

**`internal/cli`:**
- New `newClient(dir string, o client.Options) (*client.Client, error)` in `cfaccess.go`. `dir` is the configuration directory's path, or empty when there is none. When `cf-access.json` exists there, it reads the file (section 2.1), sets `o.Access`, then calls `client.New`. A damaged or open file fails the command before anything is sent. Callers that hold a `*configDir` pass its `path`, and `newCall` passes `heldCredential.dir`.
- **Every `client.New` in `internal/cli` goes through it.** There are seven today:
  - `call.go`: `newCall`'s `RunE`;
  - `enroll.go`: `newEnroll` and `askToEnrol`;
  - `session.go`: `newSessionStart`, `newSessionEnd`, `releaseHeld` and `endUnstored`. `endUnstored` gains the directory's path for this.

  `baton call` with no configuration directory sends no headers, since there is no file to read.
- **`chooseCredential` returns the directory whenever it opened one.** Today it returns an empty `heldCredential` with no `dir` when the directory holds neither `session.json` nor `credentials.json` (`call.go`'s last `return`). A host that has run `baton cf-access set` but not yet enrolled is in exactly that state. With no `dir`, `newClient` would send no headers, and section 3's fix would say no token is stored while the file is there. So `heldCredential.dir` is set as soon as the directory opens, and section 3's fix reads the file's state from that same directory.
- **`baton call --ca-file FILE`** (new). It names a PEM file of authorities to trust, besides the system's, for this call only, and is stored nowhere.
  - It applies when the directory holds no credential. A held credential keeps its own CA file, so `--ca-file` with a held credential is refused: `--ca-file is for a call with no credential held; the <kind> in <dir> names its server's own`.
  - It is what lets a host that has stored only its Access token reach a server behind a private authority before enrolling. It is also what lets the tests and the confirmation reach their TLS fakes: Go ignores `SSL_CERT_FILE` on macOS.
  - `baton call`'s help text and the README name it.
- **A different server.** When the file names a server other than the one a command talks to, nothing is sent and nothing is said, unless Access then refuses (section 3 names the mismatch). On the server's own host (`http://127.0.0.1:8080`) the file is not needed, and if present it is not sent.
- **Guard `cli_access_headers`:** "baton's client commands send no Cloudflare Access headers, so a host off the server's cannot pass Access". With it off, `newClient` leaves `o.Access` unset.
  - **Test `TestAccessHeadersOnEveryCommand`** uses a TLS fake, trusted through `--ca-file`, after `baton cf-access set` from standard input. Each of the following sends both headers on every request:
    - `baton call --server https://… --ca-file …` from a directory that holds only `cf-access.json`;
    - `baton enroll --code`;
    - `baton session start`;
    - `baton call`, with a read and with a keyed write;
    - `baton session end`;
    - `baton session start --replace` and `baton enroll --replace`, which reach `releaseHeld`;
    - `endUnstored`'s path, a `session start` into a directory made read-only after the lock.
  - **It also checks the other way.** Both cases run from a directory that holds only the first fake's `cf-access.json`, and each checks that the second server received the request:
    - `baton call --server https://<second fake> --ca-file …`: the second fake gets neither header;
    - `baton call --server http://127.0.0.1:<port>`, with a plain recorder on that port: the recorder gets neither header.
- **`TestClientCommandsUseNewClient`:** it reads `internal/cli`'s non-test Go files and finds `client.New(` only in `newClient`. It is a source check, with no guard case.
- **`TestClientReadsNoEnvironment`:** it reads the non-test Go files of `internal/cli` and `internal/client`. The only `os.Getenv`, `os.LookupEnv`, `os.Environ` or `syscall.Getenv` it may find is `root.go`'s for `EnvConfigDir`. It checks Baton's own code only. What Go's standard library reads (section 2.1) is outside it. (`internal/config` reads `BATON_DATABASE_URL` for the server. It holds no client secret, and it is outside these two packages.)
- **Guard `cli_access_private`:** "a Cloudflare Access file that other users can read is used". `TestAccessFileMustBeOwnerOnly` is Unix only, and skips on Windows saying why. With the file at mode 0644, `baton enroll`, `baton session start`, `baton call` and `baton cf-access show` each exit 2 and send nothing. `baton cf-access remove` removes it, exit 0.
- **Tests of the command:**
  - `TestCFAccessSet`: both forms, the byte-order mark and CRLF, the swap, every refusal in section 2.2's table, mode 0600, the replace line, and `/dev/null` as standard input (the empty-input refusal).
  - `TestCFAccessSetAtATerminal` (macOS and Linux; skipped on Windows, which stage 17 covers). It runs the command with a pseudo-terminal as standard input and standard error, opened through `/dev/ptmx` with `golang.org/x/sys/unix`. Once the first prompt appears, it writes the dashboard's two lines in one write to the terminal's other end, and reads all the terminal shows. The prompts appear. The secret appears nowhere in what the terminal shows, nor on standard output. The file holds it. A second case pastes the two bare lines. A third runs the command in a child process whose controlling terminal is the pseudo-terminal, and sends Ctrl-C at the first prompt: nothing is stored, and the terminal's echo is on again.
  - `TestCFAccessSetTakesNoArgument`: a positional argument is refused with its message, and the command's own flags are exactly `--server`.
  - `TestCFAccessShowAndRemove`, with `remove` on an open file and on a damaged one.

### 2.4 Never shown

`TestAccessSecretNeverShown` uses an obviously fake secret, `fake-secret-for-tests-not-a-token-0000`, and a Client ID of `fake-id-for-tests.access`. It runs:
- `baton cf-access set` in both forms, and once for each refusal, with the secret in the input;
- `show`, and `show` on a damaged file that holds the secret;
- `enroll`, `session start`, `session end` and `call` against fakes that answer 200, a problem document, an Access sign-in redirect, an Access 403 page and a 502 page.

It checks three things:
- the secret appears in no standard output, no standard error and no returned error;
- `cf-access.json` is the only file in the directory that holds it;
- `client.Access`, a `*client.Client` holding it, and the CLI's file struct, each formatted with `%v`, `%+v` and `%#v`, never show it.

### 2.5 The API hostname's block list

**The list.** The owner's Access application "Baton API, people-only paths" blocks these on `<api-host>`, for everyone:
- `/v1/auth/*`
- `/v1/setup`
- `/v1/password-links/*`
- `/v1/enrolment-requests`
- `/v1/enrolment-requests/*`

A pattern ending `/*` covers every path below it. One without covers that path only, as Access matches them.

**Where it lives.** In non-test code, the new `internal/api/apihost.go`:
- `APIHostBlocked` holds the patterns.
- `APIHostOpen` holds the credential-free routes left open, each by method and route.
- `BlockedOnAPIHost(path)` reports whether a pattern covers a path.

The test reads them. So do the CLI's 403 message (section 3) and the fake Access proxy (section 14), so all three use one list.

**The operations that take no Baton credential**, from `baton ops --json` at d2c7797. "No Baton credential" means none of web session, agent session, CLI session, connection token or personal token:

| Operation | Route | Credential kinds | On `<api-host>` |
|---|---|---|---|
| `auth.login` | `POST /v1/auth/login` | none | blocked |
| `setup.complete` | `POST /v1/setup` | link | blocked |
| `password.link_accept` | `POST /v1/password-links/accept` | link | blocked |
| `enrolment.request` | `POST /v1/enrolment-requests` | none | blocked |
| `enrolment.status` | `GET /v1/enrolment-requests/self` | enrolment request | blocked |
| `connection.enroll` | `POST /v1/enroll` | enrolment code, enrolment request | open, in `APIHostOpen`: guarded by Baton's per-address back-off on wrong codes and by the zone's rate rule |
| `build.list` (G16) | `GET /v1/builds` | none | open, in `APIHostOpen` (section 10) |
| `build.download` (G16) | `GET /v1/builds/{os}/{arch}` | none | open, in `APIHostOpen` (section 10) |

Without G16, `APIHostOpen` holds `connection.enroll` alone.

**The test.** `TestAPIHostBlockList`, in the new `internal/api/apihost_test.go`, checks five things:
1. Every routed operation whose credential kinds are only link, enrolment code, enrolment request or none, or that takes link, none or enrolment request at all, sits under a blocked pattern, unless its method and route are exactly an `APIHostOpen` entry. Another method or route fails, under `/v1/builds/` too.
2. No blocked pattern covers an operation that a session token, a connection token or a personal token may call. So agents on other hosts lose nothing to the list.
3. No blocked pattern covers an `APIHostOpen` route.
4. `README.md`'s Cloudflare section names each pattern in code font in its block-list sentence, and names no other `/v1/` pattern there. Its next sentence names each `APIHostOpen` route, by method and path, as the credential-free routes left open. So the instructions the owner follows in the dashboard cannot drift from the list.
5. A self-test runs the checker on the real operations plus two made up for it. One is `link.made_up` (`POST /v1/made-up-links/accept`, link). The other, with G16, is `build.made_up` (`GET /v1/builds/made-up`, none). It must report exactly those. So a new such operation fails the test until the list, the README and the dashboard change.

The failure message says what to do: `<operation> (<route>) takes no Baton credential and is not on the API hostname's block list: add its path to APIHostBlocked and to the README's block list, and have the owner add it to the API hostname's people-only application in Access`.

It is a test of data, not a runtime guard, so it has no guard case.

`GET /v1/openapi.json` takes no credential and is reachable with a service token. It is the API's public description, the same as `api/openapi.json` in the repository, and holds no data. The test names it as allowed.

**Baton and Access read a path alike.** Access matches the patterns against the path as it sees it. Go's ServeMux routes Baton's API by the escaped path, unescaping each segment, so both `/v1/%61uth/login` and `/%76%31/auth/login` reach `auth.login`. Whether Access, or the tunnel's `^/v1/` route, treats such a path as `/v1/auth/login` depends on URL normalization that this step cannot pin. So Baton refuses any API request whose path holds a %-escape.
- **No API path needs one.** Workspace keys, ticket and decision keys (`PA-7`, `PA-D3`), handles and ids are letters, digits, `.`, `_` and `-` by their patterns, as are G16's systems and architectures.
- **Paths with `//`, `.` or `..` never reach a handler.** ServeMux answers them with a redirect to the clean path. The CLI does not follow it, and anything that does reaches Access again with the clean path, which Access then checks.
- **The check.** `isAPI(r.URL.Path) && strings.Contains(r.URL.EscapedPath(), "%")`. `r.URL.Path` is the decoded path, so an escaped `/v1` counts as the API's. `EscapedPath` is the path as sent.
- **Where.** First in the credential layer, in `internal/httpapi/credential.go`, before the credential is read. That layer is the first to know the client's address. The UI layer before it passes every decoded `/v1/` path on.
- **The answer.** `400 validation_failed` on `path`. Detail: `This path holds a %-escape; the API's paths never need one.` Fix: `Send the path as the API reference writes it.`
- **It is recorded** in the security-event stream, as code `validation_failed` with rule `path_escaped`, from the client's address by the trusted-proxy rule (`clientAddrOnly`). The owner's weekly look at the table then shows attempts to get past Access.
- **Guard `api_path_unescaped`:** "a /v1/ path with %-escapes is served as its unescaped form, so it can pass an Access block on the plain path". Test `TestEscapedAPIPathRefused` runs on both engines. Each of these is refused `400 validation_failed`, `field` `path`, with no handler run and one security event recorded:
  - `GET /v1/%61uth/session`
  - `POST /v1/%61uth/login`
  - `GET /v1/enrolment-requests/%73elf`
  - `POST /v1/s%65tup`
  - `GET /%76%31/auth/session`
  - `POST /v1%2Fauth%2Flogin`

  The plain paths answer as before, and the UI's paths outside `/v1/` are not affected.

### 2.6 Files G4 touches

- `internal/client/client.go`: `Access`, `Options.Access`, `SameOrigin`, `Client`'s `String` and `GoString`, `New`'s redirect and protocol rules, and `once`'s headers.
- `internal/cli/cfaccess.go` (new): the commands, `readAccess`, `newClient`, and the edge messages of section 3, or those in `internal/cli/edge.go`.
- `internal/cli/configdir.go`: the file's constant and comment.
- `internal/cli/root.go`: the command.
- `internal/cli/call.go`, `enroll.go`, `session.go`:
  - the seven calls through `newClient`;
  - `chooseCredential`'s directory;
  - `baton call --ca-file`;
  - in `session.go`, section 3's 401 rule in `newSessionEnd` and `releaseHeld`.
- `internal/api/apihost.go` (new): `APIHostBlocked`, `APIHostOpen` and `BlockedOnAPIHost`.
- `internal/httpapi/credential.go`: the %-escape refusal and its security event.
- The tests in sections 2.3 to 2.5. `internal/client/guardcases.txt`, `internal/cli/guardcases.txt` and `internal/httpapi/guardcases.txt` get the rows of section 11.
- `go.mod` and `go.sum`: `golang.org/x/term`.
- `internal/app/importgraph_test.go`: the placements of `internal/edgetest` and `tools/fakeaccess` (section 14), once the coordinator rules them (RQ3).

## 3. When Access refuses

The client follows no redirect, so it sees Access's answer itself. `once` sets a new `Response.Edge` on any answer that is not 2xx and carries no problem document. Baton's handlers answer every refusal under `/v1/` with a problem document, so an answer without one came from something in front of Baton. The one other source is Go's HTTP server refusing a request before Baton's handlers see it, such as a 431 for headers over 64 KB, which reads as `EdgeOther`.

```go
// Edge says that an answer came from something in front of Baton, not
// from Baton: Cloudflare Access's sign-in or refusal, one of Cloudflare's
// error pages, or a redirect, which Baton's API never sends.
type Edge struct {
	Kind       EdgeKind // EdgeSignIn, EdgeRefused, EdgeErrorPage, EdgeRedirect, EdgeOther
	Cloudflare bool     // the answer has a Cf-Ray header, or Server: cloudflare
	Ray        string   // Cf-Ray, for Cloudflare's logs; an id, not a secret
	Location   string   // a redirect's target, resolved against the request's URL: scheme, host and path, without its query
}
```

`Location` is resolved with `resp.Location()`, since a redirect's `Location` may be relative, as ServeMux's own clean-path redirect is.

**How it reads each answer:**
- **A sign-in (`EdgeSignIn`):** a 3xx whose resolved `Location` host ends `.cloudflareaccess.com` or whose path holds `/cdn-cgi/access/`. Also a 401, which Access sends instead of the redirect when the application is set to answer 401 for a Service Auth policy.
- **A refusal (`EdgeRefused`):** a 403. Access's Block policy answers so, and per the study a Service Auth policy that does not name the token may too.
- **An error page (`EdgeErrorPage`):** 429, 502, 503, 504, 520 to 527 and 530.
- **A redirect (`EdgeRedirect`):** any other 3xx.
- **Other (`EdgeOther`):** anything else.

The CLI turns `Edge` into a plain message in `refused`, through a new `edgeError` in `internal/cli`.
- The message names the method, path and server.
- `<ray>` stands for `, Cf-Ray <id>` when the answer has one, and nothing otherwise.
- Without a Cloudflare marker, "Cloudflare Access" and "Cloudflare" become "a proxy in front of Baton".
- Fixes name "whoever manages the Cloudflare account", not a role in Baton. In Baton, "owner" is a workspace role label, and the instance's role is operator.

| Answer | Message, after `baton: ` | Exit |
|---|---|---|
| Sign-in | `Cloudflare Access answered POST /v1/enroll at https://baton-api.example.org with its sign-in (302<ray>), not Baton: it did not accept this host's service token.` and the token fix, below | 4 |
| Refusal, on a blocked path (`api.BlockedOnAPIHost`) | `Cloudflare Access refused POST /v1/enrolment-requests at https://baton-api.example.org (403<ray>) before Baton saw it: the API hostname blocks sign-in, setup, password links and enrolment requests, which are for people on the people's hostname. Fix: enrol with baton enroll --code` | 2 |
| Refusal, on any other path | `Cloudflare Access refused GET /v1/workspaces at https://baton-api.example.org (403<ray>) before Baton saw it: its policy for the API hostname did not admit this host's service token.` and the token fix, below | 2 |
| Another redirect | `https://baton-api.example.org answered GET /v1/workspaces with a redirect (301) to https://elsewhere.example.org/v1/workspaces, which Baton's API never sends, so it was not followed and no token went there. Fix: check --server; it must be Baton's own origin` | 1 |

**The token fix** depends on the Access file:
- **No file:** `Fix: no Cloudflare Access service token is stored in <dir>; store this host's with baton cf-access set --server https://baton-api.example.org (it reads standard input)`.
- **The file names another server:** `Fix: <file> holds the token for <other>, not https://baton-api.example.org; use --server <other>, or store this server's token with baton cf-access set --server https://baton-api.example.org`.
- **The file names this server:** `Fix: the token in <file> may be wrong, expired or revoked, or not named in the API hostname's policy; ask whoever manages the Cloudflare account for a new one and store it with baton cf-access set --server https://baton-api.example.org`.

**`Response.Err()` reads it too.** When `Edge` is set, `Err()` returns a new `*EdgeError` rather than today's `*StatusError`.
- Its message holds the status, the kind, the method and path, and the `Cf-Ray` id, with no excerpt of the body.
- Some messages quote `Err()` directly, such as `releaseHeld`'s "which may still be live (checking it got %v)". Each of them then reads plainly, with no site having to know about edges, and none quotes 200 characters of Cloudflare's HTML.

**A 401 that is not Baton's never ends a session's record.** Two places take any 401 to mean the held session has ended, and remove `session.json`:
- `newSessionEnd`, at `case res.Status == http.StatusUnauthorized`;
- `releaseHeld`, which `baton session start` and `baton enroll` run, where a 401 falls past the refusal and reaches "Ended now, or before (401): the file holds nothing usable".

Access sends a 401 for a missing, wrong or expired service token when its application is set to answer 401 for Service Auth, the setting section 16 recommends. In those places the CLI would then forget a session that is still live on the server. That leaves its token live with no record, the very case guard `cli_session_replace` exists to prevent.

So in both places a 401 means "ended" only when it carries a problem document (`res.Problem != nil`, which is the same as `res.Edge == nil`). A 401 that is not Baton's is a sign-in, with exit 4 and the sign-in message above. `session.json` stays, and `baton session start` and `baton enroll` refuse before they send anything new.
- **Guard `cli_edge_401_kept`:** "baton session end, session start and enroll take a 401 that is not Baton's (Access's sign-in) to mean the held session has ended, and forget a session that may still be live".
- **Tests:**
  - `TestSessionStartRefusesALiveHeldSession` and `TestEnrollRefusesALiveHeldSession` gain a case where the fake answers the check, or `--replace`'s end, with an Access 401 page. The command exits 4, `session.json` is unchanged, and no `session.start` or `connection.enroll` was sent.
  - The new `TestSessionEndKeepsTheFileOnAnAccess401`: `baton session end` gets an Access 401 page, exits 4, and `session.json` is unchanged.

  With the guard off, each fails.
- **`pollApproval`** (`baton enroll --request`) is unchanged. Enrolment requests never pass Cloudflare: they are blocked on `<api-host>`, and `<host>` admits only people. A Cloudflare 429 page there would read as `slow_down` and wait longer, which is harmless.

**Exit codes, settled within the plan (PG2).** A11 already maps a 401 to 4 and a 403 to 2 by status, problem document or not. A sign-in redirect means the same as Access's 401, so it exits 4 too. Today it exits 1. A refusal stays 2. No exit code is added.

**`baton call` prints no proxy page.** It prints a body on standard output only when the body is Baton's: a 2xx answer or a problem document. For an `Edge` answer standard output stays empty, since an HTML page is nothing a script can read, and standard error carries the message. This holds in the time-out path too, which prints the last answer (PG11).

Error pages are section 5's.

**Tests:**
- `internal/client`: `TestEdgeClassified` gives each answer shape its `Kind`, `Cloudflare`, `Ray` and `Location`. The query is dropped, and a relative `Location` is resolved. A problem document with any status gets no `Edge`.
- `internal/cli`: `TestCallExitCodes` gains these rows:
  - a sign-in redirect to `https://<team>.cloudflareaccess.com/cdn-cgi/access/login/…` (4);
  - a 401 HTML page with `Cf-Ray` (4);
  - a 403 HTML page with `Cf-Ray` on `/v1/enrolment-requests` (2), and on `/v1/workspaces` (2);
  - another redirect (1).

  Section 5's rows follow.
- `internal/cli`: `TestEdgeMessages` checks each message above, the blocked-path and other-path refusals, each variant of the token fix, and that standard output is empty.

## 4. G5: the long-poll cap

**Cloudflare's time limit.** Cloudflare answers 524 when the origin has not answered within its time limit. The coordinator's study reads that limit as 125 s, and other Cloudflare documentation gives 100 s. 90 is under both, so nothing in this step depends on which is right, and no message quotes a number.

**The flag.** `baton serve --max-poll-wait SECONDS`: the longest a long-poll (`event.read`'s `wait`) is held. It takes 1 to 600, and defaults to 600, A9's maximum. Behind Cloudflare it is 90.
- `internal/config`:
  - `Config.MaxPollWait int`, in seconds. `Default()` sets 600. Zero, as a hand-built `Config` in a test has it, means 600.
  - `BindServe` adds `--max-poll-wait`, with the help text `the longest a long-poll (event.read's wait) is held, in seconds: 1 to 600 (behind Cloudflare, 90)`.
  - `Resolve(true)` refuses a value outside 1 to 600 with `--max-poll-wait <n> must be 1 to 600 seconds: event.read's wait is at most 600`. `serve` exits 2 on it, as on every `Resolve` error.
- `internal/cli/serve.go`: the `Use` string names `[--max-poll-wait SECONDS]`.
- `internal/feed`:
  - `Feed.maxWait time.Duration`. The module's `Bind` sets it from `d.Config.MaxPollWait`.
  - `read` lowers the parsed `q.wait` to `maxWait` before `poll`. `poll`'s deadline, and the slot `polls.acquire` holds until it, follow from the lowered wait.

**How a capped wait answers.** `200`, with the empty page, exactly as a wait that ran out answers:
- `events` is empty and `has_more` false;
- `next_after` is the head it read, and `head_seq` that head;
- `epoch` is as on every page.

There is no new field and no new header. A9 already has a client poll again on an empty page, and a page can already end early, at a shutdown. The API keeps `wait`'s maximum of 600, so `api/openapi.json` is unchanged by the cap. A `wait` over the cap is not refused, so an agent that asks for 300 keeps working and is answered at 90.

**The CLI's own waits:**
- `baton call event.read wait=N` sets its time-out to N + 30 s (`pollMargin`), so a capped answer arrives well inside it. The CLI does not change `wait`. The server's cap is the one rule, in one place.
- Every other request has 60 s (`requestTimeout`), under Cloudflare's limit. `baton update` (G16) has its own, for a download (section 10).
- `baton enroll --request` polls with short requests; its 15 minutes pass between them. Through `<api-host>`, enrolment requests are blocked anyway.
- So the only request of the CLI that can outlive Cloudflare's limit is a long-poll whose `wait` passes that limit, sent to a server without the cap. Cloudflare answers it 524, which section 5 reports with the fix and does not retry.

**Guard `poll_wait_cap`:** "a long-poll waits the wait it asked for, past the server's --max-poll-wait". Test `TestPollWaitCapped` runs on both engines, with a cap of 1 s. On a quiet workspace, `event.read` with `wait=30` answers within 1 to 3 s with the empty page, `next_after` equal to the head. A commit during the cap still wakes it, as `TestLongPollWakesOnCommit` already shows without the cap.

**`TestMaxPollWaitFlag`** (`internal/cli`): the default is 600; 90 is accepted; 0 and 601 are refused with the message above and exit 2.

## 5. G8: Cloudflare's error pages

**Today.** The client retries only problems that Baton marks retryable (A11). A proxy's error page ends the CLI at once with exit 1.

**The change** is in `client.Do`'s `retryable`. An `EdgeErrorPage` answer (429, 502, 503, 504, 520 to 527, 530, with no problem document) is retried within the client's existing limits: 4 attempts, a 30 s budget for waiting between them, and the caller's deadline. It is retried only for these requests:
- **A read:** `GET` or `HEAD`.
- **A keyed write:** a body that is a JSON object with a non-empty top-level `idempotency_key` string. `Do` reads it from `Request.Body`, so no caller has to say. Baton applies a keyed write once and answers a repeat from its idempotency record. That is A11's rule for `outcome_unknown`, which is retryable only under a key (ruling R6). The design says the same: only a request with an idempotency key may be resent safely.
- **Except a 524 on a long-poll** (a query with `wait` over 0). Cloudflare cut it at its time limit, and the same wait would be cut again.

**`Response.EdgeRetryable`** (new) is set by `Do` on every answer: true when the request is one of those above, so that an edge page on it may be retried. `exitCode` reads it (below), since whether a page could be retried depends on the request, which `exitCode` does not see.

A write without a key is never resent. The edge page may have come after Baton committed it (a 520, 524, or a 502 mid-answer). Resending a `ticket.update` would then be refused 409, and resending a `session.start` or a `connection.enroll` would leave a token live with no record. So the CLI says the outcome is unknown and how to check.

**The wait before a retry:** `Retry-After` when the page gives one. Otherwise 10 s for a 429, which is the zone's rate rule's block, and otherwise 1 s, then 2 s, then 4 s. `Options.EdgeDelay` sets the first wait (default 1 s). The CLI passes a package variable that `export_test.go` shortens, so the CLI's tests do not sleep.

**What the CLI says** after a page that was not retried, or whose retries were spent. `<status>` is the page's status. `<why>` depends on it:
- **530:** `the tunnel to Baton is down: the server's host may be asleep or offline`;
- **502, 504, 520, 521, 522, 523:** `Baton did not answer through the tunnel: it may be stopped or restarting, or its host asleep`;
- **524:** `Baton took longer to answer than Cloudflare waits`;
- **503, 525, 526, 527:** `Cloudflare could not pass the request to Baton`;
- **429:** `Cloudflare's rate rule refused it: too many requests from this address`.

| Case | Message, after `baton: ` | Exit |
|---|---|---|
| A read or keyed write, retries spent | `Cloudflare answered GET /v1/workspaces at https://baton-api.example.org with its <status> page<ray>, not Baton, after 4 attempts: <why>`. When the budget stopped it: `(not retried: waiting 4s more would pass the client's 30s retry budget)`. A keyed write adds: `; sending it again with the same idempotency_key is safe: Baton applies it once` | 6 |
| A write without a key | `Cloudflare answered PATCH /v1/tickets/PA-7 at https://baton-api.example.org with its <status> page<ray>, not Baton: <why>. Whether it took effect is unknown, so it was not sent again. Fix: read what it changes before sending it again; a change sent with expected_version that took effect is refused 409 if sent again` | 1 |
| The same, on `baton enroll --code` | adds: `; the enrolment code may be spent: if enrolling again is refused 401, ask an admin to add the connection again for a new code` | 1 |
| The same, on `baton session start` | adds: `; a session may have started with no record here: it ends within 24 hours, or when its human or an admin revokes it (session.revoke)` | 1 |
| A 524 on a long-poll | `Cloudflare cut the long-poll GET /v1/workspaces/PA/events at https://baton-api.example.org at its time limit for an answer (524<ray>); it was not retried, since the same wait would be cut again. Fix: keep wait at 90 or less, and start the server with --max-poll-wait 90` | 1 |

`exitCode` reads `Response.Edge` before the status rules. An error page with `EdgeRetryable` set, whether or not its retries ran, exits 6, as A11's "retryable, once the retries are spent" says. Any other edge page exits 1.

**A lost answer to a keyed write that returns a secret** (`proposal.collect`'s enrolment code, for one) is replayed without the secret, as Baton replays every secret: shown once, never again. Retrying does not make that worse, since the first answer is lost either way, and the replay says what it holds. Connections on other hosts have no `provision` scope, so this reaches only `proposal.collect`.

**Text this makes untrue, rewritten in the same commit** (R114):
- `internal/client/client.go`'s package doc: the client "retries what the server marks retryable, honouring retry_after_ms, and never a 409, and a proxy's error page on a read or a keyed write (appendix A11)".
- `retryable`'s doc, the same way.
- Guard `client_only_marked`'s meaning narrows to problem documents: "the client retries a 429 or 503 problem document the server did not mark retryable".
- `call.go`'s `Long`, and the README and A11 rows of section 8.

**Guards and tests:**
- **`client_edge_retry`:** "the client never retries a proxy's error page on a read". Test `TestEdgeErrorsRetried`:
  - a 502, 520 and 530 on a `GET` are each retried and then succeed;
  - four in a row spend the attempts;
  - a 429 with `Retry-After: 1` waits 1 s;
  - `Options.EdgeDelay` is honoured;
  - `EdgeRetryable` is set.
- **`client_edge_unkeyed_write`:** "the client resends a write without an idempotency key after a proxy's error page". Test `TestEdgeErrorOnUnkeyedWriteNotRetried`: a `POST` and a `PATCH` without a key are sent once, with `EdgeRetryable` false, and a `POST` with a key is retried.
- **`client_edge_poll_524`:** "the client retries a 524 on a long-poll, which Cloudflare would cut again". Test `TestEdge524OnLongPollNotRetried`: a 524 on `GET …?wait=30` is sent once, and a 524 on a `GET` without `wait` is retried.
- **`TestRetriesOnlyMarked` changes one row.** Its HTML 503 answer is a `GET` today, and under G8 a read is retried. The row becomes a `POST` without a key, which is still sent once. Its problem-document rows, which guard `client_only_marked` covers, are unchanged.
- **`TestCallExitCodes`** today ends with the row `{"a proxy's error page", 502, nil, cli.ExitFailure}` for a read. That row becomes 6, and these join it:
  - a 502 on a `PATCH` without a key (1);
  - a 502 on a keyed `POST` (6);
  - a 524 on `event.read` with `wait` (1);
  - a 429 page (6).

## 6. G11: `--trusted-proxy-header cf-connecting-ip`

**The flag:**
- `internal/config` gains `HeaderCFConnectingIP = "cf-connecting-ip"`. `Resolve` accepts it, and its refusal names all three: `--trusted-proxy-header %q must be x-forwarded-for, forwarded or cf-connecting-ip`. `BindServe`'s help text and `serve.go`'s `Use` string name it too.
- `internal/httpapi/credential.go` gains `headerCFConnectingIP`, since `httpapi` does not import `config`. A test pins it equal to the config constant, beside the `headerForwarded` pin in `TestOnlyTheConfiguredForwardingHeader`.
- **`forwardedFor`.** With `header == headerCFConnectingIP`, it returns the one value of `CF-Connecting-IP` as a one-hop list. It returns no hop at all when there is no value, more than one header line, or a comma in the value.
  - `clientAddrOnly`'s walk then takes that address when the peer is a trusted proxy. With no hop, it takes the peer's own address.
  - `X-Forwarded-For` and `Forwarded` are ignored, as the header not named always is.

**What it protects.** Cloudflare's edge sets `CF-Connecting-IP` to the address that connected to it, and overwrites any copy a visitor sent. So with this header, Baton's view of a visitor's address no longer depends on how cloudflared, or any hop between, builds `X-Forwarded-For`.
- Today cloudflared passes Cloudflare's `X-Forwarded-For`, and Baton reads its right-most hop that is not a trusted proxy. That is correct, but a change in how cloudflared builds the header could move the client's hop.
- The addresses that depend on this are a session's address binding, sign-in back-off, the back-off on wrong enrolment codes, the address shown on an enrolment request, and the security-event stream's addresses.

**What it does not protect:**
- **A local process.** Any process on the server's host that connects to `127.0.0.1:8080` directly can send `CF-Connecting-IP` with any address, as it can send `X-Forwarded-For` today. Only G10, the proxy on its own Unix socket, closes that.
- **Another proxy.** A request through a trusted proxy that does not set the header gets that proxy's own address, and all such requests share one throttle bucket. So name `cf-connecting-ip` only when Cloudflare's tunnel is the only proxy in front of Baton.
- **Pseudo IPv4.** With Cloudflare's Pseudo IPv4 set to overwrite headers, `CF-Connecting-IP` holds a made-up IPv4 address. Leave Pseudo IPv4 off, or at "add header", on Baton's zone.

**Tests.** The existing guard `proxy_header` covers them.
- `TestOnlyTheConfiguredForwardingHeader` gains these rows, with `cf-connecting-ip` configured:
  - `CF-Connecting-IP: 198.51.100.7` beside a forged `X-Forwarded-For: 203.0.113.9` and `Forwarded: for=203.0.113.10` gives 198.51.100.7;
  - `X-Forwarded-For: 203.0.113.9` alone gives the peer's 127.0.0.1;
  - `2001:db8::7` gives `2001:db8::7`;
  - a comma-separated value gives 127.0.0.1;
  - `not-an-address` gives 127.0.0.1;
  - two header lines give 127.0.0.1.

  With the guard off, the old branch reads `Forwarded` and then `X-Forwarded-For`, so the first row fails.
- `TestForgedForwardedForIgnored` (guard `trusted_proxy`) gains a row: `CF-Connecting-IP` from an untrusted peer gives the peer's address.
- `internal/httpapi/guardcases.txt` gains no row: the existing `proxy_header` and `trusted_proxy` rows run these tests on both engines.

## 7. G13: builds for Linux, Windows and macOS

**The recipe**, in the README, run from a clean checkout of the commit to ship:

```sh
git status --porcelain            # must print nothing
mkdir -p dist
for target in linux/amd64 linux/arm64 windows/amd64 windows/arm64 darwin/amd64 darwin/arm64; do
  os=${target%/*}; arch=${target#*/}; ext=; [ "$os" = windows ] && ext=.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "dist/baton-$os-$arch$ext" ./cmd/baton
done
(cd dist && shasum -a 256 baton-* > SHA256SUMS)
go version -m dist/baton-windows-amd64.exe | grep -E 'vcs\.(revision|modified)'
```

- **Pure Go.** `modernc.org/sqlite` and pgx need no C compiler, so `CGO_ENABLED=0` builds every target from any system. The builder checks all six in the build. The coordinator's record says windows/amd64 and windows/arm64 built on 2026-10-23, and this plan's three cross-builds built at d2c7797.
- **macOS.** The darwin builds are G16's. Go's linker signs a darwin/arm64 binary ad hoc, which is what macOS needs to run it. A binary fetched by `curl` or `baton update` carries no quarantine mark, so Gatekeeper does not stop it.
- **Without the UI.** In a fresh checkout `web/dist` holds only `.keep`, so the binary serves the one-line "not built" page in place of the UI. A host that only runs agents needs no UI. Such a build is 35 to 38 MB.
- **With the UI,** for a binary that serves people: run `cd web && npm ci && npm run build && cd ..` first. It writes `web/dist`, which git ignores, and the binary embeds it.
- **`-trimpath`** keeps the build host's paths out of the binary. `dist/` is in `.gitignore` already.
- **No script.** The recipe is a few lines, and a script would need tests of its own. The confirmation runs the README's lines as written.

**How a host checks the build's commit:**
- `baton version --json` prints the full `commit`, and `modified` when the tree had changes. The text form shows 12 characters of the commit. Both read `debug.ReadBuildInfo`, as `version.go` does today.
- `go version -m FILE` shows `vcs.revision` and `vcs.modified` on the build host before anything runs it.
- The builder sends the commit and `SHA256SUMS` separately from the binary. The host compares `sha256sum baton` on Linux, `shasum -a 256 baton` on macOS, or `Get-FileHash .\baton.exe -Algorithm SHA256` in PowerShell.
- A binary whose version says `modified` is not shipped.
- `-ldflags "-X baton/internal/cli.Version=…"` sets a version for a release. This step sets none.

## 8. G15 and the product docs

**The README's new section, "Behind a Cloudflare tunnel with Access",** after *Enrolling an agent*. It says what is true now:
- **The layout.** Baton listens on loopback on its host. A Cloudflare tunnel, whose connector runs on that host, publishes two hostnames:
  - `<host>` for people, behind an Access application that admits named people (a one-time PIN, or an identity provider);
  - `<api-host>` for agents on other hosts, behind an Access application that admits only the service tokens its Service Auth policy names, plus a second application that blocks the people-only paths.

  Agents on the server's own host use `http://127.0.0.1:8080`. They never pass Cloudflare, need no service token, and keep working when the internet is down.
- **The server's flags,** one line each: `--public-url https://<host> --trusted-proxy 127.0.0.1/32 --trusted-proxy-header cf-connecting-ip --max-poll-wait 90`, and with G16 `--cli-builds DIR`.
- **The tunnel's routes.**
  - `<host>` goes to `http://127.0.0.1:8080`. Write `127.0.0.1`, not `localhost`, since that is the address Baton trusts.
  - `<api-host>`, path `^/v1/`, goes to the same, with the HTTP Host Header set to `127.0.0.1:8080`, since Baton answers only its public hostname and loopback names.
  - Both routes use "Protect with Access".
- **The block list,** quoted exactly as `TestAPIHostBlockList` checks it. Its next sentence names the credential-free routes left open: `POST /v1/enroll`, and with G16 `GET /v1/builds` and `GET /v1/builds/{os}/{arch}`.
- **On an agent's host:** the binary (section 7), outbound https to `<api-host>`, then:

  ```sh
  baton cf-access set --server https://baton-api.example.org   # asks for the Client ID, then the Client Secret, and shows neither
  baton enroll --server https://baton-api.example.org --code bt_e_… --host-label box-w
  baton session start --role PA=implementer
  baton call ticket.list ws=PA
  ```

  - The enrolment command Baton shows names its public URL, `https://<host>`, which admits only people. On another host, use `https://<api-host>` instead; on the server's own host, `http://127.0.0.1:8080`.
  - Always `--code`: enrolment requests are blocked on `<api-host>`.
  - Behind a private certificate authority, `--ca-file` on `baton enroll`, `baton session start`, and on `baton call` before enrolling.
  - Long-polls are answered within the server's `--max-poll-wait`.
  - What the CLI says when Access refuses (exit 4 or 2), and Cloudflare's error pages: retried on reads and keyed writes, exit 6, and exit 1 for a write without a key, whose outcome is unknown.
- **Typing and piping the token.**
  - Use the prompt: it shows neither value, and it accepts the dashboard's two lines pasted at once.
  - To pipe, pipe only from a secret store, or from variables the environment already holds: `printf '%s\n%s\n' "$CF_ID" "$CF_SECRET" | baton cf-access set …`, or PowerShell's `Get-Secret`. The shell's own `printf` is a builtin, so the values never appear in the process list.
  - Never type the secret into a command line, a pipeline included. The shell's history keeps it: PowerShell's PSReadLine in `%AppData%\Microsoft\Windows\PowerShell\PSReadLine\ConsoleHost_history.txt`, and a Unix shell in `$HISTFILE`.
  - `baton cf-access remove` and a replacing `set` do not revoke the old token in Access. If it may have leaked, revoke it there.
- **Windows:**
  - `baton.exe` from the windows/amd64 or windows/arm64 build, checked with `baton.exe version`.
  - The configuration directory is `%AppData%\baton`, with what protects it and where never to put it (section 2.1).
  - `baton.exe cf-access set --server https://…` asks for both values in a console, PowerShell or Windows Terminal, and shows neither.
  - In Git Bash (mintty), run `winpty baton.exe cf-access set …`, or pipe from a secret store. Without `winpty`, mintty shows what is typed.
  - For JSON bodies in PowerShell, use `--body-file`, or `--body -` with a here-string, since PowerShell passes quotes to native programs differently from version to version.
- **Cloud environments.** Their disks do not last.
  - Keep `cf-access.json` and `credentials.json` as the environment's secrets. At each session's start, restore both owner-only (`chmod 600` in a `chmod 700` directory) into the directory `BATON_CONFIG_DIR` names. Or pipe the two values from the environment's secrets into `baton cf-access set`, as above.
  - Use one connection per environment, with no `provision` or `decide` scope and no grants. Address binding is `off` only there, where the address moves.
  - **An egress proxy that decrypts TLS** sees the service token and the connection token in clear. Go's HTTP client follows `HTTPS_PROXY`, and on Linux trusts the authorities `SSL_CERT_FILE` names. Allow `<api-host>` through without inspection, or treat both tokens as exposed: a shorter expiry, and revoke both at any doubt.
- **Never set `GODEBUG=http2debug` for the CLI.** Go's HTTP/2 debug output prints every request header, tokens included. The CLI speaks HTTP/1.1 to a server it holds an Access token for, but a bearer token to any other https server still goes over HTTP/2.
- **The two locks.**
  - The service token gets a request to Baton, and the connection token says which agent it is and what it may do. Neither alone is enough.
  - Use one service token per host, named in the policy, with an expiry.
  - The human-only floor holds: no token passes it.
  - Never use Bypass.
  - Never "Any Access Service Token" in a policy, which admits every service token in the account.
  - Never Service Auth on `<host>`.
  - Never Access's single-header option on `Authorization`, which Baton needs for its own tokens.

**Edits elsewhere in the README:**
- *Quick start from source*, "Binaries and a compose file come in slice 5." becomes: release binaries and a compose file come in slice 5. Section 7's recipe builds `baton` for other systems, and with G16 a server started with `--cli-builds` serves its own command-line builds.
- *Security notes*, "Serve on loopback only for now. HTTPS and running behind a reverse proxy are documented in slice 5." becomes: Baton listens on loopback only; to reach it from other hosts, put the Cloudflare tunnel of the new section in front; recipes for other reverse proxies come in slice 5.
- *Client addresses and proxies* names the three headers, and what `cf-connecting-ip` does and does not protect (section 6).
- The exit-code table:
  - row 1 adds "a proxy's page Baton did not send, when the request could not be retried (a write without an idempotency key, or a long-poll Cloudflare cut)";
  - row 2 adds "Access's refusal (403)";
  - row 4 adds "Access's sign-in";
  - row 6 becomes "Retryable: Baton's 429 and 503 marked retryable, and a proxy's error page on a read or a keyed write, once the retries are spent: four attempts, or 30 s of waiting between them, which it says".

**`docs/phase-1/api-reference.md`:**
- **A3**, *Trusted proxies*, names `cf-connecting-ip` beside the other two, with its one-hop rule.
- **A9**, *Waiting*: `wait` is at most 600 s, and at most the server's `--max-poll-wait` (600 by default). A wait the cap ends answers the empty page, as one that ran out.
- **A11**, *Retries*: the CLI and the bridge retry `retryable` errors as now, and also a proxy's error page with no problem document (429, 502, 503, 504, 520 to 527, 530), on a read or a keyed write. Never on a write without a key, and never a 524 on a long-poll. The exit-code rows change as the README's table does.
- **C1 and H4** change for BAT-D29 (section 9).

**`internal/cli/call.go`'s help text:** `Long` says it "retries what the server marks retryable, and a proxy's error page on a read or a keyed write". Its exit codes change as the README's table does, and it names `--ca-file`.

**`docs/phase-2/hosting-step-results.md`,** the step's record (R90 triage and plan gaps), is a dated record outside the history-note scan.

## 9. BAT-D29: 400 characters of the description

**The ruling.** R142: the owner chose B. The ticket's current-state view keeps 400 characters of the description, the summary's notes, not 200, so a typical description shows whole on a wide screen. It supersedes departure RL3-D1. The hosting step carries it because it is a server change.

**The change:**
- `internal/ticket/summary.go`: `ViewNotesChars = 400`. `view.go`'s cut, its `truncated` marker and its overflow rule follow from the constant.
- The text that gives the 200, in the same commit (R114):
  - `internal/api/summary.go`, the `doc` on `SummaryView.Notes`: "In the current-state view cut to 400 characters, marked truncated". `scripts/gen-api.sh` then rewrites one line each of `api/openapi.json` and `web/src/api/schema.d.ts`;
  - `internal/api/entry.go`'s comment at "notes cut to 200 characters";
  - `internal/ticket/slice2a_test.go`'s comment on `TestCurrentView`;
  - `web/src/api/queries.ts`'s comment, "the current-state view cuts its notes to 400 characters";
  - `web/e2e/25-summary-first.spec.ts`'s at-cap comment: "a paragraph of 200 characters takes 3" lines, and the list "the view's 200-character cut leaves at more than its 6 lines".

  The builder greps for the rest (`200 char`, `notes.*200`, `t(200)`) and lists each hit in the results, as changed or as another limit.
- **Appendix C1.** The "Header and summary" row says "notes cut to 400 characters". Its figures are re-measured with H4's script, with `"notes": t(400)`. 200 more Latin characters add 200 bytes, so the row should measure about 2,281 (2,300 rounded). The total should then be about 11,431, or 11,550 rounded, against the bound of 12 KB (12,288). The figures written are the ones measured. H4's script line, its output and its run date change with it.
- **The golden-size tests** run unchanged, at every write limit, in Latin, a three-byte script and quote-heavy text:
  - `internal/ticket/size2a_test.go`, the view's never-cut parts within `NeverCutBudget` (12 KB) and the view within `ViewBudget` (16 KB);
  - `internal/decision/size_test.go`, the same with decisions in force;
  - `TestCurrentView`, whose cut check reads the constant.

  The builder records the never-cut figures they log, before and after. A three-byte script's 400 characters can take up to 1,200 bytes before C1's overflow rule cuts them. The tests show whether the parts stay under 12 KB.
- **The UI cuts nothing itself.** `SummaryPanel` shows the notes the view sends, and reads `summary.get` whole on Show more. So no UI code changes.
- **What people see.** A ticket's description shows up to 400 characters before Show more, on every screen. On screens 1000 pixels and wider, a typical description shows whole. Spec 25's at-limit world, whose prose description reached 3 of its 6 lines at 200, reaches more of them at 400. The full check runs spec 25 on both engines. A height or line count it asserts from the 200 changes with the ruling, and nothing else in the spec does.
- **Tests:** no new test. The cut test reads the constant, and the size tests measure the result.

## 10. G16: Baton serves its own command-line builds

> **Split out by R144 (2026-10-26):** this section is not built in the hosting step. It becomes the builds step, with the owner's choice of trust root and its own plan and review; its items are numbered CB1 onward. The hosting step builds G4 to G15 and BAT-D29.

**The ruling.** R143: a server flag names a directory of `baton` builds, for Linux, Windows and macOS on amd64 and arm64, made from the server's own commit at each upgrade, with a manifest holding each file's SHA-256.
- Two operations, list and download, answer on the API hostname behind Access without a Baton credential.
- The account page links the builds for a person.
- `baton update` fetches its system's build from the server it is enrolled with, through the same Access headers, checks the checksum, and replaces itself. On Windows it renames the running file aside first.
- The CLI says when the server runs a different build, suggesting `baton update`.
- GitHub releases are not used.

**Where it stands in this plan.** This section gives G16's shape and its threat model. Two decisions are needed before it can be built:
- **The trust root.** What a remote host checks beyond the same server's checksum is the owner's choice (section 10.2).
- **Its place.** Whether it stays in this step is the coordinator's choice (section 17).

It is built last (section 12, items 9 to 11). Nothing in sections 2 to 9 depends on it, so it can leave the step whole.

### 10.1 What the step's shape did not hold

- **Size.** A build without the UI is 35 to 38 MB (above). `client.MaxBody` is 32 MiB, and `Do` reads a body whole into memory. So `baton update` cannot fetch a build through `Do`. It needs a download path that streams, with its own size bound and time-out.
- **A new kind of answer.** Every operation is a typed Huma mount whose answer is JSON. Nothing in `internal/` serves `application/octet-stream`. The download is the API's first answer that is a file. Slice 4's attachments need one too, so it should be designed once (section 10.3).
- **The web.** The account page is UI code. The two operations change `api/openapi.json`, and so `schema.d.ts`.
- **Six targets.** Section 7 builds macOS too.

### 10.2 Threat model, and the owner's choice

**What changes.** Today a remote host (the Windows computer, a Linux host, a cloud environment) runs only the `baton` binary a person installed there by hand. With G16, it runs whatever the server's host serves it, at its next `baton update`.

**Who can write the builds.**
- The coordinator makes the builds on the server's host, from a checkout there, at each upgrade.
- The agents on the server's host run as the same user as the server and the coordinator. So they can write the builds directory whatever its mode. They can also write the server's own binary, its launchd file and its data.
- So no file permission puts the builds out of their reach. A root-owned directory would not either, since such a process can stop the server and start its own on the same port, serving anything.

**The threats:**
- **T1, the main one.** A process on the server's host replaces a build and its manifest line. Its code then runs on every remote host at that host's next `baton update`. Today such a process can rewrite Baton's data and reach the agents through tickets, but it cannot run code on another host. G16 as R143 words it would give it that.
  - A checksum served by the same server proves only that the bytes did not change in transit, which TLS already proves.
  - A commit pinned at enrolment does not help by itself. Whoever writes the builds directory also controls what the server says its commit is, and the commit inside a build is whatever its builder wrote.
- **T2, a downgrade.** An older build, with a flaw since fixed, served again.
- **T3, the Access headers and the connection token on a download.** Covered by G4's origin rule, below.
- **T4, a large answer through Cloudflare.** Caching, size and time.
- **T5, the server's own handling.** Path traversal, links and an oversized file.
- **T6, replacing the running binary.** Windows' file locks; a directory the person cannot write; the server's own binary on its host.

**The trust root: the owner's choice.**
- **A. The owner signs each upgrade's builds, off the server's host.**
  - At each upgrade the coordinator makes the six builds and their manifest. The owner signs the manifest with a key whose private half is never a file on the server's host: a hardware key, or a key in a password manager or the Secure Enclave that asks the owner to approve each use.
  - Each build trusts one public key, set when it is built and shown by `baton version`. `baton update` installs only a manifest that key signed.
  - A process on the server's host can then serve a bad build, but no remote host installs it.
  - Cost: the owner approves once at each upgrade. R143 counted that kind of cost against GitHub releases.
  - Limit: a build subverted on the server's host before the owner signs is signed with it. The coordinator builds from a clean checkout, and the signing step shows the commit and the hashes. That narrows the gap but does not close it.
  - Limit: the first install on each host trusts whoever handed the binary over, as today.
  - The signature's format is settled with the choice. An SSH signature (`ssh-keygen -Y sign`) is one candidate, since it works with hardware keys and with password managers' agents.
- **B. The server's checksum only, the risk accepted.** `baton update` trusts the server's host as it trusts its connection token.
  - A process there that can write the builds directory runs code on every remote host that updates. The README says so.
  - The notice suggests `baton update`, but nothing runs it on its own.
  - A host that must not trust the server's host installs builds by hand.
- **C. Split G16 into a step of its own,** after this one. It would have a design round for the trust root and for the download path, which slice 4's attachments share.

**Recommended: C, with A as its trust root.**
- A's key handling, and the owner's approval at each upgrade, need the owner's agreement and a design round.
- The download path is new to the API, and slice 4 needs the same.
- With C, this step builds what has been reviewed: G4 to G15 and BAT-D29. Agents on the Windows computer use a hand-installed build (section 7) until G16 lands.
- If the coordinator keeps G16 here, A is the recommended trust root, and the ruling settles the format.

### 10.3 The shape, whichever trust root

**The builds directory.**
- `baton serve --cli-builds DIR`. DIR holds:
  - the six builds;
  - `manifest.json`, with the commit, the commit's time, and for each build its system, architecture, file name, size and SHA-256;
  - under A, the owner's signature of `manifest.json`.
- `baton cli-builds manifest DIR` writes the manifest. It reads each file's embedded build information (`debug/buildinfo`). It refuses a build made from a commit other than its own, one marked `modified`, and one whose system or architecture does not match its name.
- At start, `serve` reads the manifest. It checks that each file:
  - is a regular file directly in DIR, not a link;
  - is named `baton-<os>-<arch>`, plus `.exe` on Windows;
  - has the size and SHA-256 the manifest gives, and is at most 256 MiB.

  It also checks that the manifest's commit is its own. If any check fails, it serves no builds and logs why. It still starts.
- Without the flag, `build.list` answers an empty list.

**The operations.** Each is a read, takes credential `none` and no scope, and changes nothing.
- **`build.list`, `GET /v1/builds`.** The server's commit and commit time, and for each build its system, architecture, size and SHA-256. Under A, also the manifest's bytes exactly as signed, and the signature.
- **`build.download`, `GET /v1/builds/{os}/{arch}`.** `os` is one of linux, windows and darwin; `arch` is amd64 or arm64.
  - The answer is the file, as `application/octet-stream`, with `Content-Length`, `Content-Disposition: attachment; filename="baton-windows-amd64.exe"` and `Cache-Control: no-store`.
  - The path has no file extension, because Cloudflare caches `.exe` and `.bin` by extension by default. `no-store` keeps the file out of every cache.
  - At most two downloads run at once. A third gets `503 busy` with `retry_after_ms`, which the client already retries.
  - The answer is a file, which the registry cannot declare today. Recommended: the registry gains a file answer. The spec declares it, the HTTP layer streams it, and the OpenAPI file declares `application/octet-stream` with `format: binary`. Then `baton ops` lists the download, and `TestAPIHostBlockList` sees it. Slice 4's attachment downloads reuse it.
  - A route outside the registry would need an entry of its own in the block-list test. The plan does not take that path.
- **`baton call build.download` is refused,** naming `baton update`, as `ownCommand` refuses the operations whose answers are tokens. A build is nothing to print on standard output.
- **What a service token alone reaches** grows by the builds: binaries of the product. Every host that holds a token runs one already. The list also tells such a host the server's commit.

**The block list's exceptions** (section 2.5): `APIHostOpen` gains `GET /v1/builds` and `GET /v1/builds/{os}/{arch}`, by exact method and route. The README's sentence names them.

**`baton update`.**
- **Which server.** The one the configuration directory is enrolled with, by `credentials.json` or `session.json`, else `--server`, else refused. It goes through `newClient`, so the Access headers go as everywhere: to the same origin, over https only. It sends no Baton token, since both operations take none.
- **Not on the server's host.** A loopback server is refused. On the server's host, the CLI is the server's own binary, which is upgraded with the server (section 15).
- **What it reads.** `build.list`, then the build for its own system and architecture. It is refused when there is none.
- **The signature,** under A: verified with the build's own key before any field is trusted. Under B, nothing.
- **A downgrade is refused.** A build whose commit time is older than its own is refused unless `--allow-older`, which a server rolled back needs. The same commit says `already the server's build`, exit 0.
- **The download:** `client.Download(ctx, path, w, size)`, new.
  - It sends the same headers as `Do`, by the same rules.
  - It streams the body to `w` and never holds it. It refuses a body longer than the manifest's size, or a `Content-Length` that differs from it.
  - Before the first byte of the body, it retries an edge page or `503 busy` as `Do` retries a read. After a byte has arrived, it never retries. A broken transfer fails the command, which can be run again.
  - Its time-out is 10 minutes (`--timeout`). 38 MB over a slow line takes longer than the 60 s of other requests.
  - Cloudflare's time limit applies to the wait for an answer. Whether it also cuts a long transfer is checked at stage 17.
- **The file.** It writes `<name>.new-<random>` in the binary's own directory, hashing it as it writes. It checks the SHA-256 and the size, then reads the file's build information. That must name the manifest's commit, not be `modified`, and name its own system and architecture.
- **The replacement.** Its own path comes from `os.Executable`, with links resolved.
  - **On Unix,** it sets the new file to `0755` and renames it over that path. The running process keeps its old file open until it exits.
  - **On Windows,** the running file can be renamed but not overwritten or deleted. It renames `baton.exe` to `baton.exe.old`, removing an older `.old` first, or using `.old-2` and so on while an old process still runs that file. Then it renames the new file to `baton.exe`. If that second rename fails, it undoes the first.
  - At its start, `baton update` removes the leftover `.old` files it can.
- **A directory the person cannot write** (`Program Files`, `/usr/local/bin`) is refused, with where to install instead. The README gives `%LocalAppData%\Programs\baton` on Windows, and `~/.local/bin` on Linux and macOS.
- **It prints** the old commit and the new one.

**The notice.** After a success, `baton session start` and `baton enroll` read `build.list` once. When the server's commit differs from the CLI's own, and the server lists a build for this system, they print one line on standard error: `baton: the server runs build <12> and this is <12>: baton update installs the server's build`. A failure of that read is silent and never changes the exit code. Nothing runs `baton update` on its own.

**The account page.** A "Command-line builds" section shows the server's commit, then for each build its system, architecture, size and SHA-256, with a Download link. Under A it also shows the signing key's fingerprint.
- It is a web change, so the blend's `account.html` draws it first, in the page's existing section pattern. The coordinator approves the drawing (design fidelity), and `Me.tsx` then builds it.
- A Playwright spec downloads one build through the link and checks its size and hash.

**Packages.** A new feature package, `internal/clibuild`, reads the directory and serves the two operations. The registry's file answer sits in `internal/registry` and `internal/httpapi`. `baton update` and `baton cli-builds` sit in `internal/cli`, and `client.Download` in `internal/client`. The coordinator places `clibuild` in the import graph's features (RQ3).

**Guards and tests, when built:**

| Guard | Meaning when off | Test |
|---|---|---|
| `builds_commit_match` | the server serves builds made from another commit | `TestBuildsServed` (both engines): the list and the download, a manifest for another commit, a size or hash that differs, a link, a bad name |
| `update_checks_hash` | `baton update` installs a download whose SHA-256 differs from the manifest's | `TestUpdateRefusesABadDownload` |
| `update_refuses_older` | `baton update` installs an older build without `--allow-older` | `TestUpdateRefusesAnOlderBuild` |
| `update_not_loopback` | `baton update` replaces the binary on the server's host | `TestUpdateRefusesLoopback` |
| `update_checks_signature` (A only) | `baton update` installs a manifest its key did not sign | `TestUpdateChecksTheSignature` |

Tests without a guard:
- `TestDownloadStreams` takes a 40 MB fake build through `client.Download`, with `MaxBody` unchanged.
- `TestUpdateReplacesItself` runs on Unix. On Windows its test binary only compiles here, and stage 17 runs it on the owner's computer.
- `TestAPIHostBlockList`'s rows for the two operations.
- The account page's spec.

**At each upgrade with G16** (section 15):
- make the six builds without the UI from the clean checkout (section 7);
- write the manifest with `baton cli-builds manifest`;
- under A, the owner signs it;
- install it all into a new directory for that commit, and name that directory with `--cli-builds`.

## 11. Tests and guard cases

| Guard | Package | Meaning when off | Test | Engines |
|---|---|---|---|---|
| `client_access_origin` | `internal/client` | the Access headers go to any server, over http too, and after a redirect | `TestAccessHeadersOnlyToTheirOrigin` | none |
| `cli_access_headers` | `internal/cli` | the client commands send no Access headers | `TestAccessHeadersOnEveryCommand` | none |
| `cli_access_private` | `internal/cli` | an Access file other users can read is used | `TestAccessFileMustBeOwnerOnly` | none |
| `cli_edge_401_kept` | `internal/cli` | a 401 that is not Baton's makes the CLI forget a held session | `TestSessionEndKeepsTheFileOnAnAccess401`, and the Access 401 cases of `TestSessionStartRefusesALiveHeldSession` and `TestEnrollRefusesALiveHeldSession` | none |
| `api_path_unescaped` | `internal/httpapi` | a %-escaped `/v1/` path is served as its plain form | `TestEscapedAPIPathRefused` | sqlite, postgres |
| `poll_wait_cap` | `internal/feed` | a long-poll waits past `--max-poll-wait` | `TestPollWaitCapped` | sqlite, postgres |
| `client_edge_retry` | `internal/client` | a proxy's error page on a read is not retried | `TestEdgeErrorsRetried` | none |
| `client_edge_unkeyed_write` | `internal/client` | a write without a key is resent after a proxy's page | `TestEdgeErrorOnUnkeyedWriteNotRetried` | none |
| `client_edge_poll_524` | `internal/client` | a 524 on a long-poll is retried | `TestEdge524OnLongPollNotRetried` | none |
| `proxy_header` (existing) | `internal/httpapi` | the configured header is not the only one read | `TestOnlyTheConfiguredForwardingHeader`, with section 6's rows | sqlite, postgres |
| `trusted_proxy` (existing) | `internal/httpapi` | forwarding headers are believed from any peer | `TestForgedForwardedForIgnored`, with section 6's row | sqlite, postgres |
| `cli_exit_codes` (existing) | `internal/cli` | every refusal exits 1 | `TestCallExitCodes`, with the rows of sections 3 and 5 | none |
| `client_only_marked` (existing, meaning narrowed) | `internal/client` | the client retries a 429 or 503 problem document the server did not mark retryable | `TestRetriesOnlyMarked` | none |

G16's guards are in section 10.3.

**Tests without a guard:**
- `TestAPIHostBlockList` (data);
- `TestClientCommandsUseNewClient` and `TestClientReadsNoEnvironment` (source);
- `TestAccessSecretNeverShown`, `TestCFAccessSet`, `TestCFAccessSetAtATerminal`, `TestCFAccessSetTakesNoArgument`, `TestCFAccessShowAndRemove`, `TestEdgeClassified`, `TestEdgeMessages` and `TestMaxPollWaitFlag`;
- BAT-D29's golden-size tests (section 9).

**The end-to-end test.** `TestAgentThroughAccessProxy`, in the new `internal/apitest/access_test.go`, runs on both engines. It uses a real server with:
- `PublicURL` `https://baton.example.org`;
- `TrustedProxies` `127.0.0.1/32`, named explicitly;
- the header `cf-connecting-ip`;
- `MaxPollWait` 2.

The fake Access proxy (`internal/edgetest`, section 14) sits in front. `cli.NewRoot` runs in process, with a temporary configuration directory and its standard input set. In order:
1. The test adds an agent and a connection through the harness and takes the code.
2. `cf-access set` reads the header form.
3. `enroll --code` and `session start` go through the proxy.
   - The proxy's log shows both headers right on every request.
   - The proxy sets `CF-Connecting-IP: 198.51.100.7` and sends `X-Forwarded-For: 198.51.100.7, 203.0.113.9`, with a hop after the client's, as a connector that built the header differently would.
   - The session's address is 198.51.100.7. Reading `X-Forwarded-For` would have given 203.0.113.9, so this tells the two headers apart.
4. `call ticket.list`, a keyed `entry.append`, and `event.read` with `wait=30`, which answers the empty page in about 2 s.
5. Pages:
   - a 502 before forwarding on a `GET` is retried and succeeds;
   - four in a row exit 6;
   - a 520 after forwarding on the keyed `entry.append` is retried, and the stream holds one `entry.appended`;
   - a 520 after forwarding on `summary.update` (with `expected_version`, no key) is sent once, exits 1, and the summary's version moved by exactly one.
6. A second server has `MaxPollWait` 600, and the proxy in front of it cuts at 1 s. `event.read` with `wait=5` gets a 524, is not retried, and exits 1 with section 5's message.
7. Refusals:
   - `cf-access remove`, then `call`: exit 4 and the no-file fix;
   - a wrong secret: exit 4 and the third fix;
   - `enroll --request` through the proxy: exit 2 and the blocked-path refusal.
8. The fake secret appears in no output and in no line of the server's log.

## 12. The order of work and the checks

1. **This plan.** It was reviewed adversarially, security first (section 13), and is revised here. The G16 section is new and has not been reviewed; a security-first round reads it, then the coordinator rules. These are documents only.
2. **The build.** One builder, B1, on `hosting-step`, after `phase-2-build`'s rulings are merged in, in this order. Each item is its own commit, with its tests and guard-case rows, and is followed by the light checks:
   1. **G11:** `internal/config`, `internal/httpapi/credential.go`, and the tests of section 6.
   2. **G5:** `internal/config`, `internal/feed`, the `serve` usage string, and the tests of section 4.
   3. **The block list and the %-escape refusal:** `internal/api/apihost.go` and its test, then the refusal and its security event in `internal/httpapi/credential.go`.
   4. **The client:** `Access`, `Client`'s formatting, `New`'s redirect and protocol rules, `Edge`, `EdgeRetryable`, G8's retries and `EdgeDelay`, with section 5's tests and the changed row of `TestRetriesOnlyMarked`. The R114 text of section 5.
   5. **The CLI:** `cf-access` and its terminal prompt, `newClient` at the seven sites, `chooseCredential`'s directory, `baton call --ca-file`, the edge messages and exit codes, the 401 rule in `newSessionEnd` and `releaseHeld`, and the tests of sections 2 and 3. `go.mod` gains `golang.org/x/term`.
   6. **`internal/edgetest`** and `tools/fakeaccess` (section 14), with their places in `importgraph_test.go` as ruled (RQ3), then `TestAgentThroughAccessProxy`.
   7. **BAT-D29** (section 9): the constant, the text, `scripts/gen-api.sh`, the three web files, C1 and H4 re-measured.
   8. **The docs** of section 8, the recipe of section 7, and the six cross-builds.
   9. **G16, the server,** if it stays: the registry's file answer, `internal/clibuild`, `--cli-builds`, `baton cli-builds manifest`, and the two operations' rows in `TestAPIHostBlockList`.
   10. **G16, the CLI:** `client.Download`, `baton update`, and the notice.
   11. **G16, the account page,** once its drawing in `account.html` is approved, with its spec.
   12. **The results record** for the build: commits, checks, R90 triage and plan gaps.
3. **The light checks,** after each commit, outside the full check and the review's fix rounds:
   - `go build ./...`, `go vet ./...`, and `gofmt -l` printing nothing;
   - `GOOS=windows GOARCH=amd64 go vet ./...`, `GOOS=windows GOARCH=arm64 go vet ./...` and `GOOS=linux go vet ./...`;
   - from item 4 on, `GOOS=windows GOARCH=amd64 go test -c -o <dir> ./internal/cli ./internal/client`, which compiles only;
   - `go test` of the packages touched, on both engines, through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1` and `PG_BIN` naming PostgreSQL 17's `bin` directory;
   - `go test ./tools/namescan/`, for the history-note scan;
   - from item 7 on, for a commit that touches `web/`: the web's type check and its unit tests.

   There is no `check-all` and no Playwright run then. Nothing runs while another session's heavy run is going on this host: a load over 8, or a long clang, dotnet, cargo or Docker build in `ps`.
4. **The full check,** once, on the finished tree, when no other heavy run is going on:
   - `scripts/check-all.sh`, which runs every package on both engines with the race detector, the guard check, `scripts/check-api-drift.sh`, the UI's steps, Playwright (spec 25 among them), the demos, the soak and the scans;
   - the cross vets and the Windows test compile above;
   - the six builds of section 7, with `go version -m` on each.
5. **Up to three review rounds** (section 13), each followed by fixes, with light checks and the touched packages again on both engines.
6. **A fresh confirmation** by a new agent (section 14).
7. **The owner's upgrade,** by the coordinator at a time the owner picks (section 15).
8. **The owner's Cloudflare steps,** then the coordinator's stage 17 tests (section 16).
9. **The merge** into `phase-2-build`, before 2c.

**R90.** Every failed check gets a triage record in the results: what failed; whether it is a product defect, a tooling defect, the environment, or a plan or ruling gap, with the evidence; the fix; and the re-run.
- A product defect gets a test, and a guard case where the guard check applies.
- A tooling defect is fixed, and its checks are run again.
- An environment failure is waited out or retried, and investigated if it comes back.
- A plan gap goes to the coordinator.

The step stops for the owner only when:
- the same root cause survives two fixes;
- a fix would change an owner decision;
- the owner's live data is at risk;
- or the call is the owner's.

## 13. The review

**Security first.** Each round checks these before anything else:
1. **The secret:**
   - it comes from standard input only, never an argument or the environment;
   - at a terminal it is never shown, the dashboard's two lines pasted at once included, and Git Bash's limit is stated;
   - it is stored owner-only and refused when open, on Unix;
   - Windows' protection is stated as it is;
   - it is never printed, logged or quoted in an error. That includes `%v` of `Access` and of `*Client`, and the damaged-file message;
   - it goes to one https origin. Never over http, never after a redirect, whatever HTTP client the caller passes, and never to a second server;
   - the claims about the environment and logging are scoped to Baton's own code, and what Go reads is stated;
   - `client.New` has no path around `newClient`;
   - no answer from Access makes the CLI forget a live session's record (section 3's 401 rule).
2. **The block list:**
   - every credential-free operation is under it, the `APIHostOpen` routes aside, each by exact method and route;
   - nothing agents need is under it;
   - the README and the test agree;
   - the %-escape refusal closes the gap between Access's matcher and Baton's router, an escaped `/v1` included;
   - paths with `//`, `.` and `..` behave as section 2.5 says.
3. **Addresses.** What `cf-connecting-ip` does and does not protect (section 6) is stated without going further than the code. The local-process weakness (G10) is named, not hidden.
4. **Retries never duplicate a write.** Only reads and keyed writes are resent. A 524 on a long-poll is not. A lost answer that held a secret behaves as section 5 says.
5. **The cap.** It ends a long-poll with the ordinary empty page, frees the poll's slot, and changes no API type.
6. **The floor.** It is unchanged. No token, Access's or Baton's, passes it.
7. **G16, if it stays** (section 10):
   - the threat model is honest about who can write the builds;
   - what a remote host checks matches the trust root ruled;
   - a downgrade is refused;
   - the exceptions are exact;
   - the download is never cached and never held whole;
   - a failed Windows replacement leaves a working binary.
8. **BAT-D29.** The never-cut set stays within 12 KB in every script, and the web changes are exactly section 1's.
9. **The committed-file rules:**
   - no real hostname, domain, Cloudflare team or account name, audience tag, token or id;
   - no absolute local path, user name, login or email address;
   - no other project's name;
   - the product's vocabulary only.

**Then:**
- correctness against this plan;
- each message's wording and exit code against A11;
- Windows: build tags, the console prompt, Git Bash, CRLF and the byte-order mark;
- R114, present state only, in code, comments and docs, with `TestNoHistoryNotes`;
- the tests' strength: each guard case fails with its guard off, and each "sends neither" case shows the request arrived.

## 14. The confirmation

A fresh agent confirms the step on the finished commit, with its own servers on free loopback ports, and never the owner's server, data or tunnel.

**The fake Access proxy.** `internal/edgetest` stands in for Cloudflare's edge, Access and the tunnel in front of a Baton server. It is a non-test package, like `internal/testenv`, so tests and a command can share it. It imports `internal/api` for the block list. Its `Proxy`:
- **Serves https** on loopback with its own certificate authority, written to a PEM file for `--ca-file`.
- **Admits only one fake service token.** Its Client ID and Client Secret are set by the test, or read from a file of the confirmer's.
  - A request without both headers right gets the sign-in. That is a 302 to `https://<team>.cloudflareaccess.com/cdn-cgi/access/login/…`, or a 401 page when set to "401".
  - A request whose path `api.BlockedOnAPIHost` covers gets Access's 403 page.
- **Pages look like Cloudflare's:** `Content-Type: text/html`, `Server: cloudflare`, and a `Cf-Ray` id.
- **Forwards the rest** to Baton's loopback origin, as the API route does:
  - the `Host` header becomes Baton's loopback host;
  - `CF-Connecting-IP` is set to a chosen address;
  - that address is appended to `X-Forwarded-For`, optionally followed by one more hop, as a connector that built the header differently would add;
  - the Access headers are passed on unchanged, so a scan of Baton's log shows that Baton does not log them.
- **Injects error pages.** A chosen status goes to the n-th request, either before forwarding, or after it, with Baton's answer thrown away (for an outcome-unknown write).
- **Cuts slow answers.** An answer slower than `Cut` becomes a 524, as Cloudflare's time limit does, shortened.
- **Logs** each request's method, path, and whether both headers were right. It never logs the values.

`tools/fakeaccess` runs it as a command for the confirmer, in front of a real `baton serve`:

```sh
go run ./tools/fakeaccess --upstream http://127.0.0.1:PORT --listen 127.0.0.1:0 --dir DIR \
  --client-addr 198.51.100.7 --cut 5s --sign-in redirect
```

- `DIR/token` holds the two fake values, and `DIR/ca.pem` is written.
- A second loopback port takes `POST /fail?status=502&count=1&when=before|after` to inject pages.

**The import graph.** `TestImportGraph` fails a package it does not place. The coordinator places the two new ones (RQ3): `allowed["internal/edgetest"] = {"api"}`, and `toolExtra["tools/fakeaccess"] = {"edgetest"}`. `internal/apitest` imports `edgetest` only from a test file, which the graph does not check.

**What the confirmer checks:**
1. **Builds.** The six builds of section 7 from the confirmed commit.
   - `go version -m` shows that commit and `vcs.modified=false`.
   - `SHA256SUMS` is recorded.
   - The darwin/arm64 build's `baton version --json` names the commit.
2. **The real binary through the fake proxy,** on both engines (`scripts/with-postgres.sh` for PostgreSQL). The server runs with `--public-url https://baton.example.org --trusted-proxy 127.0.0.1/32 --trusted-proxy-header cf-connecting-ip --max-poll-wait 5`. Then:
   - `cf-access set`, piped and at a terminal (`script` gives one), pasting the dashboard's two lines; the terminal's capture holds no secret, and `show` prints none;
   - `call --ca-file` before enrolling, then `enroll --code`, `session start`, reads, a keyed write, an unkeyed write, and `session end`;
   - every request at the proxy carries both headers;
   - a `call --server https://<second fake> --ca-file …` reaches the second fake, whose log shows the request with neither header;
   - a `call --server http://127.0.0.1:<port>` reaches a plain recorder there, with neither header.
3. **Refusals:**
   - with no file, or a wrong secret: exit 4 and section 3's fixes;
   - `enroll --request` and `call auth.login` through the proxy: exit 2, with the blocked-path refusal;
   - `cf-access.json` at mode 0644: exit 2, with nothing sent; `cf-access remove` then removes it.
4. **Error pages:**
   - 502, 520 and 530 on reads are retried; 4 in a row exit 6;
   - an unkeyed write is sent once and exits 1 with the outcome-unknown text;
   - a keyed write with a 520 after forwarding is applied once;
   - with the server at the default cap and the proxy's cut at 3 s, `event.read wait=10` gets a 524, is not retried, and exits 1, naming `--max-poll-wait`.
5. **The cap:** `event.read wait=300` answers the empty page in about 5 s.
6. **Addresses:** with the extra hop after the client's in `X-Forwarded-For`, two things show the proxy's `CF-Connecting-IP`, never the extra hop: the session's address, and the `security_event` rows, read-only with `sqlite3`.
7. **The block list:** `TestAPIHostBlockList` passes. Adding a made-up credential-free operation in a scratch copy fails it with its message.
8. **%-escapes:** `curl` to `/v1/%61uth/login` and `/%76%31/auth/login` through the proxy, and directly to the server, gets `400 validation_failed` on `path`, and a `path_escaped` row appears in `security_event`.
9. **The secret:** grep for the fake secret over every captured output, the server's log, the configuration directory's other files and the proxy's log finds it nowhere.
10. **BAT-D29:** `ticket.get?view=current` on a ticket with 2,000 characters of notes gives 400 and `truncated`. C1's figures match H4's run.
11. **G16, if built:**
    - `--cli-builds` with the confirmed commit's six builds;
    - `build.list` and `build.download` through the proxy;
    - `baton update` on a Linux or macOS copy of an older build: it installs the server's build, and `baton version` shows it;
    - refused: a changed byte in a build, an older build, a loopback server, and under A a manifest signed by another key;
    - the download carries `Cache-Control: no-store`.
12. **Windows:** the vets and the test compile of section 12. The Windows end-to-end check is stage 17's, on the owner's computer, not the confirmer's.
13. **The README:** the new section's commands run as written against the fake proxy, with its address in place of `baton-api.example.org`, plus `--ca-file`.
14. **The full check:** `check-all`, the guard check (each new guard case fails with its guard off), and the drift check. The results get the confirmer's own section.

## 15. Upgrading the owner's Baton

**A binary swap, with no migration.** The step adds no migration file. `baton migrate --plan` on a copy lists none, and the release guard's pins are unchanged. The coordinator does every step with `launchctl`, at a time the owner picks, and never leaves the server stopped.

1. **Build** from the confirmed commit, with the UI (the owner's server serves people), on the server's host.
   - `git diff --name-only <the live binary's commit> <the confirmed commit> -- web/` lists exactly the web files section 1 names, plus any web changes `phase-2-build` held when it was merged into `hosting-step`.
   - If `phase-2-build` gained web changes after the live binary, they are merged into `hosting-step` before the confirmation, not after.
   - `baton version` on the new binary names the confirmed commit, not `modified`.
2. **Before.**
   - An online copy of the database (`sqlite3`'s `.backup`) into the backups folder, with the live binary and its `baton version` beside it.
   - `baton audit verify` on the copy with the new binary.
   - A rehearsal on the copy, at a free loopback port, with the new flags. `/readyz` answers 200, and a long-poll with `wait=300` answers its empty page at 90 s. With G16, `build.list` names the confirmed commit.
3. **With G16:** the six builds without the UI, the manifest from `baton cli-builds manifest`, and under A the owner's signature. They go in a new directory for that commit, and the service's arguments name it with `--cli-builds`.
4. **The swap.**
   - Stop the service, and keep the live binary and its launchd file in the backups folder.
   - Install the new binary. Add `--max-poll-wait 90 --trusted-proxy-header cf-connecting-ip` to the service's arguments, beside `--public-url https://<host> --trusted-proxy 127.0.0.1/32`.
   - Start it. The stop lasts a few seconds.
5. **After:**
   - `/readyz` answers 200, and `baton audit verify` runs read-only beside the server;
   - the agents on the server's host work on `127.0.0.1:8080`;
   - the owner signs in through `<host>`, and Baton records their public address on the session, as step 12 of the hosting plan checked.

   If that address is wrong or loopback, restart with `--trusted-proxy-header x-forwarded-for` alone, keep `--max-poll-wait 90`, and report it (PG10).
6. **What it changes for people.** A ticket's description shows up to 400 characters before Show more (BAT-D29). With G16, the account page shows the builds. People's web sessions survive: the public URL is unchanged, so the cookie's name and the sessions stay. Long-polls open at the stop end, and agents poll again.
7. **Rollback** is the kept binary and launchd file. There is no data change to undo. With G16, the rolled-back server finds builds for another commit, serves none, and says so in its log.

## 16. Afterwards in Cloudflare

The owner does these in the dashboard. They are the hosting plan's steps 15 to 17, without real names.

1. **A service token per host:** first the Windows computer, later a Linux host or a cloud environment. Name each for its host, with an expiry of at most a year, or 90 days for a cloud environment.
2. **The first time only, in this order, before any route for `<api-host>` exists:**
   - **An application "Baton API"** on `<api-host>`, covering every path.
     - It has one Service Auth policy that names each token. Never "Any Access Service Token".
     - It has no Allow policy, so browsers are refused.
     - Where the dashboard offers it, set it to answer 401 instead of redirecting to sign-in for a Service Auth policy. The CLI reads either answer.
   - **An application "Baton API, people-only paths"** on `<api-host>`, covering the block list's paths, with one Block policy for everyone.
   - **A second tunnel route:** `<api-host>`, path `^/v1/`, to `http://127.0.0.1:8080`. Its HTTP Host Header is `127.0.0.1:8080`, and "Protect with Access" names the "Baton API" application's audience tag.
3. **Later hosts:** add the new token's name to the "Baton API" policy.
4. **The values.** Put the Client ID and Client Secret in that host's secret store (a password manager, on the Windows computer).
5. **In Baton:** add the agent and a connection for that host, with no `provision` or `decide` scope and no grants. Set address binding `off` only for a cloud environment.
6. **On the host** (the coordinator, or the agent there):
   - `baton cf-access set --server https://<api-host>`, at its prompt;
   - then `baton enroll --server https://<api-host> --code … --host-label …`;
   - then `baton session start`.
7. **The coordinator's tests from that host** (stage 17):
   - enrolment and calls work with the service token, and Baton answers, not a Host refusal;
   - without the token, the CLI says that Access refused it (exit 4);
   - with it, Access refuses `https://<host>/` and `https://<host>/v1/auth/login`;
   - with it, Access refuses `/v1/auth/login`, `/v1/setup`, `/v1/password-links/accept` and `/v1/enrolment-requests` on `<api-host>`, and the CLI exits 2;
   - `https://<api-host>/` gets a 404, and a browser on `https://<api-host>/v1/` gets a refusal, never a sign-in page;
   - the CLI sends no headers to `http://` or to another server;
   - a 90 s long-poll works;
   - after the token is revoked, Cloudflare refuses that host;
   - the secret is in no shell history: on the Windows computer, PSReadLine's `ConsoleHost_history.txt` holds none of the Client Secret's first characters, nor does `$HISTFILE` on a Linux host. Step 8 of the hosting plan checks the tunnel token the same way;
   - on the Windows computer, the owner runs `cli.test.exe -test.run 'Lock|CFAccess|AccessHeaders'` (compiled on the build host) and `icacls` on `cf-access.json` (section 2.1);
   - with G16: `baton.exe update` from an older build, and whether a large download through Cloudflare is cut.

   The results record two things:
   - the result of each check;
   - the shape of each Access answer seen (302 or 401, and 403).

   If an answer's shape is new, the CLI's general message still applies, and a plan gap goes to the coordinator.

A leaked service token, or a lost host, follows section 6 of the hosting plan: revoke the token in Access, read Access's log, make a new token, and store it on the host again with `baton cf-access set`.

## 17. Risks, cut lines and plan gaps

**Risks:**
- **Access's real answers may differ from the fake's,** for example a 403 where the fake redirects. The CLI reads a redirect to Access, a 401 and a 403 alike, and stage 17 records the real shapes.
- **Cloudflare's URL normalization may not match Baton's router.** PG7 makes Baton refuse the difference.
- **`golang.org/x/term`** needs a module download at the build. If the network or the review refuses it, its cut line applies.
- **Windows runs nowhere in this step's checks.** Compiles and vets catch mistakes of build and API. Stage 17 is the end-to-end check, on the owner's computer, with the compiled tests.
- **The live server's switch to `cf-connecting-ip`.** It is checked at once, and only that flag rolls back (section 15).
- **The server's host asleep.** Cloudflare answers 530, and the CLI says so. Only option C of the hosting plan fixes that, and it is outside this step.
- **G16 makes the server's host a source of code for every remote host** (section 10.2). Its trust root decides how far that reaches.

**Cut lines,** in order, if the step must shrink:
1. G16 whole, into a step of its own (recommended in any case, section 10.2).
2. `tools/fakeaccess`, the command: the confirmer drives `internal/edgetest` from a test instead.
3. The terminal prompt: the pipe only.
4. Retrying Cloudflare's 429 page.
5. Retrying keyed writes: no write is resent.

Never cut:
- the origin rule of G4, after a redirect included;
- the block-list test and the %-escape refusal;
- the cap;
- the secret never shown;
- BAT-D29, which the owner chose.

**Plan gaps, settled within the plan.** Each is open to the review and the coordinator's ruling:
- **PG1. The names.** `cf-access.json` and `baton cf-access`, not "access", which is a member's access in Baton. The flag is `--server`, as on `baton enroll`.
- **PG2. Access's refusals exit 4 (sign-in) or 2 (refusal).** That is A11's own mapping of 401 and 403. No exit code is added.
- **PG3. A write is resent after a proxy's page only when it carries an idempotency key,** as A11 has it for `outcome_unknown`.
- **PG4. A 524 on a long-poll is not retried.**
- **PG5. Cloudflare's 429 page** (the zone's rate rule) is retried, as reads and keyed writes are, after `Retry-After` or 10 s.
- **PG6. The cap answers the ordinary empty page.** The API's `wait` keeps its maximum of 600.
- **PG7. Baton refuses a %-escaped API path,** so Access's block list and Baton's router read a path alike.
- **PG8. `golang.org/x/term`** for the hidden prompt, with its cut line.
- **PG9. Windows rests on the profile's ACL,** documented and checked with `icacls` at stage 17. There is no Windows ACL check in code.
- **PG10. The live server adopts `--trusted-proxy-header cf-connecting-ip`** at the upgrade, with its check and a rollback of that flag alone.
- **PG11. `baton call` prints no proxy page on standard output.**
- **PG12. `TestRetriesOnlyMarked`'s HTML 503 row becomes a write without a key,** since G8 retries a read. A11's Retries line changes with it.
- **PG13. A 401 means a session has ended only when it is Baton's,** with a problem document. Access's 401 leaves `session.json` alone (section 3).
- **PG14. `baton call --ca-file`,** for a call with no credential held, stored nowhere (section 2.3).
- **PG15. An Access client speaks HTTP/1.1 and never follows a redirect,** whatever HTTP client it is given (section 2.3).
- **PG16. The %-escape refusal is recorded** in the security-event stream, as rule `path_escaped` (section 2.5).
- **PG17. The block list lives in non-test code** (`api.APIHostBlocked`), so the CLI's 403 message can tell a blocked path from a token Access did not admit (section 3).
- **PG18. Any standard input that is not a terminal is read as a stream,** `/dev/null` and `NUL` included, which give the empty-input refusal. A non-terminal is not refused as such, since a file or a pipe is the normal way to give the values (section 2.2).
- **PG19. No message quotes Cloudflare's time limit as a number** (section 4).

**Rulings needed before the build:**
- **RQ1. BAT-D29's web files.** The plan changes `schema.d.ts` (generated), one comment in `web/src/api/queries.ts`, and spec 25, so that no text says 200 (R114). R142 says "No web source changes", and the stage's instructions say no file under `web/` changes. The plan reads both as "no UI code"; the coordinator confirms or rules otherwise.
- **RQ2. G16.**
  - Does it stay in this step or become a step of its own? Recommended: its own step.
  - The trust root, A or B (section 10.2), which is the owner's: whether they approve a signature at each upgrade. Recommended: A.
  - The download as a registry file answer shared with slice 4. Recommended: yes.
  - Whether the account page's section needs a design round, or a drawing in `account.html` that the coordinator approves.
  - The label: R143's G16 against the hosting plan's G16 (rate limits).
- **RQ3. The import graph.** `allowed["internal/edgetest"] = {"api"}`, `toolExtra["tools/fakeaccess"] = {"edgetest"}`, and with G16 `clibuild` among the features.
- **RQ4. The step's constraints.** Section 1 now allows the listed web files, where the hosting plan's decision 6 had the step touch no web file. The look step that decision protected has landed (R142).
