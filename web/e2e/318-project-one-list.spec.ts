// Playwright spec 318 (BAT-293): a project's own page reads its tickets in
// one list, however many they are, and in one again after an event; it asks
// for no ticket by itself. What it shows of each comes with that list: who
// filed one added after the plan and on which host, whose agent one is
// assigned to, and why one was closed. A read again that fails leaves the
// plan on the page.
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { child, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { moveTo } from './support/needs'
import { expect, test } from './support/fixtures'

/** The page's lists of tickets, and its reads of one ticket or its parts but the project's own, since it was last asked; and how many reads of any kind. */
function reads(page: Page, arc: string) {
  let lists: string[] = []
  let alone: string[] = []
  let all = 0
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (r.method() !== 'GET' || !u.pathname.startsWith('/v1/') || u.pathname === '/v1/events') return
    all++
    if (u.pathname === '/v1/workspaces/PA/tickets') lists.push(u.pathname + u.search)
    else if (/^\/v1\/tickets\/PA-\d+$/.test(u.pathname) && !u.pathname.endsWith(`/${arc}`)) alone.push(u.pathname)
  })
  return () => {
    const was = { lists, alone, all }
    lists = []
    alone = []
    all = 0
    return was
  }
}
const listOf = (arc: string) => `/v1/workspaces/PA/tickets?parent=${arc}&with=child&limit=200`

/** A project being built: tickets on its one step, the first assigned to impl-1, the second closed, and one impl-1 filed on no step. */
async function project(web: WebClient, tickets: number) {
  const planner = await agentOn(web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const impl = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer')
  const arc = await newArc(web, 'Checkout that takes gift cards')
  await shape(web, planner, arc, ['Totals for gift cards'])
  const step = want(await web.call('GET', `/v1/tickets/${arc}/items`), 200, 'item.list').items[0].id as string
  want(await move(web, arc, 'building', { place: 'now:1' }), 200, 'approve plan')
  const on: string[] = []
  for (let i = 0; i < tickets; i++)
    on.push(want(await web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: `Gift card part ${i + 1}`, parent: arc, summary: { goal: 'The total is right.' }, fields: { from_item: step }, idempotency_key: `318-${i}`, ...(i ? {} : { assignees: ['impl-1'] }) }), 201, 'ticket.create').ticket.key)
  await moveTo(web, on[1]!, 'wont-fix', { fields: { wont_fix_reason: 'The till rounds it.' } })
  const filed = await child(impl.session, arc, 'Gift card emails')
  return { arc, on, filed }
}

test('a project’s page reads its tickets in one list, and again in one after an event', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(180_000)
  const { arc, on, filed } = await project(lead.web, 40)
  const since = reads(page, arc)
  await page.goto(`/t/${arc}`)
  const plan = page.getByTestId('arc-plan')
  await expect(plan.locator(`[data-key="${on[39]}"]`)).toBeVisible()
  await expect(plan.locator(`[data-key="${on[0]}"]`).getByRole('img', { name: 'Assigned to impl-1, lead’s agent; nobody holds it' })).toBeVisible()
  await expect(plan.getByTestId('arc-added').locator(`[data-key="${filed}"]`).getByTestId('arc-added-by')).toContainText('Added by impl-1 on box-a')
  await plan.getByTestId('arc-closed-fold').click()
  await expect(plan.getByTestId('arc-closed-why')).toHaveText('The till rounds it.')
  await expect(page.getByTestId('arc-live')).toHaveText('Live')
  const first = since()
  info.annotations.push({ type: 'reads', description: `opened: ${first.all}, lists ${first.lists.length}` })
  console.log(`opening a project of 41 tickets: ${first.all} reads, ${first.lists.length} lists of tickets, ${first.alone.length} of one ticket`)
  expect(first.alone).toEqual([])
  expect(first.lists).toEqual([listOf(arc)])

  const more = await child(lead.web, arc, 'Gift card refunds')
  await expect(plan.locator(`[data-key="${more}"]`)).toBeVisible()
  const again = since()
  console.log(`after an event: ${again.all} reads, ${again.lists.length} lists of tickets, ${again.alone.length} of one ticket`)
  expect(again.alone).toEqual([])
  expect(again.lists.length).toBeGreaterThan(0)
  expect(again.lists.filter((u) => u !== listOf(arc))).toEqual([])
})

test('a read of a project’s tickets that fails leaves the plan read before on its page, with Try again', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const { arc, on } = await project(lead.web, 3)
  await page.goto(`/t/${arc}`)
  const plan = page.getByTestId('arc-plan')
  await expect(plan.locator(`[data-key="${on[2]}"]`)).toBeVisible()
  await expect(page.getByTestId('arc-live')).toHaveText('Live')

  const list = (u: URL) => u.pathname === '/v1/workspaces/PA/tickets' && u.searchParams.get('with') === 'child'
  await page.route(list, (r) => r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'Internal Server Error', status: 500, code: 'internal', detail: 'The list could not be read.', retryable: true }) }))
  const more = await child(lead.web, arc, 'Gift card refunds')
  const notice = page.getByText('The plan and its tickets could not be read again. The page shows what was read before.')
  await expect(notice).toBeVisible()
  await expect(plan.locator(`[data-key="${on[2]}"]`)).toBeVisible()

  await page.unroute(list)
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(plan.locator(`[data-key="${more}"]`)).toBeVisible()
  await expect(notice).toHaveCount(0)
})
