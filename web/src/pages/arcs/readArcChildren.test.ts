// readArcChildren (BAT-293): a project's page asks for all of its tickets in
// one list, page after page, and for none by itself, since an open page does
// so again a second after each event. Each row carries what the ticket's own
// read says of it that the page shows.
import { expect, it, vi } from 'vitest'
import { readArcChildren } from './data'

const asked = vi.hoisted(() => [] as string[])
const pages = [
  {
    tickets: [
      { key: 'PA-31', title: 'Count the discount', type: 'task', state: 'in-review', category: 'review', assignees: ['impl-1', 'lead'], created_by: { handle: 'impl-1', kind: 'agent', host_label: 'box-k' }, step: 1, item: 'i_1', child: { created_at: 5, assignee_responsible: { 'impl-1': ['sam'] } } },
      { key: 'PA-32', title: 'Fax the receipt', type: 'task', state: 'wont-fix', category: 'closed', created_by: { handle: 'lead', kind: 'human' }, child: { created_at: 6, fields: { wont_fix_reason: 'Nobody owns a fax.' } } },
    ],
    next_cursor: 'more',
  },
  { tickets: [{ key: 'PA-33', title: 'Gift cards', type: 'arc', state: 'idea', category: 'backlog', child: { created_at: 7, tickets: 0 } }] },
]
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
  api: {
    GET: async (path: string, o: { params: { query?: { cursor?: string } } }) => {
      asked.push(`${path} ${JSON.stringify(o.params.query ?? {})}`)
      return { data: pages[o.params.query?.cursor ? 1 : 0] }
    },
  },
}))

it('reads a project’s tickets in one list, and no ticket by itself', async () => {
  const kids = await readArcChildren('PA', 'PA-30')
  expect(asked).toEqual(['', ',"cursor":"more"'].map((c) => `/v1/workspaces/{ws}/tickets {"parent":"PA-30","with":"child","limit":200${c}}`))
  expect(kids).toEqual([
    { key: 'PA-31', title: 'Count the discount', state: 'in-review', category: 'review', fromItem: 'i_1', createdBy: 'impl-1 on box-k', createdAt: 5, type: 'task', assignees: ['impl-1', 'lead'], assigneeHumans: { 'impl-1': ['sam'] } },
    { key: 'PA-32', title: 'Fax the receipt', state: 'wont-fix', category: 'closed', createdBy: 'lead', createdAt: 6, type: 'task', closedFields: { wont_fix_reason: 'Nobody owns a fax.' } },
    { key: 'PA-33', title: 'Gift cards', state: 'idea', category: 'backlog', createdBy: 'someone', createdAt: 7, type: 'arc', tickets: 0 },
  ])
})
