// readArcs (BAT-245): a project that waits for approval is read with its
// approval's part, which names the person it waits on; no other project is.
import { expect, it, vi } from 'vitest'
import { readArcs } from './data'

const asked = vi.hoisted(() => [] as string[])
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
  api: {
    GET: async (path: string, o: { params: { path: { key?: string }; query?: { view?: string } } }) => {
      const key = o.params.path.key ?? ''
      if (path === '/v1/tickets/{key}') asked.push(`${key} ${o.params.query?.view ?? 'plain'}`)
      const approval = key === 'PA-2' ? { owed_by: { party: 'lead' }, asked_by: 'coord-1' } : key === 'PA-3' ? { owed_by: { party: 'arcs_approvers' } } : undefined
      return {
        data: path.endsWith('/config')
          ? { config: { arc_type: 'arc' }, arc_workflow_effective: { states: [{ name: 'plan-review', category: 'review', approvers: 'arcs' }, { name: 'active', category: 'active' }] } }
          : path.endsWith('/tickets')
            ? { tickets: [{ key: 'PA-1', state: 'active' }, { key: 'PA-2', state: 'plan-review' }, { key: 'PA-3', state: 'plan-review' }], as_of_seq: 1 }
            : path === '/v1/tickets/{key}'
              ? { ticket: { key, changed: {} }, current: o.params.query?.view === 'current' ? { approval } : undefined }
              : { items: [] },
      }
    },
  },
}))

it('names the person a plan waits on, and none where everyone who may approve it is asked', async () => {
  const r = await readArcs('PA')
  expect(r.arcs.map((a) => [a.key, a.waitsOn])).toEqual([
    ['PA-1', undefined],
    ['PA-2', 'lead'],
    ['PA-3', undefined],
  ])
  expect(asked.filter((a) => a.startsWith('PA-')).sort()).toEqual(['PA-1 plain', 'PA-2 current', 'PA-3 current'])
})
