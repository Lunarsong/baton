// readArcs (BAT-293): the Projects page asks for every project once, however
// many there are and whatever they wait on, since an open page does so again
// a second after each event. The one list's rows carry what a project's own
// read says of it: its whole title, its parent and the nearest arc above it,
// which is past a parent that is a task (review 44, N2), its rollup, what
// changed since the viewer looked, the person its approval waits on, none
// where everyone who may approve it is asked (BAT-245), and its plan's count.
import { expect, it, vi } from 'vitest'
import { readArcs } from './data'

const asked = vi.hoisted(() => [] as string[])
const rollup = (n: number) => ({ states: { ready: n }, last_at: 7 })
const rows = [
  { key: 'PA-30', title: 'Checkout redesign for disc…', truncated: true, state: 'active', category: 'active', project: { title: 'Checkout redesign for discount codes', changed_at: 5, rollup: rollup(2), since_seen: { count: 1, keys: ['PA-31'], since_seq: 3 } } },
  { key: 'PA-72', title: 'Gift cards', state: 'plan-review', category: 'review', arc: 'PA-30', holder: 'other', project: { parent: 'PA-71', changed_at: 6, rollup: rollup(0), approval_owed_by: 'lead', plan: { tickets: 3, steps: 2, without_ticket: 1, by: 'plan-1' } } },
  { key: 'PA-80', title: 'Search', state: 'checking', category: 'review', project: { changed_at: 4, rollup: rollup(1), approval_owed_by: 'arcs_approvers' } },
]
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
  api: {
    GET: async (path: string, o: { params: { query?: Record<string, unknown> } }) => {
      asked.push(`${path} ${JSON.stringify(o.params.query ?? {})}`)
      return {
        data: path.endsWith('/config')
          ? { config: { arc_type: 'arc' }, arc_workflow_effective: { states: [{ name: 'active', category: 'active' }, { name: 'plan-review', category: 'review', approvers: 'arcs' }, { name: 'checking', category: 'review', approvers: 'arcs' }] } }
          : { tickets: rows, as_of_seq: 9 },
      }
    },
  },
}))

it('reads every project in one request beside the config', async () => {
  const r = await readArcs('PA')
  expect(asked).toEqual(['/v1/workspaces/{ws}/config {}', '/v1/workspaces/{ws}/tickets {"type":"arc","with":"project","limit":200}'])
  expect(r.asOf).toBe(9)
  expect(r.arcs).toMatchObject([
    { key: 'PA-30', title: 'Checkout redesign for discount codes', parent: undefined, above: undefined, changedAt: 5, rollup: rollup(2), waitsOn: undefined, plan: undefined, since: { count: 1, keys: ['PA-31'] } },
    { key: 'PA-72', title: 'Gift cards', parent: 'PA-71', above: 'PA-30', changedAt: 6, rollup: rollup(0), approval: 'plan', waitsOn: 'lead', held: true, plan: { tickets: 3, steps: 2, none: 1, by: 'plan-1' } },
    { key: 'PA-80', title: 'Search', changedAt: 4, rollup: rollup(1), approval: 'outcome', waitsOn: undefined, plan: undefined },
  ])
})
