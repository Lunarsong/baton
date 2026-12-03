import { describe, expect, it } from 'vitest'
import { ACTIONS, actionEdit, actionForKey, applyEdit, BLOCK_ACTIONS, INLINE_ACTIONS, lineSpan, onlyAdds, runAction, type ActionId, type TextState } from './editor'

/** The text an action makes from a state, and the state after it. */
function press(action: ActionId, s: TextState) {
  const { edit, applied } = runAction(action, s)
  return { text: applyEdit(s.text, edit), sel: [edit.start, edit.end], applied }
}

/** A text with its selection marked by [ and ] (or | for a caret). */
function at(marked: string): TextState {
  if (marked.includes('|')) {
    const i = marked.indexOf('|')
    return { text: marked.replace('|', ''), start: i, end: i }
  }
  const a = marked.indexOf('[[')
  const b = marked.indexOf(']]')
  return { text: marked.replace('[[', '').replace(']]', ''), start: a, end: b - 2 }
}

/** The text with the selection after an edit marked as at() reads it. */
function shown(text: string, sel: number[]): string {
  if (sel[0] === sel[1]) return text.slice(0, sel[0]) + '|' + text.slice(sel[0])
  return text.slice(0, sel[0]) + '[[' + text.slice(sel[0], sel[1]) + ']]' + text.slice(sel[1])
}

describe('actionEdit', () => {
  const cases: [ActionId, string, string][] = [
    ['bold', 'make [[this]] loud', 'make **[[this]]** loud'],
    ['bold', 'empty |here', 'empty **|**here'],
    ['bold', 'keep[[ space ]]out', 'keep **[[space]]** out'],
    ['italic', 'a [[word]]', 'a _[[word]]_'],
    ['code', 'run [[go test]] now', 'run `[[go test]]` now'],
    ['code', 'a [[x `y` z]] b', 'a ``[[x `y` z]]`` b'],
    ['code', '[[`tick]]', '`` [[`tick]] ``'],
    ['link', 'see [[the run]]', 'see [the run]([[url]])'],
    ['link', 'see |', 'see []([[url]])'],
    ['heading', 'Title|', '### Title|'],
    ['bullet', '[[one\ntwo]]', '[[- one\n- two]]'],
    ['bullet', '[[one\n\ntwo]]', '[[- one\n\n- two]]'],
    ['number', '[[one\ntwo\nthree]]', '[[1. one\n2. two\n3. three]]'],
    ['task', 'x\n[[buy milk]]', 'x\n[[- [ ] buy milk]]'],
    ['quote', '[[a\n\nb]]', '[[> a\n>\n> b]]'],
    ['quote', 'line one\nli|ne two', 'line one\n> li|ne two'],
    ['codeblock', '[[go test ./...]]', '```\n[[go test ./...]]\n```'],
    ['codeblock', '|', '```\n|\n```'],
    ['codeblock', '[[```\nx\n```]]', '````\n[[```\nx\n```]]\n````'],
  ]
  for (const [a, before, after] of cases) {
    it(`${a}: ${JSON.stringify(before)}`, () => {
      const p = press(a, at(before))
      expect(shown(p.text, p.sel)).toBe(after)
    })
  }

  it('marks the lines a selection touches, not the one it ends at the start of', () => {
    expect(lineSpan('ab\ncd\nef', 1, 6)).toEqual({ from: 0, to: 5 })
    expect(lineSpan('\nab', 0, 0)).toEqual({ from: 0, to: 0 })
    expect(lineSpan('ab\ncd', 4, 4)).toEqual({ from: 3, to: 5 })
  })

  it('names each action, with the shortcuts Cmd or Ctrl and B, I and K', () => {
    expect(actionForKey('b')).toBe('bold')
    expect(actionForKey('I')).toBe('italic')
    expect(actionForKey('k')).toBe('link')
    expect(actionForKey('x')).toBeUndefined()
    expect(BLOCK_ACTIONS.every((a) => ACTIONS[a].label)).toBe(true)
    expect(INLINE_ACTIONS).toEqual(['bold', 'italic', 'code', 'link'])
  })
})

/** A small seeded generator, so a failure names the text it failed on. */
function rng(seed: number) {
  let x = seed >>> 0 || 1
  return () => {
    x ^= x << 13
    x ^= x >>> 17
    x ^= x << 5
    return (x >>> 0) / 4294967296
  }
}

// Hostile text: combining marks, CRLF, U+200B, an emoji with a skin tone,
// quotes, markup, the marks the actions insert, and blank lines.
const pieces = ['a', 'word', ' ', '  ', '\n', '\n\n', '\r\n', 'é', '​', '👍🏽', '“q”', '<b>', '**', '_', '`', '```', '[x]', '](', '- ', '1. ', '> ', '#', 'é', '日本', '\t']

function sample(r: () => number): TextState {
  const n = Math.floor(r() * 12)
  let text = ''
  for (let i = 0; i < n; i++) text += pieces[Math.floor(r() * pieces.length)]
  const a = Math.floor(r() * (text.length + 1))
  const b = Math.floor(r() * (text.length + 1))
  return { text, start: Math.min(a, b), end: Math.max(a, b) }
}

describe('runAction (ui_editor_insert_only)', () => {
  it('only ever inserts: every character of the text is kept, in order', () => {
    const r = rng(7)
    for (let i = 0; i < 3000; i++) {
      const s = sample(r)
      for (const a of BLOCK_ACTIONS) {
        const after = applyEdit(s.text, actionEdit(a, s))
        if (!onlyAdds(after, s.text) || after.length <= s.text.length) throw new Error(`${a} on ${JSON.stringify(s)} made ${JSON.stringify(after)}`)
      }
    }
  })

  it('keeps the white space at the ends of a selection where it was, outside the marks', () => {
    expect(press('bold', at('x[[ two words ]]y')).text).toBe('x **two words** y')
  })

  it('pressing the action again removes exactly its own marks: the text is back byte for byte', () => {
    const r = rng(11)
    for (let i = 0; i < 3000; i++) {
      const s = sample(r)
      for (const a of BLOCK_ACTIONS) {
        const first = runAction(a, s)
        const mid: TextState = first.applied!.after
        const second = runAction(a, mid, first.applied)
        expect(second.applied).toBeUndefined()
        const back = applyEdit(mid.text, second.edit)
        if (back !== s.text || second.edit.start !== s.start || second.edit.end !== s.end) throw new Error(`${a} twice on ${JSON.stringify(s)} gave ${JSON.stringify(back)}`)
        // What the second press removed, it had inserted: nothing else.
        if (!onlyAdds(mid.text, back)) throw new Error(`${a}'s second press changed ${JSON.stringify(mid.text)} to ${JSON.stringify(back)}`)
      }
    }
  })

  it('never takes away marks the user typed: a press on them adds its own', () => {
    expect(press('bold', at('**[[typed]]**')).text).toBe('****typed****')
    expect(press('italic', at('_[[typed]]_')).text).toBe('__typed__')
    expect(press('code', at('`[[typed]]`')).text).toBe('``typed``')
  })

  it('a press after the text or the selection moved applies again rather than undoing', () => {
    const s = at('a [[b]] c')
    const first = runAction('bold', s)
    const moved = { ...first.applied!.after, start: 0, end: 0 }
    const again = runAction('bold', moved, first.applied)
    expect(applyEdit(moved.text, again.edit)).toBe('****a **b** c')
    const otherAction = runAction('italic', first.applied!.after, first.applied)
    expect(applyEdit(first.applied!.after.text, otherAction.edit)).toBe('a **_b_** c')
  })
})
