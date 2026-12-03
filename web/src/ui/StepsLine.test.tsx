// StepsLine (R465; d17b C4): the type word leads the steps or the state.
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { SEGMENTS_MAX, StepsLine, stepsWords } from './StepsLine'

const html = (el: React.ReactElement) => renderToStaticMarkup(el)
const text = (el: React.ReactElement) => html(el).replace(/<[^>]+>/g, '')
const count = (s: string, what: RegExp) => (s.match(what) ?? []).length

describe('StepsLine', () => {
  it('leads a project’s steps with its word: a segment for each step, the done ones on', () => {
    const h = html(<StepsLine word="Project" steps={{ done: 2, total: 8 }} />)
    expect(text(<StepsLine word="Project" steps={{ done: 2, total: 8 }} />)).toBe('Project · 2 of 8 steps done')
    expect(count(h, /<i class="[^"]*seg/g)).toBe(8)
    expect(count(h, /<i class="[^"]*seg[^"]* [^"]*on/g)).toBe(2)
    expect(h).toContain('aria-hidden="true"')
  })

  it('says a ticket’s state after its type, with no bar', () => {
    const h = html(<StepsLine word="Task" state="in-progress" />)
    expect(text(<StepsLine word="Task" state="in-progress" />)).toBe('Task · in-progress')
    expect(h).not.toContain('data-bar')
  })

  it('is shorter on a card or a row: no "done"', () => {
    expect(text(<StepsLine word="Effort" steps={{ done: 1, total: 5 }} size="small" />)).toBe('Effort · 1 of 5 steps')
  })

  it('draws a long plan as one track, and a plan with no step as words alone', () => {
    const long = html(<StepsLine word="Project" steps={{ done: 15, total: 30 }} />)
    expect(long).toContain('data-bar="track"')
    expect(long).toContain('width:50%')
    expect(count(html(<StepsLine word="Project" steps={{ done: 0, total: SEGMENTS_MAX }} />), /<i /g)).toBe(SEGMENTS_MAX)
    const none = html(<StepsLine word="Project" steps={{ done: 0, total: 0 }} />)
    expect(none).not.toContain('data-bar')
    expect(text(<StepsLine word="Project" steps={{ done: 0, total: 0 }} />)).toBe('Project · no steps yet')
  })

  it('words one step in the singular and never counts past the plan', () => {
    expect(stepsWords({ done: 1, total: 1 })).toBe('1 of 1 step done')
    expect(text(<StepsLine word="Effort" steps={{ done: 9, total: 3 }} />)).toBe('Effort · 3 of 3 steps done')
  })
})
