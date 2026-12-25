// @vitest-environment jsdom
// The Details panel's plan step (BAT-268): named with its project once the
// plan is read; a step that is in no plan above the ticket, as after a move
// to another project, is said in words, with no link to a plan it is not on.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { FromPlanLink } from './FromPlan'

vi.mock('./ItemsBlock', () => ({
  itemsKey: (k: string) => `items:${k}`,
  readItems: async () => ({ items: [{ id: 'i_1', text: 'Choose a layout', state: 'done', position: 1 }, { id: 'i_2', text: 'Print the labels', state: 'dropped', position: 2 }, { id: 'i_3', text: 'Say which card got what', state: 'open', position: 3 }] }),
}))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let done = () => {}
afterEach(() => done())

it.each([
  ['i_3', 'PA-7, step 2: Say which card got what', '/t/PA-7#plan'],
  ['i_2', 'PA-7, a dropped step: Print the labels', '/t/PA-7#plan'],
  ['i_9', 'A step of a project’s plan', undefined],
])('names step %s as "%s"', async (item, words, href) => {
  const host = document.createElement('div')
  const root = createRoot(host)
  done = () => act(() => root.unmount())
  await act(async () => root.render(<MemoryRouter><FromPlanLink from={{ arc: 'PA-7', item }} /></MemoryRouter>))
  expect(host.textContent).toBe(words)
  expect(host.querySelector('a')?.getAttribute('href')).toBe(href)
})
