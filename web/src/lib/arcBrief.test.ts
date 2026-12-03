import { describe, expect, it } from 'vitest'
import { briefNotes, cutSection, missingForShaping, noGosLines, noGosOf, noGosProblem, parseBrief } from './arcBrief'

describe('an arc brief', () => {
  it('writes the filled sections under their headings, in the form’s order, and reads them back', () => {
    const b = { needs: '- Pay with only an email address\n- A receipt by email', doneWhen: 'A guest pays without an account.', size: 'A week or two' }
    const notes = briefNotes(b)
    expect(notes).toBe('## Needs\n- Pay with only an email address\n- A receipt by email\n\n## Done when\nA guest pays without an account.\n\n## Rough size\nA week or two')
    expect(parseBrief(notes)).toEqual(b)
    expect(briefNotes({ needs: '  ', ideas: '' })).toBe('')
  })

  it('reads no section from text under an unknown heading or before the first', () => {
    expect(parseBrief('before\n## Other\nx\n## Needs\nA\n')).toEqual({ needs: 'A' })
  })

  it('stores the no-gos one per line, a typed bullet dropped and blank lines left out', () => {
    expect(noGosLines('- No password before paying\n\n• No change for members\n  plain one  ')).toEqual(['No password before paying', 'No change for members', 'plain one'])
  })

  it('refuses more than 10 no-gos, or one over 120 bytes, counting bytes and not characters', () => {
    expect(noGosProblem(Array.from({ length: 10 }, (_, i) => `n${i}`))).toBe('')
    expect(noGosProblem(Array.from({ length: 11 }, (_, i) => `n${i}`))).toBe('At most 10 no-gos; this has 11.')
    expect(noGosProblem(['ok', 'é'.repeat(61)])).toBe('No-go 2 is 122 bytes; each is at most 120.')
    expect(noGosProblem(['é'.repeat(60)])).toBe('')
  })

  it('names the four the planner needs before Shape this', () => {
    expect(missingForShaping({ title: 'Guest checkout', needs: '', noGos: ' ', doneWhen: 'x' })).toEqual(['Needs', 'No-gos'])
    expect(missingForShaping({ title: 'a', needs: 'b', noGos: 'c', doneWhen: 'd' })).toEqual([])
  })

  it('reads the stored no-gos as a list or as lines, one each (BAT-210)', () => {
    // New project stores a list; an older or hand-made ticket a text with one per line.
    expect(noGosOf({ no_gos: ['No cards that never expire', ' No cash for a card’s balance ', ''] })).toEqual(['No cards that never expire', 'No cash for a card’s balance'])
    expect(noGosOf({ no_gos: '- No cards that never expire\n\nNo cash for a card’s balance' })).toEqual(['No cards that never expire', 'No cash for a card’s balance'])
    expect(noGosOf({ no_gos: 'No cards, and no cash' })).toEqual(['No cards, and no cash'])
    expect(noGosOf({})).toEqual([])
    expect(noGosOf(undefined)).toEqual([])
    expect(noGosOf({ no_gos: 7 })).toEqual(['7'])
  })

  it('names the section a cut falls in: the last heading the notes hold (BAT-210)', () => {
    const notes = briefNotes({ needs: 'A card for 10.00 to 200.00.', doneWhen: 'A shopper pays part.', size: 'A week or two' })
    expect(cutSection(notes)).toBe('size')
    expect(cutSection(notes.slice(0, notes.indexOf('## Rough size') + 8))).toBe('doneWhen')
    expect(cutSection('')).toBeUndefined()
  })
})
