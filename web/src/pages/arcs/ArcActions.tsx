// A person's moves on the arc page (arcs plan section 6): in Plan review and
// Checking the call under the arc's line, as plan-review.html and
// arc-checking.html draw it, with Send back… and the approval's one primary;
// in Plan review, When you approve with Then put it in at the arcs
// permission's edit level; Send back to shaping… in Building and Reopen…
// once accepted, each asking a reason (arc-steps-compare.html row 3). Once
// its every ticket is closed, Building has a call too, with Move to Checking
// (BAT-283). Each opens its own confirmation, and sends one ticket.transition: the plan's
// place rides on its approval (guard approve_place_atomic).
import { Fragment, useEffect, useId, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactNode, type RefObject } from 'react'
import { api, call } from '../../api/client'
import { useConfig, useMembers } from '../../api/queries'
import type { components } from '../../api/schema'
import { invalidate } from '../../api/useApi'
import { problemOf, ProblemNotice } from '../../components/ProblemNotice'
import { ArcMark, Calendar, Check, Close, Fork, Handoff, Note, Shield, Undo } from '../../icons'
import { approveFootLine, arcActions, builtMove, builtWords, dropMove, firstPlace, placeChoice, placeLine, shapeMove, type ArcMove, type BuiltMove } from '../../lib/arcActions'
import { arcAskHead, arcAskWords, arcShareChoices, mayShareArc, type ArcAsk } from '../../lib/arcApproval'
import { callWordParts, decisionCall, firstStateNeeds, hasNone, makeWords, noneWords, planGroups, planTally, stepsWithNone, type ArcPhase } from '../../lib/arcPage'
import { arcsLevel, countsIn, dayDate, goesWith, placeOf, placeWords, type Focus, type Place } from '../../lib/arcs'
import { askedWhom, cap, defaultText } from '../../lib/decisions'
import { plural } from '../../lib/format'
import { usePhone } from '../../lib/hooks'
import { useFootFree, useStickyBar } from '../../lib/stickyBar'
import { noteAnswer } from '../../lib/answerNotices'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { Button, ButtonLink } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { Dialog } from '../../ui/Dialog'
import { Key } from '../../ui/Key'
import { Panel } from '../../ui/Panel'
import { TextArea } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { ApprovalCall, ApprovalLeanings, ApprovalShare } from '../ticket/ApprovalCall'
import { useClaim } from '../ticket/HoldLine'
import { itemsKey } from '../ticket/ItemsBlock'
import { useArcChildren, useArcItems, useAsksMe, usePlanner, type ArcProps } from './ArcPage'
import { arcKeys, FocusMoved, putArc, useArcAsk, useArcsLevel, useArcWalk, useFocus, type ArcApprovalRead } from './data'
import { dropLanding, landOnStep } from './landing'
import { useShapeThis } from './ShapeThis'
import s from './ArcActions.module.css'
import { KeyText } from '../../components/KeyText'

type S = components['schemas']
type T = S['TicketView']
type Choice = 'leave' | 'next' | 'now'

// Then put it in's choice, shared by the panel that sets it and the call's
// confirmation that sends it, per arc, for this page's life; until a person
// picks, the arc's first place (firstPlace, R411), which both read alike; a
// Now picked before Now filled reads as the first place (placeChoice).
const choices = new Map<string, Choice>()
const heard = new Set<() => void>()
function usePlaceChoice(key: string, first: Choice, nowFull: boolean, lane: Place['lane']): [Choice, (c: Choice) => void] {
  const c = useSyncExternalStore(
    (f) => {
      heard.add(f)
      return () => heard.delete(f)
    },
    () => placeChoice(choices.get(key), first, nowFull, lane),
  )
  return [c, (n) => (choices.set(key, n), heard.forEach((f) => f()))]
}

// The choice lasts while its arc is in Plan review on this page: it starts
// over when the page changes arc, leaves, or the arc leaves Plan review.
function useChoiceForPlanReview(key: string, inPlanReview: boolean) {
  useEffect(
    () => () => {
      if (choices.delete(key)) heard.forEach((f) => f())
    },
    [key, inPlanReview],
  )
}

/** The call's buttons; on a phone they are pinned at the screen's foot, but while a decision open on the page has its Send bar there. */
function CallActs({ phone, children, ...rest }: { phone: boolean; children: ReactNode; 'data-testid'?: string }) {
  const bar = useRef<HTMLDivElement>(null)
  const pinned = useFootFree(bar) && phone
  useStickyBar(bar, pinned)
  return (
    <div ref={bar} className={s.callActs} data-sticky-bar={pinned ? '' : undefined} {...rest}>
      {children}
    </div>
  )
}

interface Props {
  t: T
  ws: string
  wf: Pick<S['Workflow'], 'states' | 'transitions' | 'initial'> | undefined
  canWrite: boolean
  onMove: () => void
  /**
   * The page's move picker (M) asks here first: a move this call offers in
   * its own dialog (Send back to shaping…, Send back…, Reopen…) opens that
   * dialog, and the ask says true.
   */
  asks?: RefObject<((to: string) => boolean) | undefined>
  /** The project's open approval: whom it waits on, its shares and its leanings (BAT-245). */
  approval?: ArcApprovalRead
  now?: number
  /** The move it is ready for while it is being built (useBuiltMove), sent by the page's own move flow, whose dialogs ask what it needs; busy while it is sent. holder is who holds the project: the move ends the claim of anyone but the person who makes it. */
  built?: { move: BuiltMove; send: () => void; busy: boolean; holder?: string }
}

/**
 * The move a project is ready for once its every ticket is closed (builtMove),
 * read from what its page has already: ticket.get's rollup and its steps, and
 * its claim, whose holder the call names. None for a ticket that is no project
 * (no wf), which reads nothing.
 */
export function useBuiltMove(t: Pick<T, 'key' | 'state'> | undefined, wf: Props['wf'], rollup: S['ArcRollup'] | null | undefined): BuiltMove | undefined {
  const key = wf && t?.key
  const claim = useClaim(key)
  const items = useArcItems(key).data
  if (!t || !key || (!claim.data && !claim.error)) return undefined
  return builtMove(wf, t.state, { states: rollup?.states, none: items && (items.items ?? []).filter(hasNone).length })
}

/**
 * An idea's call (R347), in the call's style: Shape this hands it to a
 * planner at once, and Drop… asks why and closes it. Each shows at the arcs
 * permission's edit level where the workflow has the move; below it, the
 * call says who can, in New arc's words. On a phone the call keeps its first
 * line in the box, and the buttons are pinned at the screen's foot under the
 * question and where the arc goes, as plan review's are (plan-review-phone.html).
 */
function IdeaCall({ t, ws, wf, may, phone, onMove }: { t: T; ws: string; wf: NonNullable<Props['wf']>; may: boolean; phone: boolean; onMove: () => void }) {
  const shaping = useShapeThis(ws)
  const [dropping, setDropping] = useState(false)
  const shape = shapeMove(wf, t.state)
  const drop = dropMove(wf, t.state)
  if (!shape && !drop) return null
  const says = [shape && 'Shape this hands it to a planner, who shapes it into a plan for approval.', drop && 'Drop… closes it and asks why.'].filter(Boolean)
  const line = may
    ? (phone ? says.slice(0, 1) : says).join(' ')
    : `${shape ? 'Shape this' : 'Drop…'} needs the projects permission at edit level; someone at edit ${shape ? 'sends it to a planner' : 'drops it'} from here.`
  return (
    <>
      <section className={s.call} aria-labelledby="arc-call-title" data-testid="arc-call" data-call="idea" data-arc-call="">
        <span className={s.callIcon} aria-hidden="true">
          <Note size={18} />
        </span>
        <div className={s.callText}>
          <h2 id="arc-call-title">An idea</h2>
          {line && <p data-testid="arc-call-line">{line}</p>}
        </div>
        {may && (
          <CallActs phone={phone} data-testid="arc-call-acts">
            {phone && (
              <p className={s.footHead}>
                <b>{shape ? 'Shape this idea?' : 'Drop this idea?'}</b>
                <span className={s.sub}>{shape ? `${t.key} goes to ${shape.label}, for a planner` : `${t.key} goes to ${drop!.label} · asks why`}</span>
              </p>
            )}
            {drop && (
              <Button icon={<Close size={14} />} aria-haspopup="dialog" data-testid="arc-drop"
                onClick={() => setDropping(true)}>
                Drop…
              </Button>
            )}
            {shape && (
              <Button variant="primary" icon={<Handoff size={14} />} busy={shaping.busy === t.key} data-testid="arc-shape"
                onClick={() => {
                  // Focus lands on the arc's step once it reads Shaping (landing.ts).
                  landOnStep(t.key, shape.to)
                  void shaping.run(t.key, shape, t.version).then((ok) => {
                    if (!ok) dropLanding(t.key)
                    onMove()
                  })
                }}>
                Shape this
              </Button>
            )}
          </CallActs>
        )}
      </section>
      {dropping && drop && (
        <ArcDropDialog
          t={t}
          ws={ws}
          move={drop}
          idea
          onClose={() => setDropping(false)}
          onDone={() => {
            setDropping(false)
            onMove()
          }}
        />
      )}
    </>
  )
}

/** Reads the plan again, busy until it has. Read, it goes, and the focus it had goes on to the call's head, which then says what waits. */
function TryAgain({ run }: { run: () => Promise<unknown> }) {
  const [busy, setBusy] = useState(false)
  const at = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const el = at.current
    return () => {
      if (el?.contains(document.activeElement)) document.getElementById('arc-call-title')?.focus()
    }
  }, [])
  return (
    <div ref={at} className={s.callMore}>
      <Button size="sm" busy={busy} data-testid="try-again" onClick={() => {
        setBusy(true)
        void run().finally(() => setBusy(false))
      }}>
        Try again
      </Button>
    </div>
  )
}

/** The planner's name until the page has read it; `atStart` begins a sentence with it. */
const UNREAD_PLANNER = 'the planner'
const atStart = (planner: string) => (planner === UNREAD_PLANNER ? 'The planner' : planner)

function useArcFacts(t: T, ws: string) {
  const m = useSession().membership(ws)
  const planner = usePlanner(t.key).data?.actor
  const list = useArcItems(t.key)
  const items = list.data?.items ?? []
  // Every ticket under the arc so far, as the plan note and Size count them, and the open steps with none (R114): tickets may be made while shaping.
  const under = useArcChildren(ws, t.key)
  const kids = under.data ?? []
  const plan = planGroups(items, kids.filter((c) => c.type !== t.type))
  const tally = planTally(plan)
  // The open steps with none, by their number among the live steps, and the tickets on a live step, for the call's words and the tick (R408).
  const noneAt = stepsWithNone(plan.groups)
  const onSteps = plan.groups.reduce((n, g) => n + g.children.length, 0)
  const { data: focus, error: noFocus } = useFocus(ws)
  const up = useArcWalk(t.key, t.parent, ws, focus)
  const place = placeOf(focus, { key: t.key, category: t.category }, up.walk)
  // An arc in no lane whose tickets no arc above it offers either: Then put it in starts at Now, or Next while Now is full (R411).
  const counts = useCountsIn(t, ws, focus)
  const unplaced = place.lane === 'later' && (counts === 'next' || counts === 'later')
  const first = focus ? firstPlace(unplaced, (focus.now ?? []).length, focus.now_max) : 'leave'
  const nowFull = !!focus && (focus.now ?? []).length >= (focus.now_max || 3)
  // The arc it goes with, with no place of its own (R412): leaving it there is its first choice, and its tickets are offered while that arc is in Now.
  const goes = goesWith(place)
  // Whether what approving the plan does can be said: its steps, its tickets and its place are read. A place that could not be read is left as it is.
  const failed = (!list.data && list.error !== undefined) || (!under.data && under.error !== undefined)
  const placed = focus ? up.read || up.failed : noFocus !== undefined
  const read: 'yes' | 'reading' | 'failed' = failed ? 'failed' : list.data && under.data && placed ? 'yes' : 'reading'
  const again = () => Promise.all([list.data ? undefined : list.reload(), under.data ? undefined : under.reload()])
  return { read, again, edit: arcsLevel(m?.access, m?.arcs) === 'edit', planner: planner ?? UNREAD_PLANNER, tally, noneAt, onSteps, focus, place, goes, unplaced, first, nowFull }
}

/**
 * The lane the arc's tickets count in for agents (countsIn); undefined until the focus is read, and the arcs list too
 * when the walk goes past the arc's parent. The walk is the arc page's (useArcWalk): by each arc's nearest arc above
 * (ArcInfo.above), past a parent that isn't an arc, as the claim check's does (review 44).
 */
function useCountsIn(t: Pick<T, 'key' | 'parent'>, ws: string, focus: Focus | undefined) {
  const { walk, read } = useArcWalk(t.key, t.parent, ws, focus)
  return focus && read ? countsIn(focus, t.key, walk) : undefined
}

/**
 * A building arc whose tickets agents aren't offered, since neither it nor
 * an arc above it is in Now (R411): one line under the steps strip, drawn
 * as the claim's line is. At the arcs permission's edit level Put it in Now
 * (Put it in Next while Now is full) saves the focus as Change focus does,
 * the whole focus at the version read; an arc in Next, or under an arc in
 * Next, while Now is full goes to Change focus…, where a person picks what
 * leaves Now. At propose
 * level Change focus… proposes the change; below that, the words alone. A
 * paused arc's own panel says how it comes back, and before any focus is
 * saved every ticket is offered, so neither draws the line.
 */
export function ArcOutsideNow({ t, ws, phase }: { t: T; ws: string; phase: ArcPhase }) {
  const level = useArcsLevel(ws)
  const focus = useFocus(ws).data
  const counts = useCountsIn(t, ws, focus)
  const toast = useToast()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  if (phase !== 'building' || !focus || (counts !== 'next' && counts !== 'later')) return null
  const room = (focus.now ?? []).length < (focus.now_max || 3)
  // Its tickets already counting in Next (it, or an arc above it, is there), Put it in Next would change nothing: Change focus… instead.
  const to = room ? 'now' : counts === 'next' ? undefined : 'next'
  async function put(lane: 'now' | 'next', f: Focus) {
    setBusy(true)
    setError(undefined)
    try {
      const r = await putArc(ws, t.key, lane, f)
      toast(`${t.key} is in ${r.lane === 'now' ? 'Now' : 'Next'}: saved version ${r.version}. Agents hear it on their next call.`, 'success')
    } catch (e) {
      setError(e)
    } finally {
      invalidate(arcKeys.focus(ws))
      setBusy(false)
    }
  }
  const change = level === 'propose' || (level === 'edit' && !to)
  return (
    <>
      <div className={s.outside} role="group" aria-label="Its place in the focus" data-testid="arc-outside-now">
        <span className={s.outsideWords}>
          <Calendar size={16} aria-hidden="true" />
          <span>
            <b>Not in Now:</b> agents aren’t offered its tickets until it is.
          </span>
        </span>
        {level === 'edit' && to && (
          <span className={s.outsideActs}>
            <Button size="sm" busy={busy} onClick={() => void put(to, focus)} data-testid="arc-outside-put">
              Put it in {to === 'now' ? 'Now' : 'Next'}
            </Button>
          </span>
        )}
        {change && (
          <span className={s.outsideActs}>
            <ButtonLink size="sm" to={`/w/${ws}/arcs/focus`} data-testid="arc-outside-change">
              Change focus…
            </ButtonLink>
          </span>
        )}
      </div>
      {error instanceof FocusMoved ? (
        <Alert tone="warning" testid="arc-outside-moved">
          {error.message}
        </Alert>
      ) : (
        error !== undefined && <ProblemNotice error={error} />
      )}
    </>
  )
}

/**
 * A move's confirmation: what it does, a line each with its mark (an undo by
 * default), and the closing line about people (plan-review.html's .what and
 * .human). A line that names the planner takes the name as it is drawn: the
 * page may read who that is only after the dialog opened.
 */
export type Open = { kind: 'approve' | 'back'; move: ArcMove; title: string; words: (string | ((planner: string) => string))[]; marks?: ReactNode[]; human?: string; ask?: string; note?: string; send: string; makeTickets?: boolean; /** Where approving puts the project, as the words say: fixed with them, so that a focus changed meanwhile never sends it elsewhere. */ place?: string; /** The lane it was in then: once that changes, somebody has placed it, and place is not sent. */ from?: string }

/**
 * Drop…'s dialog, opened by an idea's call or by a project's ⋯ menu in any
 * state the server lets a person drop it from (BAT-232): Why?, required,
 * then the move to the closed state; the project's lists read again.
 */
export function ArcDropDialog({ t, ws, move, idea, onClose, onDone }: { t: T; ws: string; move: ArcMove; idea: boolean; onClose: () => void; onDone: () => void }) {
  const toast = useToast()
  const open: Open = {
    kind: 'back',
    move,
    title: `Drop ${t.key}?`,
    ask: 'Why?',
    words: [idea ? `${t.key} moves to ${move.label}; no planner is offered it.` : `${t.key} moves to ${move.label}.`, 'Your reason is kept on the project.'],
    marks: [<Close size={14} />, <Note size={14} />],
    send: 'Drop',
  }
  return (
    <MoveDialog
      t={t}
      open={open}
      onClose={onClose}
      onDone={() => {
        invalidate((k) => k === arcKeys.arcs(ws) || k === arcKeys.focus(ws))
        toast(`${t.key} is dropped.`, 'success')
        onDone()
      }}
    />
  )
}

/**
 * The decision that holds the arc (arc-building.html's call): while it is
 * built, the decision a ticket of it waits on that is the viewer's to answer
 * (decisionCall), asked of them or of any person, carries the page's one primary action, Answer…, which opens its card.
 * Nothing is chosen from here.
 */
export function ArcDecisionCall({ ws, rollup, me, roles, now, phase }: Pick<ArcProps, 'ws' | 'rollup' | 'me' | 'roles' | 'now' | 'phase'>) {
  const phone = usePhone()
  const asks = useAsksMe({ ws, rollup })
  const c = phase === 'building' ? decisionCall(rollup?.blocked, asks.read, asks.how) : undefined
  if (!c) return null
  const { d, waiting } = c
  const fallback = d.default && (d.options ?? []).find((o) => o.key === d.default!.option)
  return (
    <section className={s.call} aria-labelledby="arc-decision-title" data-testid="arc-decision">
      <span className={s.callIcon} aria-hidden="true">
        <Fork size={18} />
      </span>
      <div className={s.callText}>
        <h2 id="arc-decision-title">
          <Key>{d.key}</Key> <KeyText text={d.question} />
        </h2>
        <p data-testid="arc-decision-words">
          {d.raised.by.handle || d.raised.by.kind} asked {askedWhom(d.addressees?.length ? d.addressees : d.addressee, { handle: me ?? '', roles })} on {dayDate(d.raised.at, now)}.{' '}
          {waiting.map((k, i) => (
            <Fragment key={k}>
              {i > 0 && (i === waiting.length - 1 ? ' and ' : ', ')}
              <Key>{k}</Key>
            </Fragment>
          ))}{' '}
          {waiting.length === 1 ? 'waits' : 'wait'} on {c.asks === 'anyone' ? 'an answer from anyone here' : 'your answer'}
          {d.default ? `. ${defaultText(fallback?.label ?? d.default.option, d.default.deadline, d.default.on_deadline, now)}` : '; until then nothing is chosen for you.'}
        </p>
      </div>
      <CallActs phone={phone}>
        <ButtonLink variant="primary" to={`/d/${d.key}`} data-testid="arc-answer">
          Answer…
        </ButtonLink>
      </CallActs>
    </section>
  )
}

/** Under the arc's line: the approval's call, the call of a project whose every ticket is closed, or the one move back a person makes here. */
export function ArcCall({ t, ws, wf, canWrite, onMove, asks, approval: open = {}, now: at = 0, built }: Props) {
  const { me: session, membership } = useSession()
  const me = session?.person.handle ?? ''
  // Whom the approval waits on, and Share…, offered to one it waits on while someone else may approve it.
  const { ask: read, w, reload } = useArcAsk(t.key, ws, open)
  const acts = arcActions(wf, t.state)
  const f = useArcFacts(t, ws)
  const [choice] = usePlaceChoice(t.key, f.first, f.nowFull, f.place.lane)
  const [dialog, setOpen] = useState<Open>()
  const [sharing, setSharing] = useState(false)
  // What approving does: When you approve, with Then put it in, opened under the call in place (d15c, B).
  const [what, setWhat] = useState(false)
  // Approving makes a ticket from each step that has none (R408): ticked by default, unless a new ticket's first state
  // needs a field, which a ticket made from a step by its title alone lacks.
  const [ticked, setMake] = useState<boolean>()
  const cfg = useConfig(ws).data?.config
  const make = ticked ?? !firstStateNeeds(cfg)
  const phone = usePhone()
  const may = canWrite && f.edit
  const plan = acts.approval === 'plan'
  const ask: ArcAsk = read ?? { mine: may, weighIn: false, shared: [] }
  const mayShare = canWrite && !!acts.approval && mayShareArc(ask, membership(ws)?.access)
  const members = useMembers(mayShare || ask.shared.length > 0 ? ws : undefined).data?.members ?? []
  const people = mayShare ? arcShareChoices(members, ask, me) : []
  const reread = () => {
    void reload()
    onMove()
  }
  // Shared with the last one there was to ask, Share… goes: the focus it had goes on to the words that say whom was asked.
  const whose = useRef<HTMLParagraphElement>(null)
  const sent = useRef(false)
  useEffect(() => {
    if (sent.current && people.length === 0 && document.activeElement === document.body) whose.current?.focus()
  }, [people.length])
  // Approve waits until the plan is read: its dialog says what it does, in words fixed as it opens (BAT-275) but for the planner's name.
  const unread = plan && f.read !== 'yes'
  const offer = plan && may && !unread && f.noneAt.length > 0
  const making = offer && make
  // The phone's pinned foot counts the tickets under the plan and those the tick makes.
  const footTickets = f.tally.tickets + (making ? f.noneAt.length : 0)
  useChoiceForPlanReview(t.key, plan)
  const nowRank = (f.focus?.now ?? []).length + 1
  // Send back to shaping…, offered outside an approvers state to one at the edit level, and its dialog, which asks why.
  const back = may && !acts.approval ? acts.back : undefined
  const backOpen = (m: ArcMove): Open => ({ kind: 'back', move: m, title: `Send ${t.key} back to ${m.label.toLowerCase()}?`, ask: 'Why?', words: [`${t.key} goes back to ${m.label}, with ${f.planner}; its ready tickets are held until a plan is approved again.`, 'Your reason is kept on the project.'], send: 'Send back' })
  const note = `${atStart(f.planner)} gets your words exactly as written.`
  const sendBack = (m: ArcMove): Open =>
    plan
      ? { kind: 'back', move: m, title: `Send the plan back to ${f.planner}?`, ask: 'What should change?', note, words: [`${t.key} goes back to ${m.label}, with ${f.planner}.`], send: 'Send back' }
      : { kind: 'back', move: m, title: `Send the outcome back to ${f.planner}?`, ask: 'What is missing?', note, words: [`${t.key} goes back to ${m.label}, and to the planners’ ready list.`], send: 'Send back' }
  const reopenOpen = (m: ArcMove): Open => ({ kind: 'back', move: m, title: `Reopen ${t.key}?`, ask: 'Why?', words: [`${t.key} goes back to ${m.label}, at the top of Next, its tickets as they are; a person moves it into Now.`, 'Your reason is kept on the project.'], send: 'Reopen' })
  // M picks a move a button here offers (Send back to shaping…, Send back…, Reopen…): its dialog opens, as the button opens it.
  const offered = (to: string): Open | undefined => {
    if (back && to === back.to) return backOpen(back)
    if (may && !ask.weighIn && acts.approval && acts.approve && acts.sendBack && to === acts.sendBack.to) return sendBack(acts.sendBack)
    if (may && acts.reopen && to === acts.reopen.to) return reopenOpen(acts.reopen)
    return undefined
  }
  // An open dialog of these keeps up with what the page reads: the planner's name, read after it opened.
  const now = dialog?.kind === 'back' ? offered(dialog.move.to) : undefined
  const shown = now && now.ask === dialog?.ask ? now : dialog
  useEffect(() => {
    if (!asks) return
    asks.current = (to) => {
      const o = offered(to)
      if (o) setOpen(o)
      return !!o
    }
    return () => {
      asks.current = undefined
    }
  })
  if (wf?.initial !== undefined && t.state === wf.initial) return <IdeaCall t={t} ws={ws} wf={wf} may={may} phone={phone} onMove={onMove} />

  // Asked only to weigh in: the weigh-in card a ticket shows, never an Approve that is refused.
  if (acts.approval && ask.weighIn && canWrite)
    return <ApprovalCall wait={open.wait} approval={open.approval} now={at} ticketKey={t.key} viewer={{ handle: me, roles: membership(ws)?.roles ?? [] }} onReview={() => undefined} onChanged={reread} />

  let call = null
  if (acts.approval && acts.approve) {
    const head = unread ? (
      arcAskHead(true, ask)
    ) : plan ? (
      <>
        {arcAskHead(true, ask)}:{' '}
        <b>{callWordParts(f.tally, f.noneAt, f.onSteps, t.key)[0]}</b>
        {callWordParts(f.tally, f.noneAt, f.onSteps, t.key)[1]}
      </>
    ) : (
      arcAskHead(false, ask)
    )
    const words = arcAskWords(plan, ask, me, may)
    const how = plan ? 'Approve asks you to confirm' : 'Accept asks you to confirm'
    // On a phone the pinned foot says what Approve asks, so the call keeps only its first line.
    const why = may
      ? phone
        ? ''
        : `${how}; Send back… returns it to ${f.planner} with your words.`
      : `A person at the projects permission’s edit level ${plan ? 'approves the plan' : 'accepts the outcome'} or sends it back to ${f.planner}.`
    const line = unread && may
      ? f.read === 'failed'
        ? 'The plan could not be read, so it cannot be approved yet.'
        : 'Reading the plan. You can approve it once it is here.'
      : [plan && !unread && !f.tally.tickets ? 'No ticket exists yet.' : '', why].filter(Boolean).join(' ')
    const approve: Open = plan
      ? {
          kind: 'approve',
          move: acts.approve,
          title: `Approve the plan for ${t.key}?`,
          words: [
            making
              ? f.tally.tickets
                ? `The ${plural(f.tally.tickets, 'ticket')} under ${t.key} can be started; ${makeWords(f.noneAt, f.tally.steps)}.`
                : `${cap(makeWords(f.noneAt, f.tally.steps))}, under ${t.key}.`
              : f.tally.tickets
                ? `The ${plural(f.tally.tickets, 'ticket')} under ${t.key} can be started${f.tally.none ? `; ${noneWords(f.tally)} yet` : ''}.`
                : (planner) => `No ticket is under ${t.key} yet: ${planner} opens one for each piece of a step.`,
            `${t.key} moves to ${acts.approve.label} and returns to the planners’ ready list.`,
            placeLine(f.edit ? choice : 'leave', placeWords(f.place), f.focus?.now?.at(-1)?.arc, f.focus?.version, f.goes),
          ],
          marks: [<Check size={14} />, <Handoff size={14} />, <ArcMark size={14} />],
          human: 'The outcome is accepted later, once agents have built it: by a person at edit level, or an agent at edit and approve.',
          send: 'Approve plan',
          makeTickets: making,
          place: f.edit && choice !== 'leave' ? (choice === 'now' ? `now:${nowRank}` : 'next') : undefined,
          from: f.place.lane,
        }
      : {
          kind: 'approve',
          move: acts.approve,
          title: `Accept the outcome of ${t.key}?`,
          words: [
            `${t.key} moves to ${acts.approve.label}${f.place.lane === 'now' ? ', and its place in Now is free' : ''}.`,
            (planner) => `${atStart(planner)} is free for other planner work.`,
          ],
          marks: [<Check size={14} />, <Handoff size={14} />],
          human: 'A person at edit level accepts an outcome, or an agent at edit and approve, recorded with the agent and its session. A person can still reopen it, with a reason.',
          send: 'Accept outcome',
        }
    // Beside the call's buttons; on a phone, whose buttons are pinned at the foot, and for one who may not approve, under its words.
    const whatToggle = plan && (
      <button type="button" className={s.what} aria-expanded={what} aria-controls={what ? 'arc-when' : undefined} onClick={() => setWhat(!what)} data-testid="arc-what-approving">
        What approving does
      </button>
    )
    const share = people.length > 0 && (
      <Button aria-pressed={sharing} onClick={() => setSharing(!sharing)} data-testid="approval-share">
        Share…
      </Button>
    )
    call = (
      <>
      {sharing && people.length > 0 && (
        <ApprovalShare
          ticketKey={t.key}
          wait={open.wait?.id}
          choices={people}
          people
          onCancel={() => setSharing(false)}
          onShared={() => {
            sent.current = true
            setSharing(false)
            reread()
          }}
        />
      )}
      <section className={s.call} aria-labelledby="arc-call-title" data-testid="arc-call" data-arc-call="">
        <span className={s.callIcon} aria-hidden="true">
          <Shield size={18} />
        </span>
        <div className={s.callText}>
          <h2 id="arc-call-title" tabIndex={-1}>{head}</h2>
          {words.length > 0 && (
            <p ref={whose} tabIndex={-1} className={s.callWhose} data-testid="arc-call-whose">
              {words.map((x, i) => (
                <Fragment key={i}>
                  {i > 0 && ' '}
                  {x.bold ? <b>{x.bold}</b> : x.text}
                </Fragment>
              ))}
            </p>
          )}
          {offer && (
            <Checkbox
              className={s.callTick}
              label={`When I approve, make a ticket from each step that has none (${f.noneAt.length})`}
              checked={make}
              onChange={(e) => setMake(e.target.checked)}
              data-testid="arc-make-tick"
            />
          )}
          {line && <p id="arc-call-line">{line}</p>}
          {unread && may && f.read === 'failed' && <TryAgain run={f.again} />}
          {(!may || phone) && (whatToggle || share) && (
            <div className={s.callMore}>
              {whatToggle}
              {share}
            </div>
          )}
        </div>
        {may && (
          // On a phone the buttons are pinned at the screen's foot under the question (plan-review-phone.html).
          <CallActs phone={phone} data-testid="arc-call-acts">
            {phone && (
              <p className={s.footHead}>
                <b>{plan ? 'Approve the plan?' : 'Accept the outcome?'}</b>
                <span className={s.sub}>
                  {unread ? (f.read === 'failed' ? 'The plan could not be read' : 'Reading the plan…') : plan ? approveFootLine(footTickets ? plural(footTickets, 'ticket') : plural(f.tally.steps, 'step'), f.edit ? choice : 'leave', f.goes ? `with ${f.goes}` : placeWords(f.place), f.focus?.now?.at(-1)?.arc) :`${t.key} moves to ${acts.approve.label} · asks you to confirm`}
                </span>
              </p>
            )}
            {!phone && whatToggle}
            {!phone && share}
            {acts.sendBack && (
              <Button icon={<Undo size={14} />} onClick={() => setOpen(sendBack(acts.sendBack!))} aria-haspopup="dialog" data-testid="arc-send-back">
                Send back…
              </Button>
            )}
            <Button variant="primary" icon={<Check size={14} />} onClick={() => setOpen(approve)} blocked={unread} aria-describedby={unread ? 'arc-call-line' : undefined} aria-haspopup="dialog" data-testid="arc-approve">
              {approve.send}
            </Button>
          </CallActs>
        )}
        <ApprovalLeanings w={w} members={members} />
      </section>
      {what && <ArcWhenApproved t={t} ws={ws} wf={wf} canWrite={canWrite} />}
      </>
    )
  } else if (built) {
    const m = built.move
    const ends = built.holder !== me ? built.holder : undefined
    const mayMove = canWrite && (!m.edit || f.edit) && (m.roles.length === 0 || m.roles.some((r) => (membership(ws)?.roles ?? []).includes(r)))
    call = (
      <section className={s.call} aria-labelledby="arc-call-title" data-testid="arc-call" data-call="built" data-arc-call="">
        <span className={s.callIcon} aria-hidden="true">
          <Check size={18} />
        </span>
        <div className={s.callText}>
          <h2 id="arc-call-title">Every ticket is closed</h2>
          <p data-testid="arc-call-line">{builtWords(m, mayMove, ends)}</p>
        </div>
        {(mayMove || back) && (
          <CallActs phone={phone} data-testid="arc-call-acts">
            {phone && (
              <p className={s.footHead}>
                <b>{mayMove ? `Move to ${m.label}?` : `Send back to ${back!.label.toLowerCase()}?`}</b>
                <span className={s.sub}>{mayMove ? (ends ? `This ends ${ends}’s claim` : `Every ticket of ${t.key} is closed`) : `${t.key} goes to ${back!.label} · asks why`}</span>
              </p>
            )}
            {back && (
              <Button icon={<Undo size={14} />} aria-haspopup="dialog" data-testid="arc-send-back" onClick={() => setOpen(backOpen(back))}>
                {/* Beside the move on a phone, in the words of the other calls' feet, which one row of two buttons has room for. */}
                {phone && mayMove ? 'Send back…' : `Send back to ${back.label.toLowerCase()}…`}
              </Button>
            )}
            {mayMove && (
              <Button variant="primary" icon={<Check size={14} />} busy={built.busy} data-testid="arc-built-move" onClick={built.send}>
                Move to {m.label}
              </Button>
            )}
          </CallActs>
        )}
      </section>
    )
  } else if (back) {
    const m = back
    call = (
      <div className={s.moveRow} data-arc-call="">
        <Button size="sm" icon={<Undo size={14} />} aria-haspopup="dialog" data-testid="arc-send-back" onClick={() => setOpen(backOpen(m))}>
          Send back to {m.label.toLowerCase()}…
        </Button>
      </div>
    )
  } else if (may && acts.reopen) {
    const m = acts.reopen
    call = (
      <div className={s.moveRow} data-arc-call="">
        <Button size="sm" icon={<Undo size={14} />} aria-haspopup="dialog" data-testid="arc-reopen"
          onClick={() => setOpen(reopenOpen(m))}>
          Reopen…
        </Button>
      </div>
    )
  }
  if (!call) return null
  return (
    <>
      {call}
      {shown && (
        <MoveDialog
          t={t}
          open={shown}
          planner={f.planner}
          moved={shown.place !== undefined && shown.from !== f.place.lane}
          onClose={() => setOpen(undefined)}
          onDone={() => {
            setOpen(undefined)
            invalidate(arcKeys.focus(ws))
            onMove()
          }}
        />
      )}
    </>
  )
}

export function MoveDialog({ t, open, planner = UNREAD_PLANNER, moved = false, onClose, onDone }: { t: T; open: Open; planner?: string; /** The project's place changed since the dialog opened: by somebody, or by an answer that was lost. */ moved?: boolean; onClose: () => void; onDone: () => void }) {
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const [idem] = useState(() => `arc-move-${t.key}-${Date.now()}`)
  const toast = useToast()
  const needs = open.ask !== undefined
  const send = async () => {
    setBusy(true)
    setError(undefined)
    // Focus lands on the arc's step once it reads the move's state (landing.ts).
    landOnStep(t.key, open.move.to)
    try {
      // The tickets first (R408): made under the lock, each once, so a retry after a refused move makes none twice.
      if (open.makeTickets) {
        await call(() => api.POST('/v1/tickets/{key}/items/tickets', { params: { path: { key: t.key } }, body: { idempotency_key: `${idem}-tickets` } }))
        invalidate(`arc.children:${t.key}`)
        invalidate(itemsKey(t.key))
      }
      const out = await call(() =>
        api.POST('/v1/tickets/{key}/transition', {
          params: { path: { key: t.key } },
          body: { to: open.move.to, expected_version: t.version, idempotency_key: idem, ...(needs ? { reason: reason.trim() } : {}), ...(open.place ? { place: open.place } : {}) },
        }),
      )
      noteAnswer(toast, out)
      onDone()
    } catch (e) {
      dropLanding(t.key)
      // The place was refused, so the focus this page read is old: a dialog opened next says the place there is now.
      if (open.place) invalidate((k) => k.startsWith(arcKeys.focus('')))
      setError(e)
      setBusy(false)
    }
  }
  const filled = open.place !== undefined && error !== undefined && problemOf(error).violations?.some((v) => v.code === 'too_many_in_now')
  // Said beside a refusal too, which does not say why Approve plan waits: but for Now filled, whose words are these.
  const movedId = useId()
  const says = moved && !busy && !filled
  return (
    <Dialog
      title={open.title}
      onClose={onClose}
      dirty={reason.trim() !== '' && !busy}
      testid="arc-move-dialog"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" busy={busy} disabled={needs && !reason.trim()} blocked={moved && !busy} aria-describedby={says ? movedId : undefined} onClick={() => void send()} data-testid="arc-move-confirm">
            {open.send}
          </Button>
        </>
      }
    >
      <p className={s.dlgSub}>{t.title}</p>
      {needs && <TextArea label={open.ask!} hint={open.note} value={reason} onChange={(e) => setReason(e.target.value)} maxLength={1000} rows={3} data-testid="arc-move-reason" />}
      <ul className={s.dlgWords}>
        {open.words.map((w, i) => (
          <li key={i}>
            <span className={s.dlgMark} aria-hidden="true">
              {open.marks?.[i] ?? <Undo size={14} />}
            </span>
            <span>{typeof w === 'string' ? w : w(planner)}</span>
          </li>
        ))}
      </ul>
      {open.human && <p className={s.dlgNote}>{open.human}</p>}
      {says && (
        <Alert tone="warning" id={movedId} testid="arc-move-moved">
          {t.key}’s place changed while this was open. Cancel, then approve again to see where it goes now.
        </Alert>
      )}
      {error !== undefined && <ProblemNotice error={error} brief={filled ? `${t.key} did not move: Now filled while this was open. Cancel, then approve again to see where it goes now.` : undefined} />}
    </Dialog>
  )
}

/** Plan review's When you approve, with Then put it in at the arcs permission's edit level (plan-review.html). */
export function ArcWhenApproved({ t, ws, wf, canWrite }: Omit<Props, 'onMove'>) {
  const acts = arcActions(wf, t.state)
  const f = useArcFacts(t, ws)
  const [choice, setChoice] = usePlaceChoice(t.key, f.first, f.nowFull, f.place.lane)
  if (acts.approval !== 'plan' || !acts.approve) return null
  const now = f.focus?.now ?? []
  const next = f.focus?.next ?? []
  const leave = placeWords(f.place)
  // Left with the arc it goes with, its tickets are offered while that arc is in Now; placed on its own, while it is.
  const offeredWith = f.edit && canWrite && choice !== 'leave' ? t.key : (f.goes ?? t.key)
  // A full Now takes no other arc (the approval would be refused focus_invalid), so its chip says so and can't be picked.
  const max = f.focus?.now_max || 3
  const full = f.nowFull
  const chips: { c: Choice; label: string; sub?: string; off?: boolean }[] = [
    f.unplaced ? { c: 'leave', label: 'Leave out of the focus', sub: 'its tickets aren’t offered' } : { c: 'leave', label: f.goes ? `Leave with ${f.goes}` : `Leave in ${leave}` },
    ...(f.place.lane === 'next' ? [] : [{ c: 'next' as const, label: 'Next', sub: next.length ? `after ${next[next.length - 1]!.arc}` : undefined }]),
    ...(f.place.lane === 'now' ? [] : [{ c: 'now' as const, label: 'Now', sub: full ? `is full (${now.length} of ${max})` : now.length ? `after ${now[now.length - 1]!.arc}` : undefined, off: full }]),
  ]
  return (
    <Panel title="When you approve" icon={<Handoff size={16} />} className={s.when} id="arc-when" testid="arc-when">
      <ol className={s.effect}>
        <li>
          <Key>{t.key}</Key> moves to {acts.approve.label} and returns to the planners’ ready list.
        </li>
        <li>
          {f.read !== 'yes' && !f.tally.tickets ? (
            'Its tickets are not read yet.'
          ) : f.tally.tickets ? (
            <>
              The {plural(f.tally.tickets, 'ticket')} under <Key>{t.key}</Key> can be started; agents take {f.tally.tickets === 1 ? 'it' : 'them'} once it is approved.{f.tally.none ? ` ${cap(noneWords(f.tally))} yet.` : ''}
            </>
          ) : (
            <>
              No ticket is under <Key>{t.key}</Key> yet: {f.planner} opens one for each piece of a step.
            </>
          )}
          <span className={s.sub}>Opening tickets is planner work, so it runs wherever {t.key} sits in the focus, and counts in Capacity.</span>
        </li>
        <li>
          {f.focus?.version === 0 ? (
            // Before any focus is saved the claim check refuses nothing (review 44).
            <>
              No focus is saved yet, so agents are offered the tickets as any others; once one is, only while <Key>{t.key}</Key> is in Now, top first.
            </>
          ) : (
            <>
              Agents are offered the tickets only while <Key>{offeredWith}</Key> is in Now, top first.
            </>
          )}
        </li>
      </ol>
      {f.edit && canWrite && (
        <div className={s.place}>
          <div className={s.placeHead}>
            <span className={s.lbl} id="arc-place-lbl">
              Then put it in
            </span>
            <span className={s.note}>
              You hold the projects permission at edit level, so you may place it now.{f.focus ? ` A new place saves focus version ${f.focus.version + 1}.` : ''}
            </span>
          </div>
          <div className={s.chips} role="radiogroup" aria-labelledby="arc-place-lbl" data-testid="arc-place-choice">
            {chips.map((x) => (
              <button key={x.c} type="button" role="radio" aria-checked={choice === x.c} className={s.chip} onClick={() => setChoice(x.c)} disabled={x.off} data-place={x.c}>
                {choice === x.c && <Check size={14} />}
                {x.label}
                {x.sub && <span className={s.sub}>{x.sub}</span>}
              </button>
            ))}
          </div>
        </div>
      )}
    </Panel>
  )
}
