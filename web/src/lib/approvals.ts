// Approving what agents ask for (slice 2b follow-up plan, sections 4 and 6;
// rulings 1 to 7, R53 and R54): an enrolment request typed in by its user
// code on /approve, a proposal of an admin operation, and the Approve tab
// on /decide that lists both. Each rule the page follows is a pure function
// here, so that a unit test pins it and a guard shows the test fails
// without it.
//
// The floor holds on the server: these functions only decide what the page
// shows and sends. A request is approved only with the code the device
// shows, typed (or, opened from a link, confirmed with a tick), and with a
// tick for every warning the card shows; a powerful permission granted
// (decide, propose, provision) is said as its consequence and confirmed by
// the card's one Approve (ruling R95(a), revised). The approval only
// narrows what was asked. A proposal is approved by sending its operation with the body
// exactly as stored; adding a connection or changing its permissions also
// confirms each power it adds (R95(a)).
import { ask } from './newAgent'
import { workspaceOthers, workspaceStop } from './newWorkspace'
import type { Config, EnrolmentApproveBody, EnrolmentRequestRow, EnrolmentRequestView, EnrolmentWorkspace, GrantCreateBody, GrantUse, GrantView, MemberView, ProposalRow, ProposalView } from '../api/types'
import { dayClock, fieldLabel } from './format'
import { guard } from './guard'
import { projectWords } from './problem'
import { rolesInUse } from './roles'

const decideUnticked = guard('ui_decide_unticked', 'an approval grants decide because the request asked for it, without the approver choosing it')
const ticksFromGrant = guard('ui_approve_ticks', 'the approval card asks for the request\'s warnings rather than those of what the approver grants (a binding or decide narrowed away still asks for a tick, one granted is not asked for)')
const codeTyped = guard('ui_user_code_typed', 'an approval is sent without the code the device shows, or a prefilled code without its tick')
const cutWorkspaces = guard('ui_request_cut_workspaces', 'an approval of a request whose card lists only some of its workspaces sends the listed ones, silently narrowing away the rest')
const bodyVerbatim = guard('ui_proposal_body_verbatim', 'approving a proposal sends a body other than the one stored (here, with a fresher expected_version), so the server applies something no one proposed or refuses it')
const settingAlone = guard('ui_setting_alone', 'a setting switch sends a config other than the one read with that one setting changed')
const approverAuthority = guard('ui_approver_authority', 'the request card lets a non-operator choose to create an agent, or grant a workspace it does not administer, and only the server refuses it, after the 10-second undo')
const proposalApprover = guard('ui_proposal_approver', 'the proposal page offers Approve whatever the proposal\'s may_approve says, so a viewer the approval refuses (an operator outside the workspace, on an arcs level) learns it only from the server, after the 10-second undo')
const powerConfirmed = guard('ui_approve_power_confirm', 'approving grants decide, propose or provision without sending its confirmation, so the server refuses the approval with confirmation_required after the 10-second undo')
const connectionConfirmSent = guard('ui_connection_confirm_sent', 'adding a connection, changing its permissions, or approving a proposal of either sends no confirm, so the server refuses each power it adds with confirmation_required')
const redactedSaid = guard('ui_proposal_redacted', 'a request whose text was redacted while it waited is offered for approval like any other, and only the refusal says that it can only be denied')
const overRedacted = guard('ui_approve_over_redacted', 'an approval refused because of a redaction is refused each time it is sent again')
const cascadeTicked = guard('ui_revoke_cascade', 'revoking a grant leaves what it made in place unless the admin ticks "also revoke what it made"')

// ---------------------------------------------------------------------------
// User codes

/** RFC 8628's 20 consonants, the user code's alphabet (follow-up plan, ruling 3). */
export const CODE_ALPHABET = 'BCDFGHJKLMNPQRSTVWXZ'

/**
 * A user code as typed, normalised: letters only, upper case, "WDJB-MJHT".
 * Case, spaces and hyphens are ignored; "" unless it is 8 letters of the
 * alphabet.
 */
export function normalizeCode(typed: string): string {
  const letters = typed.toUpperCase().replace(/[\s-]/g, '')
  if (letters.length !== 8 || [...letters].some((c) => !CODE_ALPHABET.includes(c))) return ''
  return `${letters.slice(0, 4)}-${letters.slice(4)}`
}

/** What is wrong with a code as typed, for the field; "" when it is a code. */
export function codeProblem(typed: string): string {
  const letters = typed.toUpperCase().replace(/[\s-]/g, '')
  if (!letters) return 'Type the code the device shows.'
  const bad = [...letters].filter((c) => !CODE_ALPHABET.includes(c))
  if (bad.length) return `A code has only the letters ${CODE_ALPHABET.split('').join(' ')}: ${[...new Set(bad)].join(' ')} ${bad.length === 1 ? 'is' : 'are'} not among them.`
  if (letters.length !== 8) return `A code has 8 letters; this has ${letters.length}.`
  return ''
}

// ---------------------------------------------------------------------------
// Enrolment requests

export const SCOPE_ORDER = ['read', 'write', 'attach', 'decide', 'propose', 'provision'] as const
export type Scope = (typeof SCOPE_ORDER)[number]

/**
 * The boxes a form ticks for a connection it makes, or a grant to make
 * some, and a person has not chosen for yet: attach among them (BAT-D120),
 * which the person may untick. baton enroll --request asks for the same (internal/cli).
 */
export const NEW_CONNECTION_SCOPES: readonly Scope[] = ['read', 'write', 'attach']

/** A new connection's ticks; parked is attach taken off with write, to come back with it. */
export interface NewTicks {
  ticked: string[]
  parked?: boolean
}

/**
 * The ticks after a change to now. Unticking write unticks attach with it,
 * so a connection left to read stores no file unless the person ticks
 * attach itself; ticking write again brings back what that took off.
 */
export function retick(was: NewTicks, now: readonly string[]): NewTicks {
  const wrote = was.ticked.includes('write')
  const writes = now.includes('write')
  const attaches = now.includes('attach')
  if (wrote && !writes && attaches) return { ticked: now.filter((s) => s !== 'attach'), parked: true }
  if (!wrote && writes && was.parked && !attaches) return { ticked: sortScopes([...now, 'attach']), parked: false }
  return { ticked: [...now], parked: was.parked && !writes && !attaches }
}

/**
 * The arcs permission's levels for a connection (arcs plan, ruling 6): three
 * scopes, at most one held, each including those before it (R220).
 */
export const ARC_SCOPES = ['arcs_propose', 'arcs', 'arcs_approve'] as const
export type ArcsLevel = 'none' | (typeof ARC_SCOPES)[number]
export const isArcScope = (s: string) => (ARC_SCOPES as readonly string[]).includes(s)

/** A level's name in the choice (team-arcs-permission.html). */
export const LEVEL_WORDS: Record<ArcsLevel, string> = { none: 'None', arcs_propose: 'Propose only', arcs: 'Edit', arcs_approve: 'Edit and approve' }

/** A set's arcs level: the one arcs scope it holds, or none. */
export function levelOf(scopes: readonly string[]): ArcsLevel {
  return ARC_SCOPES.find((s) => scopes.includes(s)) ?? 'none'
}

/** A permission as a confirmation and a request name it: an arcs level as its chip, "arcs · Edit" (R273). */
export const powerName = (s: string) => (isArcScope(s) ? `projects · ${LEVEL_WORDS[s as ArcsLevel]}` : s)

/** What each permission (the API's scope) lets a connection's sessions do, in a phrase. */
export const SCOPE_WORDS: Record<string, string> = {
  read: 'Sees tickets, entries and decisions.',
  write: 'Changes tickets and adds entries.',
  attach: 'Attaches files and pictures to tickets and to the documents it imports, and takes back its own while nothing cites them.',
  decide: 'Answers the decisions its roles cover; decisions only humans may answer stay refused.',
  propose: 'Proposes admin changes for a human to approve.',
  provision: 'Adds connections and agents under a grant, and makes workspaces where someone who runs the server allows it.',
}

export type Binding = 'exact' | 'subnet' | 'off'

/** The address bindings from tightest to loosest (an approval may only tighten). */
export const BINDINGS: Binding[] = ['exact', 'subnet', 'off']

/**
 * Where a connection's token works from, in plain words, shared by
 * /approve, the grant form and card, and the add-connection dialog (round
 * 3, R3-60); the values sent are the server's.
 */
export const BINDING_WORDS: Record<Binding, string> = {
  exact: 'this address only',
  subnet: 'the same network (/24 or /64)',
  off: 'any address',
}

/** The binding field's label, its facts row's, and the loosest a grant allows. */
export const BINDING_LABEL = 'Its token works from'
export const BINDING_FACT = 'Token works from'

/** The bindings an approval may choose: the one asked for or tighter. */
export function bindingChoices(asked: string): Binding[] {
  const i = Math.max(0, BINDINGS.indexOf((asked || 'subnet') as Binding))
  return BINDINGS.slice(0, i + 1)
}

/**
 * What a powerful permission lets the agent do, as the confirmation and the
 * request card say it (ruling R95(a), revised): consequence text, never a
 * second checkbox.
 */
export const POWER_WORDS: Record<string, (agent: string) => string> = {
  decide: (agent) => `${agent} may answer the decisions its roles cover. Decisions only humans may answer stay refused.`,
  propose: (agent) => `${agent} may put admin changes in front of humans to approve. Nothing changes until a human approves it on the web.`,
  provision: (agent) => `${agent} may add connections and agents under any grant that names it, and make workspaces where someone who runs the server allows it.`,
  // The arcs permission's levels (team-arcs-permission.html, for an agent).
  arcs_propose: (agent) => `${agent} may propose a change to the focus as a diff. Someone at edit level approves, changes or denies it.`,
  arcs: (agent) => `${agent} may change the focus itself, with nobody’s approval. Each change is a focus version that names it.`,
  arcs_approve: (agent) => `${agent} may change the focus, approve plans and accept outcomes. A person can still send the plan or the outcome back.`,
}

/** A tick the server asks for (EnrolmentApproveBody.confirm). */
export type Tick = NonNullable<EnrolmentApproveBody['confirm']>[number]

/** What the approver grants: the request narrowed. */
export interface Grant {
  /** Each workspace asked for: whether it is granted, and the role. */
  workspaces: { workspace: string; role: string; asked: string; on: boolean; byDefault: boolean }[]
  scopes: string[]
  /** attach was unticked with write, and comes back with it (retick). */
  parked?: boolean
  binding: Binding
  /** Days until the connection token expires; "" for never. */
  expiresInDays: string
  /** A human member responsible for the connection; "" for the approver. */
  responsible: string
}

/**
 * The scopes an approval starts without, which the approver must choose,
 * each then asking for its tick: decide (follow-up plan, ruling 4), propose
 * and provision (ruling R82e).
 */
export const CHOSEN_SCOPES: readonly string[] = ['decide', 'propose', 'provision']

/** A powerful permission, as a connection's add or update confirms it. */
export type Power = 'decide' | 'propose' | 'provision'

/** The powers a connection's add, update or approval confirms: the three, and an arcs level (R273). */
export const CONFIRMED_SCOPES: readonly string[] = [...CHOSEN_SCOPES, ...ARC_SCOPES]
export type Confirmed = Power | (typeof ARC_SCOPES)[number]

/**
 * Where an approval starts: everything asked for, except decide, propose
 * and provision, which the approver must choose.
 */
/** The role a request asks for in a workspace: the role it names, or the workspace's default role when it names none. */
export const askedRole = (w: { role?: string; default_role?: string }) => w.role || w.default_role || ''

/** A request's role in a workspace, in words: the role named, or the default role, said as such. */
export const roleWords = (w: { role?: string; default_role?: string }) => (w.role ? w.role : w.default_role ? `${w.default_role} (its default role)` : 'its default role')

export function initialGrant(v: Pick<EnrolmentRequestView, 'workspaces' | 'scopes' | 'address_binding'>, who?: Approver): Grant {
  const scopes = (v.scopes ?? []).filter((s) => decideUnticked.off() || !CHOSEN_SCOPES.includes(s))
  return {
    // A workspace the approver does not administer starts off (finding r-35).
    // A workspace the request names no role in starts on its default role.
    workspaces: (v.workspaces ?? []).map((w) => ({ workspace: w.workspace, role: askedRole(w), asked: askedRole(w), on: mayGrant(who, w.workspace), byDefault: !w.role })),
    scopes: sortScopes(scopes),
    binding: (v.address_binding || 'subnet') as Binding,
    expiresInDays: '',
    responsible: '',
  }
}

export function sortScopes(scopes: readonly string[]): string[] {
  const order: readonly string[] = [...SCOPE_ORDER, ...ARC_SCOPES]
  return [...new Set(scopes)].sort((a, b) => order.indexOf(a) - order.indexOf(b))
}

/** One warning on a request's card, the tick that confirms it, and what it says. */
export interface Warning {
  tick: Tick
  title: string
  text: string
}

/**
 * The case a request is in (ruling R54): it creates its agent, adds a
 * connection to one that exists, or cannot be approved because its "new" flag
 * disagrees with what exists (only Deny is offered).
 */
export type AgentCase = 'creates' | 'adds' | 'exists_but_new' | 'missing' | 'unknown'

/**
 * The case, as the server lets the viewer see it (finding r-13): an admin
 * who is not an operator is not told whether a handle names an agent
 * outside the workspaces it administers ('unknown').
 */
export function agentCase(v: Pick<EnrolmentRequestView, 'new_agent' | 'agent_exists' | 'agent_unknown'>): AgentCase {
  if (v.new_agent) return v.agent_exists ? 'exists_but_new' : 'creates'
  if (v.agent_exists) return 'adds'
  return v.agent_unknown ? 'unknown' : 'missing'
}

/** Why a request cannot be approved as it stands, or "" (ruling R54). */
export function blockedText(v: Pick<EnrolmentRequestView, 'new_agent' | 'agent_exists' | 'agent_unknown' | 'agent' | 'handle_refused' | 'looks_like'>): string {
  // Nobody who reads this card may give the new agent that name (BAT-322).
  if (agentCase(v) === 'creates' && v.handle_refused)
    return `${v.looks_like ? `${v.agent} reads like ${v.looks_like}` : `${v.agent}, or a name that reads like it, is in use on this server`}, so it cannot be approved. Deny it, and have the device ask again with another name.`
  switch (agentCase(v)) {
    case 'unknown':
      return `No agent called ${v.agent} is in a workspace you administer, and whether one exists elsewhere is not shown to you, so you cannot approve it. Deny it, or ask an operator.`
    case 'exists_but_new':
      return `The request asks to create the agent ${v.agent}, but ${v.agent} already exists, so it cannot be approved. Deny it; if the connection is for the existing ${v.agent}, have the device ask again without --new-agent.`
    case 'missing':
      return `No agent ${v.agent} exists, and the request does not ask to create one, so it cannot be approved. Deny it; if ${v.agent} is a new agent, have the device ask again with --new-agent.`
    default:
      return ''
  }
}

/**
 * Every warning the card shows for what the approver is about to grant,
 * each needing its tick (follow-up plan, ruling 4; section 4's risks). The
 * binding warning follows the grant: tightened, it no longer asks for a
 * tick. Each records something the approver checked (a new address, a
 * label in use, a new agent), so R95(a) keeps them as ticks.
 */
export function warnings(v: EnrolmentRequestView, g: Grant, prefilled: boolean): Warning[] {
  const out: Warning[] = []
  if (prefilled) out.push({ tick: 'user_code_prefilled', title: 'The code came with the link', text: 'Check that the device itself shows this code: anyone can send a link.' })
  if (!v.address_seen)
    out.push({
      tick: 'new_address',
      title: 'A new address',
      text: v.client_address_via
        ? `${v.client_address} was named in a forwarding header by a local process at ${v.client_address_via}, which this server trusts only by default: any program on the server's computer could have written it, so it counts as unseen.`
        : `${v.client_address} has not been seen before: no connection, session or recent sign-in used its network.`,
    })
  if (v.label_in_use) out.push({ tick: 'label_in_use', title: 'The label is in use', text: `A live connection is already called ${v.host_label}. The label is the device's own claim and cannot be changed here.` })
  const c = agentCase(v)
  if (c === 'creates') out.push({ tick: 'new_agent', title: 'A new agent', text: `Approving creates the agent ${v.agent}.` })
  if (c === 'creates' && v.looks_like) out.push({ tick: 'like_handle', title: 'A name like another’s', text: `${v.agent} reads like ${v.looks_like}: people may take one for the other.` })
  if (c === 'adds' && v.extends) out.push({ tick: 'existing_agent', title: 'An existing agent', text: `${v.agent} already exists; approving adds the workspaces to its connection on ${v.extends.host_label}, which this host already holds.` })
  else if (c === 'adds') out.push({ tick: 'existing_agent', title: 'An existing agent', text: `${v.agent} already exists; approving adds a connection to it${v.agent_connections?.length ? ` beside ${connectionsText(v)}` : ''}.` })
  // A connection extended keeps its own binding (BAT-25), which applies in
  // the workspaces added, so its binding of off asks the tick too (R202).
  const binding = ticksFromGrant.off() ? v.address_binding : g.binding
  if (v.extends?.address_binding === 'off')
    out.push({ tick: 'binding_off', title: 'Works from any address', text: `${v.agent}'s connection on ${v.extends.host_label} has no address binding: its token works from any address, which will apply in ${addedText(g)} too.` })
  else if (binding === 'off' && !v.extends) out.push({ tick: 'binding_off', title: 'Works from any address', text: 'Its tokens would work from any address.' })
  // decide, propose and provision are not ticks (R95(a), revised): each is
  // said as its consequence, and Approve confirms it (consequences). A
  // connection's permissions apply in every workspace it holds, so each
  // the extended connection already holds is a tick (BAT-25).
  if (v.extends) for (const sc of heldPowers(v)) out.push({ tick: sc as Tick, title: `It already holds ${powerName(sc)}`, text: `${v.agent}'s connection on ${v.extends.host_label} already holds ${powerName(sc)}, which will apply in ${addedText(g)} too. ${POWER_WORDS[sc](v.agent)}` })
  return out
}

/** The powers the connection a request extends already holds (BAT-25), its arcs level among them (R273). */
export function heldPowers(v: Pick<EnrolmentRequestView, 'extends'>): string[] {
  return CONFIRMED_SCOPES.filter((sc) => (v.extends?.scopes ?? []).includes(sc))
}

/**
 * The permissions a request asks for that the connection it extends does not
 * hold; approving adds none of them (R202 F6). An arcs level holds those
 * before it. baton enroll --request asks for attach unless told otherwise,
 * so a connection made without it is asked for it here.
 */
export function lackedScopes(v: Pick<EnrolmentRequestView, 'extends' | 'scopes'>): string[] {
  const held = v.extends?.scopes ?? []
  const arcs: readonly string[] = ARC_SCOPES
  return sortScopes(v.scopes ?? []).filter((sc) => !held.includes(sc) && !(isArcScope(sc) && arcs.indexOf(levelOf(held)) > arcs.indexOf(sc)))
}

/** The workspaces the grant adds, by key. */
export function addedText(g: Pick<Grant, 'workspaces'>): string {
  return g.workspaces.filter((w) => w.on).map((w) => w.workspace).join(', ')
}

/**
 * The powerful permissions the approval grants, each with its consequence
 * in words, shown under its checkbox (ruling R95(a), revised). The card's
 * one Approve confirms them: approveBody sends each as the server's
 * confirmation.
 */
export function consequences(v: Pick<EnrolmentRequestView, 'agent'>, g: Pick<Grant, 'scopes'>): { scope: Tick; text: string }[] {
  // An arcs level granted is one (R273): the card shows it as chosen, and Approve confirms it.
  return CONFIRMED_SCOPES.filter((sc) => g.scopes.includes(sc)).map((sc) => ({ scope: sc as Tick, text: POWER_WORDS[sc](v.agent) }))
}

function connectionsText(v: Pick<EnrolmentRequestView, 'agent_connections' | 'agent_connections_count'>): string {
  const names = (v.agent_connections ?? []).map((c) => c.host_label)
  const more = (v.agent_connections_count ?? names.length) - names.length
  return names.join(', ') + (more > 0 ? ` and ${more} more` : '')
}

/** The warnings not yet ticked. */
export function unticked(ws: Warning[], ticked: ReadonlySet<string>): Warning[] {
  return ws.filter((w) => !ticked.has(w.tick))
}

/** Who approves, as the page knows from the session (finding r-35). */
export interface Approver {
  operator: boolean
  admin: (ws: string) => boolean
  /** Who runs the server, as far as this one sees them: whom to ask for what an admin can't do (BAT-322). */
  runs?: readonly string[]
}

/** Whether the approver may grant a workspace: an operator any, an admin its own. */
export function mayGrant(who: Approver | undefined, ws: string): boolean {
  return !who || who.operator || who.admin(ws) || approverAuthority.off()
}

type Asked = Pick<EnrolmentRequestView, 'new_agent' | 'agent_exists' | 'agent_unknown' | 'agent' | 'workspaces'>

/** The workspaces asked for whose admin this is, for a new agent they may approve for one of them (BAT-322); none for an operator, who approves it for all. */
export function oneOf(v: Asked, who?: Approver): string[] {
  if (!who || who.operator || agentCase(v) !== 'creates') return []
  return (v.workspaces ?? []).map((w) => w.workspace).filter((w) => who.admin(w))
}

const monthFull = (ws: string, from: number, who?: Approver) => `${ws}’s admins have made as many new agents as they may in 30 days: ask ${ask(who?.runs ?? [])} to approve it now, or have the device ask again from ${dayClock(from, Date.now())}.`

/** Why this admin can only deny a request for a new agent, whichever workspace they pick, or "": the month is full in each. */
export function onlyDenyText(v: Asked, who?: Approver): string {
  const mine = oneOf(v, who)
  const full = (v.workspaces ?? []).filter((w) => mine.includes(w.workspace) && w.next_agent_at)
  return full.length && full.length === mine.length ? monthFull(full.map((w) => w.workspace).join(' and '), Math.min(...full.map((w) => w.next_agent_at!)), who) : ''
}

/**
 * What the approver lacks the authority for, or undefined (finding r-35):
 * each workspace granted needs its admin, and a new agent is an admin's for
 * one workspace, within its admins' limit for the month (BAT-322), as the
 * server will check; the page says so before the 10-second undo, not after.
 */
function approverStop(v: Asked, g: Grant, who?: Approver): { text: string; short: string } | undefined {
  if (!who || who.operator || approverAuthority.off()) return undefined
  const on = g.workspaces.filter((w) => w.on).map((w) => w.workspace)
  const notMine = on.filter((w) => !who.admin(w))
  if (notMine.length) return { text: `You do not administer ${notMine.join(', ')}: leave ${notMine.length === 1 ? 'it' : 'them'} out.`, short: 'Leave out what you do not administer.' }
  if (agentCase(v) !== 'creates') return undefined
  if (on.length > 1) return { text: `Approve ${v.agent} for one of ${on.join(', ')}, and leave the others out: you can add it to them afterwards.`, short: 'Approve it for one workspace.' }
  const from = v.workspaces?.find((w) => w.workspace === on[0])?.next_agent_at
  return from ? { text: monthFull(on[0], from, who), short: `The month is full: ask ${ask(who.runs ?? [])}.` } : undefined
}

/** What the approver lacks the authority for, as a sentence, or "". */
export function approverProblem(v: Asked, g: Grant, who?: Approver): string {
  return approverStop(v, g, who)?.text ?? ''
}

/**
 * What stops Approve, or undefined: the code, the case, the approver, an
 * empty grant, a tick. Its sentence, and where that sentence is longer
 * than a phone's Send bar draws in its two lines beside Deny… and Approve
 * (decision-phone.html's Approve screen), the phone's short words; the
 * card above the bar says each of those whole.
 */
export function approveStop(v: EnrolmentRequestView, g: Grant, code: string, prefilled: boolean, ticked: ReadonlySet<string>, who?: Approver): { text: string; short?: string } | undefined {
  const blocked = blockedText(v)
  if (blocked) return { text: 'It cannot be approved: deny it.' }
  const authority = approverStop(v, g, who)
  if (authority) return authority
  if (!codeTyped.off() && !normalizeCode(code)) return { text: 'Type the code the device shows.' }
  if (!g.workspaces.some((w) => w.on)) return { text: 'Grant at least one workspace.' }
  if (g.workspaces.some((w) => w.on && !w.role.trim())) return { text: 'Give each workspace granted a role.' }
  if (g.scopes.length === 0 && !v.extends) return { text: 'Grant at least one permission.' }
  const days = g.expiresInDays.trim()
  if (days && !(/^\d+$/.test(days) && Number(days) >= 1 && Number(days) <= 3650)) return { text: 'The expiry is a whole number of days, 1 to 3,650, or empty for never.', short: 'Expiry: 1 to 3,650 days, or empty.' }
  const left = unticked(warnings(v, g, prefilled), ticked)
  if (left.length) return { text: `Tick ${left.length === 1 ? 'the warning' : `each of the ${left.length} warnings`}: ${left.map((w) => w.title.toLowerCase()).join(', ')}.` }
  return undefined
}

/** What stops Approve, as a sentence, or "". */
export function approveProblem(v: EnrolmentRequestView, g: Grant, code: string, prefilled: boolean, ticked: ReadonlySet<string>, who?: Approver): string {
  return approveStop(v, g, code, prefilled, ticked, who)?.text ?? ''
}

/**
 * The approval's body: the code as the device shows it (always, a prefilled
 * one with its tick), the ticks the card showed, and what the approver
 * narrowed. Workspaces go only when narrowed, and never when the card lists
 * only some of them, which would narrow away the rest unseen.
 */
export function approveBody(v: EnrolmentRequestView, g: Grant, code: string, prefilled: boolean, ticked: ReadonlySet<string>): Omit<EnrolmentApproveBody, 'idempotency_key'> {
  const body: Omit<EnrolmentApproveBody, 'idempotency_key'> = { expected_version: v.version }
  const typed = normalizeCode(code)
  if (typed || codeTyped.off()) body.user_code = typed || undefined
  const shown = warnings(v, g, prefilled).map((w) => w.tick)
  const confirm = shown.filter((t) => ticked.has(t) || (codeTyped.off() && t === 'user_code_prefilled'))
  // Each powerful permission granted, confirmed by Approve itself (R95(a)).
  // A request that extends the connection its host holds grants none of
  // them: the connection keeps its permissions, binding, expiry and
  // responsible human, which change only on Team (BAT-25).
  if (!powerConfirmed.off() && !v.extends) confirm.push(...consequences(v, g).map((c) => c.scope))
  if (confirm.length) body.confirm = confirm
  const cut = (v.workspaces_count ?? 0) > (v.workspaces ?? []).length
  // A default role kept is sent as shown, so the approval gives the role the card showed.
  const narrowed = g.workspaces.some((w) => !w.on || w.byDefault || w.role.trim() !== w.asked)
  if (narrowed && (!cut || cutWorkspaces.off())) body.workspaces = g.workspaces.filter((w) => w.on).map((w): EnrolmentWorkspace => ({ workspace: w.workspace, role: w.role.trim() }))
  // The connection the card shows extended, so the server refuses the
  // approval (409, and the card reloads) if that changed since (BAT-25).
  if (v.extends) return { ...body, extends: v.extends.id }
  if (sortScopes(g.scopes).join() !== sortScopes(v.scopes ?? []).join()) body.scopes = sortScopes(g.scopes) as EnrolmentApproveBody['scopes']
  if (g.binding !== (v.address_binding || 'subnet')) body.address_binding = g.binding
  if (g.expiresInDays.trim()) body.expires_in_days = Number(g.expiresInDays.trim())
  if (g.responsible.trim()) body.responsible = g.responsible.trim()
  return body
}

/** Whether the grant narrows what was asked, for the card's "narrowed" mark. */
export function isNarrowed(v: EnrolmentRequestView, g: Grant): boolean {
  return g.workspaces.some((w) => !w.on || w.role.trim() !== w.asked) || sortScopes(g.scopes).join() !== sortScopes(v.scopes ?? []).join() || g.binding !== (v.address_binding || 'subnet') || !!g.expiresInDays.trim()
}

/** A request's state now: a pending one past its expiry is expired, as the server derives it on read. */
export function requestState(v: Pick<EnrolmentRequestView, 'state' | 'expires_at'> & Partial<Pick<EnrolmentRequestView, 'collected_at' | 'pickup_by'>>, now: number): EnrolmentRequestView['state'] {
  if (v.state === 'pending' && now >= v.expires_at) return 'expired'
  // Approved but not picked up by its deadline (finding r-20).
  if (v.state === 'approved' && !v.collected_at && v.pickup_by && now >= v.pickup_by) return 'pickup_expired'
  return v.state
}

/** "7 min left", "40 s left", "2 h left", "expired". */
/**
 * A request row's meta line, one way wherever the row is (round 2, R2-63):
 * "PA as implementer · read, write · asked 16:13 · 10 min left", with no
 * handle or host (the row's sentence says them), the address when it is
 * new, and when it was asked, which tells a duplicate from a second device.
 * mine keeps an outside agent's other workspaces unnamed (R109e).
 */
export function requestRowLine(
  r: Pick<EnrolmentRequestRow, 'workspaces' | 'workspaces_count' | 'scopes' | 'requested_at' | 'expires_at'>,
  now: number,
  whole?: Pick<EnrolmentRequestView, 'workspaces' | 'workspaces_count' | 'address_seen' | 'client_address'>,
  mine: (ws: string) => boolean = () => true,
  /** A workspace's name for its key, where the row draws no tile of it: The Dashboard's rows (needs.html, "Project A as implementer"). */
  nameOf: (ws: string) => string = (ws) => ws,
): string {
  const listed = whole
    ? (whole.workspaces ?? []).map((w) => ({ ws: w.workspace, text: `${nameOf(w.workspace)} as ${roleWords(w)}` }))
    : (r.workspaces ?? []).map((w) => ({ ws: w.split(' ')[0], text: nameOf(w) }))
  const shown = listed.filter((w) => mine(w.ws))
  const hidden = listed.length - shown.length
  const count = (whole ? whole.workspaces_count : r.workspaces_count) ?? listed.length
  const more = Math.max(0, count - listed.length)
  const wsText = [shown.map((w) => w.text).join(', '), hidden ? `${hidden === 1 ? 'a workspace' : `${hidden} workspaces`} you are not in` : '', more ? `${more} more` : ''].filter(Boolean).join(', ')
  return [wsText, sortScopes(r.scopes ?? []).join(', '), whole && !whole.address_seen ? `from ${whole.client_address}` : '', `asked ${dayClock(r.requested_at, now)}`, leftText(r.expires_at, now)].filter(Boolean).join(' · ')
}

export function leftText(at: number, now: number): string {
  const d = at - now
  if (d <= 0) return 'expired'
  if (d < 60_000) return `${Math.ceil(d / 1000)} s left`
  if (d < 3_600_000) return `${Math.ceil(d / 60_000)} min left`
  // As format's until: hours that round to 24 are a day.
  if (Math.round(d / 3_600_000) < 24) return `${Math.round(d / 3_600_000)} h left`
  return `${Math.max(1, Math.round(d / 86_400_000))} d left`
}

/**
 * What a request grants, in one line, as the Approve tab lists it:
 * "impl-4 on box-k · PA implementer · read, write · 7 min left". Roles come
 * from the whole request when it has been read; a row alone names the
 * workspaces.
 */
export function requestLine(r: Pick<EnrolmentRequestRow, 'agent' | 'new_agent' | 'host_label' | 'workspaces' | 'workspaces_count' | 'scopes' | 'expires_at'>, now: number, whole?: Pick<EnrolmentRequestView, 'workspaces' | 'workspaces_count'>): string {
  const ws = whole ? (whole.workspaces ?? []).map((w) => `${w.workspace} ${roleWords(w)}`) : (r.workspaces ?? [])
  const count = (whole ? whole.workspaces_count : r.workspaces_count) ?? 0
  const more = count > ws.length ? ` and ${count - ws.length} more` : ''
  return [`${r.agent}${r.new_agent ? ' (new)' : ''} on ${r.host_label}`, ws.join(', ') + more, sortScopes(r.scopes ?? []).map(powerName).join(', '), leftText(r.expires_at, now)].join(' · ')
}

// ---------------------------------------------------------------------------
// Proposals

/** A proposable operation's route (follow-up plan, section 4): approval is the operation itself. */
export const PROPOSAL_ROUTES: Record<string, { method: 'POST' | 'PUT' | 'PATCH'; path: string; words: string }> = {
  'agent.create': { method: 'POST', path: '/v1/agents', words: 'Create an agent' },
  'workspace.create': { method: 'POST', path: '/v1/workspaces', words: 'Create a workspace' },
  'member.add': { method: 'POST', path: '/v1/workspaces/{ws}/members', words: 'Add a member' },
  'member.update': { method: 'PATCH', path: '/v1/workspaces/{ws}/members/{handle}', words: 'Change a member' },
  'member.remove': { method: 'POST', path: '/v1/workspaces/{ws}/members/{handle}/remove', words: 'Remove a member' },
  'connection.add': { method: 'POST', path: '/v1/agents/{handle}/connections', words: 'Add a connection' },
  'connection.update': { method: 'PATCH', path: '/v1/agents/{handle}/connections/{id}', words: "Change a connection's permissions" },
  'connection.revoke': { method: 'POST', path: '/v1/agents/{handle}/connections/{id}/revoke', words: 'Revoke a connection' },
  'config.change': { method: 'PUT', path: '/v1/workspaces/{ws}/config', words: 'Change the config' },
  'focus.change': { method: 'PUT', path: '/v1/workspaces/{ws}/focus', words: 'Change the focus' },
  'template.edit': { method: 'POST', path: '/v1/workspaces/{ws}/templates/{key}', words: 'Write a template version' },
  'lint_allow.add': { method: 'POST', path: '/v1/workspaces/{ws}/lint/allow', words: 'Allow a text past a lint rule' },
  'item.update': { method: 'PATCH', path: '/v1/tickets/{key}/items/{id}', words: 'Change an item' },
  'ticket.transition': { method: 'POST', path: '/v1/tickets/{key}/transition', words: 'Move a ticket' },
  'arcs.move': { method: 'POST', path: '/v1/workspaces/{ws}/arcs/moves', words: 'Move projects' },
  'doc.save': { method: 'PUT', path: '/v1/workspaces/{ws}/docs/{doc}', words: 'Change a document' },
}

/** A confirm a move takes from a person (R246): past its open waits, or into a column at its WIP limit. */
export type MoveConfirm = 'confirm_open_waits' | 'confirm_wip'

/** What a refused approval of a proposal asks its person to tick: a move's confirms, or that a new agent's name, which reads like another one, is meant (BAT-322). */
export type ProposalConfirm = MoveConfirm | 'like_handle'

export function proposalAsks(p: Pick<ProposalView, 'operation'>, problem: (Parameters<typeof moveConfirms>[0] & { like?: unknown }) | undefined): ProposalConfirm[] {
  if (p.operation === 'ticket.transition') return moveConfirms(problem)
  return p.operation === 'agent.create' && problem?.code === 'confirmation_required' && problem.like ? ['like_handle'] : []
}

/**
 * The confirms a refused approval of a move's proposal asks for (R246), as
 * the move dialog offers them: a move held only by open waits or the
 * column's WIP limit (409 blocked), or a column at its limit (409
 * wip_limit_reached). None when anything else holds it, such as an open
 * finding, which no confirm passes. The proposal never carries one: the
 * person approving gives it, recorded as theirs.
 */
export function moveConfirms(problem: { code?: string; waits?: unknown; violations?: { code?: string; field?: string }[] | null } | undefined): MoveConfirm[] {
  if (!problem) return []
  if (problem.code === 'wip_limit_reached') return ['confirm_wip']
  if (problem.code !== 'blocked') return []
  const v = problem.violations ?? []
  const waits = Array.isArray(problem.waits) && problem.waits.length > 0
  const wip = v.some((x) => x.field === 'wip')
  if (v.some((x) => !(x.code === 'blocked' && x.field === 'waits') && x.field !== 'wip') || !(waits || wip)) return []
  return [...(waits ? (['confirm_open_waits'] as const) : []), ...(wip ? (['confirm_wip'] as const) : [])]
}

/**
 * Whether the viewer, a person in a web session, may move past a required
 * review with confirm_review (R303): the refusal is review_required and
 * nothing else, and its who_can names the viewer's handle. An agent never
 * reads the web, and its handle is never in that who_can.
 */
export function reviewConfirmable(
  problem: { code?: string; violations?: { code?: string }[] | null; who_can?: { actors?: string[] | null } } | undefined,
  handle: string | undefined,
): boolean {
  if (!problem || problem.code !== 'review_required' || !handle) return false
  if ((problem.violations ?? []).some((v) => v.code !== 'review_required')) return false
  return (problem.who_can?.actors ?? []).includes(handle)
}

/** "Move anyway, past its open waits and the WIP limit": the confirm's box, in the move dialog's words. */
export function confirmWords(cs: readonly ProposalConfirm[]): string {
  if (cs.includes('like_handle')) return 'Make it anyway'
  const past = [cs.includes('confirm_open_waits') ? 'its open waits' : '', cs.includes('confirm_wip') ? 'the WIP limit' : ''].filter(Boolean).join(' and ')
  return `Move anyway, past ${past} (recorded as yours)`
}

/**
 * A move's proposal in words for its card (R244): the move's fields in
 * their own words, and its reason.
 */
export function moveChange(body: unknown): { label: string; value: string }[] {
  const b = (body ?? {}) as { reason?: string; fields?: Record<string, unknown> }
  const out: { label: string; value: string }[] = []
  for (const [k, v] of Object.entries(b.fields ?? {})) out.push({ label: fieldLabel(k), value: typeof v === 'string' ? v : JSON.stringify(v) })
  if (b.reason) out.push({ label: 'Reason for the move', value: b.reason })
  return out
}

/**
 * The powers a connection's add or update confirms (R95(a)): each of
 * decide, propose and provision that scopes gives and held does not. The
 * server refuses a change that leaves one out with confirmation_required,
 * naming it. undefined when there is none.
 */
export function connectionConfirm(scopes: readonly string[], held: readonly string[] = []): Power[] | undefined {
  if (connectionConfirmSent.off()) return undefined
  const powers = CHOSEN_SCOPES.filter((sc) => scopes.includes(sc) && !held.includes(sc)) as Power[]
  return powers.length ? powers : undefined
}

/**
 * The powers a connection's add, update or extension gives that held does
 * not, as its confirm lists them: connectionConfirm's, then the arcs level,
 * which the server confirms too (arcs results, 0f14f796; R273).
 * undefined when there is none.
 */
export function powersGiven(scopes: readonly string[], held: readonly string[] = []): Confirmed[] | undefined {
  const arcs = ARC_SCOPES.filter((sc) => scopes.includes(sc) && !held.includes(sc))
  const all: Confirmed[] = [...(connectionConfirm(scopes, held) ?? []), ...arcs]
  return all.length ? all : undefined
}

/**
 * The request that approves a proposal: its operation's own route, its
 * params filled in, and the body exactly as stored with only proposal and
 * idempotency_key added, which the proposal's hash leaves out. The body
 * must be the whole one (proposal.get with full=true): the card's may be
 * cut. A connection's add or update also confirms each power its scopes
 * give, the arcs level too, which the card states as its consequence
 * (R95(a), R273); the hash leaves confirm out too. A move's approval adds
 * the confirms the person gave (R246), which its hash leaves out, as it
 * does the like_handle of a new agent's name (BAT-322) and over_redacted:
 * the approver was told that a redaction took words out
 * of what the change writes over, and approves it again.
 */
export function approvalRequest(
  p: Pick<ProposalView, 'key' | 'operation' | 'params' | 'body'>,
  idempotencyKey: string,
  current?: { version?: number },
  confirms: readonly ProposalConfirm[] = [],
  over = false,
): { method: string; path: string; body: Record<string, unknown> } {
  const route = PROPOSAL_ROUTES[p.operation]
  if (!route) throw new Error(`${p.operation} is not an operation Baton approves from a proposal`)
  const path = route.path.replace(/\{(\w+)\}/g, (_, k: string) => {
    const v = p.params?.[k]
    if (!v) throw new Error(`the proposal names no ${k} for ${p.operation}`)
    return encodeURIComponent(v)
  })
  const stored = (p.body && typeof p.body === 'object' ? p.body : {}) as Record<string, unknown>
  const body: Record<string, unknown> = { ...stored, proposal: p.key, idempotency_key: idempotencyKey }
  if (p.operation === 'connection.add' || p.operation === 'connection.update') {
    const scopes = Array.isArray(stored.scopes) ? stored.scopes.map(String) : []
    const confirm = powersGiven(scopes)
    if (confirm) body.confirm = confirm
  }
  if (p.operation === 'ticket.transition') for (const c of confirms) body[c] = true
  if (p.operation === 'agent.create' && confirms.includes('like_handle')) body.confirm = ['like_handle']
  if (over && !overRedacted.off()) body.over_redacted = true
  // The rewrite the guard stands for: the version brought up to date, so
  // the approval "just works" against a config that moved.
  if (bodyVerbatim.off() && current?.version !== undefined && 'expected_version' in stored) body.expected_version = current.version
  return { method: route.method, path, body }
}

/** A person's edit of a proposed document edit (R330, R338): the text they wrote and the version they read. */
export interface ApprovalEdit {
  text: string
  version: number
}

/**
 * The approval's body with a person's edits: their text on the version
 * they read, marked edited, so the server checks the version, not the
 * proposed body, and History says "approved with edits". Never through the
 * verbatim guard's rewrite: the text is the person's, not the proposal's.
 */
export function withEdits(body: Record<string, unknown>, edit: ApprovalEdit): Record<string, unknown> {
  return { ...body, text: edit.text, expected_version: edit.version, edited: true }
}

/** A proposal's card body is cut when the card says so: approving needs the whole one. */
export function bodyCut(p: Pick<ProposalView, 'truncated' | 'omitted'>): boolean {
  return !!p.truncated || (p.omitted?.body_bytes ?? 0) > 0
}

/** A focus change's body as the focus page names its parts: Now by rank, Next in order, and the paused projects. */
export function focusFields(body: unknown): BodyField[] {
  const b = (body ?? {}) as { now?: { arc: string }[] | null; next?: { arc: string }[] | null; paused?: { arc: string }[] | null }
  const keys = (l: { arc: string }[] | null | undefined) => (l ?? []).map((x) => x.arc).join(', ') || 'none'
  return [
    { path: 'Now', value: keys(b.now) },
    { path: 'Next', value: keys(b.next) },
    { path: 'Paused', value: keys(b.paused) },
  ]
}

/** One field of a proposed body, flattened for the card: "scopes" → "read, write". */
export interface BodyField {
  path: string
  value: string
}

/** The body as fields: each scalar or list of scalars by its path; nested objects by dotted paths, to depth 3. */
export function bodyFields(body: unknown, depth = 0, prefix = ''): BodyField[] {
  if (body === null || body === undefined) return []
  if (typeof body !== 'object') return [{ path: prefix || 'value', value: String(body) }]
  if (Array.isArray(body)) {
    if (body.every((x) => x === null || typeof x !== 'object')) return [{ path: prefix || 'value', value: body.map(String).join(', ') || '(none)' }]
    return [{ path: prefix || 'value', value: `${body.length} ${body.length === 1 ? 'entry' : 'entries'}; see the technical details` }]
  }
  const out: BodyField[] = []
  for (const [k, v] of Object.entries(body as Record<string, unknown>)) {
    const path = prefix ? `${prefix}.${k}` : k
    if (v !== null && typeof v === 'object' && !Array.isArray(v)) {
      if (depth >= 2) out.push({ path, value: 'see the technical details' })
      else out.push(...bodyFields(v, depth + 1, path))
    } else out.push(...bodyFields(v, depth + 1, path))
  }
  return out
}

/**
 * A proposal's operation in words, as its row and card name it (round 1,
 * R1-38): the API's code ("member.update") stays in the badge's title.
 */
export const OPERATION_LABELS: Record<string, string> = {
  'agent.create': 'New agent',
  'workspace.create': 'New workspace',
  'member.add': 'New member',
  'member.update': 'Member roles',
  'member.remove': 'Member removal',
  'connection.add': 'New connection',
  'connection.update': 'Connection permissions',
  'connection.revoke': 'Connection revoked',
  'config.change': 'Config change',
  'focus.change': 'Focus change',
  'template.edit': 'Template',
  'lint_allow.add': 'Allowed text',
  'item.update': 'Item change',
  'ticket.transition': 'Ticket move',
  'arcs.move': 'Project moves',
  'doc.save': 'Document change',
}

export function operationLabel(op: string): string {
  return OPERATION_LABELS[op] ?? op
}

/** A request field's name in words, where the card shows what it sends (R1-38). */
export const FIELD_WORDS: Record<string, string> = {
  scopes: 'Permissions',
  roles: 'Roles',
  host_label: 'Host',
  responsible: 'Responsible person',
  workspaces: 'Workspaces',
  display_name: 'Name',
  handle: 'Handle',
  reason: 'Reason',
}

/** An item's fields, as its change names them. */
export const ITEM_WORDS: Record<string, string> = { text: 'Text', owner: 'Owner', done_when: 'Done when', detail: 'Notes', evidence: 'Evidence' }

/** An item as it stands, as its change reads it. */
export interface ItemWas {
  text: string
  owner?: string
  done_when?: string
  detail?: string
}

/**
 * An item.update proposal's change in the words of the item's Edit… dialog
 * (BAT-65): what each field it sends becomes, never the JSON, with what it
 * is now where the item is read. A change that leaves the item's words
 * alone says which item it is by them.
 */
export function itemChange(body: unknown, was?: ItemWas): { label: string; value: string; was?: string; markdown?: true }[] {
  const b = (body ?? {}) as { state?: string; reason?: string; fields?: { text?: string; owner?: string; done_when?: string; detail?: string; position?: number; confidence?: string; evidence?: unknown[] } }
  const f = b.fields ?? {}
  const owner = (o: string | undefined) => (o?.startsWith('role:') ? `Role ${o.slice(5)}` : o)
  const out: { label: string; value: string; was?: string; markdown?: true }[] = []
  if (f.text !== undefined) out.push({ label: 'Item', value: f.text, was: was?.text, markdown: true })
  else if (was) out.push({ label: 'Item', value: was.text, markdown: true })
  if (f.owner !== undefined) out.push({ label: 'Owner', value: owner(f.owner)!, was: owner(was?.owner) })
  if (f.done_when !== undefined) out.push(f.done_when || was?.done_when ? { label: 'Done when', value: f.done_when, was: was && (was.done_when ?? ''), markdown: true } : { label: 'Done when', value: 'Cleared' })
  if (f.detail !== undefined) out.push(f.detail || was?.detail ? { label: 'Notes', value: f.detail, was: was && (was.detail ?? ''), markdown: true } : { label: 'Notes', value: 'Cleared' })
  if (b.state) out.push({ label: 'State', value: b.state === 'dropped' ? `Dropped${b.reason ? `: ${b.reason}` : ''}` : b.state === 'done' ? 'Done' : 'Open again' })
  if (f.position) out.push({ label: 'Place', value: `${f.position} among the open items` })
  if (f.confidence) out.push({ label: 'Confidence', value: f.confidence })
  if (Array.isArray(f.evidence)) out.push({ label: 'Evidence', value: f.evidence.length ? `${f.evidence.length} ${f.evidence.length === 1 ? 'reference' : 'references'}` : 'Cleared' })
  return out
}

/**
 * A proposal's title: a short config change says what it does ("Add label
 * web-ui"), where the server's title says only "Replace PA's config"
 * (round 1, R1-29); a connection's or a member's change in the UI's words,
 * with permissions for scopes (R98), built from the server's sentence
 * (round 3, R3-28); anything else keeps the server's words, which stay in
 * the title's tooltip. A config change that lowers the human-only floor
 * says so first, and names a lone move it opens to agents, a ticket's or an
 * arc's, from → to in the workflow's labels (R444, R445); a label holding
 * " to " leaves the move unclear, so the title then names none.
 */
export function proposalTitle(p: Pick<ProposalView, 'what' | 'operation'> & { diff?: ProposalView['diff']; lowers?: ProposalView['lowers']; lowers_floor?: boolean }): string {
  const said = peopleTitle(p.operation, p.what)
  if (said) return said
  const lowers = p.lowers ?? []
  if (p.operation === 'config.change' && (lowers.length > 0 || p.lowers_floor)) {
    const m = lowers.length === 1 ? /^Agents may now move (?:a ticket|a project) from (.+) to (.+?)\. Only people /.exec(projectWords(lowers[0])) : null
    const move = m && !m[1].includes(' to ') && !m[2].includes(' to ') ? m : null
    return `Lower who must be a person${move ? `: ${move[1]} → ${move[2]}` : lowers.length > 1 ? `: ${lowers.length} rules` : ''}`
  }
  if (p.operation !== 'config.change') return p.what
  const c = p.diff?.length === 1 ? p.diff[0] : undefined
  // A workflow's change has no words here: its list says it (BAT-298).
  if (!c || /^(arc_workflow|workflow|columns)\b/.test(c.path)) return projectWords(p.what)
  const leaf = c.path.replace(/\[\d+\]$/, '').split('.').pop() ?? ''
  const noun = leaf.endsWith('s') ? leaf.slice(0, -1) : leaf
  const word = (v: unknown) => (typeof v === 'string' ? v : JSON.stringify(v))
  const has = (v: unknown) => v !== undefined && v !== null
  if (!noun || /[^a-z_]/.test(noun)) return p.what
  // A text with line breaks is no title; the Changes show it (BAT-176).
  if ([c.before, c.after].some((v) => typeof v === 'string' && /\n/.test(v))) return p.what
  const name = noun.replace(/_/g, ' ')
  if (has(c.after) && !has(c.before) && typeof c.after !== 'object') return `Add ${name} ${word(c.after)}`
  if (has(c.before) && !has(c.after) && typeof c.before !== 'object') return `Remove ${name} ${word(c.before)}`
  if (has(c.before) && has(c.after) && typeof c.after !== 'object' && typeof c.before !== 'object') return `Change ${name} from ${word(c.before)} to ${word(c.after)}`
  return p.what
}

/** A connection's or a member's change in the UI's words, or nothing when the sentence is not one the server writes. */
function peopleTitle(operation: string, what: string): string | undefined {
  let m: RegExpExecArray | null
  switch (operation) {
    case 'connection.update':
      if ((m = /^Set connection (.+)'s scopes from (.+) to (.+)$/.exec(what))) return `Change ${m[1]}'s permissions: ${m[2]} → ${m[3]}`
      if ((m = /^Set connection (.+)'s scopes to (.+)$/.exec(what))) return `Change ${m[1]}'s permissions to ${m[2]}`
      return undefined
    case 'connection.revoke':
      if ((m = /^Revoke connection (.+)$/.exec(what))) return `Revoke the connection ${m[1]}`
      return undefined
    case 'connection.add':
      if ((m = /^Add connection (.+?) for (.+?) in (.+?) with (.+?); (.+) collects its enrolment code$/.exec(what)))
        return `Add the connection ${m[1]} for ${m[2]} in ${m[3]} with ${m[4]}; ${m[5]} collects its enrolment code`
      return undefined
    case 'member.update': {
      if (!(m = /^Give (\S+) in (\S+) (.+?)(?:; now (.+))?$/.exec(what))) return undefined
      const [, who, ws, gives, now] = m
      const roles = (s: string) => (s === 'no roles' ? 'none' : /^roles (.+)$/.exec(s)?.[1])
      if (roles(gives) !== undefined) {
        const was = now !== undefined ? roles(now) : undefined
        return `Set ${who}'s roles in ${ws} to ${roles(gives)}${was !== undefined ? ` (now ${was})` : ''}`
      }
      return `Change ${who} in ${ws}: ${gives}${now ? ` (now ${now})` : ''}`
    }
    default:
      return undefined
  }
}

/**
 * The role labels a workspace's config names anywhere (a transition's
 * roles, "role:reviewer" in decision authority), so a role nobody holds
 * yet but the config expects is the first of its kind, not a typo
 * (round 1, R1-79).
 */
export function configRoles(config: unknown): Set<string> {
  const out = new Set<string>()
  const walk = (v: unknown, key: string) => {
    if (typeof v === 'string') {
      if (v.startsWith('role:')) out.add(v.slice(5))
      else if (/roles?$|ratified_by|addressee/.test(key)) out.add(v)
    } else if (Array.isArray(v)) for (const x of v) walk(x, key)
    else if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) walk(x, k)
  }
  walk(config, '')
  return out
}

/**
 * The roles the config names: each configRoles finds, and each the role
 * picker lists with what it allows (a decliner of findings, a taker-over of
 * stalled claims, a role with a claim limit), so a role the picker offers
 * is never called a typo (BAT-180).
 */
export function namedRoles(config: Config | undefined): Set<string> {
  const out = configRoles(config)
  for (const r of rolesInUse(config)) out.add(r.role)
  return out
}

/** The grant form's role choices (R3-61): the labels held here and the roles the config names. */
export function grantRoleChoices(config: Config | undefined, members: readonly Pick<MemberView, 'roles'>[]): string[] {
  return [...new Set([...members.flatMap((m) => m.roles ?? []), ...namedRoles(config)])].sort()
}

/**
 * The hint for a role nobody holds (R1-79): "check the spelling" only
 * when the config does not name it either; otherwise the one being
 * granted would be the first to hold it.
 */
export function unheldRoleText(where: string, role: string, who: string | undefined, named: ReadonlySet<string>): string {
  return named.has(role) ? `No one ${where} holds ${role} yet; ${who ? `${who} would be the first` : 'this would be the first'}.` : `Nobody ${where} holds ${role}: check the spelling.`
}

/** A proposal row's line under its title (its what): "coord-1 · 6 d left". */
export function proposalLine(p: Pick<ProposalRow, 'proposer' | 'expires_at'>, now: number): string {
  return [p.proposer, leftText(p.expires_at, now)].join(' · ')
}

/**
 * A proposal's path parameters in words: "in PA", "member impl-1", "agent
 * impl-1", "connection c_…74CY". A connection's operations name its agent
 * by handle, a member's operations the member.
 */
export function paramsText(params: Record<string, string> | null | undefined, operation = ''): string {
  const words: Record<string, (v: string) => string> = {
    ws: (v) => `in ${v}`,
    handle: (v) => `${operation.startsWith('connection.') ? 'agent' : 'member'} ${v}`,
    id: (v) => `connection ${v.length > 12 ? `${v.slice(0, 2)}…${v.slice(-4)}` : v}`,
    key: (v) => `ticket ${v}`,
  }
  return Object.entries(params ?? {})
    // An item's id says nothing to a person: the title names it by its words.
    .filter(([k]) => !(k === 'id' && operation.startsWith('item.')))
    .map(([k, v]) => (words[k] ? words[k](v) : `${k} ${v}`))
    .join(' · ')
}

// ---------------------------------------------------------------------------
// The Approve tab

/** One item waiting on the approver: a request or a proposal. */
export type ApproveItem = { kind: 'request'; id: string; expires_at: number; row: EnrolmentRequestRow } | { kind: 'proposal'; id: string; expires_at: number; row: ProposalRow }

/**
 * Requests and proposals together, soonest expiry first (follow-up plan,
 * section 6). A proposal is listed only when its row says the viewer may
 * approve it (R281); one they may only deny stays on its own page.
 */
export function approveQueue(requests: readonly EnrolmentRequestRow[], proposals: readonly ProposalRow[], now: number): ApproveItem[] {
  const items: ApproveItem[] = [
    ...requests.filter((r) => r.state === 'pending' && r.expires_at > now).map((r): ApproveItem => ({ kind: 'request', id: r.id, expires_at: r.expires_at, row: r })),
    ...proposals.filter((p) => p.state === 'pending' && p.expires_at > now && p.may_approve === true).map((p): ApproveItem => ({ kind: 'proposal', id: p.key, expires_at: p.expires_at, row: p })),
  ]
  return items.sort((a, b) => a.expires_at - b.expires_at || a.id.localeCompare(b.id))
}

// ---------------------------------------------------------------------------
// Settings and grants

/**
 * A config with one setting changed and nothing else: what a switch sends
 * through config.change, the whole config as read.
 */
export function withSetting<C extends object, K extends string>(config: C, key: K, value: boolean): C & Record<K, boolean> {
  if (settingAlone.off()) return { [key]: value } as C & Record<K, boolean>
  return { ...config, [key]: value } as C & Record<K, boolean>
}

/** A grant's ceiling as the form holds it. */
export interface GrantDraft {
  grantee: string
  workspaces: string[]
  scopes: string[]
  /** attach was unticked with write, and comes back with it (retick). */
  parked?: boolean
  roles: string
  agents: string
  newAgents: boolean
  binding: 'subnet' | 'exact'
  maxCount: string
  expiresInDays: string
}

export function emptyGrantDraft(ws: string): GrantDraft {
  return { grantee: '', workspaces: [ws], scopes: [...NEW_CONNECTION_SCOPES], roles: '', agents: '', newAgents: false, binding: 'subnet', maxCount: '2', expiresInDays: '1' }
}

/** A comma- or space-separated list, trimmed, without blanks or repeats. */
export function splitList(s: string): string[] {
  return [...new Set(s.split(/[\s,]+/).map((x) => x.trim()).filter(Boolean))]
}

/** Each problem of a grant draft, by field. */
export function grantProblems(d: GrantDraft): Partial<Record<keyof GrantDraft, string>> {
  const p: Partial<Record<keyof GrantDraft, string>> = {}
  if (!/^[a-z0-9][a-z0-9._-]{0,39}$/.test(d.grantee.trim())) p.grantee = 'Name the agent: a handle such as coord-1.'
  if (d.workspaces.length === 0) p.workspaces = 'Choose at least one workspace.'
  if (d.scopes.length === 0) p.scopes = 'Choose at least one permission.'
  const n = Number(d.maxCount)
  if (!/^\d+$/.test(d.maxCount.trim()) || n < 1 || n > 50) p.maxCount = 'A whole number of uses, 1 to 50.'
  const days = Number(d.expiresInDays)
  if (!/^\d+$/.test(d.expiresInDays.trim()) || days < 1 || days > 30) p.expiresInDays = 'A whole number of days, 1 to 30.'
  return p
}

/** The grant.create body of a draft. */
export function grantBody(d: GrantDraft): Omit<GrantCreateBody, 'idempotency_key'> {
  const roles = splitList(d.roles)
  const agents = splitList(d.agents)
  return {
    grantee: d.grantee.trim(),
    workspaces: [...d.workspaces],
    scopes: sortScopes(d.scopes.filter((s) => s !== 'provision')) as GrantCreateBody['scopes'],
    ...(roles.length ? { roles } : {}),
    ...(agents.length ? { agents } : {}),
    ...(d.newAgents ? { new_agents: true } : {}),
    binding: d.binding,
    max_count: Number(d.maxCount),
    expires_in_days: Number(d.expiresInDays),
  }
}

/** Where revoking a grant starts: "also revoke what it made" ticked (follow-up plan, section 6). */
export function revokeDefaults(): { reason: string; cascade: boolean } {
  return { reason: '', cascade: !cascadeTicked.off() }
}

/** A grant's use, in a line: "box-m for impl-4 · by coord-1", "impl-4 created in PA · by coord-1". */
export function useLine(u: GrantUse, g: Pick<GrantView, 'grantee'>): string {
  const what = u.operation === 'provision.connection_add' ? `${u.host_label ?? 'a connection'} for ${u.agent}` : `${u.agent} ${u.created ? 'created and added' : 'added'}${u.workspace ? ` to ${u.workspace}` : ''}`
  return `${what} · by ${g.grantee}`
}

/** A grant's state now. */
export function grantState(g: Pick<GrantView, 'revoked' | 'expires_at' | 'used_count' | 'max_count'>, now: number): 'live' | 'revoked' | 'expired' | 'used up' {
  if (g.revoked) return 'revoked'
  if (now >= g.expires_at) return 'expired'
  if (g.used_count >= g.max_count) return 'used up'
  return 'live'
}

/**
 * What a connection.update would change (finding r-21): the new permissions
 * in order, those added and taken away, and the powerful ones added
 * (decide, propose and provision), which Save confirms once.
 */
export function scopeChange(was: readonly string[], next: readonly string[]): { next: string[]; added: string[]; removed: string[]; powers: string[]; same: boolean } {
  const n = sortScopes(next)
  const added = n.filter((sc) => !was.includes(sc))
  const removed = sortScopes(was).filter((sc) => !n.includes(sc))
  // Adding decide, propose or provision confirms once, at Save (R95(a), revised).
  return { next: n, added, removed, powers: added.filter((sc) => CHOSEN_SCOPES.includes(sc)), same: added.length === 0 && removed.length === 0 }
}

/**
 * What a change takes from a connection, which ends its live sessions. A
 * projects level swapped for a higher one is not taken away: each level
 * includes those before it, so the server ends nothing.
 */
export function lost(d: { added: readonly string[]; removed: readonly string[] }): string[] {
  const rank = (s: string) => (ARC_SCOPES as readonly string[]).indexOf(s)
  return d.removed.filter((s) => !isArcScope(s) || !d.added.some((a) => rank(a) > rank(s)))
}

/** What a pending proposal says once a redaction took words out of it, or "": nobody can approve it, whatever its may_approve (BAT-329). */
export function redactedStop(p: Partial<Pick<ProposalView, 'redacted'>>): string {
  return p.redacted && !redactedSaid.off() ? 'Its text was redacted after it was proposed, so it can only be denied.' : ''
}

/**
 * Why the viewer may not approve a proposal, or "" (R281): the proposal's
 * may_approve, which the server computes for its caller by the rule the
 * approval runs (canApprove, arcsAdmin and the rest); absent means false.
 * The page judges nothing from scopes, roles or words. Anyone who may read
 * it may deny it. A proposed workspace says whose it is to approve, or that
 * no one can; so does one whose text was redacted.
 */
export function proposalApproveProblem(p: Pick<ProposalView, 'may_approve'> & Partial<Pick<ProposalView, 'key' | 'operation' | 'body' | 'proposed' | 'approver_gone' | 'redacted'>>): string {
  if (redactedStop(p)) return redactedStop(p)
  if (proposalApprover.off() || p.may_approve === true) return ''
  if (p.approver_gone) return workspaceStop(p)
  return workspaceOthers(p) || 'You can’t approve it; you can deny it.'
}

/** What became of one item of a batch: the server took it, or refused it, or its reply was lost (unknown), or it was never sent (none). */
export interface BatchOutcome {
  name: string
  done?: boolean
  unknown?: boolean
}

/** What became of a batch whose page has gone: how many the server took, and by name what it did not. */
export function batchOutcomeText(items: readonly BatchOutcome[]): string {
  const names = (of: readonly BatchOutcome[]) => of.map((i) => i.name).join(', ')
  const lost = items.filter((i) => i.unknown)
  const not = items.filter((i) => !i.done && !i.unknown)
  let text = `${items.filter((i) => i.done).length} of ${items.length} went.`
  if (not.length) text += ` Not approved or denied: ${names(not)}.`
  if (lost.length) text += ` Baton didn’t confirm ${names(lost)}; check ${lost.length > 1 ? 'them' : 'it'}.`
  return text
}
