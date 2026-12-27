// readAgentsNow (BAT-293): who holds what, and for how long, comes with the
// board's cards, since an open page reads it again a second after each
// event: it asks for no card's snapshot but that of a card so full that the
// board left the hold's start out, and of a project held itself.
import { beforeEach, expect, it, vi } from 'vitest'
import { heldForWords } from '../../lib/arcs'
import { readAgentsNow } from './data'

const NOW = 1_791_540_000_000
const MIN = 60_000
const asked = vi.hoisted(() => [] as string[])
const net = vi.hoisted(() => ({ columns: [] as unknown[], claims: {} as Record<string, unknown> }))
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
  api: {
    GET: async (path: string, o: { params: { path: { key?: string } } }) => {
      const key = o.params.path.key
      asked.push(key ?? path)
      if (!key) return { data: { columns: net.columns } }
      if (!net.claims[key]) throw new Error('not read')
      return { data: { claim: net.claims[key] } }
    },
  },
}))

const card = (key: string, holder?: object, more: object = {}) => ({ key, title: `Part ${key}`, arc: 'PA-1', ...more, ...(holder ? { holder: { expires_at: NOW + 15 * MIN, lease_s: 1800, ...holder } } : {}) })
/** Each holding as the page says it: who, for how long, and on what. */
const words = async (arcs: { key: string; title: string }[] = []) =>
  (await readAgentsNow('PA', arcs)).holdings.map((h) => `${h.actor}${h.since === undefined ? '' : ` ${heldForWords(h.since, NOW)}`} ${h.shaping ? 'shaping ' : h.paused ? 'finishing ' : ''}${h.key}`)

beforeEach(() => {
  asked.length = 0
  net.columns = []
  net.claims = {}
})

it('says how long each card is held from the board alone', async () => {
  net.columns = [
    { category: 'ready', cards: [card('PA-9'), card('PA-10', undefined, { arc: undefined }), card('PA-11', undefined, { quiet: { since: 1, until: 2, actor: 'impl-3' } })] },
    {
      category: 'active',
      cards: [
        card('PA-5', { actor: 'lead', human: true, taken_at: NOW - 3 * 24 * 60 * MIN }),
        card('PA-6', { actor: 'impl-1', host_label: 'box-a', responsible: 'pat', taken_at: NOW - 120 * MIN }),
        card('PA-7', { actor: 'impl-1', taken_at: NOW - 50 * MIN, not_renewing: true }, { arc: undefined }),
        card('PA-8', { actor: 'impl-2', taken_at: NOW - 20_000 }, { arc: 'PA-2', paused: true }),
      ],
    },
  ]
  // An agent's first, one line for each ticket it holds; a card nobody holds, a quiet one among them, has none.
  expect(await words()).toEqual(['impl-1 2 h PA-6', 'impl-1 50 min PA-7', 'impl-2 under 1 min finishing PA-8', 'lead 3 days PA-5'])
  expect(asked).toEqual(['/v1/workspaces/{ws}/board'])

  const { holdings, looseReady, looseAgents } = await readAgentsNow('PA', [])
  expect(holdings[0]).toEqual({ key: 'PA-6', title: 'Part PA-6', actor: 'impl-1', human: false, since: NOW - 120 * MIN, arc: 'PA-1', host: 'box-a', responsible: 'pat', lease: { expiresAt: NOW + 15 * MIN, leaseS: 1800 } })
  expect([looseReady, looseAgents]).toEqual([1, 1])
})

it('asks for the snapshot of a card the board left the hold’s start out of, and says no time when it has none to say', async () => {
  net.columns = [{ category: 'active', cards: [card('PA-5', { actor: 'impl-1', taken_at: NOW - 50 * MIN }), card('PA-6', { actor: 'impl-2' }), card('PA-7', { actor: 'impl-3' }), card('PA-8', { actor: 'impl-4' })] }]
  net.claims = { 'PA-6': { active: { actor: 'impl-2', taken_at: NOW - 120 * MIN } }, 'PA-7': { last: { actor: 'impl-3', taken_at: NOW - 120 * MIN } } }
  // PA-7's hold ended between the two reads, and PA-8's snapshot could not be read.
  expect(await words()).toEqual(['impl-1 50 min PA-5', 'impl-2 2 h PA-6', 'impl-3 PA-7', 'impl-4 PA-8'])
  expect(asked).toEqual(['/v1/workspaces/{ws}/board', 'PA-6', 'PA-7', 'PA-8'])
})

it('asks who holds each project held itself, one request each', async () => {
  net.columns = [{ category: 'active', cards: [card('PA-5', { actor: 'impl-1', taken_at: NOW - 50 * MIN })] }]
  net.claims = { 'PA-3': { active: { actor: 'plan-1', taken_at: NOW - 120 * MIN } }, 'PA-4': { last: { actor: 'plan-2', taken_at: NOW - 120 * MIN } } }
  expect(await words([{ key: 'PA-3', title: 'Gift cards' }, { key: 'PA-4', title: 'Refunds' }])).toEqual(['impl-1 50 min PA-5', 'plan-1 2 h shaping PA-3'])
  expect(asked).toEqual(['/v1/workspaces/{ws}/board', 'PA-3', 'PA-4'])
})
