// Where the old text may still be after a redaction (BAT-32): in the places
// the plan offered and nobody ticked, in the database's own files, for as
// long as the server's old_text says, and in every copy made before it. The words say who can do something about it: a
// person who runs this server, who alone sees Server admin and its command.
// Nothing here says the text is gone from the file: at the answer it never
// is, and only a count of 0 (not_cleared) says so later, in Server admin.
import { Link } from 'react-router'
import type { components } from '../api/schema'
import { dayClock } from '../lib/format'
import s from './RedactDialog.module.css'

type Old = components['schemas']['RedactionOldText']
type State = Old['state']

/** Before Redact, in one sentence or two: what becomes of the old text in the database's files. */
export function oldTextBefore(state: State, runsServer: boolean): string {
  switch (state) {
    case 'soon':
      return 'Baton clears what you redact from its database file too, usually within a minute; whoever saves at that moment waits a little.'
    case 'by_hand':
      return `Baton’s database file is too large to clear while people work: it keeps what you redact until ${runsServer ? 'you stop the server and run the command that Server admin then shows' : 'a person who runs this server clears it'}.`
    case 'no_space':
      return `The disk has too little room to clear Baton’s database file: it keeps what you redact until ${runsServer ? 'you make room; once you redact, Server admin says how much' : 'a person who runs this server makes room'}.`
    case 'failing':
      return `Clearing Baton’s database file fails at present: it keeps what you redact until a later try succeeds or ${runsServer ? 'you clear it yourself; once you redact, Server admin shows how' : 'a person who runs this server clears it'}.`
    case 'server':
      return `PostgreSQL’s own files may keep what you redact for a time that Baton can’t see or shorten. ${shortenPostgres(runsServer)}`
  }
}

// Not "clear": what the README gives leaves the text in the log until PostgreSQL writes over it.
const shortenPostgres = (runsServer: boolean) => (runsServer ? 'Baton’s README says how you can, under Security notes.' : 'A person who runs this server can shorten it.')

/** After it: each place that may still hold the old text, and what to do there; first the left places in Baton that the plan offered and nobody ticked. */
export function StillHeld({ left, old, runsServer }: { left: number; old: Old; runsServer: boolean }) {
  const { state } = old
  const admin = <Link to="/admin#workspaces">Server admin</Link>
  return (
    <>
      <h3 className={s.sub}>Where it may still be</h3>
      <ul className={s.places} data-testid="redact-still">
        {left > 0 && (
          <li>
            <span className={s.w}>
              <b>{left === 1 ? '1 place in Baton left as it is' : `${left} places in Baton left as they are`}</b>
              {left === 1 ? ': it may still show the same words, and has to be redacted on its own.' : ': they may still show the same words, and each has to be redacted on its own.'}
            </span>
          </li>
        )}
        <li>
          <span className={s.w}>
            <b>{state === 'server' ? 'PostgreSQL’s own files' : 'Baton’s database file'}</b>
            {': '}
            {state === 'soon' && <>cleared on its own, usually within a minute.{runsServer && <> {admin} says when none is left.</>}</>}
            {state === 'by_hand' &&
              (runsServer ? (
                <>too large to clear while people work. Stop the server and run the command that {admin} shows.</>
              ) : (
                'too large to clear while people work. Ask a person who runs this server to clear it; Server admin shows them how.'
              ))}
            {state === 'no_space' &&
              (runsServer ? (
                <>the disk has too little room to clear it. Make the room that {admin} names; Baton then clears it on its own.</>
              ) : (
                'the disk has too little room to clear it. Ask a person who runs this server to make room; Baton then clears it on its own.'
              ))}
            {state === 'failing' && (
              <>
                clearing it has failed{old.failing_since ? ` since ${dayClock(old.failing_since, Date.now())}` : ''}. Baton goes on trying;{' '}
                {runsServer ? <>{admin} shows how to clear it yourself.</> : 'a person who runs this server can clear it, and Server admin shows them how.'}
              </>
            )}
            {state === 'server' && `for a time that Baton can’t see or shorten. ${shortenPostgres(runsServer)}`}
          </span>
        </li>
        <li>
          <span className={s.w}>
            <b>Backups and other copies made before this</b>: change a password or key that leaked, and have old backups deleted.
          </span>
        </li>
      </ul>
    </>
  )
}
