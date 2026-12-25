# Slice 4 build plan

> **Amended on 2026-10-26 for R143.** The owner answered BAT-D30 with B: all of slice 4 comes right after 2c, before 2d, slice 3, the find step, the proposals step and the GitHub step. This plan was written on 2026-10-12 for a place after slice 3, from code read at 80688f1, with nothing run. This amendment makes it buildable on top of 2c:
> - **What now comes later is cut or moved:**
>   - *2d:* nothing here needs its snapshot. Attachments sit in `view=current`'s evidence block, which 2d's `snapshot.get` reuses when it lands. 2d's kit parts `Reorder` and `Diff` are built here first, to 2d's own spec, and 2d uses them.
>   - *Slice 3:* the "no lease" rule for evidence simply holds, since slice 3's lease never covers evidence (4.1). The review-verdict template seed waits for slice 3's `review.submit`.
>   - *The GitHub step:* re-publishing the mirror after a redaction moves into the GitHub step's plan. That step adds it as an observer on the redaction hook slice 4 builds, with its *Check* rows, its test and its fail-closed check. The outbound client the S3 store needs is built here, in the part S3 uses, and the GitHub step extends it.
>   - *The proposals step:* nothing depends on it. Template and allow-list proposals already work through the follow-up's proposals (2b), with one registration per operation (section 2).
> - **Pictures on decisions** (R127, R132, R133, BAT-17): several pictures inside each option's card, as `decision-visuals.html` and `decision-visuals-phone.html` draw them; a picture on each of 2c's Look first links; images in a decision's context and with an answer's comment; the viewer and Compare. Section 2 gives the API by which an agent attaches pictures when it raises a decision, and the limits.
> - **The UI re-anchors on the blend and the kit as the look step built them** (R122, R125, R136 to R142), not on calm, after a design round that draws the pages the blend does not (section 6).
> - **Migrations 08100 onward** (R143), with the release guard at 00001 to 08007 after 2c (section 3).
> - **S3-compatible storage stays in scope.** The owner's Baton uses the disk store; a person moves stores later with slice 5's export and restore (section 3).
> - **The upgrade test loads a world made at 2c's confirmed commit** (section 7).
> - It also folds in F7, templates' done criteria (R87), and the rename step's names (R113, R117a), and holds the product docs to R114. It adds section 13, the order of work, and rulings 16 to 31.
>
> Each changed section says so under its heading. What the plan got right stands: the upload path, serving, the lint, redaction's coverage and triggers, templates, the budgets and the guards. **Nothing was run** to amend it. Statements about code are read from source at 929d00a; every statement about behaviour, bytes or time is **inferred, not run**.

> **Revised on 2026-10-26 after the adversarial review** (findings S4R-01 to S4R-26). The two blockers are fixed. Slice 4's kit parts leave `blend.css` for `slice-4.css`, which only its pages load (R143). The answer's `images` column now comes in 08103, before 08104 relaxes the answer's triggers and names it. The shoulds and nits are fixed where they fall, each marked *(revised for S4R-nn)*, and rulings 32 to 38 are added for the coordinator. [Section 14](#14-review-dispositions) lists every finding and what became of it.

**Summary.** Slice 4 adds evidence and hygiene:

- attachments on tickets and entries, from disk or S3-compatible storage;
- screenshots pasted into the shared editor and shown inline, from Baton's origin only, with a viewer and a comparison;
- pictures on decisions: several inside each option's card, one on each look, in the context and with an answer;
- the lint over attachments, plus workspace rules and allow-lists;
- redaction of any stored text or file everywhere Baton keeps it, decision answers included, with the chain still verifying, and a hook for what keeps copies outside Baton;
- versioned templates, whose checklists seed items with done criteria, and which agents propose through the follow-up's proposals.

Three builders: server; UI; attachments, storage and integration. A design round in the blend comes before them.

- **Status:** proposed on 2026-10-12, under the owner's authority to continue. **Amended on 2026-10-26 for R143:** built right after 2c. Its contract starts on 2c's tree once 2c's `check-all` passes, and it re-anchors on 2c's confirmed commit before its own `check-all` (ruling 1). Every byte and time figure is **inferred from code, not run**.
- **Inputs:** the brief and addendum; design 1, 2, 5 to 7, 9, 12, 13, 16, 17; appendix A to E and G6 to G10; the 2a, 2b, follow-up and 2c plans and rulings; owner-sync; brief coverage (R77); the code at 80688f1.
- **Inputs added on 2026-10-26:**
  - the [rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) to R143, above all R127, R132, R133 and R143;
  - the blend in `docs/design/blend/`: its README, `decision-visuals.md`, `decision-visuals.html`, `decision-visuals-phone.html` and the pages it draws;
  - the kit as the look step built it, in `web/src/ui` and the [look step results](look-step-results.md), with the [written layouts](look-step-layouts.md);
  - the [2c plan](slice-2c-plan.md) as amended on 2026-10-17;
  - the hosting step's plan, on its own branch, for the proxy in front of Baton and the client's headers;
  - the code at 929d00a.
  The [2d](slice-2d-plan.md), [slice 3](slice-3-plan.md), [proposals step](proposals-step-plan.md) and [GitHub](github-plan.md) plans were read only for what this plan no longer takes from them.

## 1. Scope

*Amended on 2026-10-26: decision pictures and F7 join; the mirror's re-publishing and the review-verdict seed leave; the right-hand column names each later step.*

| In slice 4 | Left for later |
|---|---|
| `attachment.*`: type and size checks, decoding, deduplication, metadata, thumbnails, serving that never executes (gap 16); disk and **S3-compatible storage** (R77), through the part of G10's outbound client that S3 needs; *(revised for S4R-07 and S4R-08)* withdrawing an upload nothing cites (ruling 32), a workspace quota and a free-space floor (ruling 35) | **Slice 5:** export and restore (the move between stores), A11's upload address for HTTP MCP, MCP tools, full-text search, anchors |
| Pasting into the kit's `MarkdownEditor` (R52); inline images from Baton's origin only (R38); gallery; viewer; comparison; attachments as evidence (I19, AD-4, AD-10) | HEIC and AVIF thumbnails; text inside pixels (D5) |
| **Pictures on decisions** (R127, R132, R133): each option's `images`, a picture on each of 2c's `looks`, images in the context and with an answer; the strip inside each option's card, the viewer and Compare, as `decision-visuals*.html` draw them | Compare in three panes (AD-10 stays at two images; `decision-visuals.md`) |
| The lint on text attachments; workspace rules, allow-lists, `confidential` (D3); `lint.check`, `lint.scan`, *(revised for S4R-13)* attachments included (ruling 37); re-lint under the lock; `known-key-prefix` | |
| Redaction (D6) of text, files, pictures and **decision answers** (left here by 2b), with a hook for observers; G6's runtime role | **The GitHub step:** re-publishing the mirror after a redaction, as an observer on that hook, with a *Check* row per issue and its test (section 4) |
| `template.*`; creating from a template; **template proposals** through the follow-up's proposals; a template's checklist seeds items with `done_when` (F7, R87) | **Slice 3:** the review-verdict seed, with `review.submit`. **2d:** `snapshot.get`, which carries attachments from the shared builder with no change here |

## 2. Operations

*Amended on 2026-10-26: the decision rows and the subsection on pictures; `redaction.plan` without mirrored issues; the proposable operations, read against the follow-up's code; the evidence reference's shape; F7's rows; and the names.*

Common refusals (400, 401, 403 `access_required` or `scope_missing`, 404, `redaction_lint`, `busy`, `version_conflict`, 428) are not repeated; every 403 carries `who_can`.

| Operation | HTTP | Rules | Further refusals | Events |
|---|---|---|---|---|
| `attachment.upload` | `POST /v1/tickets/{key}/attachments` (multipart: `file`, `meta`, `entry`, key) | Scope `attach`; key from agents; no lease, since evidence never needs one (4.1); a raw streaming route (section 4), then the command. *(Revised for S4R-08.)* Rate limits: 200 MB a minute per actor (a person or an agent, across its credentials) and 400 MB a minute per workspace | 413, 415, `content_redacted`, `lint_rules_changed`, `storage_unavailable`, `rate_limited`; *(revised for S4R-08)* `507 quota_exceeded` and `507 storage_full` (ruling 35) | `attachment.uploaded` |
| `attachment.list`, `.get`; content | `GET /v1/tickets/{key}/attachments`, `/v1/attachments/{id}`, `…/content`, `…/thumbnail` | Read; `get` adds where it is referenced (from `attachment_ref`, section 3) and `max_chars` text; content has section 4's headers | 410 `gone` | — |
| `attachment.withdraw` *(added for S4R-07; ruling 32)* | `POST /v1/attachments/{id}/withdraw` | Scope `attach`; key; only the actor who uploaded it, within 24 hours of the upload, while no `attachment_ref` row names it. The row stays, marked withdrawn (`GET` 410 `gone`); its bytes and thumbnails are deleted after commit by a retried job unless a live attachment shares the hash; the same bytes may be uploaded again | 403 (another actor's upload) with `who_can`; `409 attachment_in_use`, naming where it is cited; `409 withdraw_window_closed`, with the fix "ask an admin to redact it" | `attachment.withdrawn` |
| `admin.storage` *(added for R157; B3-G2)* | `GET /v1/admin/storage` | Operator, web, a read: the store's kind, free space (absent for S3, which cannot tell) and floor, the bytes every workspace's files take, and a page of workspaces by key, each with `stored_bytes` and `quota_bytes` (rows within 360 bytes, the name cut first; pages of `limit` rows or 8 KB). Server admin's figures draw from it (ruling 35, section 6) | `storage_unavailable` | — |
| `workspace.storage` *(added for R158)* | `GET /v1/workspaces/{ws}/storage` | Admin, web, a read: the workspace's `stored_bytes` and `quota_bytes`, at most 200 bytes; its Config page shows them (ruling 35, section 6) | — | — |
| `lint.check` | `POST /v1/lint/check` | Read; fields or text, optionally with a workspace's rules; stores nothing | — | — |
| `lint.scan` | `GET /v1/workspaces/{ws}/lint/scan?scope=rows\|events\|attachments` | Read; text written under an older ruleset that the current one matches: object, field, offsets, rule id, never the text. *(Revised for S4R-13; ruling 37.)* `scope=attachments` reads the text attachments, archive members and image metadata linted under an older ruleset, outside the lock, at most 64 MB of decoded text a call, continued with `after`; a hit names the attachment and its line, the member and its line, or the metadata field | — | — |
| `lint_rule.*`, `lint_allow.*` | `POST /v1/workspaces/{ws}/lint/rules`, `…/allow`; `PATCH …/{id}`; `POST …/{id}/remove` | Floor, admin, web; one command per rule; a literal or RE2 `lint_pattern`; `confidential`; reason. Allow entries are **proposable** (below) | `lint_pattern_invalid` | `lint_rule.*`, `lint_allow.*` (id, pattern hash) |
| `redaction.plan` | `POST /v1/admin/redactions/plan` | Web, admin, a read: every place each target is kept, other occurrences of 16 or more characters, what each registered observer reports (none in slice 4; section 4), `as_of_seq`. *(Amended for R160.)* Also each of a target object's events holding an earlier value of its field, with its place in the payload, and occurrences in event payloads as well as rows; the apply takes the ticked events' seqs in `events`, and a target with `earlier_only` keeps the field's text now | — | — |
| `redaction.apply` | `POST /v1/admin/redactions` | Floor, admin, web; key; up to 50 targets (object, id, field, optional span); reason; the plan's `as_of_seq` | `redaction_too_large`, `version_conflict` | `redaction.applied` (R18's shape) |
| `template.list`, `.get` | `GET /v1/workspaces/{ws}/templates`, `…/{key}?version=` | Read; built-in seeds are version 0 | — | — |
| `template.edit`, `.activate`, `.retire` | `POST …/templates/{key}`, `…/activate`, `…/retire` | Floor, human members (admins if config says so); key; `edit` takes target, fields, sections and `activate`, and is **proposable** (below) | `template_invalid` | `template.edited`, `.activated`, `.retired` |
| `template.propose` | A2's `POST …/templates/{key}/versions` | Scope `propose`; runs `proposal.create` of `template.edit`, so there is one queue and one approval path. *(Amended for R158.)* The proposed version is checked as `template.edit`'s input when it is proposed, its size and value limits among the rules, as `proposal.create` checks `template.edit` and `lint_allow.add` | The follow-up's; `template_invalid` | `proposal.created` |
| `ticket.create`, `entry.append`, `decision.raise` | As before | Optional `template`: required fields and sections checked, version recorded. **F7:** a ticket created from a template with a `checklist` field gets its items, each with `done_when`, through 2c's items in the same command | `required_fields_missing` (`section:` paths) | As before, and `item.added` |
| `item.add` (changed, F7) | 2c's | An agent's item with no `done_when` whose text starts "look into", "investigate", "clean up" or "improve" gets the hint `item_vague` in its acknowledgement. It never refuses | — | As 2c |
| `decision.raise`, `.amend`, `.record` (changed) | As 2b and 2c | Each option takes `images`; each of 2c's `looks` takes an `image`; the context may embed `attachment:` images. See *Pictures on decisions* below | `invalid_reference` | As before |
| `decision.answer`, `.answer_batch` (changed) | As 2b | *(Revised for S4R-18.)* `images` beside `comment` in the answer's body, which is flat since `DecisionAnswerFields` is embedded (example below): pictures with the comment, which stays plain text (ruling 22). Each item of `answer_batch` takes `images` too, under the same limits; neither reply carries a picture | `invalid_reference` | As before |
| Evidence references | Summary, entries, items, decisions | `EvidenceRef` gains `attachment` (`at_…`), which satisfies I19 (2a ruling 11). An `attachment:at_…` image in markdown names an attachment of the same workspace (I18). *(Revised for S4R-05; ruling 34.)* Only an image node whose destination is exactly `attachment:at_…` is a reference: inline (`![alt](attachment:at_…)`) or by reference (`![alt][r]` with `[r]: attachment:at_…`). Code spans, fenced and indented code, autolinks, links, raw HTML and plain text never are. One CommonMark parser reads them in Go (goldmark), and a parity corpus holds it to the web's markdown-it. Each read of a text that holds references carries `refs`: per attachment its id, state and size in pixels, from `attachment_ref`, and the web renders an image only for an id listed there | `invalid_reference` | — |

*(Revised for S4R-06.)* The daily sweep deletes store objects no row needs: `pending/` files older than 24 hours, objects whose hash has no `blob` row (a promote whose command never committed), and the bytes of redacted hashes and of hashes left only by withdrawn attachments. It records `blob.swept` with the counts (G9). It never reads `attachment_ref`: an attachment nothing cites, such as a log from `baton attach`, is still an attachment, and it stays. Thumbnails and blob deletions are bookkeeping jobs on `app`'s runner.

### Pictures on decisions (added 2026-10-26)

R127, R132 and R133, as `decision-visuals.md` (item 5) specifies them and `decision-visuals.html` and `decision-visuals-phone.html` draw them. A picture is an attachment, so it is served from Baton's origin and opens on a phone, where a link to an address on the owner's computer opens nothing.

**How an agent attaches pictures when it raises a decision.** Two calls, both through the API:

1. It uploads each picture to a ticket the decision will block or be about: `baton attach PA-7 shots/a-desktop.png`, which is `attachment.upload` (`POST /v1/tickets/PA-7/attachments`, scope `attach`, with an idempotency key). The reply gives the attachment's id; identical bytes reuse the blob.
2. It raises the decision and names them, in each option's `images` and each look's `image`:

```json
{
  "question": "Which layout does the arcs page use?",
  "options": [
    {"key": "A", "label": "One page", "explanation": "Every arc in one list, Now first.",
     "images": [
       {"image": "attachment:at_01JB…", "caption": "On a desktop", "alt": "The arcs page as one list, with Now at the top."},
       {"image": "attachment:at_01JB…", "caption": "On a phone"}
     ]},
    {"key": "B", "label": "Steps", "explanation": "One step per screen.",
     "images": [
       {"image": "attachment:at_01JB…", "caption": "On a desktop"},
       {"image": "attachment:at_01JB…", "caption": "On a phone"}
     ]}
  ],
  "recommendation": {"option": "A"},
  "addressee": "role:owner",
  "fields": {
    "about": ["PA-7"],
    "looks": [{"url": "https://previews.example.com/arcs.html", "label": "Arcs page (mock-up)", "image": "attachment:at_01JB…"}]
  }
}
```

- `decision.amend` replaces `options`, their pictures with them, or `fields.looks`. `decision.record` takes `images` on its options too.
- **In the question.** The question stays plain text of up to 300 characters. What to look at goes in 2c's `looks`, each with its picture, and the context, which is markdown, may embed `![Before](attachment:at_…)`, shown as a thumbnail chip that opens the viewer. *(Revised for S4R-19.)* The context holds at most 8 such pictures.
- **In comments.** A ticket's notes, questions and replies are markdown, so a pasted image is a reference in the text (section 6). A decision answer's comment is plain text, stored byte for byte (I13), so its pictures go in the answer's `images` and show under the comment (ruling 22). *(Revised for S4R-18.)* The answer's body is flat, so `images` sits beside `comment`:

```json
{
  "expected_version": 3,
  "kind": "final",
  "option": "B",
  "comment": "B, but the message needs the card's last four digits.",
  "images": [
    {"image": "attachment:at_01JB…", "caption": "Suggested wording", "alt": "The refused-code message with the card's last four digits."}
  ]
}
```

  Each item of `decision.answer_batch` takes `images` the same way, under the same limits. Neither reply carries a picture, so 2b's 512 bytes per answer hold.
- **The raiser makes the pictures** as `decision-visuals.md` says: it renders each mock-up and each state worth seeing and crops each to the part that differs. Every option gets the same views in the same order, with the same captions where they apply: "On a desktop", "On a phone", then the states every option has, then its own. The strips then line up as columns across the options, and Compare matches like with like. The README's agent section says so.

**Limits.**

| What | Limit |
|---|---|
| Pictures on an option | 8 (R133), shown in the raiser's order |
| Looks | 2c's 4, each with at most one `image` |
| Pictures on an answer | 4 (ruling 22) |
| Pictures in the context | 8 *(added for S4R-19)* |
| Pictures on a decision | *(Revised for S4R-19.)* At most 60 as raised: 6 options with 8 each, 4 looks and 8 in the context. Each answer adds at most 4 of its own |
| `image` | `attachment:at_…`: an attachment of the workspace, on a ticket in the decision's `blocks` or `about` (ruling 18), neither redacted nor withdrawn at the raise, of a raster type the upload accepts (PNG, JPEG, GIF, WebP) |
| `caption` | Optional; 24 characters, as drawn (ruling 19). It names the view |
| `alt` | Optional; 300 characters. Without it, a picture's alt text is its caption with the option's label |
| Each file | The upload's own limits: 25 MB (C1), 50 megapixels and 100 frames. A thumbnail is made up to 50 megapixels, of a picture that takes at most 256 MB to preview; past that the card shows "No preview", a link that opens the file |

**Refusals.** A picture naming an unknown, redacted, withdrawn or non-image attachment, or one on a ticket the decision neither blocks nor is about, is refused with `422 invalid_reference`. The refusal names the field (`options[1].images[2].image`) and the fix ("attach it to PA-7, or add its ticket to `about`"). Going past a count is the schema's refusal. An amend that drops from `blocks` and `about` the ticket a picture lives on, while the picture stays, is refused with `invalid_reference` naming the picture. A picture redacted after the raise stays in its place as "Redacted", with who and when, so the card never shifts.

**Reads.** `decision.get` gives every picture with its caption, alt text, the thumbnail's state (`ready`, `pending`, `redacted` or `no_preview`), its size in pixels, and who attached it and when. `decision.get?view=card` gives each option's first five, without alt text, and the count of the rest (section 5); the viewer reads the rest from `decision.get`. Every picture's bytes come from the attachment's own `…/thumbnail` and `…/content`.

**Where it is stored.** An option's pictures live in `decision.options` and a look's in 2c's looks, and both travel in `decision.raised`, `.amended` and `.recorded`. An answer's pictures live in `decision_answer.images` (08103, *revised for S4R-02*) and in `decision.answered`, and are copied byte for byte into the decision entries the answer writes (I13). Each reference also writes an `attachment_ref` row (section 3).

### Proposable operations through the follow-up's proposals (added 2026-10-26)

**Template proposals already work through the follow-up's proposals (2b), with one registration per operation; nothing comes from the proposals step.** Read in the code:
- The mechanism is generic. `registry.Spec.Proposable` marks an operation, and `validateProposable` requires a floor write whose input implements `ProposalInput` and declares `proposal_mismatch`, `request_closed`, `invalid_reference` and the event `proposal.approved`. `core.consumeProposal` hands an approval to the hook at stage 7, and the follow-up's `proposal.create`, `.list`, `.get`, `.withdraw` and `.deny`, the card at `/p/:key`, and the *Approve* section and count serve any proposable operation.
- An operation is proposable only once it is registered. Today `api.ProposableOperations` lists eight: `agent.create`, `member.add`, `.update`, `.remove`, `connection.add`, `.update`, `.revoke` and `config.change`. `internal/proposal` switches on the operation in `decodeStored`, `whatLine`, `stale` and `placeTarget`, and the web in `web/src/lib/approvals.ts`'s tables and `ProposalCard`.

So B1 marks `template.edit` and `lint_allow.add` proposable and adds each to those places. A template proposal's card shows the proposed version read-only, with its `Diff` against the active one, and `stale` compares the template's `active_version`. The follow-up's floor rules (`floor.go`) need nothing new: neither operation gives `propose` or `provision`. `template.propose` stays A2's route over `proposal.create`.

### Names (added 2026-10-26)

Every name slice 4 defines uses the rename step's six words (person, agent, connection, member, actor, operator) and nothing else invented. `TestNoOldNames` checks the tree (R113). **Chosen names are user text** (R117a, R118): what a person or an agent chooses and slice 4 stores is allowed whole wherever it is copied, and joins `tools/namescan/allowlist.go` in B1's contract commit. That covers:
- an attachment's `filename` and `meta`;
- a lint rule's and an allow entry's `pattern` and `reason`;
- a template version's `fields` and `sections`;
- a redaction's `reason` and its marker;
- a picture's `caption` and `alt`, in options, looks and answers;
- the events and stored idempotency responses that carry them.

The allowlist in the code is the source of truth, not this list (R118).

## 3. Data model and migrations

*Amended on 2026-10-26: migrations 08100 to 08104 (R143), the release guard after 2c, `attachment_ref`, the answer's pictures, and where the files live.*

| Table | Columns (beyond the conventions) | Indexes |
|---|---|---|
| `blob` | `sha256`, `size`, `media_type`, `storage_key` (`<ws>/<sha256>`), `thumb_key`, `thumb_state`, `redacted_at` | Unique (ws, `sha256`) |
| `attachment` | `id` (`at_`), ticket, `entry_id`, `blob_sha256`, `filename` (base name, 200), `media_type`, `size`, `meta` (20 pairs, names of 1 to 40 characters (`a-z`, `0-9`, `.`, `-`, `_`), values 200; *added for RR1-G2, R165*), `linted`, `lint_ruleset_version`, lines or pixels, uploader (I4), `created_seq`, `redacted_*`, *(added for S4R-07)* `withdrawn_seq` | (ws, ticket, `created_seq`); (ws, `blob_sha256`) |
| `attachment_ref` (added 2026-10-26) | Derived, written in the command that stores a reference: `attachment_id`, the object (`summary`, `entry`, `decision`, `decision_answer`, `item`) and its id, and the place (`body`, `options[1].images[2]`, `looks[0]`, `evidence[3]`) | (ws, `attachment_id`); (ws, object, id) |
| `attachment_ref_start` (added for S4R-05) | One row per workspace that existed when 08100 ran: `workspace_id` and `seq`, that workspace's event head then, since `seq` counts per workspace stream (00003's key is (`workspace_id`, `seq`)). A workspace with no row reads as 0. Text written by an event of that stream at or below it holds no references (ruling 34) | Primary key (`workspace_id`) |
| `blob_job` | Bookkeeping: kind (thumbnail, delete), key, attempts, `next_at` | (state, `next_at`) |
| `lint_rule`, `lint_allow`; `lint_ruleset` | Kind, `pattern`, `pattern_hash`, `confidential`, `rule`, `reason`; (ws, `version`) to `defaults_version`, `rules_hash` | (ws, state); key |
| `template`; `template_version` | Pointer: `key`, `active_version`. Insert-only versions (E7): `version`, `target_kind` (ticket, entry, decision), `target`, `fields`, `sections`, `body_hash`, creator, `proposal` | Unique (ws, `key`); (ws, `key`, `version`) |
| `redaction` | Targets, reason, admin, `seq`, counts; never the text | (ws, `seq`) |
| `ticket`; `workspace` | `template_version_id`; `lint_version` and, *added for S4R-08*, `stored_bytes`: the sizes of its live blobs, each hash once, kept by the commands that add, withdraw and redact them | — |
| `decision_answer` (added 2026-10-26) | `images` (JSON, `'[]'` by default), added by 08103 *(revised for S4R-02)* | — |

`attachment_ref` serves `attachment.get`'s "where it is referenced", the gallery's "used in note #12", the redaction plan, the web's rendering (a reference renders only when its read's `refs` lists it; section 2) and `attachment.withdraw`, which refuses a cited attachment. *(Revised for S4R-06.)* The sweep never reads it (section 2). It is derived state, outside the hash, and a check holds it equal to a rescan of the stored references written after `attachment_ref_start`.

**Config:** `attachments.unlinted_binaries` (false), `templates.editors` (members) and, *added for S4R-08*, `attachments.quota_bytes` (10 GiB a workspace), defaulted when absent (R36). The instance gains G9's `storage`, disk by default, with `storage.min_free_bytes` (5 GiB; ruling 35), and G10's `outbound.allow_ranges` (none; section 4).

**Migrations** *(amended on 2026-10-26; R143; revised for S4R-02)*, numbered above 2c's 08000 to 08007:
- `08100_attachment.sql`: `blob`, `attachment`, `attachment_ref`, `attachment_ref_start` with a row per workspace (each workspace stream's `MAX(seq)` from `event`), `blob_job`;
- `08101_lint.sql`: the lint tables and `workspace.lint_version`;
- `08102_template.sql`: the template tables and `ticket.template_version_id`;
- `08103_decision_pictures.sql`: `decision_answer.images`. Adding a column with a constant default fires no update trigger on either engine, so 06003's blanket trigger, still in force here, is untouched;
- `08104_redaction.go`: it relaxes `event_no_update` (00004) and `decision_answer_no_update` (06003) to the marker's shape on both engines, now that every column they name exists; adds the `template_version` triggers, which refuse every `DELETE` (and `TRUNCATE` on PostgreSQL) and every `UPDATE` but one that makes a field's `doc`, a checklist item's `text` or `done_when`, or a section's `heading` or `hint` the marker whole, every other column, member, list and order unchanged *(amended for R157)*; and on PostgreSQL adds the owner-role `SECURITY DEFINER` redaction function (G6).

**What the relaxed answer trigger accepts** *(added for S4R-02)*. An `UPDATE` of `decision_answer` passes only if:
- `text`, `comment` and `reasoning` are each unchanged, the marker whole, or, for a span (ruling 10), a value holding a marker the old one did not, at most the marker's 120 bytes longer. The trigger proves the shape; the insert-only check (below) proves that only the recorded spans changed;
- `images` has the same length, and each element keeps its keys and its `image` in its place; each `caption` and `alt` is unchanged or the marker whole;
- every other column is unchanged.

Anything else raises, as 06003's trigger does. SQLite compares `images` element by element through `json_each` on both values, and PostgreSQL through `jsonb_array_elements` with ordinality (inferred, not run). `TestTriggersAcceptOnlyMarker` gains the refused cases: an element's `image` swapped for another attachment, an element dropped or added, two elements reordered, a key added, and a caption set to anything but the marker. It accepts a caption or an alt set to the marker. A file's redaction changes nothing in `images`, since the reference stays and the picture shows "Redacted" in place (section 4).

None writes an event or rewrites a row (I1); 08100 inserts rows only into a table it creates. Each workspace gets rulesets 1 and 2, version 2 adding `known-key-prefix`.

**The release guard** *(amended on 2026-10-26)*. Today it pins 00001 to 07500 with `lastReleased` 7500. 2c's confirmation pins 08000 to 08007 and sets 8007 (2c plan, section 3). Slice 4's contract may start before that confirmation (section 13), so it takes the guard as it finds it on 2c's tree and changes no pin: *(revised for S4R-20)* the contract adds 08100 to 08104 unpinned. Once slice 4 merges 2c's confirmed commit, 00001 to 08007 are pinned with `lastReleased` 8007, and slice 4 changes none of them (R55). Its own confirmation pins 08100 to 08104 and sets `lastReleased` to 8104. If 2c's own re-plan adds a migration above 08007, for `looks` say, these figures follow 2c's last. Each later step numbers above whatever landed before it (R143). The proposals step's 08100 to 08103 and the find step's 08200 onward, as their plans and 2c's ruling 16 give them, are superseded, and each renumbers at its contract. Later slice 4 migrations go above 08104, through B1.

### Where the files live (added 2026-10-26)

- **The disk store**, the default, keeps files in `blobs/` inside the server's data directory (`--data`): `blobs/pending/` while an upload is checked, then `blobs/<ws>/<sha256>` and the thumbnails beside them. It is the same directory on SQLite and on PostgreSQL.
- **The owner's Baton uses the disk store.** It runs on SQLite in its data directory, so its files sit beside the database. The whole-directory backup the owner's upgrades already take carries them together, and a restore puts both back.
- **S3-compatible storage** is opt-in per instance, through G9's `storage` (`kind: s3`, `endpoint`, `bucket`, `region`, `path_style`, and the names of the environment variables holding the keys). Its endpoint joins the outbound allow-list (G9, section 4). One store serves the whole instance (ruling 13).
- **Moving between stores** is slice 5's export and restore (G8, G9): export, set the new `storage`, restore. Until slice 5 there is no move, so a person chooses the store before the first upload. The README says that now (R114).

**Checks:**
- New rows replay their events.
- Redacted events must be named (R18, already enforced).
- An insert-only row (entry, answer, decision entry, template version) equals its event, or that text with the recorded spans replaced by the marker.
- `blob_present`: live objects exist, and redacted ones are gone; *(added for S4R-07)* so are withdrawn ones whose hash no live attachment shares, once their job has run.
- *(Added 2026-10-26; revised for S4R-05.)* `attachment_ref` equals a rescan, with the same parser (ruling 34), of every stored reference in text written by an event above its workspace's `attachment_ref_start`. Text written at or below it is not rescanned: an `attachment:at_…` there was never resolved, holds no row, and renders as written, since the web renders only what `refs` lists. Every decision picture names an attachment of the workspace on a ticket the decision blocks or is about.
- *(Added 2026-10-26.)* The insert-only check on `decision_answer` reads an `images` absent from a `decision.answered` payload as `[]`, so every answer written before 08103 still equals its event. This is the same baseline rule 2c set for 08006's rows.
- *(Added for S4R-08.)* Each workspace's `stored_bytes` equals the sum of its live blobs' sizes, each hash once.

## 4. Guards and authority

*Amended on 2026-10-26: the rows for pictures and references; the observer hook in place of the mirror; the outbound client built here; the fail-closed list.*

**Upload path.** *(Revised for S4R-08.)* Before anything is staged, the quota and the free-space floor are checked (ruling 35). An upload that would take the workspace's `stored_bytes` past `attachments.quota_bytes` gets `507 quota_exceeded`; on the disk store, one that would leave the volume under `storage.min_free_bytes` gets `507 storage_full`, counting the file at C1's 25 MB cap. Both are checked again under the lock at insert. The file then streams to `pending/` under that cap and is hashed. A redacted hash is refused, and the type is sniffed from the bytes. *(Revised for S4R-04.)* At most four uploads are checked at once across the instance; a fifth waits up to 10 s, then gets `503 busy`. *(Added for RR1-G1, R165.)* One actor sends at most two uploads at once; a third waits 10 s, then gets `429 rate_limited`, and the web sends two per page. Decoding and the lint run outside the lock (D5):

- text in UTF-8, UTF-16 or a declared charset, with line numbers. *(Revised for S4R-23.)* A line is read up to 64 KB. A longer one, such as minified JSON, is linted in 64 KB windows that overlap by 1 KB, each match given with its line and column; only a match longer than 1 KB across a window's edge can be missed, and none of Baton's rules matches that much;
- gzip and zip: up to 1,000 members, 100 MB expanded, ratio 100, no nesting, names and contents linted. *(Revised for S4R-23.)* A text member is linted as text. An image member (sniffed as PNG, JPEG, GIF or WebP) has its metadata read as a picture's is, below, ruling 33 included, and its pixels are not linted. Any other member is refused as an unlinted binary (415 naming the member) unless `unlinted_binaries` is on. The gallery's archive tile says what was linted inside it;
- PNG, JPEG, GIF, WebP: the header first, then the metadata, nothing stripped (D5). *(Revised for S4R-04.)* The limits are 50 megapixels a frame, 100 frames, and 100 megapixels summed over the frames' declared areas, each refused with 413 naming the limit. Every metadata container of each format is read and linted:
  - PNG: `tEXt`, `zTXt`, `iTXt` (compressed or not, XMP included), `eXIf`, and `iCCP`'s profile name;
  - JPEG: APP1 (EXIF, XMP and extended XMP), APP2 (the ICC profile's description, and MPF), APP13 (Photoshop resources and IPTC) and `COM`;
  - GIF: comment, plain-text and application extensions, XMP included;
  - WebP: `EXIF`, `XMP ` and `ICCP`;
  - in EXIF, the text fields of every IFD and `UserComment`;
  - a `MakerNote`, and any other chunk, segment or extension, as bytes, whose runs of 8 or more printable characters are linted, as `strings` would show them. A macOS screenshot's `iDOT` chunk passes this way.

  Each compressed container inflates through a cap of 1 MB expanded and ratio 100, and all of a file's metadata through 4 MB together; past either, 413 naming `metadata`. *(Added for S4R-03; ruling 33.)* A location (EXIF's GPS IFD, or XMP's `exif:GPS…` properties) or an embedded image (EXIF's IFD1 thumbnail, MPF's further images, XMP's thumbnails, or a JPEG start-of-image marker inside a `MakerNote` or an unknown segment) refuses the upload. The refusal is `422 redaction_lint` with the rule `image-location` or `image-embedded`, the field, and the fix "remove the location and metadata, then upload again". An embedded image can show what a crop removed, and nothing is stripped, so it is refused rather than kept;
- anything else, SVG, HTML and PDF included: 415, unless `unlinted_binaries` is on.

Checking one upload holds at most about 5 MB beyond its stream: the 4 MB of expanded metadata, a 64 KB window and a zip's directory of 1,000 names (inferred, not run).

The blob is promoted to `<ws>/<sha256>` (ruling 4); the command re-checks hash and ruleset under the lock and inserts. Identical bytes reuse the blob (`deduplicated: true`).

**Thumbnails** *(added for S4R-04 and S4R-25; ruling 14)*. A pool makes them, as bookkeeping jobs, at most four at a time and all within one budget of 256 MB. What a preview takes is counted from the picture's headers before anything is decoded, for each kind the decoders read: its planes and coefficients, any conversion, the scale and the thumbnails. It waits, in the order asked, until that much is free; one that takes more than the whole budget has no preview. Its memory is free only when its decode returns and the collector has taken it back; `/readyz` reports a decode that runs past 5 minutes. A decode past 20 s is stopped at its next read and tried again, ten times at most. A try is on record before it begins: a picture the server ends in drawing is drawn once more, alone, and has no preview if the server ends again. A decode starts only on a first frame of at most 50 megapixels and reads only that frame. Within the budget are a JPEG of 50 megapixels that is not progressive and a PNG of 50 that is not interlaced; a progressive JPEG fits to about 33 megapixels (16 with its colours at full size), an RGB JPEG to about 35 to 45, a CMYK one or an interlaced PNG to about 31, and a lossless WebP to about 14 (10 for a lossy one whose transparency is lossless), as its code groups are counted at their most. Each picture gets two thumbnails, 400 and 800 pixels on the long side, with EXIF's orientation applied.

**Serving.** Bytes stream through Baton, never a redirect, with `nosniff`, `Content-Security-Policy: sandbox; default-src 'none'; frame-ancestors 'none'` and `Cross-Origin-Resource-Policy: same-origin`. Raster images are inline. Everything else downloads: text as `text/plain`, binaries as `application/octet-stream`. *(Revised for S4R-22.)*
- `Content-Disposition` is built with `mime.FormatMediaType`, which writes a non-ASCII filename as RFC 6266's `filename*` (UTF-8, percent-encoded); it is never joined as a string.
- `frame-ancestors 'none'` keeps a content address out of another site's frame.
- Content and thumbnails are sent with `Cache-Control: private, no-cache` and an `ETag` of the blob's SHA-256, plus the thumbnail's size. A browser revalidates on each use, and a file redacted or withdrawn since answers 410. Decide's Next flow on a phone then revalidates a strip rather than downloading it again. A browser that showed a file keeps it in its own cache, as any reader keeps what they saw (section 9).

The pages' own policy already allows `img-src 'self' data: blob:` and nothing else (`internal/httpapi/headers.go`).

| Rule | Test · guard |
|---|---|
| Nothing reaches a row or final key before the lint passes; `pending/` is cleaned | `TestAttachmentLintStoresNothing` · `attach_lint_first`, `pending_cleaned` |
| Served, never executed (HTML text, a GIF-script polyglot) | `TestContentNeverExecutes` · `content_sandbox`, `type_sniffed` |
| Text re-lints under the lock when `lint_version` moved; an attachment gets `lint_rules_changed` | `TestRelintUnderLock` · `relint_under_lock`, `attach_rules_moved` |
| A confidential pattern never reaches a token; no allow entry covers `token-baton` | `TestConfidentialNeverToTokens` · `lint_confidential`, `allow_not_token` |
| Blobs are per workspace (I18) | `TestBlobPerWorkspace` · `blob_workspace` |
| Redaction is floor and admin; triggers take one marker, nothing else | `TestRedactionFloor` · `redaction_floor`; `TestTriggersAcceptOnlyMarker` · `redaction_trigger` |
| Template edits are floor; `writable_by: human` fields refuse tokens (E4) | `TestTemplateFloor` · `template_floor` |
| New floor and proposable operations are derived from the spec table (R57) | `TestFloorSetOnlyGrows` · `floor_pinned`; `proposable_set` |
| *(Added 2026-10-26.)* Every `attachment:` reference resolves in its command, to an attachment of the workspace, and is recorded | `TestAttachmentRefs` · `attachment_ref` |
| *(Added 2026-10-26.)* A decision's pictures are image attachments on a ticket it blocks or is about; an amend that would leave one elsewhere is refused | `TestDecisionPictureRefs` · `decision_picture_ref`, `decision_picture_ticket`, `decision_picture_amend` |
| *(Added 2026-10-26.)* A picture never answers: the viewer and Compare hold no option, Choose or Send, and a picture's click opens only the viewer | `e2e/110-decision-pictures` · `ui_picture_never_answers` |
| *(Added 2026-10-26.)* Outbound calls follow G10's policy (below) | `TestOutboundPolicy` · `outbound_allowlist`, `outbound_resolve_once`, `outbound_no_redirect`, `outbound_outside_tx`, *(added for S4R-12)* `outbound_private_range` |
| *(Added for S4R-03 and S4R-04.)* Every metadata container is read under its caps; a location or an embedded image refuses the upload; the frames' summed area is capped | `TestImageMetadata` · `image_containers`, `image_meta_caps`, `image_location`, `image_embedded`, `image_frame_area` |
| *(Added for S4R-04.)* The previews that run take at most 256 MB together, in the order asked, and a decode gives its share back only on return | `TestThumbPool` · `thumb_pool`, `thumb_in_turn`, `thumb_slot_on_return`; `TestPreviewsShareTheBudget` · `thumb_collected`; `TestDecodeWithinBudget` · `thumb_decode_bytes`; `TestPreviewTheServerEndsIn` · `thumb_draw_ends` |
| *(Added for S4R-05.)* Only an image node whose destination is `attachment:at_…` is a reference, as markdown-it reads it | `TestAttachmentRefParity` · `ref_parser`, `ref_parity` |
| *(Added for S4R-06.)* The sweep deletes only objects no row needs, never an attachment nothing cites | `TestSweepKeepsUncited` · `sweep_rows_only` |
| *(Added for S4R-07.)* Only the uploader withdraws, within 24 hours, an attachment nothing cites; a shared hash keeps its bytes | `TestAttachmentWithdraw` · `withdraw_uploader`, `withdraw_uncited`, `withdraw_window`, `withdraw_shared_hash` |
| *(Added for S4R-08.)* The workspace quota and the free-space floor refuse an upload before it is staged, and again under the lock | `TestUploadQuota` · `upload_quota`; `TestStorageFloor` · `storage_floor` |
| *(Added for S4R-09.)* `attach` is a scope of its own that `write` does not imply; a grant, a provisioned connection and a person's token carry it only when named | `TestAttachScope` · `attach_scope` |
| *(Added for S4R-22.)* A served file cannot be framed, and its filename is encoded, never joined | `TestContentNeverExecutes` · `content_no_frame`, `content_disposition` |

**Redaction (D6).** Each package registers its stored text columns, JSON paths and copies in `textstore`, which `lint.scan` shares. *(Added 2026-10-26.)* That includes 2c's tables: `item` (`text`, `done_when`, `drop_reason`, `evidence`), `link` (`url`) and `wait` (`reason`, `cancel_reason`, `condition`); and the pictures' `caption` and `alt` in options, looks and answers. A schema-driven test fails on any text column neither registered nor exempt, as `TestUnclassifiedStrings` does for inputs. One command does all of this:

- puts the marker ("redacted by lead, 12 Oct: token in screenshot") in place of the field or its span;
- does the same in every byte-identical `decision` entry copied from an answer, so I13's check holds;
- replaces each event payload carrying the text with the marker, keeping every hash;
- empties stored idempotency responses (ruling 9);
- for a file *(revised for S4R-16; ruling 10)*, covers every attachment sharing the hash:
  - its bytes and thumbnails are deleted after commit by a retried job;
  - its `filename` and `meta` become the marker, in the row and in every event that carries them (`attachment.uploaded`);
  - its hash and size stay, so the chain verifies; `GET` answers 410, and a re-upload of the hash gets `content_redacted`;
  - text that cites it is left as written: a note keeps its `![…](attachment:at_…)` and shows "Redacted", with who and when, in the picture's place, and so does each decision picture on it. A caption or alt is redacted only as text, as a target of its own;
- calls each registered observer, in the same command (below);
- records `redaction.applied` with `{"events":[{"seq":N,"payload_hash":H}]}` and what the observers report.

**Observers, and the GitHub mirror** *(moved on 2026-10-26)*. Slice 4 builds the hook, `redact.Observe`. Each observer is called in the redaction's command with the targets and the tickets whose text changed, and adds to the plan and the record what it reports. Slice 4 registers none, and a test registers one to prove the hook. **Re-publishing the GitHub mirror after a redaction moves into the GitHub step's plan,** as an observer it adds there. That step then also carries:
- "[redacted]" on the issue, with no name or reason;
- the admin's *Check* row per issue, since GitHub's edit history keeps the old text;
- `TestMirrorRedactionHook`;
- its fail-closed check: with the mirror on, `app.New` refuses to start without the observer.

Its plan's scope row and its ruling 15 say slice 4 does this; they are that step's to amend at its re-plan.

**The outbound client** *(added 2026-10-26)*. The S3 store is slice 4's only outbound path, and G10's client does not exist yet. So B3 builds the part S3 needs, in `internal/outbound`:
- destinations only from a host allow-list, which the configured S3 endpoint joins (G9);
- *(revised for S4R-12)* in this order: the host allow-list admits a name, and the address it resolves to is still refused if it is loopback, link-local, private (RFC 1918 or IPv6 unique-local) or the host's own, unless it falls in a range of `outbound.allow_ranges`, which only an operator sets (G10). A configured endpoint is not exempt. An S3-compatible store on the local network needs its range listed; the demo's and the tests' loopback fake S3 list `127.0.0.0/8` explicitly; and `TestOutboundPolicy` shows an allow-listed name that resolves to a private address refused until its range is listed;
- each name resolved once, and the connection made to the address checked;
- no redirect to another host;
- cloud metadata-service credentials off;
- refused inside a command (`core.InCommand`, new in B1's contract);
- status codes only in logs.

The GitHub step builds its queue, back-off, pause, rate limits and call log on top, and reuses this part's tests.

**Fail closed (R33).** `app.New` refuses to start without a redactor per registered column, the blob store, or the attachment-reference resolver (`redactor_required`). S3 uses the outbound client above, never inside a command. **G6:** the runtime role has `SELECT` and `INSERT` on `event`, redacting only through the function; a grant script ships, and start-up warns if that role owns `event`.

## 5. Budgets

*Amended on 2026-10-26: the decision card with pictures, the whole decision, and the never-cut figure after 2c.*

Golden tests (`attach_fit`, `lint_fit`, `template_fit`, `redact_fit` and, added on 2026-10-26, `decision_pictures_fit`, `card_pictures_fit` and, *added for S4R-11*, `core_tools_fit`) run at the write limits (R14), in Latin, a three-byte script, quote-heavy text and a six-byte escape.

| Response | Budget |
|---|---|
| Acknowledgements | 200 bytes: id, hash prefix, size, `deduplicated`, thumbnail state; *(added for S4R-07)* a withdrawal's id and state. A decision write stays within 2b's 512 bytes; with pictures it gives their count, never their references |
| `attachment.get`; `template.get` | 2 KB, with `max_chars` up to 64 KB; 16 KB (`TemplateGetMax`), whole and never cut *(amended for R157)*. A version has at most 12 fields and 8 sections; an enum's values 16 (40 characters each), a table's columns 20, a field's doc 120 characters, a checklist's items 10 (text 120, done when 160), a heading 80 and a hint 240; and its fields and sections take at most 14 KB (`TemplateBodyMax`, 14,336 bytes) as `template.get` sends them, each doc, item text, done when, heading and hint counted at 122 bytes at least, a marker's room, refused past it with `422 template_invalid` naming the limit (`template_size`). The other members take at most 1,355 bytes. `template_fit` (`TestGoldenSizesTemplate`): at every value's limit a version takes 16,984 (Latin) to 81,464 (six-byte escape) bytes counted and is refused; cut to the limit, `template.get` takes at most 14,997 bytes, and at most 14,978 once every doc, item, heading and hint is the longest marker |
| Rows (attachments, rules, scan hits, templates) | 360 bytes; pages of 20 or 8 KB; filenames cut first |
| `redaction.plan`; its apply | 8 KB; 1 KB. 20 places and 5 observer lines, then counts |
| Lint refusals, `lint.check` | 1.5 KB: 20 matches with lines, counts per rule, "run `baton lint file FILE`" |
| *(Added 2026-10-26.)* `decision.get?view=card` with pictures | 8 KB (`DecisionCardMax`), unchanged. Each option's first five pictures as image, caption, state and size, about 120 bytes each in Latin, then a count; no alt text. At the write limits (six options with five pictures each and 24-character captions in a six-byte escape) the pictures alone could pass 6 KB (inferred). So the card's overflow rule cuts pictures before text: captions first, then each option down to its first picture and the count. The question, the options' text and what Send needs are never cut for a picture. `card_pictures_fit` gives the figure at the contract (R84d) |
| *(Added 2026-10-26.)* `decision.get` | No fixed budget, as now. *(Revised for S4R-19.)* Pictures add at most 60 entries as raised (options, looks and the context), and 4 for each answer shown, with caption, alt text, state, size and who; `decision_pictures_fit` records the figure at those limits |
| *(Added for S4R-11.)* **O1's core `tools/list`** (R84d) | **14,336 bytes, unchanged.** Slice 4 widens four core tools: `decision_raise` (options' `images`, looks' `image`, `template`), `decision_answer` (`images`), `entry_append` (`template`) and, through `EvidenceRef`'s `attachment`, each of them that takes evidence. Written as other properties are, with their limits, patterns and one-sentence docs, these add about 1.5 to 2 KB (inferred from the spike's sizes for like properties, not run). The spike measured core at 13,974 bytes before 2c widened it, so core will be over. The path, in order: (1) the picture's shape (`image`, `caption`, `alt`) is one Go type, with one-line docs, used by options, looks and answers alike; (2) if core is still over, X-18's trim order from its first step, as slice 5's plan gives it: core leaves C1's limits to the server, which enforces them on write anyway, then one-line descriptions, then the largest tool moves to a group. B3 measures at the contract, with the method 2c's results record, and at the end (`core_tools_fit`); the results record which step brought it under. The cap never rises without an owner-sync row |
| **Never-cut set** | **The figure 2c records (R61; 2c's ruling 24), unchanged** *(amended on 2026-10-26)*. Attachments sit in `view=current`'s cut evidence block, which 2d's snapshot reads when it lands. Decision pictures are in no never-cut part. A marker (at most 120 bytes) never grows a response (`TestGoldenSizes4`) |

## 6. UI

*Amended on 2026-10-26: re-anchored on the blend and the kit as the look step built them; a design round first; pictures on decisions; the viewer shared by attachments and decisions; `Reorder` and `Diff` built here.*

**The look.** Slice 4's pages are built in the blend's look, with the kit as the look step built it (R122, R125, R136 to R142):
- Slate by default and Graphite by choice, each in light and dark;
- Nunito Sans and JetBrains Mono, and the kit's tokens;
- 44-pixel targets on a phone or touch, and 32-pixel mouse targets (R129);
- focus returned after dialogs, and axe on every view.

Calm is no longer the look. A mock-up is a layout spec (R121a): builders and reviewers set each page beside its mock-up and compare them.

**The design round, first** (R143). The blend draws slice 4's decision pictures (`decision-visuals.html`, `decision-visuals-phone.html`; R133) and nothing else of the slice. A design round on its own branch draws the rest in `docs/design/blend/`, changing shared files only to link them. One critic reads it, and the coordinator accepts it before the contract. *(Revised for S4R-01, S4R-15 and S4R-26.)* The round drew, and `attach.md` says what each view shows:
- `attach.html`, one responsive page for a ticket's attachments at 1280 × 800 and 390 × 844: the composer pasting with its `UploadChip`, upload by upload, refusals included; a picture inline in a note and the description's one-line chip (C4); the gallery under the activity stream, with Withdraw; the viewer and Compare; an attachment as evidence;
- `decision-pictures.html` and `decision-pictures-phone.html`: a decision with pictures inside each option's card, a picture open, a question with an image answered with pictures, the answered card, the raise form and Decide's rows;
- `lint.html`: the workspace's rules, the allow-list, *Try a text*, *Scan* over text and attachments with its hits, and *Redact…*'s dialog in each state;
- `templates.md`: the templates pages written as layouts in the manner of `look-step-layouts.md`, rather than drawn: the list, a template, the editor with `Reorder`, versions with `Diff`, the template and allow-list proposals on the follow-up's card, and the picker in *New ticket* and the composer. The screenshot pass sets each built view beside its paragraph there.

Their styles are in `slice-4.css`, which only those pages load, after `blend.css`, so the shared `blend.css` stays as it was (R143). The four pages join the README, `index.html` and the Mock-up control's page list in `switcher.js`, and change nothing else that is shared. Where the round draws or writes nothing, the kit's patterns govern.

**What the round settled** *(added for S4R-14, S4R-17 and S4R-24)*:
- **Where a decision's context goes.** A decision with no looks whose context holds a picture shows its context above the options, where Look first would be (R133). Every other context keeps its place under the facts, as `decision.html` draws it, a context with a picture on a decision with looks included, since its looks already come first. The context stays open either way (R99).
- **Look first is 2c's tile,** its kind, label and host, with the look's picture where 2c's tile has the kind's icon (ruling 38).
- **The raise form is 2c's,** with *Blocks* and *About tickets* side by side, and slice 4 adds only the pictures' parts.
- **On a phone, the viewer and Compare fill the screen,** with *Back* to where they opened as their one close, on a ticket as on a decision. The composer's toolbar keeps one row, its rarer buttons under *More formatting*.

**New kit parts** (R52, props documented): `Thumbnail`, `PictureStrip`, `ImageViewer`, `ImageCompare` and `UploadChip`. Also `Reorder` and `Diff`, to 2d's plan's spec (its section 6: *Move up* and *Move down*, Alt+↑ and Alt+↓, announced through `aria-live`; changes marked + and − with words). They are built here first, and 2d uses them.

- **Paste.** `MarkdownEditor` gains an optional `uploader` (`{ticket, entry?}`). A pasted or dropped image, or the toolbar's *Image* button (the photo picker on a phone), uploads under an `UploadChip` with progress and *Cancel*. Only on success does `insertText` add `![Screenshot 10:41](attachment:at_7K2F)` at the caret, so undo works and no typed character changes. A lint refusal shows its rule and fix and inserts nothing. Without `uploader` (the new-ticket form), a paste says "Create the ticket, then paste images". A decision's context in the raise form takes an `uploader` for the ticket the form names in *Blocks* or *About*.
  - *(Added for S4R-03; ruling 33.)* A JPEG, PNG or WebP picked or dropped is drawn again in the browser before it uploads, with its orientation applied, and sent in its own type, which leaves its location, camera details and any embedded image behind. A phone's photo then never meets the server's `image-location` or `image-embedded` refusal. A pasted image is already the browser's own PNG, and a GIF goes as it is.
- **Withdrawing** *(added for S4R-07; ruling 32)*. The web calls `attachment.withdraw` for what it uploaded and nothing cites: on *Cancel* and *Remove*, for a file the posted note no longer cites, when a draft is discarded, and when the answer or raise form is left without sending. If the browser never gets to (it closes, or the network drops), the file stays on the ticket as an attachment nothing cites, shown with *Withdraw* in the gallery to its uploader for 24 hours; after that only an admin's redaction removes it. The server never withdraws on its own.
- **Inline (R38).** `attachment:` images render as `<img>` from `…/thumbnail`, opening the viewer, and only for an attachment the read's `refs` lists (ruling 34). An `attachment:` image that `refs` does not list shows as typed and loads nothing; every other image stays the "image: alt (host)" link. This deliberately changes 2a's tested `ui_md_image_link`, re-proven through the real page and its policy. *(Amended on 2026-10-26.)* On the ticket's one-screen summary (C4), an image is a one-line thumbnail chip in the line the link took, so C4's heights hold against R136's 800 pixels, and it is full size only behind "more". In a decision's context it is the same chip, opening the viewer. e2e/25, e2e/36 and e2e/33 re-run with an image in their fixtures. *(Revised for S4R-25.)* A picture in text takes `srcset` with the 400- and 800-pixel thumbnails, so it is sharp on a 2× or 3× screen.
- **Gallery**, below the activity stream so S8 holds: thumbnail or file row, size, "linted" or "not linted" (an archive's tile says what was linted inside it), metadata chips, who, when, "used in note #12" or "Not used yet"; *Withdraw* on the viewer's own upload nothing cites, for 24 hours; filters; lazy loading; two columns on a phone.
- **The viewer** *(amended on 2026-10-26)*, one for every picture, as `decision-visuals.md` item 5 specifies:
  - each picture at its own shape, fitted to the stage, with its caption whole and its set's strip under it;
  - ← and → (Previous and Next on a phone) step through the set, and on a decision through all its pictures in the card's order;
  - one close, Esc, and the focus back on the thumbnail of the picture showing;
  - who attached it and when, *Actual size*, and a light, dark or checkered background.
- **Compare:**
  - side by side, slider (`role="slider"`, arrow keys) or overlay, on a light, dark or checkered background (C5); stacked or slider on a phone;
  - on a ticket, any two images (AD-10);
  - on a decision, two options (R133), each side stepping through its own pictures, with *Step together* and each side's "Show option" menu.
- **Pictures on a decision card** *(added on 2026-10-26; R127, R132, R133)*, as `decision-visuals*.html` draw them, on the decision's page, Decide's card and Needs me's:
  - **Look first:** each of 2c's looks gains its thumbnail, 96 × 60 on a desktop, in place of its kind's icon on 2c's tile. The thumbnail opens the viewer and the label the live page. On a phone the row opens the picture, and ↗ beside it the live page.
  - **Inside each option's card:**
    - The pictures sit under the option's text, past a hairline, on the page's background: one as a thumbnail, several as a strip of up to five, and past five, four and "+N".
    - They are 128 × 80 on a desktop until the owner rules (ruling 20), and 112 × 70 on a phone, where the strip scrolls sideways inside the card.
    - Captions wrap to a second line rather than being cut. Every thumbnail is the same size, and an option with no pictures has no line.
  - **Only the text chooses:** above the line, the option's text is the label that chooses. Under it, each picture is a button that opens the viewer, and a strip is one Tab stop with a roving tabindex. The viewer and Compare have no option, Choose or Send, and Send stays the one primary action (R53, R64, R92).
  - **On a phone,** Look first comes before the options (R133).
  - **A picture that cannot show** keeps its place: "On its way", "Redacted" with who and when, or "No preview".
  - **Decide's rows** say a card has pictures ("2 mock-ups · 6 pictures").
  - **The raise form** gives each option *Add pictures*, uploading to the ticket named in *Blocks* or *About tickets*. *(Revised for S4R-17.)* A picture whose ticket leaves both before *Ask* says so in place ("On PA-21, which this decision no longer names"), and *Ask* refuses as the server would until the ticket is named again or the picture is removed. Removing a picture, or *Cancel*, withdraws what the form uploaded. **The answer form** gives *Add picture* under the comment, and pasting an image into the comment uploads it there (ruling 22); *Remove* withdraws a picture, since nothing cites it before *Send*.
- **Lint** (`/w/:ws/admin/lint`): defaults read-only, `image-location` and `image-embedded` among them; workspace rules with *Confidential*; allow-list entries; *Try a text*; *Scan* over text and, *revised for S4R-13*, attachments (ruling 37), each hit offering *Redact…*: a file's hit names the file and its line, an archive member and its line, or a picture's metadata field.
- **Redact…** (admins): a `Dialog` shows the plan ("1 entry, 3 events, 2 decision entries, 1 picture on PA-D7") and other occurrences to add; it needs a reason, and confirming means typing `redact`. *(Revised for S4R-16.)* For a file it says what section 4 does: its bytes and thumbnail go, its name and metadata read as the marker, and the notes and decision pictures showing it keep their text and show "Redacted" in its place.
- **Templates** (`/w/:ws/templates`), as `templates.md` writes them: a fields table, a `checklist` field's items with `done_when`, sections with the kit's `Reorder`, a create-form preview, versions in the kit's `Diff`, proposals on the follow-up's card (R64); a template picker in *New ticket* and the entry composer.
- **Storage on Server admin** *(added for S4R-08; ruling 35)*, written in `attach.md`: on `/admin`, a "Storage" line under the title row names the store and, for the disk store, its free space against `storage.min_free_bytes`; the Workspaces table gains "Stored", each workspace's `stored_bytes` against its quota, in the warning tone past 80 percent. A workspace's admins see their own figure on its Config page.

**Acceptance includes the screenshot pass** *(amended on 2026-10-26)*: each view full, empty, refused, uploading, redacted and proposed, at 1280×800 and 390×844 in Chromium and 1280×800 in WebKit. Each is taken in the four looks (Slate and Graphite, light and dark) and set beside its mock-up. Then the critic loop on the owner's six lenses (ease of use, coherency, polish, workflows, phone, accessibility), at most 3 rounds. The workflows critic walks:
- paste a screenshot;
- compare on a phone;
- attach a log from the CLI and find it;
- hit the lint and fix it;
- add a rule, scan and redact;
- propose, approve and use a template;
- raise a decision with pictures from the CLI, then answer it on a phone.

## 7. Tests

*Amended on 2026-10-26: the pictures' facts; the mirror's test moved to the GitHub step; the upgrade from 2c's world; the outbound, observer and F7 tests; Playwright numbers for the pictures.*

Every database test runs on both engines, and on both stores where blobs are involved; each fails with its guard off (`guardcases.txt`).

| Acceptance fact | Test · guard |
|---|---|
| **S7, every text field:** a generated test sends a home-directory path (D1's `home-path`) and a root path (`abs-path`) into every text field of every operation, 2c's included, nested JSON and multipart metadata included. Each gets 422 naming field, rule and fix; event head, rows, idempotency records, `pending/` and the store are unchanged. *(Amended for R157.)* A multipart file part's filename sent as a path is dropped, not stored: the upload keeps its base name alone (`receipt.txt`), so the directory part reaches no row, event or lint | `TestEveryTextFieldRefusesAbsolutePath` · `lint_hook`, `attach_lint_first` |
| **S7, attachments:** a text log (line 3), gzip, zip, UTF-16LE and declared-Latin-1 logs each get 422 with line and rule; PNG text chunks, EXIF and XMP get the metadata fix; nothing is stored. *(Added for S4R-03, S4R-04 and S4R-23.)* Also refused, each with its field: a JPEG carrying a GPS IFD (`image-location`); a JPEG with an EXIF thumbnail, and one with an MPF second image (`image-embedded`); a home path in a JPEG `COM` segment, an IPTC caption, a GIF comment, a WebP `XMP ` chunk and a compressed `iTXt`; a home path on a 200 KB line of minified JSON, given its line and column; a zip holding a PNG with a home path in its `tEXt` | `TestS7AttachmentsRefused` · `decode_utf16`, `decode_charset`, `archive_members`, `image_metadata`, `image_location`, `image_embedded`, `long_line_windows` |
| *(Added for S4R-04.)* **Bombs and bounds:** a PNG whose `zTXt` inflates past 1 MB, and one whose chunks together pass 4 MB, each 413 naming `metadata` without inflating past the cap; a GIF of 100 frames whose areas sum past 100 megapixels, 413 naming the frames' area; a 51-megapixel frame, 413; a third decode waits while two hold their slots past the 20 s time-out | `TestImageBounds` · `image_bounds`, `image_meta_caps`, `image_frame_area`; `TestThumbPool` · `thumb_pool`, `thumb_slot_on_return` |
| *(Added for S4R-06 and S4R-07.)* **What stays and what goes:** an attachment from `baton attach` that nothing cites survives a sweep run 25 hours later, while a `pending/` file and an object with no `blob` row are gone. Its uploader withdraws another uncited attachment within the hour: 410, its bytes gone after the job, `attachment.withdrawn` recorded, and the same bytes upload again. A cited attachment gets `attachment_in_use`, another actor's 403, and one 25 hours old `withdraw_window_closed`. A withdrawn hash another live attachment shares keeps its bytes | `TestSweepKeepsUncited` · `sweep_rows_only`; `TestAttachmentWithdraw` · `withdraw_uploader`, `withdraw_uncited`, `withdraw_window`, `withdraw_shared_hash` |
| *(Added for S4R-08.)* **The quota and the floor:** with `quota_bytes` at 1 MB, a second 600 KB upload gets `507 quota_exceeded`, and after a withdrawal it fits; with `min_free_bytes` set above the volume's free space, an upload gets `507 storage_full` before anything is staged; the System page shows both figures | `TestUploadQuota` · `upload_quota`; `TestStorageFloor` · `storage_floor` |
| *(Added for S4R-13.)* **Scan reads files:** a confidential rule added after a 25 MB `build.log`, a zip member and a PNG `tEXt` were stored; `lint.scan?scope=attachments` names each by attachment, line, member or metadata field, never the text, across calls continued with `after` | `TestScanAttachments` · `scan_attachments` |
| **A pasted screenshot shows inline, from Baton's origin only:** Playwright pastes a PNG; the stored text is the typed bytes plus the reference; the image loads from `…/thumbnail`; no other origin is contacted; an external image stays a link | `e2e/76-attach-paste` · `ui_paste_insert_only`, `ui_md_attachment_only` |
| **Redact a pasted screenshot** (D6): 410; `content_redacted`; blob and thumbnails gone from disk and S3; *(added for S4R-16)* its filename and metadata the marker in the row and in `attachment.uploaded`'s payload, its hash and size kept; the note citing it unchanged byte for byte, its read listing the reference as `redacted`; `audit verify` passes | `TestRedactScreenshot` · `redact_blob`, `blob_delete_job`, `redact_file_name` |
| **Redact a decision answer** (D6): a word from the comment is in no column of any table (full dump, both engines), registry read, feed page or idempotency response; the decision stays in force, its entries byte-identical to the answer | `TestRedactAnswerEverywhere` · `redact_answer`, `redact_copies`, `idem_emptied` |
| *(Added 2026-10-26.)* **Pictures inside each option's card** (R133): `impl-1` attaches six screenshots to PA-7 and raises a decision about PA-7 with two pictures per option and one on its look. Lead's card shows each option's strip in order; the viewer steps through every picture in the card's order; Compare sets two options side by side; no picture, viewer or Compare action records an answer, and Send is the one primary | `TestDecisionPictures` · `decision_picture_ref`; `e2e/110-decision-pictures`, `e2e/111-decision-pictures-phone` · `ui_picture_never_answers`, `ui_strip_one_stop` |
| *(Added 2026-10-26.)* **A picture from elsewhere is refused:** one on a ticket the decision neither blocks nor is about, a PDF, or a redacted picture, each `invalid_reference` naming its field; an amend dropping a picture's ticket is refused; a picture redacted after the raise shows "Redacted" in place and the card keeps its layout | `TestDecisionPictureRefusals` · `decision_picture_ticket`, `decision_picture_amend`; `e2e/112-decision-viewer` |
| **Template proposal:** `coord-1` proposes bug report version 2 (`environment` required) and is refused `template.edit`; lead approves the identical body; creates missing `environment` or a required section are refused | `TestTemplateProposal` · `proposal_mismatch`, `template_required` |
| *(Added 2026-10-26.)* **Done criteria from a template** (F7): a ticket created from bug report gets its two items with `done_when`; an agent's "investigate the flake" with no `done_when` is added with the `item_vague` hint | `TestTemplateSeedsItems` · `template_items`; `TestVagueItemHint` · `item_vague` |

*Moved on 2026-10-26:* "the mirror re-publishes" (`TestMirrorRedactionHook` · `mirror_redaction`) is the GitHub step's (section 4).

**Behaviours** (test · guard):
- storage: `TestBlobStoreConformance` on disk, an in-process fake S3, and a real server when `BATON_TEST_S3_ENDPOINT` is set · `store_promote`, `store_delete`; `TestS3ThroughOutbound` · `s3_outbound`; `TestStoreDown` (`/readyz` 503, `storage_unavailable`) · `store_ready`;
- uploads: `TestDedup` · `blob_dedup`; `TestUnlintedOff` · `unlinted_default_off`; *(added for S4R-25 and S4R-03)* `TestThumbSizes` (400 and 800 pixels, EXIF orientation applied) · `thumb_sizes`; *(added for S4R-22)* `TestContentNeverExecutes` also checks a filename in a three-byte script, one with a quote and a line break, `frame-ancestors 'none'`, and a 410 on revalidating a redacted thumbnail's `ETag` · `content_disposition`, `content_no_frame`, `content_revalidate`;
- lint: `TestScanSinceVersion` · `scan_version`;
- *(added for S4R-05)* references: one corpus file, each text with the references it holds, is read by `TestAttachmentRefParity` through goldmark and by a Vitest test through markdown-it 15.0.2, and each must find exactly the listed references. The corpus covers inline and reference-style images, an `attachment:at_…` in a code span, a fence, an indented block, an autolink, a link and raw HTML, and a bare one in prose · `ref_parser`, `ref_parity`;
- *(added for S4R-09)* scopes: `TestAttachScope`: `attach` in `connection.add`, `.update`, `grant.create`, provisioning's `connection.add` and `token.create`; a connection provisioned from a grant without `attach` cannot have it; `write` alone gets `scope_missing` on `attachment.upload` · `attach_scope`;
- redaction: `TestRedactionPlanMatchesApply` · `plan_same_path`; `TestRedactionCoverage` · `textstore_coverage`; `TestRuntimeRoleCannotEditEvents` · `runtime_role`;
- templates: `TestImmutableField` · `field_immutable`;
- *(added 2026-10-26)* `TestOutboundPolicy` · `outbound_allowlist`, `outbound_resolve_once`, `outbound_no_redirect`, `outbound_outside_tx`, *(added for S4R-12)* `outbound_private_range` (an allow-listed name resolving to 10.0.0.5 refused until `10.0.0.0/8` is listed; `TestS3ThroughOutbound` lists `127.0.0.0/8` itself); `TestRedactionObservers` (a test's observer runs in the command and sees the targets; with none registered, a redaction runs) · `redact_observe`; `TestAttachmentRefs` · `attachment_ref`; `card_pictures_fit`, `decision_pictures_fit`, *(added for S4R-11)* `core_tools_fit`.

Fuzz targets for headers, metadata and archives run 60 s each in `check-all`. *(Added for S4R-04.)* Their seeds include the `zTXt` bomb, the GIF whose frames sum past the cap, an EXIF IFD chain that loops, and a JPEG whose segments claim more bytes than the file holds. `known-key-prefix` fixtures are assembled at test time.

**Upgrade** *(amended on 2026-10-26)*: `TestUpgradeFrom2cWorld`, both engines (ruling 28). *(Revised for S4R-20.)* Its fixture is made at 2c's confirmed commit, once slice 4 merges it (section 13, step 5), and that step's record names the commit; the contract, which comes earlier, names only the script and the world:

```sh
scripts/make-upgrade-fixture.sh --commit <2c-confirmed> --demo slice-2c.sh \
  --world scripts/upgrade-worlds/4.sh --out internal/apitest/testdata/2c-world.json
```

The world adds, through that commit's API:
- a note and a summary holding an external markdown image;
- *(added for S4R-05)* a note quoting `![x](attachment:at_…)` in a code span, and a summary holding a bare `attachment:at_…` in prose and, further down, `![x](attachment:at_…)` as an image, as text quoting this plan might;
- a decision with 2c's looks, and an answered one with a comment;
- items with `done_when`, links and waits of several kinds;
- a pending config proposal.

The test asserts:
- `migrate --plan` lists 08100 to 08104, and no event is written;
- the chains and every check pass, `attachment_ref` empty included, and `attachment_ref_start` holds each workspace's loaded head;
- each workspace has rulesets 1 and 2;
- the triggers take only markers;
- *(revised for S4R-21)* the stored texts with images, external and `attachment:` alike, are byte for byte as loaded, and their reads list no `refs`. Rendering is the browser's, so it is asserted there: `e2e/76-attach-paste` shows an external image as a link, and a Vitest test of the renderer shows the same three texts with no `refs` as typed, loading nothing;
- *(added for S4R-05)* editing that summary as it stands gets `invalid_reference` for the image, naming the field and the fix "put it in a code span, or attach the file"; with the image put in a code span, the edit succeeds, the bare one being prose;
- `audit verify` passes;
- the residue scan finds nothing on the loaded and the migrated database (R117b).

The earlier fixtures, 2c's `rename-world.json` among them, migrate to the head in their own upgrade tests, so they pass through 08100 to 08104 too.

**Playwright:** `76-attach-paste`, `77-attach-gallery`, `78-attach-compare`, `79-attach-phone`, `80-lint-admin`, `81-redact`, `82-templates`, `83-template-proposal` (R84c), and, for the pictures R133 added, `110-decision-pictures`, `111-decision-pictures-phone` and `112-decision-viewer` (ruling 27). *(Added for the review.)* `76` also discards a draft holding a pasted picture and finds it withdrawn; `77` withdraws from the gallery; `79` picks a JPEG carrying a location and finds it stored without one; `80` scans attachments; `110` removes an answer's picture before Send and finds it withdrawn. **The soak** races same-byte uploads, redactions against uploads and appends, rule changes against writes and, added on 2026-10-26, raises with pictures against redactions of them and, *added for S4R-07*, withdrawals against notes citing the same attachment. It checks one blob per hash, no redacted or withdrawn-only bytes stored, `blob_present`, `attachment_ref` and `stored_bytes`.

## 8. The demo

*Amended on 2026-10-26: set up as 2c's, with no fake GitHub; step 9 without the mirror; step 10 raises a decision with pictures.*

`demo/slice-4.sh [--engine sqlite|postgres] [--storage disk|s3] [--keep]`, set up as 2c's (`lead`, `pat`, `impl-1`, `rev-1`), with `coord-1`, which holds `propose`. `--storage s3` adds a loopback fake S3. *(Revised for S4R-12.)* The configured endpoint joins the host allow-list (G9), and the demo's config lists `127.0.0.0/8` in `outbound.allow_ranges`, since a loopback address is refused without its range (section 4). Each step asserts with `jq`:

| Step | Action | Asserts |
|---|---|---|
| 1 | `baton attach PA-7 checkout/build.log --meta revision=9c41e7a` | 201, linted |
| 2 | A log with a home path on line 3; gzipped; in UTF-16 | 422, line 3, `home-path`; blob count unchanged |
| 3 | Before and after receipts; a note embedding both; one again; a PNG text chunk with a home path; *(added for S4R-03)* a JPEG with a GPS tag; *(added for S4R-07)* a wrong log attached, then withdrawn | Thumbnails; `deduplicated`; the metadata fix; `image-location`; `attachment.withdrawn`, 410 |
| 4 | `verified` citing the after image; then citing nothing | 200; `evidence_required` |
| 5 | `coord-1` proposes bug report version 2 and tries `template.edit`; lead approves; `impl-1` creates from it | PA-P1; `human_only`; version 2 with its two items and their `done_when`; `required_fields_missing` |
| 6 | `impl-1` notes `build-17.corp.internal`; lead adds a confidential rule; `impl-1` scans and writes again | 201; a hit by rule id only; 422 citing the id |
| 7 | Lead allow-lists a container path; `impl-1` writes it | 201, audited |
| 8 | Lead redacts the hit's span and the after image | Markers; 410; `content_redacted`; object gone; *(added for S4R-16)* the image's name the marker, the note citing it unchanged |
| 9 | Lead redacts a decision comment and PA-7's title | The word in no table (`.dump`, `pg_dump`); the title's marker |
| 10 | `impl-1` attaches four screenshots to PA-7 and raises a decision about PA-7 with two per option and one on its look; tries a picture from PA-9; lead reads the card; lead redacts one picture | 201s; `invalid_reference` naming the field; each option's strip, with no alt text in the card; the picture `redacted` in place, 410 on its content |
| 11 | `audit verify` | "demo passed" |

## 9. README

*Amended on 2026-10-26: the present names, decision pictures, the stores, and no GitHub; written as true now (R114a).*

Status "slice 4". It covers:
- `baton attach` (A11's path rules), pasting, types and limits;
- *(added for S4R-03)* what a picture's metadata may hold: its text is linted and kept, camera details included, while a location or a picture inside the metadata is refused with the fix "remove the location and metadata, then upload again" (for example `exiftool -all= FILE`); the web removes them from a picked or dropped photo before it uploads;
- *(added for S4R-07)* withdrawing: `baton attach withdraw at_…`, or *Withdraw* on the web, takes back your own upload that nothing cites, within 24 hours. A wrong paste that a posted note or a sent answer already shows needs an admin's redaction;
- *(added for S4R-08)* the workspace quota (`attachments.quota_bytes`, 10 GiB) and the store's free-space floor (`storage.min_free_bytes`, 5 GiB), both shown on Server admin, and the upload rates per actor and per workspace;
- the `attach` scope (design 6). Existing connections lack it until a person adds it with `connection.update`, or the agent proposes that update through the follow-up's proposals, as with 2b's `decide`. *(Revised for S4R-09; ruling 36.)* A grant gives `attach` to the connections provisioned from it only when the grant names it, and no grant made before slice 4 does; a person's own tokens can carry it too. The demo's upgrade adds it to its agents;
- pictures on decisions: uploading, then naming them in `images` and `looks`; the limits; giving every option the same views with the same captions;
- the disk store in the data directory's `blobs/`, backed up with the database, or S3 with keys from the environment; a store is chosen per instance before the first upload, and Baton has no move between stores yet; *(added for S4R-12)* an S3 endpoint on a loopback or private address also needs its range in `outbound.allow_ranges`;
- rules, allow-lists, `baton lint file` and the scan, which reads attachments too (ruling 37);
- redaction, and what it cannot reach (old backups, readers who already have the text, a browser's own cache of a file it showed);
- templates, their checklists and proposals;
- the PostgreSQL grant script;
- upgrading: back up, `migrate --plan` (08100 to 08104), `migrate`, `audit verify`.

## 10. Work packages

*Amended on 2026-10-26: a design round first; B1 without the mirror's file and with the decision pictures; B3 owns the outbound client; the interfaces and edges.*

| Builder | Owns | Delivers |
|---|---|---|
| **D Design round** (added 2026-10-26) | New pages in `docs/design/blend/` (section 6), with `attach.md`, `templates.md` and `slice-4.css`, which only its pages load; *(revised for S4R-01)* links to them in the README, `index.html` and `switcher.js`'s page list only | Before the contract: the pages, one critic's read and its fixes, the review's fixes, for the coordinator to accept |
| **B1 Server** | `internal/api`, `problem`, `registry`, `core`, `lint`, `ticket`, `entry`, `decision`, `item`, `workflow`, `workspace`, `proposal`, `check`, `store`, `app`, `apitest` (except B3's files); new `template`, `redact`, `textstore`; migrations `081*`; `api/openapi.json`; `schema.d.ts`; `tools/namescan/allowlist.go` and its tests' maps; `internal/auth/testdata/floor.json` | **First, a compiling contract commit:** specs, codes, the interfaces below as fail-closed stubs, `core.InCommand`, migrations 08100 to 08104 unpinned *(revised for S4R-20; section 3)*, raw routes mounted, CLI and client table entries, the allowlist's entries (section 2) and, *added for S4R-09*, `registry.Attach` with `attach` in every scope list (ruling 36). `TestCLIAndClientTablesAgree` learns a multipart body kind for `attachment.upload`, so B3's `attach.go` and `upload.go` register it rather than bypass the tables. **Then** the lint, templates with F7, the proposable registrations, decision pictures, redaction with its observer hook, evidence, G6's function, and their tests |
| **B2 UI** | `web/` except `schema.d.ts` | Section 6 on the blend and the kit, the new kit parts with `Reorder` and `Diff`, Playwright, the screenshot pass beside the mock-ups, critic fixes |
| **B3 Attachments, storage, integration** | New `internal/attach`, `blobstore`, `thumb`, `decode`, `outbound`, *(added for S4R-05)* `mdref` with goldmark (MIT) in `go.mod`, `tools/fakes3`; `internal/cli/attach.go`, `lintfile.go`; `internal/client/upload.go`; the grant script; `upgrade_test.go`, `testdata/`, `scripts/upgrade-worlds/4.sh`; `scripts/`; `tools/soak`; the demo; `README.md`; the results | At the contract: the card with pictures (`card_pictures_fit`) and R84d's three measurements, the core tool list by `core_tools_fit` among them (section 5). After the contract: uploads, decoding, thumbnails, stores, the outbound client, serving, the reference resolver with its goldmark parser and parity corpus (ruling 34), withdrawal, the quota and the floor, the attachments scan's reader, jobs, CLI, fixture. After B1: soak, demo, integration run, results |

`upload.go` sends through the client's own request path, so the hosting step's proxy headers go with an upload as with any call, to the one origin that step allows.

**Fixed interfaces** (in the contract commit; changed only through the coordinator):

```go
// lint (B1)
func ForWorkspace(ctx context.Context, q store.Queryer, ws int64) (*Rules, error)
func (r *Rules) Check(fields []Field) []Match
func (r *Rules) CheckText(field string, rd io.Reader) ([]Match, error) // line numbers

// textstore, redact (B1)
type Column struct{ Object, Table, Column string; Paths, Events []string; Copies CopyFinder }
func Register(c Column)
func UseRedactor(r Redactor) // fail closed per registered column
type Target struct{ Object, ID, Field string; Span *[2]int }
// Observe registers a redaction observer, called in the command (added 2026-10-26).
// The GitHub step registers its mirror re-publish here.
type Redacted struct{ Targets []Target; Tickets []string } // tickets whose text changed
func Observe(name string, fn func(c *core.Cmd, r Redacted) (report []string, err error))

// core (B1; added 2026-10-26): references to attachments, provided by attach and wired by app,
// so no package that stores text imports attach.
type AttachmentRefs interface {
	Resolve(c *Cmd, place RefPlace, refs []string) ([]api.AttachmentInfo, error) // in the command; writes attachment_ref
}
func UseAttachmentRefs(r AttachmentRefs)
func InCommand(ctx context.Context) bool

// attach (B3): Prepare outside the lock, Insert inside execute.
func Prepare(ctx context.Context, r *lint.Rules, s blobstore.Store, u Upload) (*Prepared, error)
func (p *Prepared) Insert(c *core.Cmd) (*api.Attachment, error)
func ContentHandler(s blobstore.Store) http.Handler

// blobstore (B3)
type Store interface {
	Stage(ctx context.Context, r io.Reader, max int64) (Staged, error)
	Promote(ctx context.Context, s Staged, key string) error // idempotent
	Open(ctx context.Context, key string) (io.ReadCloser, int64, error)
	Delete(ctx context.Context, key string) error
	// Free reports the bytes free where the store writes (added for S4R-08);
	// known is false for S3, where only the quota applies.
	Free(ctx context.Context) (bytes int64, known bool, err error)
}
func Disk(dir string) Store
func S3(cfg api.S3Config, rt http.RoundTripper) (Store, error)

// outbound (B3; added 2026-10-26): G10's policy, the part S3 needs.
type Policy struct{ Hosts []string; Allow []netip.Prefix; MetadataCredentials bool }
func Transport(p Policy) http.RoundTripper // resolve once, no redirect to another host, refused in a command

// mdref (B3; added for S4R-05): the one reader of attachment: references, on goldmark.
// The resolver, the check's rescan and the scan all use it (ruling 34).
type Ref struct{ ID string; Start, End int } // byte offsets of the destination
func Refs(markdown string) []Ref           // image nodes whose destination is attachment:at_…; code, links, autolinks and raw HTML never
```

*Removed on 2026-10-26:* `mirror.Redacted`, which the GitHub step now provides as an observer.

**New edges:** `attach → blobstore, thumb, decode, lint, ticket, core, mdref`; *(added for S4R-05)* `check → mdref`, and `mdref` imports only goldmark; `redact → textstore, attach`; `template → workflow, proposal`; `blobstore → outbound`; `ticket`, `entry` and `decision` reach attachments only through `core.AttachmentRefs`; never the reverse. Later migrations go above 08104, through B1.

## 11. Risks and cut lines

*Amended on 2026-10-26: the pictures' risks, the proxy, the cut lines and the never-cut set.*

| Risk | Mitigation |
|---|---|
| A hostile image or archive exhausts memory | Header checks first; caps; *(revised for S4R-04)* each compressed metadata container and all of a file's metadata capped when inflated, the frames' areas summed, four uploads checked at once, and a pool of 2 whose slot is freed only when its decode returns, about 210 MB in all (section 4, inferred); fuzzing with bomb seeds |
| A redaction misses a copy, or holds the lock | One registry with a coverage test, 2c's tables included; the plan previews outside the lock; the apply re-checks events after `as_of_seq`; at most 20,000 rows and events, timed in the soak |
| An upload racing a redaction re-creates the bytes | Refused under the lock, deleting its own promoted object; the sweep deletes redacted hashes first |
| Key-shaped fixtures trip a code host's secret scanning | Assembled at test time |
| Handles and host labels sit in hashed actor columns | Not redactable; linted at enrolment (D2); documented |
| *(Added 2026-10-26.)* Pictures push options under the Send bar | Measured in `decision-visuals.md`: at 1280 × 800 no size keeps three options with pictures above the bar. The owner rules the size at the contract (ruling 20); Send stays docked, and the card says "3 options" above the first |
| *(Added 2026-10-26.)* A picture chooses by accident | The pictures sit under a line, outside the label that chooses; the viewer and Compare hold no answer; `ui_picture_never_answers` |
| *(Added 2026-10-26.)* The card's 8 KB budget with 30 pictures | Pictures are cut before text, to captions and then counts; measured at the contract (`card_pictures_fit`) |
| *(Added 2026-10-26.)* A decision on no ticket has nowhere to keep pictures | The refusal says to name one in `about` (ruling 18) |
| *(Added 2026-10-26.)* 2c's `looks` land in another shape | Slice 4 adds only `image` to whatever 2c builds; *(revised for S4R-10)* 2c's re-plan fixes their shape before slice 4's contract (ruling 38); if 2c builds none, ruling 21 |
| *(Added 2026-10-26.)* Uploads through the hosting step's proxy | That plan holds a request to its proxy's 125 s answer limit. The server answers once the bytes are in and checked, with decoding bounded by the pool's 20 s. A 25 MB upload's time behind the proxy is measured at the confirmation through that step's fake proxy (inferred, not run) |
| *(Added 2026-10-26.)* A private S3 endpoint is refused | *(Revised for S4R-12.)* The configured endpoint joins the host allow-list (G9), and its address is still checked: an operator lists its range in `outbound.allow_ranges` on purpose; the demo and the tests list `127.0.0.0/8`; the README says so |
| *(Added for S4R-08.)* A looping agent fills the owner's disk, stopping SQLite's writes | The workspace quota and the free-space floor refuse uploads first (ruling 35), with the rates per actor and per workspace; Server admin shows both figures |
| *(Added for S4R-07.)* A wrong paste shows a secret in pixels, which the lint cannot read | The uploader withdraws it while nothing cites it (ruling 32), and the web withdraws on *Cancel*, *Remove* and a discarded draft; once cited, an admin redacts it |
| *(Added for S4R-03.)* A picture's metadata gives away a location or the uncropped original | Refused with the fix (ruling 33), and the web removes both from a picked photo before it uploads |
| *(Added for S4R-11.)* The new fields push core's `tools/list` past 14,336 bytes | One picture shape with one-line docs, then X-18's trim order, measured at the contract (section 5); the cap never rises |
| *(Added for S4R-05.)* Go and the web disagree on what is a reference | One parser in Go (goldmark), a parity corpus against markdown-it, and the web renders only what `refs` lists (ruling 34) |

B1's contract is the critical path. **Cut lines, in order** *(amended on 2026-10-26)*:
1. overlay mode;
2. zip (gzip stays);
3. span redaction;
4. G6's runtime-role test run (the function and script stay);
5. the template preview;
6. the raise form's picture picker on the web (the API stays);
7. an answer's pictures from the web (the API stays);
8. *(added for S4R-03)* the web's re-drawing of a picked photo (the server's refusal and its fix stay);
9. *(added for S4R-13)* Scan over attachments (`scope=attachments`); then the README and the Lint page say plainly that Scan reads no files;
10. *(added for S4R-25)* the 800-pixel thumbnails (pictures in text are then 400 pixels wide at most);
11. WebKit runs of the new specs.

**Never cut:** S7; paste and inline images; gallery, viewer and comparison; pictures inside each option's card, with the viewer and Compare (R132, R133); S3; rules and allow-lists; redaction with its observer hook; template proposals; *(added for the review)* withdrawal, the quota and the floor, the metadata refusals and caps, and the answer trigger's `images` rule.

## 12. Rulings needed

*Amended on 2026-10-26: rulings 1, 12 and 13 are amended in place; 16 to 31 are new. Revised on 2026-10-26 for the review: rulings 1, 10, 14 to 17, 21, 22, 25 and 31 are amended in place, each change marked; 32 to 38 are new.*

Each has the default this plan builds.

1. **Re-anchor (as R56)** at 2c's confirmed commit *(amended on 2026-10-26; it said slice 3's)*. Reconcile, pin its migrations, make the fixture there (section 13, step 5; *revised for S4R-20*), and list what changed. That commit already holds the hosting step, which lands first. The contract starts on 2c's tree once 2c's `check-all` passes (R143), and merges 2c's confirmed commit before slice 4's own `check-all`. 2c should keep the names this plan uses: `about`, `looks`, items with `done_when`, and the owed and *Approve* sources.
2. **Image references are `attachment:at_…` only,** resolved to Baton's own content path; other images stay links (R38).
3. **Attachments belong to a ticket,** optionally an entry; text and decisions reference them; nothing uploads before its ticket exists.
4. **Promote before commit,** so blobs precede their rows as G8's export assumes; orphans are swept after 24 hours. This departs from G9's "moved after commit"; the alternative is G9 plus a start-up job promoting committed but staged blobs.
5. **Re-lint:** text under the lock; an attachment gets a retryable `409 lint_rules_changed`, so a 25 MB log never stalls writers.
6. **Rulesets per workspace:** `lint_version` becomes each event's `lint_ruleset_version`.
7. **`known-key-prefix`:** neutral rule ids and format descriptions, compiled in, never fetched (slice 1 plan, section 13).
8. **Proposable:** allow-list entries and `template.edit` (with `activate`); rules and redactions are not, and an agent asks a human instead.
9. **Idempotency records stay,** their stored responses emptied (`withheld: ["redacted"]`), so a retry never applies twice. This departs from D6's "deleted".
10. **Granularity:** a row loses the span (from `lint.scan`) or else the field. Payloads become the marker whole, as the triggers require. File content covers every attachment with that hash; metadata redaction keeps the bytes. *(Revised for S4R-16.)* A file's redaction also makes its `filename` and `meta` the marker, on every attachment with that hash and in the events that carry them, as D6 gives it; a redaction whose target is only `filename` or `meta` keeps the bytes. Text citing a redacted file stays as written and shows "Redacted" in the picture's place. *(Revised for S4R-02.)* A JSON column keeps its shape: in an answer's `images`, and in an option's or a look's pictures, a `caption` or `alt` becomes the marker whole, and the attachment ids and their order never change.
11. **Templates:** a pointer row and insert-only versions; seeds built in as version 0. Fields reuse `workflow.Field`, adding `number`, `checklist`, `required` and `immutable`, and must match same-named config fields. Sections are `##` headings in the notes or body; required ones are non-blank.
12. **Seeds** *(amended on 2026-10-26)*: bug report, with its checklist's two items and their `done_when` (F7); design brief (`owner_signoff` human-only); hand-off; pull request body; measurement (`pass_rule` immutable); decision request. The review-verdict seed waits for slice 3's `review.submit`, which adds it.
13. **Storage** *(amended on 2026-10-26)*: one store per instance; an S3 client (default minio-go v7, Apache-2.0) behind `blobstore.Store`, its transport slice 4's outbound policy (section 4), which the GitHub step extends; tests on an in-process fake, or a real server via `BATON_TEST_S3_ENDPOINT` or the manual workflow (O2).
14. **Thumbnails** are bookkeeping (as R76): within one budget of 256 MB, 20 s, up to 50 megapixels, PNG of at most 400 pixels. *(Revised for S4R-04 and S4R-25.)* A decode's memory is freed only when it returns, never at the time-out; each picture also gets an 800-pixel PNG for pictures shown in text (`srcset`); EXIF's orientation is applied to both.
15. **Codes:** new `422 content_redacted`, `409 lint_rules_changed`, `422 lint_pattern_invalid`, `422 template_invalid`, `422 redaction_too_large`, `503 storage_unavailable`; reused 410, 413, 415, `required_fields_missing`, `invalid_reference`. *(Revised for the review.)* Also new: `409 attachment_in_use` and `409 withdraw_window_closed` (ruling 32), `507 quota_exceeded` and `507 storage_full` (ruling 35). Also reused: 413 with a `limit` member (`size`, `pixels`, `frames`, `frames_area` or `metadata`; S4R-04), `422 redaction_lint` with Baton's rules `image-location` and `image-embedded` (ruling 33), and `503 busy` when four uploads are already being checked.

**Rulings this amendment needs** (R143). Each has a recommendation, the default this plan builds. None reverses an owner decision: the human-only floor, R38's origin rule, R53, R64 and R92 (nothing answered from a picture, one primary), BAT-D4, BAT-D6, BAT-D7 and R114 all stand.

16. **Migrations 08100 to 08104** (R143), with the release guard at 00001 to 08007 after 2c and 08100 to 08104 pinned at slice 4's confirmation. *(Revised for S4R-02.)* 08103 adds the answer's `images` and 08104 relaxes the triggers, so the relaxed answer trigger names a column that exists; 08100 records `attachment_ref_start`. The proposals and find steps' claims on 08100 and 08200, and 2c's ruling 16 that gave them, are superseded; each renumbers above what landed before it, at its contract. *Recommended:* accept.
17. **The pictures' API and limits** (section 2): `options[].images` with `image`, `caption` and `alt`; `looks[].image`; *(revised for S4R-18 and S4R-19)* `images` on an answer, beside `comment` in its flat body and on each item of `answer_batch`; 8 per option (R133), 4 looks, 8 in the context, 60 per decision as raised, and 4 on each answer; raster images only; the card carrying five per option without alt text. *Recommended:* accept; it is `decision-visuals.md`'s item 5 with R133's count.
18. **Where a picture lives:** on a ticket the decision blocks or is about. This widens `decision-visuals.md`'s "a ticket the decision blocks" by 2c's `about` (R105). A decision on no ticket carries no pictures, and the refusal says to name one in `about`. *Recommended:* accept; a decision's pictures stay in a gallery its readers reach, and redaction finds them.
19. **Captions of 24 characters, and five in a strip,** as drawn. R133 says 40 characters, and "the first four and +n". The drawing's critique (G5) measured that 128 pixels hold about 21 characters on a line, and its G9 showed five when there are five, since "+1" would take a picture's place. *Recommended:* the drawing's 24 and five; R133's words are read as the drawn proposal's.
20. **The pictures' size on a desktop** is the owner's, at the contract (R133). The decision request shows the strip at 128 × 80, the compact strip at 96 × 60 and the one-line chips, with `decision-visuals.md`'s measured table and its fifth view. *Recommended:* 128 × 80, as drawn, which the build takes until the owner answers; the size is one token.
21. **`looks` come from 2c** (R127): `fields.looks`, up to 4, each a `url` and a `label`, and an option's `look` (item 7). 2c's plan as amended on 2026-10-17 does not have them yet. If its re-plan leaves them out, slice 4 builds them as `decision-visuals.md` items 2 and 7 specify, in a migration above 08104 *(revised for S4R-02)*. *Recommended:* 2c builds them, as R127 says, and slice 4 adds `image`; ruling 38 asks for them to be settled before slice 4's contract.
22. **Pictures with an answer's comment:** `images` on `decision.answer` (*revised for S4R-18*: beside `comment`, since the body is flat), up to 4, beside the plain-text comment, stored in `decision_answer.images` and copied byte for byte into the decision entries (I13). The alternative, markdown in the comment, would change a field stored verbatim. *Recommended:* accept; it is how this plan reads "images in comments" for decisions. A ticket's notes and replies already take pasted images.
23. **Template and allow-list proposals use the follow-up's proposals as they are,** with one registration per operation (section 2), and nothing from the proposals step. *Recommended:* accept.
24. **The redaction hook:** `redact.Observe`, called in the command. The GitHub step registers its mirror re-publish there, with its *Check* rows, `TestMirrorRedactionHook` and its fail-closed check, and its plan carries them. *Recommended:* accept; the coordinator amends the GitHub plan's scope row and ruling 15 at its re-plan.
25. **G10's outbound client, the part S3 needs, is built here** in `internal/outbound` (section 4). The GitHub step adds its queue, back-off, pause, limits and call log on top. *(Revised for S4R-12.)* The host allow-list admits a name, and the address it resolves to is still refused if loopback, link-local, private or the host's own, unless an operator lists its range in `outbound.allow_ranges`, as G10 says; a configured storage endpoint is not exempt, and the demo and the tests list `127.0.0.0/8` for their fake S3. *Recommended:* accept; without it the S3 store has no allow-listed path.
26. **`Reorder` and `Diff` are built here,** to 2d's plan's spec, for templates; 2d uses them. *Recommended:* accept; the template preview stays on the cut list.
27. **Playwright numbers:** 76 to 83 as R84c, plus 110 to 112 for the pictures, above slice 3's 100 to 109. *Recommended:* accept.
28. **The upgrade test's name:** `TestUpgradeFrom2cWorld`, with `2c-world.json` from 2c's confirmed commit. 2c's ruling 16 gave that name to the proposals step, which now takes a name of its own at its contract. *Recommended:* accept.
29. **F7 folded in** (R87): a template's `checklist` seeds items with `done_when`; `item_vague` is a hint only; the setting `items.require_done_when` is not built until O11's experiment gives it a default. *Recommended:* accept.
30. **The owner's store is the disk store,** in `blobs/` under the data directory, so the whole-directory backup carries the files; S3 is opt-in; slice 5's export and restore move between stores. *Recommended:* accept.
31. **The `attach` scope on the owner's connections.** `write` does not imply `attach`, since design 6 lists it as a scope of its own. After the owner's upgrade, the coordinator's connections propose `connection.update` adding `attach`, which the owner approves on the web, as with `decide`. *(Revised for S4R-09.)* Connections provisioned from a grant follow ruling 36: they may hold `attach` only when their grant names it. *Recommended:* accept; the owner is told before the upgrade.

**Rulings the review needs** (added on 2026-10-26, after findings S4R-01 to S4R-26; section 14). Each has a recommendation, the default this plan builds, and none reverses an owner decision.

32. **Withdrawing an upload** (S4R-07). `attachment.withdraw`, scope `attach`, by the actor who uploaded it, within 24 hours of the upload, while no `attachment_ref` row names it. The row stays, marked withdrawn, and `attachment.withdrawn` is recorded; the bytes and thumbnails go after commit unless a live attachment shares the hash, and the same bytes may be uploaded again, unlike a redacted hash's. The web calls it on *Cancel*, on *Remove*, for a file the posted note no longer cites, when a draft is discarded, and when an answer or raise form is left unsent. A browser that never gets to leaves an attachment nothing cites, which its uploader may still withdraw for the rest of the 24 hours. After that, or once anything cites it, only an admin's redaction removes a file. The alternatives: (b) uploads stay pending until the note, answer or raise citing them commits, which every citing command would then carry, while `baton attach` uploads that nothing cites by design; (c) things as they were, with *Remove* relabelled, which leaves a wrong paste readable by every agent until an admin acts. *Recommended:* (a), as `attach.html`, `decision-pictures.html` and the phone page draw it.
33. **A picture's location and embedded images** (S4R-03). Refused at upload with `422 redaction_lint`, under Baton's rules `image-location` (EXIF's GPS IFD, XMP's `exif:GPS…`) and `image-embedded` (EXIF's IFD1 thumbnail, MPF's further images, XMP's thumbnails, a JPEG start marker inside a `MakerNote` or an unknown segment), with the fix "remove the location and metadata, then upload again". This keeps D5's "nothing stripped", so the stored bytes and their SHA-256 stay the uploaded file's. The web draws a picked or dropped JPEG, PNG or WebP again in the browser before it uploads, its orientation applied, so a phone's photo never meets the refusal. Thumbnails apply EXIF's orientation. Other EXIF text, a camera's model and serial number among it, is linted and kept, and the README says so. The alternatives: (b) strip at upload and store the stripped bytes' hash, which departs from D5 and makes an agent's download differ from the file it sent; (c) accept both knowingly, the README saying so, which leaves a photo's location readable by every agent. *Recommended:* (a), with the web's re-drawing.
34. **What is a reference, and who reads it** (S4R-05). Only a CommonMark image node whose destination is exactly `attachment:at_…`, inline or through a reference definition. Code spans, fenced and indented code, autolinks, links, raw HTML and plain text never are. Go reads references with goldmark (MIT), set as `web/src/lib/markdown.ts` sets markdown-it 15.0.2 (GFM's tables, strikethrough and linkify; raw HTML not rendered), in one package, `mdref`, which the resolver, the check and the scan share; a parity corpus holds the two parsers together. Each read carries `refs`, and the web renders an attachment image only when `refs` lists it, so `attachment_ref`, not the text, decides what renders. Text written before 08100 holds no references: `attachment_ref_start` records each workspace's head when 08100 ran, and the check rescans only later text. An edit of older text resolves its references as any edit does, so an `attachment:` image of an unknown id there is refused, with the fix "put it in a code span, or attach the file". *Recommended:* accept; a regular expression disagrees with markdown-it on code and on reference-style images.
35. **A quota and a free-space floor** (S4R-08). `attachments.quota_bytes` per workspace, 10 GiB by default, counts `workspace.stored_bytes`, the sizes of its live blobs, each hash once; past it an upload gets `507 quota_exceeded`. `storage.min_free_bytes` per instance, 5 GiB by default, applies to the disk store: an upload that would leave less free gets `507 storage_full`, checked before staging (counting the 25 MB cap) and again under the lock. The rate limits are 200 MB a minute per actor, across its credentials, and 400 MB a minute per workspace. Server admin shows the store's free space and each workspace's figure against its quota; a workspace's Config page shows its own. A full disk would stop SQLite's writes, and the owner's Baton with them, and the whole-directory backups grow with the store. 507 is HTTP's status for insufficient storage. *Recommended:* accept; the figures are config.
36. **`attach` wherever scopes are listed** (S4R-09). `registry.Attach` joins the scopes, and `attach` joins the enums of `ConnectionAddBody`, `ConnectionUpdateBody`, `GrantCreateBody`, `ProvisionConnectionAddBody` and `TokenCreateBody`. No other scope implies it, and it is not among `confirm`'s powers, since it writes evidence as `write` does. A connection provisioned from a grant may hold `attach` only when the grant lists it. Grants made before slice 4 keep their ceiling, since no operation widens a grant: an admin who wants provisioned agents to attach makes a new grant naming `attach` and revokes the old one, or adds `attach` to a connection with `connection.update`, which an admin of its workspaces may do whatever its grant. A person's own token may carry `attach`. `api_test.go`'s scope check gains the `attach` set (`attachment.upload`, `attachment.withdraw`). *Recommended:* accept; the alternative, existing grants gaining `attach`, widens what the owner approved without asking.
37. **Scan reads attachments** (S4R-13). `lint.scan?scope=attachments` reads the text attachments, archive members and image metadata stored under an older `lint_ruleset_version` than the workspace's, outside the lock, at most 64 MB of decoded text a call, continued with `after`. A hit names the attachment and line, the member and line, or the metadata field, never the text, and *Redact…* on a file's hit redacts the whole file (ruling 10). It stores nothing. *Recommended:* accept, as `lint.html` draws it; if it is cut (section 11), the README and the Lint page say plainly that Scan reads no files.
38. **2c settles `looks` before slice 4's contract** (S4R-10). 2c's plan as amended on 2026-10-17 has no `looks`, while 2c's design round draws "A decision, Look first" and slice 4 builds on `looks[].image`, the fixture's decision with looks, and `e2e/110`. Before slice 4's contract, the coordinator has 2c's re-plan fix: their shape (`url`, `label`, R127's `kind`, and an option's `look`); where they are stored (the decision row and its events); and their budget in the card and in core's `tools/list`. The same re-plan drops 2c's ruling 16 lines that slice 4's rulings 16 and 28 supersede. Slice 4's drawings put the look's picture where 2c's tile has its kind's icon, and follow 2c's tile as accepted. *Recommended:* accept; if 2c's re-plan leaves `looks` out, ruling 21 applies.

## 13. The order of work (added 2026-10-26)

R143's order: the hosting step, 2c, **slice 4**, 2d, slice 3, the find step, the proposals step, the GitHub step, slice 5. Light phases may run beside other lanes; heavy ones run one at a time on this Mac, and none during another session's timing window.

1. **This amendment** is adversarially reviewed, revised, advisor checked and ruled. It is documents only, in lane 3. *(Revised on 2026-10-26.)* The review's findings and what became of each are in section 14; rulings 32 to 38 wait for the coordinator.
2. **The design round** (section 6), light, beside 2c's build, revised for the review with the plan.
3. **The contract,** once 2c's `check-all` passes (R143) and, *added for S4R-10*, 2c's re-plan has settled `looks` (ruling 38), on 2c's tree. It holds B1's compiling contract commit, with the stubs, migrations 08100 to 08104 unpinned (*revised for S4R-20*) and the allowlist entries. B3 measures the card with pictures and R84d's three budgets. The owner gets the decision request on the pictures' size (ruling 20).
4. **The builds,** with light checks only: typecheck, Vitest with two workers, a build, and `go test` of the touched packages on both engines through `scripts/with-postgres.sh`.
5. **The merge of 2c's confirmed commit,** the fixture made there and the commit named in this step's record (*revised for S4R-20*), then one `check-all` on the finished tree, when no other heavy run is going: both engines, both stores, Playwright, the screens projects as their own step (R90), the soak and the demos.
6. **An adversarial review,** then fix rounds, with R90's triage record for every failure. It checks by name: nothing answered from a picture (R53, R64, R92), no image from another origin (R38), D6's coverage including 2c's tables, and each page beside its mock-up.
7. **A fresh confirmation** by a new agent; the release guard pins 08100 to 08104.
8. **The owner's upgrade:**
   - a backup of the data directory;
   - a rehearsal on a copy: `migrate --plan` (08100 to 08104), `migrate`, `audit verify`;
   - the live run in one short stop, with the coordinator running `launchctl` and never leaving the server stopped;
   - the `attach` proposals (ruling 31);
   - telling the owner what changed.
9. **2d** re-anchors on slice 4's confirmed commit.

## 14. Review dispositions

*Added on 2026-10-26.*

The adversarial review of this amendment and its design round found two blockers, fourteen shoulds and ten nits (S4R-01 to S4R-26). Every one is fixed in the plan or the drawings; none is declined. Seven fixes rest on new rulings, 32 to 38, each with the default this plan builds, and S4R-10 also needs 2c's re-plan before slice 4's contract (ruling 38). Nothing was run: figures are inferred, as in the rest of this plan.

| Finding | Severity | What became of it | Where |
|---|---|---|---|
| S4R-01: the round changed `blend.css` beyond links | Blocker | **Fixed** by the finding's option (a). Slice 4's kit parts moved into `slice-4.css`, which only its four pages load, after `blend.css`; `blend.css` is byte for byte as at 929d00a, and the pages render as before. The four pages joined `switcher.js`'s list, apart from where 2c's round adds its own, and a trial merge of this branch with 2c's (`git merge-tree`) is clean. No ruling is needed for slice 4; 2c's round adds its own block to `blend.css`, which is 2c's to settle | Section 6; section 10's D row; `slice-4.css`, `switcher.js` |
| S4R-02: 08103's trigger came before 08104's column | Blocker | **Fixed.** 08103 adds `decision_answer.images` and 08104 relaxes the triggers, naming it. The predicate is stated: text fields unchanged or marked, `images` the same length with each `image` in place and only a caption or alt set to the marker, every other column unchanged. `TestTriggersAcceptOnlyMarker` gains five refused rewrites and the accepted one; ruling 10 gives a JSON column's redacted shape | Section 3; rulings 10, 16 |
| S4R-03: location and EXIF thumbnails served to every reader | Should | **Fixed, with ruling 33.** Refused at upload under `image-location` and `image-embedded`, with the fix; the web draws a picked photo again before it uploads, so the phone path never meets the refusal; thumbnails apply EXIF's orientation; fixtures in `TestS7AttachmentsRefused`. `lint.html` lists the two rules | Sections 4, 6, 7, 9, 11; ruling 33; `lint.html`, `attach.md` |
| S4R-04: metadata bombs, frame limits and memory | Should | **Fixed.** Caps of 1 MB a container and 4 MB a file when inflated; 100 megapixels summed over frames; every container listed per format, unknown ones scanned for printable runs; four uploads checked at once; a pool slot freed only when its decode returns; about 210 MB for the pool (inferred). Tests and fuzz seeds for the `zTXt` bomb and the GIF's frames | Section 4; ruling 14; section 7 |
| S4R-05: no Go parser to match markdown-it | Should | **Fixed, with ruling 34.** goldmark in `mdref`, image nodes only, a parity corpus with markdown-it, `refs` deciding what renders, and `attachment_ref_start` bounding the check to text written after 08100. The upgrade world gains a code span, a bare reference and an old image | Sections 2, 3, 6, 7, 10; ruling 34 |
| S4R-06: the sweep would delete uncited attachments | Should | **Fixed.** The sweep deletes only store objects no row needs and never reads `attachment_ref`; `TestSweepKeepsUncited` runs 25 hours on | Sections 2, 3, 7 |
| S4R-07: uploads permanent at once | Should | **Fixed, with ruling 32**, the finding's option (a): the uploader withdraws, within 24 hours, what nothing cites; the web withdraws on *Cancel*, *Remove* and a discarded draft, and says what holds when it cannot. Drawn on the gallery, the composer, the answer's *Remove* and the raise form | Sections 2, 3, 6, 7, 9, 11; ruling 32; `attach.html`, `decision-pictures*.html` |
| S4R-08: no quota or free-space floor | Should | **Fixed, with ruling 35.** A workspace quota, an instance floor on the disk store, the rates' scopes (per actor and per workspace), `507` codes, Server admin's figures written in `attach.md`, and tests with the floor set high | Sections 2, 3, 4, 6, 7, 9, 11; ruling 35 |
| S4R-09: `attach` missing from the scope lists | Should | **Fixed, with ruling 36.** `attach` joins every list the finding names and `registry.Attach`; old grants keep their ceiling; `TestAttachScope`; the README and ruling 31 cover provisioned agents | Sections 4, 7, 9, 10; rulings 31, 36 |
| S4R-10: 2c's plan has no looks | Should | **Drawing fixed; the API waits on 2c.** Look first is redrawn on 2c's tile, with the look's picture in place of its kind's icon. Ruling 38 asks the coordinator to have 2c's re-plan settle looks' shape, storage and budget, and drop its superseded ruling 16 lines, before slice 4's contract | Section 6; rulings 21, 38; section 13; `decision-pictures*.html` |
| S4R-11: core `tools/list` past R84d's cap | Should | **Fixed.** Estimated at 1.5 to 2 KB of growth (inferred), so core will be over; one picture shape with one-line docs, then X-18's trim order; `core_tools_fit` at the contract and the end; the cap never rises | Section 5; section 10 |
| S4R-12: outbound policy's order | Should | **Fixed.** G10's order stated: the host allow-list admits a name, and the resolved address is still checked unless its range is listed. The demo and the tests list `127.0.0.0/8`; `outbound_private_range` | Sections 4, 7, 8, 9, 11; ruling 25 |
| S4R-13: Scan cannot read attachments | Should | **Fixed, with ruling 37.** `scope=attachments`, bounded and continued, drawn on `lint.html`; `TestScanAttachments`. If it is cut, the README and the Lint page say Scan reads no files | Sections 2, 6, 7, 11; ruling 37 |
| S4R-14: the context's place contradicted | Should | **Fixed.** One rule: the context goes above the options only on a decision with no looks whose context holds a picture; otherwise it keeps its place under the facts. The drawings already follow it, since PA-D8 has looks, and `attach.md` says so | Section 6; `attach.md` |
| S4R-15: templates neither drawn nor written | Should | **Fixed.** `templates.md` writes the templates views as layouts, `Reorder`, `Diff` and both proposal cards included, for the coordinator to accept with the round | Section 6; `templates.md` |
| S4R-16: a file's redaction inconsistent | Should | **Fixed.** A file's redaction removes its bytes and makes its name and metadata the marker, as D6 says; citing text is left as written and shows "Redacted" in place. The dialog, D6, ruling 10 and `TestRedactScreenshot` agree | Section 4; ruling 10; section 7; `lint.html` |
| S4R-17: the raise form had no About | Nit | **Fixed.** About tickets beside Blocks, as 2c draws it; a picture whose ticket leaves both says so in place | Section 6; `decision-pictures.html` |
| S4R-18: `fields.images` on a flat body | Nit | **Fixed.** `images` beside `comment`, with an example body; `answer_batch` takes it under the same limits | Section 2; rulings 17, 22 |
| S4R-19: 52 left out the context and the answer | Nit | **Fixed.** The context holds at most 8; a decision holds at most 60 as raised, and each answer 4 | Sections 2, 5; ruling 17 |
| S4R-20: contract, pins and fixture out of order | Nit | **Fixed.** The contract adds 08100 to 08104 unpinned; the fixture is made at step 5's merge, whose record names 2c's commit | Sections 3, 7, 10, 13; ruling 1 |
| S4R-21: a Go test asserting rendering | Nit | **Fixed.** Go asserts the stored text and empty `refs`; `e2e/76` and a Vitest test of the renderer assert what shows | Section 7 |
| S4R-22: serving headers | Nit | **Fixed.** `mime.FormatMediaType` for the filename, `frame-ancestors 'none'`, and `private, no-cache` with an `ETag` of the hash, a redacted file answering 410 on revalidation | Sections 4, 7 |
| S4R-23: long lines and binary members | Nit | **Fixed.** 64 KB windows overlapping by 1 KB; a zip's image members have their metadata linted, other binaries are refused; the gallery's archive tile says so | Section 4; `attach.html` |
| S4R-24: phone viewer and toolbar | Nit | **Fixed in the drawing.** The viewer and Compare fill the screen with *Back* on a phone; the toolbar keeps one row | Section 6; `attach.html` |
| S4R-25: soft pictures on HiDPI screens | Nit | **Fixed.** An 800-pixel thumbnail beside the 400, through `srcset`, in the same pool; on the cut list | Sections 4, 6, 11; ruling 14 |
| S4R-26: planning labels and the switcher | Nit | **Fixed.** The pages say what they show, with no "drawn before its build" or "until the owner rules"; the four pages are in `switcher.js`'s list | `README.md`, `decision-pictures*.html`, `switcher.js` |

## Coordinator rulings (2026-10-12, advisor checked)

**R80.** The 15 rulings in section 12 are accepted with their defaults, with these points:
- **The two departures from the design are accepted**, because each keeps the stronger invariant:
  - blobs are moved before the command commits, against G9;
  - idempotency records are kept with their responses emptied, against D6.
  Both are recorded in design.md's "Changes since approval" at the contract step.
- **Ruling 2 fits R38.** It allows inline images only from `attachment:` on Baton's own origin, which R38 already permits.

**See also (2026-10-13):** the [coordinator rulings of 2026-10-13](coordinator-rulings-2026-10-13.md) (R82 to R87) bind this plan. The contract step reads them with the reviews they cite: the [consistency review](plan-consistency-review.md) and the [tracking evaluation](agent-tracking-evaluation.md).

**Playwright numbers (R84c, R103 and R109):** polish p01 onwards; rename step 97 to 99; proposals step 92 to 96; 2c 47 to 54; find step 55 to 59; GitHub 60 to 67; 2d 68 to 75; slice 3 100 to 109; slice 4 76 to 83 (and 110 to 112 under ruling 27, added on 2026-10-26); slice 5 84 to 91. **Rulings since this plan:** R91 to R143, with R91 to R109 mapped in [rulings-to-plans.md](rulings-to-plans.md). **Names (R113, 2026-10-16):** this plan takes the [rename step](rename-step-plan.md)'s names (R82): its section 2's map and its table of names for later slices (2.0b, ruling 29), such as `connection.update`. *(Amended on 2026-10-26: section 9 now uses those names.)*
