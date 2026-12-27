// A proposal's card (slice 2b follow-up plan, section 6; rulings 5 to 7):
// an enrolled agent proposed an admin operation, and a human approves
// exactly what it does. The card gives the operation in words, the
// proposer and why, a config change's diff marked + and − (one column on a
// phone; each value as written, a text with line breaks line by line), the
// body as fields and as JSON, and a banner when the object
// has moved since, so that approving would apply nothing. Approve sends
// the stored body unchanged (lib/approvals.ts approvalRequest); there is
// nothing to edit. A connection's permissions are each said with its
// consequence, and Approve confirms each power they give (R95(a)). The
// same card is /p/:key's and one of the Approve tab's on
// /decide. On /p/:key approving is the Send bar's one Approve, and the card
// offers Deny… (ruling R92); in a batch each card chooses.
import { useRef, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { ProposalView } from '../../api/types'
import { Diff } from '../../ui/Diff'
import { AllowProposal, TemplateProposal } from './TemplateProposal'
import { ItemProposal } from './ItemProposal'
import { MoveProposal } from './MoveProposal'
import { ArcsProposal, tickedMoves } from './ArcsProposal'
import { DocSaveProposal } from './DocSaveProposal'
import { WorkspaceProposal, WsKey } from './WorkspaceProposal'
import { proposalLink } from '../../lib/docProposal'
import { proposalHeading, scopesWas } from '../../lib/proposalWhy'
import { newWorkspace, workspaceDenial, workspaceStop } from '../../lib/newWorkspace'
import { ApprovalWhy, whole } from './ApprovalWhy'
import { bodyCut, bodyFields, confirmWords, FIELD_WORDS, focusFields, leftText, operationLabel, paramsText, POWER_WORDS, powerName, proposalApproveProblem, proposalChanges, SCOPE_WORDS, sortScopes, type MoveConfirm } from '../../lib/approvals'
import { Checkbox } from '../../ui/Check'
import { cx } from '../../lib/cx'
import { actorShort, ago, plural } from '../../lib/format'
import { Alert } from '../../ui/Alert'
import { Badge, stateLook } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Disclosure } from '../../ui/Disclosure'
import { TextArea } from '../../ui/TextField'
import d from '../decide/Decide.module.css'
import s from './Approve.module.css'
import { DenyChoice, DENY_MAX, useDenyFocus } from './RequestCard'
import { Key } from '../../ui/Key'

export interface ProposalDraft {
  choice: '' | 'approve' | 'deny'
  reason: string
  /** A move's confirms, given by the person approving it (R246). */
  confirms?: MoveConfirm[]
  /** An arcs.move's moves its person unticked, left out of the approval (BAT-231). */
  skip?: string[]
}

/** A fresh draft: '' in a batch, where a card chooses; 'approve' or 'deny' on /p/:key (ruling R92). */
export const newProposalDraft = (choice: ProposalDraft['choice'] = ''): ProposalDraft => ({ choice, reason: '' })

/** A draft with this choice; a denial of a workspace no one can approve starts with the reason why. */
export const chooseFor = (p: ProposalView, dr: ProposalDraft, choice: ProposalDraft['choice']): ProposalDraft => ({ ...dr, choice, reason: choice === 'deny' ? dr.reason || workspaceDenial(p) : dr.reason })

export interface ProposalCardProps {
  p: ProposalView
  draft: ProposalDraft
  onDraft: (d: ProposalDraft) => void
  now: number
  locked?: boolean
  focused?: boolean
  result?: ReactNode
  /** The card links its key to /p/:key, except on that page. */
  linkKey?: boolean
  testid?: string
  /**
   * page (/p/:key): approving is the Send bar's, and the card offers Deny…;
   * batch: the card chooses.
   */
  mode?: 'page' | 'batch'
  /** Why this viewer cannot approve it though they may deny it (an operator who is not the workspace's admin), or ''. */
  cannotApprove?: string
  /**
   * The page's Send bar, docked as the card's footer as a decision card's
   * is (critique C-09), given the card's Deny… for its secondary slot
   * (round 1, R1-26).
   */
  footer?: ReactNode | ((deny: ReactNode) => ReactNode)
  /** The confirms a refused approval of a move asks for (R246): the card offers them, as the move dialog does. */
  asks?: MoveConfirm[]
}

/** Whether a pending proposal can be approved at all: not stale, its proposer still there, and a new workspace's admin there and its key free. */
export function approvable(p: ProposalView): boolean {
  return !p.stale && !p.proposer_gone && !workspaceStop(p)
}

/** A proposal's state now: a pending one past its expiry is expired. */
export function proposalState(p: Pick<ProposalView, 'state' | 'expires_at'>, now: number): ProposalView['state'] {
  return p.state === 'pending' && now >= p.expires_at ? 'expired' : p.state
}

/** Why Approve cannot be chosen, or "". */
export function proposalProblem(p: ProposalView, dr: ProposalDraft, now: number): string {
  if (proposalState(p, now) !== 'pending') return `It is ${proposalState(p, now)}.`
  if (dr.choice === '') return 'Choose Approve or Deny.'
  if (dr.choice === 'deny') return dr.reason.trim() ? '' : 'Say why: the proposer is shown it.'
  if (p.stale) return 'It is stale: approving would apply nothing. Deny it, and ask for a fresh proposal.'
  if (p.proposer_gone) return 'Its proposer is no longer active, so it cannot be approved. Deny it.'
  if (workspaceStop(p)) return workspaceStop(p)
  if (p.operation === 'arcs.move' && p.arcs && tickedMoves(p.arcs, dr.skip).length === 0) return 'Tick at least one move, or deny it.'
  return ''
}

/** The proposal's key, operation, state and time left: the card's first line, or its page's meta row (round 2, R2-57). */
export function ProposalFacts({ p, now, linkKey = false }: { p: ProposalView; now: number; linkKey?: boolean }) {
  const state = proposalState(p, now)
  const open = state === 'pending'
  return (
    <>
      {linkKey ? (
        <Link to={proposalLink(p)} className={d.cardKey}>
          <Key>{p.key}</Key>
        </Link>
      ) : (
        <Key>{p.key}</Key>
      )}
      {/* The operation in words; the API's code in its title (round 1, R1-38). */}
      <Badge outline title={p.operation}>
        {operationLabel(p.operation)}
      </Badge>
      {/* A normal state is never drawn as an alarm: pending is accent, and the
          warning tone is kept for warnings (critique C-26). */}
      {/* The kit's one tone per state: "pending" is the neutral outline (round 3, R3-38). */}
      <Badge {...stateLook(state)}>{state}</Badge>
      {p.stale && <Badge tone="warning">stale</Badge>}
      {p.proposer_gone && open && <Badge tone="warning">proposer gone</Badge>}
      {p.approver_gone && open && <Badge tone="warning">approver gone</Badge>}
      {open && <span className={cx(d.muted, d.nowrap)}>{leftText(p.expires_at, now)}</span>}
    </>
  )
}

export function ProposalCard({ p, draft, onDraft, now, locked, focused, result, linkKey = true, testid = 'proposal-card', mode = 'batch', cannotApprove = '', footer, asks = [] }: ProposalCardProps) {
  const state = proposalState(p, now)
  const open = state === 'pending'
  const lines = proposalChanges(p.diff)
  // A connection's permissions, each in the words /approve and Team use,
  // with the consequence of a powerful one and the new ones marked (round 2,
  // R2-42); the server's sentence names the set it replaces.
  const bodyScopes = (p.body as { scopes?: unknown } | null)?.scopes
  const connectionOp = p.operation === 'connection.add' || p.operation === 'connection.update'
  const scopes = connectionOp && Array.isArray(bodyScopes) ? sortScopes(bodyScopes.map(String)) : undefined
  const was = scopesWas(p)
  const agent = p.params?.handle ?? /\(([^)]+)\)/.exec(p.what)?.[1] ?? 'The agent'
  const fields = (p.operation === 'config.change' ? bodyFields(p.body).filter((f) => !f.path.startsWith('config')) : p.operation === 'focus.change' ? focusFields(p.body) : bodyFields(p.body)).filter((f) => f.path !== 'expected_version' && !(scopes && f.path === 'scopes'))
  const set = (x: Partial<ProposalDraft>) => onDraft({ ...draft, ...x })
  const madeAgainst = (p.body as { expected_version?: unknown } | null)?.expected_version as number | undefined
  const omittedDiff = p.omitted?.diff_changes ?? 0
  const params = Object.entries(p.params ?? {})
  const heading = proposalHeading(p)
  // The page's words, or in a batch the server's may_approve (R281).
  const mayNot = cannotApprove || proposalApproveProblem(p)
  const shownParams = params.filter(([k, v]) => !heading.includes(v) && !(k === 'id' && p.operation.startsWith('connection.') && heading !== p.what))
  const paramsLine = paramsText(Object.fromEntries(shownParams), p.operation)
  const root = useRef<HTMLElement>(null)
  // On its own page the card's parts follow the page's h1 as h2s (round 1,
  // R1-76: an h3 straight after the h1 skips a level); in a list, h3s under the card's h2.
  const PartTitle = mode === 'page' ? 'h2' : 'h3'
  // Approving is the Send bar's on a page and in place; a batch's card chooses.
  const barSends = mode !== 'batch'
  useDenyFocus(root, barSends && open && draft.choice === 'deny')
  const bar = typeof footer === 'function' ? footer(open && barSends ? <DenyChoice choice={draft.choice} canApprove={approvable(p) && !cannotApprove} locked={locked} onChoice={(choice) => onDraft(chooseFor(p, draft, choice))} /> : null) : footer

  return (
    <>
      <article ref={root} className={cx(d.card, focused && d.cardFocused)} data-testid={testid} data-key={p.key} data-state={state} aria-label={`Proposal ${p.key}: ${p.what}`}>
        {/* On its own page these are the page's meta row (R2-57). */}
        {mode !== 'page' && (
          <div className={d.cardHead}>
            <ProposalFacts p={p} now={now} linkKey={linkKey} />
          </div>
        )}
        {/* On its own page the page's heading says it (critique C-12). */}
        {mode !== 'page' && (
          <h2 className={d.question} data-testid="proposal-what" title={p.what}>
            {heading}
          </h2>
        )}
        {/* First, why it is here: who asks, why it waits and what approving
            does; a viewer who may not approve it reads that instead. */}
        {open && !mayNot && <ApprovalWhy p={p} />}
        {open && mayNot && (
          <Alert tone="neutral" role="none" testid="proposal-cannot-approve">
            {whole(mayNot, p.proposed.by?.handle, newWorkspace(p)?.admin)}
          </Alert>
        )}
        <p className={s.sub}>
          Proposed by {actorShort(p.proposed.by)} {ago(p.proposed.at, now)}
          {/* What the heading names already is left out (round 3, R3-28). */}
          {paramsLine && ` · ${paramsLine}`}
        </p>

        {result}

        {p.stale && open && (
          <Alert tone="warning" role="alert" testid="proposal-stale" title="Stale.">
            <p>What it changes has moved since it was proposed, so approving it would apply nothing: its expected version is no longer the current one. Deny it, and ask the proposer for a fresh proposal.</p>
          </Alert>
        )}

        {p.proposer_gone && open && (
          <Alert tone="warning" role="alert" testid="proposal-proposer-gone" title="Its proposer is no longer active.">
            <p>{actorShort(p.proposed.by)} is disabled, no longer a member here, or has no live connection with the propose permission, so this cannot be approved. Deny it to clear it.</p>
          </Alert>
        )}

        {p.workspace_facts?.key_in_use && open && (
          <Alert tone="warning" role="alert" testid="proposal-key-used" title={<><WsKey>{newWorkspace(p)?.key}</WsKey> is already used.</>}>
            <p>{whole(workspaceStop(p), p.proposed.by?.handle)}</p>
          </Alert>
        )}

        {/* A config change that lowers the human-only floor (R444): each
            lowered rule in the floor check's words; approved alone. */}
        {(p.lowers?.length ?? 0) > 0 && (
          <Alert tone="warning" role="none" testid="proposal-lowers" title="This lowers the human-only floor.">
            <ul>
              {p.lowers!.map((l) => (
                <li key={l} data-testid="proposal-lowered">
                  {l}
                </li>
              ))}
            </ul>
            <p>It is approved on its own, on this page, never in a batch.</p>
          </Alert>
        )}

        <PartTitle className={s.partTitle}>Proposer’s reason</PartTitle>
        <p className={cx(s.note, s.reason)} data-testid="proposal-reason">
          {p.reason}
        </p>

        {/* Approved with no diff to show (read again after the approval): say
            what it became rather than leave the section out (round 1, R1-29). */}
        {lines.length === 0 && state === 'approved' && p.operation === 'config.change' && (
          <>
            <PartTitle className={s.partTitle}>Changed</PartTitle>
            <p className={d.muted} data-testid="proposal-applied">
              {appliedText(p)}
              {p.params?.ws && (
                <>
                  {' '}
                  <Link to={`/w/${p.params.ws}/admin/workflow`}>Open the workflow</Link>
                </>
              )}
            </p>
          </>
        )}
        {lines.length > 0 && (
          <>
            <PartTitle className={s.partTitle}>{state === 'approved' ? 'Changed' : 'Changes'}</PartTitle>
            {/* The workflow editor's review draws it as the map, with what it does to tickets (slice 2d, R64). */}
            {p.operation === 'config.change' && state === 'pending' && p.params?.ws && (
              <p className={d.muted}>
                <Link to={`/w/${p.params.ws}/admin/workflow?proposal=${p.key}`} data-testid="proposal-in-editor">
                  Review it in the workflow editor
                </Link>
              </p>
            )}
            {/* The kit's Diff: two columns on a desktop, one on a phone (templates.md);
                the server sends only changes, so what folds is a text's unchanged lines (BAT-176). */}
            <Diff
              changes={lines}
              label={state === 'approved' ? 'Changed' : 'Changes'}
              paths
              unit={['line', 'lines']}
              testId="proposal-diff"
            />
            {omittedDiff > 0 && <p className={d.muted}>And {plural(omittedDiff, 'more change')}: the page with the whole proposal lists every one.</p>}
          </>
        )}

        {scopes && (
          <>
            <PartTitle className={s.partTitle}>Permissions</PartTitle>
            <ul className={s.scopeList} data-testid="proposal-permissions">
              {scopes.map((sc) => (
                <li key={sc} data-scope={sc}>
                  {/* Each permission as the blend's .perm chip, a power in the accent's tint (.perm.strong). */}
                  <span className={cx(s.perm, POWER_WORDS[sc] && s.permStrong)}>{powerName(sc)}</span>
                  {was && !was.includes(sc) && <Badge tone="accent">new</Badge>}
                  {/* The helper gives way to a powerful permission's consequence,
                      so the sentence is said once, as /approve says it (round 3, R3-17). */}
                  {POWER_WORDS[sc] ? <span className={s.consequence}>{POWER_WORDS[sc](agent)}</span> : <span className={d.muted}>{SCOPE_WORDS[sc] ?? ''}</span>}
                </li>
              ))}
              {(was ?? []).filter((sc) => !scopes.includes(sc)).map((sc) => (
                <li key={sc} data-scope={sc} data-testid="proposal-permission-gone">
                  <span className={s.perm}>
                    <del>{powerName(sc)}</del>
                  </span>
                  <span className={d.muted}>taken away</span>
                </li>
              ))}
            </ul>
          </>
        )}

        {p.operation === 'workspace.create' && <WorkspaceProposal p={p} open={open} Title={PartTitle} />}
        {p.operation === 'template.edit' && <TemplateProposal ws={p.params?.ws} tkey={p.params?.key} body={p.body} Title={PartTitle} />}
        {p.operation === 'lint_allow.add' && <AllowProposal body={p.body} Title={PartTitle} />}
        {p.operation === 'item.update' && <ItemProposal tkey={p.params?.key} id={p.params?.id} body={p.body} open={open} Title={PartTitle} />}
        {p.operation === 'ticket.transition' && <MoveProposal tkey={p.params?.key} title={p.title} body={p.body} Title={PartTitle} />}
        {p.operation === 'doc.save' && <DocSaveProposal p={p} page={mode === 'page'} Title={PartTitle} />}
        {p.operation === 'arcs.move' && p.arcs && (
          <ArcsProposal arcs={p.arcs} skip={draft.skip} onSkip={(skip) => set({ skip })} open={open} locked={locked} Title={PartTitle} />
        )}
        {fields.length > 0 && p.operation !== 'workspace.create' && p.operation !== 'doc.save' && p.operation !== 'template.edit' && p.operation !== 'lint_allow.add' && p.operation !== 'item.update' && p.operation !== 'ticket.transition' && p.operation !== 'arcs.move' && (
          <>
            <PartTitle className={s.partTitle}>{p.operation === 'config.change' ? 'Sent with it' : 'What it sends'}</PartTitle>
            <dl className={s.factsDl} data-testid="proposal-fields">
              {fields.map((f) => (
                <div key={f.path}>
                  <dt title={FIELD_WORDS[f.path] ? f.path : undefined}>{FIELD_WORDS[f.path] ?? f.path}</dt>
                  <dd>{f.value}</dd>
                </div>
              ))}
            </dl>
          </>
        )}

        {/* A document's edit is read on its review, formatted: its text is never printed as data. */}
        {p.operation !== 'doc.save' && <Disclosure testid="proposal-json" summary="Technical details">
          {/* Already behind a closed disclosure, so no height cap of its own;
              a long line scrolls sideways, in a box the keyboard reaches (critique C-30). */}
          <pre className={s.json} tabIndex={0} role="region" aria-label="The proposal's body as JSON">
            {JSON.stringify(p.body, null, 2)}
          </pre>
          {bodyCut(p) && <p className={d.muted}>The card leaves out {plural(p.omitted?.body_bytes ?? 0, 'byte')} of it. Approve reads it whole first and sends it unchanged.</p>}
          <p className={d.muted}>
            {madeAgainst !== undefined && `Made against version ${madeAgainst}. `}Its SHA-256 begins <code>{p.body_hash.slice(0, 16)}</code>.
            {open ? ` Approving sends this body unchanged, with only the proposal's key${connectionOp && scopes?.some((sc) => POWER_WORDS[sc]) ? ', the powers it gives as confirmed' : ''} and an idempotency key added.` : ''}
          </p>
        </Disclosure>}

        {/* What the refused approval asks of its person, as the move dialog
            asks it; Approve again sends it (R246). */}
        {open && asks.length > 0 && (
          <Checkbox
            label={confirmWords(asks)}
            checked={asks.every((c) => draft.confirms?.includes(c))}
            disabled={locked}
            onChange={(e) => set({ confirms: e.target.checked ? asks : [], ...(e.target.checked ? { choice: 'approve' as const } : {}) })}
            data-testid="proposal-confirm"
          />
        )}

        {open && barSends && (
          <>
            {draft.choice === 'deny' && (
              <TextArea
                label="Why (the proposer is shown it)"
                className={s.denyBox}
                rows={2}
                maxLength={DENY_MAX}
                value={draft.reason}
                disabled={locked}
                onChange={(e) => set({ reason: e.target.value })}
                hint={`${[...draft.reason].length} of ${DENY_MAX} characters. Plain text.`}
                data-testid="deny-reason"
              />
            )}
          </>
        )}
        {open && mode === 'batch' && (
          <>
            <PartTitle className={s.partTitle} id={`${p.key}-choice`}>
              Your answer
            </PartTitle>
            <div className={d.modes} role="group" aria-labelledby={`${p.key}-choice`}>
              <Button aria-pressed={draft.choice === 'approve'} disabled={locked || !approvable(p) || !!proposalApproveProblem(p)} onClick={() => set({ choice: draft.choice === 'approve' ? '' : 'approve' })} data-testid="choose-approve">
                Approve
              </Button>
              <Button data-tone="danger" aria-pressed={draft.choice === 'deny'} disabled={locked} onClick={() => onDraft(chooseFor(p, draft, draft.choice === 'deny' ? '' : 'deny'))} data-testid="choose-deny">
                Deny
              </Button>
            </div>
            {draft.choice === 'deny' && (
              <TextArea
                label="Why (the proposer is shown it)"
                className={s.denyBox}
                rows={2}
                maxLength={DENY_MAX}
                value={draft.reason}
                disabled={locked}
                onChange={(e) => set({ reason: e.target.value })}
                hint={`${[...draft.reason].length} of ${DENY_MAX} characters. Plain text.`}
                data-testid="deny-reason"
              />
            )}
          </>
        )}
        {bar}
      </article>
    </>
  )
}

/** "Applied as config version 3.": the version it was made against, plus one, as the server applies it. */
function appliedText(p: Pick<ProposalView, 'body'>): string {
  const made = Number((p.body as { expected_version?: unknown } | null)?.expected_version)
  return Number.isInteger(made) ? `Applied as config version ${made + 1}.` : 'Applied to the config.'
}
