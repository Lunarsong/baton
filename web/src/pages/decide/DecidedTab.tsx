// Decide's Decided tab (ruling R104, built under R121b): the decisions
// answered, applied by default or withdrawn, newest first, within the
// page's workspace and filters, each with its answer exactly as given and
// who gave it, its question a link to its page, in one panel as
// decision-phone.html's Decided tab draws it. It is three reads of
// decision.list, one per state, merged; a row carries no answer, so each
// row's card is read for it, a few at a time.
import { useEffect, useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { getDecision, useDecisionList, type DecisionListQuery } from '../../api/queries'
import type { DecisionRow, DecisionView } from '../../api/types'
import { cutText } from '../../lib/decisions'
import { actorLine, actorShort, ago, dateTime } from '../../lib/format'
import { agentsOwn } from '../../lib/ownRecords'
import { afterRedaction, useRedactions } from '../../lib/redacted'
import { EmptyState } from '../../ui/EmptyState'
import { ErrorState } from '../../ui/ErrorState'
import { Key } from '../../ui/Key'
import { MetaLine } from '../../ui/MetaLine'
import { Skeleton } from '../../ui/Skeleton'
import { AnswerQuote, StateBadge } from './Answer'
import s from './Decide.module.css'

/** How many of the newest the tab shows. */
export const DECIDED_MAX = 20

/** The newest first, by when each was asked (decision.list's own order), at most max. */
export function newestDecided<T extends Pick<DecisionRow, 'key' | 'raised_at'>>(lists: readonly (readonly T[] | undefined)[], max = DECIDED_MAX): T[] {
  return lists
    .flatMap((l) => l ?? [])
    .sort((a, b) => b.raised_at - a.raised_at || b.key.localeCompare(a.key, undefined, { numeric: true }))
    .slice(0, max)
}

export function DecidedTab({ filters, now }: { filters: Pick<DecisionListQuery, 'workspace' | 'urgency' | 'kind'>; now: number }) {
  const base = { ...filters, limit: DECIDED_MAX }
  const answered = useDecisionList({ ...base, state: 'answered' })
  const defaulted = useDecisionList({ ...base, state: 'defaulted' })
  const withdrawn = useDecisionList({ ...base, state: 'withdrawn' })
  const reads = [answered, defaulted, withdrawn]
  const known = reads.every((r) => r.data !== undefined)
  const failed = reads.find((r) => r.error)?.error
  const rows = useMemo(() => newestDecided([answered.data?.decisions ?? undefined, defaulted.data?.decisions ?? undefined, withdrawn.data?.decisions ?? undefined]), [answered.data, defaulted.data, withdrawn.data])
  const total = reads.reduce((n, r) => n + (r.data?.total ?? 0), 0)
  const cards = useCards(rows)

  if (failed && !known) return <ErrorState inline error={failed} what="The decided decisions" title="The decided decisions could not be read." onRetry={() => void Promise.all(reads.map((r) => r.reload()))} />
  if (!known) return <Skeleton kind="rows" what="Loading the decided decisions" />
  if (rows.length === 0)
    return (
      <EmptyState title="Nothing decided yet." testid="decided-empty">
        Answered decisions, defaults that applied and withdrawn decisions appear here, newest first.
      </EmptyState>
    )
  return (
    <>
      <ul className={s.dlist} data-testid="decided-rows" aria-label="Decided">
        {rows.map((r) => (
          <DecidedRow key={r.key} r={r} d={cards[r.key]} now={now} />
        ))}
      </ul>
      {total > rows.length && (
        <p className={s.more}>
          The newest {rows.length} of {total}. Search to find an older one.
        </p>
      )}
    </>
  )
}

/**
 * A decided row (.ditem): the question, a link to its page; its state; its
 * facts; then the answer as given and who gave it, or who withdrew it.
 */
function DecidedRow({ r, d, now }: { r: DecisionRow; d: DecisionView | null | undefined; now: number }) {
  const eff = d?.effective_answer
  // The row says so only until it is settled; the decision, for good.
  const own = !!r.own_record || (!!d && agentsOwn(d))
  return (
    <li className={s.ditem} data-testid="decided-row" data-key={r.key} data-state={r.state}>
      <Link to={`/d/${r.key}`} className={s.ditemQ}>
        <Key>{r.key}</Key>
        {d?.question ?? cutText(r.question, r.truncated)}
      </Link>
      <div>
        <StateBadge state={r.state} pending={r.ratification === 'pending'} own={own} />
      </div>
      <MetaLine className={s.decMeta}>
        {r.workspace}
        {r.kind}
        <span>
          {own ? 'decided by' : 'asked by'} {r.raised_by}, {ago(r.raised_at, now)}
        </span>
      </MetaLine>
      {d === undefined ? (
        <span className={s.decMeta}>Reading its answer…</span>
      ) : d === null ? (
        <span className={s.decMeta}>Its answer could not be read; its page shows it.</span>
      ) : r.state === 'withdrawn' ? (
        <span className={s.decMeta} data-testid="decided-withdrawn" title={actorLine(d.changed.by)}>
          Withdrawn by {actorShort(d.changed.by)} · <span className={s.nowrap}>{dateTime(d.changed.at)}</span>
        </span>
      ) : eff ? (
        <AnswerQuote a={eff} options={d.options} compact testid="decided-answer" record={own} />
      ) : null}
    </li>
  )
}

/**
 * Each row's card (view=card), read once, a few at a time: its answer in
 * force and who gave it; null where it could not be read.
 */
function useCards(rows: DecisionRow[]): Record<string, DecisionView | null> {
  const [got, setGot] = useState<Record<string, DecisionView | null>>({})
  const asked = useRef(new Map<string, string>())
  const mounted = useRef(true)
  useEffect(
    () => () => {
      mounted.current = false
    },
    [],
  )
  // A row read again at a newer version is read again (an override, a ratification).
  // So is one that says it was redacted, which leaves its version as it was,
  // after each redaction: this one may be of it again.
  const redactions = useRedactions()
  const at = (r: DecisionRow) => `${r.key}@${r.version}${r.redacted ? `:${redactions}` : ''}`
  const sig = rows.map(at).join(',')
  useEffect(() => {
    const todo = rows.filter((r) => asked.current.get(r.key) !== at(r))
    for (const r of todo) asked.current.set(r.key, at(r))
    let next = 0
    const one = async () => {
      while (next < todo.length) {
        const k = todo[next++].key
        const d = await afterRedaction(() => getDecision(k, true)).then(
          (x) => x.decision,
          () => null,
        )
        if (mounted.current) setGot((g) => ({ ...g, [k]: d }))
      }
    }
    void Promise.all(Array.from({ length: 4 }, one))
    // sig stands for the rows' keys, versions and marks.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sig])
  return got
}
