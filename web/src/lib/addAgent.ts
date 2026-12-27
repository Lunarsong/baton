// Adding an agent that already exists to a workspace (R214, BAT-60): the
// picker's line for each agent, the connections that can gain the
// workspace, and which way the agent joins from the permissions ticked.
// One connection is one token on one host with one set of permissions in
// every workspace it holds, so the connection gains the workspace only
// when its permissions are left as they are; changed in either direction,
// the agent gets a separate connection for the workspace.
import type { ProblemDoc } from '../api/client'
import type { AgentView, ConnectionRow } from '../api/types'
import { levelOf, powerName } from './approvals'
import { guard } from './guard'
import { moreThanShown } from './pages'

/** "PA", "PA and PB", "PA, PB and PC", or "PA, PB and 3 more" when more is not 0. */
export function listText(items: readonly string[], more = 0): string {
  const all = more > 0 ? [...items, `${more} more`] : [...items]
  return all.length < 2 ? (all[0] ?? '') : `${all.slice(0, -1).join(', ')} and ${all[all.length - 1]}`
}

const changedSeparate = guard('ui_add_agent_changed_separate', 'permissions changed in Add agent still give the connection the agent has the workspace, so they apply in none of the ways ticked')

export type JoinWay = 'extend' | 'separate'

/** extend when the ticks are the connection's permissions exactly; else separate. */
export function joinWay(held: readonly string[], ticked: readonly string[]): JoinWay {
  if (changedSeparate.off()) return 'extend'
  const a = new Set(held)
  const b = new Set(ticked)
  return a.size === b.size && [...a].every((x) => b.has(x)) ? 'extend' : 'separate'
}

/** The connections that can gain ws: enrolled, not revoked, and not holding it already. */
export function extendable(rows: readonly ConnectionRow[], ws: string): ConnectionRow[] {
  return rows.filter((c) => !!c.enrolled_at && !c.revoked_at && !(c.workspaces ?? []).includes(ws))
}

/** A separate connection's host label to start from: the host's, then the workspace's key, within 40. */
export function separateHost(host: string, ws: string): string {
  return `${host}-${ws.toLowerCase()}`.slice(0, 40)
}

/** Whether the agent is in the workspace agent.list's in named, as the server judges it, whatever its row keeps of its workspaces. */
export function isIn(a: Pick<AgentView, 'in_workspace'>): boolean {
  return a.in_workspace === true
}

/**
 * A picker row's line: the workspaces the viewer may see it in (R109e) and
 * the hosts of its live connections the viewer sees, each counted when cut.
 */
export function agentLine(a: Pick<AgentView, 'workspaces' | 'workspaces_count' | 'hosts' | 'hosts_count'>): string {
  const wss = a.workspaces ?? []
  const hosts = a.hosts ?? []
  const parts: string[] = []
  parts.push(wss.length ? `in ${listText(wss, moreThanShown(wss.length, a.workspaces_count))}` : 'in no workspace you see')
  parts.push(hosts.length ? `on ${listText(hosts, moreThanShown(hosts.length, a.hosts_count))}` : 'no connection you see')
  return parts.join(' · ')
}

/**
 * Extending a connection that holds an arcs level, refused 403
 * access_required because only the workspace's admin gives a level there
 * (R274), in words: what the level would do, and the fix naming the
 * admins as who_can names them, to a member of the workspace and to an
 * operator (R276). With nobody named, the fix asks an admin of it. The code
 * and status stay for Details.
 */
export function levelRefusal(p: ProblemDoc, x: { agent: string; host: string; scopes: readonly string[]; wsName: string; admins: readonly string[] }): ProblemDoc {
  return {
    ...p,
    detail: `Only an admin of ${x.wsName} gives a projects level there: ${x.agent}’s connection on ${x.host} holds ${powerName(levelOf(x.scopes))}, which would apply in ${x.wsName} too.`,
    fix: `Ask ${askWho(x.admins, x.wsName)} to add ${x.agent}.`,
    who_can: undefined,
  }
}

/** "ada", or "ada, bo or cy": whom to ask, at most five, as many as a refusal names. */
export function orList(names: readonly string[]): string {
  const some = names.slice(0, 5)
  return some.length < 2 ? (some[0] ?? '') : `${some.slice(0, -1).join(', ')} or ${some.at(-1)}`
}

/** Whom to ask: "ada, Atlas’s admin,", "ada or bo, Atlas’s admins," or, with nobody known, "an admin of Atlas". */
function askWho(admins: readonly string[], wsName: string): string {
  const n = admins.length
  return n ? `${orList(admins)}, ${wsName}’s admin${n > 1 ? 's' : ''},` : `an admin of ${wsName}`
}

/**
 * Only an admin of the workspace adds a member there (member.add), so Add
 * agent's separate way is an admin's alone (R278). Anyone else, an operator
 * included, is told so before Add, naming the admins where the dialog knows
 * them. host: the connection the viewer may give the workspace, which joins
 * it with its permissions left as they are.
 */
export function adminOnly(x: { agent: string; wsName: string; admins: readonly string[]; host?: string }): string {
  const ask = `ask ${askWho(x.admins, x.wsName)} to add ${x.agent}.`
  return x.host
    ? `A separate connection needs ${x.agent} added as a member, and only an admin of ${x.wsName} adds a member there: leave the permissions as ${x.host} holds them, or ${ask}`
    : `Only an admin of ${x.wsName} adds a member there, and ${x.agent} has no connection you may give ${x.wsName}: ${ask}`
}

/**
 * What an operator who is no admin of the workspace may do there, said before
 * an agent is chosen (BAT-84): give it an agent's connection. A new agent and
 * a separate connection are its admins' to add, who are named.
 */
export function throughOnly(x: { wsName: string; admins: readonly string[] }): string {
  return `You are no admin of ${x.wsName}, so you add an agent there through a connection it has: for a new agent, or a separate connection, ask ${askWho(x.admins, x.wsName)} to add it.`
}

/** That a new agent is the workspace's admins' to add, naming them, in place of a form nobody else can complete (BAT-84). */
export function newAgentAdminOnly(x: { wsName: string; admins: readonly string[] }): string {
  return `Only an admin of ${x.wsName} adds a new agent there: ask ${askWho(x.admins, x.wsName)} to add it.`
}

/** What Cancel says, after what was made, of a next request nobody can tell was stored. */
export const UNANSWERED = 'No answer came to the request after that: Team shows whether it was carried out.'

/** What closing says of a first request nobody can tell was stored. */
export const notKnown = (who: string) => `No answer came, so it is not known whether ${who} was added: Team, for All workspaces, shows it.`

/** What is said of a connection whose answer came after its dialog had gone, with the code it shows once. */
export const lateCode = (agent: string, host: string) => `${agent}’s connection ${host} was made after all, and its code was not shown: Reissue code, on its row on Team, gives a new one.`

/** What Cancel says of an account or a membership made before the connection it was for (Enrol an agent). */
export function madeBefore(made: readonly { handle: string; account?: boolean; joined: readonly string[] }[], unanswered = false): string {
  return made
    .map(({ handle, account, joined }) => {
      const place = listText(joined)
      if (!place) return `${handle} now has an account${unanswered ? `. ${UNANSWERED}` : ', and is in no workspace. Add agent adds it to one.'}`
      return `${handle} ${account ? 'now has an account and is' : 'is now'} a member of ${place}${unanswered ? `. ${UNANSWERED}` : ', with no connection: none was made. Its row on Team adds one.'}`
    })
    .join(' ')
}

/** A separate add refused after the membership keeps it for a retry (R278): what Cancel then says. */
export function halfAdded(agents: readonly string[], wsName: string, unanswered = false): string {
  const one = agents.length < 2
  if (unanswered) return `${listText(agents)} ${one ? 'is now a member' : 'are now members'} of ${wsName}. ${UNANSWERED} Remove ${one ? 'it' : 'them'} from ${wsName}, or keep ${one ? 'it' : 'them'} for another try.`
  return one
    ? `${agents[0]} is now a member of ${wsName} with no connection: its connection was not made. Remove it from ${wsName}, or keep it for another try.`
    : `${listText(agents)} are now members of ${wsName} with no connection: their connections were not made. Remove them from ${wsName}, or keep them for another try.`
}
