// The roles a workspace already uses (BAT-180): the labels its members
// hold and the roles its config names, each with what the config lets it
// do, for the role picker on Team.
import type { Config, MemberView } from '../api/types'
import { takeoverRoles } from './limits'
import { stateLabel } from './workflow'

export interface RoleInUse {
  role: string
  /** What the config lets it do: "may move to merged", "answers reversal decisions". */
  does: string[]
  /** The members holding it, by handle. */
  holders: string[]
}

const ROLE = /^role:(.+)$/

/** Every role the config names or a member holds, by name, each with what it does and who holds it. */
export function rolesInUse(cfg: Config | undefined, members: readonly Pick<MemberView, 'handle' | 'roles'>[] = []): RoleInUse[] {
  const out = new Map<string, RoleInUse>()
  const at = (role: string) => {
    const r = role.trim()
    if (!r) return undefined
    let x = out.get(r)
    if (!x) out.set(r, (x = { role: r, does: [], holders: [] }))
    return x
  }
  const say = (role: string, words: string) => {
    const x = at(role)
    if (x && !x.does.includes(words)) x.does.push(words)
  }
  for (const m of members) for (const r of m.roles ?? []) at(r)?.holders.push(m.handle)
  if (cfg) {
    const moves = (flow: Config['workflow'] | undefined, what: string) => {
      const to = new Map<string, string[]>()
      for (const t of flow?.transitions ?? []) for (const r of t.guards?.allowed_roles ?? []) to.set(r, [...(to.get(r) ?? []).filter((s) => s !== t.to), t.to])
      for (const [r, states] of to) say(r, `may move ${what}to ${states.map((st) => stateLabel(flow && { workflow: flow }, st)).join(', ')}`)
    }
    moves(cfg.workflow, '')
    moves(cfg.arc_workflow, 'a project ')
    for (const k of cfg.decision_kinds ?? []) {
      for (const r of k.roles ?? []) say(r, `answers ${k.name} decisions`)
      for (const a of k.answerable_by ?? []) {
        const r = ROLE.exec(a)?.[1]
        if (r) say(r, `answers ${k.name} decisions`)
      }
      const rat = k.ratified_by ? ROLE.exec(k.ratified_by)?.[1] : undefined
      if (rat) say(rat, `ratifies ${k.name} decisions`)
    }
    for (const r of takeoverRoles(cfg)) say(r, 'may take over a stalled claim')
    for (const r of cfg.grants?.finding_decline ?? []) say(r, 'may decline a finding')
    for (const [r, n] of Object.entries(cfg.limits?.roles ?? {})) if (n > 0) say(r, `holds at most ${n} ${n === 1 ? 'claim' : 'claims'} at once`)
  }
  return [...out.values()].sort((a, b) => a.role.localeCompare(b.role))
}

/** A role's line in the picker: what it does, then who holds it. */
export function roleLine(r: RoleInUse): string {
  const held = r.holders.length === 0 ? 'no member holds it yet' : r.holders.length <= 2 ? `held by ${r.holders.join(' and ')}` : `held by ${r.holders.length} members`
  return [...r.does, held].join(' · ')
}

/** The comma list's last part, the one being typed, and what comes before it. */
export function lastPart(text: string): { before: string; part: string } {
  const i = text.lastIndexOf(',')
  return i < 0 ? { before: '', part: text.trim() } : { before: text.slice(0, i + 1), part: text.slice(i + 1).trim() }
}
