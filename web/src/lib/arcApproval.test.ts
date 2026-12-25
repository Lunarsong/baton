import { describe, expect, it } from 'vitest'
import type { components } from '../api/schema'
import { arcAsk, arcAskBadge, arcAskHead, arcAskWords, arcShareChoices, mayShareArc } from './arcApproval'

type Part = Parameters<typeof arcAsk>[0]
const part = (party: string, asked_by?: string, ...shared: [string, string, string][]): Part =>
  ({ owed_by: { party, actors: [] }, asked_by, shared: shared.map(([to, level, by]) => ({ to, level, by, at: 1 })) }) as never
const EVERYONE = 'arcs_approvers'

/** All the page says to one viewer: the badge, the head, the sentences under it, and whether they are asked, may share or only weigh in. */
function says(a: Part, me: string, o: { may?: boolean; access?: string; plan?: boolean } = {}): string {
  const { may = true, access = 'member', plan = true } = o
  const ask = arcAsk(a, me, [], may)
  const words = arcAskWords(plan, ask, me, may).map((x) => x.bold ?? x.text)
  return [arcAskBadge(plan ? 'Plan' : 'Outcome', ask) ?? 'no badge', arcAskHead(plan, ask), ...words, ask.mine && 'theirs', mayShareArc(ask, access) && 'may share', ask.weighIn && 'weighs in'].filter(Boolean).join(' | ')
}

describe('whom a project’s approval waits on (BAT-245)', () => {
  it('names the one who asked to everyone else, who may still approve it', () => {
    const a = part('lead', 'lead')
    expect(says(a, 'lead')).toBe('Plan waits on you | Waiting for your approval | theirs | may share')
    expect(says(a, 'sam')).toBe('Plan waits on lead | Waiting for lead’s approval | lead asked for this plan. | You may approve it too.')
    expect(says(a, 'ines', { access: 'admin' })).toContain('may share')
    expect(says(a, 'ops', { may: false })).toBe('Plan waits on lead | Waiting for lead’s approval | lead asked for this plan.')
    expect(says(a, 'sam', { plan: false })).toBe('Outcome waits on lead | Waiting for lead to accept the outcome | lead asked for this project’s plan. | You may accept the outcome too.')
    expect(says(a, 'lead', { plan: false })).toBe('Outcome waits on you | Waiting for you to accept the outcome | theirs | may share')
  })
  it('says as it did where it waits on everyone who may approve it, with nothing to share', () => {
    const a = part(EVERYONE)
    expect(says(a, 'lead', { access: 'admin' })).toBe('Plan waits on you | Waiting for your approval | theirs')
    expect(says(a, 'ops', { may: false })).toBe('no badge | Waiting for approval')
    expect(says(a, 'ops', { may: false, plan: false })).toBe('no badge | Waiting for the outcome to be accepted')
  })
  it('says which agent asked, and never that its person did', () => {
    const a = part('lead', 'coord-1')
    expect(says(a, 'lead')).toBe('Plan waits on you | Waiting for your approval | coord-1, your agent, asked for this plan. | theirs | may share')
    expect(says(a, 'sam')).toContain('coord-1, lead’s agent, asked for this plan. | You may approve it too.')
  })
  it('is theirs whom it is shared with to approve, and says who was asked', () => {
    const a = part('lead', 'lead', ['sam', 'approve', 'lead'], ['ines', 'approve', 'lead'])
    expect(says(a, 'sam')).toBe('Plan waits on you | Waiting for your approval | lead asked for this plan. | lead asks you to approve it too. | lead asked ines to approve it too. | theirs | may share')
    expect(says(a, 'lead')).toBe('Plan waits on you | Waiting for your approval | You asked sam and ines to approve it too. | theirs | may share')
    // One who may no longer approve projects is not asked, as needs.get gives them no row.
    expect(says(a, 'sam', { may: false })).toBe('Plan waits on lead | Waiting for lead’s approval | lead asked for this plan. | lead asked ines to approve it too.')
    expect(says(a, 'max')).toContain('You may approve it too. | lead asked sam and ines to approve it too.')
  })
  it('asks only the view of one it is shared with to weigh in, unless it is theirs too', () => {
    const a = part('lead', 'lead', ['sam', 'weigh_in', 'lead'])
    expect(says(a, 'sam')).toContain('weighs in')
    expect(says(a, 'ines')).not.toContain('weighs in')
    expect(says(part(EVERYONE, undefined, ['sam', 'weigh_in', 'lead']), 'sam')).not.toContain('weighs in')
    expect(says(part(EVERYONE, undefined, ['ops', 'weigh_in', 'lead']), 'ops', { may: false })).toContain('weighs in')
  })
  it('offers Share… the people who may approve projects and are not asked yet', () => {
    const m = (handle: string, x: Partial<components['schemas']['MemberView']> = {}) => ({ handle, kind: 'human', access: 'member', arcs: 'edit', roles: ['designer'], ...x }) as components['schemas']['MemberView']
    const members = [m('lead', { access: 'admin', arcs: undefined }), m('sam'), m('ines'), m('kim'), m('pat', { access: 'admin', arcs: undefined }), m('ops', { arcs: 'propose' }), m('vic', { access: 'viewer' }), m('max', { disabled: true }), m('coord-2', { kind: 'agent', access: 'agent' })]
    const offered = (a: Part, me: string) => arcShareChoices(members, arcAsk(a, me, [], true), me).flatMap((g) => g.options.map((o) => o.value))
    expect(offered(part('lead', 'lead'), 'lead')).toEqual(['ines', 'kim', 'pat', 'sam'])
    // One asked to weigh in may be asked to approve; one asked to approve is not offered again, nor the viewer.
    expect(offered(part('lead', 'lead', ['ines', 'approve', 'lead'], ['kim', 'weigh_in', 'lead']), 'sam')).toEqual(['kim', 'pat'])
  })
})
