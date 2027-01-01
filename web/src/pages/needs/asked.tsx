// You asked's answered question (R241, ask-choices.html question 1 B):
// Accept acknowledges the answer with the question marker and, on a question
// ticket Ask made, closes the ticket as a second call (R243); Reply opens the
// ticket's composer as a note to the answer (R268); Reopen takes the question back to open
// when the answer did not answer. The ticket offers the same three under
// the answer to the viewer's question, while You asked offers them (R263).
// An open question's row offers them on its newest reply by someone else
// (R306): Accept marks the question answered with the reply, and Reopen
// sets the reply aside with the question marker.
import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import { getEntry, needsKeys, useConfig, useNeedsCounts, useNeedsSection } from '../../api/queries'
import type { Config, EntryRow, EntryView, OwedRow, Target } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice, problemOf } from '../../components/ProblemNotice'
import { ArrowRight, Check, Reply } from '../../icons'
import { fieldLabel } from '../../lib/format'
import { plainText } from '../../lib/markdown'
import { rowHref } from '../../lib/needs'
import { useWordsAtPress, type RowWords } from '../../lib/answerWords'
import { QuestionMoved } from '../../components/AnswerWords'
import { problemText } from '../../lib/problem'
import { newKey } from '../../lib/useSubmit'
import { categoryOf, stateLabel } from '../../lib/workflow'
import { useSession } from '../../session'
import { Button, ButtonLink } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import type { ComposerStart } from '../ticket/Composer'
import s from './Needs.module.css'

/** Where Accept moves a question ticket, with the reference field the answer fills; or why it stays open. */
export type CloseChoice = { to: string; ref?: string } | { why: string }

const fieldName = (need: string) => need.replace(/^fields\./, '')

/** A name in plain words, lower case: wont_fix_reason, "won’t fix reason". */
const plain = (name: string) => fieldLabel(name.replace(/-/g, '_')).toLowerCase()

/** A state as the toast names it: its config label, or its name in plain words ("won’t fix"). */
const stateWords = (cfg: Config | undefined, to: string) => (stateLabel(cfg, to) !== to ? stateLabel(cfg, to) : plain(to))

/**
 * What a move needs, in plain words with an article: "a merged revision";
 * a field named for the state it is needed by says only the rest, so
 * wont_fix_reason on the move to wont-fix is "a reason".
 */
function needWords(need: string, to: string): string {
  const words = plain(need === 'reason' ? 'reason' : fieldName(need))
  const state = plain(to) + ' '
  const rest = words.startsWith(state) ? words.slice(state.length) : words
  return `${/^[aeiou]/.test(rest) ? 'an' : 'a'} ${rest}`
}

/**
 * The move Accept makes on a question ticket (R243): to a finished state,
 * done before closed, that the asker may make needing nothing more; else
 * one needing only a reference field, which the accepted answer fills. A
 * move whose roles the asker holds none of is not theirs to make.
 */
export function closeChoice(targets: readonly Target[], cfg: Config | undefined, roles: readonly string[]): CloseChoice {
  const mine = targets.filter((t) => !t.roles?.length || t.roles.some((r) => roles.includes(r)))
  const finished = [...mine.filter((t) => categoryOf(cfg, t.to) === 'done'), ...mine.filter((t) => categoryOf(cfg, t.to) === 'closed')]
  if (!finished.length) return { why: 'its workflow has no move from here to a finished state that you may make' }
  const free = finished.find((t) => !t.needs?.length && !t.needs_one_of?.length)
  if (free) return { to: free.to }
  for (const t of finished) {
    const sets = t.needs_one_of?.length ? t.needs_one_of.map((set) => [...(t.needs ?? []), ...(set ?? [])]) : [t.needs ?? []]
    for (const set of sets) {
      if (set.length === 1 && set[0].startsWith('fields.') && cfg?.fields?.[fieldName(set[0])]?.type === 'reference') return { to: t.to, ref: fieldName(set[0]) }
    }
  }
  const t = finished[0]
  const needs = [...(t.needs ?? []), ...(t.needs_one_of?.[0] ?? [])].map((n) => needWords(n, t.to))
  const list = needs.length > 1 ? `${needs.slice(0, -1).join(', ')} and ${needs.at(-1)}` : needs[0]
  return { why: `its move to ${stateWords(cfg, t.to)} needs ${list}` }
}

/** What else the ticket holds open, in words; undefined when nothing does. */
function otherWork(cur: { waits?: { count: number }; items?: { count: number }; open_questions?: { id: string }[] | null; open_findings?: unknown[] | null } | undefined, question: string): string | undefined {
  const n = (x: number, one: string) => (x ? `${x} ${one}${x === 1 ? '' : 's'}` : '')
  const words = [
    n(cur?.waits?.count ?? 0, 'open wait'),
    n(cur?.items?.count ?? 0, 'open item'),
    n((cur?.open_questions ?? []).filter((q) => q.id !== question).length, 'other open question'),
    n((cur?.open_findings ?? []).length, 'open finding'),
  ].filter(Boolean)
  return words.length ? `it holds ${words.join(', ')}` : undefined
}

/** A You asked row that offers Accept, Reply and Reopen: a question of the viewer's, answered, with its answer. */
export function answeredAsk(r: OwedRow): boolean {
  return r.kind === 'question' && r.state === 'answered' && r.answer !== undefined
}

/**
 * A You asked row whose question is open with a reply (R306): its answer is
 * the newest reply by someone else. Its row offers Accept, which marks the
 * question answered with the reply, Reply and Reopen, which sets the reply
 * aside; the ticket's bars stay for answered questions.
 */
export function replyAsk(r: OwedRow): boolean {
  return r.kind === 'question' && r.state === 'open' && r.answer?.entry !== undefined
}

/** The answers on a ticket's stream to questions the viewer asked, each with its question's id (R263). */
export function myAnswered(rows: readonly EntryRow[], me: string): Map<string, string> {
  const m = new Map<string, string>()
  if (!me) return m
  for (const q of rows) if (q.type === 'question' && q.author === me && q.state === 'answered' && q.why?.reason === 'answered' && q.why.by) m.set(q.why.by, q.id)
  return m
}

/**
 * A ticket's answers to the viewer's questions, and the viewer's You asked
 * rows for them: needs.get's asked section, read while the stream holds
 * such an answer (R263), or while the Dashboard counts an answer waiting on the
 * viewer (the app bar's read, shared), since one older than the stream's
 * first page still waits (R277); a viewer with neither never reads it.
 * waiting: this ticket's rows that wait on the viewer, the bars (R277);
 * marks: each one's answer entry, the answers marked in the stream;
 * settled: whether both reads have answered, or need not be made, so the
 * stream knows which answers it draws whole.
 */
export function useAskedHere(rows: readonly EntryRow[], me: string, workspace: string | undefined, ticket = '') {
  const answers = useMemo(() => myAnswered(rows, me), [rows, me])
  const counts = useNeedsCounts(!!me)
  const on = answers.size > 0 || (counts.data?.answers ?? 0) > 0
  const asked = useNeedsSection(on ? 'asked' : null, workspace)
  const waiting = useMemo(() => waitingOn(asked.data?.rows ?? undefined, ticket), [asked.data, ticket])
  const marks = useMemo(() => waitingAnswers(waiting, answers), [waiting, answers])
  // The answers the stream has held so far; its first rows only seed them.
  // While another answer waits on the viewer the section's read is already
  // made, or under way, when the stream gains one (it arrives live, or a
  // question is marked answered), so it may lack it: gained and held by no
  // mark, it has the section read again, once. A read under way is
  // followed by another (useApi's refetch); one that this answer itself
  // asks for starts now, and holds it.
  const known = useRef({ ids: new Set<string>(), rows: 0, on: false })
  const { reload } = asked
  useEffect(() => {
    const k = known.current
    const before = k.on
    k.on = on
    const gained = [...answers.keys()].filter((a) => !k.ids.has(a))
    for (const a of gained) k.ids.add(a)
    if (k.rows === 0) k.rows = rows.length
    else if (before && gained.some((a) => !marks.has(a))) void reload()
  }, [on, answers, marks, rows.length, reload])
  const read = (x: { data?: unknown; error?: unknown }) => x.data !== undefined || x.error !== undefined
  const settled = !me || (read(counts) && (!on || read(asked)))
  return { answers, asked, waiting, marks, settled }
}

/** A ticket's You asked rows that wait on the viewer (R277): answered, with the answer, until they accept, reply or reopen. */
export function waitingOn(asked: readonly OwedRow[] | undefined, ticket: string): OwedRow[] {
  return asked?.filter((r) => answeredAsk(r) && r.ticket === ticket) ?? []
}

/**
 * The answer entry each waiting row stands for (R277): the entry its
 * question's resolution names, else the stream's answer to its question;
 * a row with neither marks nothing.
 */
export function waitingAnswers(waiting: readonly OwedRow[], answers: ReadonlyMap<string, string>): Map<string, OwedRow> {
  const byQuestion = new Map([...answers].map(([a, q]) => [q, a]))
  const m = new Map<string, OwedRow>()
  for (const r of waiting) {
    const id = r.answer?.entry ?? byQuestion.get(r.object ?? '')
    if (id) m.set(id, r)
  }
  return m
}

/** How many bars show before "N more answers wait on you" (R277). */
export const BARS_SHOWN = 2

/** The bars shown, and the rest that "N more answers wait on you" opens (R277). */
export function barsOf<T>(rows: readonly T[]): { shown: T[]; rest: T[] } {
  return { shown: rows.slice(0, BARS_SHOWN), rest: rows.slice(BARS_SHOWN) }
}

/** "1 more answer waits on you", "2 more answers wait on you". */
export function moreWords(n: number): string {
  return n === 1 ? '1 more answer waits on you' : `${n} more answers wait on you`
}

/**
 * A question's first words, for the bar (R277): its first sentence when
 * that is short, else its words cut at a space before max, with an
 * ellipsis; cut says the words were already cut. The words are plain
 * text (R283): a cited picture reads "(picture)".
 */
export function firstWords(text: string, max = 80, cut = false): string {
  const words = plainText(text, { cut })
  const sentence = /^.*?[.?!](?=\s|$)/.exec(words)?.[0]
  if (sentence && sentence.length <= max) return sentence
  if (words.length <= max) return cut ? `${words}…` : words
  const at = words.lastIndexOf(' ', max)
  return `${words.slice(0, at > max / 2 ? at : max).replace(/[\s,;:.]+$/, '')}…`
}

/** The words a question's row on the Dashboard shows, and whose they are (BAT-325). */
export const askedWords = (r: OwedRow): RowWords => ({ question: r.object ?? '', read: r.correction ?? r.object ?? '', words: `${plainText(r.what, { cut: r.truncated })}${r.truncated ? '…' : ''}`, at: r.corrected ?? 0 })

/** The viewer's You asked row for a question on a ticket, while it offers Accept, Reply and Reopen (R263). */
export function askedRowOf(asked: readonly OwedRow[] | undefined, ticket: string, question: string): OwedRow | undefined {
  return asked?.find((r) => answeredAsk(r) && r.ticket === ticket && r.object === question)
}

/**
 * A Reply to an entry: a note that says what it answers, whose writer is
 * told of it (BAT-78). by is the writer's whole handle, which a row may
 * cut. Where no entry is known, the note names them instead, so their wait
 * wakes all the same.
 */
export function replyStart(to: ComposerStart['target'], by = to?.author): ComposerStart {
  if (!by) return { type: 'note' }
  return to ? { type: 'note', target: { ...to, author: by }, replyTo: by } : { type: 'note', body: `@${by} `, replyTo: by }
}

/** The asker's Reply to an answer, from You asked's row: to the answer's entry, by its own row where the stream holds it; the question stays answered (R268). */
export function askedReply(r: OwedRow, rows: readonly EntryRow[]): ComposerStart {
  const a = r.answer
  const row = rows.find((x) => x.id === a?.entry)
  return replyStart(row ?? (a?.entry ? { id: a.entry, type: 'answer', author: a.by, excerpt: a.text ?? '' } : undefined), a?.by)
}

/** An entry read whole, as a composer names what it answers. */
export function entryTarget(e: EntryView): NonNullable<ComposerStart['target']> {
  return { id: e.id, type: e.type, number: e.number, author: e.created?.by?.handle ?? '', excerpt: e.body.slice(0, 200), truncated: e.body.length > 200, correction: e.correction }
}

/** The answer that settled a question, whole: the entry the question's resolution names, read with entry.get; an open question's reply, by its entry. */
export async function readAnswer(ticket: string, question: string, reply?: string): Promise<EntryView | undefined> {
  if (reply) return getEntry(ticket, reply)
  const q = await getEntry(ticket, question)
  const id = q.resolution?.entry ?? q.answers?.at(-1)
  return id ? getEntry(ticket, id) : undefined
}

/** What Reopen does, naming who answered (R263), or on an open question who replied (R306). */
export function reopenWords(by: string | undefined, reply = false): string {
  const whom = by ? ` for ${by}` : ''
  return reply ? `The reply doesn’t settle it: your question stays open${whom}` : `The answer doesn’t settle it: your question opens again${whom}`
}

/**
 * Accept, Reply and Reopen on an answered question of the viewer's: on its
 * You asked row, and on its ticket under the answer. The ticket's bar
 * (onShow, R277) draws them full size, then Show answer; Accept is the
 * primary only where it holds the page's one primary (primary: the first
 * bar's), and a plain button everywhere else.
 */
export function AskedActions({ r, onChanged, onReply, onShow, primary, className }: { r: OwedRow; onChanged: () => void; onReply?: () => void; onShow?: () => void; primary?: boolean; className?: string }) {
  const size = onShow ? undefined : 'sm'
  const { membership } = useSession()
  const cfg = useConfig(r.question_ticket ? r.workspace : undefined).data?.config
  const toast = useToast()
  const [busy, setBusy] = useState<'accept' | 'reopen'>()
  const [error, setError] = useState<unknown>()
  const press = useWordsAtPress(askedWords(r))
  const reopenId = useId()
  const key = r.ticket ?? ''
  const id = r.object ?? ''
  // An open question's reply (R306): Accept marks the question answered with it.
  const reply = replyAsk(r) ? r.answer?.entry : undefined
  const who = r.answer?.by ? `${r.answer.by}’s ${reply ? 'reply' : 'answer'}` : 'the answer'
  const stays = (why: string): ReactNode => (
    <>
      You accepted {who}. <Link to={`/t/${key}`}>{key}</Link> stays open: {why}.
    </>
  )

  // The question ticket's close, after the marker: never undoing the Accept.
  async function close(): Promise<ReactNode> {
    try {
      const t = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key }, query: { view: 'current' } } }))
      const held = otherWork(t.current ?? undefined, id)
      if (held) return stays(held)
      const pick = closeChoice(t.next_transitions ?? [], cfg, membership(r.workspace)?.roles ?? [])
      if ('why' in pick) return stays(pick.why)
      const fields = pick.ref ? { [pick.ref]: reply ?? (await getEntry(key, id)).answers?.at(-1) } : undefined
      await call(() => api.POST('/v1/tickets/{key}/transition', { params: { path: { key } }, body: { to: pick.to, expected_version: t.ticket.version, idempotency_key: newKey(), ...(fields ? { fields } : {}) } }))
      return `You accepted ${who}, and ${key} is closed: ${stateWords(cfg, pick.to)}.`
    } catch (e) {
      return stays(e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail)
    }
  }

  async function accept() {
    setBusy('accept')
    setError(undefined)
    try {
      if (reply) {
        // The question answered with the reply, by its asker, which takes it out of You asked.
        const q = await getEntry(key, id)
        await call(() => api.POST('/v1/tickets/{key}/entries/{id}/state', { params: { path: { key, id } }, body: { state: 'answered', answer: reply, as_read: press.read, expected_version: q.version, idempotency_key: newKey() } as never }))
      } else await call(() => api.POST('/v1/read-markers', { body: { scope: 'question', workspace: r.workspace, entry: id, at: r.answer?.at ?? 0 } }))
    } catch (e) {
      if (!press.refused(e)) setError(e)
      setBusy(undefined)
      return
    }
    press.done()
    toast(r.question_ticket ? await close() : reply ? `You accepted ${who} as the answer on ${key}.` : `You accepted ${who} on ${key}.`, 'success')
    setBusy(undefined)
    invalidate(needsKeys.all)
    onChanged()
  }

  async function reopen() {
    setBusy('reopen')
    setError(undefined)
    try {
      if (reply) {
        // Already open: its question marker at the reply sets the reply aside until a newer one.
        await call(() => api.POST('/v1/read-markers', { body: { scope: 'question', workspace: r.workspace, entry: id, at: r.answer?.at ?? 0 } }))
        toast(`Your question on ${key} stays open.`, 'info')
        invalidate(needsKeys.all)
        onChanged()
        return
      }
      const q = await getEntry(key, id)
      await call(() => api.POST('/v1/tickets/{key}/entries/{id}/state', { params: { path: { key, id } }, body: { state: 'open', expected_version: q.version, idempotency_key: newKey() } as never }))
      toast(`Your question on ${key} is open again.`, 'info')
      invalidate(needsKeys.all)
      onChanged()
    } catch (e) {
      setError(e)
    } finally {
      setBusy(undefined)
    }
  }

  return (
    <div className={className ?? s.acts}>
      <Button size={size} variant={primary ? 'primary' : undefined} busy={busy === 'accept'} disabled={busy === 'reopen'} icon={<Check size={14} />} onClick={() => void accept()} data-testid="needs-accept">
        Accept<span className="sr-only">: {who} on {key}</span>
      </Button>
      {/* On the ticket, Reply opens the composer there, a note to the answer; on the Dashboard, it opens the ticket to do so. */}
      {onReply ? (
        <Button size={size} icon={<Reply size={14} />} onClick={onReply} data-testid="needs-reply">
          Reply<span className="sr-only">: {key}</span>
        </Button>
      ) : (
        <ButtonLink size={size} to={rowHref(r)} icon={<Reply size={14} />} data-testid="needs-reply">
          Reply<span className="sr-only">: {key}</span>
        </ButtonLink>
      )}
      <Button size={size} busy={busy === 'reopen'} disabled={busy === 'accept'} onClick={() => void reopen()} title={reopenWords(r.answer?.by, !!reply)} aria-describedby={reopenId} data-testid="needs-reopen">
        Reopen<span className="sr-only">: your question on {key}</span>
      </Button>
      {onShow && (
        <Button variant="ghost" icon={<ArrowRight size={14} />} onClick={onShow} data-testid="asked-show">
          Show answer<span className="sr-only">: {who} on {key}</span>
        </Button>
      )}
      <span id={reopenId} hidden>
        {reopenWords(r.answer?.by, !!reply)}
      </span>
      <QuestionMoved inRow moved={press.moved} then="Nothing is accepted yet: press Accept again if the reply answers that." />
      {error !== undefined && <ProblemNotice error={error} />}
    </div>
  )
}
