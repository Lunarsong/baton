import { describe, expect, it } from 'vitest'
import type { ConnectionRow } from '../api/types'
import {
  SAVE_LIMIT, afterSave, atOnceWords, andList, applyChoices, applyColumn, cellOf, choiceCount, claimRows, claimWords, choicesOff, columnState, conflictWords, endsWords, giveOffer, givingTicks, heldWords,
  holdCounts, lacking, levelCellOf, levelOf, mayChange, nextOf, noneWords, reviewLead, saveWords, scopeName, tally, toggleCell, topBoxRows, updatesOf, withLevel, type Change, type Pending, type Tally,
} from './grid'

function conn(id: string, agent: string, over: Partial<ConnectionRow> = {}): ConnectionRow {
  return { id, agent, host_label: `box-${id}`, responsible: 'lead', live_sessions: 1, scopes: ['read', 'write'], workspaces: ['PA'], version: 3, enrolled_at: 1, responsible_confirmed_at: 1, ...over }
}

const qa = { operator: false, isAdmin: (ws: string) => ws === 'PA' }
const a = conn('a', 'impl-1')
const b = conn('b', 'impl-2')
const c = conn('c', 'rev-1', { scopes: ['read', 'write', 'attach'] })
const all = [a, b, c]
const ids = (rows: readonly ConnectionRow[]) => rows.map((r) => r.id)

describe('mayChange (ui_change_every_workspace)', () => {
  it('refuses a connection in two workspaces where the viewer administers one', () => {
    expect(mayChange(conn('x', 'rev-1', { workspaces: ['PA', 'PB'] }), qa)).toBe(false)
  })
  it('offers it to an admin of both, and to an operator', () => {
    expect(mayChange(conn('x', 'rev-1', { workspaces: ['PA', 'PB'] }), { operator: false, isAdmin: () => true })).toBe(true)
    expect(mayChange(conn('x', 'rev-1', { workspaces: ['PB'] }), { operator: true, isAdmin: () => false })).toBe(true)
    expect(mayChange(a, qa)).toBe(true)
  })
  it('offers a row cut to its budget only to an operator, and a revoked one to nobody', () => {
    const cut = conn('x', 'rev-1', { workspaces: ['PA'], workspaces_count: 2 })
    expect(mayChange(cut, { operator: false, isAdmin: () => true })).toBe(false)
    expect(mayChange(cut, { operator: true, isAdmin: () => false })).toBe(true)
    expect(mayChange(conn('x', 'rev-1', { revoked_at: 5 }), { operator: true, isAdmin: () => true })).toBe(false)
  })
  it('offers a row naming no workspace only to an operator', () => {
    expect(mayChange(conn('x', 'rev-1', { workspaces: [] }), { operator: false, isAdmin: () => true })).toBe(false)
    expect(mayChange(conn('x', 'rev-1', { workspaces: [] }), { operator: true, isAdmin: () => false })).toBe(true)
  })
})

describe('the grid', () => {
  it('marks a clicked cell pending, and a second click puts it back', () => {
    let p: Pending = toggleCell({}, a, 'attach')
    expect(cellOf(a, p, 'attach')).toEqual({ on: true, sign: '+', byWrite: false })
    p = toggleCell(p, a, 'write')
    expect(cellOf(a, p, 'write')).toEqual({ on: false, sign: '−', byWrite: false })
    p = toggleCell(toggleCell(p, a, 'attach'), a, 'write')
    expect(p).toEqual({})
  })
})

describe('the top boxes (ui_grid_top_box_ticked)', () => {
  const may = () => true
  it('act on the ticked rows only when any are ticked', () => {
    const rows = topBoxRows(all, all, new Set(['b']), may)
    expect(ids(rows)).toEqual(['b'])
    const p = applyColumn({}, rows, 'attach')
    expect(p).toEqual({ b: { added: ['attach'], removed: [] } })
  })
  it('act on every row shown, and only those the viewer may change, when none are ticked', () => {
    const rows = topBoxRows([a, c], all, new Set(), (x) => x.id !== 'c')
    expect(ids(rows)).toEqual(['a'])
    expect(ids(topBoxRows([a, c], all, new Set(), may))).toEqual(['a', 'c'])
    expect(columnState([a, c], {}, 'attach')).toBe('some')
    const p = applyColumn({}, [a, c], 'attach')
    expect(columnState([a, c], p, 'attach')).toBe('all')
    expect(applyColumn(p, [a, c], 'attach')).toEqual({ c: { added: [], removed: ['attach'] } })
  })
})

describe("the dialog's apply", () => {
  it('counts what the ticked rows hold, pending changes counted, and only marks cells', () => {
    const p0 = toggleCell({}, a, 'attach')
    expect(holdCounts([a, b, c], p0).attach).toBe(2)
    const choices = { attach: 'add', write: 'remove' } as const
    expect(choiceCount([a, b, c], p0, choices)).toBe(4)
    const p = applyChoices(p0, [a, b, c], choices)
    const swap = { added: ['attach'], removed: ['write'] }
    expect(p).toEqual({ a: swap, b: swap, c: { added: [], removed: ['write'] } })
    expect(cellOf(c, p, 'attach').sign).toBe('')
    expect(cellOf(c, p, 'write').sign).toBe('−')
  })
})

describe('the save bar (ui_grid_hidden_count)', () => {
  it('counts the pending changes on rows the filter hides', () => {
    const p = toggleCell(toggleCell(toggleCell({}, a, 'attach'), b, 'attach'), b, 'propose')
    const t = tally(all, new Set(['a', 'c']), p)
    expect([t.changes, t.connections, t.hiddenChanges, ids(t.hiddenRows)]).toEqual([3, 2, 2, ['b']])
    expect(t.list.find((x) => x.row.id === 'b')).toMatchObject({ added: ['attach', 'propose'], powers: ['propose'], hidden: true })
  })
})

describe('a save (ui_grid_none_held, ui_grid_conflict_kept)', () => {
  it('sends each change whole, at its version, confirming the powers it adds, and holds back a connection left with none', () => {
    let p = toggleCell(toggleCell({}, a, 'decide'), b, 'read')
    // Write taken away leaves claim held until it is taken away too.
    p = toggleCell(toggleCell(p, b, 'write'), b, 'claim')
    const t = tally(all, new Set(ids(all)), p)
    expect(ids(t.none)).toEqual(['b'])
    expect(updatesOf(t)).toEqual([{ handle: 'impl-1', id: 'a', expected_version: 3, scopes: ['read', 'write', 'decide'], confirm: ['decide'] }])
  })
  it('sends at most 50 connections', () => {
    const many = Array.from({ length: SAVE_LIMIT + 3 }, (_, i) => conn(`m${i}`, `impl-${i}`))
    const p = applyColumn({}, many, 'attach')
    expect(updatesOf(tally(many, new Set(), p))).toHaveLength(SAVE_LIMIT)
  })
  it('keeps a connection changed meanwhile pending, and drops those saved', () => {
    const p = toggleCell(toggleCell({}, a, 'attach'), b, 'attach')
    expect(afterSave(p, [{ key: 'a', status: 200 }, { key: 'b', status: 409 }], all)).toEqual({ b: { added: ['attach'], removed: [] } })
  })
})

describe('a connection changed meanwhile (ui_grid_conflict_rebased)', () => {
  // The viewer gives impl-2 attach; meanwhile another admin changed it.
  it('re-applies the changes to the row as it is now, never the old whole set', () => {
    const p = afterSave(toggleCell({}, b, 'attach'), [{ key: 'b', status: 409 }], all)
    const now = { ...b, scopes: ['read'], version: 4 }
    expect(nextOf(now, p)).toEqual(['read', 'attach'])
    expect([cellOf(now, p, 'write').sign, cellOf(now, p, 'attach').sign]).toEqual(['', '+'])
    expect(updatesOf(tally([now], new Set(['b']), p))).toEqual([{ handle: 'impl-2', id: 'b', expected_version: 4, scopes: ['read', 'attach'] }])
  })
  it('drops a change the other admin made too', () => {
    // The other admin gave attach too, and took write away.
    const p = afterSave(toggleCell({}, b, 'attach'), [{ key: 'b', status: 409 }], all)
    const now = { ...b, scopes: ['read', 'attach'], version: 4 }
    expect([cellOf(now, p, 'attach').sign, cellOf(now, p, 'write').sign]).toEqual(['', ''])
    const t = tally([now], new Set(['b']), p)
    expect([t.changes, t.connections]).toEqual([0, 0])
    expect(updatesOf(t)).toEqual([])
  })
})

describe("the dialog's words", () => {
  it('counts the rows holding a permission as part D words it', () => {
    expect([heldWords(3, 3), heldWords(0, 3), heldWords(1, 3), heldWords(2, 3)]).toEqual(['all 3 hold it', 'none holds it', '1 of 3 holds it', '2 of 3 hold it'])
    expect([heldWords(1, 1), heldWords(0, 1), heldWords(2, 2)]).toEqual(['holds it', 'does not hold it', 'both hold it'])
  })
  it('names the ticked connections as a list', () => {
    expect([andList(['a']), andList(['a', 'b']), andList(['a', 'b', 'c'])]).toEqual(['a', 'a and b', 'a, b and c'])
  })
})

describe("C's way in", () => {
  it('ticks the connections lacking the permission that the viewer may change', () => {
    expect(lacking(all, 'attach', (x) => x.id !== 'b')).toEqual(['a'])
  })
  it('ticks only from the rows read after the save (ui_grid_give_after_read)', () => {
    // impl-1 was just given attach; the rows read before the refetch show it lacking.
    expect(givingTicks(all, 'attach', () => true, false)).toBeUndefined()
    const read = [{ ...a, scopes: ['read', 'write', 'attach'] }, b, c]
    expect(givingTicks(read, 'attach', () => true, true)).toEqual(['b'])
  })
})

// A pending change on a row, as tally lists it.
function change(row: ConnectionRow, added: string[], removed: string[], hidden = false): Change {
  return { row, next: [...(row.scopes ?? []).filter((p) => !removed.includes(p)), ...added], added, removed, powers: [], hidden }
}

describe("the change dialog's choices (ui_grid_choice_off)", () => {
  it('offers + Add only where a ticked row lacks the permission, and − Remove only where one holds it', () => {
    expect(choicesOff(3, 3)).toEqual({ keep: false, add: true, remove: false })
    expect(choicesOff(0, 3)).toEqual({ keep: false, add: false, remove: true })
    expect(choicesOff(1, 3)).toEqual({ keep: false, add: false, remove: false })
  })
})

describe("the review's words (ui_grid_review_words)", () => {
  it('counts the changes on connections the filter hides', () => {
    const rest = 'Each connection changes as shown; the rest of its permissions stay as they are.'
    expect(reviewLead([change(a, ['attach'], []), change(b, ['attach', 'propose'], [], true)])).toBe(`3 changes, 2 of them on a connection the filter hides. ${rest}`)
    expect(reviewLead([change(a, ['attach'], [])])).toBe(`1 change. ${rest}`)
  })
  it('says when what is added works, a connection that loses a permission too left out', () => {
    const now = 'What is added works at once, in the session each agent is in.'
    expect(atOnceWords([change(a, ['attach'], []), change(b, [], ['write'])])).toBe(now)
    expect(atOnceWords([change(a, ['attach'], []), change(b, ['attach'], ['write'])])).toBe(`${now} A connection that loses a permission too has what is added from its next session.`)
    expect(atOnceWords([change(a, ['attach'], ['write'])])).toBe('')
    expect(atOnceWords([change(a, [], ['write'])])).toBe('')
    // A projects level raised takes nothing away.
    expect(atOnceWords([change(a, ['arcs'], ['arcs_propose'])])).toBe(now)
  })
  it('says that a removal ends the live sessions now', () => {
    expect(endsWords(change(a, [], ['write']))).toBe('Taking write away ends its 1 live session now. impl-1 starts a new one there with read.')
    expect(endsWords(change({ ...a, live_sessions: 0 }, [], ['write']))).toBe('Taking write away ends any live session it has now.')
    expect(endsWords(change(a, ['attach'], []))).toBe('')
    // A projects level raised takes nothing away; one lowered or removed does.
    expect(endsWords(change(a, ['arcs'], ['arcs_propose']))).toBe('')
    expect(endsWords(change(a, ['arcs'], ['arcs_propose', 'write']))).toContain('Taking write away ends')
    expect(endsWords(change(a, ['arcs_propose'], ['arcs']))).toContain('Taking arcs away ends')
    expect(endsWords(change(a, [], ['arcs']))).toContain('Taking arcs away ends')
  })
})

describe('the toast after a save (ui_grid_give_one)', () => {
  it('offers Give <permission> to others… only after a save of one connection that gained one, whether or not a session ended', () => {
    const one = change(a, ['attach'], [])
    expect(giveOffer([one], [{ key: 'a', status: 200, ack: { sessions_ended: 0 } }])).toBe(one)
    expect(giveOffer([one, change(b, ['attach'], [])], [{ key: 'a', status: 200 }, { key: 'b', status: 200 }])).toBeUndefined()
    // As Edit permissions does: the toast names the ended session and still offers it.
    const swap = change(a, ['attach'], ['write'])
    expect(giveOffer([swap], [{ key: 'a', status: 200, ack: { sessions_ended: 1 } }])).toBe(swap)
    expect(giveOffer([change(a, [], ['write'])], [{ key: 'a', status: 200 }])).toBeUndefined()
  })
})

describe('a connection left with none (ui_grid_none_words)', () => {
  it('says how to fix it, and the save bar counts it to fix first', () => {
    expect(noneWords('impl-1 on box-a')).toBe('impl-1 on box-a would keep no permission. Tick one, or disconnect it from its agent’s row on People and agents.')
    const t: Tally = { changes: 3, connections: 2, hiddenChanges: 0, hiddenRows: [], none: [a], list: [] }
    expect(saveWords(t)).toBe('3 changes, 1 to fix first')
    expect(saveWords({ ...t, none: [] })).toBe('3 changes on 2 connections')
  })
})

describe('a connection changed meanwhile, in words (ui_grid_conflict_words)', () => {
  it("says its row shows it as it is now and the viewer's change is kept", () => {
    expect(conflictWords(undefined, '+ attach')).toBe('Changed since you read it: its row shows it as it is now. Your change, + attach, is kept.')
    expect(conflictWords('the connection is revoked', '+ attach and − write')).toBe('Not changed: the connection is revoked. Your change, + attach and − write, is kept.')
    // The server's sentence ends once, whatever ends it (BAT-211).
    expect(conflictWords('The connection is revoked.', '+ attach')).toBe('Not changed: The connection is revoked. Your change, + attach, is kept.')
    expect(conflictWords('Who gives it?', '+ attach')).toBe('Not changed: Who gives it? Your change, + attach, is kept.')
  })
})

describe('claim by write (ui_grid_claim_by_write)', () => {
  const w = conn('w', 'rev-1', { scopes: ['read', 'write', 'decide'] })
  const r = conn('r', 'watch-1', { scopes: ['read'] })
  it('reads claim on a row with write as by write, no change of its own, and not stored', () => {
    expect(cellOf(w, {}, 'claim')).toEqual({ on: true, sign: '', byWrite: true })
    const p = toggleCell({}, r, 'write')
    expect(cellOf(r, p, 'claim')).toEqual({ on: true, sign: '', byWrite: true })
    expect(tally([r], new Set(['r']), p).list.map((ch) => [ch.added, ch.removed, ch.next])).toEqual([[['write'], [], ['read', 'write']]])
    // A write given and taken back leaves the row as it was.
    expect(toggleCell(p, r, 'write')).toEqual({})
  })
  it('keeps claim, ticked, when write is taken away, unless it is taken away too', () => {
    let p = toggleCell({}, w, 'write')
    expect(cellOf(w, p, 'claim')).toEqual({ on: true, sign: '', byWrite: false })
    let ch = tally([w], new Set(['w']), p).list[0]
    expect([ch.added, ch.removed, ch.next]).toEqual([[], ['write'], ['read', 'claim', 'decide']])
    expect(claimWords(ch)).toEqual({ lead: 'Keeps claim', rest: 'its box stayed ticked, so rev-1 can still claim tickets.' })
    p = toggleCell(p, w, 'claim')
    ch = tally([w], new Set(['w']), p).list[0]
    expect([ch.removed, ch.next]).toEqual([['write', 'claim'], ['read', 'decide']])
    expect(claimWords(ch)).toEqual({ lead: 'Loses claim', rest: 'you unticked it with write, so rev-1 can no longer claim tickets.' })
  })
  it("claim's top box acts on the rows without write", () => {
    expect(claimRows([w, r], {}).map((c) => c.id)).toEqual(['r'])
    const p = applyColumn({}, claimRows([w, r], {}), 'claim')
    expect(nextOf(r, p)).toEqual(['read', 'claim'])
    expect(nextOf(w, p)).toEqual(['read', 'write', 'claim', 'decide'])
  })
})

describe('a stored claim', () => {
  it('stays through a change to another permission', () => {
    const k = conn('k', 'impl-3', { scopes: ['read', 'claim'] })
    const ch = tally([k], new Set(['k']), toggleCell({}, k, 'attach')).list[0]
    expect([ch.added, ch.removed, ch.next]).toEqual([['attach'], [], ['read', 'claim', 'attach']])
  })
})

describe('the arcs level (arcs plan, ruling 6)', () => {
  const d = conn('d', 'plan-1', { scopes: ['read', 'write', 'arcs_propose'] })

  it('stays through a change to another permission: a save sends the set whole', () => {
    const t = tally([d], new Set(['d']), toggleCell({}, d, 'attach'))
    expect(updatesOf(t)).toEqual([{ handle: 'plan-1', id: 'd', expected_version: 3, scopes: ['read', 'write', 'attach', 'arcs_propose'] }])
  })

  it('is one change, swapping one arcs scope for another, and a save confirms the level it gives', () => {
    const p = withLevel({}, d, 'arcs')
    expect(levelCellOf(d, p)).toEqual({ level: 'arcs', was: 'arcs_propose', sign: '+' })
    const t = tally([d], new Set(['d']), p)
    expect([t.changes, t.list[0].added.map(scopeName), t.list[0].removed.map(scopeName)]).toEqual([1, ['projects · edit'], ['projects · propose only']])
    expect(updatesOf(t)).toEqual([{ handle: 'plan-1', id: 'd', expected_version: 3, scopes: ['read', 'write', 'arcs'], confirm: ['arcs'] }])
    expect(levelOf(['read', 'arcs_approve'])).toBe('arcs_approve')
  })

  it('taken to none is a lower level, and the level held again is no change', () => {
    const none = withLevel({}, d, 'none')
    expect([levelCellOf(d, none).sign, nextOf(d, none)]).toEqual(['−', ['read', 'write', 'claim']])
    expect(withLevel(none, d, 'arcs_propose')).toEqual({})
  })
})
