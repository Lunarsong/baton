// A config.change proposal reviewed in the workflow editor, at
// /w/:ws/admin/workflow?proposal=KEY (slice 2d plan, section 6, R64;
// workflow-editor.html, "An agent's proposal"): the workflow as proposed,
// read only, drawn as the map against the current one; its changes from the
// same config.validate a save runs, and what approving does to tickets; a
// version saved since it was proposed says so. Approve is the send bar's one
// primary with Undo and Send now; Deny… asks why; Copy into my draft leaves
// it waiting (R91, R92). /p/:key stays the proposal's one detail page (R86).

import { useEffect, useState } from 'react'
import { api, call } from '../../api/client'
import type { Config, ConfigValidateOut, ProposalView } from '../../api/types'
import { Page } from '../../components/Page'
import { proposalHeading } from '../../lib/proposalWhy'
import { ago } from '../../lib/format'
import { useNow, usePhone } from '../../lib/hooks'
import { useSubmit } from '../../lib/useSubmit'
import { reviewLabel } from '../../lib/workflow'
import { everyChange } from '../../lib/workflowDraft'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { ErrorState } from '../../ui/ErrorState'
import { TextArea } from '../../ui/TextField'
import { Who } from '../../ui/Who'
import { ApprovalWhy } from '../approve/ApprovalWhy'
import { firstProposalDraft, ProposalOutcome, useProposalSend } from '../approve/Flow'
import { newProposalDraft, ProposalFacts, type ProposalDraft } from '../approve/ProposalCard'
import { DenyChoice, DENY_MAX } from '../approve/RequestCard'
import { getProposal } from '../approve/requests'
import { SendBar } from '../decide/SendBar'
import { ChangeList, EffectList, movesWords, splitNotes, violationWords, WarningList } from './dialogs'
import { WorkflowMap } from './Map'
import s from './Workflow.module.css'

/** A config.change proposal's body: the config proposed, its map and the version it was made against. */
export interface ProposedConfig {
  config: Config
  state_map?: Record<string, string>
  expected_version?: number
}

export interface ProposalReviewProps {
  ws: string
  wsLabel: string
  pkey: string
  /** The config stored now, and its version. */
  base: { cfg: Config; version: number }
  /** The project workflow in force, for its steps' names. */
  steps?: Config['workflow']
  counts: Record<string, number> | undefined
  /** Approved or denied from here. */
  onActed: () => void
  /** Copy into my draft: the proposed config becomes the editor's draft; the proposal stays pending. */
  onCopy: (body: ProposedConfig) => void
}

export function ProposalReview(props: ProposalReviewProps) {
  const [p, setP] = useState<ProposalView>()
  const [draft, setDraft] = useState<ProposalDraft>(newProposalDraft)
  const load = useSubmit(async () => {
    const got = (await getProposal(props.pkey, true)).proposal
    setP(got)
    setDraft((dr) => (dr.choice === '' ? firstProposalDraft(got) : dr))
  })
  useEffect(() => {
    void load.run()
    // Once per key.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.pkey])
  const crumbs = [
    { label: props.wsLabel || props.ws, to: `/w/${props.ws}/board` },
    { label: 'Workflow', to: `/w/${props.ws}/admin/workflow` },
    { label: props.pkey, to: `/p/${props.pkey}` },
    { label: 'Review' },
  ]
  if (!p)
    return (
      <Page title={props.pkey} docTitle={`${props.pkey} review`} crumbs={crumbs} testid="wf-proposal" loading={load.error ? undefined : 'Loading the proposal'}>
        {load.error ? <ErrorState error={load.error} what={props.pkey} title="The proposal could not be read." onRetry={() => load.run()} /> : null}
      </Page>
    )
  return <Review {...props} p={p} setP={setP} draft={draft} setDraft={setDraft} crumbs={crumbs} />
}

function Review({ p, setP, draft, setDraft, crumbs, ...props }: ProposalReviewProps & { p: ProposalView; setP: (p: ProposalView | undefined) => void; draft: ProposalDraft; setDraft: (d: ProposalDraft) => void; crumbs: { label: string; to?: string }[] }) {
  const { ws, base } = props
  const now = useNow(5_000)
  const send = useProposalSend({ p, setP: (v) => setP(typeof v === 'function' ? v(p) : v), draft, onActed: props.onActed, now })
  const body = p.body as ProposedConfig | undefined
  // A state's name as proposed, or as stored for one the proposal removes.
  const label = reviewLabel(body?.config ?? base.cfg, base.cfg, props.steps)
  const [check, setCheck] = useState<ConfigValidateOut>()
  // Its changes against the config stored now, from the check a save runs.
  useEffect(() => {
    if (!body?.config) return
    let live = true
    const sent = { config: body.config, ...(body.state_map ? { state_map: body.state_map } : {}) }
    everyChange((full) => call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws }, ...(full ? { query: { full } } : {}) }, body: sent }))).then(
      (r) => live && setCheck(r),
      () => live && setCheck(undefined),
    )
    return () => {
      live = false
    }
    // The proposal's body and the stored version decide the answer.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.key, ws, base.version])

  const made = body?.expected_version
  const moved = made !== undefined && made !== base.version
  const changes = check?.changes ?? []
  // On a phone the list folds past four rows, as the editor's own review does.
  const phone = usePhone()
  // A coordinator_move_added warning shows beside its move, when that row is drawn.
  const notes = splitNotes(changes, check?.warnings ?? [], phone)
  const nChanges = changes.length + (check?.changes_more ?? 0)
  const moves = movesWords((check?.effects ?? []).reduce((a, e) => a + (e.remapped ?? 0), 0), check?.effects_more)
  const deny = send.state === 'pending' && draft.choice === 'deny'
  const proposer = p.proposed.by?.handle ?? 'The proposer'

  return (
    <Page
      title={`${p.key}: ${proposalHeading(p)}`}
      docTitle={`${p.key} review`}
      crumbs={crumbs}
      testid="wf-proposal"
      meta={
        <>
          {/* The proposer first, as drawn: who, the role they acted in, and when. */}
          {p.proposed.by?.handle && (
            <span data-testid="wf-proposer">
              <Who handle={p.proposed.by.handle} kind={p.proposed.by.kind} /> {p.proposed.by.role ? `as ${p.proposed.by.role} · ` : ''}
              {ago(p.proposed.at, now)} ·{' '}
            </span>
          )}
          <ProposalFacts p={p} now={now} />
          {made !== undefined && <span> · proposed against version {made}</span>}
        </>
      }
    >
      {send.state === 'pending' && !send.cannotApprove && <ApprovalWhy p={p} />}
      {(moved || p.stale) && (
        <Alert tone="warning" testid="wf-proposal-stale">
          <b>The workflow changed after this was proposed:</b> version {base.version} is saved now, and the changes below are against it. Approving would apply nothing; deny it and ask {proposer} for a fresh one, or copy it into your draft.
        </Alert>
      )}
      {p.reason && <p className={s.pWhy}>{p.reason}</p>}
      {body?.config && (
        <WorkflowMap
          stored={base.cfg}
          draft={body.config}
          counts={props.counts}
          sel=""
          label={label}
          readOnly
          title="The workflow as proposed"
          whose="the proposal"
          onSelect={() => undefined}
          onAdd={() => undefined}
          onAllow={() => undefined}
          onStop={() => undefined}
          onRules={() => undefined}
          onShift={() => undefined}
          onRemove={() => undefined}
        />
      )}
      <div className={s.twoCol}>
        <section aria-labelledby="wf-pr-ch">
          <h3 className={s['rv-h']} id="wf-pr-ch">
            Changes · {check ? nChanges : '…'}
          </h3>
          {check && <ChangeList changes={changes} more={check.changes_more ?? 0} label={label} effects={check.effects ?? []} fold={phone} notes={notes.placed} />}
          {(check?.violations ?? []).length > 0 && (
            <ul className={`${s.fx} ${s.bad}`} data-testid="wf-violations">
              {check!.violations!.map((v, i) => (
                <li key={i}>{violationWords(v)}</li>
              ))}
            </ul>
          )}
        </section>
        <section aria-labelledby="wf-pr-fx">
          <h3 className={s['rv-h']} id="wf-pr-fx">
            What approving does
          </h3>
          {check && <EffectList effects={check.effects ?? []} more={check.effects_more} label={label} />}
          {notes.rest.length + (check?.warnings_more ?? 0) > 0 && <WarningList warnings={notes.rest} more={check?.warnings_more} />}
        </section>
      </div>
      <ProposalOutcome p={p} now={now} error={send.error} />
      {deny && (
        <TextArea
          label={`Why deny ${p.key}?`}
          rows={2}
          maxLength={DENY_MAX}
          placeholder={`${proposer} reads this with the denial`}
          value={draft.reason}
          disabled={send.undo.waiting || send.busy}
          onChange={(e) => setDraft({ ...draft, reason: e.target.value })}
          hint={`${[...draft.reason].length} of ${DENY_MAX} characters. Plain text.`}
          data-testid="deny-reason"
        />
      )}
      {send.state === 'pending' && (
        <SendBar
          testid="proposal-send-bar"
          docked
          sticky={false}
          secondary={
            <>
              {body?.config && (
                <Button disabled={send.undo.waiting || send.busy} onClick={() => props.onCopy(body)} data-testid="wf-proposal-copy">
                  Copy into my draft
                </Button>
              )}
              <DenyChoice choice={draft.choice} canApprove={!send.cannotApprove} locked={send.undo.waiting || send.busy} onChoice={(choice) => setDraft({ ...draft, choice })} />
            </>
          }
          summary={deny ? `Deny ${p.key}` : `Approve ${p.key}: saves version ${base.version + 1}${moves ? ` and ${moves}` : ''}`}
          problem={send.problem}
          canSend={!send.problem && !send.busy}
          waiting={send.undo.waiting}
          msLeft={send.undo.msLeft}
          busy={send.busy}
          label={deny ? 'Deny' : 'Approve'}
          tone={deny ? 'danger' : 'primary'}
          onSend={send.send}
          onUndo={send.undo.undo}
          onSendNow={send.undo.sendNow}
        />
      )}
    </Page>
  )
}
