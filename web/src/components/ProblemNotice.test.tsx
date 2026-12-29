// @vitest-environment jsdom
// A refusal a person meets where a project is placed: what happened and what
// to do in the web's words, and none of the API's (focus.change, now_max).
import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it } from 'vitest'
import { ApiError } from '../api/client'
import { ProblemNotice } from './ProblemNotice'

it('says a place the focus refused in a person’s words', () => {
  const violations = [{ code: 'too_many_in_now', field: 'now', count: 4, limit: 3, detail: 'Now holds 4 arcs; now_max is 3. Fix: move 1 to Next, or raise now_max.' }]
  const error = new ApiError({ type: 'about:blank', title: 'Focus invalid', status: 422, code: 'focus_invalid', detail: 'Placing PA-1 at now #2 (at least 1) leaves the focus with 1 problem.', fix: 'Make room with focus.change, or send the move with another place.', violations, retryable: false })
  const host = document.createElement('div')
  host.innerHTML = renderToStaticMarkup(<ProblemNotice error={error} />)
  expect([...host.querySelectorAll('p, li')].map((x) => x.textContent!.trim())).toEqual([
    'Placing PA-1 in Now, at place 2, leaves the focus with 1 problem.',
    'Now would hold 4 projects; it takes at most 3. Take 1 out of Now, or raise “Projects in Now, at most” in Change focus.',
    'Make room in Change focus, or choose another place.',
  ])
})

it('says a second problem beside it, each a sentence of its own', () => {
  const violations = [
    { code: 'too_many_in_now', field: 'now', count: 4, limit: 3, detail: 'Now holds 4 arcs; now_max is 3. Fix: move 1 to Next, or raise now_max.' },
    { code: 'minimums_over_capacity', field: 'now', count: 7, limit: 6, detail: "Now's arcs keep at least 7 agents between them; the capacity is 6. Fix: lower at least on an arc in Now." },
    { code: 'at_least_over_at_most', field: 'now[1].at_least', detail: 'PA-3 keeps at least 3 agents but takes at most 2. Fix: lower at least or raise at most.' },
  ]
  const error = new ApiError({ type: 'about:blank', title: 'Focus invalid', status: 422, code: 'focus_invalid', detail: 'Placing PA-1 at now #2 (at least 1) leaves the focus with 3 problems.', fix: '', violations, retryable: false })
  const host = document.createElement('div')
  host.innerHTML = renderToStaticMarkup(<ProblemNotice error={error} />)
  expect([...host.querySelectorAll('p, li')].map((x) => x.textContent!.trim())).toEqual([
    'Placing PA-1 in Now, at place 2, leaves the focus with 3 problems.',
    'Now would hold 4 projects; it takes at most 3. Take 1 out of Now, or raise “Projects in Now, at most” in Change focus.',
    'Now\'s projects keep at least 7 agents between them; the capacity is 6. Fix: lower at least on a project in Now.',
    'PA-3 keeps at least 3 agents but takes at most 2. Fix: lower at least or raise at most.',
  ])
})
