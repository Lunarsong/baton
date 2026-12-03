// readArcs (review 44, N2): an arc under tickets that aren't arcs gets the
// nearest arc above them as its above, the walk the Arcs page's lanes and
// the arc page's countsIn take, as the claim check's does (ticket/arcs.go,
// Above). PA-30 and PA-72 are arcs; PA-71 and PA-70 are tasks between them.
import { expect, it, vi } from 'vitest'
import { readArcs } from './data'

const parent: Record<string, string | undefined> = { 'PA-72': 'PA-71', 'PA-71': 'PA-70', 'PA-70': 'PA-30' }
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
  api: {
    GET: async (path: string, o: { params: { path: { key?: string } } }) => ({
      data: path.endsWith('/config')
        ? { config: { arc_type: 'arc' }, arc_workflow_effective: { states: [{ name: 'active', category: 'active' }] } }
        : path.endsWith('/tickets')
          ? { tickets: [{ key: 'PA-30', state: 'active' }, { key: 'PA-72', state: 'active' }], as_of_seq: 1 }
          : { ticket: { key: o.params.path.key, parent: parent[o.params.path.key!], changed: {} } },
    }),
  },
}))

it('gives an arc under tasks the nearest arc above them, and an arc with no parent none', async () => {
  const r = await readArcs('PA')
  expect(r.arcs.map((a) => [a.key, a.parent, a.above])).toEqual([
    ['PA-30', undefined, undefined],
    ['PA-72', 'PA-71', 'PA-30'],
  ])
})
