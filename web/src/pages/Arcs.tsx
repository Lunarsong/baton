// The Arcs page, /w/:ws/arcs (arcs plan section 6; docs/design/arcs/arcs.html):
// the release and its date; Now, Next, Paused and Later as lanes of arc
// rows, with agents against at least; agents' ideas in a quiet list; the
// side column's Capacity, who holds what, the focus's versions and who may
// change it, and the viewer's other workspaces, read only; then Every arc.
// A waiting focus proposal shows as a banner to those who may approve it.
import { Fragment, useMemo, useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router'
import { useConnections, useMembers } from '../api/queries'
import { levelOf } from '../lib/approvals'
import { useFocusHead } from './needs/rows'
import { useApi } from '../api/useApi'
import { Page, useWorkspaceLabel } from '../components/Page'
import { ArcMark, Calendar, CategoryShape, Chevron, Clock, Downhill, Note, Pause, Pencil, Plus, Uphill } from '../icons'
import {
  agentsWords,
  atWorkWords,
  capacityPlaces,
  changedWords,
  dueWords,
  everyArcOrder,
  finishedExceptWords,
  finishedRecently,
  finishedWords,
  focusLanes,
  heldForWords,
  arcHint,
  arcUp,
  hillWords,
  lastChangeAt,
  looseWords,
  recentWords,
  sinceWords,
  type ArcHint,
  owesWords,
  placeOf,
  placeWords,
  progressParts,
  quietWords,
  releaseLine,
  ticketsWords,
  versionByWords,
  type ArcInfo,
  type Focus,
  type NowEntry,
} from '../lib/arcs'
import { hillReason, plannedWords, stateWords } from '../lib/arcPage'
import { cx } from '../lib/cx'
import { ago, plural } from '../lib/format'
import { projectWords } from '../lib/problem'
import { capacityWhy } from '../lib/capacity'
import { useNow } from '../lib/hooks'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { ButtonLink } from '../ui/Button'
import { Chips } from '../ui/Chips'
import { Disclosure } from '../ui/Disclosure'
import { ErrorState } from '../ui/ErrorState'
import { Key } from '../ui/Key'
import { Panel } from '../ui/Panel'
import { SearchField } from '../ui/SearchField'
import { Skeleton } from '../ui/Skeleton'
import { StateChip } from '../ui/StateChip'
import { Tip } from '../ui/Tip'
import { Avatar } from '../ui/Who'
import { LiveMark } from '../ui/LiveMark'
import { mayNotRead, readFocus, useAgentsNow, useArcKidStates, useArcs, useArcsFeed, useArcsLevel, useFocus, useFocusProposals, type Holding } from './arcs/data'
import s from './arcs/Arcs.module.css'
import { ShapeThis, useShapeMove } from './arcs/ShapeThis'
import { RemoveFinished, useMayRemoveFinished } from './arcs/RemoveFinished'

export function ArcsPage() {
  const { ws = '' } = useParams()
  const { membership } = useSession()
  const wsLabel = useWorkspaceLabel(ws)
  const name = membership(ws)?.name ?? ws
  const access = membership(ws)?.access
  const level = useArcsLevel(ws)
  const focus = useFocus(ws)
  const arcs = useArcs(ws)
  const now = useNow(60_000)
  const feed = useArcsFeed(ws, arcs.data?.asOf)
  const live = <LiveMark status={feed} now={now} failed={!!(focus.error || arcs.error)} />

  const actions = (
    <>
      <ButtonLink to={`/w/${ws}/arcs/new`} icon={<Plus size={15} />} data-testid="arcs-new">
        New project
      </ButtonLink>
      {level !== 'none' && (
        <ButtonLink to={`/w/${ws}/arcs/focus`} variant="primary" icon={<Pencil size={15} />} data-testid="arcs-change-focus">
          Change focus…
        </ButtonLink>
      )}
    </>
  )
  const sub = `The focus decides what agents are offered next. Every project in ${name} is listed below.`
  // A read again that failed keeps the figures already read under its notice; one that says the workspace is no longer this person's to see keeps none.
  const failed = focus.error ?? arcs.error
  const again = () => void (focus.reload(), arcs.reload())
  if (failed && (!focus.data || !arcs.data || [focus.error, arcs.error].some(mayNotRead))) return <Page title="Projects" docTitle={`Projects · ${wsLabel}`} sub={sub}><ErrorState error={failed} what="the projects" onRetry={again} /></Page>
  if (!focus.data || !arcs.data) return <Page title="Projects" docTitle={`Projects · ${wsLabel}`} sub={sub} actions={actions}><Skeleton what="the projects" kind="rows" rows={6} /></Page>
  return (
    <Page title={<span className={s.titleLive}>Projects{live}</span>} docTitle={`Projects · ${wsLabel}`} sub={sub} actions={actions} testid="arcs-page">
      <ErrorState error={failed} what="the projects" title="The projects could not be read again. The page shows what was read before." onRetry={again} />
      <ProposalBanner ws={ws} now={now} />
      <ArcsBody ws={ws} focus={focus.data} arcs={arcs.data.arcs} labels={arcs.data.labels} now={now} admin={access === 'admin'} />
    </Page>
  )
}

/**
 * A waiting focus proposal, for those who may approve it (arcs.html): who
 * proposes what, headed as the proposal's page heads it, its reason, and
 * Review proposal. Only a proposal whose may_approve is true shows (R281).
 */
function ProposalBanner({ ws, now }: { ws: string; now: number }) {
  const q = useFocusProposals(ws, true)
  const approvable = q.data?.filter((x) => x.may_approve === true) ?? []
  const p = approvable[0]
  const head = useFocusHead(p?.key, ws, now)
  if (!p) return null
  const more = approvable.length - 1
  // "At least 2 agents on …" reads "proposes at least 2 agents on …"; a key or a count keeps its case.
  const what = head ? (/^[A-Z][a-z]/.test(head.text) ? head.text[0].toLowerCase() + head.text.slice(1) : head.text) : 'a change to the focus'
  const reason = head?.reason.trim()
  return (
    <div className={s.proposal} role="status" data-testid="arcs-proposal">
      <Avatar handle={p.proposer} kind="agent" size={32} />
      <div className={s.proposalText}>
        <b data-testid="arcs-proposal-head">
          {p.proposer} proposes {what}
        </b>
        <p>
          {reason && `${reason}${/[.!?…]$/.test(reason) ? '' : '.'} `}Nothing changes until you approve it. <Key>{p.key}</Key> · {ago(p.proposed_at, now)}
          {more > 0 && `; ${plural(more, 'more proposal')} waiting`}
        </p>
      </div>
      <ButtonLink to={`/w/${ws}/arcs/focus?proposal=${encodeURIComponent(p.key)}`} data-testid="arcs-proposal-review">
        Review proposal
      </ButtonLink>
    </div>
  )
}

function ArcsBody({ ws, focus, arcs, labels, now, admin }: { ws: string; focus: Focus; arcs: ArcInfo[]; labels: Record<string, string>; now: number; admin: boolean }) {
  const byKey = useMemo(() => new Map(arcs.map((a) => [a.key, a])), [arcs])
  const lanes = useMemo(() => focusLanes(focus, arcs, now), [focus, arcs, now])
  const held = useAgentsNow(ws, arcs)
  // Each arc's holders: its cards' and, for a planner shaping it, the arc's own.
  const holders = useMemo(() => {
    const m = new Map<string, Holding[]>()
    for (const c of held.data?.holdings ?? []) {
      const k = c.shaping ? c.key : c.arc
      if (k) m.set(k, [...(m.get(k) ?? []), c])
    }
    return m
  }, [held.data])
  const pausedKeys = useMemo(() => new Set((focus.paused ?? []).map((p) => p.arc)), [focus.paused])
  const me = useSession().me?.person.handle
  // An idea's Shape this (R347), where the viewer may send it.
  const shapeOf = useShapeMove(ws)
  const shapeAct = (k: string) => {
    const m = shapeOf(byKey.get(k)?.state)
    return m ? <ShapeThis ws={ws} arc={k} move={m} /> : undefined
  }
  // A done or dropped arc a lane still lists (R409), for a viewer at edit.
  const mayRemove = useMayRemoveFinished(ws)
  const finishedAct = (k: string) => {
    const a = byKey.get(k)
    return mayRemove && a && (a.category === 'done' || a.category === 'closed') ? <RemoveFinished ws={ws} focus={focus} a={a} /> : undefined
  }
  const release = focus.release
  const nowArcs = lanes.now.filter((r) => r.kind === 'arc').length
  const looseAfterArcs = lanes.now.findIndex((r) => r.kind === 'loose') === lanes.now.length - 1 && nowArcs > 0

  // A row is one link to its arc; a row with an action (an idea's Shape this,
  // R347) or a hill (its words a phone taps for the reason, R410) links its
  // title, stretched over the row, so the button is no link's.
  const row = (key: string, opts: { rank: ReactNode; agents: ReactNode; extra?: ReactNode; sub?: boolean; of?: string; testid?: string; act?: ReactNode; hint?: boolean }) => {
    const a = byKey.get(key)
    const to = `/t/${encodeURIComponent(key)}`
    const title = a?.title ?? 'A project this read did not find'
    // A hint's "changed since you looked" is words a phone taps too (R410).
    const titled = !!opts.act || (!!a?.rollup?.hill && !pausedKeys.has(key)) || (!!opts.hint && (a?.since?.count ?? 0) > 0)
    const body = (
      <>
        {opts.sub ? <span className={s.subMark} aria-hidden="true" /> : opts.rank}
        <div className={s.main}>
          <div className={s.title}>
            <Key>{key}</Key>
            {titled ? (
              <Link to={to} className={cx(s.t, s.rowLink)}>
                {title}
              </Link>
            ) : (
              <span className={s.t}>{title}</span>
            )}
            {opts.sub && (opts.of ?? a?.parent) && <span className={s.by}>part of {opts.of ?? a?.parent}</span>}
          </div>
          {a && <ArcTags a={a} labels={labels} now={now} tip me={me} paused={pausedKeys.has(key)} ws={opts.hint ? ws : undefined} />}
          {a && progressParts(a.rollup).length > 0 && <Progress a={a} held={pausedKeys.has(key)} />}
          {a?.approval === 'plan' && plannedWords(a.plan?.by, a.plan) && (
            <p className={s.facts} data-testid="arc-plan-line">
              {plannedWords(a.plan?.by, a.plan)}.
            </p>
          )}
          {opts.extra}
        </div>
        <div className={s.agents}>
          {opts.agents}
          {opts.act}
        </div>
        <Chevron size={16} className={s.chev} />
      </>
    )
    const attrs = { 'data-testid': opts.testid ?? 'arc-row', 'data-key': key }
    return titled ? (
      <div key={key} className={cx(s.arow, s.acted, opts.sub && s.sub)} {...attrs}>
        {body}
      </div>
    ) : (
      <Link key={key} to={to} className={cx(s.arow, opts.sub && s.sub)} {...attrs}>
        {body}
      </Link>
    )
  }

  const nowRow = (r: NowEntry) => {
    if (r.kind === 'loose')
      return (
        <Fragment key="loose">
          {release && looseAfterArcs && (
            <div className={s.split} data-testid="arcs-split">
              Not part of {release.name}
            </div>
          )}
          <div className={cx(s.arow, s.loose)} data-testid="arc-row-loose">
            <span className={s.rank}>{r.rank}</span>
            <div className={s.main}>
              <div className={s.title}>
                <span className={s.t}>Loose work</span>
                <span className={s.by}>bugs and chores with no project</span>
              </div>
              {held.data && (
                <ul className={s.progress} data-testid="arc-loose-ready">
                  <li>
                    <CategoryShape category="ready" />
                    <span>
                      <b>{looseWords(held.data.looseReady).n}</b> {looseWords(held.data.looseReady).words}
                    </span>
                  </li>
                </ul>
              )}
            </div>
            <div className={s.agents}>
              <span className={held.data?.looseAgents ? s.n : s.faint}>{held.data?.looseAgents ? plural(held.data.looseAgents, 'agent') : 'No agent'}</span>
              <span className={s.faint}>no minimum</span>
            </div>
            <span />
          </div>
        </Fragment>
      )
    const a = byKey.get(r.arc)
    const words = agentsWords(r)
    const line = release && a ? releaseLine(release.date, a.rollup, now) : undefined
    return withRows(r.arc, 'now', row(r.arc, {
      act: finishedAct(r.arc),
      hint: true,
      rank: <span className={s.rank}>{r.rank}</span>,
      agents: (
        <>
          <Holders cards={holders.get(r.arc)} />
          <span>
            <span className={r.agents > 0 ? s.n : s.faint}>{words.n}</span> · {words.rule}
          </span>
        </>
      ),
      extra: line && (
        <p className={s.date}>
          <Calendar size={14} />
          <span>{line}</span>
        </p>
      ),
    }))
  }

  // An arc's row, then the smaller arcs that go with it (R412), each drawn as the design's smaller arc (arcs.html).
  const withRows = (k: string, lane: 'now' | 'next', own: ReactNode) => (
    <Fragment key={k}>
      {own}
      {lanes.goWith.get(k)?.map((c) =>
        row(c, {
          sub: true,
          rank: null,
          of: k,
          testid: 'arc-row-with',
          agents: (
            <>
              <Holders cards={holders.get(c)} />
              <span className={s.faint}>{lane === 'now' ? `Runs with ${k}` : `Waits with ${k}`}</span>
            </>
          ),
          act: shapeAct(c),
        }),
      )}
    </Fragment>
  )

  return (
    <>
      <div className={s.layout}>
        <div className={s.lanes}>
          <section className={s.lane} aria-labelledby="lane-now" data-testid="lane-now">
            <div className={s.laneHead}>
              <h2 id="lane-now">Now</h2>
              {release && (
                <span className={s.release} data-testid="arcs-release">
                  <Calendar size={14} /> <b>{release.name}</b> {dueWords(release.date, now)}
                </span>
              )}
              <span className={s.end}>
                {nowArcs > 0 ? `Each project gets its at least first; rank decides the rest · ${nowArcs} of at most ${focus.now_max} projects` : 'Loose work fills Now until a project is placed here'}
              </span>
            </div>
            <div className={s.body}>
              <div className={s.cols} aria-hidden="true">
                <span />
                <span>Project</span>
                <span className={s.ag}>Agents now</span>
                <span />
              </div>
              {lanes.now.map(nowRow)}
            </div>
          </section>

          <section className={s.lane} aria-labelledby="lane-next" data-testid="lane-next">
            <div className={s.laneHead}>
              <h2 id="lane-next">Next</h2>
              <span className={s.rule}>Approved, waiting its turn. Not offered to agents.</span>
            </div>
            <div className={s.body}>
              {lanes.next.length === 0 && <p className={s.emptyLane}>Nothing waits its turn. A project goes here when its plan is approved for Next.</p>}
              {lanes.next.map((k) => withRows(k, 'next', row(k, { rank: <span className={cx(s.rank, s.glyph)}><Clock size={16} /></span>, agents: <span className={s.faint}>Not offered</span>, act: finishedAct(k), hint: true })))}
            </div>
          </section>

          <section className={s.lane} aria-labelledby="lane-paused" data-testid="lane-paused">
            <div className={s.laneHead}>
              <h2 id="lane-paused">Paused</h2>
              <span className={s.rule}>Held. Its tickets leave agents’ lists; nothing is cut off mid-step.</span>
            </div>
            <div className={s.body}>
              {lanes.paused.length === 0 && <p className={s.emptyLane}>Nothing is paused.</p>}
              {lanes.paused.map((p) => (
                <Fragment key={p.arc}>
                  {row(p.arc, {
                    act: finishedAct(p.arc),
                    rank: <span className={cx(s.rank, s.glyph)}><Pause size={16} /></span>,
                    agents: (
                      <>
                        <Holders cards={holders.get(p.arc)} />
                        {p.finishing > 0 ? <span className={s.n}>{p.finishing} finishing</span> : <span className={s.faint}>No holder</span>}
                      </>
                    ),
                    extra: (holders.get(p.arc) ?? []).map((c) => (
                      <p key={c.key} className={s.facts} data-testid="arc-finishing">
                        {c.actor} finishes its step on <Key>{c.key}</Key>, then hands off; <Key>{c.key}</Key> resumes first.
                      </p>
                    )),
                  })}
                  {p.inside.map((i) =>
                    withRows(
                      i.arc,
                      'now',
                      row(i.arc, {
                        sub: true,
                        rank: null,
                        testid: 'arc-row-inside',
                        agents: <span className={s.faint}>{i.finished ? finishedExceptWords(byKey.get(i.arc)?.rollup) : i.running ? 'Keeps running' : `Held with ${p.arc}`}</span>,
                        act: finishedAct(i.arc),
                      }),
                    ),
                  )}
                </Fragment>
              ))}
            </div>
          </section>

          <section className={s.lane} aria-labelledby="lane-later" data-testid="lane-later">
            <div className={s.laneHead}>
              <h2 id="lane-later">Later</h2>
              <span className={s.rule}>Not ranked. Only planner work runs here.</span>
            </div>
            <div className={s.body}>
              {lanes.later.length === 0 && lanes.agentIdeas.length === 0 && <p className={s.emptyLane}>No project waits here. New project files an idea, which stays here until someone shapes it.</p>}
              {lanes.later.map((k) => row(k, { rank: <span className={cx(s.rank, s.unranked)} aria-label="Not ranked">–</span>, agents: <LaterAgents a={byKey.get(k)} holders={holders.get(k)} />, act: shapeAct(k) }))}
              {lanes.agentIdeas.length > 0 && (
                <div className={s.fold} data-testid="arcs-agent-ideas">
                  <Note size={16} />
                  <div className={s.ideas}>
                    <p>
                      <b>{plural(lanes.agentIdeas.length, 'idea')} from agents.</b> They stay out of the Dashboard and fold away after 30 days untouched.
                    </p>
                    <ul>
                      {lanes.agentIdeas.map((k) => (
                        <li key={k} data-testid="arc-idea" data-key={k}>
                          <span>
                            <Link to={`/t/${encodeURIComponent(k)}`}>
                              <Key>{k}</Key> {byKey.get(k)?.title}
                            </Link>
                            , from {byKey.get(k)?.createdBy?.handle}
                          </span>
                          {shapeAct(k)}
                        </li>
                      ))}
                    </ul>
                  </div>
                </div>
              )}
              {lanes.folded.length > 0 && (
                <p className={s.fold} data-testid="arcs-folded">
                  <Note size={16} />
                  <span>
                    <b>{plural(lanes.folded.length, 'idea')}</b> untouched for 30 days {lanes.folded.length === 1 ? 'is' : 'are'} folded away; Every project lists {lanes.folded.length === 1 ? 'it' : 'them'}.
                  </span>
                </p>
              )}
            </div>
          </section>

          <FinishedRecently arcs={arcs} now={now} />
        </div>

        <aside className={s.side} aria-label="The workspace's agents and focus">
          <AgentsNow focus={focus} held={held.data?.holdings ?? []} byKey={byKey} admin={admin} ws={ws} now={now} />
          <FocusVersions ws={ws} focus={focus} now={now} />
          <OtherWorkspaces ws={ws} />
        </aside>
      </div>
      <EveryArc arcs={arcs} order={everyArcOrder(lanes, arcs)} focus={focus} labels={labels} now={now} release={release?.name} />
    </>
  )
}

/** The focus's end (R409): arcs done or dropped in the last 14 days, closed until opened, each with who accepted or dropped it and when. */
function FinishedRecently({ arcs, now }: { arcs: ArcInfo[]; now: number }) {
  const list = finishedRecently(arcs, now)
  if (list.length === 0) return null
  return (
    <Disclosure
      flush
      className={s.finished}
      summary={
        <>
          Finished recently <Badge>{list.length}</Badge>
        </>
      }
      testid="arcs-finished"
    >
      <ul className={s.finishedList}>
        {list.map((a) => (
          <li key={a.key} data-testid="arc-finished" data-key={a.key}>
            <Link to={`/t/${encodeURIComponent(a.key)}`}>
              <Key>{a.key}</Key> {a.title}
            </Link>
            <span className={s.finishedBy}>{finishedWords(a, now)}</span>
          </li>
        ))}
      </ul>
      <p className={s.finishedRest}>Done or dropped in the last 14 days. Every project’s Done and Dropped list the rest.</p>
    </Disclosure>
  )
}

/**
 * An arc's state, its hill, its hint and what waits: "Plan waits on you",
 * Quiet. The hint (R410), on Now and Next rows given ws, is what changed
 * since the viewer looked, else when it last moved; Quiet shows only without
 * one, so a row says at most one.
 */
export function ArcTags({ a, labels, now, tip, me, paused, ws }: { a: ArcInfo; labels: Record<string, string>; now: number; tip?: boolean; me?: string; paused?: boolean; ws?: string }) {
  const r = a.rollup
  const owes = owesWords(a)
  const hint = ws ? arcHint(a.since, r?.last_at, now) : undefined
  return (
    <div className={s.tags}>
      <StateChip state={labels[a.state] ?? a.state} category={a.category} />
      {paused ? (
        <Badge testid="arc-paused">
          <Pause size={12} /> Paused · Hold
        </Badge>
      ) : (
        r?.hill && <Hill hill={r.hill} reason={tip ? arcsHillReason(a, me) : undefined} />
      )}
      {hint && ws && <ArcHintTag hint={hint} now={now} list={hint.kind === 'changed' && <ArcsSinceList ws={ws} a={a} labels={labels} me={me} keys={hint.keys} count={hint.count} />} />}
      {owes && (
        <Badge tone="accent" testid="arc-owes">
          {owes}
        </Badge>
      )}
      {r?.quiet && !hint && (
        <Badge tone="warning" testid="arc-quiet">
          <Clock size={12} /> {quietWords(r.last_at, now)}
        </Badge>
      )}
    </div>
  )
}

/**
 * The hill in the web's words with its mark, never a colour (arcs.css .hill;
 * R410): "Waiting on answers" or "Only building left". With a reason the
 * words show it as a tip, a button a phone taps.
 */
export function Hill({ hill, reason, className }: { hill: 'uphill' | 'downhill'; reason?: string; className?: string }) {
  const words = (
    <>
      {hill === 'uphill' ? <Uphill size={16} /> : <Downhill size={16} />}
      {hillWords(hill)}
    </>
  )
  if (!reason)
    return (
      <span className={cx(s.hill, className)} data-testid="arc-hill">
        {words}
      </span>
    )
  return (
    <Tip tip={reason} className={cx(s.hill, className)} testid="arc-hill">
      {words}
    </Tip>
  )
}

/** The hint beside an arc's state (R410): "3 changed since you looked", accent with a dot, its tip the list; or "Changed 2 h ago", muted. */
export function ArcHintTag({ hint, now, list }: { hint: ArcHint; now: number; list: ReactNode }) {
  if (hint.kind === 'recent')
    return (
      <span className={s.recent} data-testid="arc-recent">
        {recentWords(hint.at, now)}
      </span>
    )
  return (
    <Tip tip={list} below className={s.since} testid="arc-since">
      <i className={s.dot} aria-hidden="true" />
      {hint.count} changed since you looked
    </Tip>
  )
}

/** What changed since the viewer looked, in a hint's tip: "PA-6 done · PA-8 waits on you · PA-9 ready", and how many more past the keys given. */
export function SinceList({ items, count }: { items: { key: string; words: string }[]; count: number }) {
  return (
    <span data-testid="arc-since-list">
      {items.map((x, i) => (
        <Fragment key={x.key}>
          {i > 0 && ' · '}
          <b>{x.key}</b>
          {x.words && ` ${x.words}`}
        </Fragment>
      ))}
      {count > items.length && ` · and ${count - items.length} more`}
    </span>
  )
}

/** The Arcs page's list, read when its tip opens: each key's state from the arc's tickets, the arc's own from its row, and "waits on you" from the rollup. */
function ArcsSinceList({ ws, a, labels, me, keys, count }: { ws: string; a: ArcInfo; labels: Record<string, string>; me?: string; keys: string[]; count: number }) {
  const states = useArcKidStates(ws, a.key).data
  const stateOf = (k: string) => {
    if (k === a.key) return labels[a.state] ?? a.state
    const st = states?.get(k)
    return st ? stateWords(st) : undefined
  }
  const mine = (k: string) => (a.rollup?.blocked ?? []).some((b) => b.key === k && !!me && b.owed_by === me)
  return <SinceList items={sinceWords(keys, stateOf, mine)} count={count} />
}

/** A ticket that changed since the viewer's previous look at its arc (R410): "changed", accent with a dot. */
export function ChangedDot() {
  return (
    <span className={s.changedDot} data-testid="arc-child-changed">
      <i className={s.dot} aria-hidden="true" />
      changed
    </span>
  )
}

/** The Arcs page's reason for an arc's hill: it reads no plan items, so an uphill arc's names "part of the plan" (R410). */
export function arcsHillReason(a: Pick<ArcInfo, 'rollup'>, me: string | undefined): string | undefined {
  return hillReason(a.rollup, me, () => undefined)
}

/** An arc's tickets by state, each with its state's shape. */
export function Progress({ a, held }: { a: ArcInfo; held?: boolean }) {
  return (
    <ul className={s.progress} data-testid="arc-progress" aria-label="Its tickets by state">
      {progressParts(a.rollup, held).map((p) => (
        <li key={p.category}>
          <CategoryShape category={p.category} />
          <span>
            <b>{p.n}</b> {p.words}
          </span>
        </li>
      ))}
    </ul>
  )
}

/** The agents holding work under an arc, as avatars. */
export function Holders({ cards }: { cards: Holding[] | undefined }) {
  const handles = [...new Map((cards ?? []).map((c) => [c.actor, c.human] as const))].slice(0, 3)
  if (handles.length === 0) return null
  return (
    <span role="group" aria-label={`Held by ${handles.map(([h]) => h).join(', ')}`} style={{ display: 'inline-flex', gap: 4 }}>
      {handles.map(([h, human]) => (
        <Avatar key={h} handle={h} kind={human ? 'human' : 'agent'} size={24} />
      ))}
    </span>
  )
}

/** A Later row's agents column: shaping by whom, or what it waits for. */
function LaterAgents({ a, holders }: { a: ArcInfo | undefined; holders: Holding[] | undefined }) {
  if (!a) return null
  if (a.category === 'active')
    return (
      <>
        <Holders cards={holders} />
        {holders?.some((h) => !h.shaping) ? <span className={s.n}>{holders.filter((h) => !h.shaping).length} at work</span> : <span>shaping</span>}
      </>
    )
  if (a.category === 'review') return <span className={s.faint}>{ticketsWords(a.rollup) === 'None yet' ? 'No tickets yet' : ticketsWords(a.rollup)}</span>
  if (a.category === 'ready') return <span className={s.faint}>Ready to shape</span>
  return <span className={s.faint}>Not sent to shape</span>
}

/** Capacity in places, then who holds what (arcs.css .cap-meter, .agent-row). */
function AgentsNow({ focus, held, byKey, admin, ws, now }: { focus: Focus; held: Holding[]; byKey: Map<string, ArcInfo>; admin: boolean; ws: string; now: number }) {
  const c = capacityPlaces(focus)
  const shaping = new Set(held.filter((h) => h.shaping && !h.human).map((h) => h.actor)).size
  const slots = c.capacity > 0 ? [...Array(c.work).fill('work'), ...Array(c.finishing).fill('finishing'), ...Array(c.free).fill('free')] : []
  return (
    <Panel title="Agents now" icon={<ArcMark size={16} />} testid="arcs-agents" action={c.capacity > 0 ? <span className={s.end}><b>{c.work + c.finishing}</b> of {c.capacity} at once</span> : undefined}>
      <div className={s.cap}>
        {c.capacity > 0 ? (
          <>
            <div className={s.slots} style={{ ['--places' as string]: String(c.capacity) }} role="img" aria-label={`${c.work} at work, ${c.finishing} finishing, ${c.free} free, of ${c.capacity} places`} data-testid="arcs-capacity">
              {slots.map((k, i) => (
                <span key={i} className={cx(s.slot, k === 'work' && s.work, k === 'finishing' && s.finishing)} />
              ))}
            </div>
            <ul className={s.legend}>
              <li>
                <span className={cx(s.slot, s.work)} /> <b>{c.work}</b> {atWorkWords(c.work, shaping)}
              </li>
              <li>
                <span className={cx(s.slot, s.finishing)} /> <b>{c.finishing}</b> finishing
              </li>
              <li>
                <span className={s.slot} /> <b>{c.free}</b> free
              </li>
            </ul>
          </>
        ) : (
          <p className={s.facts}>No Capacity is set: any number of agents may work at once.</p>
        )}
      </div>
      {held.map((h) => (
        <div key={h.key} className={s.agentRow} data-testid="arcs-agent-row" data-key={h.key}>
          <Avatar handle={h.actor} kind={h.human ? 'human' : 'agent'} size={24} />
          <span className={s.h}>{h.actor}</span>
          {h.since !== undefined && (
            <span className={s.dur} data-testid="arcs-agent-for" title="How long it has held this claim">
              {heldForWords(h.since, now)}
            </span>
          )}
          <span className={s.on}>
            {h.shaping ? 'Shaping ' : h.paused ? 'Finishing ' : ''}
            <Link to={`/t/${encodeURIComponent(h.key)}`}>
              <Key>{h.key}</Key> {h.title}
            </Link>
            {h.shaping
              ? ` · ${placeWords(placeOf(focus, { key: h.key, category: byKey.get(h.key)?.category ?? 'active' }, arcUp(byKey)))}`
              : h.arc
                ? ` · ${h.arc}${h.paused ? ', paused' : ''}`
                : ''}
          </span>
        </div>
      ))}
      <div className={s.sideFoot}>
        <p>
          {capacityWhy(c.capacity)}{' '}
          {admin && <Link to={`/w/${ws}/admin/workflow?tab=limits`}>Change it in Limits and timings</Link>}
        </p>
      </div>
    </Panel>
  )
}

/** The focus's last versions, the server's change lines read with project for arc (R457), then who may change it. */
export function FocusVersions({ ws, focus, now }: { ws: string; focus: Focus; now: number }) {
  const members = useMembers(ws)
  // An agent's level is its connection's (R279, B-S3): connection.list gives an admin the workspace's connections.
  const conns = useConnections(ws).data?.connections
  const agentsAt = (levels: string[]) => [...new Set((conns ?? []).filter((c) => !c.revoked_at && levels.includes(levelOf(c.scopes ?? []))).map((c) => c.agent))]
  const agentEditors = agentsAt(['arcs', 'arcs_approve'])
  const editors = [...(members.data?.members ?? []).filter((m) => m.kind === 'human' && (m.access === 'admin' || m.arcs === 'edit')).map((m) => m.handle), ...agentEditors]
  const proposers = [...(members.data?.members ?? []).filter((m) => m.kind === 'human' && m.access !== 'admin' && m.arcs === 'propose').map((m) => m.handle), ...agentsAt(['arcs_propose']).filter((a) => !agentEditors.includes(a))]
  return (
    <Panel title="Focus versions" icon={<Clock size={16} />} testid="arcs-versions">
      {focus.version === 0 ? (
        <p className={s.emptyLane}>No focus is set yet: everything is loose work in Now.</p>
      ) : (
        <ul className={s.versions}>
          {(focus.history ?? []).map((x) => (
            <li key={x.version} data-testid="arcs-version">
              <span>{projectWords(x.change) || 'No change listed'}</span>
              <span className={s.meta}>
                <b>Version {x.version}</b> · {versionByWords(x)} · {changedWords(x.at, now)}
              </span>
            </li>
          ))}
        </ul>
      )}
      {focus.version > (focus.history ?? []).length && <p className={s.allVersions} data-testid="arcs-versions-count">{plural(focus.version, 'version')} in all</p>}
      <div className={s.whoSets} data-testid="arcs-who">
        <span className={s.eyebrow}>Who may change it</span>
        <Badge>projects · edit</Badge>
        <span>
          <b>{editors.join(', ') || 'No one'}</b> {editors.length === 1 ? 'changes' : 'change'} the focus
        </span>
        {proposers.length > 0 && (
          <>
            <Badge>projects · propose only</Badge>
            <span>
              <b>{proposers.join(', ')}</b> {proposers.length === 1 ? 'proposes' : 'propose'} changes
            </span>
          </>
        )}
      </div>
    </Panel>
  )
}

/** The viewer's other workspaces' focus, read only (BAT-D23). */
function OtherWorkspaces({ ws }: { ws: string }) {
  const { me } = useSession()
  const others = (me?.memberships ?? []).filter((m) => m.workspace !== ws && m.access !== 'viewer')
  const key = others.map((m) => m.workspace).join(',')
  const q = useApi(key ? `arcs.others:${key}` : null, () => Promise.all(others.map((m) => readFocus(m.workspace).catch(() => undefined))))
  if (others.length === 0) return null
  return (
    <Panel title="Other workspaces" testid="arcs-others">
      {others.map((m, i) => {
        const f = q.data?.[i]
        const arcsNow = f?.now?.length ?? 0
        const agents = (f?.now ?? []).reduce((n, r) => n + (r.agents ?? 0), 0)
        return (
          <div key={m.workspace} className={s.wsLine}>
            <Key>{m.workspace}</Key>
            <b>{m.name ?? m.workspace}</b>
            <span className={s.v}>{f ? `${plural(arcsNow, 'project')} in Now · ${plural(agents, 'agent')}` : ''}</span>
          </div>
        )
      })}
      <p className={s.wsHint}>Read only. Each workspace has its own focus and Capacity.</p>
    </Panel>
  )
}

const FILTERS = ['all', 'open', 'done', 'dropped'] as const

/** Every arc in one table, the focus's order first, filtered by its state or its words. */
function EveryArc({ arcs, order, focus, labels, now, release }: { arcs: ArcInfo[]; order: string[]; focus: Focus; labels: Record<string, string>; now: number; release?: string }) {
  const me = useSession().me?.person.handle
  const [which, setWhich] = useState<(typeof FILTERS)[number]>('all')
  const [q, setQ] = useState('')
  const byKey = new Map(arcs.map((a) => [a.key, a]))
  const parentOf = arcUp(byKey)
  const count = { all: arcs.length, open: arcs.filter((a) => a.category !== 'done' && a.category !== 'closed').length, done: arcs.filter((a) => a.category === 'done').length, dropped: arcs.filter((a) => a.category === 'closed').length }
  const words = q.trim().toLowerCase()
  const shown = order
    .map((k) => byKey.get(k)!)
    .filter((a) => (which === 'all' ? true : which === 'open' ? a.category !== 'done' && a.category !== 'closed' : which === 'done' ? a.category === 'done' : a.category === 'closed'))
    .filter((a) => !words || `${a.key} ${a.title}`.toLowerCase().includes(words))
  return (
    <section className={s.every} aria-labelledby="every-arc" data-testid="arcs-every">
      <div className={s.everyHead}>
        <h2 id="every-arc">
          Every project <Badge>{arcs.length}</Badge>
        </h2>
        <Chips label="Show" value={which} onChange={(v) => setWhich(v as (typeof FILTERS)[number])} chips={[{ id: 'all', label: 'All', count: count.all }, { id: 'open', label: 'Open', count: count.open }, { id: 'done', label: 'Done', count: count.done }, { id: 'dropped', label: 'Dropped', count: count.dropped }]} testid="arcs-filter" />
        <SearchField label="Filter projects" placeholder="Filter projects" className={s.search} value={q} onChange={setQ} testid="arcs-search" />
      </div>
      <div className={s.table}>
        <div className={cx(s.trow, s.headrow)} aria-hidden="true">
          <span>Project</span>
          <span>State</span>
          <span>Focus</span>
          <span className={s.ttix}>Tickets</span>
          <span className={s.twhen}>Last change</span>
        </div>
        {arcs.length === 0 && (
          <p className={s.none} data-testid="arcs-none">
            No projects yet. A project is one big piece of work with an end: New project writes its idea, and a planner shapes it once someone presses Shape this.
          </p>
        )}
        {arcs.length > 0 && shown.length === 0 && <p className={s.none}>No project matches.</p>}
        {shown.map((a) => {
          const place = placeOf(focus, a, parentOf)
          // A smaller arc held with a pause, kept running in it, or going with an arc in Now or Next (R412).
          const inside = (place.lane === 'paused' || place.lane === 'with') && !!place.with
          const closed = a.category === 'done' || a.category === 'closed'
          const focusWords = placeWords(place)
          const to = `/t/${encodeURIComponent(a.key)}`
          // A row with a hill links its title, stretched over the row, so its words are a button that a tap, a key or a screen reader opens, as the other rows' (R410).
          const hill = a.rollup?.hill
          const cells = (
            <>
              <span className={s.tarc}>
                <Key>{a.key}</Key>
                {hill ? (
                  <Link to={to} className={cx(s.t, s.rowLink)}>
                    {a.title}
                  </Link>
                ) : (
                  <span className={s.t}>{a.title}</span>
                )}
                {a.createdBy?.kind === 'agent' && <span className={s.by}>from {a.createdBy.handle}</span>}
                {inside && <span className={s.by}>part of {place.with}</span>}
              </span>
              <span className={s.tstate}>
                <StateChip state={labels[a.state] ?? a.state} category={a.category} className={s.plain} />
                {hill && <Hill hill={hill} reason={arcsHillReason(a, me)} className={s.s} />}
              </span>
              <span className={s.tfocus}>
                <span className={s.lbl}>Focus: </span>
                <b>{focusWords}</b>
                {place.lane === 'now' && release ? ` · ${release}` : ''}
              </span>
              <span className={s.ttix}>
                {ticketsWords(a.rollup, a.plan?.steps)}
              </span>
              <span className={s.twhen}>
                {changedWords(lastChangeAt(a.changedAt, a.rollup), now)}
              </span>
            </>
          )
          const attrs = { 'data-testid': 'every-row', 'data-key': a.key }
          return hill ? (
            <div key={a.key} className={cx(s.trow, s.acted, inside && s.tsub, closed && s.closed)} {...attrs}>
              {cells}
            </div>
          ) : (
            <Link key={a.key} to={to} className={cx(s.trow, inside && s.tsub, closed && s.closed)} {...attrs}>
              {cells}
            </Link>
          )
        })}
      </div>
    </section>
  )
}
