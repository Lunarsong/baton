// A move refused because the ticket changed since it was read
// (version_conflict), while its dialog holds typed text: the dialog stays
// open with the text, says who changed the ticket and links it. In the same
// state, the person's next press sends the move at the ticket's new
// version (over a review step, from the step, which shows the ticket as it
// is); in another, the dialog says which and sends nothing. Nothing is ever sent
// again by itself.
import type { ProblemDoc } from '../api/client'
import type { Config } from '../api/types'
import { guard } from './guard'
import { conflictText } from './problem'
import { stateLabel } from './workflow'

const conflictState = guard('ui_move_conflict_state', "a move refused because the ticket changed may be sent again though the ticket's state moved")

/** What a dialog kept through a conflict says. */
export interface MoveConflict {
  /** The ticket, which the dialog links to as it is now. */
  key: string
  /** Who changed what, and that the text typed is kept. */
  text: string
  /** The ticket is in another state now: this move is not sent. */
  moved: boolean
  /** The summary was changed: its fields as they read now, by name, for those the dialog asks for. */
  now?: Record<string, string>
}

/** A move's subject and its summary's version, at the versions its next send names. */
export interface MoveAt {
  key: string
  version: number
  from: string
}

/**
 * The conflict's words, and the versions the next send names. A conflict
 * on the ticket carries it as it is now, its state and version; one on
 * its summary carries the summary's fields and version, and is met only
 * once the ticket's own version is the one sent, so its state stands.
 */
export function moveConflict<T extends MoveAt>(t: T, p: ProblemDoc, config: Pick<Config, 'workflow'> | undefined): { t: T; summaryVersion?: number; conflict: MoveConflict } {
  const cur = (p.current ?? {}) as Record<string, unknown>
  const version = typeof cur.version === 'number' ? cur.version : undefined
  if (typeof cur.ticket === 'string') {
    const now = Object.fromEntries(['goal', 'status', 'next_step'].flatMap((f) => (typeof cur[f] === 'string' && cur[f] ? [[f, cur[f] as string]] : [])))
    return { t, summaryVersion: version, conflict: { key: t.key, text: `${conflictText(`${t.key}’s summary`, p)} ${KEPT}`, moved: false, now } }
  }
  const state = typeof cur.state === 'string' ? cur.state : undefined
  const said = conflictText(t.key, p)
  if (state !== undefined && state !== t.from && !conflictState.off())
    return { t, conflict: { key: t.key, text: `${said} It is in ${stateLabel(config, state)} now, so this move was not made. What you typed is still here to copy.`, moved: true } }
  return { t: version === undefined ? t : { ...t, version }, conflict: { key: t.key, text: `${said} ${KEPT}`, moved: false } }
}

const KEPT = 'It was not moved. What you typed is kept: check it still holds, then send it again.'
