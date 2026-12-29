// An arcs.move proposal on the card (BAT-231): each project's move, its
// key and title over the states it leaves and enters, with a tick. The
// person approving unticks a move to leave it out (the approval's skip),
// which only narrows what applies; with none ticked the Send bar says to
// tick one or deny it. Once approved, each row says what the approval did
// of its move. Only the card approves; nothing here does.
import type { components } from '../../api/schema'
import { uiText } from '../../lib/problem'
import { Checkbox } from '../../ui/Check'
import s from './Approve.module.css'

type ProposalArc = components['schemas']['ProposalArc']
type ProposalView = components['schemas']['ProposalView']

/** The Approve bar's words once a move is unticked: only the moves that apply, "Move 2 of 3 projects: PA-4 to To shape, …"; none while every move is ticked. */
export function arcsApproveLine(p: Pick<ProposalView, 'operation' | 'arcs'>, skip: readonly string[] = []): string | undefined {
  if (p.operation !== 'arcs.move' || !p.arcs || skip.length === 0) return undefined
  const left = p.arcs.filter((a) => !skip.includes(a.key))
  const n = `Move ${left.length} of ${p.arcs.length} projects`
  return left.length === 0 ? n : `${n}: ${left.map((a) => `${a.key} to ${a.to}`).join(', ')}`
}

/** The first three of a list's words, and how many more: "PA-3, PA-7 and 4 more". */
function firstThree(words: readonly string[], sep = ', '): string {
  const shown = words.slice(0, 3).join(sep)
  return words.length > 3 ? `${shown} and ${words.length - 3} more` : shown
}

/**
 * What an approval did of an arcs.move's moves, from each move's outcome:
 * "2 of 3 projects moved to To shape; PA-3 left in Idea (unticked); PA-9
 * not moved: …". None before an approval says.
 */
export function arcsOutcomeLine(given?: readonly ProposalArc[] | null): string | undefined {
  const arcs = given ?? []
  if (!arcs.some((a) => a.outcome)) return undefined
  const made = arcs.filter((a) => a.outcome === 'made')
  const tos = [...new Set(made.map((a) => a.to))]
  const where = tos.length === 1 ? ` to ${tos[0]}` : tos.length > 1 ? `: ${tos.map((t) => `${made.filter((a) => a.to === t).length} to ${t}`).join(', ')}` : ''
  const parts = [`${made.length} of ${arcs.length} ${arcs.length === 1 ? 'project' : 'projects'} moved${where}`]
  const skipped = arcs.filter((a) => a.outcome === 'skipped')
  if (skipped.length > 0) parts.push(`${firstThree(skipped.map((a) => `${a.key} left in ${a.from ?? 'its state'}`))} (unticked)`)
  const refused = arcs.filter((a) => a.outcome === 'refused')
  if (refused.length > 0) parts.push(firstThree(refused.map((a) => `${a.key} not moved: ${uiText(a.detail) || a.code}`), '; '))
  return parts.join('; ')
}

/** An arcs.move's moves with what its approval's reply says became of each, as the decided proposal reads them. */
export function arcsWithReply(arcs: readonly ProposalArc[], reply: unknown): ProposalArc[] {
  const r = (reply ?? {}) as { moved?: { key: string }[]; skipped?: string[]; refused?: { key: string; code: string; detail: string }[] }
  return arcs.map((a) => {
    const refused = r.refused?.find((x) => x.key === a.key)
    if (refused) return { ...a, moved: undefined, outcome: 'refused', code: refused.code, detail: refused.detail }
    if (r.skipped?.includes(a.key)) return { ...a, moved: undefined, outcome: 'skipped' }
    if (r.moved?.some((x) => x.key === a.key)) return { ...a, moved: undefined, outcome: 'made' }
    return a
  })
}

/** A decided move's words: what the approval did, or the move as proposed. */
function decidedWords(a: ProposalArc): string {
  const from = a.from ? `${a.from} → ${a.to}` : `→ ${a.to}`
  switch (a.outcome) {
    case 'made':
      return `${from}: moved`
    case 'skipped':
      return `Left in ${a.from ?? 'its state'}: unticked, so not moved to ${a.to}`
    case 'refused':
      return `Not moved to ${a.to}: ${uiText(a.detail) || a.code}`
  }
  return from
}

/** The keys of the moves still ticked: every move but those skipped. */
export function tickedMoves(arcs: readonly ProposalArc[], skip: readonly string[] = []): string[] {
  return arcs.filter((a) => !skip.includes(a.key)).map((a) => a.key)
}

export function ArcsProposal({ arcs, skip = [], onSkip, open, locked, Title }: {
  arcs: readonly ProposalArc[]
  skip?: readonly string[]
  onSkip: (skip: string[]) => void
  open: boolean
  locked?: boolean
  Title: 'h2' | 'h3'
}) {
  const ticked = tickedMoves(arcs, skip)
  const toggle = (key: string, on: boolean) => onSkip(on ? skip.filter((k) => k !== key) : [...skip, key])
  return (
    <div data-testid="arcs-proposal">
      <Title className={s.partTitle}>
        The moves{open ? ` · ${ticked.length} of ${arcs.length} ticked` : ''}
      </Title>
      <ul className={s.warnings}>
        {arcs.map((a) => {
          const words = (
            <span className={s.warningText}>
              <strong>
                {a.key} {a.title || 'No longer in this workspace'}
              </strong>{' '}
              {!open ? decidedWords(a) : a.moved ? `Moved since it was proposed: approving leaves it where it is. To ${a.to}` : `${a.from} → ${a.to}`}
            </span>
          )
          return (
            <li key={a.key} data-testid="arcs-move" data-key={a.key} data-outcome={a.outcome}>
              {open ? (
                <Checkbox
                  className={s.warning}
                  label={words}
                  checked={!skip.includes(a.key)}
                  disabled={locked}
                  onChange={(e) => toggle(a.key, e.target.checked)}
                  data-testid="arcs-move-tick"
                />
              ) : (
                <div className={s.warning}>{words}</div>
              )}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
