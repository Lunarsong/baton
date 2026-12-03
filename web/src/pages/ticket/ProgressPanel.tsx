// The holder's progress (ticket-3.html, Progress): the newest notes its
// renewals reported, newest first, with when, and where the work is. It
// reads snapshot.get's claim block, which carries the three newest notes
// across the live and the last claim and one work pointer, the newest any
// renewal reported, so the pointer is a line of its own, not a note's. How
// many it lists is a count by the title ("3 newest"), as the page draws it,
// and how many there are in all is the head's note ("All 9") when more
// than it lists; a note whose renewal set quiet_until says so, with the
// clock in place of the progress mark. A
// ticket nobody holds and whose last claim reported nothing has no panel,
// nor has a person's live claim, which their writes renew with no notes; an
// agent's live claim with no note yet says so.
import type { components } from '../../api/schema'
import { ago, dateTime, dayClock } from '../../lib/format'
import { workWords } from '../../lib/holdLine'
import { Clock, Progress } from '../../icons'
import { Count } from '../../ui/Count'
import { Panel } from '../../ui/Panel'
import { useClaim } from './HoldLine'
import s from './ProgressPanel.module.css'

type SnapshotClaim = components['schemas']['SnapshotClaim']

/** Whether the ticket has a Progress panel: what the side panel's Claims row links to. */
export function progressDrawn(claim: SnapshotClaim | undefined): claim is SnapshotClaim {
  return !!claim && ((!!claim.active && !claim.active.human) || (claim.progress ?? []).length > 0 || !!workWords(claim.work))
}

export function ProgressNotes({ claim, now }: { claim: SnapshotClaim | undefined; now: number }) {
  const notes = claim?.progress ?? []
  const work = workWords(claim?.work)
  if (!progressDrawn(claim)) return null
  return (
    <Panel
      title={
        <>
          Progress
          {notes.length > 0 && (
            <>
              <span className="sr-only">, </span>
              <Count n={`${notes.length} newest`} testid="progress-count" />
            </>
          )}
        </>
      }
      icon={<Progress size={14} />}
      note={
        (claim.progress_count ?? 0) > notes.length ? (
          <span data-testid="progress-all" title="The claims’ events hold every note">
            All {claim.progress_count}
          </span>
        ) : undefined
      }
      id="progress"
      testid="progress-block"
    >
      {notes.length > 0 ? (
        <ol className={s.notes} aria-label="Progress notes, newest first">
          {notes.map((n) => (
            <li key={`${n.claim}:${n.at}`} data-testid="progress-note">
              {n.quiet_until ? <Clock size={14} aria-hidden="true" className={s.icon} /> : <Progress size={14} aria-hidden="true" className={s.icon} />}
              <span className={s.text}>
                {n.quiet_until ? (
                  <span data-testid="progress-quiet" title={dateTime(n.quiet_until)}>
                    Quiet until {dayClock(n.quiet_until, now)}:{' '}
                  </span>
                ) : null}
                {n.note}
                {n.truncated ? <span title="Cut here; the claim’s events hold it whole">…</span> : null}
              </span>
              <time dateTime={new Date(n.at).toISOString()} title={dateTime(n.at)}>
                {ago(n.at, now)}
              </time>
              {n.work && workWords(n.work) ? (
                <span className={s.noteWork} data-testid="progress-note-work">
                  {workWords(n.work)}
                </span>
              ) : null}
            </li>
          ))}
        </ol>
      ) : (
        <p className={s.empty} data-testid="progress-none">
          {claim.active?.actor ?? 'The holder'} has reported no progress yet.
        </p>
      )}
      {/* Each note says where the work was (ticket-3.html); the foot keeps a pointer no note shows, one newer than the newest note's. */}
      {work && work !== workWords(notes[0]?.work) ? (
        <p className={s.work} data-testid="progress-work">
          <span className={s.workLabel}>Work</span> {work}
        </p>
      ) : null}
    </Panel>
  )
}

/** The panel for ticket key, on the claim block the claim line reads. */
export function ProgressPanel({ ticket, now }: { ticket: string; now: number }) {
  const claim = useClaim(ticket)
  return <ProgressNotes claim={claim.data} now={now} />
}
