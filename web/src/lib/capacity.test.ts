import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { capacityChange, capacityOf, capacityOptions, capacityWhy, minimumsAgainst, withCapacity, withDraftedCapacity } from './capacity'
import type { Draft } from './focusDraft'

const draft = (...atLeast: number[]): Draft => ({ now_max: 3, loose_at: 0, now: atLeast.map((n, i) => ({ arc: `PA-${i + 1}`, at_least: n, at_most: 0 })), next: [], paused: [] })

describe('capacity', () => {
  it('offers No limit, then 1 to 30, and a larger stored capacity', () => {
    const o = capacityOptions(6)
    expect(o[0]).toEqual({ value: '0', label: 'No limit' })
    expect(o.map((x) => x.value).slice(1)).toEqual(Array.from({ length: 30 }, (_, i) => String(i + 1)))
    expect(capacityOptions(50).at(-1)).toEqual({ value: '50', label: '50' })
  })

  it('explains no limit without a limit to stop at', () => {
    expect(capacityWhy(0)).not.toMatch(/past|its limit/)
    expect(capacityWhy(0)).toContain('any number may work at once')
    expect(capacityWhy(4)).toContain('past 4 agents')
    expect(capacityWhy(1)).toContain('past 1 agent,')
  })

  it('sets limits.workspace and takes it out for no limit, keeping the rest', () => {
    const cfg = { states: [], limits: { workspace: 6, roles: { coder: 2 } }, assign_on_claim: false } as unknown as Config
    expect(withCapacity(cfg, 4)).toEqual({ ...cfg, limits: { workspace: 4, roles: { coder: 2 } } })
    expect(withCapacity(cfg, 0)).toEqual({ ...cfg, limits: { roles: { coder: 2 } } })
    expect(withCapacity({ limits: { workspace: 6 } } as unknown as Config, 0)).toEqual({})
    expect(cfg.limits?.workspace).toBe(6)
    expect(capacityOf(cfg)).toBe(6)
    expect(capacityOf({} as Config)).toBe(0)
  })

  it('lists the change in words', () => {
    expect(capacityChange(6, 0)).toEqual([
      { sign: '-', place: 'Capacity', what: '6 agents at once' },
      { sign: '+', place: 'Capacity', what: 'no limit' },
    ])
  })

  it('checks minimums against the drafted capacity, carried as focus.change carries them', () => {
    expect(minimumsAgainst(draft(1), draft(2, 3), 6).problems).toEqual([])
    expect(minimumsAgainst(draft(1), draft(2, 3), 0).problems).toEqual([])
    expect(minimumsAgainst(draft(1), draft(2, 3), 4).problems.map((v) => v.code)).toEqual(['minimums_over_capacity'])
    // Over already as stored, and the draft adds none: a warning, as Carried makes it.
    const c = minimumsAgainst(draft(3, 3), draft(3, 2), 4)
    expect([c.problems.length, c.warnings.map((v) => v.code)]).toEqual([0, ['minimums_over_capacity']])
  })

  it('replaces what the dry run read against the stored capacity', () => {
    const check = {
      violations: [{ code: 'minimums_over_capacity', field: 'now' }, { code: 'arc_unknown', field: 'now[0].arc' }],
      warnings: [{ code: 'capacity_below_held' }, { code: 'arc_closed' }],
    }
    const r = withDraftedCapacity(check, draft(1), draft(5), 0)
    expect(r.problems.map((v) => v.code)).toEqual(['arc_unknown'])
    expect(r.warnings.map((v) => v.code)).toEqual(['arc_closed'])
    expect(withDraftedCapacity(check, draft(1), draft(5), 3).problems.map((v) => v.code)).toEqual(['arc_unknown', 'minimums_over_capacity'])
  })

  it('reads the claims held now against the drafted capacity, as the dry run reads them against the stored one', () => {
    const r = withDraftedCapacity({ warnings: [{ code: 'capacity_below_held' }] }, draft(1), draft(1), 3, { taken: 5, ws: 'PA' })
    expect(r.warnings.map((v) => v.code)).toEqual(['capacity_below_held'])
    expect(r.warnings[0]!.detail).toBe('Agents hold 5 claims in PA now, above Agents at once of 3 in this draft: nobody is stopped, and new claims wait until enough end.')
    // At or under it, no limit, or the claims not read yet: no warning.
    expect(withDraftedCapacity({}, draft(1), draft(1), 5, { taken: 5, ws: 'PA' }).warnings).toEqual([])
    expect(withDraftedCapacity({}, draft(1), draft(1), 0, { taken: 5, ws: 'PA' }).warnings).toEqual([])
    expect(withDraftedCapacity({}, draft(1), draft(1), 3).warnings).toEqual([])
  })
})
