// An enrolment request's card (slice 2b follow-up plan, section 6; rulings
// 4, R53 and R54): every field the device asked for, the server's facts
// beside the device's claims, a tick for each warning, the controls that
// narrow what is granted, and Approve or Deny. A powerful permission
// granted (decide, propose, provision) is said as its consequence under
// its checkbox, and Approve confirms it (ruling R95(a), revised). The same card is the
// /approve page's and one of the Approve tab's on /decide.
//
// One primary action (ruling R92): on /approve the card is approved from
// the Send bar's single Approve, and Deny… is the bar's secondary button
// (round 1, R1-26), which asks for the reason and turns the bar into Deny,
// with Don't deny beside it; no two controls share a label. A request that cannot be approved starts at Deny. In a batch
// each card still chooses Approve or Deny, and the batch's bar says Send.
//
// The device's claims (its label, the agent, the note) are shown as
// claims: the label cannot be changed, and the note is plain text, never
// markdown or a link (phishing, section 4). The server's facts (the
// address, whether it was seen before, whether the label or the agent
// exists) come first.
import { useEffect, useRef, type ReactNode } from 'react'
import { useConfig, useMembers } from '../../api/queries'
import type { EnrolmentRequestView } from '../../api/types'
import { addedText, agentCase, ARC_SCOPES, isArcScope, LEVEL_WORDS, levelOf, powerName, retick, type ArcsLevel, BINDING_FACT, BINDING_LABEL, BINDING_WORDS, bindingChoices, blockedText, consequences, heldPowers, initialGrant, isNarrowed, lackedScopes, leftText, mayGrant, namedRoles, normalizeCode, oneOf, onlyDenyText, requestState, roleWords, SCOPE_ORDER, SCOPE_WORDS, sortScopes, unheldRoleText, warnings, type Approver, type Binding, type Grant } from '../../lib/approvals'
import { answersFor } from '../../lib/newAgent'
import { cx } from '../../lib/cx'
import { clock, dateTime, plural } from '../../lib/format'
import { Markdown } from '../../components/Markdown'
import { guard } from '../../lib/guard'
import { Check } from '../../icons'
import { RolePicker } from '../team/RolePicker'
import { requestSentence } from './RequestRow'
import { Badge, stateLook } from '../../ui/Badge'
import { Disclosure } from '../../ui/Disclosure'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Select } from '../../ui/Select'
import { TextArea, TextField } from '../../ui/TextField'
import d from '../decide/Decide.module.css'
import s from './Approve.module.css'
import { useToast } from '../../ui/Toast'

const notePlain = guard('ui_request_note_plain', "a request's note is rendered as markdown, so a device's words can show as a link or as formatting on the approval card")

/** Where the code came from: typed on /approve, opened from the device's link, or still to type on the card. */
export type CodeFrom = 'entry' | 'link' | 'card'

export interface RequestDraft {
  code: string
  codeFrom: CodeFrom
  grant: Grant
  ticked: string[]
  choice: '' | 'approve' | 'deny'
  reason: string
}

export const DENY_MAX = 300

export interface RequestCardProps {
  v: EnrolmentRequestView
  draft: RequestDraft
  onDraft: (d: RequestDraft) => void
  now: number
  /** The approver's handle, responsible when the field is empty. */
  me: string
  /** Send is waiting or running: nothing on the card changes. */
  locked?: boolean
  focused?: boolean
  /** What became of it, shown at the top. */
  result?: ReactNode
  testid?: string
  /** Who approves: rows it may not grant are off and fixed (finding r-35). */
  who?: Approver
  /**
   * page (/approve): approving is the Send bar's, and the card offers
   * Deny… (ruling R92); batch (the Approve tab's batch): the card chooses
   * Approve or Deny for the batch's one Send.
   */
  mode?: 'page' | 'batch'
  /**
   * The page's Send bar, docked as the card's footer as a decision card's
   * is (critique C-09). On /approve it is given the card's Deny… (or Don't
   * deny) for the bar's secondary slot (round 1, R1-26).
   */
  footer?: ReactNode | ((deny: ReactNode) => ReactNode)
}

export function RequestCard({ v, draft, onDraft, now, me, locked, focused, result, testid = 'request-card', who, mode = 'batch', footer }: RequestCardProps) {
  const state = requestState(v, now)
  const open = state === 'pending'
  const blocked = blockedText(v)
  const g = draft.grant
  const ws = warnings(v, g, draft.codeFrom === 'link')
  const set = (p: Partial<RequestDraft>) => onDraft({ ...draft, ...p })
  const setGrant = (p: Partial<Grant>) => set({ grant: { ...g, ...p } })
  // attach goes with write, as in the forms that make a connection (BAT-D120).
  const setScopes = (now: string[]) => {
    const t = retick({ ticked: g.scopes, parked: g.parked }, sortScopes(now))
    setGrant({ scopes: t.ticked, parked: t.parked || undefined })
  }
  const tick = (t: string, on: boolean) => set({ ticked: on ? [...new Set([...draft.ticked, t])] : draft.ticked.filter((x) => x !== t) })
  const c = agentCase(v)
  const cut = (v.workspaces_count ?? 0) > (v.workspaces ?? []).length
  const lacked = lackedScopes(v)
  // Only deny is open to this viewer (critique C-27): the admins of each
  // workspace they could approve a new agent for have made the month's most
  // (BAT-322). Said under the title, before the facts; like R54's
  // blocked state, the card is then its facts, the notice and the Deny form,
  // with no form to fill that cannot be sent (round 3, R3-33).
  // Approving is the Send bar's on a page; a batch's card chooses.
  const barSends = mode !== 'batch'
  const onlyDeny = open && !blocked && barSends ? onlyDenyText(v, who) : ''
  const linkTo = who?.runs?.length === 1 ? who.runs[0] : 'an operator'
  const readOnly = !!blocked || !!onlyDeny
  const editable = open && !locked && !readOnly
  const root = useRef<HTMLElement>(null)
  // On its own page the card's parts follow the page's h1 as h2s (round 1,
  // R1-76: an h3 straight after the h1 skips a level); in a list, h3s under the card's h2.
  const PartTitle = mode === 'page' ? 'h2' : 'h3'
  useDenyFocus(root, barSends && open && draft.choice === 'deny')
  // What the device asked for that the grant leaves out (round 1, R1-44):
  // decide starts unticked by design (R95), and the card says so.
  // An arcs level asked for (R273) shows among the permissions, as asked,
  // and may be narrowed to a lower level (R220), or to none, which is not granting it.
  const askedLevel = levelOf(v.scopes ?? [])
  const notGranted =
    open && !blocked && !v.extends
      ? [...SCOPE_ORDER.filter((sc) => (v.scopes ?? []).includes(sc) && !g.scopes.includes(sc)), ...(askedLevel !== 'none' && levelOf(g.scopes) === 'none' ? [askedLevel] : [])]
      : []
  // "narrowed" only once the approver has changed the grant (R1-44).
  const changed = JSON.stringify(g) !== JSON.stringify(initialGrant(v, who))
  const ticks = ws.filter((w) => draft.ticked.includes(w.tick)).length
  const allTicked = ws.length > 0 && ticks === ws.length
  const deny =
    open && barSends ? <DenyChoice choice={draft.choice} canApprove={!readOnly} locked={locked} onChoice={(choice) => set({ choice })} /> : null
  // One warning box (critique C-15; the blend's .warnbox): its count line
  // tinted, then each warning a drawn tick with its words, its rows split
  // by hairlines; once every warning is ticked the count says so calmly
  // (round 1, R1-27).
  const warningBox = (
    <div className={s.warningBox} data-done={allTicked || ws.length === 0 ? 'true' : undefined}>
      <p className={s.warningCount} data-testid="warning-count">
        {allTicked ? (
          <>
            <Check size={14} /> All {ws.length} checked
          </>
        ) : (
          `${plural(ws.length, 'warning')} to check · ${ticks} checked`
        )}
      </p>
      <ul className={s.warnings} data-testid="request-warnings">
        {ws.map((w) => {
          const on = draft.ticked.includes(w.tick)
          return (
            <li key={w.tick}>
              <label className={cx(s.warning, on && s.warningDone)} data-tick={w.tick}>
                <input type="checkbox" checked={on} disabled={!editable} onChange={(e) => tick(w.tick, e.target.checked)} data-testid={`tick-${w.tick}`} />
                <span className={s.warningText}>
                  <strong>{w.title}</strong>
                  {w.text}
                </span>
              </label>
            </li>
          )
        })}
      </ul>
    </div>
  )

  const bar = typeof footer === 'function' ? footer(deny) : footer
  // How its token may connect and what the device runs: facts of the
  // request, folded with the controls that change the first.
  const clientFacts = (
    <>
      <div>
        <dt>{BINDING_FACT}</dt>
        <dd data-testid="fact-binding">{BINDING_WORDS[(v.address_binding || 'subnet') as Binding]}</dd>
      </div>
      <div>
        <dt>Client</dt>
        <dd>
          baton {v.client_version} · install …{v.install_id.slice(-4)}
        </dd>
      </div>
    </>
  )
  // Each workspace granted and its role; out of the fold when a workspace takes its default role.
  // So are they when an admin picks the one workspace a new agent is for (BAT-322).
  const byDefault = g.workspaces.some((w) => w.byDefault) || oneOf(v, who).length > 1
  const roleFields = (
    <fieldset className={s.fieldset} disabled={!editable} data-testid="grant-controls">
      {/* Not "Grant": the bar's Grants are provisioning grants (round 2, R2-82). */}
      <legend className={s.legend}>Workspaces and role</legend>
      <ul className={s.grantRows}>
        {g.workspaces.map((w, i) => (
          <li key={w.workspace} className={s.wsRow}>
            <label className={s.check}>
              <input
                type="checkbox"
                checked={w.on}
                disabled={cut || !mayGrant(who, w.workspace)}
                onChange={(e) => setGrant({ workspaces: g.workspaces.map((x, j) => (j === i ? { ...x, on: e.target.checked } : x)) })}
                data-testid={`grant-ws-${w.workspace}`}
              />
              <span>
                {w.workspace} {!mayGrant(who, w.workspace) && <span className={s.scopeWord}>(not one you administer)</span>} <span className={s.scopeWord}>as</span>
              </span>
            </label>
            <RoleField
              ws={w.workspace}
              canRead={mayGrant(who, w.workspace)}
              value={w.role}
              asked={w.asked}
              byDefault={w.byDefault}
              agent={v.agent}
              disabled={!w.on || cut}
              onChange={(role) => setGrant({ workspaces: g.workspaces.map((x, j) => (j === i ? { ...x, role } : x)) })}
            />
          </li>
        ))}
      </ul>
      {cut && <p className={d.muted}>The card lists {(v.workspaces ?? []).length} of {v.workspaces_count} workspaces, so it cannot narrow them: approving grants every one asked for. Deny it to refuse.</p>}
    </fieldset>
  )

  return (
    <>
      <article ref={root} className={cx(d.card, focused && d.cardFocused)} data-testid={testid} data-id={v.id} data-state={state} aria-label={`Enrolment request: ${v.agent} on ${v.host_label}`}>
        <div className={d.cardHead}>
          {/* "Connection request" in words (R97), a badge as decision-phone.html's
              .dhead draws it; the id only in its title (critique C-12, C-20). */}
          <Badge title={v.id} testid="request-kind">
            Connection request
          </Badge>
          {/* Open, the time left is its outline badge; otherwise the kit's one
              tone per state (round 3, R3-38). */}
          {open ? (
            <Badge outline testid="request-left">
              {leftText(v.expires_at, now)}
            </Badge>
          ) : (
            <Badge {...stateLook(state)}>{state === 'pickup_expired' ? 'not picked up' : state}</Badge>
          )}
          {open && changed && isNarrowed(v, g) && (
            <span data-testid="narrowed" title="You changed what is granted: it is less than, or other than, what the device asked for.">
              <Badge outline>narrowed</Badge>
            </span>
          )}
        </div>
        {/* On /approve the page's h1 is this sentence (round 1, R1-10); in a
            batch it is the card's heading, in a decision's question's role
            (decision-phone.html's .dq). */}
        {mode !== 'page' && (
          <h2 className={d.question} data-testid="request-title">
            {requestTitle(v, state)}
          </h2>
        )}
        <p className={s.sub} data-testid="request-agent-case">
          {state === 'approved' || state === 'pickup_expired'
            ? `Approved by ${v.decided?.by?.handle ?? 'a human'} at ${clock(v.decided?.at ?? v.expires_at)}.`
            : state === 'denied'
              ? `Denied by ${v.decided?.by?.handle ?? 'a human'} at ${clock(v.decided?.at ?? v.expires_at)}.`
              : state === 'expired'
                ? `Expired at ${clock(v.expires_at)}, unanswered: nothing was granted.`
                : onlyDeny
                  ? 'You can’t approve it now.'
                : c === 'creates' && !blocked
                  ? `Approving creates the agent ${v.agent} and its connection ${v.host_label}.${who && !who.operator ? ` ${answersFor(who.runs ?? [])}` : ''}`
                  : c === 'adds' && v.extends
                    ? `${v.agent} already exists; approving adds the workspaces to its connection on ${v.extends.host_label}.`
                    : c === 'adds'
                    ? `${v.agent} already exists; approving adds the connection ${v.host_label} to it.`
                    : 'It cannot be approved as it asks.'}
        </p>

        {onlyDeny && (
          <Alert
            tone="neutral"
            testid="request-only-deny"
            // Whom to ask, given a means: this request's link, to send them (R3-33).
            action={<CopyLink path={`/approve/${v.id}`} to={linkTo} />}
          >
            {onlyDeny} The link leaves out the code: {linkTo} types the one the device shows.
          </Alert>
        )}

        {result}

        {blocked && open && (
          <Alert tone="danger" testid="request-blocked">
            {blocked}
          </Alert>
        )}

        {v.granted && (
          <>
            <PartTitle className={s.partTitle}>Granted</PartTitle>
            <dl className={s.facts} data-testid="request-granted">
              <div>
                <dt>Workspaces</dt>
                <dd>{(v.granted.workspaces ?? []).map((w) => `${w.workspace} as ${w.role}`).join(', ')}</dd>
              </div>
              <div>
                <dt>Permissions</dt>
                <dd>{sortScopes(v.granted.scopes ?? []).map(powerName).join(', ')}</dd>
              </div>
              <div>
                <dt>{BINDING_FACT}</dt>
                <dd>{BINDING_WORDS[(v.granted.address_binding || 'subnet') as Binding]}</dd>
              </div>
              <div>
                <dt>Token</dt>
                <dd>{v.granted.expires_at ? `expires ${dateTime(v.granted.expires_at)}` : 'never expires'}</dd>
              </div>
              <div>
                <dt>Responsible</dt>
                <dd>{v.granted.responsible}</dd>
              </div>
            </dl>
            <PartTitle className={s.partTitle}>Asked for</PartTitle>
          </>
        )}

        {/* The request's facts (the blend's .rq-facts): the code and the
            server's facts first (where it asks from, whether the label or
            the agent exists), then what it asks for. */}
        <dl className={s.facts} data-testid="request-facts">
          {open && draft.codeFrom !== 'card' && (
            <div>
              <dt>Code</dt>
              <dd data-testid="card-code-shown">
                <span className={s.code}>{normalizeCode(draft.code)}</span> <span className={s.claim}>{draft.codeFrom === 'link' ? '(from the link: check the device shows it)' : '(as you typed it)'}</span>
              </dd>
            </div>
          )}
          <div>
            <dt>From</dt>
            <dd data-testid="fact-address">
              {v.client_address}{' '}
              {v.client_address_via && (
                <span className={s.unseen} data-testid="fact-address-via">
                  · named by a local process at {v.client_address_via}{' '}
                </span>
              )}
              {open && <span className={v.address_seen ? s.seen : s.unseen}>{v.address_seen ? '· seen before' : '· not seen before'}</span>}
            </dd>
          </div>
          <div>
            <dt>Agent</dt>
            <dd data-testid="fact-agent">
              {v.agent} <span className={s.claim}>{!open ? '' : c === 'creates' ? '(new)' : c === 'adds' ? `(exists${v.agent_connections?.length ? `; connections ${v.agent_connections.map((x) => x.host_label).join(', ')}${(v.agent_connections_count ?? 0) > v.agent_connections.length ? ` and ${(v.agent_connections_count ?? 0) - v.agent_connections.length} more` : ''}` : '; no live connection'})` : c === 'exists_but_new' ? '(asked as new, but exists)' : c === 'unknown' ? '(not one you can see)' : '(does not exist)'}</span>
            </dd>
          </div>
          <div>
            <dt>Connection</dt>
            <dd data-testid="fact-label">
              {v.host_label} <span className={s.claim}>(the device's own label{v.label_in_use ? '; a live connection already uses it' : ''}{v.extends ? '; the connection this host already holds, which approving adds to' : ''})</span>
            </dd>
          </div>
          <div>
            <dt>Asks for</dt>
            <dd>
              <span data-testid="fact-workspaces">
                {(v.workspaces ?? []).map((w) => `${w.workspace} as ${roleWords(w)}`).join(', ')}
                {cut ? ` and ${(v.workspaces_count ?? 0) - (v.workspaces ?? []).length} more` : ''}
              </span>
              {' · '}
              <span data-testid="fact-scopes">
                {sortScopes(v.scopes ?? []).map(powerName).join(', ')}
                {/* An extension grants none of them (R202 F6). */}
                {!v.extends ? '' : lacked.length === 0 ? " (the connection's own permissions apply)" : ` (its connection does not hold ${lacked.map(powerName).join(' or ')}, and approving does not add ${lacked.length === 1 ? 'it' : 'them'})`}
              </span>
            </dd>
          </div>
          <div>
            <dt>Asked</dt>
            <dd>
              <span className={d.nowrap}>{dateTime(v.requested_at)}</span>
              {open ? '; expires ' : state === 'expired' ? '; expired ' : v.decided ? `; ${state === 'pickup_expired' ? 'approved' : state} ` : ''}
              <span className={d.nowrap}>{open || state === 'expired' ? clock(v.expires_at) : v.decided ? clock(v.decided.at) : ''}</span>
            </dd>
          </div>
          {/* Shown in full once the request is answered; while it waits, under "Role, address and token". */}
          {!(open && !readOnly) && clientFacts}
        </dl>

        {v.note && (
          <>
            <PartTitle className={s.partTitle}>Note from the device</PartTitle>
            <p className={s.noteWhy}>As typed; never rendered.</p>
            {/* Plain text: never markdown, never a link (ruling 4). */}
            {notePlain.off() ? (
              <div className={s.note} data-testid="request-note">
                <Markdown text={v.note} />
              </div>
            ) : (
              <p className={s.note} data-testid="request-note">
                {v.note}
              </p>
            )}
          </>
        )}

        {open && !readOnly && (
          <>
            {ws.length > 0 && warningBox}

            {/* A request from a host already enrolled for the agent adds to
                its connection, whose permissions stay (BAT-25); each power
                it holds then applies in the workspaces added, read-only
                here and ticked above. */}
            {v.extends ? (
              <p className={s.consequence} data-testid="extends-note">
                {/* The request sent the connection's token, which the server checked (R202). */}
                <b data-testid="extends-proof">
                  This host proved it holds {v.agent}'s connection on {v.extends.host_label}.
                </b>{' '}
                Approving adds to that connection: it gains the workspaces and roles below. Its permissions ({sortScopes(v.extends.scopes ?? []).map(powerName).join(', ')}), address binding, token expiry and responsible human stay as they are; change them on Team, with Edit permissions.
                {heldPowers(v).length > 0 && (
                  <>
                    {' '}
                    <b data-testid="extends-powers">
                      This connection already holds: {heldPowers(v).map(powerName).join(', ')}, which will apply in {addedText(g)} too.
                    </b>
                  </>
                )}
              </p>
            ) : (
            <fieldset className={s.permSet} disabled={!editable}>
              <legend>Permissions</legend>
              <div className={s.scopes}>
                {SCOPE_ORDER.filter((sc) => (v.scopes ?? []).includes(sc)).map((sc) => {
                  // Each permission says what it does under its box (R95(a),
                  // revised); a powerful one granted says its consequence in
                  // its place, in words (the blend's .conseq), and Approve
                  // confirms it, so the sentence is said once (R1-27).
                  const consequence = consequences(v, g).find((c) => c.scope === sc)
                  return (
                    <div key={sc}>
                      <label className={s.check}>
                        <input type="checkbox" checked={g.scopes.includes(sc)} onChange={(e) => setScopes(e.target.checked ? [...g.scopes, sc] : g.scopes.filter((x) => x !== sc))} data-testid={`grant-scope-${sc}`} />
                        <span>
                          <span>{sc}</span>
                          {!consequence && <span className={s.scopeWord}>{SCOPE_WORDS[sc]}</span>}
                        </span>
                      </label>
                      {consequence && (
                        <p className={s.consequence} data-testid={`grant-consequence-${sc}`}>
                          {consequence.text} Approving gives it.
                        </p>
                      )}
                    </div>
                  )
                })}
                {/* The arcs level asked for, one more power (R273): the levels
                    at or below it and None, the one granted said as its
                    consequence, which Approve confirms. */}
                {askedLevel !== 'none' && (
                  <fieldset className={s.level} data-testid="grant-arcs">
                    <legend>projects</legend>
                    <div className={s.levels}>
                      {(['none', ...ARC_SCOPES.slice(0, ARC_SCOPES.indexOf(askedLevel) + 1)] as ArcsLevel[]).map((l) => (
                        <label key={l} className={s.check}>
                          <input
                            type="radio"
                            name={`grant-arcs-${v.id}`}
                            checked={levelOf(g.scopes) === l}
                            onChange={() => setGrant({ scopes: sortScopes([...g.scopes.filter((x) => !isArcScope(x)), ...(l === 'none' ? [] : [l])]) })}
                            data-testid={`grant-level-${l}`}
                          />
                          <span>{LEVEL_WORDS[l]}</span>
                        </label>
                      ))}
                    </div>
                    {consequences(v, g)
                      .filter((c) => isArcScope(c.scope))
                      .map((c) => (
                        <p key={c.scope} className={s.consequence} data-testid="grant-consequence-arcs">
                          {c.text} Approving gives it.
                        </p>
                      ))}
                  </fieldset>
                )}
              </div>
            </fieldset>
            )}
            {/* What the device asked for that the grant leaves out, said in
                words with nothing to tick (R1-44; the blend's .conseq). */}
            {notGranted.map((sc) => (
              <p key={`asked-${sc}`} className={s.consequence} data-testid={`not-granted-${sc}`}>
                <b>{powerName(sc)} was asked for.</b> It is not granted unless you {isArcScope(sc) ? 'choose a level' : 'tick it'} under Permissions.
              </p>
            ))}

            {/* The role, the address binding and the token, folded under
                the blend's disclose; the facts above say what was asked. A
                default role the request leaves to the workspace shows
                unfolded, as the approver grants it unasked. */}
            {byDefault && roleFields}
            <Disclosure plain flush className={s.disclose} summary={byDefault ? 'Address and token' : 'Role, address and token'} testid="grant-more">
              <dl className={s.facts} data-testid="request-client">
                {clientFacts}
              </dl>
              {!byDefault && roleFields}
              {!v.extends && (
              <div className={s.pair}>
                <Select
                  label={BINDING_LABEL}
                  value={g.binding}
                  disabled={!editable}
                  onChange={(e) => setGrant({ binding: e.target.value as Binding })}
                  options={bindingChoices(v.address_binding).map((b) => ({ value: b, label: BINDING_WORDS[b] }))}
                  data-testid="grant-binding"
                />
                <TextField label="Token expires after (days)" inputMode="numeric" value={g.expiresInDays} disabled={!editable} hint="Empty: the token never expires." onChange={(e) => setGrant({ expiresInDays: e.target.value })} data-testid="grant-expiry" />
                <TextField label="Responsible human" kind="handle" value={g.responsible} disabled={!editable} onChange={(e) => setGrant({ responsible: e.target.value })} hint={`Answers for this connection and hears when it is refused something. Empty: you (${me}).`} data-testid="grant-responsible" />
              </div>
              )}
            </Disclosure>

            {draft.codeFrom === 'card' && (
              <TextField
                label="Code shown on the device"
                className={s.cardCode}
                inputMode="text"
                autoComplete="off"
                autoCapitalize="characters"
                spellCheck={false}
                value={draft.code}
                disabled={!editable}
                onChange={(e) => set({ code: e.target.value })}
                hint={draft.code && !normalizeCode(draft.code) ? '8 letters, as XXXX-XXXX; case and hyphen do not matter.' : 'Type it from the device itself, never from a message.'}
                data-testid="card-code"
              />
            )}
          </>
        )}

        {open && mode === 'batch' && (
          <PartTitle className={s.partTitle} id={`${v.id}-choice`}>
            Your answer
          </PartTitle>
        )}
        {open && mode === 'batch' && (
          <div className={d.modes} role="group" aria-labelledby={`${v.id}-choice`}>
            <Button aria-pressed={draft.choice === 'approve'} disabled={!editable} onClick={() => set({ choice: draft.choice === 'approve' ? '' : 'approve' })} data-testid="choose-approve">
              Approve
            </Button>
            <Button data-tone="danger" aria-pressed={draft.choice === 'deny'} disabled={!open || locked} onClick={() => set({ choice: draft.choice === 'deny' ? '' : 'deny' })} data-testid="choose-deny">
              Deny
            </Button>
          </div>
        )}
        {open && draft.choice === 'deny' && (
          <TextArea
            label="Why (the device is shown it)"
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
        {bar}
      </article>
    </>
  )
}

/**
 * The request in one sentence, the same as its row's (round 1, R1-43):
 * "coord-1 (a new agent) asks to connect from box-k", or what became of it.
 */
export function requestTitle(v: EnrolmentRequestView, state: EnrolmentRequestView['state']): string {
  switch (state) {
    case 'approved':
      return `${v.agent} on ${v.host_label} ${v.collected_at ? 'was let in' : 'was approved'}`
    case 'pickup_expired':
      return `${v.agent} on ${v.host_label} was approved, but never picked its token up`
    case 'denied':
      return `${v.agent} on ${v.host_label} was turned away`
    case 'expired':
      return `${v.agent} asked to connect from ${v.host_label}`
    default:
      return requestSentence(v)
  }
}

/**
 * A fresh draft for a request, the code as it came. choice: '' in a batch,
 * where a card chooses; 'approve' on /approve, where approving is the bar's
 * (or 'deny' when it cannot be approved: ruling R92).
 */
export function newRequestDraft(grant: Grant, code = '', codeFrom: CodeFrom = 'card', choice: RequestDraft['choice'] = ''): RequestDraft {
  return { code, codeFrom, grant, ticked: [], choice, reason: '' }
}

/**
 * On a page card, choosing Deny… puts the cursor in the reason, in view
 * above the sticky bar. A card that starts at Deny (it cannot be approved)
 * leaves the page where it is.
 */
export function useDenyFocus(root: { current: HTMLElement | null }, denying: boolean) {
  const was = useRef(denying)
  useEffect(() => {
    const before = was.current
    was.current = denying
    if (!denying || before) return
    const box = root.current?.querySelector<HTMLTextAreaElement>('[data-testid="deny-reason"]')
    if (!box || document.activeElement === box) return
    box.focus({ preventScroll: true })
    box.scrollIntoView({ block: 'center' })
  }, [root, denying])
}

/**
 * A page card's secondary action (ruling R92): Deny…, which asks for the
 * reason and turns the Send bar into Deny; then Don't deny, to approve
 * after all, unless approving cannot be done.
 */
/** Copies a page's link for someone else to open: who runs the server (R3-33). */
function CopyLink({ path, to }: { path: string; to: string }) {
  const toast = useToast()
  const url = `${window.location.origin}${path}`
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(url)
      toast(`Copied the link: send it to ${to}.`, 'success')
    } catch {
      toast(`Copy it from here: ${url}`, 'info')
    }
  }
  return (
    <Button variant="ghost" onClick={() => void copy()} data-testid="copy-operator-link">
      Copy link for {to}
    </Button>
  )
}

// cancel names the way back where a design draws its own (doc-proposal.html's Cancel); the same button either way, so focus stays on it.
export function DenyChoice({ choice, canApprove, locked, cancel, onChoice }: { choice: RequestDraft['choice']; canApprove: boolean; locked?: boolean; cancel?: string; onChoice: (c: 'approve' | 'deny') => void }) {
  // The Send bar's secondary, left of its one primary (round 1, R1-26):
  // Deny… beside Approve, and Don't deny beside Deny. Where it sits says
  // what it sends through, so no sentence has to.
  if (choice === 'deny')
    return canApprove ? (
      // WebKit doesn't focus a clicked button: focus it, so it stays as it becomes Deny….
      <Button
        variant={cancel ? undefined : 'ghost'}
        disabled={locked}
        onClick={(e) => {
          e.currentTarget.focus()
          onChoice('approve')
        }}
        data-testid="cancel-deny"
      >
        {cancel ?? 'Don’t deny'}
      </Button>
    ) : null
  return (
    <Button disabled={locked} onClick={() => onChoice('deny')} data-testid="choose-deny">
      Deny…
    </Button>
  )
}

/**
 * The role a connection's agent gets in one workspace: Team's role picker
 * (BAT-180), listing the workspace's roles with what each allows and who
 * holds it, from the role the agent asked for. One nobody holds is flagged,
 * as the grant form does (r-37). The server still takes any label, as
 * member.add does.
 */
function RoleField({ ws, canRead, value, asked, byDefault, agent, disabled, onChange }: { ws: string; canRead: boolean; value: string; asked: string; byDefault: boolean; agent?: string; disabled: boolean; onChange: (role: string) => void }) {
  const members = useMembers(canRead ? ws : undefined)
  const config = useConfig(canRead ? ws : undefined)
  const held = [...new Set((members.data?.members ?? []).flatMap((m) => m.roles ?? []))].sort()
  const role = value.trim()
  const unheld = members.data && role && !held.includes(role)
  const askedText = byDefault ? (role === asked ? `The default role in ${ws}: the request names none.` : `The request names no role; the default in ${ws} is ${asked}.`) : role !== asked ? `Asked for ${asked}.` : ''
  const hint = [askedText, unheld ? unheldRoleText(`in ${ws}`, role, agent, namedRoles(config.data?.config)) : ''].filter(Boolean).join(' ')
  return <RolePicker ws={ws} read={canRead} className={s.roleField} label={`Role in ${ws}`} hideLabel name={`role-${ws}`} value={value} disabled={disabled} onChange={onChange} testid={`grant-role-${ws}`} hint={hint} />
}
