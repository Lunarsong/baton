// Restore on a dropped project (the owner's BAT-D56 B): the band under the
// state strip says who dropped it, when and why, and where Restore goes
// (the server's restore_to); its dialog (A's) names the target, asks why
// and says what stays ended. The drop is the project's last move into the
// closed state it stands in, read from its events with their payloads.
import { ago } from './format'

/** A ticket.transitioned event as event.read gives it with full=true. */
export interface MoveEvent {
  at: number
  actor?: { handle?: string }
  data?: unknown
}

export interface Drop {
  by: string
  /** The move was a coordinator's act for people (its as_coordinator mark). */
  coordinator: boolean
  at: number
  reason: string
}

/** The last move into state, or undefined when none is read. */
export function dropOf(events: readonly MoveEvent[], state: string): Drop | undefined {
  for (let i = events.length - 1; i >= 0; i--) {
    const e = events[i]!
    const d = (e.data ?? {}) as { to?: string; reason?: string; as_coordinator?: boolean }
    if (d.to !== state) continue
    return { by: e.actor?.handle ?? '', coordinator: !!d.as_coordinator, at: e.at, reason: (d.reason ?? '').trim() }
  }
  return undefined
}

/** The band's head: "Dropped 2 h ago by lead-coord (coordinator): no budget this quarter"; "Dropped" when the drop is not read. */
export function bandTitle(drop: Drop | undefined, label: string, now: number): string {
  if (!drop) return label
  const by = drop.by ? ` by ${drop.by}${drop.coordinator ? ' (coordinator)' : ''}` : ''
  return `${label} ${ago(drop.at, now)}${by}${drop.reason ? `: ${drop.reason}` : ''}`
}

/** The band's line: where Restore goes, and what stays ended. */
export function bandLine(target: string): string {
  return `It was in ${target}. Restore puts it back there; its claims and waits stay ended.`
}

/** Restore's dialog (A-dialog-*): its title, its words and its button. */
export function restoreDialog(key: string, target: string): { title: string; words: string[]; send: string } {
  return {
    title: `Restore ${key} to ${target}?`,
    words: [`${key} goes back to ${target}, unclaimed. Claims and waits the drop ended stay ended.`, 'Your reason is kept on the project.'],
    send: 'Restore',
  }
}
