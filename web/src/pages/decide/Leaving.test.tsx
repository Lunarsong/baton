// What a decision's card says of a blocked ticket's move: the state it waits
// to leave, by its name, a project's by its own workflow's.
import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it, vi } from 'vitest'
import { Leaving } from './DecisionCard'

const state = (name: string, label: string) => ({ name, label, category: 'active' })
vi.mock('../../api/queries', async (orig) => ({
  ...((await orig()) as object),
  useConfig: (ws: string) => ({
    data: ws === 'PA' ? { config: { workflow: { states: [state('backlog', 'Backlog')] } }, arc_workflow_effective: { states: [state('plan-review', 'Plan review')] } } : undefined,
  }),
}))

it.each([
  ['PA-1', 'backlog', ' leaving Backlog'],
  ['PA-2', 'plan-review', ' leaving Plan review'],
  ['PB-1', 'plan-review', ' leaving plan-review'], // its settings not read yet
])('%s waits to leave %s', (ticket, from, words) => {
  expect(renderToStaticMarkup(<Leaving ticket={ticket} state={from} />)).toBe(words)
})
