// Where the old text may still be after a redaction (BAT-32): in the places
// the plan offered and nobody ticked, in a lint rule made of the same words, in the database's own files, for as
// long as the server's old_text says, and in every copy made before it. The words say who can do something about it: a
// person who runs this server, who alone sees Server admin and its command.
// Nothing here says the text is gone from the file: at the answer it never
// is, and only a count of 0 (not_cleared) says so later: in Server admin, and
// on Lint by its line's going.
import { Fragment, useEffect } from 'react'
import { Link } from 'react-router'
import { api, call } from '../api/client'
import type { components } from '../api/schema'
import { useApi } from '../api/useApi'
import { dayClock, plural } from '../lib/format'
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

/** Why the old text is still in the file, or for how long yet, and who can do what about it: after "Baton’s database file: ". */
function FileHolds({ old, runsServer }: { old: Old; runsServer: boolean }) {
  const admin = <Link to="/admin#workspaces">Server admin</Link>
  switch (old.state) {
    case 'soon':
      return <>Baton clears it on its own, usually within a minute.{runsServer && <> {admin} says when none is left.</>}</>
    case 'by_hand':
      return runsServer ? (
        <>too large to clear while people work. Stop the server and run the command that {admin} shows.</>
      ) : (
        'too large to clear while people work. Ask a person who runs this server to clear it; Server admin shows them how.'
      )
    case 'no_space':
      return runsServer ? (
        <>the disk has too little room to clear it. Make the room that {admin} names; Baton then clears it on its own.</>
      ) : (
        'the disk has too little room to clear it. Ask a person who runs this server to make room; Baton then clears it on its own.'
      )
    case 'failing':
      return (
        <>
          clearing it has failed{old.failing_since ? ` since ${dayClock(old.failing_since, Date.now())}` : ''}. Baton goes on trying;{' '}
          {runsServer ? <>{admin} shows how to clear it yourself.</> : 'a person who runs this server can clear it, and Server admin shows them how.'}
        </>
      )
    case 'server':
      return `for a time that Baton can’t see or shorten. ${shortenPostgres(runsServer)}`
  }
}

interface Count {
  not_cleared?: number
  rule_edits?: number
}

/** What is still in the file: the old text of redactions, and that of rules and allowed texts edited since theirs was cleared. */
export function whatHolds({ not_cleared = 0, rule_edits = 0 }: Count): string {
  const redactions = not_cleared > rule_edits && plural(not_cleared - rule_edits, 'redaction')
  return `old text of ${[redactions, rule_edits > 0 && 'edited lint rules or allowed texts'].filter(Boolean).join(' and ')}`
}

/** What is said too while only edits wait and somebody has to do something for it: each edit counts, whatever the rule held. */
export const canWait = ({ not_cleared = 0, rule_edits = 0 }: Count) => (rule_edits > 0 && rule_edits === not_cleared ? 'Baton can’t tell whether it held redacted words: if it didn’t, this can wait.' : '')

/** How often the figure is read again while some redactions wait. */
const AGAIN_MS = 15_000

/** The figure's key, to read it again after an edit of a lint rule. */
export const oldTextKey = (ws: string) => `workspace.storage:${ws}`

/** Lint's one line for a workspace's admin, who may not see Server admin: how many redactions' old text is still in the file. Nothing once it is out, nor on PostgreSQL, where nobody can tell. */
export function OldTextLine({ ws, runsServer }: { ws: string; runsServer: boolean }) {
  const { data, reload } = useApi(oldTextKey(ws), () => call(() => api.GET('/v1/workspaces/{ws}/storage', { params: { path: { ws } } })))
  const n = data?.old_text.not_cleared ?? 0
  useEffect(() => {
    if (n === 0) return
    const t = setInterval(() => void reload(), AGAIN_MS)
    return () => clearInterval(t)
  }, [n, reload])
  if (!data || n === 0) return null
  return (
    <p className={s.stillLine} data-testid="lint-old-text">
      The {whatHolds(data.old_text)} is still in Baton’s database file: <FileHolds old={data.old_text} runsServer={runsServer} />
      {data.old_text.state !== 'soon' && canWait(data.old_text) && ` ${canWait(data.old_text)}`}
    </p>
  )
}

/** After it: each place that may still hold the old text, and what to do there; first the left places in Baton that the plan offered and nobody ticked, and the lint rules made of the words. */
export function StillHeld({ ws, left, rules = [], ruleCount = 0, old, runsServer, onLeave }: { ws: string; left: number; rules?: string[]; ruleCount?: number; old: Old; runsServer: boolean; onLeave: () => void }) {
  const more = ruleCount - rules.length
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
        {rules.length > 0 && (
          <li data-testid="redact-rules">
            <span className={s.w}>
              <b>{ruleCount === 1 ? 'The lint rule' : 'The lint rules'}</b>{' '}
              {rules.map((r, i) => (
                <Fragment key={r}>
                  {i > 0 && (i === rules.length - 1 && more === 0 ? ' and ' : ', ')}
                  <Link to={`/w/${ws}/admin/lint#rule-${r}`} onClick={onLeave}>
                    {r}
                  </Link>
                </Fragment>
              ))}
              {more > 0 && ` and ${more} more`}
              {ruleCount === 1 ? ': its pattern holds some words of the text you redacted. If they have to go too, edit the rule: a removed rule keeps its pattern. The rule’s history keeps only a code made from the old pattern, which shows no word but can confirm a guess.' : ': their patterns hold some words of the text you redacted. If they have to go too, edit the rules: a removed rule keeps its pattern. The rules’ history keeps only a code made from each old pattern, which shows no word but can confirm a guess.'}
            </span>
          </li>
        )}
        <li>
          <span className={s.w}>
            <b>{old.state === 'server' ? 'PostgreSQL’s own files' : 'Baton’s database file'}</b>
            {': '}
            <FileHolds old={old} runsServer={runsServer} />
            {!runsServer && old.state !== 'server' && (
              <>
                {' '}
                Until then,{' '}
                <Link to={`/w/${ws}/admin/lint`} onClick={onLeave}>
                  Lint
                </Link>{' '}
                says that it is still there.
              </>
            )}
          </span>
        </li>
        <li>
          <span className={s.w}>
            <b>Backups and other copies made before this{rules.length > 0 && `, or before you edit the ${ruleCount === 1 ? 'rule' : 'rules'}`}</b>: change a password or key that leaked, and have old backups deleted.
          </span>
        </li>
      </ul>
    </>
  )
}
