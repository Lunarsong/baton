// A ticket open in its the Dashboard row (R471): the ticket page's own summary,
// then what the row asks. A question has the page's reply box, aimed at it;
// its answer is stored at once, so the Sent line's Undo takes the question
// back to open (as Mark answered's Undo does, for 10 minutes) and says the
// answer stays on the ticket. An approval has the page's approval call,
// whose Review opens the review step here. Unblock, Review and FYI rows
// keep their own actions on the row, beside it. A reply typed and not
// sent stays when the row closes: opening the row again brings it back.
import { useCallback, useMemo } from 'react'
import { api, call } from '../../api/client'
import { getEntry, needsKeys, useConfig, useMembers, useTicket } from '../../api/queries'
import { invalidate } from '../../api/useApi'
import { useMoveFlow } from '../../components/MoveFlow'
import { ProblemNotice } from '../../components/ProblemNotice'
import { approvalMoves } from '../../lib/approvalCall'
import { useNow } from '../../lib/hooks'
import { sentWords, undoneWords } from '../../lib/needsOpen'
import { approvalWait } from '../../lib/review'
import { useSession } from '../../session'
import { Skeleton } from '../../ui/Skeleton'
import { useToast } from '../../ui/Toast'
import { ApprovalCall } from '../ticket/ApprovalCall'
import { InlineComposer, useQuestionsToMe } from '../ticket/Composer'
import { SummaryPanel } from '../ticket/SummaryPanel'
import { useInPlace, useOpenReady } from './inPlace'
import { moveQuestion } from './rows'
import s from './Needs.module.css'

export function OpenTicket({ id, ticket: key, ws, question, approve, lean }: { id: string; ticket: string; ws: string; question?: { id: string; asker?: string }; approve?: boolean; lean?: boolean }) {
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
      // The dialog that stays holds typed text: the ticket is read again, not
      // the list, whose row may leave with the dialog in it.
      if (kept) return void read.reload()
      toast(p.detail || p.title, 'error')
      changed()
    },
  })
  // The open questions to the viewer, this row's first, so the box answers it.
  const toMe = useQuestionsToMe(question && canWrite ? read.data : undefined, asker)
  const questions = useMemo(() => (question ? [...toMe.rows.filter((q) => q.id === question.id), ...toMe.rows.filter((q) => q.id !== question.id)] : []), [toMe.rows, question])
  useOpenReady(!!t && !!cur)
  const drafted = ip?.drafted
  const onDirty = useCallback((dirty: boolean) => drafted?.(id, dirty), [drafted, id])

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
        ip?.say({ id, words: `${question.asker ? `${question.asker}’s question` : 'The question'} on ${key} stays answered: ${e instanceof Error ? e.message : 'it could not be opened again'}.` })
      }
    }
    // The next row opens from the list as it stands, before it is read again.
    ip?.leave(id, { id, words: sentWords({ what: 'answer', key, asker: question.asker, phase: 'sent' }), undo: () => void undo(), undoWords: `takes the question back to open; your answer stays on ${key}` })
    changed()
  }

  // A row that asks only the viewer's view: the leaning sent from it leaves
  // the list with its Sent line, as a decision's leaning does (R471). It is
  // sent at once, so the line has no Undo.
  const leaned = async () => {
    const got = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key }, query: { full: true, view: 'current' } } })).catch(() => undefined)
    const mine = got?.current?.approval?.leanings?.find((l) => l.by === me?.person.handle)
    if (mine) ip?.leave(id, { id, words: sentWords({ what: 'leaning', key, chose: mine.lean === 'send_back' ? 'send back' : mine.lean, phase: 'sent' }) })
    changed()
  }

  if (read.error && !t) return <ProblemNotice error={read.error} />
  if (!t) return <Skeleton what={`Loading ${key}`} kind="rows" rows={3} />
  return (
    <div className={s.openTicket} data-testid="needs-open-ticket" data-key={key}>
      <SummaryPanel ticket={key} cur={cur} now={now} canWrite={false} onEdit={() => {}} />
      {approval || (approve && canWrite && approvalWait(cur)) ? (
        <ApprovalCall moves={approval} wait={approvalWait(cur)} approval={cur?.approval} now={now} ticketKey={key} viewer={asker} onReview={(rejectTo) => move.review({ key, from: 'needs', rejectTo })} onChanged={lean ? () => void leaned() : changed} />
      ) : null}
      {question && canWrite && (
        <div className={s.openReply} data-testid="needs-open-reply">
          <InlineComposer ticket={key} config={cfg} members={memberList} asker={asker} onAdded={() => void answered()} onDirty={onDirty} questions={questions} questionsAt={toMe.at} />
        </div>
      )}
      {move.ui}
    </div>
  )
}
