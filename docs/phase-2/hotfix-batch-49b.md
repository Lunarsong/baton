# Hotfix batch 49b: pictures in a context's text never overlap

## What it does

- **R467's last bullet:** a picture named inline in a decision's context, a ticket's description or an entry is a chip (a thumbnail and its caption). Its line now grows to fit it at every width (a 2 px margin in place of -5 px on a pointer device), so chips that wrap never cover each other or the text above. A long caption cuts at the line's end and reads whole on hover and to screen readers.
- The design spec's chip margin matches.

## Commits

| Commit | What |
|---|---|
| e1025bb7 | The chip's margin, its hover title, e2e 228 and a unit test |
| 1f11d42b, c8380ce9, 0c3d3f9e | Applied in review: e2e 228's number, a comment, the design spec |

## Checks

Red first: e2e 228 on desktop (four overlaps) and the hover title's unit test. Vitest whole; tsc; Playwright on the decision specs and the ticket pages that show chips, desktop and phone. Review: no overlap at 700 to 1,280 px in dark and light, with a pointer and with touch; mutants (the negative margin back on a pointer; the title dropped) each red.

## Install

Installed with the find step as candidate-50 (2d17fb77) at 2026-11-19 06:19; its full check is the find step's (docs/phase-2/find-step-results.md, Install).
