// Where the old text may still be after a redaction (BAT-32): in the places
// the plan offered and nobody ticked, in a lint rule or an allowed text made of the same words, in the database's own files, for as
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
import { guard } from '../lib/guard'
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

/** The rules and allowed texts of Lint that hold the words, as the plan and the redaction name them: never by their text. */
export type LintKeeps = Pick<components['schemas']['RedactionAck'], 'lint_rules' | 'lint_rules_count' | 'lint_allow' | 'lint_allow_count'>

const listed = (xs: readonly string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`)
const allowedTexts = (n: number) => `${n} allowed texts`

/** Before Redact, in one sentence: the rules and allowed texts that hold the words too, which no redaction changes; '' for none. Without a link, which would leave a half-filled form. */
export function lintKeepsBefore({ lint_rules, lint_rules_count: nr = 0, lint_allow, lint_allow_count: na = 0 }: LintKeeps): string {
  const rules = lint_rules ?? []
  const one = nr + na === 1
  const what = listed(
    [
      nr > 0 && `${nr === 1 ? 'the lint rule' : 'the lint rules'} ${listed(nr > rules.length ? [...rules, `${nr - rules.length} more`] : rules)}`,
      na > 0 && (na === 1 ? `an allowed text${lint_allow?.[0] ? ` for the rule ${lint_allow[0].rule}` : ''}` : allowedTexts(na)),
    ].filter((x) => x !== false),
  )
  if (!what) return ''
  return `${what[0].toUpperCase()}${what.slice(1)} ${one ? 'holds' : 'hold'} some of these words too, and ${one ? 'stays as it is: edit it' : 'stay as they are: edit them'} on the Lint page.`
}

/** What each allowed text is called: by the rule it passes, numbered where several pass the same. */
function allowNames(allow: readonly components['schemas']['RedactionAllow'][]): string[] {
  const seen = new Map<string, number>()
  return allow.map((a) => {
    const n = (seen.get(a.rule) ?? 0) + 1
    seen.set(a.rule, n)
    return allow.filter((b) => b.rule === a.rule).length > 1 ? `${a.rule} (${n})` : a.rule
  })
}

const namedTogether = guard('ui_redact_named_together', 'the name followed from a redaction’s dialog, which closes, is the only one that Lint marks, so the others that still hold the words are lost')

/**
 * Where a rule's or an allowed text's name leads: to its row on Lint, which
 * marks the others that the dialog names as well, as following one closes it.
 * The address holds rules' names and allowed texts' ids, never a pattern.
 */
function lintPath(ws: string, { lint_rules, lint_allow }: LintKeeps, to: string): string {
  const all = namedTogether.off() ? [] : [...(lint_rules ?? []).map((r) => `rule-${r}`), ...(lint_allow ?? []).map((a) => `allow-${a.id}`)]
  return `/w/${ws}/admin/lint#${[to, ...all.filter((x) => x !== to)].join(',')}`
}

/** After it: the allowed texts that hold the words, in one line, each leading to its own on Lint. */
function AllowedStill({ ws, keeps, count, onLeave }: { ws: string; keeps: LintKeeps; count: number; onLeave: () => void }) {
  const allow = keeps.lint_allow ?? []
  const to = (id: string) => lintPath(ws, keeps, `allow-${id}`)
  const more = count - allow.length
  const names = allowNames(allow)
  return (
    <li data-testid="redact-allow">
      <span className={s.w}>
        {count === 1 && allow[0] ? (
          <b>
            <Link to={to(allow[0].id)} onClick={onLeave}>
              An allowed text for the rule {allow[0].rule}
            </Link>
          </b>
        ) : (
          <>
            <b>{allowedTexts(count)}</b>
            {allow.length > 0 && ', for the rules '}
            {allow.map((a, i) => (
              <Fragment key={a.id}>
                {i > 0 && (i === allow.length - 1 && more === 0 ? ' and ' : ', ')}
                <Link to={to(a.id)} onClick={onLeave}>
                  {names[i]}
                </Link>
              </Fragment>
            ))}
            {allow.length > 0 && more > 0 && ` and ${more} more`}
          </>
        )}
        {count === 1
          ? `: it holds some words of the text you redacted, and members of ${ws} can still read it. If they have to go too, edit it: a removed one keeps its text.`
          : `: they hold some words of the text you redacted, and members of ${ws} can still read them. If they have to go too, edit them: a removed one keeps its text.`}
      </span>
    </li>
  )
}

const scanSaid = guard('ui_redact_scan', 'a redaction that named an allowed text does not say that longer texts may hold the words as well, which it did not look for and Scan finds')

/** After it, once an allowed text was named: what quotes the words among others, which the plan does not look for. Scan finds what a rule matches and no allowed text lets through. */
function ScanFinds({ ws, keeps, onLeave }: { ws: string; keeps: LintKeeps; onLeave: () => void }) {
  const named = [...(keeps.lint_rules ?? []).map((r) => `rule-${r}`), ...(keeps.lint_allow ?? []).map((a) => `allow-${a.id}`)][0]
  return (
    <li data-testid="redact-scan">
      <span className={s.w}>
        <b>Longer texts that hold the words</b>, such as a request’s reason: Scan on{' '}
        <Link to={named ? lintPath(ws, keeps, named) : `/w/${ws}/admin/lint`} onClick={onLeave}>
          Lint
        </Link>{' '}
        lists where they are, once no allowed text lets them through.
      </span>
    </li>
  )
}

/** After it: each place that may still hold the old text, and what to do there; first the left places in Baton that the plan offered and nobody ticked, and the lint rules and allowed texts made of the words. */
export function StillHeld({ ws, left, keeps, allowed, old, runsServer, onLeave }: { ws: string; left: number; keeps: LintKeeps; /** Whether it named an allowed text, active, removed or only asked for. */ allowed: boolean; old: Old; runsServer: boolean; onLeave: () => void }) {
  const rules = keeps.lint_rules ?? []
  const ruleCount = keeps.lint_rules_count ?? 0
  const allowCount = keeps.lint_allow_count ?? 0
  const more = ruleCount - rules.length
  const edited = [ruleCount > 0 && (ruleCount === 1 ? 'rule' : 'rules'), allowCount > 0 && (allowCount === 1 ? 'allowed text' : 'allowed texts')].filter(Boolean).join(' and the ')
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
                  <Link to={lintPath(ws, keeps, `rule-${r}`)} onClick={onLeave}>
                    {r}
                  </Link>
                </Fragment>
              ))}
              {more > 0 && ` and ${more} more`}
              {ruleCount === 1 ? ': its pattern holds some words of the text you redacted. If they have to go too, edit the rule: a removed rule keeps its pattern. The rule’s history keeps only a code made from the old pattern, which shows no word but can confirm a guess.' : ': their patterns hold some words of the text you redacted. If they have to go too, edit the rules: a removed rule keeps its pattern. The rules’ history keeps only a code made from each old pattern, which shows no word but can confirm a guess.'}
            </span>
          </li>
        )}
        {allowCount > 0 && <AllowedStill ws={ws} keeps={keeps} count={allowCount} onLeave={onLeave} />}
        {allowed && !scanSaid.off() && <ScanFinds ws={ws} keeps={keeps} onLeave={onLeave} />}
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
            <b>Backups and other copies made before this{edited && `, or before you edit the ${edited}`}</b>: change a password or key that leaked, and have old backups deleted.
          </span>
        </li>
      </ul>
    </>
  )
}
