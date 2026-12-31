// A new agent that a workspace's admin makes themselves (BAT-322): what the
// form says before, and what each refusal says to do next, in one sentence.
// The server's own words are for programs. Who may, and how many, is the
// server's to judge (agent.create, enrolment.approve).
import { ApiError, type ProblemDoc } from '../api/client'
import type { CheckRow, EnrolmentRequestView, ProposalView } from '../api/types'
import { orList } from './addAgent'
import { dayClock } from './format'

/** The people who run the server, as far as this one sees them: "lead", "lead or ops", or what is said when none is seen. */
export function runners(people: readonly { handle: string; operator?: boolean; disabled?: boolean }[]): string[] {
  return people.filter((p) => p.operator && !p.disabled).map((p) => p.handle)
}

/** Whom to ask for what an admin can't do: "lead", "lead or ops", or, with none seen, who it is. */
export const ask = (names: readonly string[]) => orList(names) || 'the person who runs this server'

/** What making a new agent means for an admin: they answer for it, and who runs the server sees it. */
export function answersFor(runs: readonly string[]): string {
  const some = runs.slice(0, 5)
  const who = some.length > 1 ? `${some.slice(0, -1).join(', ')} and ${some.at(-1)} see` : `${some[0] ?? 'the person who runs this server'} sees`
  return `You answer for it, and ${who} that you made it.`
}

/** Under the name, for an admin: what a new name does, who answers for the agent, and who sees it. */
export function newNameHint(ws: string, runs: readonly string[]): string {
  return `A new name makes a new agent, for ${ws || 'this workspace'} only. ${answersFor(runs)}`
}

/** What a refusal of a new agent says, and where: under the name, or above the form. */
export interface Refused {
  at: 'name' | 'form'
  text: string
  /** The name refused; absent when any name would be. */
  name?: string
  /** An operator's to confirm: the name reads like this one. */
  like?: string
  /** The very name is in use: it may be the agent meant. */
  taken?: boolean
}

/** Whom to ask, as the refusal names them, or else as this page read them before. */
const askWho = (p: ProblemDoc, runs: readonly string[] = []) => ask(p.who_can?.actors?.length ? p.who_can.actors : runs)

/** member.add's refusal of the agent itself, which has an account: it is in the workspace already, a person, or disabled. */
function notAdded(p: ProblemDoc, x: { name: string; ws: string; operator: boolean; runs?: readonly string[] }): Refused | undefined {
  const say = (text: string): Refused => ({ at: 'name', name: x.name, text })
  if (p.code === 'validation_failed' && p.field === 'handle') return say(`${x.name} is in ${x.ws} already: choose it under Agent to add a connection for it.`)
  if (p.code === 'validation_failed' && p.field === 'access') return say(`${x.name} is a person: choose a different name for the agent.`)
  if (p.code === 'invalid_reference' && p.field === 'handle') return say(`${x.name} is disabled: ${x.operator ? 'enable it on Server admin' : `ask ${askWho(p, x.runs)} to enable it`}, or choose a different name.`)
  return undefined
}

/** agent.create's, member.add's or connection.add's refusal in the form's words; undefined for one the form shows as it comes. runs: who runs the server; adding: member.add answered it. */
export function refusedWords(p: ProblemDoc, x: { name: string; ws: string; wsName: string; operator: boolean; now: number; runs?: readonly string[]; adding?: boolean }): Refused | undefined {
  const not = x.adding ? notAdded(p, x) : undefined
  if (not) return not
  const like = typeof p.like === 'string' ? p.like : ''
  if (p.code === 'confirmation_required' && like) return { at: 'name', name: x.name, like, text: `${x.name} reads like ${like}: choose a different name, or make it anyway.` }
  if (p.code === 'validation_failed' && p.field === 'handle') {
    if (like) return { at: 'name', name: x.name, text: `${x.name} reads like ${like}: choose a different name.` }
    if (p.taken === true) return { at: 'name', name: x.name, taken: true, text: `${x.name} is in use on this server: choose a different name, or add it if it is the agent you mean.` }
    return { at: 'name', name: x.name, text: `A name that reads like ${x.name} is in use on this server: choose a different one.` }
  }
  if (p.code === 'access_required' && typeof p.next_at === 'number')
    return { at: 'name', text: `${x.ws}’s admins have made ${p.limit} new agents in 30 days, the most they may: make the next one from ${dayClock(p.next_at, x.now)}, or ask ${askWho(p, x.runs)} to make it now.` }
  if (p.code === 'access_required' && !x.operator) return { at: 'form', text: `You don’t look after ${x.wsName} now, or it is archived: ask ${askWho(p, x.runs)} to add ${x.name}.` }
  if (p.code === 'workspace_archived') return { at: 'form', text: `${x.wsName} is archived: restore it first.` }
  return undefined
}

/** A proposed agent whose name reads like another one, refused until the operator who approves it says it is meant. */
export function proposalRefused(of: Pick<ProposalView, 'operation' | 'body'>, error: unknown): string | undefined {
  if (of.operation !== 'agent.create' || !(error instanceof ApiError)) return undefined
  const p = error.problem
  return p.code === 'confirmation_required' && typeof p.like === 'string' ? `${(of.body as { handle?: string } | null)?.handle ?? 'Its name'} reads like ${p.like}: people may take one for the other. Deny it, or tick “Make it anyway” and approve it again.` : undefined
}

/** A new agent's request refused for what changed after its card was read, which is then read again and says it; undefined for a refusal the card shows as it comes. */
export function requestRefused(v: Pick<EnrolmentRequestView, 'new_agent' | 'workspaces'>, error: unknown, runs: readonly string[] = []): string | undefined {
  if (!v.new_agent || !(error instanceof ApiError)) return undefined
  const p = error.problem
  const ws = (v.workspaces ?? []).map((w) => w.workspace).join(' or ')
  if ((p.code === 'access_required' && typeof p.next_at !== 'number') || p.code === 'not_found') return `You don’t look after ${ws} now, or it is archived: ask ${askWho(p, runs)} to approve it.`
  const told = p.code === 'agent_exists' || p.code === 'access_required' || (p.code === 'validation_failed' && p.field === 'agent') || (p.code === 'confirmation_required' && typeof p.like === 'string')
  return told ? 'Something changed while this card was open. It was read again, and says what you can do now.' : undefined
}

/** Check's row of an agent a workspace's admin made, without the server's word on how to undo it, which Undo… is. */
export function madeAgentWords(r: Pick<CheckRow, 'by' | 'object' | 'what'>, wsName?: string): string {
  return wsName ? `${r.by} made the agent ${r.object} for ${wsName}` : (r.what ?? '').split('; to undo it')[0]
}
