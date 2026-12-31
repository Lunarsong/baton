// The arc page (arcs plan section 6): the ticket route laid out for the arc
// type, as arc-building.html draws it. The steps strip and the arc's line
// under the header; How it is going from the rollup; Plan and tickets from
// the plan's items and the tickets made from each, then those added after
// the plan; the brief; and at the side the focus, the agents on the arc and
// its planner. Each block reads through a shared cache key, so the page
// reads each thing once.
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, useLocation } from 'react-router'
import { api, call } from '../../api/client'
import type { components } from '../../api/schema'
import { invalidate, useApi } from '../../api/useApi'
import { ArcMark, ArrowRight, Ban, Calendar, CategoryShape, Check, Chevron, Clock, Dots, Flag, Fork, Handoff, Pause, Pencil, Plus, User } from '../../icons'
import { Button, ButtonLink } from '../../ui/Button'
import { Popover, PopoverItem } from '../../ui/Popover'
import { EditItemDialog } from '../ticket/AddDialogs'
import { DetailsToggle, StepDetail } from './StepDetail'
import { cutSection, noGosOf, parseBrief, BRIEF_SECTIONS } from '../../lib/arcBrief'
import { getDecision, getEntry, getSummary, keys, useConfig, useTeamMembers } from '../../api/queries'
import { Markdown } from '../../components/Markdown'
import { whenWords } from '../../lib/arcNeeds'
import { kindWords } from '../../lib/where'
import { stateLook } from '../../ui/Badge'
import { Disclosure } from '../../ui/Disclosure'
import { type Asks, addedWords, arcSteps, beforeWords, childWait, decisionAsks, decisionCall, decisionKeys, dropWords, evidenceWords, hasNone, hillReason, owedWords, owesViewer, planCounts, planGroups, planSteps, planTally, planTitle, pausedSince, positionWords, readyHeldWords, rowWho, settledWords, shapePressed, smallerPausedWords, stepMark, touchesArc, waitsForAnyone, waitsOnMe, type ArcChild, type ArcPhase, type PlanGroup, type RowHolder } from '../../lib/arcPage'
import { StateBadge as DecisionState } from '../decide/Answer'
import { useViewer } from '../decide/live'
import { OutsideLink } from '../../components/OutsideLink'
import { cx } from '../../lib/cx'
import { RowWhoMark } from './RowWho'
import rw from './RowWho.module.css'
import { useSession } from '../../session'
import { arcAskBadge } from '../../lib/arcApproval'
import { arcHint, arcsLevel, arcWorkflowOf, changedWords, dayDate, dueWords, heldForWords, lastChangeAt, placeOf, placeWords, quietWords, releaseLine, sinceWords, type ArcInfo, type Rollup, type SinceSeen } from '../../lib/arcs'
import { actorShort, plural } from '../../lib/format'
import { agentsOwn } from '../../lib/ownRecords'
import { Badge } from '../../ui/Badge'
import { Key } from '../../ui/Key'
import { LiveMark } from '../../ui/LiveMark'
import { Panel } from '../../ui/Panel'
import { ErrorState } from '../../ui/ErrorState'
import { ArcHintTag, ChangedDot, Hill, Progress, SinceList } from '../Arcs'
import { itemsKey, readItems, wholeItem } from '../ticket/ItemsBlock'
import { arcKeys, inBatches, readArcChildren, readHold, unlessRefused, useAgentsNow, useArcAsk, useArcsFeed, useArcWalk, useFocus, type ArcApprovalRead } from './data'
import { FoldedPanels, type Folded } from '../ticket/SidePanels'
import { ArcDesignRow, useArcDocs } from './ArcDesignRow'
import { MakeAllDialog, MakeOneDialog, type StepRef } from './MakeTickets'
import { ClosedFold, FoldButton, FoldRow, useFoldMode, useStepOpen } from './StepFold'
import { foldedExtras, liveTotal, notSettled, stepCount, stepFolds, waitingRows } from '../../lib/stepFold'
import { dropLanding, landWhenFree, useSaid } from './landing'
import { SortLine, sortAskKey } from './SortLine'
import s from './ArcPage.module.css'
import { KeyText } from '../../components/KeyText'

type S = components['schemas']
type T = S['TicketView']

/** The project's tickets, under the one key that every block of the page reads them by (readArcChildren); none once they are not this person's to see (unlessRefused). */
export function useArcChildren(ws: string | undefined, key: string) {
  return unlessRefused(useApi(ws ? `arc.children:${key}` : null, () => readArcChildren(ws!, key)))
}

/**
 * Why the arc is uphill or downhill, each blocked ticket with its plan item
 * (hillReason): How it is going's line, and the head's tip (R410), from the
 * same reads.
 */
export function useHillReason(ws: string, key: string, rollup: Rollup | undefined, me: string | undefined): string | undefined {
  const children = useArcChildren(ws, key).data
  const items = useArcItems(key).data
  const plan = children && items ? planGroups(items.items ?? [], children) : undefined
  return hillReason(rollup, me, (k) => {
    const i = (plan?.groups ?? []).findIndex((g) => g.children.some((c) => c.key === k))
    return i >= 0 ? i + 1 : undefined
  })
}

/** The arc's items, every state, each whole; none read while the key is undefined, and none kept once they are not this person's to see (unlessRefused). */
export function useArcItems(key: string | undefined) {
  return unlessRefused(useApi(key ? itemsKey(key) : null, () => readItems(key!)))
}

/**
 * A project's or an effort's live steps as numbers, for R465's line under its
 * title (planSteps): its plan's items read under ArcPlan's own key, so the
 * page reads them once. None for a ticket that is no arc, which reads nothing.
 */
export function useArcSteps(ws: string | undefined, t: Pick<T, 'key' | 'type'> | undefined): { done: number; total: number } | undefined {
  const cfg = useConfig(ws).data?.config
  const arc = !!t && !!cfg && t.type === (cfg.arc_type || 'arc')
  const items = useArcItems(arc ? t.key : undefined).data
  return arc && items ? planSteps((items.items ?? []).map((item) => ({ item }))) : undefined
}

/** The arc's planner: who holds the arc now, else who held it last (ticket.snapshot's claim). */
export function usePlanner(key: string) {
  return useApi(`arc.hold:${key}`, () => readHold(key))
}

/**
 * The decisions the arc's blocked tickets wait on (B2-G22), each read once
 * through its card. The rollup names them, so one answered drops out when
 * the arc is read again.
 */
export function useArcDecisions(rollup: Rollup | undefined) {
  const keys = decisionKeys(rollup?.blocked)
  return useApi(keys.length ? `arc.decisions:${keys.join(',')}` : null, async () => {
    const got = await inBatches(keys, 6, (k) => getDecision(k, true).catch(() => undefined))
    return new Map(got.flatMap((r) => (r ? [[r.decision.key, r.decision] as const] : [])))
  })
}

/** How the arc's decisions are the viewer's (decisionAsks): the decisions read, and whether one, or the one of a key, asks them or anyone here. */
export function useAsksMe({ ws, rollup }: Pick<ArcProps, 'ws' | 'rollup'>) {
  const read = useArcDecisions(rollup).data
  const cfg = useConfig(ws).data?.config
  const viewer = useViewer(ws)
  const how = (d: S['DecisionView']) => decisionAsks(d, viewer, cfg)
  const byKey = (k: string) => {
    const d = read?.get(k)
    return d && how(d)
  }
  return { read, how, byKey }
}

/** Whether a wait's party is the viewer's to give (BAT-158): their handle, a role they hold, or any person when they may write here. */
function useOwes(ws: string, me: string | undefined, roles: readonly string[]) {
  const m = useSession().membership(ws)
  return owesViewer({ handle: me, roles, writes: !!m && m.access !== 'viewer' })
}

export interface ArcProps {
  t: T
  ws: string
  rollup: Rollup | undefined
  me: string | undefined
  /** The viewer's roles in the workspace: a decision addressed to one asks them. */
  roles: readonly string[]
  now: number
  stateLabel: (state: string) => string
  /** Where the arc is in its workflow: it picks the blocks the page draws. */
  phase: ArcPhase
  /** What changed on the arc and its tickets since the viewer's previous look, as this visit's first read said (R410). */
  seen?: SinceSeen
}

/**
 * Under the header: the arc workflow's steps, then Arc key, the hill and its
 * hint (R410), what waits on you, the place, the planner, the last change and
 * the live mark. Its feed is the workspace's, since a ticket's event names
 * only that ticket: an event on the arc or one of its tickets, a ticket filed
 * or the focus changed reads the tickets, the plan, the holds, the focus and
 * the arc again.
 */
export function ArcStrip({ t, ws, rollup, me, roles, now, phase, states, asOf, onMove, seen, stateLabel, action, approval: open }: ArcProps & { /** The project's open approval, which says whom it waits on (BAT-245). */ approval?: ArcApprovalRead; states: readonly { name: string; label?: string; category: string }[]; asOf: number | undefined; onMove: () => void; /** The one move made from the arc's line, at its end (bat7 C). */ action?: ReactNode }) {
  // At an approval, a person at the arcs permission's edit level is who it waits on (plan-review.html, arc-checking.html).
  const m = useSession().membership(ws)
  // It waits on the one who asked for the plan, by name, where another person may approve it too (BAT-245).
  const { ask } = useArcAsk(t.key, ws, open ?? {})
  const what = phase === 'plan-review' ? 'Plan' : phase === 'checking' ? 'Outcome' : undefined
  const approval = what && arcAskBadge(what, ask ?? { mine: arcsLevel(m?.access, m?.arcs) === 'edit' })
  const focus = useFocus(ws).data
  const planner = usePlanner(t.key).data
  const children = useArcChildren(ws, t.key).data
  const keys = new Set([t.key, ...(children ?? []).map((c) => c.key)])
  const live = useArcsFeed(ws, asOf, {
    touches: (e) => touchesArc(e, ws, keys),
    keys: [`arc.children:${t.key}`, `arc.hold:${t.key}`, sortAskKey(t.key), itemsKey(t.key), arcKeys.focus(ws), arcKeys.agents(ws), ...(children ?? []).filter((c) => c.type === t.type).map((c) => `arc.hold:${c.key}`)],
    onMove,
  })
  const place = placeOf(focus, { key: t.key, category: t.category }, useArcWalk(t.key, t.parent, ws, focus).walk)
  const paused = (focus?.paused ?? []).find((p) => p.arc === t.key)
  const held = place.lane === 'paused' && !place.running
  const asksMe = useAsksMe({ ws, rollup }).byKey
  const owes = useOwes(ws, me, roles)
  const reason = useHillReason(ws, t.key, rollup, me)
  // The hint (R410): what changed since the viewer's previous look, as this visit's first read said, else when it last moved.
  const hint = arcHint(seen, rollup?.last_at, now)
  const stateOf = (k: string) => {
    const st = k === t.key ? t.state : children?.find((c) => c.key === k)?.state
    return st ? stateLabel(st) : undefined
  }
  const waitsOnViewer = (k: string) => (rollup?.blocked ?? []).some((b) => b.key === k && !!me && b.owed_by === me)
  // The strip splits the viewer's waits: theirs, and those any person may give or answer (R387).
  const anyone = waitsForAnyone(rollup?.blocked, me, asksMe, owes)
  const owed = waitsOnMe(rollup?.blocked, me, asksMe, owes) - anyone
  const steps = arcSteps(states, t.state)
  // After a call's action, focus lands on the step the arc is now at
  // (landing.ts), and a polite live region says so: "PA-1 moved to To shape".
  const at = useRef<HTMLSpanElement>(null)
  const [moved, say] = useSaid()
  const atLabel = steps.find((st) => st.current)?.label
  useEffect(() => landWhenFree(t.key, t.state, () => at.current, () => say(`${t.key} moved to ${atLabel ?? t.state}`)), [t.key, t.state, atLabel, say])
  useEffect(() => () => dropLanding(t.key), [t.key])
  return (
    <div className={s.strip} data-testid="arc-strip">
      <ol className={s.steps} aria-label="The project’s steps">
        {steps.map((st) => (
          <li key={st.name} className={s[st.mark]} data-mark={st.mark}>
            <span className={s.step} aria-current={st.current ? 'step' : undefined} ref={st.current ? at : undefined} tabIndex={st.current ? -1 : undefined}>
              {st.mark === 'past' && <Check size={14} />}
              {st.mark === 'current' && <CategoryShape category={t.category} />}
              {st.label}
            </span>
          </li>
        ))}
      </ol>
      <span className="sr-only" aria-live="polite" data-testid="arc-landed">
        {moved}
      </span>
      <div className={s.lineRow}>
      <p className={s.line}>
        <span className={s.part}>
          {/* The type word the line under the title leads with (R465): an arc inside another is an effort. */}
          <ArcMark size={16} /> <b data-testid="arc-kind">{t.parent ? 'Effort' : 'Project'}</b> <Key>{t.key}</Key>
        </span>
        {paused && (
          <Badge testid="arc-paused">
            <Pause size={12} /> Paused · Hold
          </Badge>
        )}
        {rollup?.hill && !held && <Hill hill={rollup.hill} reason={reason} />}
        {hint && <ArcHintTag hint={hint} now={now} list={hint.kind === 'changed' && <SinceList items={sinceWords(hint.keys, stateOf, waitsOnViewer)} count={hint.count} />} />}
        {approval && (
          <Badge tone="accent" testid="arc-approval-owed">
            <Fork size={12} /> {approval}
          </Badge>
        )}
        {owed > 0 && (
          <Badge tone="accent" testid="arc-owed">
            <Fork size={12} /> {owed} {owed === 1 ? 'waits' : 'wait'} on you
          </Badge>
        )}
        {anyone > 0 && (
          <Badge tone="accent" testid="arc-owed-anyone">
            <Fork size={12} /> {anyone} for anyone here
          </Badge>
        )}
        {paused
          ? paused.at !== undefined && (
              <span className={s.part} data-testid="arc-place">
                <Calendar size={16} /> <b>Was Now {paused.at}</b>
              </span>
            )
          : place.lane !== 'none' && (
              <span className={s.part} data-testid="arc-place">
                <Calendar size={16} /> <b>{placeWords(place)}{place.lane === 'now' && focus?.release ? ` · ${focus.release.name}` : ''}</b>
              </span>
            )}
        {planner && (
          <span className={s.part} data-testid="arc-planner">
            <User size={16} /> <b>{planner.actor}</b> <Badge outline>Planner</Badge>
          </span>
        )}
        <span className={s.muted} data-testid="arc-last-change">
          Last change {changedWords(lastChangeAt(t.changed.at, rollup), now)}
        </span>
        <LiveMark status={live} now={now} testid="arc-live" />
      </p>
      {action}
      </div>
    </div>
  )
}

/** How it is going: the hill, the tickets by state, the release line, then Stuck, Added after the plan, On a dropped step and Last change. */
export function ArcGoing({ t, ws, rollup, me, roles, now, phase }: ArcProps) {
  const focus = useFocus(ws).data
  const children = useArcChildren(ws, t.key).data
  const items = useArcItems(t.key).data
  const plan = children && items ? planGroups(items.items ?? [], children) : undefined
  const added = plan?.added ?? []
  const onDropped = plan?.dropped ?? []
  const reason = useHillReason(ws, t.key, rollup, me)
  // From its tickets not closed (BAT-241): a won't-fix or duplicate ticket leaves the count, as on the plan. The rollup counts by category.
  const total = liveTotal(rollup?.states ?? {})
  const asks = useAsksMe({ ws, rollup })
  const owes = useOwes(ws, me, roles)
  const mine = decisionCall(rollup?.blocked, asks.read, asks.how)
  const release = releaseLine(focus?.release?.date, rollup, now, mine && { key: mine.d.key, since: mine.d.raised.at, anyone: mine.asks === 'anyone' })
  const blocked = rollup?.blocked ?? []
  const place = placeOf(focus, { key: t.key, category: t.category }, useArcWalk(t.key, t.parent, ws, focus).walk)
  const held = place.lane === 'paused' && !place.running
  const pause = <ArcPaused t={t} ws={ws} kids={children} now={now} />
  // Only an arc being built has tickets going: Shaping and Plan review have none yet, and Checking reads its outcome.
  if (phase !== 'building') return pause
  return (
    <>
    {pause}
    <Panel title="How it is going" action={<span className={s.muted}>From its {plural(total, 'ticket')}</span>} testid="arc-going">
      <div className={s.going}>
        <p className={s.hillLine}>
          {held ? (
            <>
              <Badge testid="arc-held">
                <Pause size={12} /> Held
              </Badge>
              <span>Nothing new starts on it until it is back in Now.</span>
            </>
          ) : (
            rollup?.hill && <Hill hill={rollup.hill} />
          )}
          {rollup?.quiet && (
            <Badge tone="warning" testid="arc-quiet">
              <Clock size={12} /> {quietWords(rollup.last_at, now)}
            </Badge>
          )}
        </p>
        {reason && !held && (
          <p className={s.reason} data-testid="arc-hill-reason">
            {reason}
          </p>
        )}
        {total > 0 && <Progress a={{ rollup } as ArcInfo} held={held} />}
        {release && (
          <p className={s.release} data-testid="arc-release">
            <Calendar size={16} /> {release}
          </p>
        )}
      </div>
      <ul className={s.rows}>
        {blocked.length > 0 && (
          <li data-testid="arc-stuck">
            <span className={s.rowHead}>
              <Fork size={16} /> Stuck
            </span>
            <span className={s.rowVal}>
              {blocked.map((b) => (
                <span key={b.key}>
                  <Key>{b.key}</Key> waits on{' '}
                  {b.decision ? (
                    <>
                      <Key>{b.decision}</Key>
                      {asks.byKey(b.decision) && (
                        <>
                          {' '}
                          <Badge tone="accent">{asks.byKey(b.decision) === 'anyone' ? 'anyone here' : 'you'}</Badge>
                        </>
                      )}
                    </>
                  ) : b.owed_by === me ? (
                    <Badge tone="accent">you</Badge>
                  ) : (
                    // A party in words (BAT-158): "any person", "role owner"; and "you" beside a role the viewer may give, never beside any person (R387).
                    <>
                      <b>{owedWords(b.owed_by ?? '', me)}</b>
                      {!!b.owed_by && b.owed_by !== 'any_human' && owes(b.owed_by) && (
                        <>
                          {' '}
                          <Badge tone="accent">you</Badge>
                        </>
                      )}
                    </>
                  )}
                </span>
              ))}
              {(rollup?.blocked_count ?? 0) > 0 && <span>and {rollup!.blocked_count} more</span>}
            </span>
          </li>
        )}
        {added.length > 0 && (
          <li data-testid="arc-added-line">
            <span className={s.rowHead}>
              <Plus size={16} /> Added after the plan
            </span>
            <span className={s.rowVal}>{addedWords(added)}</span>
          </li>
        )}
        {onDropped.length > 0 && (
          <li data-testid="arc-dropped-line">
            <span className={s.rowHead}>
              <Ban size={16} /> On a dropped step
            </span>
            <span className={s.rowVal}>{addedWords(onDropped)}</span>
          </li>
        )}
        <li>
          <span className={s.rowHead}>
            <Clock size={16} /> Last change
          </span>
          <span className={s.rowVal}>
            {changedWords(lastChangeAt(t.changed.at, rollup), now)}
            {/* Who changed it is known for the arc's own change only, so it is named when that is the newest (R410). */}
            {t.changed.by && (rollup?.last_at ?? 0) <= t.changed.at ? ` · ${actorShort(t.changed.by)}` : ''}
          </span>
        </li>
      </ul>
    </Panel>
    </>
  )
}

/**
 * Paused, with Hold (arc-parent.html), from focus.get's paused entry: who
 * finishes a step under it and hands off, its ready tickets out of agents'
 * lists, each smaller arc held with it or kept running as the pause's
 * exception, and who brings it back.
 */
function ArcPaused({ t, ws, kids, now }: Pick<ArcProps, 't' | 'ws' | 'now'> & { kids: ArcChild[] | undefined }) {
  const focus = useFocus(ws).data
  const agents = useAgentsNow(ws, []).data
  const m = useSession().membership(ws)
  const row = (focus?.paused ?? []).find((p) => p.arc === t.key)
  if (!row) return null
  const held = (agents?.holdings ?? []).filter((h) => h.arc === t.key)
  const ready = readyHeldWords((kids ?? []).filter((c) => c.type !== t.type && c.category === 'ready').length)
  const smaller = (kids ?? []).filter((c) => c.type === t.type)
  const since = pausedSince(row, now)
  const note = since && (
    <span data-testid="arc-paused-since">
      {since.words}
      {since.by && (
        <>
          {' · by '}
          <b>{since.by}</b>
        </>
      )}
    </span>
  )
  return (
    <Panel title="Paused, with Hold" icon={<Pause size={16} />} testid="arc-paused-panel" note={note}>
      <ul className={s.pauseLines}>
        {held.map((h) => (
          <li key={h.key} data-testid="arc-finishing">
            <Handoff size={16} />
            <span>
              {h.actor} finishes its step on <Key>{h.key}</Key>, then hands off. <Key>{h.key}</Key> goes first when <Key>{t.key}</Key> is back.
            </span>
          </li>
        ))}
        {ready && (
          <li data-testid="arc-ready-held">
            <Pause size={16} />
            <span>
              {ready}
              <span className={s.sub}>A person can still pick one up by hand.</span>
            </span>
          </li>
        )}
        {smaller.map((c) => {
          const w = smallerPausedWords(t.key, c.key, (row.except ?? []).includes(c.key))
          return (
            <li key={c.key} data-testid="arc-smaller-paused">
              <ArcMark size={16} />
              <span>
                {w.line}
                <span className={s.sub}>{w.note}</span>
              </span>
            </li>
          )
        })}
      </ul>
      <div className={s.pauseFoot}>
        <span>
          Anyone with the projects permission at edit level brings it back, in <b>Change focus</b>.
        </span>
        {arcsLevel(m?.access, m?.arcs) === 'edit' && (
          <ButtonLink to={`/w/${ws}/arcs/focus`} data-testid="arc-paused-change">
            Change focus…
          </ButtonLink>
        )}
      </div>
    </Panel>
  )
}

/** A smaller arc's row (arc-parent.html): its title, its state, held with this arc or its own place, its tickets, who made it, and its planner; blocked and Waits on you as a ticket's row marks them. */
function SmallerArcRow({ c, arc, ws, rollup, me, asks, owes, stateLabel, now }: { c: ArcChild; arc: Pick<T, 'key' | 'parent'>; ws: string; rollup: Rollup | undefined; me: string | undefined; asks: (decision: string) => Asks; owes: (owedBy: string) => boolean; stateLabel: (s: string) => string; now: number }) {
  const wait = childWait(c.key, rollup?.blocked, me, asks, owes)
  const focus = useFocus(ws).data
  const planner = usePlanner(c.key).data
  const up = useArcWalk(arc.key, arc.parent, ws, focus).walk
  const place = placeOf(focus, { key: c.key, category: c.category }, (k) => (k === c.key ? arc.key : up(k)))
  const tickets = c.tickets === undefined ? undefined : c.tickets === 0 ? 'No tickets yet.' : `${plural(c.tickets, 'ticket')}.`
  const made = c.createdBy ? ` ${c.createdBy} made it${c.fromItem ? ' from the plan' : ''}${c.createdAt ? ` on ${dayDate(c.createdAt, now)}` : ''}.` : ''
  // Who pressed Shape this, and when, from the smaller arc's own moves (B2-G24).
  const cfg = useConfig(ws).data
  const moves = useApi(`arc.shaped:${c.key}`, () => call(() => api.GET('/v1/workspaces/{ws}/events', { params: { path: { ws }, query: { wait: 0, limit: 200, ticket: c.key, full: true, types: ['ticket.transitioned'] } } })).then((r) => r.events ?? [])).data
  const pressed = cfg && moves ? shapePressed(moves, arcWorkflowOf(cfg)) : undefined
  const shaped = pressed ? ` ${pressed.by} pressed Shape this ${new Date(pressed.at).toDateString() === new Date(now).toDateString() ? 'today at' : 'on'} ${whenWords(pressed.at, now)}.` : ''
  return (
    <li className={s.smaller} data-testid="arc-child" data-key={c.key}>
      <span className={s.smallerHead}>
        <Key>{c.key}</Key>
        <Link to={`/t/${c.key}`} className={s.smallerTitle}>
          {c.title}
        </Link>
        <span className={s.muted} data-testid="arc-smaller-planner">
          {planner ? `${planner.actor} · Planner` : 'No planner yet'}
        </span>
      </span>
      <span className={s.smallerChips}>
        <Badge outline>
          <CategoryShape category={c.category} /> {stateLabel(c.state)}
        </Badge>
        <WaitsBadge wait={wait} testid="arc-smaller-waits" />
        {place.lane === 'paused' && place.with ? (
          <Badge outline testid="arc-smaller-place">
            <Pause size={12} /> {place.running ? 'Keeps running' : `Held with ${place.with}`}
          </Badge>
        ) : (
          place.lane !== 'none' && (
            <Badge outline testid="arc-smaller-place">
              {placeWords(place)}
            </Badge>
          )
        )}
      </span>
      {wait && (
        <span className={s.sub} data-testid="arc-child-blocked">
          {stateLabel(c.state)}, blocked
          {wait.decision && (
            <>
              {' '}
              by <Key>{wait.decision}</Key>
            </>
          )}
        </span>
      )}
      {(tickets || made || shaped) && <span className={s.sub} data-testid="arc-smaller-sub">{`${tickets ?? ''}${made}${shaped}`.trim()}</span>}
      <Chevron size={16} className={s.smallerGo} />
    </li>
  )
}

/**
 * A row's wait as the viewer reads it, for a ticket's row and a smaller
 * arc's alike: "Waits on you" when it is theirs by handle, a role they may
 * give or a decision that asks them; "For anyone here" when it is theirs
 * only as any person's, a decision included (R233, R387); else otherwise.
 */
function WaitsBadge({ wait, otherwise, testid }: { wait: ReturnType<typeof childWait>; otherwise?: string; testid: string }) {
  if (!wait?.onMe) return <>{otherwise}</>
  return (
    <Badge tone="accent" testid={testid}>
      {wait.anyone ? 'For anyone here' : 'Waits on you'}
    </Badge>
  )
}

/** What a plan's rows read beside the rollup: whose waits are the viewer's (BAT-158), and, while the arc is building, who holds each ticket and which handles are agents (BAT-156). */
interface RowsRead {
  owes: (owedBy: string) => boolean
  who: boolean
  holders: ReadonlyMap<string, RowHolder>
  isAgent: (handle: string) => boolean
}

function ChildRow({ c, rollup, me, asks, rows, stateLabel, by, now, changed }: { c: ArcChild; rollup: Rollup | undefined; me: string | undefined; asks: (decision: string) => Asks; rows: RowsRead; stateLabel: (s: string) => string; by?: boolean; now: number; changed?: boolean }) {
  const b = childWait(c.key, rollup?.blocked, me, asks, rows.owes)
  const who = rows.who ? rowWho(c, rows.holders.get(c.key), b, me, now, stateLabel, rows.isAgent) : undefined
  const title = <Link to={`/t/${c.key}`}>{c.title}</Link>
  return (
    <li className={s.child} data-testid="arc-child" data-key={c.key}>
      <CategoryShape category={c.category} />
      <Key>{c.key}</Key>
      <span className={s.childTitle}>
        {changed ? (
          // Changed since the viewer's previous look at the arc (R410).
          <span>
            {title}
            <ChangedDot />
          </span>
        ) : (
          title
        )}
        {by && c.createdBy && (
          <span className={s.sub} data-testid="arc-added-by">
            Added by {c.createdBy}
            {c.createdAt ? ` · ${dayDate(c.createdAt, now)}` : ''}
          </span>
        )}
        {b && (
          <span className={s.sub} data-testid="arc-child-blocked">
            {stateLabel(c.state)}, blocked
            {b.decision && (
              <>
                {' '}
                by <Key>{b.decision}</Key>
              </>
            )}
          </span>
        )}
      </span>
      <span className={cx(s.childState, who && rw.state)}>
        {who && <RowWhoMark who={who} now={now} />}
        <WaitsBadge wait={b} otherwise={stateLabel(c.state)} testid="arc-child-waits" />
      </span>
    </li>
  )
}

/**
 * A piece of a step's evidence: a web address is a link that says where it opens (R129); an entry or an
 * attachment is named, in textClassName (beside Done, the link's size and colour).
 */
function EvidenceLink({ e, words, testid, textClassName }: { e: S['EvidenceRef']; words: string; testid?: string; textClassName?: string }) {
  if (e.url && /^https?:\/\//i.test(e.url)) {
    return (
      <OutsideLink href={e.url} noteClassName={s.muted} testid={testid}>
        {words}
      </OutsideLink>
    )
  }
  return (
    <span className={textClassName} data-testid={testid}>
      {words}
    </span>
  )
}

/**
 * The end of a step's row in Building (R394, BAT-D89 option A): a step with tickets keeps "1 of 2 done";
 * one with none shows its own state, Open, or Done with its first evidence beside it. Done opens a small
 * panel: who settled the step and when, its confidence and its evidence.
 */
export function StepState({ g, n, now, onMake, folded }: { g: PlanGroup; n: number; now: number; onMake?: () => void; folded?: boolean }) {
  const m = stepMark(g)
  // Closed tickets leave the count (BAT-241); a folded step says what is in progress and in review, and that it is not settled.
  const count = stepCount(g)
  // An open step no ticket is made from says so, with Make one for whoever may make it (R408); one settled on its own stays Open.
  const none = m.state === 'open' && !g.item.made_count
  const it = g.item
  const ev = it.evidence ?? []
  const done = m.state === 'done'
  return (
    <span className={s.stepState} data-testid="arc-step-state">
      {m.count && (
        <span className={s.muted}>
          <b>{count.done}</b> of {count.of} done
          {folded && foldedExtras(g)}
          {folded && notSettled(g) && ' · not settled'}
        </span>
      )}
      {none && (
        <span className={s.noTicketMark}>
          <Badge tone="warning" outline testid="arc-step-no-ticket">
            No ticket
          </Badge>
          {onMake && (
            <Button variant="link" size="sm" onClick={onMake} aria-label={`Make a ticket from step ${n}`} data-testid="arc-step-make">
              Make one
            </Button>
          )}
        </span>
      )}
      {m.state === 'open' && !none && (
        <Badge outline testid="arc-step-open">
          Open
        </Badge>
      )}
      {folded && !m.count && notSettled(g) && <span className={s.muted}>· not settled</span>}
      {done && (
        <Popover
          label={`Step ${n}, done`}
          name={`Step ${n} is done: who settled it${ev.length > 0 ? ', and its evidence' : ''}`}
          text={<Badge tone="success">Done</Badge>}
          variant="ghost"
          size="sm"
          className={s.stateButton}
          panelClassName={s.statePanel}
          testid="arc-step-done"
        >
          {() => (
            <>
              <p className={s.stateHead}>
                <Badge tone="success">Done</Badge>
                {it.confidence && <span className={s.muted}>{it.confidence}</span>}
              </p>
              <p data-testid="arc-step-settled">{settledWords(it, g.children.length, now)}</p>
              {ev.length > 0 && (
                <div className={s.stateRow}>
                  <b>Evidence</b>
                  <ul className={s.stateEvidence}>
                    {ev.map((e, j) => (
                      <li key={j}>
                        <EvidenceLink e={e} words={e.url ? e.url.replace(/^https?:\/\//i, '') : evidenceWords(e)} />
                        {e.url_kind && <span className={s.kindTag}>{kindWords(e.url_kind)}</span>}
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}
        </Popover>
      )}
      {done && ev[0] && <EvidenceLink e={ev[0]} words={evidenceWords(ev[0])} testid="arc-step-evidence" textClassName={s.stepEvidence} />}
    </span>
  )
}

/**
 * The plan, by phase, its live steps only: a dropped step is listed apart, closed, under Dropped steps.
 * Shaping and Plan review: the plan's items as a draft, each with the
 * tickets made from it so far. Building: Plan and tickets, each item with its done
 * when and the tickets made from it, then those added after the plan, then
 * those made from a step since dropped.
 * Checking and Done: the outcome against the approved plan, each item met
 * or not with its evidence, then the leftovers dropped with their reasons.
 * A smaller arc inside it is listed on its own, before the plan.
 */
export function ArcPlan({ t, ws, rollup, me, roles, now, stateLabel, approved, phase, seen }: ArcProps & { approved?: { by: string; at: number } }) {
  const asks = useAsksMe({ ws, rollup }).byKey
  // The tickets changed since the viewer's previous look (R410), each marked "changed".
  const changed = new Set(seen?.count ? (seen.keys ?? []) : [])
  // Add a smaller arc opens New arc, which files an arc for anyone but a viewer.
  const mayFile = useSession().membership(ws)?.access !== 'viewer'
  const kids = useArcChildren(ws, t.key)
  const list = useArcItems(t.key)
  const planner = usePlanner(t.key).data?.actor
  const outcome = phase === 'checking' || phase === 'done'
  // The steps whose detail is open (BAT-143), closed by default; the step a "..." chose to edit.
  // #step-<id> (an FYI row's Open, R393) opens that step's detail and scrolls to the step once the plan is read.
  const { hash } = useLocation()
  const linked = hash.startsWith('#step-') ? decodeURIComponent(hash.slice('#step-'.length)) : undefined
  const [opened, setOpened] = useState<ReadonlySet<string>>(() => new Set(linked ? [linked] : []))
  const [editing, setEditing] = useState<string>()
  // The step Make one makes a ticket from, and whether Make a ticket for each step… is open (R408).
  const [making, setMaking] = useState<StepRef>()
  const [makeAll, setMakeAll] = useState(false)
  // While it is built, steps fold by the viewer's mode (BAT-241, BAT-D113); each step's own choice lasts the tab's session.
  const fold = useStepOpen(t.key, me, linked)
  const foldBy = useFoldMode(ws)
  const wfStates = useConfig(ws).data?.config.workflow?.states ?? []
  const read = !!list.data && !!kids.data
  useEffect(() => {
    if (!linked || !read) return
    if (!fold.open(linked, true)) fold.setOpen(linked, true)
    setOpened((o) => (o.has(linked) ? o : new Set(o).add(linked)))
    requestAnimationFrame(() => document.getElementById(`step-${linked}`)?.scrollIntoView({ block: 'start' }))
  }, [linked, read])
  const m = useSession().membership(ws)
  // A step's edit is for a person at the arcs permission's edit level, in shaping and plan review.
  const mayEdit = m?.access !== 'viewer' && arcsLevel(m?.access, m?.arcs) === 'edit'
  // The rows' text and Done when are whole (readItems); the outcome reads each item for its evidence and drop reason, again when its version moves,
  // through the same kept reads, so a row readItems read whole is not read twice (wholeItem, R372).
  // Building reads the steps that show their own state settled (R394): each done one no ticket was made from, for who settled it, when and its evidence.
  // Every phase reads each dropped step whole, for its reason and who dropped it, under Dropped steps.
  const building = !outcome && phase !== 'shaping' && phase !== 'plan-review'
  const settled = (list.data?.items ?? []).filter((i) => outcome || i.state === 'dropped' || (building && !!kids.data && i.state === 'done' && !kids.data.some((c) => c.fromItem === i.id)))
  const sig = settled.map((i) => `${i.id}.${i.version}`).join(',')
  const whole = useApi(sig ? `arc.items.whole:${t.key}:${sig}` : null, async () => {
    const short = settled
    const got = await inBatches(short, 6, (i) => wholeItem(t.key, i))
    return new Map(short.map((i, n) => [i.id, got[n]] as const))
  })
  // Who works on each ticket while the arc builds (BAT-156): the board read the side panel shares (useAgentsNow's key), and the members for which assignees are agents.
  const owes = useOwes(ws, me, roles)
  const agents = useAgentsNow(outcome ? undefined : ws, []).data
  const team = useTeamMembers(outcome ? null : [ws]).data
  const rows: RowsRead = {
    owes,
    who: !outcome,
    holders: new Map((agents?.holdings ?? []).flatMap((h): [string, RowHolder][] => (h.arc === t.key && h.lease ? [[h.key, { actor: h.actor, human: h.human, host: h.host, responsible: h.responsible, ...h.lease }]] : []))),
    isAgent: (h) => !!team?.some((w) => w.members.some((m) => m.handle === h && m.kind === 'agent')),
  }
  const children = kids.data
  const items = list.data
  const error = kids.error ?? list.error
  // A read again that failed leaves the plan as it was read before (ArcReadAgain says so); a first one that failed, or one that says the project is no longer this person's to see, leaves none.
  if (error && (!children || !items)) return <ErrorState error={error} what="The plan" onRetry={() => arcReadAgain(kids, list)} />
  if (!children || !items) return null
  const smaller = children.filter((c) => c.type === t.type)
  const all = (items.items ?? []).map((i) => ({ ...i, ...whole.data?.get(i.id) }))
  // The plan lists and numbers its live steps only, in every phase; the dropped ones are apart, under Dropped steps.
  const { groups, added, dropped: onDropped, gone } = planGroups(all, children.filter((c) => c.type !== t.type))
  // After the steps: the tickets added after the plan (made from no step, before its approval), then those made from a step since dropped (R405).
  const extras = [
    { list: added, testid: 'arc-added', icon: <Plus size={14} />, head: building || outcome ? 'Added after the plan' : 'Made from no step', note: building || outcome ? 'Found while building. Agents may add tickets to a project; each one shows here, so the project’s growth is plain.' : 'Made from no step of the plan. Agents may add tickets to a project; each one shows here.' },
    { list: onDropped, testid: 'arc-on-dropped', icon: <Ban size={14} />, head: 'On a dropped step', note: 'Made from a step the plan has since dropped; move each onto an open step.' },
  ]
  // A step's detail: "Details" ends its Done when, and opens the detail beneath the step (BAT-143, option A).
  const detailId = (id: string) => `step-detail-${id}`
  const flip = (id: string) =>
    setOpened((o) => {
      const next = new Set(o)
      if (!next.delete(id)) next.add(id)
      return next
    })
  const whenLine = (it: (typeof groups)[number]['item'], n: number) => {
    const toggle = it.has_detail ? <DetailsToggle n={n} open={opened.has(it.id)} controls={detailId(it.id)} onToggle={() => flip(it.id)} /> : null
    if (!it.done_when && !toggle) return null
    return (
      <p className={s.doneWhen}>
        {it.done_when ? <b>Done when</b> : <span />}
        <span>
          {it.done_when}
          {it.done_when && toggle ? ' ' : ''}
          {toggle}
        </span>
      </p>
    )
  }
  const detailOf = (it: (typeof groups)[number]['item'], n: number) => it.has_detail && opened.has(it.id) && <StepDetail arc={t.key} row={{ id: it.id, version: it.version ?? 0 }} n={n} id={detailId(it.id)} />
  // Expand all opens every step's detail, each at its 12-line cap, only when two or more steps have one; it sits beside the head's words, outside them.
  const withDetail = groups.filter((g) => g.item.has_detail).map((g) => g.item.id)
  const allOpen = withDetail.length > 0 && withDetail.every((id) => opened.has(id))
  const head = (words: ReactNode) => (
    <span className={s.planHead}>
      {withDetail.length >= 2 && (
        <Button variant="link" size="sm" onClick={() => setOpened(allOpen ? new Set() : new Set(withDetail))} data-testid="arc-expand-all">
          {allOpen ? 'Collapse all' : 'Expand all'}
        </Button>
      )}
      {words !== null && (
        <span className={s.muted} data-testid="arc-plan-head">
          {words}
        </span>
      )}
    </span>
  )
  const smallerPanel = smaller.length > 0 && (
    <Panel
      title="Efforts"
      icon={<ArcMark size={16} />}
      count={smaller.length}
      action={
        mayFile && (
          <ButtonLink to={`/w/${ws}/arcs/new?parent=${encodeURIComponent(t.key)}`} variant="ghost" size="sm" icon={<Plus size={14} />} data-testid="arc-add-smaller">
            Add an effort
          </ButtonLink>
        )
      }
      testid="arc-smaller"
    >
      <ul className={s.children}>
        {smaller.map((c) => (
          <SmallerArcRow key={c.key} c={c} arc={t} ws={ws} rollup={rollup} me={me} asks={asks} owes={owes} stateLabel={stateLabel} now={now} />
        ))}
      </ul>
      <p className={s.note}>
        An effort is a project like any other, with its own brief, plan, steps and page. It goes where {t.key} goes in the focus unless the focus ranks it on its own. Pausing {t.key} lists its efforts, each ticked to be held; one left unticked keeps running.
      </p>
    </Panel>
  )
  // Over the tickets on no step, the ask that sorts them and what came of it; alone in their place once each is on a step (BAT-182).
  const sorts = mayEdit && (building || outcome) && t.category !== 'done' && t.category !== 'closed' && groups.length > 0
  const sortLine = sorts && <SortLine ws={ws} arc={t.key} children={children} groups={groups} none={added} now={now} alone={added.length === 0} className={s.item} />
  const extrasList = extras.map(
    (x) =>
      x.list.length > 0 && (
        <section key={x.testid} className={s.item} data-testid={x.testid}>
          <h3 className={s.itemHead}>
            <span className={s.addedHead}>
              {x.icon} {x.head}
            </span>
            <span className={s.count}>{x.list.length}</span>
          </h3>
          {outcome && x.list === added && sortLine}
          {outcome ? (
            <div className={s.facts}>
              <div className={s.doneWhen}>
                <b>Tickets</b>
                <ul className={s.itemTickets}>
                  {x.list.map((c) => (
                    <ChildRow key={c.key} c={c} rollup={rollup} me={me} asks={asks} rows={rows} stateLabel={stateLabel} now={now} changed={changed.has(c.key)} by />
                  ))}
                </ul>
              </div>
            </div>
          ) : (
            <>
              <p className={s.note}>{x.note}</p>
              {x.list === added && sortLine}
              <ul className={s.children}>
                {x.list.map((c) => (
                  <ChildRow key={c.key} c={c} rollup={rollup} me={me} asks={asks} rows={rows} stateLabel={stateLabel} now={now} changed={changed.has(c.key)} by />
                ))}
              </ul>
            </>
          )}
        </section>
      ),
  )
  const extrasView = (
    <>
      {added.length === 0 && sortLine}
      {extrasList}
    </>
  )
  // The dropped steps, apart and closed, after the plan (Shaping to Building; Checking lists them as its leftovers): each with why, who dropped it and the tickets still on it.
  const goneView = !outcome && gone.length > 0 && (
    <Disclosure summary={`Dropped steps (${gone.length})`} plain flush className={s.gone} testid="arc-dropped-steps">
      <ul className={s.leftovers}>
        {gone.map((g) => (
          <li key={g.item.id} data-testid="arc-dropped-step">
            <b>{g.item.text}</b>
            <span className={s.sub} data-testid="arc-drop-reason">
              {dropWords(g.item, !!whole.data?.has(g.item.id))}
            </span>
            <span className={s.sub} data-testid="arc-step-settled">
              {settledWords(g.item, g.children.length, now)}
            </span>
            {g.children.length > 0 && (
              <span className={s.sub} data-testid="arc-dropped-tickets">
                Still on it:{' '}
                {g.children.map((c, j) => (
                  <span key={c.key}>
                    {j ? ', ' : ''}
                    <Link to={`/t/${c.key}`}>{c.key}</Link>
                  </span>
                ))}
              </span>
            )}
          </li>
        ))}
      </ul>
    </Disclosure>
  )
  if (phase === 'shaping' || phase === 'plan-review') {
    if (groups.length === 0 && added.length === 0 && onDropped.length === 0 && gone.length === 0) return smallerPanel || null
    // Tickets may be made from the steps while shaping; none is taken until the plan is approved (claim.take's not_approved).
    const anyTicket = planTally({ groups, added, dropped: onDropped }).tickets > 0
    return (
      <>
        {smallerPanel}
        {/* In Plan review the plan is what is reviewed: framed, its head the review of its steps (d15c); its tickets wait on the approval, muted. */}
        <Panel
          title={planTitle(phase, groups.length)}
          icon={phase === 'shaping' ? <Flag size={16} /> : undefined}
          action={phase === 'shaping' ? head('A draft') : withDetail.length >= 2 ? head(null) : undefined}
          id="plan"
          testid="arc-plan"
          className={phase === 'plan-review' ? s.review : undefined}
          data={{ phase }}
        >
          {groups.map((g, i) => (
            <section key={g.item.id} id={`step-${g.item.id}`} className={s.item} data-testid="arc-item">
              <h3 className={s.itemHead}>
                <span className={s.itemN}>{i + 1}</span>
                <span className={s.itemText}>{g.item.text}</span>
                {/* In Plan review a step settled done with no ticket shows Building's Done mark (R394). */}
                {phase === 'plan-review' && stepMark(g).state === 'done' && <StepState g={g} n={i + 1} now={now} />}
                {mayEdit && (
                  <span className={s.stepMenu}>
                    <Popover label={`More for step ${i + 1}: ${g.item.text}`} text={null} icon={<Dots size={14} />} variant="ghost" size="sm" fixed testid="arc-step-menu">
                      {(close) => (
                        <PopoverItem
                          icon={<Pencil size={14} />}
                          onClick={() => {
                            close()
                            setEditing(g.item.id)
                          }}
                          testid="arc-step-edit"
                        >
                          Edit the step…
                        </PopoverItem>
                      )}
                    </Popover>
                  </span>
                )}
              </h3>
              {whenLine(g.item, i + 1)}
              {detailOf(g.item, i + 1)}
              {(g.children.length > 0 || (phase === 'plan-review' && hasNone(g.item))) && (
                <ul className={s.children}>
                  {g.children.map((c) => (
                    <ChildRow key={c.key} c={c} rollup={rollup} me={me} asks={asks} rows={rows} stateLabel={stateLabel} now={now} changed={changed.has(c.key)} />
                  ))}
                  {g.children.length === 0 && (
                    // In Plan review a step no ticket is made from says so, with Make one for whoever may make it (R408); while shaping the step is a draft, so it lists its tickets alone.
                    <li className={s.noTicket} data-testid="arc-step-none">
                      <Badge tone="warning" outline>
                        No ticket yet
                      </Badge>
                      <span className={s.muted}>{planner ?? 'The planner'} hasn’t opened one</span>
                      {mayFile && (
                        <Button variant="link" size="sm" onClick={() => setMaking({ id: g.item.id, n: i + 1, text: g.item.text })} aria-label={`Make a ticket from step ${i + 1}`} data-testid="arc-step-make">
                          Make one from the step
                        </Button>
                      )}
                    </li>
                  )}
                </ul>
              )}
            </section>
          ))}
          {extrasView}
          {goneView}
          <p className={s.note} data-testid="arc-plan-note">
            {anyTicket ? (mayEdit ? 'Tickets under this plan wait until you approve it.' : 'Tickets under this plan wait until it is approved.') : `No ticket yet: ${planner ?? 'the planner'} opens one for each piece of a step.`}
          </p>
        </Panel>
        {making && <MakeOneDialog ws={ws} arc={t.key} step={making} onClose={() => setMaking(undefined)} />}
        {editing && (
          <EditItemDialog
            step
            ticket={t.key}
            id={editing}
            members={[]}
            me={me ?? ''}
            onClose={() => setEditing(undefined)}
            onDone={() => {
              invalidate(itemsKey(t.key))
              invalidate(`item.get:${t.key}:${editing}`)
              setEditing(undefined)
            }}
          />
        )}
      </>
    )
  }
  const left = outcome ? all.filter((i) => i.state === 'dropped') : []
  if (groups.length === 0 && added.length === 0 && onDropped.length === 0 && gone.length === 0) return smallerPanel || null
  // Building: an arc whose open steps all have no ticket says so at the top of its plan (R408); one with a ticket on any open step marks the others alone.
  const openSteps = phase === 'building' ? groups.filter((g) => g.item.state === 'open') : []
  // Which steps the mode folds, read on every render (a claim's holder arrives after the rows); a step's own choice comes first.
  const foldFacts = { held: (k: string) => rows.holders.has(k), onMe: (c: ArcChild) => !!childWait(c.key, rollup?.blocked, me, asks, owes)?.onMe }
  const folds = groups.map((g) => building && stepFolds(foldBy.mode, g, foldFacts))
  const foldedN = building ? groups.filter((g, i) => !fold.open(g.item.id, folds[i]!)).length : 0
  const openNone = openSteps.filter((g) => !g.item.made_count).length
  return (
    <>
    {smallerPanel}
    <Panel
      title={outcome ? 'Outcome, against the approved plan' : 'Plan and tickets'}
      icon={<Flag size={16} />}
      action={head(
        <>
          {approved ? `Approved by ${approved.by} · ${dayDate(approved.at, now)} · ` : ''}
          {planCounts(groups, [...added, ...onDropped], stateLabel)}
          {smaller.length > 0 ? ` · ${plural(smaller.length, 'effort')}` : ''}
        </>,
      )}
      id="plan"
      testid="arc-plan"
      data={{ phase }}
    >
      {openNone > 0 && openNone === openSteps.length && (
        <div className={s.noTickets} data-testid="arc-no-tickets">
          <p>
            <b>{`${plural(openNone, 'step')} ${openNone === 1 ? 'has' : 'have'} no ticket.`}</b> {planner ?? 'The planner'} opens a ticket for each piece of work from its step, or settles the step.
          </p>
          {mayFile && (
            <Button variant="primary" size="sm" onClick={() => setMakeAll(true)} aria-haspopup="dialog" data-testid="arc-make-all-open">
              Make a ticket for each step…
            </Button>
          )}
        </div>
      )}
      {building && groups.length > 0 && <FoldRow folded={foldedN} steps={groups.length} mode={foldBy.mode} workspace={foldBy.workspace} error={foldBy.error} onAll={fold.setAll} onMode={(m) => { fold.modeChosen(); void foldBy.choose(m) }} />}
      {groups.map((g, i) => {
        const open = !building || fold.open(g.item.id, folds[i]!)
        const closed = building ? g.children.filter((c) => c.category === 'closed') : []
        const shown = open ? (building ? g.children.filter((c) => c.category !== 'closed') : g.children) : waitingRows(g, (c) => childWait(c.key, rollup?.blocked, me, asks, owes))
        return (
        <section key={g.item.id} id={`step-${g.item.id}`} className={s.item} data-testid="arc-item" data-folded={building ? String(!open) : undefined}>
          <h3 className={s.itemHead}>
            <span className={s.itemN}>{i + 1}</span>
            <span className={s.itemText}>{g.item.text}</span>
            {outcome ? (
              <Badge tone={g.item.state === 'done' ? 'success' : 'warning'} testid="arc-met">
                {g.item.state === 'done' ? 'Met' : 'Not met'}
              </Badge>
            ) : (
              <StepState g={g} n={i + 1} now={now} folded={!open} onMake={mayFile && phase === 'building' ? () => setMaking({ id: g.item.id, n: i + 1, text: g.item.text }) : undefined} />
            )}
            {building && <FoldButton n={i + 1} text={g.item.text} open={open} controls={`step-body-${g.item.id}`} onToggle={() => fold.setOpen(g.item.id, !open)} />}
          </h3>
          <div className={outcome ? s.facts : undefined} id={`step-body-${g.item.id}`}>
          {open && whenLine(g.item, i + 1)}
          {open && detailOf(g.item, i + 1)}
          {outcome && (g.item.evidence ?? []).length > 0 && (
            <p className={s.doneWhen} data-testid="arc-evidence">
              <b>Evidence</b>
              <span className={s.evidence}>
                {(g.item.evidence ?? []).map((e, j) =>
                  e.url ? (
                    <a key={j} href={e.url} rel="noreferrer">
                      {e.url.replace(/^https?:\/\//, '')}
                    </a>
                  ) : (
                    <span key={j}>{e.entry ? 'An entry on the project' : 'An attachment'}</span>
                  ),
                )}
              </span>
            </p>
          )}
          {outcome ? (
            g.children.length > 0 && (
              // Checking and Done list each item's tickets inside it, under a Tickets label (arc-checking.html).
              <div className={s.doneWhen} data-testid="arc-item-tickets">
                <b>Tickets</b>
                <ul className={s.itemTickets}>
                  {g.children.map((c) => (
                    <ChildRow key={c.key} c={c} rollup={rollup} me={me} asks={asks} rows={rows} stateLabel={stateLabel} now={now} changed={changed.has(c.key)} />
                  ))}
                </ul>
              </div>
            )
          ) : (
            (shown.length > 0 || (open && closed.length > 0)) && (
              <ul className={s.children}>
                {shown.map((c) => (
                  <ChildRow key={c.key} c={c} rollup={rollup} me={me} asks={asks} rows={rows} stateLabel={stateLabel} now={now} changed={changed.has(c.key)} />
                ))}
                {open && closed.length > 0 && <ClosedFold id={g.item.id} closed={closed} label={stateLabel} required={(st) => wfStates.find((x) => x.name === st)?.required_fields ?? []} />}
              </ul>
            )
          )}
          </div>
        </section>
        )
      })}
      {extrasView}
      {goneView}
    </Panel>
    {left.length > 0 && (
      // The leftovers, settled, as their own panel after the outcome (arc-checking.html).
      <Panel title="Leftovers, settled" icon={<Handoff size={16} />} count={left.length} testid="arc-leftovers">
        <ul className={s.leftovers}>
          {left.map((i) => (
            <li key={i.id} data-testid="arc-leftover">
              <b>{i.text}</b>
              {i.drop_reason && <span className={s.sub}>{i.drop_reason}</span>}
            </li>
          ))}
        </ul>
      </Panel>
    )}
    {making && <MakeOneDialog ws={ws} arc={t.key} step={making} onClose={() => setMaking(undefined)} />}
    {makeAll && <MakeAllDialog arc={t.key} steps={openNone} onClose={() => setMakeAll(false)} />}
    </>
  )
}

/**
 * The brief as New project wrote it, first on the project's page and folded
 * (R468, bat7 C): Idea (the goal), the no-gos one per line and Done when;
 * Show the whole brief opens Needs, Nice-to-haves, Ideas to explore and Rough
 * size in place. Notes the current view cut for length are read whole
 * (summary.get); until they are, the brief says where it was cut, with Read
 * it whole (BAT-210). built is false while nothing of the project is
 * finished, so nothing says What was built.
 */
export function ArcBrief({ t, summary, design, built = true }: { t: T; summary: S['SummaryView'] | undefined; design?: string; built?: boolean }) {
  const [open, setOpen] = useState(false)
  // The current view cuts notes to 400 characters; a summary marked truncated with shorter notes had only its evidence cut.
  const notesCut = !!summary?.truncated && [...summary.notes].length >= 400
  const whole = useApi(notesCut ? keys.summary(t.key) : null, () => getSummary(t.key))
  const notes = (notesCut ? whole.data?.notes : undefined) ?? summary?.notes ?? ''
  const b = parseBrief(notes)
  const cutIn = notesCut && !whole.data ? (cutSection(notes) ?? 'fold') : undefined
  const noGos = noGosOf(t.fields as Record<string, unknown> | undefined)
  const shown: [string, string, ReactNode][] = [
    ['idea', 'Idea', summary?.goal],
    ['noGos', 'No-gos', noGos.length ? <ul>{noGos.map((n, i) => <li key={i}>{n}</li>)}</ul> : undefined],
    ['doneWhen', 'Done when', b.doneWhen],
  ]
  const rest = BRIEF_SECTIONS.filter(([k]) => k !== 'doneWhen' && b[k]).map(([k, head]) => [k, head, b[k]] as [string, string, ReactNode])
  // A cut in a part the fold hides is said on the fold's line.
  const markAt = cutIn && (cutIn === 'doneWhen' || (open && rest.some(([k]) => k === cutIn)) ? cutIn : 'fold')
  const cut = cutIn && (
    <span className={s.briefCut} data-testid="arc-brief-cut">
      {' … '}cut here ·{' '}
      <button
        type="button"
        className={s.briefMore}
        onClick={() => {
          setOpen(true)
          void whole.reload()
        }}
      >
        Read it whole
      </button>
    </span>
  )
  const rows = [...shown, ...(open ? rest : [])].filter(([, , v]) => v)
  return (
    <Panel title="Brief" note={`by ${actorShort(t.created_by)}`} testid="arc-brief" data={{ open: open ? 'true' : 'false' }}>
      {!rows.length && !rest.length && <p className={s.empty}>No brief written yet.</p>}
      <dl className={s.brief}>
        {rows.map(([k, head, v]) => (
          <div key={k}>
            <dt>{head}</dt>
            <dd>
              {v}
              {markAt === k && cut}
            </dd>
          </div>
        ))}
        {/* From Building on, its part of Progress (BAT-66); `design` is the workspace. */}
        {design && built && (
          <div data-testid="arc-built-row">
            <dt>Built</dt>
            <dd>
              <Link to={`/w/${design}/progress?arc=${t.key}`}>What was built</Link>
            </dd>
          </div>
        )}
        {/* The Design row is the brief's last row there (R360). */}
        {design && <ArcDesignRow ws={design} arc={t.key} />}
      </dl>
      {(rest.length > 0 || markAt === 'fold') && (
        <p className={s.briefFold} data-testid="arc-brief-fold">
          {rest.length > 0 && (
            <button type="button" className={s.briefMore} aria-expanded={open} onClick={() => setOpen(!open)} data-testid="arc-brief-more">
              {open ? 'Fold the brief' : 'Show the whole brief'}
              <Chevron size={14} className={open ? s.briefUp : s.briefDown} />
            </button>
          )}
          {!open && rest.length > 0 && <span>{listWords(rest.map(([, head], i) => (i ? head.toLowerCase() : head)))}</span>}
          {markAt === 'fold' && cut}
        </p>
      )}
    </Panel>
  )
}

/** "Needs, nice-to-haves and rough size". */
const listWords = (xs: readonly string[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`)

/**
 * In Shaping and Plan review, the panel under the brief (arc-shaping.html,
 * R468): the summary's status and next step as the planner keeps them, the
 * Design row last (R360), then who wrote the summary, when, and its
 * revision. Its goal is the brief's Idea, so it has no Goal row. In Plan
 * review, with nothing written and no design documents, it is one quiet line.
 */
export function ArcSummary({ ws, arc, summary, now, phase }: { ws: string; arc: string; summary: S['SummaryView'] | undefined; now: number; phase?: string }) {
  const docs = useArcDocs(ws, arc)
  if (!summary) return null
  const e = summary.edited
  // No Goal row: the brief above says it, as its Idea (R468).
  const rows: [string, string | undefined][] = [
    ['Status', summary.status],
    ['Next step', summary.next_step],
  ]
  // In Plan review, nothing written and no design documents: one quiet line, so the call stays close under the brief.
  if (phase === 'plan-review' && !rows.some(([, v]) => v) && !docs.error && !docs.data?.docs?.length)
    return (
      <p className={s.summaryNone} data-testid="arc-summary">
        No summary written yet.
      </p>
    )
  return (
    <Panel label="Summary" testid="arc-summary">
      {!rows.some(([, v]) => v) && <p className={s.empty}>No summary written yet.</p>}
      <dl className={s.brief}>
        {rows
          .filter(([, v]) => v)
          .map(([head, v]) => (
            <div key={head}>
              <dt>{head}</dt>
              <dd>{v}</dd>
            </div>
          ))}
        <ArcDesignRow ws={ws} arc={arc} />
      </dl>
      {e && (
        <p className={s.summaryBy} data-testid="arc-summary-by">
          Summary by {e.by?.handle ?? actorShort(e.by)} · {whenWords(e.at, now)} · revision {summary.version}
        </p>
      )}
    </Panel>
  )
}

/** The arc's newest review entry written after `after`, whole for its verdict (entry.get); null when there is none. */
function useLastReview(key: string | undefined, after: number) {
  return useApi(key ? `arc.review:${key}:${after}` : null, async () => {
    const rows = (await call(() => api.GET('/v1/tickets/{key}/entries', { params: { path: { key: key! }, query: { type: ['review'], state: 'all', limit: 50 } } }))).entries ?? []
    const last = rows.filter((r) => r.created_at > after).reduce<(typeof rows)[number] | undefined>((a, r) => (!a || r.created_at > a.created_at ? r : a), undefined)
    return last ? getEntry(key!, last.id) : null
  })
}

/**
 * The reviewer's verdict where the approver approves: "What rev-1 said" in
 * Plan review (plan-review.html), and in Checking "Reviewed against the
 * plan" (arc-checking.html) from a review written after the plan's approval.
 */
function ArcReview({ t, phase, now, after }: { t: T; phase: ArcPhase; now: number; after: number }) {
  const r = useLastReview(t.key, after).data
  if (!r) return null
  const by = r.created.by?.handle ?? actorShort(r.created.by)
  const ready = r.verdict === 'READY'
  const checking = phase === 'checking'
  return (
    <Panel title={checking ? 'Reviewed against the plan' : `What ${by} said`} icon={<Check size={16} />} testid="arc-review">
      <p className={s.reviewHead}>
        <b>{by}</b>
        {r.verdict && (
          <Badge tone={ready ? 'success' : 'warning'} testid="arc-review-verdict">
            {checking ? (ready ? 'Matches the plan' : 'Does not match the plan') : ready ? 'Ready' : 'Not ready'}
          </Badge>
        )}
        <span className={s.muted}>{whenWords(r.created.at, now)}</span>
      </p>
      <Markdown text={r.body} compact className={s.reviewBody} />
    </Panel>
  )
}

/** The arc's answered decisions, each with its answer: decision.list's rows carry none without a search, so each is read from its card. */
function useSettled(key: string | undefined) {
  return useApi(key ? `arc.settled:${key}` : null, async () => {
    const list = (await call(() => api.GET('/v1/decisions', { params: { query: { ticket: key!, state: 'answered', limit: 50 } } }))).decisions ?? []
    const got = await inBatches(list, 6, (d) => getDecision(d.key, true).catch(() => undefined))
    return list.map((d, i) => ({ ...d, answer: got[i]?.decision.effective_answer, own: !!got[i] && agentsOwn(got[i].decision) }))
  })
}

/** Settled while shaping (plan-review.html): the decisions on the arc that are answered, each with its answer, who answered and when. */
function ArcSettled({ t, now }: { t: T; now: number }) {
  const rows = useSettled(t.key).data
  if (!rows?.length) return null
  return (
    <Panel title="Settled while shaping" icon={<Fork size={16} />} count={rows.length} testid="arc-settled">
      <ul className={s.settled}>
        {rows.map((d) => {
          const a = d.answer
          // What an agent decided without asking is its title too: said once.
          const words = a && !(d.own && a.text === d.question) && (a.text || a.option)
          return (
            <li key={d.key}>
              <span className={s.settledHead}>
                <Key>{d.key}</Key> <Badge>{kindWords(d.kind)}</Badge> {d.own ? <DecisionState state="answered" pending={d.ratification === 'pending'} own /> : <Badge {...stateLook('answered')}>answered</Badge>}
              </span>
              <b><KeyText text={d.question} /></b>
              {words && <span className={s.settledAnswer}>{words}</span>}
              {a && (
                <span className={s.muted}>
                  {a.by?.handle ?? actorShort(a.by)}
                  {d.own && (a.by?.kind === 'agent' ? ' decided it without asking' : ' changed it')} · {dayDate(a.at, now)}
                </span>
              )}
            </li>
          )
        })}
      </ul>
    </Panel>
  )
}

/** Try again on the project's tickets and steps: what failed of the two is read again. */
const arcReadAgain = (...reads: { error?: unknown; reload: () => Promise<void> }[]) => Promise.all(reads.map((r) => (r.error ? r.reload() : undefined)))

/** Over How it is going and the plan: that a read again of the tickets or the steps failed, while the page keeps those read before (BAT-293). */
export function ArcReadAgain({ t, ws }: Pick<ArcProps, 't' | 'ws'>) {
  const kids = useArcChildren(ws, t.key)
  const list = useArcItems(t.key)
  if (!kids.data || !list.data) return null
  return <ErrorState error={kids.error ?? list.error} what="the plan" title="The plan and its tickets could not be read again. The page shows what was read before." onRetry={() => arcReadAgain(kids, list)} />
}

/** Size in Plan review: the tickets under the arc so far. Effort and a budget have no field yet. */
function ArcSize({ t, ws }: { t: T; ws: string }) {
  const tickets = useArcChildren(ws, t.key).data?.filter((c) => c.type !== t.type)
  if (!tickets) return null
  return (
    <Panel title="Size" icon={<Clock size={16} />} testid="arc-size">
      <dl className={s.pairs}>
        <div>
          <dt>Tickets</dt>
          <dd data-testid="arc-size-tickets">{tickets.length}</dd>
        </div>
      </dl>
    </Panel>
  )
}

/**
 * The arc's empty Decisions line (BAT-111): the panel lists the arc's own
 * decisions, so it names those its tickets wait on, read from the rollup's
 * open waits. A decision whose answer waits on a ratification that holds its
 * tickets is still waited on, so the line says "wait on", not "open".
 */
export function ArcDecisionsNone({ rollup }: { rollup: Rollup | undefined }) {
  const keys = decisionKeys(rollup?.blocked)
  if (!keys.length) return <>None on this project, and its tickets wait on none.</>
  return (
    <>
      None on this project itself; its tickets wait on{' '}
      {keys.map((k, i) => (
        <span key={k}>
          {i ? ', ' : ''}
          <Link to={`/d/${k}`}>{k}</Link>
        </span>
      ))}
      .
    </>
  )
}

/** Focus: where the project sits in the focus, where it was before a pause, and the release. */
function ArcFocus({ t, ws, now }: Pick<ArcProps, 't' | 'ws' | 'now'>) {
  const focus = useFocus(ws).data
  const place = placeOf(focus, { key: t.key, category: t.category }, useArcWalk(t.key, t.parent, ws, focus).walk)
  const paused = (focus?.paused ?? []).find((p) => p.arc === t.key)
  return (
    <Panel title="Focus" icon={<Calendar size={16} />} action={<Link to={`/w/${ws}/arcs`} className={s.toArcs}>Projects <ArrowRight size={14} /></Link>} testid="arc-focus">
      <dl className={s.pairs}>
        <div>
          <dt>Position</dt>
          <dd data-testid="arc-position">{positionWords(focus, t.key, placeWords(place))}</dd>
        </div>
        {paused?.at !== undefined && (
          <div>
            <dt>Before</dt>
            <dd data-testid="arc-before">{beforeWords(paused)}</dd>
          </div>
        )}
        {focus?.release && (
          <div>
            <dt>Release</dt>
            <dd>
              <b>{focus.release.name}</b>
              {focus.release.date ? ` · ${dueWords(focus.release.date, now)}` : ''}
            </dd>
          </div>
        )}
      </dl>
    </Panel>
  )
}

/** The agents on the project: in Now, those holding its tickets and its cap; paused, those finishing. */
function ArcAgents({ t, ws, now }: Pick<ArcProps, 't' | 'ws' | 'now'>) {
  const focus = useFocus(ws).data
  const held = (useAgentsNow(ws, []).data?.holdings ?? []).filter((h) => h.arc === t.key)
  const row = (focus?.now ?? []).find((r) => r.arc === t.key)
  const paused = (focus?.paused ?? []).find((p) => p.arc === t.key)
  const finishing = [...new Set(held.map((h) => h.actor))]
  return (
    <>
      {row && (
        <Panel title="Agents on this project" action={<span className={s.muted}><b>{held.length}</b> · at least {row.at_least}</span>} testid="arc-agents">
          <ul className={s.agents}>
            {held.map((h) => (
              <li key={h.key}>
                <b>{h.actor}</b>
                {h.since !== undefined && <span className={s.muted}>{heldForWords(h.since, now)}</span>}
                <span className={s.agentWork}>
                  <Key>{h.key}</Key> {h.title}
                </span>
              </li>
            ))}
          </ul>
          <p className={s.note}>{row.at_most ? `At most ${plural(row.at_most, 'agent')} here.` : 'No cap is set.'} Baton never moves an agent off its work.</p>
        </Panel>
      )}
      {paused && (
        <Panel title="Agents on this project" action={<span className={s.muted}><b>{held.length}</b> · finishing</span>} testid="arc-agents">
          <ul className={s.agents}>
            {held.map((h) => (
              <li key={h.key}>
                <b>{h.actor}</b>
                {h.since !== undefined && <span className={s.muted}>{heldForWords(h.since, now)}</span>}
                <span className={s.agentWork}>
                  Finishing <Key>{h.key}</Key> {h.title}
                </span>
              </li>
            ))}
          </ul>
          <p className={s.note} data-testid="arc-then-none">
            {finishing.length > 0 ? (
              <>
                <b>Then none.</b> Once {finishing.join(' and ')} {finishing.length === 1 ? 'hands' : 'hand'} off, no agent is offered work here until {t.key} is back. Capacity counts {finishing.join(' and ')} until then.
              </>
            ) : (
              <>
                <b>None.</b> No agent is offered work here until {t.key} is back.
              </>
            )}{' '}
            Baton never cuts off work mid-step.
          </p>
        </Panel>
      )}
    </>
  )
}

/** The project's planner: who holds it, or held it last, and what happens when its last ticket closes. */
function ArcPlannerPanel({ t }: { t: T }) {
  const planner = usePlanner(t.key).data
  return (
    <>
      {planner && (
        <Panel title="Planner" testid="arc-planner-panel">
          <p className={s.plannerHead}>
            <b>{planner.actor}</b> <Badge outline>{planner.live ? 'Holding it' : 'Parked'}</Badge>
          </p>
          {!planner.live && t.category === 'active' && (
            <p className={s.note}>
              When the last ticket closes, the project goes back to the <b>planners’ ready list</b>. {planner.actor} checks each done when against its evidence and settles what is left. Another agent reviews it before it comes to you.
            </p>
          )}
        </Panel>
      )}
    </>
  )
}

/**
 * The project's side panels, folded into one row under the plan (R464, d15c
 * B), each with its fact: in Plan review what the reviewer said, what shaping
 * settled and the size; in Checking the review against the plan; then Focus,
 * the agents on it and its planner. Waits, Decisions and Details are the
 * ticket page's, which joins them in its own row (Ticket.tsx).
 */
function useArcFolded({ t, ws, now, phase, approved }: ArcProps & { approved?: { by: string; at: number } }): Folded[] {
  const focus = useFocus(ws).data
  const planner = usePlanner(t.key).data
  const held = (useAgentsNow(ws, []).data?.holdings ?? []).filter((h) => h.arc === t.key)
  const place = placeOf(focus, { key: t.key, category: t.category }, useArcWalk(t.key, t.parent, ws, focus).walk)
  const after = phase === 'plan-review' ? 0 : phase === 'checking' ? (approved?.at ?? 0) : undefined
  const review = useLastReview(after === undefined ? undefined : t.key, after ?? 0).data
  const settled = useSettled(phase === 'plan-review' ? t.key : undefined).data
  const tickets = useArcChildren(ws, t.key).data?.filter((c) => c.type !== t.type)
  const out: Folded[] = []
  if (review && after !== undefined) {
    const checking = phase === 'checking'
    const ready = review.verdict === 'READY'
    out.push({
      id: 'review',
      label: checking ? 'Reviewed against the plan' : `What ${review.created.by?.handle ?? actorShort(review.created.by)} said`,
      fact: review.verdict ? (checking ? (ready ? 'Matches the plan' : 'Does not match the plan') : ready ? 'Ready' : 'Not ready') : undefined,
      panel: <ArcReview t={t} phase={phase} now={now} after={after} />,
    })
  }
  if (settled?.length) out.push({ id: 'settled', label: 'Settled while shaping', fact: String(settled.length), panel: <ArcSettled t={t} now={now} /> })
  if (phase === 'plan-review' && tickets) out.push({ id: 'size', label: 'Size', fact: plural(tickets.length, 'ticket'), panel: <ArcSize t={t} ws={ws} /> })
  out.push({ id: 'focus', label: 'Focus', fact: focus ? placeWords(place) : undefined, panel: <ArcFocus t={t} ws={ws} now={now} /> })
  const inNow = (focus?.now ?? []).some((r) => r.arc === t.key)
  const paused = (focus?.paused ?? []).some((p) => p.arc === t.key)
  if (inNow || paused) out.push({ id: 'agents', label: 'Agents', fact: String(held.length), panel: <ArcAgents t={t} ws={ws} now={now} /> })
  if (planner) out.push({ id: 'planner', label: 'Planner', fact: planner.actor, panel: <ArcPlannerPanel t={t} /> })
  return out
}

/** The project's side panels in one row under the plan (R464, d15c B): the page's Waits and Decisions first, its own, then the page's Details. */
export function ArcMore({ head, tail, ...p }: ArcProps & { approved?: { by: string; at: number }; head: readonly Folded[]; tail: readonly Folded[] }) {
  const own = useArcFolded(p)
  // An arc inside another is an effort (R465), as the line under the title says.
  return <FoldedPanels label={p.t.parent ? 'More on this effort' : 'More on this project'} items={[...head, ...own, ...tail]} testid="arc-more" />
}
