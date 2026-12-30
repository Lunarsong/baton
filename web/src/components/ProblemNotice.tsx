import type { ReactNode } from 'react'
import { ApiError, type ProblemDoc } from '../api/client'
import { fieldLabel } from '../lib/format'
import { ownWords, uiText, whoCanText } from '../lib/problem'
import { Alert } from '../ui/Alert'
import { Disclosure } from '../ui/Disclosure'
import s from './ProblemNotice.module.css'

/** One redaction-lint match (appendix D4): where, which rule, and the rewrite. */
interface LintMatch {
  field: string
  start: number
  end: number
  rule: string
  match?: string
  fix?: string
}

/**
 * A violation's field when it names a rule rather than a field, in words
 * (audit F08): never the code title-cased ("Wip").
 */
const ruleWords: Record<string, string> = {
  wip: 'WIP limit',
  waits: 'Open waits',
  no_open: 'Open entries',
  handoff: 'Hand-off',
}

/** A violation's field as people read it. */
export function violationLabel(field: string): string {
  return ruleWords[field] ?? fieldLabel(field)
}

/** The problem document behind an error, or one that says what went wrong. */
export function problemOf(e: unknown): ProblemDoc {
  if (e instanceof ApiError) return e.problem
  return {
    type: 'about:blank',
    title: 'Error',
    status: 0,
    code: 'internal',
    detail: e instanceof Error ? e.message : String(e),
    fix: 'Reload the page and try again.',
    retryable: false,
  }
}

/**
 * A refusal as people read it: what happened, the fix, who can do it
 * instead, and every violation. It is the kit's danger Alert (critique
 * C-11), so screen readers read it when it appears, and it looks like every
 * other notice. With brief, a step below says what to do (the composer's
 * host marks, R209): the notice is that one line, its matches under Details.
 */
export function ProblemNotice({ error, title, showDetail = true, action, brief }: { error: unknown; title?: string; showDetail?: boolean; action?: ReactNode; brief?: string }) {
  if (!error) return null
  const p = problemOf(error)
  // A violation that only repeats the detail, as a refusal of one broken
  // rule does, is not listed again.
  const violations = brief ? [] : (p.violations ?? []).filter((v) => (v.field || v.detail) && !(v.detail && v.detail === p.detail))
  const matches = Array.isArray(p.matches) ? (p.matches as LintMatch[]) : []
  const matchList = matches.length > 0 && (
    <ul className={s.violations} data-testid="lint-matches">
      {matches.map((m, i) => (
        <li key={i}>
          <code>{m.field}</code> characters {m.start} to {m.end}: {m.rule}
          {m.match ? <> (“{m.match}”)</> : null}
          {m.fix ? <>; {m.fix}</> : null}
        </li>
      ))}
    </ul>
  )
  return (
    <Alert tone="danger" role="alert" data-code={p.code} title={title} action={action}>
      <div className={s.body}>
        {/* A title that already says what the detail would ("2 problems;
            nothing was saved.") stands alone. */}
        {brief ? <p className={s.detail}>{brief}</p> : showDetail && <p className={s.detail}>{uiText(p.detail)}</p>}
        {violations.length > 0 && (
          <ul className={s.violations}>
            {violations.map((v, i) => (
              <li key={i}>
                {ownWords(v) ?? (
                  <>
                    {/* A focus's problems name their projects themselves; their fields are places in its body, now[1].at_least. */}
                    {v.field && p.code !== 'focus_invalid' && <strong>{violationLabel(v.field)}</strong>} {uiText(v.detail) || (v.type ? fieldLabel(v.type) : v.code)}
                  </>
                )}
              </li>
            ))}
          </ul>
        )}
        {!brief && matchList}
        {p.who_can && <p className={s.who}>Who can: {whoCanText(p.who_can)}</p>}
        {!brief && p.fix && <p className={s.fix}>{uiText(p.fix)}</p>}
        {/* The status and code, for a report or the API's documentation:
            behind Details, since people read the sentences above. */}
        <Disclosure compact plain flush summary="Details" className={s.code}>
          {brief && matchList}
          <code>
            {p.status ? `${p.status} ` : ''}
            {p.code}
          </code>
        </Disclosure>
      </div>
    </Alert>
  )
}
