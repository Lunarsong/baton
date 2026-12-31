// A ticket open in its the Dashboard row (R471): the ticket page's own summary,
// then what the row asks. A question has the page's reply box, aimed at it;
// its answer is stored at once, so the Sent line's Undo takes the question
// back to open (as Mark answered's Undo does, for 10 minutes) and says the
// answer stays on the ticket. An approval has the page's approval call,
// whose Review opens the review step here. Unblock, Review and FYI rows
// keep their own actions on the row, beside it. A reply typed and not
// sent stays when the row closes: opening the row again brings it back.
import { useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { ApiError } from '../../api/client'
import { getEntry, needsKeys, useConfig, useMembers, useTicket } from '../../api/queries'
import type { EntryRow } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { useMoveFlow } from '../../components/MoveFlow'
import { ProblemNotice } from '../../components/ProblemNotice'
import { approvalMoves } from '../../lib/approvalCall'
import { useNow } from '../../lib/hooks'
import { sentWords, undoneWords } from '../../lib/needsOpen'
import { problemText } from '../../lib/problem'
import { approvalWait } from '../../lib/review'
import { useSession } from '../../session'
import { Skeleton } from '../../ui/Skeleton'
import { useToast } from '../../ui/Toast'
import { ApprovalCall, type LeanHold } from '../ticket/ApprovalCall'
import { InlineComposer, useQuestionsToMe } from '../ticket/Composer'
import { SummaryPanel } from '../ticket/SummaryPanel'
import { heldLine, QuestionsHeard, useDrafted, useHoldList, useInPlace, useOpenReady } from './inPlace'
import { moveQuestion } from './rows'
import s from './Needs.module.css'

/** The question a row asks, as the row shows it: when it was asked, and its text, which may be cut. */
export interface RowQuestion {
  id: string
  asker?: string
  at: number
  text: string
  cut?: boolean
  /** Its correction whose words text has, and when that was written (BAT-325). */
  correction?: string
  corrected?: number
}

export function OpenTicket({ id, ticket: key, ws, question, approve }: { id: string; ticket: string; ws: string; question?: RowQuestion; approve?: boolean }) {
  const ip = useInPlace()
  const read = useTicket(key)
  const t = read.data?.ticket
  const cur = read.data?.current
  const config = useConfig(ws)
  const cfg = config.data?.config
  const members = useMembers(question ? ws : undefined)
  const memberList = useMemo(() => members.data?.members ?? [], [members.data])
  const { me, membership } = useSession()
  const mship = membership(ws)
  const access = mship?.access
  const canWrite = access === 'admin' || access === 'member'
  const asker = useMemo(() => ({ handle: me?.person.handle ?? '', roles: mship?.roles ?? [], human: true }), [me, mship])
  const now = useNow(30_000)
  const toast = useToast()
  const targets = read.data?.next_transitions ?? []
  const viewer = { human: true, access, roles: mship?.roles ?? [] }
  const approval = t && canWrite && approve ? approvalMoves(cfg, t.state, targets, viewer) : undefined
  const changed = useCallback(() => {
    invalidate(needsKeys.all)
    void read.reload()
  }, [read])
  const move = useMoveFlow({
    config: cfg,
    approval: (sub) => (canWrite && cfg ? approvalMoves(cfg, sub.from, targets, viewer) : undefined),
    configRead: config,
    onMoved: changed,
    onConflict: (_t, p, kept) => {
      if (!kept) toast(problemText(p) || p.title, 'error')
      changed()
    },
  })
  useHoldList(move.open)
  // The open questions to the viewer, this row's first, so the box answers
  // it. Until they are read, or when they cannot be, the row's own stands
  // as the row shows it: what is typed meanwhile is its answer, not a note.
  const toMe = useQuestionsToMe(question && canWrite ? read.data : undefined, asker, useContext(QuestionsHeard).get(key))
  // The words that hold now are those the row or the ticket's read said
  // last: a row stands still while the list's news waits behind "1 new", in
  // Start here, and after Show more (BAT-325).
  const { id: asks, asker: by = '', at, text = '', cut, correction, corrected = 0 } = question ?? {}
  const rowFix = useMemo(() => (correction ? { id: correction, seq: 0, created_at: corrected, author: by, excerpt: text, truncated: cut } : undefined), [correction, corrected, by, text, cut])
  const [fix, setFix] = useState<EntryRow['correction']>(rowFix)
  useEffect(() => setFix(rowFix), [rowFix])
  useEffect(() => {
    if (toMe.read) setFix(toMe.rows.find((q) => q.id === asks)?.correction)
  }, [toMe, asks])
  const questions = useMemo(() => {
    if (!asks) return []
    if (toMe.read) return [...toMe.rows.filter((q) => q.id === asks).map((q) => ({ ...q, correction: fix })), ...toMe.rows.filter((q) => q.id !== asks)]
    return [{ id: asks, type: 'question', state: 'open', version: 0, seq: 0, created_at: at ?? 0, author: by, author_kind: 'agent', excerpt: fix ? '' : text, truncated: cut, correction: fix } satisfies EntryRow]
  }, [toMe, asks, by, at, text, cut, fix])
  useOpenReady(!!t && !!cur)
  // A reply or a leaning typed and not sent: the row keeps it when it closes.
  const [replying, setReplying] = useState(false)
  const [leaning, setLeaning] = useState(false)
  useDrafted(id, replying || leaning)

  const answered = async () => {
    if (!question) return changed()
    const q = await getEntry(key, question.id).catch(() => undefined)
    if (q?.state !== 'answered') return changed()
    const undo = async () => {
      ip?.drop(id)
      try {
        await moveQuestion(key, question.id, 'open', q.version)
        ip?.say({ id, words: undoneWords({ key, asker: question.asker }) })
        invalidate(needsKeys.all)
        ip?.back(id)
      } catch (e) {
        ip?.say({ id, words: `${question.asker ? `${question.asker}’s question` : 'The question'} on ${key} stays answered: ${(e instanceof ApiError ? problemText(e.problem) : 'it could not be opened again').replace(/\.$/, '')}.` })
      }
    }
    // The next row opens from the list as it stands, before it is read again.
    ip?.leave(id, { id, words: sentWords({ what: 'answer', key, asker: question.asker, phase: 'sent' }), undo: () => void undo(), undoWords: `takes the question back to open; your answer stays on ${key}` })
    changed()
  }

  // A leaning on the approval waits out the undo window with its row off the
  // list, as one on a decision does (R471).
  const hold: LeanHold = { drafted: setLeaning, held: (h) => ip?.leave(id, heldLine(id, h)) }

  if (read.error && !t) return <ProblemNotice error={read.error} />
  if (!t) return <Skeleton what={`Loading ${key}`} kind="rows" rows={3} />
  return (
    <div className={s.openTicket} data-testid="needs-open-ticket" data-key={key}>
      <SummaryPanel ticket={key} cur={cur} now={now} canWrite={false} onEdit={() => {}} />
      {approval || (approve && canWrite && approvalWait(cur)) ? (
        <ApprovalCall moves={approval} wait={approvalWait(cur)} approval={cur?.approval} now={now} ticketKey={key} viewer={asker} onReview={(rejectTo) => move.review({ key, from: 'needs', rejectTo })} onChanged={changed} hold={hold} />
      ) : null}
      {question && canWrite && (
        <div className={s.openReply} data-testid="needs-open-reply">
          <InlineComposer ticket={key} config={cfg} members={memberList} asker={asker} onAdded={() => void answered()} onDirty={setReplying} questions={questions} questionsAt={toMe.at} />
        </div>
      )}
      {move.ui}
    </div>
  )
}
