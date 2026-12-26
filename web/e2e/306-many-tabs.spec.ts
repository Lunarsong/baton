// Playwright test 306 (BAT-279): however many Baton tabs are open, each one
// gets its updates. The server holds four waiting reads for one sign-in, so a
// tab out of sight gives its own up (lib/heldReads.ts) and reads on when it is
// looked at, and a page in sight that is refused one reads every few seconds
// and stays live.
//
// Playwright's pages all count as in sight, whichever is in front, so the
// tests hide and show them by hand: they set document.visibilityState and send
// visibilitychange, as a browser does when another tab comes to the front.
// The ten seconds a tab holds on after it is hidden pass on Playwright's
// clock, which is one for every page of the context.
import type { BrowserContext, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { newArc } from './support/arcs'
import { decision, raise } from './support/decision'
import { card, expect, test } from './support/fixtures'
import { goalTicket, version } from './support/needs'

/** The page's held reads now open, and every feed read the server refused with 429. */
function watchFeeds(context: BrowserContext) {
  const held = new Map<Page, Set<unknown>>()
  const refused: string[] = []
  context.on('request', (r) => {
    const u = new URL(r.url())
    const wait = u.searchParams.get('wait')
    if (!u.pathname.startsWith('/v1/') || !(u.pathname === '/v1/events/stream' || (u.pathname.endsWith('/events') && wait !== null && wait !== '0'))) return
    const p = r.frame().page()
    if (!held.has(p)) held.set(p, new Set())
    held.get(p)!.add(r)
    const done = () => held.get(p)!.delete(r)
    p.on('requestfinished', (x) => x === r && done())
    p.on('requestfailed', (x) => x === r && done())
  })
  context.on('response', (r) => {
    if (r.status() === 429) refused.push(new URL(r.url()).pathname)
  })
  return { held: (p: Page) => held.get(p)?.size ?? 0, refused }
}

/** Puts the page out of sight, or back in it, as the browser would. */
async function sight(page: Page, state: 'hidden' | 'visible') {
  await page.evaluate((s) => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => s })
    document.dispatchEvent(new Event('visibilitychange'))
  }, state)
}

/** Keeps every state the page's live mark says from now on; the function returned reads them. */
async function marks(page: Page): Promise<() => Promise<string[]>> {
  await page.evaluate(() => {
    const said = ((window as unknown as { said: string[] }).said = [] as string[])
    const note = () => {
      const s = document.querySelector('[data-testid="live-mark"], [data-testid="ticket-live"], [data-testid="arc-live"]')?.getAttribute('data-state')
      if (s && said.at(-1) !== s) said.push(s)
    }
    note()
    new MutationObserver(note).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-state'] })
  })
  return () => page.evaluate(() => (window as unknown as { said: string[] }).said)
}

const mark = (page: Page) => page.getByTestId(/^(live-mark|ticket-live|arc-live)$/).first()

/** A ticket, a project and an agent; what the agent's changes are, and the six kinds of page with what each shows of them. */
async function world(lead: Parameters<typeof agentOn>[0]) {
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer')
  const ticket = await goalTicket(lead, 'Round the cap down')
  const project = await newArc(lead, 'Order history export')
  const change = async (n: number) => {
    want(await impl.session.call('PATCH', `/v1/tickets/${ticket}`, { expected_version: await version(lead, ticket), title: `Round the cap down, change ${n}` }), 200, 'ticket.update')
    want(await impl.session.call('PATCH', `/v1/tickets/${project}`, { expected_version: await version(lead, project), title: `Order history export, change ${n}` }), 200, 'ticket.update project')
    await raise(impl.session, { question: `Change ${n}: which applies first, the code or the gift card?` })
  }
  // Decide has its own page, with its own feed, once a decision waits.
  await raise(impl.session, { question: 'Which export does the customer get?' })
  const kinds: { name: string; path: string; shows: (p: Page, n: number) => Promise<void> }[] = [
    { name: 'board', path: '/w/PA/board', shows: (p, n) => expect(card(p, ticket)).toContainText(`change ${n}`, { timeout: 8_000 }) },
    { name: 'Dashboard', path: '/', shows: (p, n) => expect(p.getByTestId('needs-row').filter({ hasText: `Change ${n}:` })).toBeVisible({ timeout: 8_000 }) },
    { name: 'ticket', path: `/t/${ticket}`, shows: (p, n) => expect(p.getByTestId('ticket-title')).toContainText(`change ${n}`, { timeout: 8_000 }) },
    { name: 'projects', path: '/w/PA/arcs', shows: (p, n) => expect(p.getByText(`Order history export, change ${n}`).first()).toBeVisible({ timeout: 8_000 }) },
    { name: 'project', path: `/t/${project}`, shows: (p, n) => expect(p.getByTestId('ticket-title')).toContainText(`change ${n}`, { timeout: 8_000 }) },
    { name: 'Decide', path: '/decide', shows: (p, n) => expect(p.getByText(`Change ${n}:`).first()).toBeVisible({ timeout: 8_000 }) },
  ]
  return { change, kinds, impl, ticket }
}

test('@desktop six tabs of one browser: each shows an agent’s change once it is looked at, and none is refused @webkit', async ({ leadPage, context, lead }) => {
  test.setTimeout(120_000)
  const feeds = watchFeeds(context)
  const { change, kinds } = await world(lead.web)
  await leadPage.clock.install()

  // Each opened in turn, as a person opens tabs: the one before goes out of sight.
  const tabs: { page: Page; said: () => Promise<string[]> }[] = []
  for (const k of kinds) {
    const page = tabs.length === 0 ? leadPage : await context.newPage()
    await page.goto(k.path)
    await expect(mark(page), k.name).toHaveAttribute('data-state', 'live')
    await expect.poll(() => feeds.held(page), k.name).toBeGreaterThan(0)
    tabs.push({ page, said: await marks(page) })
    await sight(page, 'hidden')
    await page.clock.fastForward(10_000)
    await expect.poll(() => feeds.held(page), `${k.name} out of sight`).toBe(0)
  }

  await change(1)
  for (const [i, k] of kinds.entries()) {
    const t = tabs[i]
    await sight(t.page, 'visible')
    await k.shows(t.page, 1)
    await expect(mark(t.page), k.name).toHaveAttribute('data-state', 'live')
    await sight(t.page, 'hidden')
    await t.page.clock.fastForward(10_000)
    await expect.poll(() => feeds.held(t.page), `${k.name} out of sight again`).toBe(0)
  }

  // Four side by side, one held read each: all four hold one, and hear the next change.
  const four = tabs.slice(0, 4)
  for (const t of four) await sight(t.page, 'visible')
  for (const t of four) await expect.poll(() => feeds.held(t.page)).toBe(1)
  await change(2)
  for (const [i, t] of four.entries()) await kinds[i].shows(t.page, 2)

  expect(feeds.refused, 'no read was refused for the limit').toEqual([])
  for (const [i, t] of tabs.entries()) expect(await t.said(), kinds[i].name).toEqual(['live'])
})

test('@desktop five pages in sight, more than the server holds reads for: every one shows an agent’s change and says Live', async ({ leadPage, context, lead }) => {
  test.setTimeout(90_000)
  const feeds = watchFeeds(context)
  const { change, kinds } = await world(lead.web)
  const tabs: { page: Page; said: () => Promise<string[]> }[] = []
  for (const k of kinds.slice(0, 5)) {
    const page = tabs.length === 0 ? leadPage : await context.newPage()
    await page.goto(k.path)
    await expect(mark(page), k.name).toHaveAttribute('data-state', 'live')
    tabs.push({ page, said: await marks(page) })
  }
  // The server did refuse one: the pages in sight want more than it holds.
  await expect.poll(() => feeds.refused.length).toBeGreaterThan(0)
  await change(1)
  await Promise.all(tabs.map((t, i) => kinds[i].shows(t.page, 1)))
  for (const [i, t] of tabs.entries()) expect(await t.said(), kinds[i].name).toEqual(['live'])
})

test('@desktop a tab put away and looked at again keeps the words half written in it, and an answer held for its undo is sent, once', async ({ leadPage: ticketTab, context, lead }) => {
  test.setTimeout(90_000)
  const feeds = watchFeeds(context)
  const { change, kinds, impl, ticket } = await world(lead.web)
  const d = await raise(impl.session, { question: 'Which export is sent first?' })
  await ticketTab.clock.install()

  await ticketTab.goto(`/t/${ticket}`)
  const words = ticketTab.getByTestId('composer-inline').getByRole('textbox').first()
  await words.fill('Half a sentence about the cap')
  const answerTab = await context.newPage()
  await answerTab.goto(`/d/${d.key}`)
  await answerTab.getByTestId('decision-card').getByTestId('option').first().click()
  await answerTab.getByTestId('send').click()
  await expect(answerTab.getByTestId('undo')).toBeVisible()

  for (const p of [ticketTab, answerTab]) await sight(p, 'hidden')
  await ticketTab.clock.fastForward(10_000)
  for (const p of [ticketTab, answerTab]) await expect.poll(() => feeds.held(p)).toBe(0)
  await change(1)
  for (const p of [ticketTab, answerTab]) await sight(p, 'visible')

  await kinds[2].shows(ticketTab, 1)
  await expect(words).toHaveText('Half a sentence about the cap')
  await expect(words).toBeFocused()
  await expect(words).toBeInViewport()
  // Its ten seconds ran out while nobody looked, as its words said they would.
  await expect(answerTab.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await expect.poll(() => feeds.held(answerTab)).toBeGreaterThan(0)
  expect((await decision(lead.web, d.key)).answers).toHaveLength(1)
})
