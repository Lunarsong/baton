// A project's steps folded while it is built (BAT-241, BAT-D111, BAT-D113): the plan's fold row
// (how many steps are folded, Open all, Close all and the person's own mode), each step's chevron,
// and the line its closed tickets fold into. lib/stepFold holds the rules.
import { Fragment, useId, useState } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { useConfig } from '../../api/queries'
import { problemOf } from '../../components/ProblemNotice'
import { CategoryShape, Chevron, ChevronDown, ChevronUp } from '../../icons'
import { problemText } from '../../lib/problem'
import { closedLine, closedReason, foldMode, modeChosen, openAll, replacedBy, stepOpen, toggleStep, type FoldChoices, type FoldMode } from '../../lib/stepFold'
import type { ArcChild } from '../../lib/arcPage'
import { useSession } from '../../session'
import { Key } from '../../ui/Key'
import s from './ArcPage.module.css'

const storeKey = (who: string | undefined, arc: string) => `baton.steps:${who ?? ''}:${arc}`

function readChoices(key: string): FoldChoices {
  try {
    const v = JSON.parse(sessionStorage.getItem(key) ?? '{}') as { steps?: unknown; all?: unknown } | null
    const steps = v && v.steps && typeof v.steps === 'object' ? (v.steps as Record<string, boolean>) : {}
    return typeof v?.all === 'boolean' ? { steps, all: v.all } : { steps }
  } catch {
    return { steps: {} }
  }
}

/**
 * The tab session's fold choices (sessionStorage), per viewer and project: each step's own toggle, and Open all
 * or Close all until a mode is chosen; a step with neither follows the mode's rule, read on every render. A
 * #step- link opens its step.
 */
export function useStepOpen(arc: string, who: string | undefined, linked: string | undefined) {
  const key = storeKey(who, arc)
  const [choices, setChoices] = useState<FoldChoices>(() => {
    const got = readChoices(key)
    return linked ? toggleStep(got, linked, true) : got
  })
  const save = (next: FoldChoices) => {
    setChoices(next)
    try {
      sessionStorage.setItem(key, JSON.stringify(next))
    } catch {
      // A tab without storage keeps the choice until it closes.
    }
  }
  return {
    open: (id: string, folds: boolean) => stepOpen(choices, id, folds),
    setOpen: (id: string, open: boolean) => save(toggleStep(choices, id, open)),
    setAll: (open: boolean) => save(openAll(open)),
    modeChosen: () => save(modeChosen(choices)),
  }
}

/** The mode in force for this viewer here, and a save of their own choice through me.update. Choosing the workspace's mode follows it again. */
export function useFoldMode(ws: string) {
  const { me, refresh } = useSession()
  const cfg = useConfig(ws).data?.config
  const [chosen, setChosen] = useState<FoldMode>()
  const [error, setError] = useState<string>()
  const own = me?.person.fold_steps
  const workspace = foldMode(undefined, cfg?.fold_steps)
  const mode = chosen ?? foldMode(own, cfg?.fold_steps)
  async function choose(m: FoldMode) {
    const p = me?.person
    if (m === mode || !p) return
    setChosen(m)
    setError(undefined)
    try {
      await call(() => api.PATCH('/v1/me', { body: { expected_version: p.version, fold_steps: m === workspace ? 'workspace' : m } }))
      await refresh()
      setChosen((c) => (c === m ? undefined : c))
    } catch (e) {
      // The saved mode shows again, and the session is read again so the next save has its version.
      setChosen(undefined)
      const why = e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail
      setError(`${MODE_WORDS[m]} could not be saved, so the saved fold shows.${why ? ` ${why}` : ''}`)
      void refresh()
    }
  }
  return { mode, workspace, choose, error }
}

const MODE_WORDS: Record<FoldMode, string> = { finished: 'Finished', all_but_active: 'All but active' }

/** The plan's fold row: "2 of 6 steps folded", Open all, Close all, and which steps fold for this viewer, the workspace's default marked. */
export function FoldRow({ folded, steps, mode, workspace, onAll, onMode, error }: { folded: number; steps: number; mode: FoldMode; workspace: FoldMode; onAll: (open: boolean) => void; onMode: (m: FoldMode) => void; error?: string }) {
  const note = useId()
  return (
    <div className={s.foldRow} data-testid="arc-fold-row">
      <div className={s.foldModes} role="group" aria-label="Fold" data-testid="arc-fold-mode">
        <span>Fold:</span>
        {(['finished', 'all_but_active'] as const).map((m, i) => (
          <Fragment key={m}>
            {i > 0 && <span aria-hidden="true">|</span>}
            <button type="button" className={s.foldMode} aria-pressed={mode === m} aria-describedby={m === workspace ? note : undefined} onClick={() => onMode(m)} data-testid={`arc-fold-${m}`}>
              {MODE_WORDS[m]}
              {m === workspace && <span className={s.foldDefault}> (default)</span>}
            </button>
          </Fragment>
        ))}
        <span id={note} className="sr-only">
          The workspace’s default fold
        </span>
      </div>
      <span className={s.foldCount}>
        <span className={s.muted} data-testid="arc-folded-count">
          {folded} of {steps} steps folded
        </span>
        <button type="button" className={s.foldAll} onClick={() => onAll(true)} data-testid="arc-open-all">
          Open all
        </button>
        <button type="button" className={s.foldAll} onClick={() => onAll(false)} data-testid="arc-close-all">
          Close all
        </button>
      </span>
      {error && (
        <p className={s.foldError} role="alert" data-testid="arc-fold-error">
          {error}
        </p>
      )}
    </div>
  )
}

/** A step's chevron, in its heading: shows or hides its tickets. */
export function FoldButton({ n, text, open, controls, onToggle }: { n: number; text: string; open: boolean; controls: string; onToggle: () => void }) {
  return (
    <button type="button" className={s.foldButton} aria-expanded={open} aria-controls={controls} aria-label={`Step ${n}, ${text}: ${open ? 'hide' : 'show'} its tickets`} onClick={onToggle} data-testid="arc-step-fold">
      {open ? <ChevronUp size={16} /> : <ChevronDown size={16} />}
    </button>
  )
}

/**
 * A step's closed tickets folded into one line at its foot, "3 closed as won't fix"; opened, each follows with its
 * reason and what replaced it (link.list, read when the line opens).
 */
export function ClosedFold({ id, closed, label, required }: { id: string; closed: readonly ArcChild[]; label: (state: string) => string; required: (state: string) => readonly string[] }) {
  const [open, setOpen] = useState(false)
  const sig = closed.map((c) => c.key).join(',')
  const links = useApi(open && sig ? `arc.closed.links:${sig}` : null, async () => {
    const got = await Promise.all(closed.map((c) => call(() => api.GET('/v1/tickets/{key}/links', { params: { path: { key: c.key } } })).catch(() => undefined)))
    return new Map(closed.map((c, i) => [c.key, replacedBy(got[i]?.links ?? [])] as const))
  })
  const listId = `step-closed-${id}`
  return (
    <>
      <li className={s.closedLine}>
        <button type="button" className={s.closedToggle} aria-expanded={open} aria-controls={listId} onClick={() => setOpen(!open)} data-testid="arc-closed-fold">
          {open ? <ChevronDown size={14} /> : <Chevron size={14} />}
          {closedLine(closed, label)}
        </button>
      </li>
      {open && (
        <li id={listId} className={s.closedList}>
          <ul className={s.children}>
            {closed.map((c) => {
              const by = links.data?.get(c.key)
              const why = closedReason(c.closedFields, required(c.state))
              return (
                <li key={c.key} className={s.child} data-testid="arc-closed-child" data-key={c.key}>
                  <CategoryShape category={c.category} />
                  <Key>{c.key}</Key>
                  <span className={s.childTitle}>
                    <Link to={`/t/${c.key}`}>{c.title}</Link>
                    {(by || why) && (
                      <span className={s.sub} data-testid="arc-closed-why">
                        {by && (
                          <>
                            Replaced by <Link to={`/t/${by}`} className={s.replacedBy}>{by}</Link>
                            {why ? ' · ' : ''}
                          </>
                        )}
                        {why}
                      </span>
                    )}
                  </span>
                  <span className={s.childState}>{label(c.state)}</span>
                </li>
              )
            })}
          </ul>
        </li>
      )}
    </>
  )
}
