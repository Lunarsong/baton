// Server admin on the database's own files (admin.storage's database;
// BAT-32): how many redactions' old text may still be there, and
// whether edited lint rules' is. While somebody
// has to do something for it to go, a notice says how many, why, and what:
// the command to run with the server stopped, or the room to make; and so
// when clearing it fails, which Baton goes on trying. Otherwise
// one quiet line. Only a count of 0 says that none is left; on PostgreSQL
// there is no count, since Baton cannot tell.
import { useEffect } from 'react'
import type { components } from '../api/schema'
import { canWait, whatHolds } from '../components/OldText'
import { Secret } from '../components/Secret'
import { bytesText } from '../lib/attachments'
import { dayClock } from '../lib/format'
import { Alert } from '../ui/Alert'
import f from './Forms.module.css'

type Figures = components['schemas']['DatabaseFigures']

/** How often the figures are read again while some redactions wait. */
const AGAIN_MS = 15_000

/** The quiet line: "Database 318 MB · no old text of redactions left in its file". */
export function databaseLine(d: Figures): string {
  if (d.old_text === 'server' || d.not_cleared === undefined) return 'PostgreSQL’s own files may keep redacted text for a time that Baton can’t see; Baton’s README says how to shorten it, under Security notes'
  const size = `Database ${bytesText(d.size_bytes ?? 0)}`
  if (d.not_cleared > 0) return `${size} · the ${whatHolds(d)} leaves its file on its own, usually within a minute`
  const next = { soon: '', by_hand: 'too large to clear the next while people work', no_space: 'too little room on the disk to clear the next', failing: 'clearing it failed when it was last tried' }[d.old_text]
  return [size, 'no old text of redactions left in its file', next].filter(Boolean).join(' · ')
}

/** "636 MB free on the disk that holds /srv/baton, 236 MB more than there is" */
const room = (d: Figures) => `${bytesText(d.need_bytes ?? 0)} free on the disk that holds ${d.folder}, ${bytesText((d.need_bytes ?? 0) - (d.free_bytes ?? 0))} more than there is`

export function DatabaseNote({ database: d, reload }: { database: Figures; reload: () => Promise<void> }) {
  const waiting = (d.not_cleared ?? 0) > 0
  const short = d.need_bytes !== undefined
  useEffect(() => {
    if (!waiting) return
    const t = setInterval(() => void reload(), AGAIN_MS)
    return () => clearInterval(t)
  }, [waiting, reload])
  if (!waiting || d.old_text === 'soon') {
    return (
      <p className={f.storeLine} data-testid="database-line">
        {databaseLine(d)}
      </p>
    )
  }
  const command = d.command && <Secret label="Command to clear it" value={d.command} oneLine testId="clear-command" />
  return (
    <Alert tone="warning" role="none" className={f.databaseOwed} testid="database-owed" title={`The ${whatHolds(d)} is still in the database file`}>
      {canWait(d) && <p>{canWait(d)}</p>}
      {d.old_text === 'by_hand' ? (
        <>
          <p>
            The file, {bytesText(d.size_bytes ?? 0)}, is too large to clear while people work. {short ? `First make room: clearing it needs ${room(d)}.` : 'Stop the server, run this on its computer, and start the server again.'}
          </p>
          {short && <p>Then stop the server, run this on its computer, and start the server again.</p>}
          {command}
        </>
      ) : d.old_text === 'failing' ? (
        <>
          <p>
            Clearing it has failed{d.failing_since ? ` since ${dayClock(d.failing_since, Date.now())}` : ''}. Baton goes on trying on its own, and the server’s log says why it fails.
          </p>
          <p>To clear it now, stop the server, run this on its computer, and start the server again.</p>
          {command}
        </>
      ) : (
        <p>Clearing it needs {room(d)}. Make room, and Baton clears it on its own about a minute later.</p>
      )}
    </Alert>
  )
}
