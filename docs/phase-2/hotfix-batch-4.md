# Hotfix batch 4: reading attachments from the CLI, and describing operations (R203)

**Summary.** Three fixes on phase-2-build, each for every operator's Baton, kept clear of slice 3's areas and of the operations' descriptions in `internal/api` (R197, R203): BAT-43 (an attachment's bytes through `baton download` and `baton call`), BAT-44 (`baton ops NAME`) and BAT-45's README part (pictures that line up, and reading attachments).

## Premise

Confirmed at fdcaaefe.

**BAT-43.** `baton call attachment.content key=… id=at_…` gets Baton's 200 and stops at "not in JSON":
- `internal/api/register.go:714-723`: `attachment.content` and `attachment.thumbnail` are `registry.RawFile` operations; their answer is the file's bytes (`internal/httpapi/raw.go:220`, `writeFile`), with the type the file has.
- `internal/client/client.go:550-554`: `once` marks every 2xx whose Content-Type is not `application/json` as an answer from something in front of Baton (`Response.Edge`, guard `client_edge_2xx`), so `Response.OK()` is false for a file answer.
- `internal/cli/call.go:204-217`: `baton call` has no branch for `registry.RawFile` (it has one for `RawMultipart`, `:113`); it prints nothing for an Edge answer and calls `refused`, whose `edgeError` gives the 2xx "not in JSON" diagnosis (`internal/cli/edge.go:65-73`), exit 1.
- There is no command that writes an attachment's bytes: `baton attach get` (`internal/cli/attach.go:396`) reads `attachment.get`, whose `max_chars` gives a text file's start.
- What Baton sets on every answer: `internal/httpapi/headers.go:31-46` (`SecurityHeaders`): `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-origin`, a Content-Security-Policy, and HSTS behind https. A file answer adds its own (`internal/attach/files.go:471`, `fileOut`): the ETag, `Cache-Control: private, no-cache`, a sandboxing policy and `Content-Disposition`.
- The ETag: `"<sha256>"` for the content (`files.go:567`), the attachment's SHA-256 in lower-case hex; `"<sha256>-<size>"` for a thumbnail (`files.go:634`), where the SHA-256 is the original's, not the thumbnail's.
- The client reads at most 32 MiB of an answer (`client.go:53-55`, `:541`); a file is at most 25 MB (`internal/httpapi/raw.go:42`).

**BAT-44.** `baton ops` takes no argument (`internal/cli/ops.go:27`, `cobra.NoArgs`), and lists names, methods, paths and credentials only. The OpenAPI description is `httpapi.OpenAPI(registry)` (`internal/httpapi/huma.go:434`), built without a database, byte for byte what the server serves at `GET /v1/openapi.json` and what `api/openapi.json` holds (`tools/openapi`). The fixed import graph (`internal/app/importgraph_test.go:51`) does not let `internal/cli` import `internal/httpapi`, but it may import `internal/app`, which imports `httpapi`.

**BAT-45.** The README's "Make the pictures for comparing" paragraph (`README.md:296`) says every option gets the same views in the same order with the same captions; it does not say that an option's pictures show that option alone, that an option with nothing new to show gets a picture of the current state, or that the current state goes in the context first, as markdown. The agent sections on attachments (`README.md:277-285`) say how to upload, list and withdraw, not how to read a file's bytes, and the CLI section (`README.md:337`) and `baton call --help` say it prints the JSON answer, with "a 200 that is not JSON" an exit 1.

**Plan.**
1. BAT-43: the client takes a file answer as Baton's only when it carries Baton's ETag, which the file's bytes match (`client.Request.File`), and keeps the "not in JSON" diagnosis for anything else. `baton download KEY at_… [--out FILE] [--force] [--thumbnail 400|800]` writes the bytes through a temporary file in the same directory, checked against the ETag. `baton call` on a RawFile operation writes to `--out FILE` or to standard output off a terminal, and refuses at one.
2. BAT-44: `baton ops NAME` reads the operation from the OpenAPI description the server publishes (`app.OpenAPI`, a pass-through to `httpapi.OpenAPI`), resolving references; `--json` prints its parameters and request schema; an unknown name exits 1 with the nearest names.
3. BAT-45: the README's picture paragraph in place, reading attachments in the agent section on attachments, and the CLI section; `baton call --help`'s words for file answers.

**Verification standard.** Each fix ships with a test that is red without it, named here with its red run. BAT-43 on both engines against a real server: a text file and a PNG round trip byte for byte, an existing file is kept without `--force`, and a withdrawn file answers 410; against a fake server: a proxy's 200 page on a file operation is not saved, and an ETag mismatch keeps no file; at a pseudo-terminal: `baton call` and `baton download --out -` of a picture refuse. BAT-44: `baton ops` for `decision.raise` (nested options and images), `entry.append` and `wait.add`, as text and `--json`, and every operation resolves.

## BAT-43: an attachment's bytes from the command line

**Cause.** The client marks every 2xx that is not `application/json` as an answer from something in front of Baton, and `baton call` has no branch for a `registry.RawFile` operation, so `attachment.content` and `attachment.thumbnail` stop at the "not in JSON" diagnosis, exit 1 (premise above). No command writes a file's bytes.

**Fix.**
- `client.Request.File` (`internal/client/client.go`, `once`): a 2xx to a file request is Baton's when `isBatonFile` holds (`internal/client/file.go`, guard `client_file_etag`): its ETag is in Baton's form, `"<64 hex>"` or `"<64 hex>-N"` for a thumbnail, and for the file itself the bytes' SHA-256 is the one the ETag names. Anything else, a proxy's page or bytes changed on the way, keeps the "not in JSON" diagnosis and nothing is written. Baton's security headers are not asked for, since a proxy in front of Baton may strip one (the coordinator's ruling). A weak ETag (`W/"…"`), which a proxy that compresses an answer gives, is taken: the SHA-256 check still holds for the file itself, and a thumbnail's ETag is checked by its form only.
- `baton download TICKET ATTACHMENT [--out FILE | --out -] [--force] [--thumbnail 400|800]` (`internal/cli/download.go`): the attachment's own base name in the current directory, its directories dropped, or the id when that leaves no name (a thumbnail's takes its size, as `shot-400.png`); `--out -` writes to standard output, where only `text/plain` in UTF-8 with no control character but tab, newline and carriage return reaches a terminal. It sends the held credential, the Cloudflare Access token and the retries `baton call` does, and exits with its codes; a refusal prints its problem document. On success it prints one JSON object: file, bytes, sha256, media_type.
- The write (`writeNew`): a temporary file in the same directory, created owner-only, then a hard link into place, which fails on an existing file; with `--force`, a rename that replaces it. Where hard links fail (some file systems and network shares), the path is created exclusively (`O_EXCL`) first, which fails on an existing file too, and the rename then replaces that empty file of its own; so a file made after the first check is kept as well (the coordinator's ruling). `linkFile` is the seam a test replaces.
- `baton call` on a RawFile operation (`internal/cli/call.go`): the bytes go to a new `--out FILE`, whose fix names `baton download --force` when it exists, or to standard output off a terminal; at a terminal it refuses before sending, naming `--out` and `baton download`. `--out` on a JSON operation is refused. Its help gives file answers and the exit 1 for a file that is not Baton's.

**Tests** (`internal/cli`):
- `TestDownload`, both engines against a real server: a text file and a PNG round trip byte for byte, to their own names and to `--out`; an existing file is kept without `--force` (exit 2) and replaced with it; a thumbnail, once the blob job made it, is a PNG named `shot-400.png`; `baton call attachment.content --out` writes a new file and refuses an existing one naming `baton download --out FILE --force`, and without `--out`, off a terminal, writes the bytes to standard output; after `baton attach withdraw`, the 410's problem document is printed, exit 2, and nothing is written. Grade: keep.
- `TestDownloadOnlyBatonsFile` (guard `client_file_etag`), a fake server, through `baton download` and `baton call --out`: a proxy's 200 page, bytes that do not match the ETag, and an ETag of another form get the "not in JSON" diagnosis, exit 1, and leave the directory empty; a thumbnail's ETag on the file itself is refused; Baton's file without its other headers, and with a weak ETag, is written. Grade: keep.
- `TestDownloadWithoutHardLinks`, the seam failing every hard link: a new file is written; one another writer makes after the first check is kept (exit 2); `--force` replaces it; no temporary file is left. Grade: keep.
- `TestFileAnswersAtATerminal` (Darwin and Linux, a pseudo-terminal as standard output): `baton call` refuses and sends nothing; `baton download --out -` refuses a PNG and text holding an escape sequence, and writes plain text; the terminal never shows the picture's bytes or the escape. Grade: keep.
- Red runs. With `call.go`, `ops.go`, `root.go` and `client.go` as at fdcaaefe, `download.go`, `file.go` and `openapi.go` taken out, and a one-line stub for the seam, all four failed: `unknown command "download"`, `unknown flag: --out`, and `baton call` at a terminal sending the request and stopping at "200 OK, but not in JSON" (the bug). `client_file_etag` switched off (`-tags guardtest`): `TestDownloadOnlyBatonsFile` failed, the proxy's page, the changed bytes and the other ETag written. The fallback's `O_EXCL` taken out: `TestDownloadWithoutHardLinks` failed, the other writer's `late.txt` replaced.
- `internal/cli/guardcases.txt`: `fail none client_file_etag ./internal/cli TestDownloadOnlyBatonsFile`.

## BAT-44: `baton ops NAME`

**Cause.** `baton ops` takes no argument and lists names, methods, paths and credentials only (premise above).

**Fix.** `baton ops [OPERATION]` (`internal/cli/ops.go`). With a name, it reads the operation from `app.OpenAPI(operations())` (`internal/app/openapi.go`, a pass-through to `httpapi.OpenAPI`, which the fixed import graph lets the command line reach only through `app`), the description the server serves at `GET /v1/openapi.json`, built without a database. It prints the method, path, summary, credentials and access, then the path, query and header parameters and the body's fields, nested ones by their path (`options[].images[].caption`), each with its type, limits, enum, pattern, default, whether it is required, and its description; `$ref`s are resolved, the referring schema's own description kept. `--json` prints the operation with its `parameters` and `request_body` (content type, required, schema). An unknown name exits 1 naming the three nearest by edit distance. With no name, unchanged.

**Tests** (`internal/cli/ops_test.go`):
- `TestOpsDescribesAnOperation`: `decision.raise` (path parameter, options to their images' captions, the default's `on_deadline`), `entry.append` and `wait.add` as text; `decision.raise --json` (method, access, the one parameter, the body required, `options.items.properties.images.items.properties.caption.maxLength` 24); `decision.rase` exits 1 naming `decision.raise`. Grade: keep.
- `TestOpsAgreesWithOpenAPI`: for every operation, `--json` has no `$ref` left, its parameters equal `api/openapi.json`'s, and its body's fields are the published schema's. Grade: keep.
- Red run, with `ops.go` as at fdcaaefe: both failed (`baton ops wait.add --json=false: exit 1`, `baton ops setup.complete --json: exit 1`).

## BAT-45: the README

Text only, kept to lines hotfix-batch-3 does not touch:
- The picture paragraph ("Make the pictures for comparing") says R203's rule: an option's pictures show that option alone; every option gets the same views, in the same order, with the same captions, then its own; an option with nothing new to show gets a picture of the current state; and the context, in markdown, gives the current state first, then the pictures and comparisons.
- The attachments section adds `baton download` to its commands and a paragraph on reading a file: `attachment.get`'s `max_chars` for a text file's start, and `baton download` for the bytes, its names, `--out -`, `--force`, the SHA-256 check, `--thumbnail` and the 410.
- The CLI section: `baton ops NAME` in step 4; `baton call`'s file answers and `baton ops NAME`; the exit 1 row names an answer that is not Baton's.

**Owed.** hotfix-batch-3 has not merged into phase-2-build, so its README bullet on a "visual or interface choice" does not exist here yet; R203's rule goes into it once hotfix-batch-3 merges.

## Checks

PostgreSQL 17 through `scripts/with-postgres.sh` with `BATON_REQUIRE_PG=1`, so each database test ran on SQLite and PostgreSQL. The rows at 73e4060f are review round 1's fold; the rows at 2393e819 are the lane's, and no commit since touches the code they cover (only `internal/cli` and the README changed).

| Check | At | Result |
|---|---|---|
| `go build ./...`; `go vet ./internal/cli/`, also with `GOOS=windows`; `gofmt -l internal cmd tools` | 73e4060f | clean |
| `go vet` of `client` and `app` | 2393e819 | clean |
| Cross-builds, `CGO_ENABLED=0`, `go build -o /dev/null ./cmd/baton` for windows/amd64, linux/amd64, darwin/arm64 | 73e4060f | 3 built |
| `go test ./internal/cli/` whole, both engines | 73e4060f | ok: 77 top-level tests passed, 0 failed, 0 skipped, every declared test run; 9 engine subtests on each of SQLite and PostgreSQL |
| `go test ./internal/client/` whole | 73e4060f | ok: 27 |
| `go test ./internal/app/` whole, both engines | 2393e819 | ok: 14 |
| `go test ./tools/namescan/` | 73e4060f, with this record | ok |
| `scripts/check-api-drift.sh` | 2393e819 | no drift |

## The end-to-end run

The lane's `baton`, built at f0b29cb0 (the code as at a855e5d4), against `baton serve --demo` on a free loopback port with a scratch data directory: setup through the setup link, `impl-1` added to PA with a connection holding `read`, `write` and `attach`, `baton enroll`, `baton session start`, and a ticket, PA-7.

| Step | Result |
|---|---|
| `baton attach PA-7 notes.txt`, `baton attach PA-7 shot.png` (a 64 by 32 PNG) | two attachments |
| `baton download PA-7 at_…` for each | exit 0; `{"file":"notes.txt","bytes":27,…,"media_type":"text/plain"}`, `{"file":"shot.png","bytes":3858,…,"media_type":"image/png"}`; `cmp` identical with the originals |
| `baton call attachment.content key=PA-7 id=at_… --out call.png` | exit 0; `cmp` identical |
| `baton call attachment.content key=PA-7 id=at_… > piped.txt` | exit 0; `cmp` identical |
| `baton download` over an edited `notes.txt`; then `--force` | exit 2, "notes.txt exists, and was kept", the edit kept; then exit 0, `cmp` identical |
| `baton download PA-7 at_… --thumbnail 400` | exit 0; `shot-400.png`, a PNG of 64 by 32, the picture's own size, which is under 400 pixels |
| `baton attach withdraw`, then `baton download` in an empty directory | exit 2; the 410 `gone` problem document printed; the directory left empty |

## R90 triage

| Failure | Kind | Evidence | Fix | Re-run |
|---|---|---|---|---|
| `TestDownload`'s thumbnail, first run: 404 "has no thumbnail yet: it is on its way" | Defect in the test | Thumbnails are made by the blob job, not on upload (`internal/attach`'s own test runs `attach.JobBlobs` first) | The test runs `w.RunJob(t, attach.JobBlobs)` before the thumbnail | green on both engines |
| `go vet`, first run: `fakeID redeclared` | Defect in the test | `cfaccess_tty_test.go` declares `fakeID` | renamed `fileID` | clean |

## Review round 1

The review reconciled the lane's record and logs, probed what lands on disk on each platform, the marks and the proxy, the terminal and `baton ops`, ran four mutants of its own, and applied its findings as commits.

**Findings, applied by the review.**

| Finding | What | Commit |
|---|---|---|
| F1 | `baton call` took any size in a file answer's ETag, so a `"<sha>-400"` ETag on `attachment.content` skipped the bytes' SHA-256 check. Only `attachment.thumbnail`'s ETag names a size. `TestDownloadOnlyBatonsFile` runs `baton call` on the thumbnail-ETag row too, and a new row, "bytes changed under a weakened ETag", pins the check of a weak ETag's bytes. | 25ee7ff3 |
| F2 | `baton call --out -` wrote a file named `-`. It writes the bytes to standard output, where the terminal refusal applies; `baton call`'s help and the README say so. | f5501b67 |
| F3 | On Windows, an uploader's name such as `CON`, `nul.txt` or `com1.log` opens a device, and Windows drops a trailing dot or space, so the file written was not the one named. Such a name falls back to the attachment's id, and trailing dots and spaces are trimmed. `TestDownloadNames` checks Windows's rules and the others' on any system through a seam. | e9d44735 |
| F4 | A thumbnail's bytes are not checked, so the ETag's form alone marks the answer Baton's, and a form check that took 40 hex digits passed every test. `TestDownloadOnlyBatonsFile` refuses a thumbnail whose ETag holds 40. | 5219c625 |
| F5 | The README says a thumbnail's bytes are not checked against its ETag. | 6b9d224f |

**The review's mutants**, each restored (the files are byte for byte the committed ones):

| Mutant | Killed by |
|---|---|
| The ETag form check takes 40 hex digits for a thumbnail | Survived the lane's tests; killed by F4's check in `TestDownloadOnlyBatonsFile` |
| The SHA-256 comparison | `TestDownloadOnlyBatonsFile`, with the lane's rows alone and whole, where F1's row "bytes changed under a weakened ETag" fails too |
| The terminal refusal | `TestFileAnswersAtATerminal`: `baton call` at a terminal sent its request and showed a PNG's bytes |
| The reference resolution in `baton ops` | `TestOpsAgreesWithOpenAPI`: `baton ops handoff.write --json` left a reference |

**Notes, and this fold.**
- **N1, a default name starting with a dot.** An uploader's `.npmrc`, `.envrc` or `.bashrc` wrote a hidden file into the working directory, one tools there may read. The default name drops leading dots and spaces on every platform, as browsers do, and a name with nothing left, such as `...`, falls back to the attachment's id. A thumbnail's name follows from the trimmed name, so `.png` gives `png-400.png`, never `-400.png`. `--out` writes the name it is given. Tests: `TestDownloadNames`'s rows `...`, `.npmrc`, `../.bashrc` and `. .envrc` and its `.png` thumbnail, red at 6b9d224f on both platforms' rules; `TestDownloadLeadingDots`, red at 6b9d224f (the download wrote `.npmrc`), which also writes `--out .npmrc` as given. Commit 7985576e.
- **N2, accepted.** An interrupted download can leave a `.baton-download-*` temporary file in the target's directory.
- **N3, invisible format characters.** A name holding a format character (Unicode `Cf`), such as U+202E, which shows the end of a name reversed, or a zero-width space, could pass for another name. It falls back to the attachment's id, as a name with a control character does. Tests: `TestDownloadNames`'s rows for U+202E and U+200B, red at 7985576e. Commit 73e4060f.

## With hotfix-batch-3

phase-2-build, with hotfix-batch-3 merged at 6bc1b48e, merges into this branch at 2f4a661e without a conflict. Both batches change `internal/cli/call.go`, `internal/client/client.go` and the README. On the merged tree, `go test -count=1 -p 2` of `internal/cli`, `internal/client`, `internal/identity` and `internal/auth`, on SQLite and PostgreSQL (`scripts/with-postgres.sh`, `BATON_REQUIRE_PG=1`): all four ok. The README's *Show pictures* bullets from hotfix-batch-3 get R203's rule: each option's pictures show that option alone, and the current state and comparisons go in the context. They also say that a permission added during a session applies from the next one, as `baton session show` lists, and that reading a file needs only `read`.

## Commits

| Commit | What |
|---|---|
| ceaf64f3 | The record's premise, plan and verification standard |
| 3baf6963 | BAT-43: `baton download`, `baton call` on a file operation, `client_file_etag`, and their tests |
| a855e5d4 | BAT-44: `baton ops NAME`, and its tests |
| f0b29cb0 | BAT-45: the README |
| ca76131a | The record: each item's cause, fix and tests with their red runs, the checks, the end-to-end run |
| 2393e819 | The record: the thumbnail's size in the end-to-end run |
| 25ee7ff3 | Review round 1, F1: `baton call` checks `attachment.content`'s bytes whatever size its ETag names |
| f5501b67 | Review round 1, F2: `baton call --out -` is standard output |
| e9d44735 | Review round 1, F3: on Windows, the default name is no device and ends in no dot or space |
| 5219c625 | Review round 1, F4: the thumbnail ETag's form, pinned |
| 6b9d224f | Review round 1, F5: the README on a thumbnail's ETag |
| 7985576e | Review round 1's fold, N1: the default name drops leading dots |
| 73e4060f | Review round 1's fold, N3: a default name with a format character falls back to the id |
| 2f4a661e | Merge of phase-2-build, with hotfix-batch-3 |
