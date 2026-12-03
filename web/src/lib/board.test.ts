import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { applyKeys, columnOf, fromBoard, longColumnName, merge } from './board'
import { board, card } from './fixtures.test-util'

describe('longColumnName (the board head)', () => {
  const cfg = {
    workflow: {
      states: [
        { name: 'qa', label: 'Waiting for customer sign-off', category: 'review' },
        { name: 'awaiting-legal-sign-off', label: 'Legal', category: 'review' },
        { name: 'in-progress-and-checked' },
      ],
    },
  } as unknown as Config
  it('measures the label the head shows, not the state key', () => {
    expect(longColumnName(cfg, 'qa')).toBe(true)
    expect(longColumnName(cfg, 'awaiting-legal-sign-off')).toBe(false)
    // With no label the head shows the key, so the key is measured.
    expect(longColumnName(cfg, 'in-progress-and-checked')).toBe(true)
  })
})

describe('merge (ui_live_no_reorder)', () => {
  const shown = fromBoard(board({ backlog: [card('PA-1'), card('PA-2')], ready: [card('PA-3')] }))

  it('updates a card in place when it stays in its column', () => {
    const next = board({ backlog: [card('PA-1', { title: 'Renamed by impl-1', version: 2 }), card('PA-2')], ready: [card('PA-3')] }, 11)
    const r = merge(shown, next)
    expect(r.pending).toEqual([])
    expect(r.shown.cards['PA-1'].title).toBe('Renamed by impl-1')
    expect(r.shown.layout.backlog).toEqual(['PA-1', 'PA-2'])
    expect(r.shown.asOfSeq).toBe(11)
  })

  it('holds a move to another column behind the updates control', () => {
    const next = board({ backlog: [card('PA-2')], ready: [card('PA-3'), card('PA-1', { version: 2 })] }, 12)
    const r = merge(shown, next)
    expect(r.pending).toEqual(['PA-1'])
    expect(columnOf(r.shown, 'PA-1')).toBe('backlog')
    expect(r.shown.cards['PA-1'].version).toBe(1)
  })

  it('holds new and removed cards', () => {
    const next = board({ backlog: [card('PA-1'), card('PA-2'), card('PA-8')], ready: [] }, 13)
    const r = merge(shown, next)
    expect(r.pending.sort()).toEqual(['PA-3', 'PA-8'])
    expect(r.shown.layout.ready).toEqual(['PA-3'])
    expect(r.shown.layout.backlog).toEqual(['PA-1', 'PA-2'])
  })

  it('holds a reorder within a column but updates the data', () => {
    const next = board({ backlog: [card('PA-2', { title: 'Now first' }), card('PA-1')], ready: [card('PA-3')] }, 14)
    const r = merge(shown, next)
    expect(r.pending.sort()).toEqual(['PA-1', 'PA-2'])
    expect(r.shown.layout.backlog).toEqual(['PA-1', 'PA-2'])
    expect(r.shown.cards['PA-2'].title).toBe('Now first')
  })

  it('holds everything when the config, and so the columns, changed', () => {
    const next = board({ backlog: [card('PA-1'), card('PA-2')], ready: [card('PA-3')] }, 15, 2)
    const r = merge(shown, next)
    expect(r.shown).toBe(shown)
    expect(r.pending.sort()).toEqual(['PA-1', 'PA-2', 'PA-3'])
  })
})

describe('applyKeys (ui_own_move_applies)', () => {
  const shown = fromBoard(board({ backlog: [card('PA-1'), card('PA-2')], ready: [card('PA-3')] }))

  it("shows the user's own move at once and holds everyone else's", () => {
    // The user moved PA-1 to ready; meanwhile an agent moved PA-2 there too.
    const next = board({ backlog: [], ready: [card('PA-1', { version: 2 }), card('PA-2', { version: 2 }), card('PA-3')] }, 12)
    const r = applyKeys(shown, next, ['PA-1'])
    expect(r.shown.layout.ready).toEqual(['PA-1', 'PA-3'])
    expect(r.shown.layout.backlog).toEqual(['PA-2'])
    expect(r.shown.cards['PA-1'].version).toBe(2)
    expect(r.pending).toEqual(['PA-2'])
  })

  it('places the key before the next card the newer board has after it', () => {
    const next = board({ backlog: [card('PA-2')], ready: [card('PA-3'), card('PA-1')] }, 13)
    expect(applyKeys(shown, next, ['PA-1']).shown.layout.ready).toEqual(['PA-3', 'PA-1'])
    const first = board({ backlog: [card('PA-2')], ready: [card('PA-1'), card('PA-3')] }, 13)
    expect(applyKeys(shown, first, ['PA-1']).shown.layout.ready).toEqual(['PA-1', 'PA-3'])
  })

  it('shows a created card at once', () => {
    const next = board({ backlog: [card('PA-1'), card('PA-2'), card('PA-9')], ready: [card('PA-3')] }, 14)
    const r = applyKeys(shown, next, ['PA-9'])
    expect(r.shown.layout.backlog).toEqual(['PA-1', 'PA-2', 'PA-9'])
    expect(r.pending).toEqual([])
  })
})
