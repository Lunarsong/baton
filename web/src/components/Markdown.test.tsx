// Round 2, R2-27: a person's markdown headings sit under the page's own
// sections; while clamped they are strong lines, as they are drawn.
import { describe, expect, it } from 'vitest'
import { shiftHeadings } from './Markdown'

describe('shiftHeadings', () => {
  it('moves the text’s highest heading to the base level, the rest keeping their steps, at most h6, words unchanged', () => {
    expect(shiftHeadings('<h1>Why</h1><h2>Steps</h2><h6>x</h6>', 3)).toBe('<h3 data-level="1">Why</h3><h4 data-level="2">Steps</h4><h6 data-level="6">x</h6>')
    // Round 3, R3-51: a text that starts at "##" is not pushed a level further down.
    expect(shiftHeadings('<h2>Steps</h2>', 4)).toBe('<h4 data-level="2">Steps</h4>')
    expect(shiftHeadings('<h2>Why</h2><h3>Steps</h3>', 3)).toBe('<h3 data-level="2">Why</h3><h4 data-level="3">Steps</h4>')
    expect(shiftHeadings('<p>No heading</p>', 3)).toBe('<p>No heading</p>')
  })
  it('draws a clamped text’s headings as strong lines', () => {
    expect(shiftHeadings('<h2>Steps</h2><p>&lt;h1&gt;</p>', 3, true)).toBe('<p><strong>Steps</strong></p><p>&lt;h1&gt;</p>')
  })
})
