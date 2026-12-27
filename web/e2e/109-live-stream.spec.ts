// Playwright test 109 (slice 3 plan, section 6; ruling 14): a page's live
// mark follows one multi-workspace stream, event.stream. The board opens it
// after its one brief read and an agent's write reaches the card through it,
// with no long-poll; the Dashboard's stream carries addressed_to=me and Decide's
// decision.*. When the stream fails twice the board keeps event.list's
// long-poll, live, and the write still arrives.
import type { Page, Request } from '@playwright/test'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { card, expect, test } from './support/fixtures'

/** The page's reads of the feed: the streams and event.list's reads, with their waits (the clock banner's own read left out). */
function feedReads(page: Page) {
  const streams: URL[] = []
  const lists: URL[] = []
  page.on('request', (r: Request) => {
    const u = new URL(r.url())
    if (u.pathname === '/v1/events/stream') streams.push(u)
    else if (u.pathname === '/v1/events' && !u.searchParams.getAll('types').includes('clock.jumped')) lists.push(u)
  })
  return { streams, lists, polls: () => lists.filter((u) => u.searchParams.get('wait') === '25') }
}

/** impl-1 on PA, and the first backlog card it will rename. */
async function agentAndCard(lead: Parameters<typeof agentOn>[0]) {
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer')
  const board = (await lead.call('GET', '/v1/workspaces/PA/board')).body
  const first: { key: string; version: number } = board.columns.find((c: { state: string }) => c.state === 'backlog').cards[0]
  const rename = async (title: string) => want(await impl.session.call('PATCH', `/v1/tickets/${first.key}`, { expected_version: first.version, title }), 200, 'ticket.update')
  return { impl, key: first.key, rename }
}

test('@desktop the board follows one stream from its sequence; the Dashboard’s and Decide’s carry their filters @webkit', async ({ leadPage: page, lead }) => {
  const reads = feedReads(page)
  const { impl, key, rename } = await agentAndCard(lead.web)
  const mark = page.getByTestId('live-mark')

  await page.goto('/w/PA/board')
  await expect(page.getByTestId('board')).toBeVisible()
  await expect(mark).toHaveAttribute('data-state', 'live')
  await expect.poll(() => reads.streams.length).toBe(1)
  // From the brief read's cursor map, which holds every workspace of the viewer's, each place with its event's mark.
  expect(reads.streams[0].searchParams.get('after')).toMatch(/(^|,)PA:\d+-[0-9a-f]{8}(,|$)/)

  await rename('Checkout flow: renamed through the stream')
  await expect(card(page, key)).toContainText('Checkout flow: renamed through the stream', { timeout: 2000 })
  await expect(mark).toHaveAttribute('data-state', 'live')
  // The write came through the stream: one stream, one brief read before it, and no long-poll.
  expect(reads.streams).toHaveLength(1)
  expect(reads.lists.map((u) => u.searchParams.get('wait'))).toEqual(['0'])

  await page.goto('/')
  await expect(mark).toHaveAttribute('data-state', 'live')
  await expect.poll(() => reads.streams.length).toBe(2)
  expect(reads.streams[1].searchParams.get('addressed_to')).toBe('me')

  await raise(impl.session, { question: 'Streamed: which applies first, the code or the gift card?' })
  await page.goto('/decide')
  await expect(mark).toHaveAttribute('data-state', 'live')
  await expect.poll(() => reads.streams.length).toBe(3)
  expect(reads.streams[2].searchParams.getAll('types')).toEqual(['decision.*'])
  expect(reads.polls()).toHaveLength(0)
})

test('@desktop when the stream fails twice, the board keeps event.list’s long-poll and is live', async ({ leadPage: page, lead }) => {
  const reads = feedReads(page)
  await page.route('**/v1/events/stream**', (route) => route.abort('connectionreset'))
  const { key, rename } = await agentAndCard(lead.web)
  const mark = page.getByTestId('live-mark')

  await page.goto('/w/PA/board')
  await expect(page.getByTestId('board')).toBeVisible()
  // Two streams fail, each followed by a brief read; then the long-poll holds.
  await expect.poll(() => reads.polls().length, { timeout: 10_000 }).toBeGreaterThan(0)
  await expect(mark).toHaveAttribute('data-state', 'live')
  expect(reads.streams).toHaveLength(2)

  await rename('Checkout flow: renamed through the long-poll')
  await expect(card(page, key)).toContainText('Checkout flow: renamed through the long-poll', { timeout: 2000 })
  await expect(mark).toHaveAttribute('data-state', 'live')
  expect(reads.streams).toHaveLength(2)
})

// BAT-303: the server ends the stream with a 404 for PB at its next read, 15 s
// after the last at most; the page opens another from PA's own place.
test('@desktop another workspace of the viewer’s archived: the board stays live, and shows a change made after it', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const reads = feedReads(page)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'lead' }), 201, 'workspace.create')
  const { key, rename } = await agentAndCard(lead.web)
  const mark = page.getByTestId('live-mark')

  await page.goto('/w/PA/board')
  await expect(mark).toHaveAttribute('data-state', 'live')
  await expect.poll(() => reads.streams.length).toBe(1)
  expect(reads.streams[0].searchParams.get('after')).toContain('PB:')

  want(await lead.web.call('POST', '/v1/workspaces/PB/archive', {}), 200, 'workspace.archive')
  await expect.poll(() => reads.streams.length, { timeout: 25_000 }).toBe(2)
  // The viewer's other workspace, BASIC, has its place here too, before PA's or after it.
  expect(reads.streams[1].searchParams.get('after')).toMatch(/(^|,)PA:\d+/)
  expect(reads.streams[1].searchParams.get('after')).not.toContain('PB:')

  await rename('Checkout flow: renamed after the archive')
  await expect(card(page, key)).toContainText('Checkout flow: renamed after the archive', { timeout: 2000 })
  await expect(mark).toHaveAttribute('data-state', 'live')
})
