# Paths someone needs (BAT-29)

An agent asks a person to run a script that lives in a folder on one computer, and Baton's redaction lint refuses the folder's full path. The person goes back to the chat to find it. This is product-wide: any operator whose agents run on more than one host meets it. `docs/explorations/needed-paths.md` says why the rule exists, which paths are needed and by whom, and four ways to let a needed path through, with a recommendation. `needed-paths.html` draws the four ways in the blend, and `needed-paths-choices.html` draws the open choices, one state per option.

## The premise, checked against the code

Checked at 6646cd6b.

- **The path rules.** Baton's default rules run in this order: `home-path`, `abs-path`, `file-url`, `user-name`, then `email` and seven secret rules (`internal/lint/rules.go:46-59`). The path regexps are in `internal/lint/paths.go:41-80`:
  - a home path is `/home/NAME`, `/Users/NAME`, a WSL `/mnt/c/Users/NAME`, `C:\Users\NAME` or `~NAME/`;
  - any other absolute path starts at a system root (`/etc`, `/usr`, `/opt`, `/srv`, `/tmp`, `/Volumes` and the like), a drive letter (`C:\`, `D:\`) or a network share (`\\host\share`);
  - `/dev/null`, `/bin/sh`, `/usr/bin/env` and the like pass, since they are the same on every host.
- **What each kind of path meets.** A throwaway test, run once and removed, put each through `lint.Check`:

  | Text | Rules it meets |
  |---|---|
  | `C:\Users\sam\Dev\tools\cleanup.ps1` | `home-path`, and `user-name` for `sam` |
  | `C:\Dev\tools\cleanup.ps1`, `D:\captures\run-3`, `\\nas-1\share\captures` | `abs-path` |
  | `/home/sam/proj/scripts/clean.sh`, `/Users/sam/…`, `~sam/…` | `home-path` and `user-name` |
  | `/tmp/captures/run-3/`, `/srv/app/logs` | `abs-path` |
  | `file:///C:/Users/sam/board.html` | `file-url`, `home-path` twice and `user-name` twice |
  | `sam@box-a:~$ ./clean.sh` | `user-name` |
  | `~/proj/…`, `%USERPROFILE%\Dev\…`, `$HOME/…`, `${HOME}/…`, `scripts/cleanup.ps1`, `./scripts/…` | nothing: they pass |
  | `http://127.0.0.1:8765/board.html`, `http://localhost:5173/design/board` | nothing: they pass |

  So a home path always meets two rules, and a step that lets one through must say what happens to the account name. A drive path outside the home directory, such as `C:\Dev\tools\`, has no portable form at all.
- **A correction to the brief: local addresses pass.** The lint has no rule for a loopback address. `http://localhost:8080/var/checkout` is one of `abs-path`'s passing fixtures (`internal/lint/fixtures_test.go:135`), and the probe above passed `127.0.0.1` and `localhost`. A loopback address is not refused; it means nothing to a reader on another host, so what it needs is its host named.
- **What a refusal says.** 422 `redaction_lint`, "Text matched the redaction lint.", with up to 20 matches and the counts per rule; nothing is kept (`internal/problem/constructors.go:164-168`). Each match has the field, the line, the character offsets, the rule, the matched text (a token's masked to four characters and its length; other text cut at 48 characters) and a fix (`internal/lint/lint.go:63-83`). The fixes are fixed sentences (`rules.go:89-104`):
  - `home-path`: "Write ~/ in place of the home directory, or use a repository-relative path.", or "Use a repository-relative path (REST), or attach the file." with the path's rest after the account name, when that rest matches no rule;
  - `abs-path`: "Use a repository-relative path, or attach the file.";
  - `user-name` in a home path: "Remove the account name: write ~/ or $HOME for the home directory."
  None suggests `%USERPROFILE%`, and the rest of a Windows home path is offered as repository-relative even when it is in no repository.
- **The agent.** `baton call` prints the problem document and exits 5 (`internal/cli/exit.go:27`; `internal/cli/call.go:215`). `baton lint` checks text before sending it, and `baton lint file` checks a file as an upload would be checked (`internal/cli/lintfile.go:23, 35`).
- **The web composer.** The refusal is the danger notice, which lists each match as "FIELD characters S to E: RULE ("MATCH"); FIX" (`web/src/components/ProblemNotice.tsx:61-85`). The draft stays.
- **Allow entries.** A workspace's allow entry lets text matching a literal or RE2 pattern pass one rule, where the allowed text begins the match (`internal/lint/workspace.go:28-49, 299-361`). An entry for `/home/app/` must be added for `home-path` and for `user-name` to pass a path under it (`internal/workspace/lint_test.go:85-90`). Only an admin on the web adds one (`internal/auth/testdata/floor.json:28`); an agent proposes one for a person to approve (`internal/workspace/lint.go:88-103`, R158).
- **What can never pass.** The code refuses an allow entry for `token-baton` alone (`internal/workspace/lint.go:855-860`; `internal/lint/workspace.go:319`). The Lint page's mock-up says no text is allowed "for a token, a key or a password" (`lint.html:295`): the code lets an admin allow `private-key`, `jwt` and the other secret rules. That gap is a finding, below.
- **The Lint page** (`lint.html:234-398`): the workspace's own rules; Allowed, with an agent's proposal marked "waits for approval" and Review; Try a text; Scan, which lists stored text a newer ruleset matches by place, field, characters and rule, never the text; and Baton's fourteen rules, always on.
- **Redaction later.** An admin, on the web, replaces stored text or a file with a marker everywhere Baton keeps it, events included, with the hash chain still verifying (`internal/redact/redact.go:1-12`). `lint.scan` finds stored text that the current ruleset matches (`internal/redact/scan.go:20-25`), so text that passed under a removed allow entry can be found and redacted.
- **"The host."** Every event records its actor's connection host label at write time (`internal/api/common.go:186`). An admin enters the label when enrolling, and it is never taken from the host's own name (`internal/api/connection.go:23`); a person's CLI session reports one, shown as reported (`common.go:187-190`). The web shows an agent as "impl-1 on box-b" (`web/src/lib/format.ts:89`). A person writing on the web has no host label. So an agent's write can name its host without asking; a person must choose one.
- **Exports.** Export and webhooks are slice 5's (`README.md:134`); no export exists today.

## The pages

Both pages are generated from shared pieces by the lane's script, so every option's views share their markup and captions (R203). They load `blend.css`, then `needed-paths.css`.

- **`needed-paths.html`**: today, then A, B, C and D, each in the same four views, 20 in all: the refusal and the step (a person, lead, on the web, writing a home path and a drive path to qa); the entry as a reader sees it (an agent, impl-2 on win-1, asking lead to run the script); the agent's refusal and its fix (a terminal drawn on the page, ending with a key that stays refused); and the Lint page: what passed. Each view's 390 capture is its phone.
- **`needed-paths-choices.html`**: choices 2, 3 and 4, one state per option, 7 views, each question's options in the same view with the same caption. They use B's mark.
- **Constraints every way keeps:** one primary per view (R92); colour only for meaning, danger for the refusal and warning for waiting (R110, R122); secrets refused after every step; an agent's host filled in from its connection's host label, a person's chosen.

## Open for the owner

Pictures are in the lane's evidence, `shots/decision/` (cropped to the part that differs, 1280 at scale 2, Slate light and Graphite dark) and `shots/` (whole views at 1280 and 390).

1. **Which way, or which combination?** Recommended: the refusal asks where the path works, and the answer leads to D, B or C.
   - Today: `needed-paths--01-Today-the-refusal-and-the-step`, `--02-Today-the-entry-as-a-reader-sees-it`.
   - A: `needed-paths--05-A-the-refusal-and-the-step`, `--06-A-the-entry-as-a-reader-sees-it`.
   - B: `needed-paths--09-B-the-refusal-and-the-step`, `--10-B-the-entry-as-a-reader-sees-it`.
   - C: `needed-paths--13-C-the-refusal-and-the-step`, `--14-C-the-entry-as-a-reader-sees-it`.
   - D: `needed-paths--17-D-the-refusal-and-the-step`, `--18-D-the-entry-as-a-reader-sees-it`.
   - The terminal and the Lint page per way: views 03, 07, 11, 15, 19 and 04, 08, 12, 16, 20.
2. **Who may let a path through for one host?** (a) the writer alone, recorded (recommended): `needed-paths-choices--01-2a-the-writer-alone`; (b) a person approves an agent's: `needed-paths-choices--02-2b-a-person-approves`.
3. **The account name in a marked home path.** (a) kept as written: `needed-paths-choices--03-3a-kept-as-written`; (b) rewritten when stored (recommended): `--04-3b-rewritten-when-stored`; (c) kept, shown as a variable: `--05-3c-kept-shown-as-a-variable`.
4. **How a reader sees a host path.** (a) a box under the sentence (recommended): `needed-paths-choices--06-4a-a-box-under-the-sentence`; (b) a chip in the sentence: `--07-4b-a-chip-in-the-sentence`.

## The captures

Captured with Playwright 1.64 (Chromium), serving the blend folder on a free loopback port, each `section.mock-view` as an element screenshot at 1280 × 800 (scale 1) and 390 × 844 (scale 2), in Slate light and Graphite dark.

| Page | Views | Shots | Errors | Scroll width at 390 |
|---|---|---|---|---|
| `needed-paths.html` | 20 | 80 | 0 in each of 4 runs | 390 |
| `needed-paths-choices.html` | 7 | 28 | 0 in each of 4 runs | 390 |

The decision crops are 54 more (27 views × 2 looks). The PNGs, contact sheets and their index stay with the lane's evidence, not in the repository. `go test ./tools/namescan/` passes.

## Found on the way

- **Secrets an allow entry may cover.** The code refuses an allow entry for `token-baton` only; `private-key`, `jwt`, `url-credentials`, `auth-header`, `known-key-prefix` and `secret-entropy` can be allowed by an admin. The Lint page's design says no text is allowed for a token, a key or a password. Every way in the exploration keeps secrets refused; the allow entry's own check should refuse every secret rule, which is a follow-up outside this design.
- **The home-path fix.** For `C:\Users\sam\Dev\tools\cleanup.ps1` the fix offers `Dev/tools/cleanup.ps1` as a repository-relative path, which it may not be, and no fix offers `%USERPROFILE%`.

## Commits

| Commit | What |
|---|---|
| d5c3a580 | The premise note, checked against the code |
| 273e1f79 | The exploration, `docs/explorations/needed-paths.md` |
| 00ab94f9 | `needed-paths.html`, `needed-paths-choices.html` and `needed-paths.css`; the switcher, the overview and the README |
| 7d24b94b | Host, Baton's word, throughout; this note's pages, open choices and captures |
| (this one) | This table |
