// The focus proposal, /w/:ws/arcs/focus?proposal=KEY (arcs plan section 6;
// docs/design/arcs/focus-proposal.html): the proposer's reason, The change
// as 2d's diff of the focus it sets against the focus as it is, Now as it
// would be, its details, and If you approve from focus.validate on its body.
// Approve and Deny… send through the proposal Send bar's 10-second undo
// (R91, R92); Approve and Change… are offered when the proposal's
// may_approve says so (R281), Deny… alone at edit level without it, or once
// its text was redacted: that leaves only its denial, which comes first.
// Change… copies it into the draft of Change focus, and the proposal stays
// open.
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import type { components } from '../../api/schema'
import { api, call } from '../../api/client'
import { useMembers } from '../../api/queries'
import type { ProposalView } from '../../api/types'
import { invalidate, useApi } from '../../api/useApi'
import { hasDraft } from '../../lib/drafts'
import { Page } from '../../components/Page'
import { Calendar, Handoff, Info } from '../../icons'
import { redactedStop } from '../../lib/approvals'
import { dueWords, finishedWord, focusLanes, progressParts, releaseLine, versionByWords, type ArcInfo, type Focus } from '../../lib/arcs'
import { bodyOf, changeItems, draftOf, keepPlace, ownProposal, proposalHead, proposedFocus, staysAsItIs, type ChangeRow, type Draft } from '../../lib/focusDraft'
import { cx } from '../../lib/cx'
import { actorShort, ago, plural } from '../../lib/format'
import { useNow } from '../../lib/hooks'
import { useMe } from '../../session'
import { Alert } from '../../ui/Alert'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { ErrorState } from '../../ui/ErrorState'
import { Key } from '../../ui/Key'
import { Panel } from '../../ui/Panel'
import { Skeleton } from '../../ui/Skeleton'
import { TextArea } from '../../ui/TextField'
import { ApprovalWhy } from '../approve/ApprovalWhy'
import { keptProposal, useProposalSend } from '../approve/Flow'
import { ApproveNext } from '../approve/Next'
import { getProposal } from '../approve/requests'
import { ArcTags, Progress } from '../Arcs'
import s0 from './Arcs.module.css'
import { failureText, violationText } from '../../lib/problem'
import { arcKeys } from './data'
import s from './FocusProposal.module.css'
import { KeyText } from '../../components/KeyText'

type S = components['schemas']
type Crumb = { label: string; to?: string }
const releaseWords = (now: number) => (r: S['FocusRelease']) => [r.name, r.date ? dueWords(r.date, now) : ''].filter(Boolean).join(', ')

/** The page, once the focus and the arcs are read. */
export function FocusProposal({ ws, pkey, level, focus, arcs, labels, crumbs, onCopy }: { ws: string; pkey: string; level: 'none' | 'propose' | 'edit'; focus: Focus; arcs: ArcInfo[]; labels: Record<string, string>; crumbs: Crumb[]; onCopy: (d: Draft) => void }) {
  const now = useNow(30_000)
  const read = useApi(`proposal.get:${pkey}:full`, () => getProposal(pkey, true))
  const [shown, setShown] = useState<ProposalView>()
  const p = shown ?? read.data?.proposal
  const head = { title: `Proposal ${pkey}`, docTitle: `Proposal ${pkey}`, crumbs: [...crumbs.slice(0, 2), { label: `Proposal ${pkey}` }] }
  if (level === 'none')
    return (
      <Page {...head} testid="fp-page">
        <Alert tone="warning" testid="fp-refused" title="You cannot read this proposal here">
          Your projects level here is none. Someone at edit level approves a focus proposal. <Link to={`/p/${encodeURIComponent(pkey)}`}>Read what {pkey} proposes</Link>
        </Alert>
      </Page>
    )
  if (read.error && !(p && hasDraft())) return <Page {...head}><ErrorState error={read.error} what={`proposal ${pkey}`} onRetry={() => void read.reload()} /></Page>
  if (!p) return <Page {...head}><Skeleton what={`proposal ${pkey}`} kind="rows" rows={6} /></Page>
  if (p.operation !== 'focus.change')
    return (
      <Page {...head} testid="fp-page">
        <Alert tone="warning" testid="fp-refused" title={`${pkey} is not a focus change`}>
          <Link to={`/p/${encodeURIComponent(pkey)}`}>Open {pkey}</Link> where its kind of proposal is read.
        </Alert>
      </Page>
    )
  return <Proposal ws={ws} p={p} setP={setShown} level={level} focus={focus} arcs={arcs} labels={labels} head={head} now={now} onCopy={onCopy} />
}

/** The proposal's changes, as Change focus words them: a done or dropped arc placed by that word (R409). */
export function proposalItems(before: Draft, after: Draft, byKey: ReadonlyMap<string, Pick<ArcInfo, 'category'>>, now: number): ChangeRow[][] {
  return changeItems(before, after, releaseWords(now), (k) => finishedWord(byKey.get(k)))
}

function Proposal({ ws, p, setP, level, focus, arcs, labels, head, now, onCopy }: { ws: string; p: ProposalView; setP: (p: ProposalView | undefined) => void; level: 'propose' | 'edit'; focus: Focus; arcs: ArcInfo[]; labels: Record<string, string>; head: { title: string; docTitle: string; crumbs: Crumb[] }; now: number; onCopy: (d: Draft) => void }) {
  const byKey = useMemo(() => new Map(arcs.map((a) => [a.key, a])), [arcs])
  const body = (p.body ?? {}) as S['FocusChangeBody']
  // Once sent, the change stays told against the focus it was made on, not the one it saved.
  const [was, setWas] = useState<Focus>()
  const before = useMemo(() => draftOf(was ?? focus), [was, focus])
  const after = useMemo(() => draftOf(proposedFocus(body)), [body])
  const items = useMemo(() => proposalItems(before, after, byKey, now), [before, after, byKey, now])
  const title = (arc: string) => byKey.get(arc)?.title
  const against = body.expected_version ?? 0
  const pending = p.state === 'pending'
  const check = useApi(pending ? `focus.validate:${ws}:${p.key}:${focus.version}` : null, () =>
    call(() => api.POST('/v1/workspaces/{ws}/focus/validate', { params: { path: { ws } }, body: bodyOf(after, focus.version) })),
  )
  // Sent from this page: its next step follows the outcome.
  const [acted, setActed] = useState(false)
  const onActed = () => {
    setActed(true)
    setWas(focus)
    invalidate((k) => k === arcKeys.focus(ws) || k.startsWith('arcs.') || k.startsWith('focus.'))
  }
  const approve = useProposalSend({ p, setP: (u) => setP(typeof u === 'function' ? u(p) : u), draft: { choice: 'approve', reason: '' }, onActed, now })
  const [reason, setReason] = useState(() => keptProposal(p.key, 'deny')?.kept.draft.reason ?? '')
  const deny = useProposalSend({ p, setP: (u) => setP(typeof u === 'function' ? u(p) : u), draft: { choice: 'deny', reason }, onActed, now, as: 'deny' })
  const [denying, setDenying] = useState(() => !!keptProposal(p.key, 'deny'))
  // R262: a person's own focus proposal, read on the web; they may withdraw it while it is open.
  const mine = ownProposal(p.proposed.by, useMe().person.handle)
  // R281: Approve is offered, and the proposal waits on the viewer, only when the server's view says they may approve it.
  const stopped = pending && redactedStop(p)
  const may = pending && p.may_approve === true && !mine && !stopped
  const [withdrawing, setWithdrawing] = useState(false)
  const [why, setWhy] = useState('')
  const [taking, setTaking] = useState<{ busy: boolean; error?: unknown }>({ busy: false })
  const withdraw = async () => {
    setWithdrawing(false)
    setTaking({ busy: true })
    try {
      const r = await call(() => api.POST('/v1/proposals/{key}/withdraw', { params: { path: { key: p.key } }, body: { expected_version: p.version, ...(why.trim() ? { reason: why.trim() } : {}), idempotency_key: `withdraw-${p.key}-${p.version}` } }))
      setP({ ...p, state: 'withdrawn', version: r.proposal.version })
      setTaking({ busy: false })
      onActed()
    } catch (e) {
      setTaking({ busy: false, error: e })
    }
  }
  // Who approves, by name, from the members list as Focus versions reads it; the words alone where it is not read.
  const members = useMembers(ws)
  const editors = (members.data?.members ?? []).filter((m) => m.kind === 'human' && (m.access === 'admin' || m.arcs === 'edit')).map((m) => m.handle)
  const agent = !!(p.proposed.by as { connection?: string }).connection
  const who = actorShort(p.proposed.by)
  const fx = check.data?.effects
  const lanes = useMemo(() => {
    const cur = new Map((focus.now ?? []).map((r) => [r.arc, r]))
    const set = proposedFocus(body)
    const proposed = { ...focus, ...set, now: (set.now ?? []).map((r) => ({ ...cur.get(r.arc), ...r })) } as Focus
    return focusLanes(proposed, arcs, now)
  }, [focus, body, arcs, now])
  const changed = new Set(items.flatMap((it) => it.filter((r) => r.arc).map((r) => r.what)))
  const sending = approve.undo.waiting ? approve : deny.undo.waiting ? deny : undefined

  const rowOf = (r: ChangeRow, i: number) => (
    <li key={i} className={r.sign === '+' ? s.add : s.del} data-testid="fp-diff-row" data-sign={r.sign}>
      <span className={s.m} aria-label={r.sign === '+' ? 'Added' : 'Removed'}>{r.sign === '+' ? '+' : '−'}</span>
      <span className={s.pl}>{r.place}</span>
      <span className={s.tx}>
        {r.arc ? <><Key>{r.what}</Key> {title(r.what) ?? ''}</> : r.what}
        {r.note && <span className={s.st}> · {r.sign === '+' ? <ins>{r.note}</ins> : <del>{r.note}</del>}</span>}
      </span>
    </li>
  )
  const ctx = (place: string, what: React.ReactNode, note: string, k: string) => (
    <li key={k} className={s.ctx} data-testid="fp-diff-row" data-sign="">
      <span className={s.m} aria-hidden="true" />
      <span className={s.pl}>{place}</span>
      <span className={s.tx}>{what}<span className={s.st}> · {note}</span></span>
    </li>
  )
  // Now as it would be, each changed arc's rows in its place, then the other changes.
  const nowRows: React.ReactNode[] = []
  const used = new Set<number>()
  after.now.forEach((r, i) => {
    if (i === after.loose_at) nowRows.push(ctx(`Now ${i + 1}`, 'Loose work', 'no minimum', 'loose'))
    const at = items.findIndex((it) => it.some((x) => x.arc && x.what === r.arc))
    if (at >= 0) {
      used.add(at)
      nowRows.push(...items[at].map((x, j) => rowOf(x, at * 10 + j)))
    } else nowRows.push(ctx(`Now ${i + (i >= after.loose_at ? 2 : 1)}`, <><Key>{r.arc}</Key> {title(r.arc) ?? ''}</>, r.at_least ? `at least ${plural(r.at_least, 'agent')}` : 'no minimum', r.arc))
  })
  if (after.loose_at >= after.now.length) nowRows.push(ctx(`Now ${after.now.length + 1}`, 'Loose work', 'no minimum', 'loose'))
  const rest = items.flatMap((it, i) => (used.has(i) ? [] : it.map((x, j) => rowOf(x, i * 10 + j))))

  return (
    <Page {...head} title={keepPlace(proposalHead(items, title))} testid="fp-page">
      <div className={s.sub}>
        <Key>{p.key}</Key>
        {may && <Badge tone="accent">Waits on you</Badge>}
        {!pending && <Badge testid="fp-state">{p.state === 'approved' ? 'Approved' : p.state === 'denied' ? 'Denied' : p.state === 'withdrawn' ? 'Withdrawn' : 'Expired'}</Badge>}
        {stopped && <Badge tone="warning">redacted</Badge>}
        <Badge>Focus change</Badge>
      </div>
      <p className={s.raiser} data-testid="fp-raiser">
        <b>{who}</b> proposed it {ago(p.proposed.at, now)}, against focus version {against}
        {against === focus.version ? ', the current one' : `; the focus is at version ${focus.version} now`}
      </p>
      {may && <ApprovalWhy p={p} />}
      {p.state !== 'pending' && (
        <Alert tone={p.state === 'approved' ? 'success' : 'neutral'} testid="fp-outcome" title={p.state === 'approved' ? `Approved: focus version ${against + 1} is saved` : `${p.key} is ${p.state}`}>
          {p.deny_reason ? `“${p.deny_reason}”. ` : ''}
          {p.decided && `${actorShort(p.decided.by)}, ${ago(p.decided.at, now)}. `}
          <Link to={`/w/${ws}/arcs`}>Back to Projects</Link>
        </Alert>
      )}
      {acted && !pending && (
        <div className={s.after}>
          <ApproveNext current={p.key} now={now} />
        </div>
      )}
      {p.stale && pending && (
        <Alert tone="warning" testid="fp-stale" title="The focus has moved since">
          It was proposed against version {against}; the focus is at version {focus.version}, so approving it applies nothing. Deny it, or use Change… to make it again on the focus as it is.
        </Alert>
      )}
      <div className={s.layout}>
        <div className={s.main}>
          <Panel testid="fp-why" className={s.why}>
            <span className={s.eyebrow}>Why, in {who}’s words</span>
            <blockquote className={s.quote}>{p.reason && <KeyText text={p.reason} />}</blockquote>
            <p className={s.meta}>
              {who} {agent ? 'holds the projects permission at propose only: it may propose a change to the focus, never apply one.' : 'may propose a change to the focus; someone at edit level applies it.'}
            </p>
          </Panel>
          <Panel title="The change" level={2} count={items.length} countOn countTitle={`${plural(items.length, 'change')} to version ${against}`} countTestid="fp-count" testid="fp-change">
            <ul className={s.fdiff} aria-label="The focus, with each removed line and added line" data-testid="fp-diff">
              {nowRows}
              {rest}
            </ul>
            <p className={s.foot} data-testid="fp-stays">
              <Info size={14} /> {staysAsItIs(before, after)}
            </p>
          </Panel>
          <div className={s0.lanes}>
          <section className={s0.lane} aria-labelledby="fp-now" data-testid="fp-lane-now">
            <div className={s0.laneHead}>
              <h2 id="fp-now">Now</h2>
              {pending && !stopped && <span className={s0.rule}>if you approve</span>}
              {after.release && (
                <span className={s0.release}>
                  <Calendar size={14} /> <b>{after.release.name}</b> {dueWords(after.release.date, now)}
                </span>
              )}
              <span className={s0.end}>Offered to agents, top first</span>
            </div>
            <div className={s0.body}>
              <div className={s0.cols} aria-hidden="true">
                <span />
                <span>Project</span>
                <span className={s0.ag}>Agents now</span>
                <span />
              </div>
              {lanes.now.map((r) =>
                r.kind === 'loose' ? (
                  <div key="loose" className={`${s0.arow} ${s0.loose}`} data-testid="fp-now-row">
                    <span className={s0.rank}>{r.rank}</span>
                    <div className={s0.main}>
                      <div className={s0.title}>
                        <span className={s0.t}>Loose work</span>
                        <span className={s0.by}>bugs and chores with no project</span>
                      </div>
                    </div>
                    <div className={s0.agents}>
                      <span className={s0.faint}>no minimum</span>
                    </div>
                    <span />
                  </div>
                ) : (
                  <Link key={r.arc} to={`/t/${encodeURIComponent(r.arc)}`} className={`${s0.arow} ${changed.has(r.arc) ? s.changed : ''}`} data-testid="fp-now-row" data-key={r.arc}>
                    <span className={s0.rank}>{r.rank}</span>
                    <div className={s0.main}>
                      <div className={s0.title}>
                        <Key>{r.arc}</Key>
                        <span className={s0.t}>{byKey.get(r.arc)?.title ?? 'A project this read did not find'}</span>
                      </div>
                      {byKey.get(r.arc) && <ArcTags a={byKey.get(r.arc)!} labels={labels} now={now} />}
                      {byKey.get(r.arc) && progressParts(byKey.get(r.arc)!.rollup).length > 0 && <Progress a={byKey.get(r.arc)!} />}
                      {after.release && byKey.get(r.arc) && releaseLine(after.release.date, byKey.get(r.arc)!.rollup, now) && (
                        <p className={s0.date}>
                          <Calendar size={14} />
                          <span>{releaseLine(after.release.date, byKey.get(r.arc)!.rollup, now)}</span>
                        </p>
                      )}
                    </div>
                    <div className={s0.agents}>
                      <span>
                        <span className={r.agents > 0 ? s0.n : s0.faint}>{r.agents > 0 ? plural(r.agents, 'agent') : 'No agent'}</span> · {r.atLeast ? `at least ${r.atLeast}` : 'no minimum'}
                      </span>
                    </div>
                    <span />
                  </Link>
                ),
              )}
            </div>
          </section>
          </div>
          <Panel title="Details" level={2} testid="fp-details">
            <dl className={s.details}>
              <dt>Proposed by</dt>
              <dd>
                {who}, {agent ? 'an agent' : 'a person'}, {ago(p.proposed.at, now)}
              </dd>
              <dt>Against</dt>
              <dd>
                Focus version {against}. {against === focus.version ? 'It is still the current version.' : `The focus is at version ${focus.version} now.`}
              </dd>
              {pending && !stopped ? (
                <>
                  <dt>Approving</dt>
                  <dd>Saves focus version {focus.version + 1}. Agents hear it on their next call.</dd>
                </>
              ) : p.state === 'approved' && (
                <>
                  <dt>Approved</dt>
                  <dd data-testid="fp-saved">Saved focus version {against + 1}.</dd>
                </>
              )}
              <dt>Who approves</dt>
              <dd data-testid="fp-approvers">
                Anyone with the projects permission at edit level
                {editors.length > 0 ? (
                  <>
                    : {editors.map((h, i) => (
                      <span key={h}>
                        {i > 0 && ', '}
                        <b>{h}</b>
                      </span>
                    ))}
                  </>
                ) : (
                  '.'
                )}
              </dd>
              {(focus.history ?? []).find((h) => h.proposal) && (
                <>
                  <dt>Its last proposal</dt>
                  <dd data-testid="fp-last">{versionByWords((focus.history ?? []).find((h) => h.proposal)!)}</dd>
                </>
              )}
            </dl>
          </Panel>
        </div>
        {pending && <aside className={cx(s.side, stopped && s.first)} aria-label={stopped ? 'Your answer' : 'If you approve'}>
          <Panel title={stopped ? 'Your answer' : 'If you approve'} level={2} count={stopped ? undefined : items.length} countOn={!stopped && items.length > 0} countTitle={stopped ? undefined : plural(items.length, 'change')} testid="fp-review">
            <div className={s.review}>
            {!stopped && check.data && (check.data.violations ?? []).length > 0 && (
              <Alert tone="danger" testid="fp-problems" title={`${plural((check.data.violations ?? []).length, 'problem')} with it as the focus is now`}>
                <ul>{(check.data.violations ?? []).map((v, i) => <li key={i}>{violationText(v) || v.code}</li>)}</ul>
              </Alert>
            )}
            {!stopped && fx && (
              <p className={s.cost} data-testid="fp-effects">
                <Handoff size={15} />
                <span>
                  <b>{fx.holders_told ? `${plural(fx.holders_told, 'hand-off')}.` : 'No hand-offs.'}</b> {fx.holders_told ? 'No claim is broken.' : 'Nobody is moved, and no claim is broken.'}
                </span>
              </p>
            )}
            {!stopped && (check.data?.warnings ?? []).length > 0 && (
              <>
                <h3 className={s.eyebrow}>What agents will see</h3>
                <ol className={s.effects}>{(check.data?.warnings ?? []).map((v, i) => <li key={i}>{violationText(v) || v.code}</li>)}</ol>
              </>
            )}
            {may && (
              <p className={s.change}>
                Want it different?{' '}
                <button type="button" className={s.linkBtn} onClick={() => onCopy(after)} data-testid="fp-copy">
                  Change…
                </button>{' '}
                copies it into a draft of the focus, and the proposal stays open until you save or deny it.
              </p>
            )}
            {pending && (
              <div className={s.foot2} data-testid="fp-foot">
                {sending ? (
                  <>
                    <div className={s.sendText} data-testid="fp-countdown">
                      <b>{sending === approve ? 'Approving' : 'Denying'} in {Math.ceil(sending.undo.msLeft / 1000)} s</b>
                      <span><Key>{p.key}</Key></span>
                    </div>
                    <Button onClick={() => sending.undo.undo()} data-testid="fp-undo">Undo</Button>
                    <Button variant="primary" onClick={() => sending.undo.sendNow()} data-testid="fp-send-now">Send now</Button>
                  </>
                ) : mine ? (
                  <>
                    <div className={s.sendText}>
                      <b>Your proposal is open</b>
                      <span><Key>{p.key}</Key> · {stopped ? 'its text was redacted, so nobody can approve it' : 'nothing changes until someone at edit level approves it'}</span>
                    </div>
                    <Button aria-haspopup="dialog" onClick={() => setWithdrawing(true)} disabled={taking.busy} data-testid="fp-withdraw">Withdraw…</Button>
                  </>
                ) : may ? (
                  <>
                    <div className={s.sendText}>
                      <b>Approve the change?</b>
                      <span><Key>{p.key}</Key> · saves focus version {focus.version + 1}</span>
                    </div>
                    <Button aria-haspopup="dialog" onClick={() => setDenying(true)} data-testid="fp-deny">Deny…</Button>
                    <Button variant="primary" onClick={approve.send} disabled={!!approve.problem || approve.busy} data-testid="fp-approve">Approve</Button>
                  </>
                ) : level === 'edit' ? (
                  <>
                    <p className={s.sendText} data-testid="fp-deny-only">{approve.problem}</p>
                    <Button aria-haspopup="dialog" onClick={() => setDenying(true)} data-testid="fp-deny">Deny…</Button>
                  </>
                ) : (
                  <p className={s.meta} data-testid="fp-propose-only">{stopped || 'Your projects level here is propose: someone at edit level approves or denies it.'}</p>
                )}
              </div>
            )}
            {(approve.error || deny.error || taking.error) ? (
              <Alert tone="danger" testid="fp-error" title="It was not sent">
                {failureText(approve.error ?? deny.error ?? taking.error)}
              </Alert>
            ) : null}
            {may && approve.problem && !sending && <p className={s.meta}>{approve.problem}</p>}
            </div>
          </Panel>
        </aside>}
      </div>
      {denying && (
        <Dialog
          title={`Deny ${p.key}?`}
          onClose={() => setDenying(false)}
          testid="fp-deny-dialog"
          dirty={reason.trim() !== ''}
          footer={
            <>
              <Button onClick={() => setDenying(false)}>Cancel</Button>
              <Button
                variant="primary"
                disabled={!reason.trim()}
                onClick={() => {
                  setDenying(false)
                  deny.send()
                }}
                data-testid="fp-deny-confirm"
              >
                Deny {p.key}
              </Button>
            </>
          }
        >
          <p>{who} hears why. The focus stays as it is.</p>
          <TextArea label="Why" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={1000} rows={3} />
        </Dialog>
      )}
      {withdrawing && (
        <Dialog
          title={`Withdraw ${p.key}?`}
          onClose={() => setWithdrawing(false)}
          testid="fp-withdraw-dialog"
          dirty={why.trim() !== ''}
          footer={
            <>
              <Button onClick={() => setWithdrawing(false)}>Cancel</Button>
              <Button variant="primary" onClick={() => void withdraw()} data-testid="fp-withdraw-confirm">
                Withdraw {p.key}
              </Button>
            </>
          }
        >
          <p>Nobody can approve it after this, and the focus stays as it is. You may propose again.</p>
          <TextArea label="Why, if you like" value={why} onChange={(e) => setWhy(e.target.value)} maxLength={1000} rows={2} />
        </Dialog>
      )}
    </Page>
  )
}
