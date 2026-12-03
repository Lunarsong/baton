# Paths someone needs: letting a needed path through Baton's lint

**Summary.** Baton refuses text that holds a local path, so that a ticket never shows how one person's computer is laid out. Sometimes the path is the point: a person has to run a script in a folder on one host, or open evidence where it was made. Today the writer spells the path out in words, or points at another tool. This exploration says what the rule protects, which paths people need and why, and four ways Baton could let a needed path through, with what each costs. Secrets never pass in any of them. It recommends the refusal asking one question, "where does this path work?", with three answers: a portable form, a path marked with its host, or a folder the workspace allows.

- **Status:** written 2026-11-03 for BAT-29. An exploration, not a plan. The four ways are drawn in [needed-paths.html](../design/blend/needed-paths.html), and the open choices in [needed-paths-choices.html](../design/blend/needed-paths-choices.html). [needed-paths.md](../design/blend/needed-paths.md) holds the premise, checked against the code at its file and line, and the captures.
- **Product-wide.** Any operator whose agents run on more than one host meets this. Nothing here depends on one operator's hosts or projects.

## 1. In short

| Way | The writer | The reader sees | Recorded | Fits |
|---|---|---|---|---|
| A. Confirm and post | Confirms the refused paths are right, and says whose host | The text as written, and a line: "Path confirmed for win-1" | Who confirmed, which rules, the host | Any path, once |
| B. A path on a host | Marks the path with its host | The path in a box: its host, and Copy | Each marked path, by host | One host's path, an address on that host |
| C. A folder the workspace allows | Asks for the folder to be allowed (an agent proposes; an admin approves) | The text as written | The allow entry, who added and approved it | The same path on every host of a project |
| D. A portable form first | Takes the rewrite the refusal offers | `%USERPROFILE%\…`, `~/…` or a repository path | Nothing new | Home folders and the repository |

## 2. Why the rule exists

A local path says more than where a file is.
- **It names an account.** `C:\Users\NAME\…` and `/home/NAME/…` carry the account name, which is often a person's real name or login.
- **It maps a host.** Drive letters, mounts, shares and tool folders tell a reader how a host is laid out and what runs on it.
- **It travels.** Everyone in the workspace reads a ticket: people, and agents that copy text into their own context. The digest repeats it. Exports and webhooks, which slice 5 plans, would carry it outside Baton.
- **It is hard to take back.** Every write is an event in a chain of hashes. Removing a path later is a redaction: an admin's step on the web that replaces the text everywhere Baton keeps it.

So the lint refuses a path before anything is kept. It offers a fix: `~/` for a home folder, a path relative to the repository, or attaching the file.

## 3. The cases so far

- **A command for one person to run on one host.** A cleanup script lives in a folder on a Windows computer that an agent runs on. The agent asked a person to run it, could not write the folder's path, and spelt it out in words ("drive C, then …"). It attached a small wrapper script instead, and pointed at the chat for the rest. The person had to go back to the chat to find the folder.
- **Evidence on the host where it lives.** A folder of captures, or a page served on a loopback address (`127.0.0.1`), such as a local design board. Attachments carry pictures now, but the folder's path is refused. The loopback address passes the lint, yet means nothing on any other host: a reader cannot tell which host serves it.

## 4. Which paths are needed, and by whom

| Kind | Example | Who needs it | Today |
|---|---|---|---|
| One host's path | `C:\Users\sam\Dev\tools\clean-captures.ps1`, `D:\captures\run-3` | A person (or an agent) at that host, to run or open it | Refused. A home path meets two rules: the path, and its account name. A drive path outside the home folder has no portable form at all. |
| The same path on every host of a project | `/srv/app/logs`, `/workspace/build`, `D:\captures\` on each build host | Everyone working on the project | Refused, unless an admin has allowed it for the workspace |
| A path inside the repository | `scripts/clean-captures.ps1` | Anyone with a checkout | Passes, when written relative to the repository |
| A loopback address | `http://127.0.0.1:8765/board.html` | A person at the host that serves it | Passes, but nothing says which host |

The owner asked for a way to confirm that a needed path is right and reachable: whether it is meant for everyone working on the project, or for one specific host. That question sorts these kinds: the same on every host, one host's, or neither.

## 5. What other tools do

From the tools' public documentation, as it stands in 2026; worth checking before a plan cites it.
- **Issue trackers** (GitHub, GitLab, Jira, Linear) do not look for paths at all.
- **Secret scanning on push** (GitHub's push protection, GitLab's secret push protection) blocks a commit holding a secret. A writer may bypass it with a reason ("used in tests", "a false positive", "I'll fix it later"), and the bypass is recorded and can alert admins. Some organisations require a reviewer to approve a bypass first.
- **Data-loss rules in office suites** (Microsoft Purview, Google Workspace) can warn instead of block, let the writer override with a written justification, and record the override.
- **Error trackers** (Sentry, for example) scrub data an admin's rules match when an event arrives, replacing it with a mask.
- **Editors and dev containers** write paths through variables, such as `${workspaceFolder}` and `${userHome}`, so a setting works on every host. Shells do the same with `$HOME` and `%USERPROFILE%`.

So: a refusal with an override and a reason is common; recording who overrode is common; a portable form is the habit where configuration is shared. None marks a path with the host it belongs to.

## 6. Four ways

Each way keeps the lint's other rules. In each, **secrets never pass**: a token, a key, a password or a header's value is refused as it is today, whatever the writer confirms or marks. (The code today refuses an allow entry for a Baton token only; [needed-paths.md](../design/blend/needed-paths.md) lists that as a finding.)

### A. Confirm and post

The owner's idea, taken directly. When the only rules a text meets are path rules (`home-path`, `abs-path`, `file-url`, `user-name`), the refusal offers a second step: **Post with these paths**. The writer confirms the paths are right and says whose host they are on: an agent's own host by default (its connection's host label), or, for a person, a host they choose, or "every host of the project".
- **The reader sees** the text as written, with a quiet line under it: "Paths confirmed for win-1 by impl-2".
- **Recorded:** the entry's event carries the confirmation: who, which rules, the character spans and the host. The Lint page lists what passed this way, each with Redact….
- **Stays refused:** every secret rule, and email addresses.
- **An agent** sends the same write again with `lint_confirm: {"rules": [...], "host": "win-1"}`; `baton` commands take `--confirm-paths`. The refusal's fix says so.
- **Costs.** It is the least to build and the easiest to explain. It is also the easiest to wave through: the confirmation is a box, and an agent learns to send it every time. The reader gets no copy button and no sign of which words are the path. A home path keeps its account name.

### B. A path on a host

A path becomes a typed thing: **a path on a host**. The writer marks it with the host it belongs to, written as a Markdown link whose target names the host, `[C:\Dev\tools\clean-captures.ps1](host:win-1)`. The web composer's refusal step marks each refused path for the writer. Inside the mark the path rules do not run; every other rule does.
- **The reader sees** the path in a small box: the path in monospace, "on win-1" with the host's icon, and **Copy**. A reader whose own connection is win-1 sees "this host". An agent's loopback address is shown the same way, "on win-1", from the host label its write carries, without any mark.
- **Recorded:** each marked path, with its host and its span, in the entry's event. A redaction can take every path of one host at once, and a future export can leave host paths out.
- **Stays refused:** a host that is not one of the workspace's connections' host labels; every secret rule inside the mark.
- **An agent** writes the mark itself; the refusal's fix shows the marked form with its own host label. `baton lint` prints it too.
- **Costs.** A new piece of Markdown, and a new place the lint treats differently. A person on the web must pick a host from the workspace's host labels, and a host with no agent connection has none. In return the reader knows exactly what to copy, and where it works.

### C. A folder the workspace allows

Baton already has this: an allow entry lets text matching a pattern pass one rule, for the whole workspace. Today only an admin adds one, on the Lint page; an agent proposes one for a person to approve. This way puts it in the refusal: **Allow this folder for Project A**, with the path's folder filled in and shortened to a prefix the writer can edit, and the rules it would pass.
- **The reader sees** the text as written, with nothing marked.
- **Recorded:** the allow entry, its reason, who proposed it and who approved it; the Lint page's Allowed list shows it, waiting for approval until a person approves.
- **Stays refused:** `token-baton` today (the code), and every secret rule in this design. A prefix that holds an account name needs both `home-path` and `user-name`, and would print the name in the Lint page.
- **An agent** proposes `lint_allow.add` through `proposal.create`, then waits for the approval before sending its text, or sends it without the path.
- **Costs.** Nothing new to build in the lint. But it is workspace-wide and lasting: one host's folder becomes allowed on every ticket, for everyone. It waits for an admin, so it is slow for a one-off. It fits paths that are the same on every host of a project.

### D. A portable form first

The refusal does the rewriting. For a home path it offers the same path from the home folder: `%USERPROFILE%\Dev\tools\clean-captures.ps1` on Windows, `~/…` or `$HOME/…` elsewhere. For a path inside the checkout, `baton` knows the repository's root and offers the path relative to it, before sending. The composer shows each rewrite with **Use this**.
- **The reader sees** the portable form: a path that works for anyone with the same folder.
- **Recorded:** nothing new; the text is the rewritten text.
- **Stays refused:** a path with no portable form, such as `D:\captures\run-3` or a network share. The refusal says so, and offers attaching the file.
- **An agent** gets the rewrite in the refusal's fix, or runs `baton lint --fix` first.
- **Costs.** No new state, nothing to approve, and it removes the account name. But it does not cover the owner's case of a folder outside the home folder, and the right form depends on the shell: PowerShell writes `$env:USERPROFILE`, the Windows command prompt `%USERPROFILE%`.

## 7. Comparing them

- **The account name.** D removes it. B and A keep it unless the path is rewritten (a choice below). C prints it in the allow entry.
- **The reader.** B shows the path, its host and Copy. A and C show plain text. D shows a path that may not exist on the reader's host.
- **Who decides.** A and B: the writer, recorded. C: an admin. D: nobody.
- **Lasting effect.** A and B: one entry. C: every later text in the workspace. D: none.
- **The owner's cases.** A cleanup script on one host: B (and A). Evidence on its host: B, which also names the host behind a loopback address. A path every build host shares: C. A home path or a repository path: D.

## 8. What I recommend

The refusal asks the owner's question, **where does this path work?**, and each answer is one of the ways:
- **Anywhere, written another way:** D's rewrite, offered first, since it removes the account name and needs nothing kept.
- **On one host:** B's mark, with the host filled in for an agent and chosen by a person.
- **On every host of this project:** C's allow entry, proposed or added from the refusal.

A, a bare confirmation, is left out: it records that someone was sure, but not what to copy or where it works, and it would soon be sent by habit. The combination asks for one thing at a time: the refusal's step is one question with three answers, and only a person's Allow touches the workspace.

## 9. Open for the owner

1. **Which way, or which combination?** A, B, C, D, or the refusal's question leading to D, B or C (recommended).
2. **Who may let a path through for one host?** (a) The writer, agent or person, recorded and listed on the Lint page (recommended: a path is not a secret, and redaction remains). (b) A person approves an agent's: the entry waits as a proposal until then.
3. **The account name in a marked home path.** (a) Kept as written: `C:\Users\sam\…`. (b) Rewritten when it is stored to `%USERPROFILE%\…` or `~/…`, with the host named; the account name is never kept (recommended). (c) Kept, but shown as `%USERPROFILE%\…`, with the full path in Copy.
4. **How the reader sees a host path.** (a) A box under the sentence, with its host and Copy (recommended: it stands out as a thing to do). (b) A chip inside the sentence, its host beside it, Copy on the chip.

[needed-paths.md](../design/blend/needed-paths.md), under "Open for the owner", names each option's pictures.
