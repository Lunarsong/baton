// An entry's menu (slice 2a plan, section 6): the moves its state allows,
// from entry.get, offered to those its who_can names: Resolve (any
// writer, naming what resolved it: a web address, a revision or an entry),
// Decline (with a reason), Withdraw (its author), Supersede (naming a newer
// entry of the ticket) and, for a question's asker, accepting an answer.
// Others see who may make each move. The server decides; a refusal names
// who can.
import { useEffect, useState, type FormEvent } from 'react'
import { api, call } from '../../api/client'
import { entriesSince, getEntry, openQuestions } from '../../api/queries'
import type { DecisionBrief, EntryMove, EntryRow, EntryView } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { cap } from '../../lib/decisions'
import { aimedElsewhere, entryTitle, mayMake, moveCandidates, MOVE_LABELS, moveWhoText, questionsAnswered, TYPE_LABELS, type Candidate, type Viewer, wordsNow } from '../../lib/entries'
import { plainText } from '../../lib/markdown'
import { dayClock, limitText } from '../../lib/format'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { useDraft } from '../../lib/drafts'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { Picker } from '../../ui/Picker'
import { changeSays, heldWords, readId, rowWords, useWordsAtPress } from '../../lib/answerWords'
import { QuestionMoved } from '../../components/AnswerWords'
import { Select } from '../../ui/Select'
import { Spinner } from '../../ui/Spinner'
import { TextArea, TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { questionClosed } from './Composer'
import { EntryWhole } from './EntryWhole'
import s from './EntryMenu.module.css'

export interface EntryMenuProps {
  ticket: string
  row: EntryRow
  viewer: Viewer
  /** The stream's rows: a supersede names one newer than this entry. */
  rows: EntryRow[]
  onDone: () => void
  onClose: () => void
  /** Opens a correction of the entry (round 1, R1-17): offered to a writer, for any entry but a decision's. */
  onCorrect?: () => void
  /** Opened on one move (a finding's Resolve or Decline, the owner's report F3), when its state allows it. */
  start?: EntryMove['to']
  /** The ticket's open decisions that wait on the viewer: the viewer's own note offers its words to each card (R209, BAT-48). */
  decisions?: Pick<DecisionBrief, 'key' | 'question'>[]
  /** Opens a decision's card over the ticket with the note's words in its comment. */
  onAnswerDecision?: (key: string, words: string) => void
}

/** The picker id of a decision's item, apart from the moves'. */
const DECISION_ITEM = 'decision:'
/** The picker id of a This answers… item, apart from the moves'. */
const ANSWERS_ITEM = 'answers:'

export function EntryMenu({ ticket, row, viewer, rows, onDone, onClose, onCorrect, start, decisions = [], onAnswerDecision }: EntryMenuProps) {
  const toast = useToast()
  // The entry's whole id, to name it as evidence (round 1, R1-31).
  const copyId = async () => {
    try {
      await navigator.clipboard.writeText(row.id)
      toast(`Copied ${row.id}.`, 'success')
    } catch {
      toast(`Copy it from here: ${row.id}`, 'info')
    }
  }
  const [entry, setEntry] = useState<EntryView>()
  const [error, setError] = useState<unknown>()
  const [move, setMove] = useState<EntryMove>()
  // What may mark a question answered: every entry written since it, from
  // the server, whether or not the stream has loaded it (R209 item 2).
  const [since, setSince] = useState<EntryRow[]>()
  // The ticket's open questions, for This answers… (replies-mark.html view 4).
  const [asks, setAsks] = useState<EntryRow[]>()
  // The question whose words changed in the moment of This answers…, and how (BAT-326).
  const [moved, setMoved] = useState<{ says: string }>()
  const idem = useIdemKey()
  useEffect(() => {
    openQuestions(ticket).then(setAsks, () => setAsks([]))
    getEntry(ticket, row.id).then((e) => {
      setEntry(e)
      if ((e.moves ?? []).some((x) => x.to === 'answered')) entriesSince(ticket, row.id).then(setSince, () => setSince(rows))
      // A move asked for from the entry itself opens on its form, when the
      // state allows it and the viewer may make it; else the menu shows
      // the moves, with who may make each.
      const m = start ? (e.moves ?? []).find((x) => x.to === start) : undefined
      if (m && mayMake(m.who_can, viewer)) setMove(m)
    }, setError)
    // The viewer and the move asked for are fixed while the menu is open.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ticket, row.id])

  const moves = entry?.moves ?? []
  // A decision is answered on its card, never by a note: the viewer's own
  // note offers its words to each card waiting on them (R209, BAT-48).
  const answers = onAnswerDecision && entry && row.type === 'note' && row.author === viewer.handle ? decisions : []
  const title = entryTitle(row)
  // Whether the stream lists a newer entry to supersede it with (round 3, R3-35).
  const newerLoaded = !entry || moveCandidates('superseded', { id: entry.id, type: entry.type, state: entry.state, seq: entry.created?.seq ?? row.seq ?? 0, author: entry.created?.by?.handle ?? row.author ?? '' }, rows).length > 0
  // Mark answered… names what it takes, for the asker or the one asked
  // (replies-mark.html, views 1 and 6): the one asked's own entry since,
  // when they wrote one.
  const asker = row.author === viewer.handle
  const self: Candidate = { id: row.id, type: row.type, state: entry?.state ?? row.state, seq: entry?.created?.seq ?? row.seq ?? 0, author: entry?.created?.by?.handle ?? row.author ?? '', target: row.target }
  const offered = since && sinceQuestion(self, since, viewer.handle)
  // This answers…: the open questions this entry may mark answered, for
  // their asker or the one asked; the question's version is read on pick.
  const answering = entry && asks ? questionsAnswered(self, asks, viewer) : []
  const markAnswers = async (q: EntryRow) => {
    setMoved(undefined)
    try {
      const whole = await getEntry(ticket, q.id)
      const r = await call(() =>
        api.POST('/v1/tickets/{key}/entries/{id}/state', {
          params: { path: { key: ticket, id: q.id } },
          // The version is the newest; the words named are those the item shows.
          body: { state: 'answered', answer: row.id, as_read: readId(q), expected_version: whole.version, idempotency_key: idem.get() } as never,
        }),
      )
      idem.settle()
      questionClosed(ticket, q.id, r.event_seq)
      toast(`${q.author === viewer.handle ? 'Your' : `${q.author}’s`} question of ${dayClock(q.created_at, Date.now())} answered by this ${typeWord(row.type)}.`, 'success')
      onDone()
    } catch (e) {
      idem.settle(e)
      const now = heldWords(e, q.id)
      if (!now) return setError(e)
      setAsks((a) => a?.map((x) => (x.id === q.id ? { ...x, correction: now.correction } : x)))
      setMoved({ says: changeSays(q.correction?.created_at, now.correction?.created_at) })
    }
  }
  // Mark answered… names the words its subject shows.
  const press = useWordsAtPress(rowWords(row))
  const ownSince = asker ? undefined : offered?.filter((r) => r.author === viewer.handle).pop()
  const answeredHint = asker ? 'With an entry written since, by anyone but you' : ownSince ? `With your ${typeWord(ownSince.type)} of ${dayClock(ownSince.created_at, Date.now())}, or another entry since` : 'With an entry written since'
  const moveTitle = (to: EntryMove['to']) => (to === 'answered' ? (asker ? 'Mark your question answered' : `Mark ${row.author}’s question answered`) : `${MOVE_LABELS[to]} ${title}`)
  return (
    // Named by whose entry it is and when, not by its type alone (round 2, R2-66).
    <Dialog title={move ? moveTitle(move.to) : `${title[0].toUpperCase()}${title.slice(1)} by ${row.author} · ${dayClock(row.created_at, Date.now())}`} onClose={onClose} wide={!!move}>
      {move?.to === 'answered' ? (
        <p className={s.subject} data-testid="mark-subject">
          “{press.moved?.words ?? wordsNow(row)}”{row.addressee ? ` · to ${row.addressee === 'any_human' ? 'any human' : row.addressee}` : ''} · {dayClock(row.created_at, Date.now())}
        </p>
      ) : (
        <p className={s.subject}>{wordsNow(row)}</p>
      )}
      {!move && (
        <p className={s.tools}>
          {onCorrect && row.type !== 'decision' && (
            <Button size="sm" onClick={onCorrect} data-testid="entry-correct">
              Correct this entry…
            </Button>
          )}
          <Button size="sm" variant="ghost" onClick={() => void copyId()} title={row.id} data-testid="entry-copy-id">
            Copy id
          </Button>
        </p>
      )}
      {error ? (
        <ProblemNotice error={error} />
      ) : !entry ? (
        <Spinner size={14} label="Loading the entry" />
      ) : move?.to === 'answered' && !offered ? (
        <Spinner size={14} label="Loading the entries written since" />
      ) : move ? (
        <MoveForm ticket={ticket} entry={entry} move={move} rows={rows} offered={offered ?? []} viewer={viewer.handle} press={press} onBack={() => setMove(undefined)} onDone={onDone} />
      ) : moves.length === 0 && answers.length === 0 && answering.length === 0 ? (
        <>
          <p data-testid="no-moves">Its state, {entry.state}, allows no move.</p>
          <div className={s.entry}>
            <EntryWhole entry={entry} showBody={false} />
          </div>
        </>
      ) : (
        <>
          <QuestionMoved moved={moved} then="Nothing is marked yet: choose it again if this entry answers what it says now." />
          <Picker
            label="Moves"
            items={[
              ...answers.map((d) => ({ id: DECISION_ITEM + d.key, label: `Answer ${d.key} with these words…`, detail: 'Opens its card; you choose an option' })),
              ...answering.map((q) => ({
                id: ANSWERS_ITEM + q.id,
                label: q.author === viewer.handle ? `This answers your question of ${dayClock(q.created_at, Date.now())}` : `This answers ${q.author}’s question of ${dayClock(q.created_at, Date.now())}`,
                detail: `“${wordsNow(q)}${(q.correction ?? q).truncated ? '…' : ''}”`,
              })),
              ...moves.map((m) => {
                const ok = mayMake(m.who_can, viewer)
                return {
                  id: m.to,
                  label: m.to === 'answered' ? 'Mark answered…' : MOVE_LABELS[m.to],
                  disabled: !ok,
                  detail: ok ? (m.to === 'answered' ? answeredHint : moveText(m, newerLoaded)) : `Not for you: ${moveWhoText(m.who_can).replace(/^Only /, 'only ')}`,
                }
              }),
            ]}
            onPick={(id) => {
              const q = answering.find((x) => ANSWERS_ITEM + x.id === id)
              if (q) void markAnswers(q)
              else if (id.startsWith(DECISION_ITEM)) onAnswerDecision?.(id.slice(DECISION_ITEM.length), entry.body ?? '')
              else setMove(moves.find((m) => m.to === id))
            }}
          />
          <div className={s.entry}>
            <EntryWhole entry={entry} showBody={false} />
          </div>
        </>
      )}
    </Dialog>
  )
}

/**
 * What a move does, then what it asks for, in one sentence (round 3,
 * R3-35).
 */
export function moveText(m: Pick<EntryMove, 'to' | 'needs'>, newerLoaded = true): string | undefined {
  switch (m.to) {
    case 'superseded':
      return newerLoaded
        ? 'Mark it out of date, pointing to the newer entry that replaces it (you pick which).'
        : 'Mark it out of date, pointing to the newer entry that replaces it; none is listed in the stream now: clear its filters to list it.'
    case 'resolved':
      return 'Close it, naming what resolved it (a link, a revision or an entry).'
    case 'declined':
      return 'Close it without acting, with a reason.'
    case 'withdrawn':
      return 'Take it back (its author only).'
    case 'answered':
      return 'Close the question with the answer you pick.'
    case 'open':
      return 'Take the question back to open: the answer is let go, and what waits on it waits again.'
    default: {
      const n = (m.needs ?? []).map((x) => ({ resolution: 'what resolved it', reason: 'a reason', superseded_by: 'the newer entry', answer: 'the answer' })[x] ?? x)
      return n.length ? `Needs ${n.join(', ')}.` : undefined
    }
  }
}

function MoveForm({ ticket, entry, move, rows, offered, viewer, press, onBack, onDone }: { ticket: string; entry: EntryView; move: EntryMove; rows: EntryRow[]; offered: EntryRow[]; viewer: string; press: ReturnType<typeof useWordsAtPress>; onBack: () => void; onDone: () => void }) {
  const [kind, setKind] = useState<'url' | 'revision' | 'entry'>('url')
  const [value, setValue] = useState('')
  const [reason, setReason] = useState('')
  // What answered a question: any entry since it by anyone but its asker,
  // read from the server, newest last; the one asked's own newest is
  // chosen first, else the oldest (replies-mark.html, views 2 and 6).
  const since = move.to === 'answered' ? offered : []
  const [pick, setPick] = useState(() => (since.filter((r) => r.author === viewer).pop() ?? since[0])?.id ?? '')
  const idem = useIdemKey()
  const toast = useToast()
  // The entries the move may name: the server's rules, kept to the rows
  // loaded (a newer entry that stands; for an open finding or question, a
  // newer one of its type; an answer its asker did not write).
  const self = rows.find((x) => x.id === entry.id)
  const me: Candidate = { id: entry.id, type: entry.type, state: entry.state, seq: entry.created?.seq ?? self?.seq ?? 0, author: entry.created?.by?.handle ?? self?.author ?? '' }
  const newer = moveCandidates('superseded', me, rows) as EntryRow[]
  const resolvers = moveCandidates('resolved', me, rows) as EntryRow[]

  const send = useSubmit(async () => {
    const body: Record<string, unknown> = { expected_version: entry.version, state: move.to, idempotency_key: idem.get() }
    if (move.to === 'resolved') body.resolution = { [kind]: value.trim() }
    if (move.to === 'declined' || (move.to === 'withdrawn' && reason.trim())) body.reason = reason.trim()
    if (move.to === 'superseded') body.superseded_by = pick
    if (move.to === 'answered') Object.assign(body, { answer: pick, as_read: press.read })
    try {
      const r = await call(() => api.POST('/v1/tickets/{key}/entries/{id}/state', { params: { path: { key: ticket, id: entry.id } }, body: body as never }))
      idem.settle()
      // Answered, withdrawn or superseded, a question leaves every
      // composer on the page at once (R285, R287).
      if (entry.type === 'question' && (move.to === 'answered' || move.to === 'withdrawn' || move.to === 'superseded')) questionClosed(ticket, entry.id, r.event_seq)
      toast(`${cap(entryTitle({ type: entry.type, number: entry.number, severity: entry.fields?.severity }))} ${move.to}.`, 'success')
      onDone()
    } catch (e) {
      idem.settle(e)
      if (move.to !== 'answered' || !press.refused(e)) throw e
    }
  })

  useDraft((reason.trim() !== '' || value.trim() !== '') && !send.busy)
  const missing =
    (move.to === 'resolved' && !value.trim()) || (move.to === 'declined' && !reason.trim()) || ((move.to === 'superseded' || move.to === 'answered') && !pick)
  function submit(e: FormEvent) {
    e.preventDefault()
    if (!missing) void send.run()
  }

  return (
    <form onSubmit={submit} noValidate data-testid="move-form" className={s.form}>
      <ProblemNotice error={send.error} />
      {move.to === 'resolved' && (
        <>
          <Select
            label="Resolved by"
            name="resolution_kind"
            value={kind}
            onChange={(e) => setKind(e.target.value as typeof kind)}
            options={[
              { value: 'url', label: 'A web address (the change)' },
              { value: 'revision', label: 'A revision' },
              { value: 'entry', label: 'An entry of this ticket' },
            ]}
          />
          {kind === 'entry' ? (
            <Select label="Entry" name="resolution_entry" value={value} onChange={(e) => setValue(e.target.value)} options={[{ value: '', label: resolvers.length ? 'Choose a newer entry…' : 'No newer entry is loaded' }, ...resolvers.map((r) => ({ value: r.id, label: `${entryTitle(r)}: ${plainText(r.excerpt, { cut: r.truncated }).slice(0, 60)}` }))]} />
          ) : (
            <TextField
              label={kind === 'url' ? 'Web address' : 'Revision'}
              name="resolution"
              value={value}
              onChange={(e) => setValue(e.target.value)}
              placeholder={kind === 'url' ? 'https://…' : '7 to 40 hexadecimal characters'}
              spellCheck={false}
              autoCapitalize="none"
            />
          )}
        </>
      )}
      {(move.to === 'declined' || move.to === 'withdrawn') && (
        <TextArea label={move.to === 'declined' ? 'Why it is declined' : 'Why (optional)'} name="reason" rows={2} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} hint={limitText(200 - [...reason].length, 200)} />
      )}
      {move.to === 'superseded' && (
        <Select
          label="Superseded by"
          name="superseded_by"
          value={pick}
          onChange={(e) => setPick(e.target.value)}
          options={[
            { value: '', label: newer.length ? `Choose a newer ${entry.state === 'open' ? entry.type : 'entry'}…` : `No newer ${entry.state === 'open' ? entry.type : 'entry'} is loaded` },
            ...newer.map((r) => ({ value: r.id, label: `${entryTitle(r)}: ${plainText(r.excerpt, { cut: r.truncated }).slice(0, 60)}` })),
          ]}
        />
      )}
      {move.to === 'answered' &&
        (since.length === 0 ? (
          <p className={s.pickNote} data-testid="mark-none">
            No entry by anyone but its asker is written since the question.
          </p>
        ) : (
          <div role="radiogroup" aria-label="Entries written since">
            <ul className={s.pick} data-testid="mark-pick">
              {since.map((r) => (
                <li key={r.id}>
                  <label data-testid="mark-candidate" data-entry={r.id}>
                    <input type="radio" name="answer" value={r.id} checked={pick === r.id} onChange={() => setPick(r.id)} />
                    <span className={s.pickMeta}>
                      <b>{r.author}</b>
                      <span>{TYPE_LABELS[r.type] ?? r.type}</span>
                      <span>{dayClock(r.created_at, Date.now())}</span>
                    </span>
                    <span className={s.pickText}>
                      {plainText(r.excerpt, { cut: r.truncated })}
                      {r.truncated ? '…' : ''}
                    </span>
                  </label>
                </li>
              ))}
            </ul>
            {pickedRow(since, pick) && (
              <p className={s.pickNote} data-testid="mark-note">
                The question shows “answered by {pickedRow(since, pick)!.author}’s {typeWord(pickedRow(since, pick)!.type)} of {dayClock(pickedRow(since, pick)!.created_at, Date.now())}”.
              </p>
            )}
          </div>
        ))}
      <p className={s.who}>Who may: {moveWhoText(move.who_can)}</p>
      {move.to === 'answered' && <QuestionMoved moved={press.moved} then="Nothing is marked yet: press Mark answered again if the entry answers that." />}
      <div className={s.actions}>
        <Button onClick={onBack}>Back</Button>
        <Button type="submit" variant={move.to === 'declined' || move.to === 'withdrawn' ? 'danger' : 'primary'} busy={send.busy} disabled={missing} data-testid="move-submit">
          {MOVE_LABELS[move.to]}
        </Button>
      </div>
    </form>
  )
}

/** An entry's type in running words: "note", "status". */
function typeWord(t: string): string {
  return ((TYPE_LABELS as Record<string, string | undefined>)[t] ?? t).toLowerCase()
}

/** What Mark answered… offers: the entries since the question by anyone but its asker, not withdrawn, oldest first; not the viewer's own note that replies to another entry. */
function sinceQuestion(q: Candidate, rows: readonly EntryRow[], viewer: string): EntryRow[] {
  return (moveCandidates('answered', q, rows) as EntryRow[]).filter((r) => !aimedElsewhere(r, q.id, viewer)).sort((a, b) => (a.seq ?? 0) - (b.seq ?? 0))
}

function pickedRow(rows: readonly EntryRow[], id: string): EntryRow | undefined {
  return rows.find((r) => r.id === id)
}
