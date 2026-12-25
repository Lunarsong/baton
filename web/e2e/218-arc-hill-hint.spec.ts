// Playwright test 218 (R410, BAT-D99 C): an arc's state says what it waits
// on. The Arcs page and the arc page say "Waiting on answers" and "Only
// building left", each with its mark; hovering over the words shows why
// (the Arcs page, which reads no plan items, says "part of the plan"), and on
// a phone a tap on the words shows it without opening the arc, whose title
// stays the row's link. Every arc puts the words on a line under the state.
// And what changed since you looked: opening the arc page sets the person's
// marker; the Arcs page then says "N changed since you looked" beside the
// state, whose hover or tap lists the keys and their states, in place of
// "Changed <time> ago"; the arc page says the same in its head and marks each
// changed ticket, and once looked at, it counts only newer changes. A
// ticket whose newest change is the person's own is not counted.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type AgentSession, type WebClient } from './support/api'
import { child, expect44, heldChild, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { addWait } from './support/needs'
import { append, key } from './support/ticket'

test.use({ demo: false })

async function fromItem(lead: WebClient, arc: string, item: string, title: string): Promise<string> {
  return want(await lead.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title, priority: 'normal', parent: arc, fields: { from_item: item }, summary: { goal: `${title}, as the customer expects.` }, idempotency_key: key('from') }), 201, 'ticket.create from an item').ticket.key as string
}

/**
 * Checkout in Now 1, building: impl-1 holds its first ticket, and its second
 * (made from item 2) waits on lead, so it waits on answers. Search in Now 2,
 * building, one ticket held: only building is left.
 */
async function world(web: WebClient): Promise<{ checkout: string; search: string; held: string; waits: string; impl: AgentSession }> {
  want(await web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const planner = await agentOn(web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const impl = await agentOn(web, 'PA', 'impl-1', 'box-a', 'implementer')
  const checkout = await newArc(web, 'Checkout that takes gift cards')
  await shape(web, planner, checkout, ['Totals for gift cards', 'Receipts list the gift card'])
  want(await move(web, checkout, 'building', { place: 'now:1' }), 200, 'approve checkout into Now 1')
  const items = want(await web.call('GET', `/v1/tickets/${checkout}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string }[]
  const held = await heldChild(web, impl, checkout, 'Gift card totals')
  const waits = await fromItem(web, checkout, items[1]!.id, 'Gift card line on the receipt')
  await addWait(impl.session, waits, { kind: 'actor', target: 'lead', reason: 'which card pays first' })
  const search = await newArc(web, 'Search that forgives typos')
  await shape(web, planner, search, ['Rank exact matches first'])
  want(await move(web, search, 'building', { place: 'now:2' }), 200, 'approve search into Now 2')
  await heldChild(web, impl, search, 'Rank exact matches first')
  return { checkout, search, held, waits, impl }
}

const nowRow = (page: Page, k: string) => page.getByTestId('lane-now').locator(`[data-testid="arc-row"][data-key="${k}"]`)

type Box = { x: number; y: number; width: number; height: number }
/** Two tap targets apart: neither overlaps the other (half a pixel of rounding allowed). */
async function apart(a: ReturnType<Page['locator']>, b: ReturnType<Page['locator']>): Promise<boolean> {
  const p = (await a.boundingBox()) as Box
  const q = (await b.boundingBox()) as Box
  return p.y + p.height <= q.y + 0.5 || q.y + q.height <= p.y + 0.5 || p.x + p.width <= q.x + 0.5 || q.x + q.width <= p.x + 0.5
}

test('the hill says Waiting on answers or Only building left, and its words show why, by hover or by a tap that opens nothing', async ({ lead, leadPage: page, isMobile }) => {
  const w = await world(lead.web)
  await page.goto('/w/PA/arcs')
  const checkout = nowRow(page, w.checkout)
  const words = checkout.getByTestId('arc-hill')
  await expect(words).toHaveText('Waiting on answers')
  await expect(words.locator('svg')).toHaveCount(1)
  await expect(nowRow(page, w.search).getByTestId('arc-hill')).toHaveText('Only building left')
  await expect(page.locator('main')).not.toContainText(/uphill|downhill/i)

  // The reason: by hover at a desk, by a tap on a phone, which leaves the page where it is.
  const why = `${w.waits} waits on you, so part of the plan is still being worked out.`
  if (isMobile) {
    await expect44(words)
    await words.tap()
  } else await words.hover()
  await expect(checkout.getByTestId('arc-hill-tip')).toHaveText(why)
  await expect(checkout.getByRole('tooltip')).toBeVisible()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  if (isMobile) {
    await words.tap()
    await expect(checkout.getByTestId('arc-hill-tip')).toHaveCount(0)
  }
  // The title is the row's link.
  await expect(checkout.getByRole('link', { name: 'Checkout that takes gift cards' })).toHaveAttribute('href', `/t/${w.checkout}`)

  // Every arc: the words on a line under the state, with their mark.
  const every = page.getByTestId('arcs-every').locator(`[data-testid="every-row"][data-key="${w.checkout}"]`)
  const state = every.locator('[data-testid="arc-hill"]')
  await expect(state).toHaveText('Waiting on answers')
  await expect(state.locator('svg')).toHaveCount(1)
  const chip = await every.locator('span').filter({ hasText: /^Building$/ }).first().boundingBox()
  // The words' mark, not the button: on a phone the button's 44-pixel target reaches above its line.
  const under = await state.locator('svg').boundingBox()
  expect(under!.y).toBeGreaterThanOrEqual(chip!.y + chip!.height - 1)
  // Its reason by a tap, a key or a screen reader, as the other rows': the words are a button that opens nothing, and the title is the row's link.
  const everyWords = every.getByRole('button', { name: 'Waiting on answers' })
  if (isMobile) {
    await expect44(everyWords)
    await everyWords.tap()
  } else await everyWords.focus()
  await expect(everyWords).toHaveAttribute('aria-describedby', /.+/)
  await expect(every.getByTestId('arc-hill-tip')).toHaveText(why)
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  await expect(every.getByRole('link', { name: 'Checkout that takes gift cards' })).toHaveAttribute('href', `/t/${w.checkout}`)
  await page.keyboard.press('Escape')

  // The arc page: the head's words with the reason by its plan item; How it is going says the words, its line the reason.
  await checkout.getByRole('link', { name: 'Checkout that takes gift cards' }).click()
  await expect(page).toHaveURL(new RegExp(`/t/${w.checkout}$`))
  const head = page.getByTestId('arc-strip').getByTestId('arc-hill')
  await expect(head).toHaveText('Waiting on answers')
  // The plan has loaded, which moves the head, once the line names its item.
  await expect(page.getByTestId('arc-going').getByTestId('arc-hill')).toHaveText('Waiting on answers')
  await expect(page.getByTestId('arc-going').getByTestId('arc-hill-reason')).toHaveText(`${w.waits} waits on you, so part of item 2 is still being worked out.`)
  if (isMobile) await head.tap()
  else await head.hover()
  await expect(page.getByTestId('arc-strip').getByTestId('arc-hill-tip')).toHaveText(`${w.waits} waits on you, so part of item 2 is still being worked out.`)
})

test('what changed since you looked: the count beside the state and its list, the arc page’s changed marks, and a look that moves the marker', async ({ lead, leadPage: page, isMobile }) => {
  const w = await world(lead.web)
  const extra = await child(lead.web, w.checkout, 'Gift card balance in the order email')
  // Lead's first look at Checkout sets the marker: nothing is counted before a first look.
  const looked = page.waitForResponse((r) => r.url().endsWith('/v1/read-markers') && r.request().method() === 'POST')
  await page.goto(`/t/${w.checkout}`)
  const first = await looked
  expect(first.status()).toBe(200)
  expect(first.request().postDataJSON()).toMatchObject({ scope: 'ticket', workspace: 'PA', ticket: w.checkout })
  await expect(page.getByTestId('arc-strip').getByTestId('arc-since')).toHaveCount(0)
  await expect(page.getByTestId('arc-child-changed')).toHaveCount(0)

  // Since then: dev-1 readied a ticket, impl-1 wrote on the one it holds, and lead wrote on a third (lead's own change, not counted).
  const dev = await humanOn(lead.web, 'PA', 'dev-1', 'member')
  want(await move(dev, extra, 'ready'), 200, 'extra to ready')
  await append(w.impl.session, w.held, { type: 'status', body: 'Totals add up with two cards.' })
  await append(lead.web, w.waits, { type: 'note', body: 'The gift card pays first.' })

  // The Arcs page: Checkout says what changed since the look; Search, never looked at, says when it changed.
  await page.goto('/w/PA/arcs')
  const since = nowRow(page, w.checkout).getByTestId('arc-since')
  await expect(since).toHaveText('2 changed since you looked')
  await expect(nowRow(page, w.checkout).getByTestId('arc-recent')).toHaveCount(0)
  await expect(nowRow(page, w.search).getByTestId('arc-recent')).toHaveText(/^Changed (just now|\d+ min ago)$/)
  await expect(nowRow(page, w.search).getByTestId('arc-since')).toHaveCount(0)
  if (isMobile) {
    await expect44(since)
    // The words' 44-pixel target and the hint's, wrapped under them, do not overlap.
    expect(await apart(nowRow(page, w.checkout).getByTestId('arc-hill'), since)).toBe(true)
    await since.tap()
  } else await since.hover()
  await expect(nowRow(page, w.checkout).getByTestId('arc-since-tip')).toHaveText(`${w.held} in progress · ${extra} ready`)
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)

  // The arc page: the same count in the head, a changed mark on each of the two, Last change counting its tickets.
  const second = page.waitForResponse((r) => r.url().endsWith('/v1/read-markers') && r.request().method() === 'POST')
  await page.goto(`/t/${w.checkout}`)
  await second
  const strip = page.getByTestId('arc-strip')
  await expect(strip.getByTestId('arc-since')).toHaveText('2 changed since you looked')
  if (isMobile) expect(await apart(strip.getByTestId('arc-hill'), strip.getByTestId('arc-since'))).toBe(true)
  const plan = page.getByTestId('arc-plan')
  await expect(plan.locator(`[data-testid="arc-child"][data-key="${w.held}"]`).getByTestId('arc-child-changed')).toHaveText('changed')
  await expect(plan.locator(`[data-testid="arc-child"][data-key="${extra}"]`).getByTestId('arc-child-changed')).toHaveText('changed')
  await expect(plan.locator(`[data-testid="arc-child"][data-key="${w.waits}"]`).getByTestId('arc-child-changed')).toHaveCount(0)
  await expect(strip.getByTestId('arc-last-change')).toHaveText(/^Last change (just now|\d+ min ago)$/)

  // The look moved the marker: read again, nothing is new, so the head says when it changed, and so does the Arcs page.
  await page.reload()
  await expect(strip.getByTestId('arc-hill')).toBeVisible()
  await expect(strip.getByTestId('arc-since')).toHaveCount(0)
  await expect(strip.getByTestId('arc-recent')).toHaveText(/^Changed (just now|\d+ min ago)$/)
  await expect(page.getByTestId('arc-child-changed')).toHaveCount(0)
  await page.goto('/w/PA/arcs')
  await expect(nowRow(page, w.checkout).getByTestId('arc-recent')).toHaveText(/^Changed (just now|\d+ min ago)$/)
  await expect(nowRow(page, w.checkout).getByTestId('arc-since')).toHaveCount(0)
})
