# Hotfix batch 29, an arc's pictures

BAT-148, part 1: the result's pictures with callouts, the Pictures panel on the arc page, and the viewer's pins. Product-wide: every operator's arcs get it. The design is the owner's BAT-D85, round 2, option A, with the coordinator's defaults for the two open points: the closed panel is its one line alone, and the Gallery at the page's foot stays as it is.

## Premise note

Confirmed against the tree at c8caa2c3:
- An arc's server-defined fields ride `fields` beside the config's: `no_gos` and `from_item` (internal/ticket/arcfields.go:29-32, checked in checkBuiltin :39), reserved in a config by name (internal/workflow/validate.go:220). The cheapest shape that fits the API's conventions is a third such field, `fields.pictures`, set by ticket.update; its history is the ticket.updated event's set and was, as every field's.
- Attachment references are recorded by the resolver (internal/attach/resolve.go:35) as attachment_ref rows by object, id and place; the resolver checks the workspace and the attachment's state, not its ticket, so the arc's own attachments need a check of their own. The integrity check rescans each object it knows (internal/check/refs.go:26) and skips any other.
- The arcs permission's edit is checked from membership (internal/ticket/arcs.go:48-57); ticket.update itself checks none.
- The design names "a step's pictures (from attachment_ref, which already records what a detail cites)": not so at c8caa2c3. item.add and item.update resolve evidence only (internal/item/handlers.go:198, internal/item/item.go:451), and the rescan reads an item's evidence only. The read therefore parses each step's detail itself (mdref.Images, and a new mdref.Fences for mermaid blocks). Resolving a detail's references on write is left as a follow-up: it would refuse item writes that name unknown attachments today.
- Baton stores only whole numbers (internal/canon: a non-integer number is outside its subset), so a callout's point is a whole percent, not 29.8: on a 1,200-pixel picture one percent is 12 pixels, under a pin's 24.
- The arc page reads ticket.get with view=current (web/src/api/queries.ts:139), so the count is set in both views.
- Test 198 (the request counts) is not in this tree: it is on another batch's branch.

## The changes

Server (commit A):
- `fields.pictures` on an arc (internal/ticket/arcpictures.go, arcfields.go): at most 12 pictures of `{image, caption, callouts}`; `image` is `attachment:` and an image attached to the arc (422 invalid_reference otherwise); a caption and a label at most 60 characters on one line; at most 9 callouts at whole percents 0 to 100 (400 validation_failed). Refused at creation and on any other type. A person below the arcs permission's edit is refused 403 arcs_permission_required; an agent sets it with write and the arc's lease. Guards arc_pictures_shape, arc_pictures_own and arc_pictures_edit, each with its rows on both engines.
- Each picture is recorded at `pictures[i]` under the object `ticket`, and a shorter list clears the places past its end; the integrity check rescans every ticket's pictures.
- `ticket.pictures`, `GET /v1/tickets/{key}/pictures`: the result, then each live step whose detail shows attachment pictures (the alt text is the caption) or mermaid blocks, in plan order; the count; each attachment whole. Within 48 KB, steps are cut whole from the end and counted in `omitted_steps`.
- `pictures_count` on ticket.get, in both views, left out at none.
- The planner's rule, in new workspaces' agent rules and the field's text: when an arc changes what people see, attach a mock-up of the result and name it in the arc's pictures, with callouts where they help.
- The API reference's rows, api/openapi.json and the UI's types.

Web (commit B):
- The Pictures panel after The plan (web/src/pages/arcs/ArcPictures.tsx): closed to "Pictures n" and Show, only at a count of at least one; Show reads ticket.pictures once and opens in place: The result three across (two on a phone), each tile the picture at its own shape on the quiet ground, its pins, its caption and the numbered list; then each step's group under its plan number, "In its details", its pictures, and its diagrams full width through the house Markdown (the diagram renderer is another lane's); Hide.
- Pins (web/src/ui/Pins.tsx): a pin on its point in percent of the picture's own box, labelled "Callout n"; the numbered list is the text.
- The house ImageViewer's new `marks` input: the pins on the picture and "Callouts · n" beside it, under it on a phone.

The coordinator's R378 (commits C and D):
- `fields.pictures` is set by ticket.update alone (internal/ticket/arcpictures.go picturesOnMove, called in transition.go's rules beside checkFields and in propose.go's proposed check): a move or a proposed move that carries it is refused 400 validation_failed on `fields.pictures`, its fix naming ticket.update (PATCH /v1/tickets/{key}). Guard arc_pictures_by_update, its rows on both engines.
- Who sets them: a person at the arcs permission's edit whether or not someone holds the arc, an agent with write under the arc's lease. The lease (internal/claim/lease.go:27) never refuses a person, and refuses an agent without its session's claim on a claimed or active arc, so this needed tests, not a change: the planner holds the arc in Shaping, a person at edit sets the pictures, another agent with write is refused 409 not_holder, the holder sets them.
- attachment.list's `used_in` names a picture of the arc's pictures as "the arc's pictures" (internal/attach/files.go placeText), so the Gallery and the viewer's foot read "Used in the arc's pictures"; attachment.withdraw's in-use refusal keeps naming the object, id and place.
- The ticket's Fields card leaves `pictures` to the Pictures panel (web/src/pages/ticket/SidePanels.tsx), as the design's side column has no such row: the built shots showed it as a raw table.

## Checks

Commits: the server 0b756312, the web 52d5701a, the registry test's row 7cfc2847, R378 35149b6b (C), spec 165 75952d22, the Fields card d2f0a337 (D).

Recorded as they ran:
- TestArcPictures, both engines: green. Red at c8caa2c3: no ticket.pictures and no field (the package does not build against it). The first runs were red on two real faults, both fixed before the commit: an unmounted read (a 500 at start) and a callout at 29.8 (canon refuses a non-integer: 500), which made x and y whole percents with their own refusal.
- Go packages, both engines: ticket (2,296 s), check, mdref, api, workflow, httpapi, attach, item, workspace, app (TestImportGraph among them): all ok, but api's TestRegistryDeclarations, red on the new operation until its row (7cfc2847), then ok.
- check-api-drift: none, 181 operations with their rows. gofmt clean; go vet ./... clean.
- Vitest ArcPictures.test.tsx: 4 of 4. Typecheck clean.

- R378, TestArcPictures: red without C's server change (a move carrying fields.pictures answered 200); green on both engines with it. Mutants, each red alone: the proposed check left out (proposal.create answered 201), placeText without the words (used_in read the object and id).
- guard-check, each package alone, both engines: ./internal/ticket 212 cases, every one as expected but view_fit on SQLite (TestGoldenSizes2a), which timed out while a peer's window held the run stopped; run alone with that guard off it fails as expected. arc_pictures_shape, _own, _edit and _by_update each fail as expected on both engines. ./internal/attach 55 cases and ./internal/check 28 cases, every case as expected.
- The full Vitest (--maxWorkers=2): 162 files, 1,443 tests passed. Mutants of the panel, each red alone in ArcPictures.test.tsx (1 of 4 failed each): the count gate left out, the viewer's marks left out, the tile's pins left out.
- Typecheck clean; npm run build (check-bundle: 8 files, no inline script or style); a binary from ./cmd/baton.
- Playwright, --workers=1, desktop and phone: 150-159, 164, 77, 79 and the new 165: 108 passed. 165 on webkit: passed, with the tile's pins within 3 px of their points and the viewer's picture over 100 px tall. 165's Fields check was red on the binary before D (a "Pictures" row in the Fields card), green after on desktop, phone and webkit.
- Test 198 is not in this tree; spec 165 asserts no ticket.pictures read on an arc without pictures, none before Show, one on Show.

## Side by side

The built result framed as the design's option A shots (lead's view), each beside the design's: 1280-a-first, 1280-a-open, 1280-a-viewer, 1280-a-dark, 390-a-first, 390-a-open. The closed line between The plan and the Brief, the opened panel (the result three across with its pins and numbered list, then step 3's and step 4's groups "In its details"), dark and the phone two across match the design. The viewer matches in its pins and "Callouts · 3" beside the picture and its foot's "Used in the arc's pictures"; opened from the panel it counts the panel's pictures (1 of 5), shows no Compare and names the date where the design, opened from the Gallery, showed "5 of 5", Compare and the file's size.

## Review

Round 1, an adversarial review of `c8caa2c3..11f5ac79`, beside batch 29g's diagrams.

**Direction fit.** On direction. The built panel matches option A side by side: the closed line between The plan and the Brief, the result three across (two on a phone) with its pins and numbered list under the caption, each step's group "In its details" under its plan number, dark, and the viewer's pins with "Callouts · 3" beside the picture. fields.pictures is set by ticket.update alone (R378), a person at edit always and an agent under the lease rules every field follows, which is R383's amendment as built. One part is off the design and R383: the viewer opened from the panel (finding 1).

### Findings

| # | Severity | Finding | Evidence | Fix |
|---|---|---|---|---|
| 1 | blocker (a fold) | The viewer opened from the panel shows no Compare and no file size; the design's viewer and R383's third point show both | the side-by-side 1280-a-viewer; ArcPictures.tsx passes no `onCompare`, and its `detail` is the pixels alone | wire Compare as the Gallery does (`onCompare` and `ImageCompare` over the panel's pictures) and put the file's size in `detail`; web only |
| 2 | should | `pictures_count` and the read's `count` count a picture whose image is not found: a redacted `image`, or a step's detail citing an id that is no attachment. The head says 3 and the panel shows 2 tiles; a step whose pictures are all unfound shows its head with nothing under it | the review's probe, both engines: after `fields.pictures[1].image` was redacted, count 3 with 2 refs; a step citing a missing id, count 3 with 2 refs | count, and group, only the pictures whose attachment is found, or show the house "not available" tile for the rest |
| 3 | nit | `fitPictures` keeps the cut steps' refs in the size while it cuts, so it can cut more steps than the budget needs | arcpictures.go `fitPictures` | drop the refs no kept picture shows inside the loop |
| 4 | nit | The full view of ticket.get loads the space for every ticket to count pictures, which only an arc has | read.go, the `loadSpace` before `picturesCount` | count on an arc only, from the space already loaded |
| 5 | nit | `mdref.Fences` matches `mermaid` with its case; batch 29g draws an info string of any case, so a `Mermaid` block is drawn in its detail but neither counted nor shown in the panel | mdref.go `Fences`; 29g's `isDiagramInfo` | one rule for both at the merge; mermaid's own is the lower case |
| 6 | merge risk (inferred) | ArcPictures.test.tsx reads the step's diagram as its `code` text; with 29g's renderer the block is drawn, and its code shows only until the chunk loads | ArcPictures.test.tsx, the "opens in place" test | the merge runs the full Vitest; spec 165 checks the diagram's box only, which holds after the merge |

Settled by R383, not findings: an agent sets pictures on an unclaimed arc without a claim (the lease rules); the panel's read is trusted at the merge.

### Redaction (the replays)

The review's probe (not committed), both engines: a caption redacted, or a picture's `image` redacted, then a shorter list set: World.Check and audit verify pass, the rescan passes, and the dropped pictures are no longer cited. Redacting `fields.pictures` whole is refused 422 ("holds no text"); a caption or an image is redacted instead.

### Mutants (each restored, cmp clean)

| Mutant | Killer | Engines |
|---|---|---|
| `picturesOwn` without `ticket_id`: another ticket's attachment accepted | TestArcPictures, the "another ticket's attachment" row (200, want 422) | SQLite and PostgreSQL |
| a callout past 100 accepted (`n > 100` left out) | TestArcPictures, the "a point past 100" row | SQLite and PostgreSQL |
| the panel reads ticket.pictures before Show (`PicturesBody` mounted closed) | ArcPictures.test.tsx, "reads nothing until Show" and "opens in place" (2 of 4 red) | Vitest |

### Checks

- Reconciled from the lane's logs, declared = ran, none disabled: full Vitest 162 files, 1,443 tests; Playwright 108 passed (desktop and phone), and 165 alone on desktop, phone and webkit, 3 passed in each of two runs; guard-check attach 55 and check 28 as expected, ticket 212 with one row (view_fit, SQLite) timed out under a peer's hold, its rerun alone relayed.
- Run by the review: the probe (6 cases, 4 green, the 2 whole-list cases refused by design); TestArcPictures under each server mutant, both engines (red); ArcPictures.test.tsx under the panel mutant (2 of 4 red).
- Nothing applied in this tree.

**Verdict:** merge once finding 1 is folded (web only, small); findings 2 to 5 can ride the same fold or follow.
