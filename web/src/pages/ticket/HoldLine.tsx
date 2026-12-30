// The ticket's claim line (ticket-3.html): under the facts, who holds it and
// where, the lease in words beside its ring, when it was claimed and when the
// holder last reported progress, or, in an active state, that nobody holds
// it and why that matters (outside them an unheld ticket has no line); and Claim, Release, Take over and Break claim, each confirmed in a
// dialog that says what happens. A takeover of a holder that still renews is
// forced and says so; a claim that changed while a dialog was open is read
// again and shown, keeping the reason.
import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { api, ApiError, call } from '../../api/client'
import type { components } from '../../api/schema'
import type { CurrentView, MemberView, TicketView } from '../../api/types'
import { invalidate, TRUST_JUST_READ, useApi } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { agentTag } from '../../lib/claims'
import { ago } from '../../lib/format'
import { projectWords } from '../../lib/problem'
import { breakWaitTarget, claimDrift, heldMeta, holderHealth, holderName, leaseLength, readyNames, handedOffWaiting, quietMeta, showsUnheldLine, takeoverForced, unheldMeta, type ClaimTimings } from '../../lib/holdLine'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Ban, Claim, Swap, Unclaim } from '../../icons'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { Dialog } from '../../ui/Dialog'
import { LeaseRing } from '../../ui/LeaseRing'
import { TextArea, TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { AgentTag } from '../../ui/Who'
import s from './HoldLine.module.css'

type SnapshotClaim = components['schemas']['SnapshotClaim']
type ClaimBrief = components['schemas']['ClaimBrief']
type Act = 'claim' | 'release' | 'takeover' | 'break'

export const claimKey = (key: string) => `claim:${key}`

/**
 * The ticket's claim block, from snapshot.get; one read for the line and the
 * hand-off composer. A read just made is trusted by the next part of the
 * page that mounts it, as the ticket's own read is: a claim's event, a
 * claim action and an invalidation read it again. With the ticket's last
 * change, changed, a quiet ticket's is read again at each: its holder's
 * entry, a hand-off or a wait moves its hours or ends them, and none of them
 * is a claim's event.
 */
export function useClaim(key: string | undefined, changed?: number) {
  const read = useApi<SnapshotClaim>(key ? claimKey(key) : null, async () => (await call(() => api.GET('/v1/tickets/{key}/snapshot', { params: { path: { key: key! } } }))).claim, { trust: TRUST_JUST_READ })
  const seen = useRef(changed)
  const quiet = !!read.data?.quiet
  const { reload } = read
  useEffect(() => {
    if (changed === seen.current) return
    seen.current = changed
    if (quiet) void reload()
  }, [changed, quiet, reload])
  return read
}

export interface HoldLineProps {
  t: TicketView
  cur: CurrentView | undefined
  me: string
  canWrite: boolean
  timings: ClaimTimings | undefined
  members: readonly MemberView[]
  roles: readonly string[]
  /** A state's display name, by its key: a project's from the projects' workflow. */
  stateName: (key: string) => string
  /** On a project's page, whose line goes on once its quiet hours are over (quietMeta). */
  project?: boolean
  now: number
  /** Release from an active state without a hand-off: open the hand-off composer. */
  onHandoff: () => void
}

export function HoldLine(p: HoldLineProps) {
  const claim = useClaim(p.t.key, p.t.changed?.seq)
  const [act, setAct] = useState<Act>()
  const c = claim.data
  if (!c) return null
  const live = c.active ?? undefined
  const mine = !!live && live.actor === p.me && !!live.human
  // An agent holder's tag beside its name, with its responsible human (R367).
  const agent = !!live && !live.human && (!!live.responsible || p.members.find((m) => m.handle === live.actor)?.kind === 'agent')
  const names = readyNames(p.t.assignees ?? [], c.last?.role)
  const health = live ? holderHealth(live, p.timings, p.now) : undefined
  const done = () => {
    setAct(undefined)
    invalidate(claimKey(p.t.key))
    invalidate(`ticket.get:${p.t.key}`)
    const ws = p.t.key.slice(0, p.t.key.lastIndexOf('-'))
    invalidate(`board.get:${ws}`)
  }
  const dialog = act && <ClaimDialog act={act} p={p} c={c} names={names} onDone={done} onCancel={() => setAct(undefined)} onReread={() => claim.reload()} />
  // A release moves the ticket back to Ready (BAT-D50 B), where nobody
  // holding it shows no line; a dialog the person has open stays, with
  // what they typed, and says the claim changed. The dialog keeps its
  // place after the line whether the line shows or not, so React keeps it.
  const shows = !!live || showsUnheldLine(p.t.category)
  return (
    <>
      {shows && (
        <div className={[s.line, !live && s.unheld, health?.missed && s.warn].filter(Boolean).join(' ')} role="group" aria-label="Claim" data-testid="hold-line">
          {live ? (
            <>
              <span className={s.holder}>
                <Claim size={16} aria-hidden="true" />
                <span data-testid="hold-holder">
                  {mine ? 'You hold it' : `Held by ${live.actor}`} {agent && <AgentTag className={s.agentTag} testid="hold-agent-tag">{agentTag(live.responsible ? [live.responsible] : [])}</AgentTag>}
                  {agent && ' '}
                  {live.host_label || live.human ? <span className={s.at}>· {live.host_label || 'web'}</span> : null}
                </span>
              </span>
              {live.expires_at ? <LeaseRing expiresAt={live.expires_at} leaseS={leaseLength(live, p.timings)} notRenewing={health?.missed} now={p.now} long /> : null}
              <span className={s.meta}>{heldMeta(live, p.now)}</span>
              {p.canWrite && (
                <span className={s.acts}>
                  {mine ? (
                    <Button size="sm" icon={<Unclaim size={14} />} aria-haspopup="dialog" onClick={() => setAct('release')} data-testid="hold-release">
                      Release…
                    </Button>
                  ) : (
                    <>
                      <Button size="sm" icon={<Swap size={14} />} aria-haspopup="dialog" onClick={() => setAct('takeover')} data-testid="hold-takeover">
                        Take over…
                      </Button>
                      <Button size="sm" variant="ghost" data-tone="danger" className={s.breakClaim} icon={<Ban size={14} />} aria-haspopup="dialog" onClick={() => setAct('break')} data-testid="hold-break">
                        Break claim…
                      </Button>
                    </>
                  )}
                </span>
              )}
            </>
          ) : (
            <>
              <span className={s.holder}>
                <Unclaim size={16} aria-hidden="true" />
                <span data-testid="hold-holder">Nobody holds it</span>
              </span>
              <span className={s.meta} data-testid="hold-unheld-meta">
                {quietMeta(c.quiet, { state: p.stateName(p.t.state), backTo: c.quiet?.back_to && p.stateName(c.quiet.back_to), me: p.me, project: p.project }, p.now) ||
                  unheldMeta(p.t.category, p.cur?.waits?.count ?? 0, names, c.last, p.now, handedOffWaiting(p.t.category, c.last, p.t.state_entered_at))}
              </span>
              {p.canWrite && p.t.category !== 'done' && p.t.category !== 'closed' && (
                <span className={s.acts}>
                  <Button size="sm" icon={<Claim size={14} />} aria-haspopup="dialog" onClick={() => setAct('claim')} data-testid="hold-claim">
                    Claim…
                  </Button>
                </span>
              )}
            </>
          )}
        </div>
      )}
      {dialog}
    </>
  )
}

function ClaimDialog({ act, p, c, names, onDone, onCancel, onReread }: { act: Act; p: HoldLineProps; c: SnapshotClaim; names: string[]; onDone: () => void; onCancel: () => void; onReread: () => Promise<void> }) {
  const toast = useToast()
  const idem = useIdemKey()
  const formId = useId()
  const [reason, setReason] = useState('')
  const [waitOn, setWaitOn] = useState(false)
  const [waitFor, setWaitFor] = useState('')
  const [waitWhy, setWaitWhy] = useState('')
  const [changed, setChanged] = useState('')
  const [checked, setChecked] = useState(false)
  const live = c.active ?? undefined
  // The claim the person read when the dialog opened, or after it changed:
  // the line reads the claim again on the ticket's claim events, so a claim
  // that changed meanwhile is shown before anything is sent (ticket-3.html,
  // view 5). '' follows the next read, after the server said claim_changed.
  const liveKey = live ? `${live.id}:${live.version}` : 'none'
  const [basis, setBasis] = useState(liveKey)
  const [opened] = useState(live)
  useEffect(() => {
    if (basis === '') setBasis(liveKey)
  }, [basis, liveKey])
  const shown = live ?? opened
  const onOther = act === 'takeover' || act === 'break'
  const key = p.t.key
  const forced = act === 'takeover' && !!live && takeoverForced(live, p.timings, p.now)
  const needsHandoff = act === 'release' && p.t.category === 'active' && !c.handoff_since_claim
  const wait = waitOn ? breakWaitTarget(waitFor, p.members.map((m) => m.handle), p.roles) : undefined
  const problem = (act === 'takeover' || act === 'break') && !reason.trim() ? 'Say why; the holder and its owner see it.' : waitOn && !wait ? 'Name a ticket key, a member or a role.' : ''

  const submit = useSubmit(async () => {
    setChecked(true)
    if (problem) return
    if (needsHandoff) {
      onCancel()
      p.onHandoff()
      return
    }
    if (onOther && basis !== '' && basis !== liveKey) {
      setChanged(claimDrift(basis.slice(0, basis.lastIndexOf(':')), live))
      setBasis(liveKey)
      return
    }
    if (onOther && !live) return
    const path = { params: { path: { key } } }
    const expect = { expected_claim_id: live?.id ?? '', expected_claim_version: live?.version ?? 0 }
    try {
      if (act === 'claim') await call(() => api.POST('/v1/tickets/{key}/claim', { ...path, body: { idempotency_key: idem.get() } }))
      else if (act === 'release') await call(() => api.POST('/v1/tickets/{key}/claim/release', { ...path, body: { idempotency_key: idem.get() } }))
      else if (act === 'takeover') await call(() => api.POST('/v1/tickets/{key}/claim/takeover', { ...path, body: { ...expect, reason: reason.trim(), ...(forced ? { force: true } : {}), idempotency_key: idem.get() } }))
      else
        await call(() =>
          api.POST('/v1/tickets/{key}/claim/break', {
            ...path,
            body: { ...expect, reason: reason.trim(), ...(wait ? { wait: { ...wait, ...(waitWhy.trim() ? { reason: waitWhy.trim() } : {}) } } : {}), idempotency_key: idem.get() },
          }),
        )
      idem.settle()
      toast(
        act === 'claim' ? `You hold ${key}.` : act === 'release' ? `${key} is released.` : act === 'takeover' ? `You hold ${key}; ${live?.actor} is told.` : `${live?.actor}’s claim on ${key} is broken.`,
        'success',
      )
      onDone()
    } catch (e) {
      idem.settle(e)
      if (e instanceof ApiError && e.code === 'claim_changed') {
        // Read the claim again and ask again, keeping the reason (ticket-3.html, view 5).
        setChanged(projectWords(e.problem.detail))
        await onReread()
        setBasis('')
        return
      }
      throw e
    }
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    void submit.run()
  }

  const who = live ? holderName(live) : ''
  const h = live ? holderHealth(live, p.timings, p.now) : undefined
  const idleFor = live ? p.now - (live.progress_at ?? live.taken_at) : 0
  const hours = Math.round((p.timings?.human_claim_s ?? 28_800) / 3600)
  const youHold = `You hold ${key} for up to ${hours} hours, while your session lasts.`
  const seen = shown?.human ? `${shown.actor} sees it.` : `${shown?.actor} and its owner see it.`
  const title =
    act === 'claim' ? `Claim ${key}?` : act === 'release' ? `Release ${key}?` : act === 'takeover' ? `Take over ${key} from ${shown?.actor}?` : `Break ${shown?.actor}’s claim on ${key}?`
  const label =
    act === 'claim'
      ? 'Claim'
      : act === 'release'
        ? needsHandoff
          ? 'Write a hand-off'
          : 'Release'
        : act === 'takeover'
          ? forced
            ? 'Take over, forced'
            : 'Take over'
          : wait || waitOn
            ? 'Break claim and add the wait'
            : 'Break claim'
  const danger = forced || act === 'break'

  return (
    <Dialog
      title={title}
      onClose={onCancel}
      dirty={[reason, waitWhy].some((w) => !!w.trim()) && !submit.busy}
      testid={`claim-dialog-${act}`}
      footer={
        <>
          <Button onClick={onCancel} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form={formId} variant={danger ? 'danger' : 'primary'} busy={submit.busy} data-testid="claim-dialog-go">
            {label}
          </Button>
        </>
      }
    >
      <form id={formId} onSubmit={onSubmit} noValidate>
        {onOther && (changed || !live) && (
          <Alert tone="warning" role="alert" className={s.notice} testid="claim-changed">
            {live ? (
              <p>
                <b>The claim changed while this was open.</b> {changed} Read it, then {act === 'takeover' ? 'take over' : 'break it'} or cancel.
              </p>
            ) : (
              <p>
                <b>The claim changed while this was open.</b> Nobody holds {key} now, so there is nothing to {act === 'takeover' ? 'take over' : 'break'}. Cancel, then claim it if you mean to.
              </p>
            )}
          </Alert>
        )}
        {forced && live && h && (
          <Alert tone="danger" role="none" className={s.notice} testid="claim-forced">
            <p>
              <b>{live.actor} is still renewing:</b> it renewed its lease {ago(h.renewedAt, p.now)}
              {live.progress_at ? ` and reported progress ${ago(live.progress_at, p.now)}` : ''}. Taking over now is forced.
            </p>
          </Alert>
        )}
        {act === 'takeover' && !forced && live && h && (
          <p className={s.from}>
            {who}
            {h.idle ? ` has made no progress for ${Math.max(1, Math.round(idleFor / 60_000))} min, past half its ${Math.round((p.timings?.idle_limit_s ?? 7200) / 3600)} h idle limit (idle holder)` : ''}
            {h.idle && h.missed ? ', and' : ''}
            {h.missed ? ` has stopped renewing: its lease has ${Math.max(0, Math.ceil(((live.expires_at ?? 0) - p.now) / 60_000))} min left` : ''}. So this takeover is not forced.
          </p>
        )}
        <div className={s.happens} data-testid="claim-happens">
          {act === 'claim' && (
            <>
              <b>What happens</b>
              <ul>
                <li>{youHold.replace(`You hold ${key}`, 'You hold it')}</li>
                <li>No agent moves it, edits its summary or hands it off while you hold it; people still can, and you are told when they do. Anyone can add notes, questions and evidence.</li>
                {names.length > 0 && <li>It leaves the ready lists of {names.join(' and ')}.</li>}
              </ul>
            </>
          )}
          {act === 'release' && (
            <>
              <b>What happens</b>
              <ul>
                <li>
                  Nobody holds it. It stays in {p.stateName(p.t.state)}.
                </li>
                {needsHandoff ? (
                  <li>It is active, so a hand-off comes first: the hand-off composer writes one, then releases it.</li>
                ) : (
                  p.cur?.last_handoff && <li>Your hand-off of {ago(p.cur.last_handoff.created_at, p.now)} tells the next holder where you stopped.</li>
                )}
                {p.t.category === 'active' && names.length > 0 && <li>It joins the ready lists of {names.join(' and ')}, after the work they hold and parked work coming back to them.</li>}
              </ul>
            </>
          )}
          {(act === 'takeover' || act === 'break') && live && (
            <>
              <b>What happens to {live.actor}</b>
              <ul>
                <li>{act === 'break' ? 'Its claim ends now, recorded with your reason; nobody takes it.' : 'Its claim ends now, recorded with your reason.'}</li>
                <li>
                  It is told on its next call that {act === 'break' ? 'its claim was broken' : 'it lost the claim'}; from then on its moves, summary edits and hand-offs on {key} are refused. Its notes and open items stay.
                </li>
              </ul>
              <b>Then</b>
              <ul>
                {act === 'takeover' ? (
                  <li>{youHold}</li>
                ) : (
                  <li>
                    Nobody holds {key}. It stays in {p.stateName(p.t.state)}, unheld.{' '}
                    {readyNames([...(p.t.assignees ?? []), live.actor], live.role).length > 0 && !wait
                      ? `Without a wait it is in the ready lists of ${readyNames([...(p.t.assignees ?? []), live.actor], live.role).join(', ')}, and any of them can claim it again now.`
                      : ''}
                  </li>
                )}
              </ul>
            </>
          )}
        </div>
        {(act === 'takeover' || act === 'break') && (
          <TextArea label="Reason" name="claim-reason" rows={2} maxLength={200} value={reason} onChange={(e) => setReason(e.target.value)} hint={changed ? `Kept from before. ${seen}` : `Required. ${seen}`} error={checked && !reason.trim() ? problem : undefined} data-testid="claim-reason" />
        )}
        {act === 'break' && (
          <div className={s.addWait}>
            <Checkbox label="Add a wait, so the work stops too" checked={waitOn} onChange={(e) => setWaitOn(e.target.checked)} data-testid="break-wait-on" />
            {waitOn && (
              <>
                <TextField label="It waits for" name="break-wait-for" value={waitFor} onChange={(e) => setWaitFor(e.target.value)} hint="A ticket key, a member or a role." error={checked && !wait ? 'Name a ticket key, a member or a role.' : undefined} data-testid="break-wait-for" />
                <TextField label="Why" name="break-wait-why" value={waitWhy} onChange={(e) => setWaitWhy(e.target.value)} maxLength={200} data-testid="break-wait-why" />
              </>
            )}
            <p className={s.hint}>Optional. With a wait, {key} leaves the ready lists until the wait closes, so nobody claims it before then.</p>
          </div>
        )}
        {!changed && <ProblemNotice error={submit.error} />}
      </form>
    </Dialog>
  )
}

export type { ClaimBrief }
