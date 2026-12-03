# Arcs

The screens for arcs and the focus, drawn in Baton's look, the blend (Slate by default, Graphite by choice). An arc is one big piece of work with an end: a planner agent shapes it, you approve its plan, agents build it, and you accept the outcome. The focus is the workspace's ranked list of arcs that decides what agents are offered next. The ideas come from `docs/explorations/goals-and-arcs.md`.

**Every card is answered** (R126, R132, R135, R187), and the screens draw each answer: arcs on a page called Arcs, one level that nests, an arcs permission at propose only or edit, and for an agent at edit and approve, arc steps in a workflow of their own, design documents in Baton, built right after arcs, a pause dialog that lists the smaller arcs it holds, and arcs built after slices 3 and 4, so nothing they need from those slices carries a tag. The overview lists the answers; none is left open. The build plan is `docs/phase-2/arcs-plan.md`; `revision-r135.md` records this revision.

## How to view it

Open `index.html` in a browser. It explains arcs and the focus, shows each screen with a preview and the day it shows, and lists the answered cards, the answers each screen follows, and what the Later tag means. Change focus also takes `?s=pause` and `?s=pause-except`, which open the pause dialog with its smaller arc ticked or unticked. Its Mock-up control chooses the palette (Slate or Graphite) and light or dark, and every page keeps the choice. A link sets both: `arcs.html?p=b&t=dark` (`p` is `c` for Slate or `b` for Graphite; `t` is `light` or `dark`). Plan review and Checking also take `?s=confirm` and `?s=send-back`, which open their dialogs. The pages load Nunito Sans and JetBrains Mono from Google Fonts.

## The files

- `index.html`: the overview. `arcs.html`: the Arcs page. The other pages are listed in the overview.
- `arcs.css`: only what the arc screens add to `../blend/blend.css`, such as the arc header, the brief, the docked approval bar and the focus diff; its header lists each class.
- `mock.js`: the mock-up's additions to `../blend/switcher.js`: the arc pages in the Mock-up control, the two shipped palettes, and the overview's previews. Every page loads `../blend/switcher.js`, the fonts, `../blend/palettes/b.css`, `../blend/palettes/c.css`, `../blend/blend.css`, `arcs.css`, then `mock.js`, in that order.
- `critique.md`: the critique's findings on this set, and what became of each.
