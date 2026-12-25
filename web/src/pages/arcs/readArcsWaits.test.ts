// readArcs (BAT-245): a project that waits for approval is read with its
// waits, which name the person it waits on; no other project is. One whose
// view was cut for size gives up its rollup there, and is read once more.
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
      const viewed = o.params.query?.view === 'current'
      const current = { waits: { waits: [{ kind: 'approval', owed_by: key === 'PA-3' ? 'arcs_approvers' : 'lead' }] }, omitted: key === 'PA-4' ? { approval: 1, arc: 2 } : undefined }
      return {
        data: path.endsWith('/config')
          ? { config: { arc_type: 'arc' }, arc_workflow_effective: { states: [{ name: 'plan-review', category: 'review', approvers: 'arcs' }, { name: 'active', category: 'active' }] } }
          : path.endsWith('/tickets')
            ? { tickets: [{ key: 'PA-1', state: 'active' }, { key: 'PA-2', state: 'plan-review' }, { key: 'PA-3', state: 'plan-review' }, { key: 'PA-4', state: 'plan-review' }], as_of_seq: 1 }
            : path === '/v1/tickets/{key}'
              ? { ticket: { key, changed: {} }, current: viewed ? current : undefined, rollup: viewed && key === 'PA-4' ? undefined : { planned: 3 } }
              : { items: [] },
      }
    },
  },
}))

it('names the person a plan waits on, and none where everyone who may approve it is asked', async () => {
  const r = await readArcs('PA')
  expect(r.arcs.map((a) => [a.key, a.waitsOn, a.rollup])).toEqual([
    ['PA-1', undefined, { planned: 3 }],
    ['PA-2', 'lead', { planned: 3 }],
    ['PA-3', undefined, { planned: 3 }],
    ['PA-4', 'lead', { planned: 3 }],
  ])
  expect(asked.filter((a) => a.startsWith('PA-')).sort()).toEqual(['PA-1 plain', 'PA-2 current', 'PA-3 current', 'PA-4 current', 'PA-4 plain'])
})
