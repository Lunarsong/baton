// Whom a project's plan or outcome waits on (BAT-245): the person who asked
// for the plan, while another person may approve it too, and those it is
// shared with to approve; else everyone who may approve it. The project's
// page, its Share… and the project list read this one rule, as needs.get
// gives the Dashboard's rows.

import type { components } from '../api/schema'
import { memberGroups } from '../ui/picker/groups'
import type { PickerGroup } from '../ui/picker/types'
import { arcsLevel } from './arcs'
import { andWords } from './decisions'
import { guard } from './guard'
import { namesViewer, weighInShare, type Share } from './share'

const namedGuard = guard('ui_arc_approval_named', "a project's page says its plan waits on everyone who may approve it, not on the one who asked for it")
const weighGuard = guard('ui_arc_weigh_in_only', "one asked only to weigh in on a project's plan is offered Approve, which is refused")
const mayGuard = guard('ui_arc_share_may', "Share… on a project's approval offers people who may not approve projects")

type S = components['schemas']

/** The party of an approval that waits on everyone who may approve it. */
const EVERYONE = 'arcs_approvers'

/** The one person a project's approval waits on, from the party that owes it; undefined when it waits on everyone who may approve it. */
export const onePerson = (party: string | undefined): string | undefined => (party && party !== EVERYONE ? party : undefined)

export interface ArcAsk {
  /** The one person it waits on; undefined when it waits on everyone who may approve it. */
  on?: string
  /** The agent that asked for the plan, whose person `on` is. */
  agent?: string
  /** It is the viewer's to approve. */
  mine: boolean
  /** The viewer is asked their view and no more. */
  weighIn: boolean
  /** Whom it is shared with, oldest first. */
  shared: Share[]
}

/** An approval whose part of the page is not read yet: it says no one's name. */
export const ARC_ASK_UNREAD: ArcAsk = { mine: false, weighIn: false, shared: [] }

/** Whom an approval waits on, for a viewer who may approve projects or not. */
export function arcAsk(a: Pick<S['CurrentApproval'], 'owed_by' | 'asked_by' | 'shared'>, me: string, roles: readonly string[], may: boolean): ArcAsk {
  const v = { handle: me, roles: [...roles] }
  const on = namedGuard.off() ? undefined : onePerson(a.owed_by.party)
  const shared = (a.shared ?? []).map((x) => ({ to: x.to, level: x.level, by: x.by }))
  const mine = may && (!on || on === me || shared.some((x) => x.level === 'approve' && namesViewer(x.to, v)))
  return {
    on,
    agent: on && a.asked_by && a.asked_by !== on ? a.asked_by : undefined,
    mine,
    weighIn: !mine && !weighGuard.off() && !!weighInShare(shared, v),
    shared,
  }
}

/** The badge at a project's line: "Plan waits on you", "Outcome waits on lead"; none when it names nobody the viewer knows of. */
export function arcAskBadge(what: 'Plan' | 'Outcome', ask: Pick<ArcAsk, 'on' | 'mine'>): string | undefined {
  return ask.mine ? `${what} waits on you` : ask.on ? `${what} waits on ${ask.on}` : undefined
}

/** The call's head before what it approves: "Waiting for lead’s approval", "Waiting for lead to accept the outcome". */
export function arcAskHead(plan: boolean, ask: Pick<ArcAsk, 'on' | 'mine'>): string {
  if (plan) return ask.mine ? 'Waiting for your approval' : ask.on ? `Waiting for ${ask.on}’s approval` : 'Waiting for approval'
  return ask.mine ? 'Waiting for you to accept the outcome' : ask.on ? `Waiting for ${ask.on} to accept the outcome` : 'Waiting for the outcome to be accepted'
}

/**
 * Under the head, a sentence each: who asked for the plan, unless the
 * viewer did; who shared it with the viewer, or that they may approve it
 * too; and whom else it is shared with to approve. None when it waits on
 * everyone who may.
 */
export function arcAskWords(plan: boolean, ask: ArcAsk, me: string, may: boolean): { bold?: string; text?: string }[] {
  if (!ask.on) return []
  const out: { bold?: string; text?: string }[] = []
  const whose = plan ? 'this plan' : 'this project’s plan'
  const verb = plan ? 'approve' : 'accept'
  if (ask.agent) out.push({ bold: `${ask.agent}, ${ask.on === me ? 'your' : `${ask.on}’s`} agent, asked for ${whose}.` })
  else if (ask.on !== me) out.push({ bold: `${ask.on} asked for ${whose}.` })
  const toMe = ask.shared.find((x) => x.level === 'approve' && x.to === me)
  if (toMe && ask.mine && ask.on !== me) out.push({ bold: `${toMe.by} asks you to ${verb} it too.` })
  else if (may && !ask.mine) out.push({ text: `You may ${verb} ${plan ? 'it' : 'the outcome'} too.` })
  const others = new Map<string, string[]>()
  for (const x of ask.shared) if (x.level === 'approve' && x.to !== me) others.set(x.by, [...(others.get(x.by) ?? []), x.to])
  for (const [by, to] of others) out.push({ text: `${by === me ? 'You' : by} asked ${andWords(to)} to ${verb} it too.` })
  return out
}

/** Whether the viewer may share it: one it waits on, or an admin, while it waits on one person. */
export function mayShareArc(ask: ArcAsk, access: string | undefined): boolean {
  return !!ask.on && (ask.mine || access === 'admin')
}

/** Whom to share it with: the people who may approve projects, less the viewer and those it waits on already. */
export function arcShareChoices(members: readonly S['MemberView'][], ask: ArcAsk, me: string): PickerGroup[] {
  const asked = new Set([me, ask.on, ...ask.shared.filter((x) => x.level === 'approve').map((x) => x.to)])
  return memberGroups(members.filter((m) => m.kind === 'human' && m.access !== 'viewer' && !m.disabled && !asked.has(m.handle) && (arcsLevel(m.access, m.arcs) === 'edit' || mayGuard.off())), { kinds: ['people'] }).filter((g) => g.options.length > 0)
}
