// What a person reads first on a proposal: a short heading that says the
// change, and one line that says who asks for it, why it waits (who may
// approve it, as the server's canApprove rules it) and what approving
// does. WHY holds one entry for each operation the API marks proposable;
// the test reads the API's document and fails on one it leaves out.
import type { ProposalView } from '../api/types'
import { isArcScope, lost, proposalTitle, scopeChange } from './approvals'
import { newWorkspace, workspaceStop } from './newWorkspace'

export type WhyOf = Pick<ProposalView, 'operation' | 'what' | 'params' | 'body' | 'proposed'> & Partial<Pick<ProposalView, 'key' | 'diff' | 'lowers' | 'stale' | 'proposer_gone' | 'approver_gone' | 'workspace_facts'>>

export interface Why {
  /** "planner-1, an agent, asks for this." */
  who: string
  /** Why it waits, and for whom. */
  rule: string
  /** What approving does; none where approving would do nothing. */
  does: string
}

interface Kind {
  /** "asks for this", unless it says the proposer's act better. */
  act?: string
  /** asked: "An agent’s change", or "A change" where a person asks. */
  rule: (p: WhyOf, asked: (noun: string) => string) => string
  does: (p: WhyOf, saves?: number) => string
}

const ALSO = ', or an agent allowed to approve'
const body = (p: WhyOf) => (p.body ?? {}) as { handle?: string; expected_version?: number; scopes?: unknown[]; access?: string; roles?: unknown; activate?: boolean }
const wsOf = (p: WhyOf) => p.params?.ws ?? p.key?.replace(/-P\d+$/, '') ?? 'the workspace'
const who = (p: WhyOf) => p.params?.handle ?? body(p).handle ?? 'the member'
const proposer = (p: WhyOf) => p.proposed.by?.handle ?? 'the proposer'
const next = (p: WhyOf) => (Number.isInteger(body(p).expected_version) ? body(p).expected_version! + 1 : undefined)
const scopesNow = (p: WhyOf) => (body(p).scopes ?? []).map(String)
/** The permissions a connection holds before its change, from the server's line; none where it does not say. */
export const scopesWas = (p: Pick<WhyOf, 'what'>) => /scopes from (.+?) to .+$/.exec(p.what)?.[1]?.split(/,\s*/)

const oneMove = (p: WhyOf) => ((p.body as { moves?: unknown[] } | null)?.moves ?? []).length === 1

const members: Kind['rule'] = (_, asked) => `${asked('change')} to a workspace’s members waits for an admin of it${ALSO}.`
/** Who lets a connection's change in: the person who runs the server too, unless it changes its projects permission. */
const connections = (p: WhyOf) => {
  const arcs = (l: readonly string[]) => l.filter(isArcScope).sort().join()
  return `an admin of every workspace it reaches${arcs(scopesWas(p) ?? []) === arcs(scopesNow(p)) ? ', a person who runs this server' : ''}${ALSO}.`
}
/** A member's change in a word: its access, its roles, or both. */
const memberChange = (p: WhyOf) => [body(p).access ? 'access' : '', body(p).roles !== undefined && body(p).roles !== null ? 'roles' : ''].filter(Boolean).join(' and ') || 'place'

export const WHY: Record<string, Kind> = {
  'agent.create': { rule: () => 'A new agent waits for a person who runs this server.', does: (p) => `Approving creates ${body(p).handle ?? 'it'}, which can do nothing until it is added to a workspace and given a connection.` },
  // Its line is drawn only for who may approve it, the person it names; workspaceOthers is what the others read.
  'workspace.create': { rule: (p) => `Only you can approve it, because ${p.proposed.by?.handle ?? 'its proposer'} named you as the workspace’s admin.`, does: (p) => `Approving makes ${newWorkspace(p)!.key} at once.` },
  'member.add': { rule: members, does: (p) => `Approving adds ${who(p)} to ${wsOf(p)} at once.` },
  'member.update': { rule: members, does: (p) => `Approving changes ${who(p)}’s ${memberChange(p)} at once.` },
  'member.remove': { rule: members, does: (p) => `Approving takes ${who(p)} out of ${wsOf(p)} at once.` },
  'connection.add': {
    rule: (p, asked) => `${asked('new connection')} waits for ${connections(p)}`,
    does: (p) => `Approving adds it: ${proposer(p)} then collects its enrolment code, and whoever holds that code acts as ${who(p)}.`,
  },
  'connection.update': {
    rule: (p, asked) => `${asked('change')} to a connection’s permissions waits for ${connections(p)}`,
    does: (p) => {
      const was = scopesWas(p)
      if (!was) return 'Approving changes them at once.'
      return lost(scopeChange(was, scopesNow(p))).length > 0 ? 'Approving changes them at once and ends its live sessions.' : 'Approving gives it the new permissions at once, in the session it is in.'
    },
  },
  'connection.revoke': {
    rule: (_, asked) => `${asked('wish')} to end a connection waits for a workspace admin, a person who runs this server${ALSO}.`,
    does: () => 'Approving ends it in this workspace, and in any other you are an admin of; approved by a person who runs this server, it ends everywhere.',
  },
  'config.change': { rule: (_, asked) => `${asked('change')} to a workspace’s config waits for an admin of it${ALSO}.`, does: (p) => `Approving puts it in force at once${next(p) ? `, as config version ${next(p)}` : ''}.` },
  'focus.change': {
    rule: (_, asked) => `${asked('change')} to the focus waits for someone with the projects permission at edit level${ALSO}.`,
    does: (p) => `Approving saves it${next(p) ? ` as focus version ${next(p)}` : ''}; agents hear it on their next call.`,
  },
  'template.edit': {
    rule: (_, asked) => `${asked('change')} to a template waits for a workspace admin${ALSO}.`,
    does: (p) => {
      const n = /^Write version (\d+) /.exec(p.what)?.[1]
      const saves = `Approving saves it as ${n ? `version ${n}` : 'a new version'}`
      return body(p).activate ? `${saves} and makes that the active one.` : `${saves}; the active version stays until someone changes it.`
    },
  },
  'lint_allow.add': { rule: (_, asked) => `${asked('exception')} to a lint rule waits for a workspace admin${ALSO}.`, does: (p) => `Approving lets the text below past the rule across ${wsOf(p)}.` },
  'item.update': { rule: () => `An agent changes only the items it or its role owns, so this waits for a person${ALSO}.`, does: () => 'Approving changes the item at once.' },
  'ticket.transition': { rule: () => `The workflow keeps this move for people, so it waits for a person who may make it${ALSO}.`, does: () => 'Approving moves the ticket at once.' },
  'arcs.move': {
    rule: (p) =>
      oneMove(p)
        ? `The workflow keeps this move for people, so it waits for someone with the projects permission at edit level${ALSO}.`
        : `The workflow keeps these moves for people, so they wait for someone with the projects permission at edit level${ALSO}.`,
    does: (p) => (oneMove(p) ? 'Approving makes the move at once.' : 'Approving makes the moves you leave ticked, at once.'),
  },
  'doc.save': {
    act: 'made this change',
    rule: (_, asked) => `${asked('change')} to a document waits for a person${ALSO}.`,
    does: (_, saves) => `Approving saves it as ${saves ? `version ${saves}` : 'a new version'}; earlier versions can be restored from History.`,
  },
}

/** A proposal's line; none for an operation the UI does not know. saves is the version a document's approval saves. */
export function approvalWhy(p: WhyOf, saves?: number): Why | undefined {
  const k = WHY[p.operation]
  if (!k) return undefined
  const agent = p.proposed.by?.kind === 'agent'
  const asked = (noun: string) => (agent ? `An agent’s ${noun}` : `A ${noun}`.replace(/^A (?=[aeiou])/, 'An '))
  const by = `${p.proposed.by?.handle ?? 'The proposer'}${agent ? ', an agent,' : ''}`
  const dead = p.stale && p.operation !== 'doc.save'
  return { who: `${by} ${k.act ?? 'asks for this'}.`, rule: k.rule(p, asked), does: dead || p.proposer_gone || workspaceStop(p) ? '' : k.does(p, saves) }
}

/** An item's change as a heading: the one thing it does, or that it changes the item. */
function itemHeading(p: WhyOf): string {
  const on = `on ${p.params?.key ?? 'a ticket'}`
  const b = (p.body ?? {}) as { state?: string; fields?: { text?: string; done_when?: string; owner?: string; position?: number } }
  const f = b.fields ?? {}
  const owner = f.owner?.startsWith('role:') ? `the ${f.owner.slice(5)} role` : f.owner
  const acts = [
    b.state === 'done' ? `Tick an item done ${on}` : b.state === 'dropped' ? `Drop an item ${on}` : b.state ? `Reopen an item ${on}` : '',
    f.text !== undefined ? `Reword an item ${on}` : f.done_when !== undefined ? `Say when an item ${on} is done` : '',
    f.owner !== undefined ? `Give an item ${on} to ${owner}` : '',
    f.position ? `Move an item ${on}` : '',
  ].filter(Boolean)
  return acts.length === 1 ? acts[0]! : `Change an item ${on}`
}

/**
 * A proposal's heading on its page, its card and its Send bar: the change
 * in a few words, its details in the body under it. A row of a list keeps
 * proposalTitle, which says more.
 */
export function proposalHeading(p: WhyOf): string {
  let m: RegExpExecArray | null
  switch (p.operation) {
    case 'item.update':
      return itemHeading(p)
    case 'workspace.create':
      // Who joins it is in its body, under The workspace; the server's line says it too.
      return newWorkspace(p)!.key ? `Create the workspace ${newWorkspace(p)!.key}, ${newWorkspace(p)!.name}` : p.what
    case 'member.add':
      return `Add ${who(p)} to ${wsOf(p)}`
    case 'member.update':
      return `Change ${who(p)}’s ${memberChange(p)} in ${wsOf(p)}`
    case 'connection.add':
      return (m = /^Add connection (.+?) for (.+?) in /.exec(p.what)) ? `Add the connection ${m[1]} for ${m[2]}` : p.what
    case 'connection.update':
      return (m = /^Set connection (.+)'s scopes /.exec(p.what)) ? `Change ${m[1]}’s permissions` : p.what
    case 'focus.change':
      return `Change ${wsOf(p)}’s focus`
    case 'template.edit':
      return p.params?.key ? `${/^Write version 1 /.test(p.what) ? 'Add' : 'Change'} the template ${p.params.key}` : p.what
    case 'lint_allow.add':
      return (m = /^Let .* pass the lint rule (\S+) in \S+$/s.exec(p.what)) ? `Allow a text past the lint rule ${m[1]}` : p.what
    case 'arcs.move':
      // One move says itself: "Move SHOP-13 to To shape".
      return (m = /^Move 1 project: (.+)$/.exec(p.what)) ? `Move ${m[1]}` : (/^Move \d+ projects/.exec(p.what)?.[0] ?? p.what)
    default: {
      // A config value too long to read as a heading is in the Changes; the server's line names the setting.
      const t = proposalTitle(p)
      return [...t].length > 90 ? p.what : t
    }
  }
}
