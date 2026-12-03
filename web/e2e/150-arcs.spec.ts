// Playwright spec 150-arcs (arcs plan section 7's a01, B2-G7): the Arcs
// page, /w/PA/arcs, as docs/design/arcs/arcs.html draws it. Full: Now in
// rank order with the loose-work row, Next, Paused with the arc inside it,
// Later with the plan waiting on lead, an agent's idea apart, the release
// line, Capacity's places and Every arc in the focus's order, with its
// filters. Empty: a workspace with no arc. Refused: a member at none reads
// the page without Change focus…, at propose has it, and at edit sees a
// waiting focus proposal's banner, which reads its may_approve (R281).
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { rewrite } from './support/rewrite'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { propose } from './support/approve'
import { arcsWorld, changeFocus, child, expect44, focusBody, focusOf, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'

const keys = (page: Page, lane: string) => page.getByTestId(lane).locator('[data-testid^="arc-row"]').evaluateAll((els) => els.map((e) => e.getAttribute('data-key') ?? e.getAttribute('data-testid')))

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).include('main').analyze()).violations).toEqual([])
}

/** The member's session, with its arcs level set by lead (member.update). */
async function memberAt(lead: WebClient, handle: string, arcs: 'none' | 'propose' | 'edit'): Promise<WebClient> {
  const web = await humanOn(lead, 'PA', handle, 'member')
  if (arcs !== 'none') {
    const m = want(await lead.call('GET', `/v1/workspaces/PA/members/${handle}`), 200, 'member.get')
    want(await lead.call('PATCH', `/v1/workspaces/PA/members/${handle}`, { expected_version: m.member.version, arcs }), 200, 'member.update arcs')
  }
  return web
}

test('full: the lanes in the focus order, the loose row, Paused with its arc inside, Later, agents ideas apart and Every arc', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('arcs-page')).toBeVisible()
  await expect(page.getByTestId('lane-now').getByTestId('arc-row')).toHaveCount(1)

  // Now: the checkout arc first, then the loose-work row at its place.
  expect(await keys(page, 'lane-now')).toEqual([w.checkout, 'arc-row-loose'])
  expect(await keys(page, 'lane-next')).toEqual([w.gifts])
  // Paused: the search arc, the smaller arc inside it.
  expect(await keys(page, 'lane-paused')).toEqual([w.search, w.searchSmall])
  await expect(page.getByTestId('lane-paused').getByTestId('arc-finishing')).toContainText('impl-2 finishes its step')
  // Capacity: impl-1 and plan-2 (shaping) at work, impl-2 finishing; plan-1 released its claim after each plan.
  await expect(page.getByTestId('arcs-capacity')).toHaveAttribute('aria-label', '2 at work, 1 finishing, 3 free, of 6 places')
  await expect(page.getByTestId('arcs-agents')).toContainText('2 at work, 1 of them shaping')

  // What the server gives, drawn as arcs.html draws it: Live; the rollup's
  // every category; the loose row's count; the paused arc's Hold and its
  // ready work held; the planner shaping in Agents now with how long; the
  // plan line from its items; the versions from focus.get's history.
  await expect(page.getByTestId('live-mark')).toHaveText('Live')
  const nowRow = page.getByTestId('lane-now').locator(`[data-key="${w.checkout}"]`)
  await expect(nowRow.getByTestId('arc-progress').locator('li')).toHaveText(['1 done', '1 in progress', '1 in review', '2 ready, 1 blocked', '1 in backlog'])
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const looseCards = board.columns.filter((c: any) => c.category === 'ready').flatMap((c: any) => c.cards ?? []).filter((c: any) => !c.arc && !c.paused && !c.holder)
  // The world's own ready ticket and the three loose ones seeded here.
  expect(looseCards.map((c: any) => c.key)).toEqual(expect.arrayContaining(w.loose))
  await expect(page.getByTestId('arc-loose-ready')).toHaveText(`${looseCards.length} ready, by their own priority`)
  const pausedRow = page.getByTestId('lane-paused').locator(`[data-key="${w.search}"]`)
  await expect(pausedRow.getByTestId('arc-paused')).toHaveText('Paused · Hold')
  // Its ready ticket and the smaller arc inside it, held with it.
  await expect(pausedRow.getByTestId('arc-progress')).toContainText('2 ready, held')
  const planner = page.getByTestId('arcs-agents').locator(`[data-key="${w.shaping}"]`)
  await expect(planner).toContainText('plan-2')
  await expect(planner).toContainText(`Shaping ${w.shaping} Order history export · Later`)
  await expect(planner.getByTestId('arcs-agent-for')).toHaveText(/^(under 1 min|\d+ min)$/)
  await expect(page.getByTestId('arcs-agent-for')).toHaveCount(3)
  // Each held ticket's link is its whole row, 44 pixels or more (R279, B-S4).
  await expect44(page.getByTestId('arcs-agent-row').locator('a'))
  // Who may change it: the people at an arcs level and the agents, from their connections (R279, B-S3).
  await expect(page.getByTestId('arcs-who')).toContainText('lead changes the focus')
  await expect(page.getByTestId('arcs-who')).toContainText('projects · propose onlyplan-1, plan-2 propose changes')
  await expect(page.getByTestId('lane-later').locator(`[data-key="${w.invoices}"]`).getByTestId('arc-plan-line')).toHaveText('Planned by plan-1: 3 steps, no ticket yet.')
  // Two approvals into Now and the change above: three versions, the newest first.
  await expect(page.getByTestId('arcs-version')).toHaveCount(3)
  await expect(page.getByTestId('arcs-version').first()).toContainText('Version 3 · lead')
  // Later: the invoices arc, its plan waiting on lead.
  expect(await keys(page, 'lane-later')).toContain(w.invoices)
  const later = page.getByTestId('lane-later').locator(`[data-key="${w.invoices}"]`)
  await expect(later.getByTestId('arc-owes')).toHaveText('Plan waits on you')
  // An agent's idea is listed apart, not in Later.
  expect(await keys(page, 'lane-later')).not.toContain(w.idea)
  await expect(page.getByTestId('arcs-agent-ideas')).toContainText('Receipts by text message')
  await expect(page.getByTestId('arcs-release')).toContainText('Spring release')
  await expect(page.getByTestId('arcs-capacity')).toHaveAttribute('aria-label', /of 6 places/)

  // Every arc: the focus's order first, the closed last; Dropped filters.
  const every = page.getByTestId('arcs-every')
  const order = await every.getByTestId('every-row').evaluateAll((els) => els.map((e) => e.getAttribute('data-key')))
  expect(order.slice(0, 2)).toEqual([w.checkout, w.gifts])
  expect(order.at(-1)).toBe(w.dropped)
  await expect(every.locator(`[data-key="${w.invoices}"]`)).toContainText('3 planned')
  await every.getByTestId('arcs-filter').getByRole('radio', { name: /Dropped/ }).click()
  await expect(every.getByTestId('every-row')).toHaveCount(1)
  await every.getByTestId('arcs-filter').getByRole('radio', { name: /All/ }).click()
  await every.getByLabel('Filter projects').fill('typo')
  await expect(every.getByTestId('every-row')).toHaveCount(2)
  await axe(page)
})

test('empty: a workspace with no arc says so, and its loose work is all of Now', async ({ leadPage: page }) => {
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('arcs-page')).toBeVisible()
  await expect(page.getByTestId('arcs-none')).toContainText('No projects yet')
  expect(await keys(page, 'lane-now')).toEqual(['arc-row-loose'])
  await expect(page.getByTestId('arcs-change-focus')).toBeVisible()
  await axe(page)
})

test('refused: a member at none reads the page without Change focus…; at propose has it; at edit sees a waiting focus proposal', async ({ browser, baton, lead }) => {
  test.setTimeout(90_000)
  const arc = await newArc(lead.web, 'Checkout that takes gift cards')
  const open = async (web: WebClient) => {
    const ctx = await browser.newContext({ baseURL: baton.url, viewport: test.info().project.use.viewport ?? undefined })
    await ctx.addCookies([web.browserCookie(baton.url)])
    const p = await ctx.newPage()
    await p.goto('/w/PA/arcs')
    await expect(p.getByTestId('arcs-page')).toBeVisible()
    return p
  }

  // At none: config.get, focus.get and the ticket reads are a viewer's, so the page reads as anyone's.
  const none = await open(await memberAt(lead.web, 'sam', 'none'))
  await expect(none.getByTestId('arcs-every').getByTestId('every-row')).toHaveCount(1)
  await expect(none.getByTestId('arcs-change-focus')).toHaveCount(0)
  await expect(none.getByTestId('arcs-new')).toBeVisible()
  await axe(none)

  const prop = await open(await memberAt(lead.web, 'pat', 'propose'))
  await expect(prop.getByTestId('arcs-change-focus')).toBeVisible()
  await expect(prop.getByTestId('arcs-proposal')).toHaveCount(0)
  // Below edit, the idea in Later has no Shape this (R347).
  await expect(prop.getByTestId('lane-later').locator(`[data-key="${arc}"]`)).toBeVisible()
  await prop.waitForTimeout(1_000)
  await expect(prop.getByTestId('arc-shape')).toHaveCount(0)

  // A planner at propose proposes a focus with the arc in Next: an editor sees it waiting.
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  const f = await focusOf(lead.web)
  await propose(planner.session, 'PA', 'focus.change', { expected_version: f.version, ...focusBody(f), next: [{ arc }] }, { ws: 'PA' }, 'The phone app needs gift cards next.')
  const edit = await open(await memberAt(lead.web, 'eve', 'edit'))
  // Its title is the change, as the proposal's page heads it; its line, the proposer's reason (R279, B-S2).
  await expect(edit.getByTestId('arcs-proposal-head')).toHaveText(`plan-1 proposes ${arc} Checkout that takes gift cards to Next`)
  await expect(edit.getByTestId('arcs-proposal')).toContainText('The phone app needs gift cards next. Nothing changes until you approve it.')
  await expect(edit.getByTestId('arcs-proposal-review')).toBeVisible()
  await axe(edit)

  // R281: the banner reads the proposal's may_approve, never the arcs level. At edit, proposal.list's row less may_approve draws none.
  const ctx = await browser.newContext({ baseURL: baton.url, viewport: test.info().project.use.viewport ?? undefined })
  await ctx.addCookies([(await memberAt(lead.web, 'ivy', 'edit')).browserCookie(baton.url)])
  const ivy = await ctx.newPage()
  let stripped = 0
  await ivy.route((u) => u.pathname === '/v1/proposals', (route) =>
    rewrite(route, (json) => {
      for (const p of json.proposals) if (p.may_approve === true && delete p.may_approve) stripped++
    }),
  )
  await ivy.goto('/w/PA/arcs')
  await expect(ivy.getByTestId('arcs-page')).toBeVisible()
  await expect.poll(() => stripped).toBeGreaterThan(0)
  await ivy.waitForTimeout(1_000)
  await expect(ivy.getByTestId('arcs-proposal')).toHaveCount(0)
  await ctx.close()
})

test('ideas (R347): an agent’s idea in its quiet list and lead’s own idea in Later each carry Shape this, which hands it to a planner at once', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const theirs = await newArc(planner.session, 'Receipts by text message')
  const mine = await newArc(lead.web, 'Saved carts')
  const state = async (k: string) => want(await lead.web.call('GET', `/v1/tickets/${k}`), 200, 'ticket.get').ticket.state
  await page.goto('/w/PA/arcs')
  const ideas = page.getByTestId('arcs-agent-ideas')
  await expect(ideas.getByTestId('arc-idea')).toHaveCount(1)
  await expect(ideas.locator(`[data-key="${theirs}"]`)).toContainText('Receipts by text message, from plan-1')
  const row = page.getByTestId('lane-later').locator(`[data-key="${mine}"]`)
  await expect(row.getByRole('link')).toHaveAttribute('href', `/t/${mine}`)
  await axe(page)
  // The row's body, not only its title, opens the arc: its corner, then its key.
  await row.click({ position: { x: 8, y: 8 } })
  await expect(page).toHaveURL(new RegExp(`/t/${mine}$`))
  await page.goBack()
  // A click at a point lands only inside the screen: the key is scrolled to first.
  await row.getByText(mine, { exact: true }).scrollIntoViewIfNeeded()
  const key = await row.getByText(mine, { exact: true }).boundingBox()
  await page.mouse.click(key!.x + key!.width / 2, key!.y + key!.height / 2)
  await expect(page).toHaveURL(new RegExp(`/t/${mine}$`))
  await page.goBack()
  // A screen reader hears which arc each Shape this sends.
  await ideas.getByRole('button', { name: `Shape this: ${theirs}` }).click()
  await expect(page.getByText(`${theirs} waits for a planner.`)).toBeVisible()
  await expect(ideas).toHaveCount(0)
  expect(await state(theirs)).toBe('to-shape')
  await row.getByRole('button', { name: `Shape this: ${mine}` }).click()
  await expect(page.getByText(`${mine} waits for a planner.`)).toBeVisible()
  await expect(page.getByTestId('lane-later').getByTestId('arc-shape')).toHaveCount(0)
  expect(await state(mine)).toBe('to-shape')
})

test('an arc under a task under a paused arc is inside that pause in Paused, in its Every arc row, in New arc’s Inside line and on its own page (review c43, review-46a F3)', async ({ leadPage: page, lead }) => {
  const w = await arcsWorld(lead.web)
  const task = await child(lead.web, w.search, 'Index last year’s receipts')
  const under = await newArc(lead.web, 'Search old receipts by amount', { parent: task })
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('lane-paused').getByTestId('arc-row-inside').filter({ hasText: under })).toHaveCount(1)
  await expect(page.getByTestId('arcs-every').locator(`[data-testid="every-row"][data-key="${under}"]`)).toContainText(`Paused · with ${w.search}`)
  await page.goto(`/w/PA/arcs/new?parent=${under}`)
  await expect(page.getByTestId('na-place')).toContainText(`Inside ${under}: Paused · with ${w.search}`)
  // Its own page walks past the task as well: the place line and the side's Position.
  await page.goto(`/t/${under}`)
  await expect(page.getByTestId('arc-place')).toContainText(`Paused · with ${w.search}`)
  // Focus is folded under the plan, one click away (d15c).
  await page.locator('[data-testid="fold-chip"][data-fold="focus"]').click()
  await expect(page.getByTestId('arc-position')).toHaveText(`Paused · with ${w.search}`)
})

test('an arc inside an arc the focus lists goes with it (R412): inside a pause’s exception, in Next under the pause, in Now, in Next; in its lane under that arc, Every arc, its page, Position and Then put it in', async ({ leadPage: page, lead }) => {
  test.setTimeout(300_000)
  const w = await arcsWorld(lead.web)
  const kept =await newArc(lead.web, 'Kept running', { parent: w.search })
  const a = await newArc(lead.web, 'Inside the exception', { parent: kept })
  const nextUnder = await newArc(lead.web, 'In Next under the pause', { parent: w.search })
  const b = await newArc(lead.web, 'Inside the Next arc', { parent: nextUnder })
  const c = await newArc(lead.web, 'Inside a Now arc', { parent: w.checkout })
  const cards = await newArc(lead.web, 'Gift cards')
  const d = await newArc(lead.web, 'Inside a Next arc with no pause', { parent: cards })
  await changeFocus(lead.web, (f) => ({ ...f, next: [...f.next, { arc: nextUnder }, { arc: cards }], paused: f.paused.map((p: { arc: string }) => (p.arc === w.search ? { ...p, except: [kept] } : p)) }))
  for (const k of [a, b, c]) await shape(lead.web, w.planner, k, ['One step'])
  const cases = [
    { k: a, with: kept, lane: 'lane-paused', words: `Now · with ${kept}`, row: `Runs with ${kept}` },
    { k: b, with: nextUnder, lane: 'lane-next', words: `Next · with ${nextUnder}`, row: `Waits with ${nextUnder}` },
    { k: c, with: w.checkout, lane: 'lane-now', words: `Now · with ${w.checkout}`, row: `Runs with ${w.checkout}` },
    { k: d, with: cards, lane: 'lane-next', words: `Next · with ${cards}`, row: `Waits with ${cards}` },
  ]
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('arcs-every')).toBeVisible()
  const keys = (lane: string) => page.getByTestId(lane).locator('[data-testid^="arc-row"]').evaluateAll((els) => els.map((e) => e.getAttribute('data-key')))
  // Soft, so a run that fails says which of the four cases fail and where.
  for (const x of cases) {
    // Under the arc it goes with, in that arc's lane; never in Later or among a pause's rows, which Change focus reads.
    const row = page.getByTestId(x.lane).locator(`[data-testid="arc-row-with"][data-key="${x.k}"]`)
    await expect.soft(row, `${x.k}'s row in ${x.lane}`).toContainText(`part of ${x.with}`)
    await expect.soft(row, `${x.k}'s row in ${x.lane}`).toContainText(x.row)
    const lane = await keys(x.lane)
    expect.soft(lane.indexOf(x.k), `${x.k} right after ${x.with} in ${x.lane}: ${lane}`).toBe(lane.indexOf(x.with) + 1)
    await expect.soft(page.getByTestId('lane-later').locator(`[data-key="${x.k}"]`), `${x.k} in Later`).toHaveCount(0)
    await expect.soft(page.locator(`[data-testid="arc-row-inside"][data-key="${x.k}"]`), `${x.k} among a pause's rows`).toHaveCount(0)
    const every = page.getByTestId('arcs-every').locator(`[data-testid="every-row"][data-key="${x.k}"]`)
    await expect.soft(every, `${x.k} in Every project`).toContainText(x.words)
    await expect.soft(every, `${x.k} in Every project`).toContainText(`part of ${x.with}`)
  }
  await page.goto('/w/PA/arcs/focus')
  await expect(page.getByTestId('fc-row-inside').first()).toBeVisible()
  await expect(page.locator(`[data-testid="fc-row-inside"][data-key="${a}"]`)).toHaveCount(0)
  // Its Later lane lists it, to rank on its own, naming the arc it goes with, and its rule says so.
  await expect.soft(page.getByTestId('fc-lane-later').locator(`[data-testid="fc-row"][data-key="${a}"]`), `${a} in Change focus's Later`).toContainText(`part of ${kept}`)
  await expect.soft(page.getByTestId('fc-lane-later'), 'Later’s rule').toContainText('Only planner work runs here, except in a project part of one the focus lists: it goes with that project.')
  for (const x of cases) {
    await page.goto(`/t/${x.k}`)
    await expect.soft(page.getByTestId('arc-place'), `${x.k}'s place`).toContainText(x.words)
    // Focus is folded under the plan, and When you approve under the call, each one click away (d15c).
    await page.locator('[data-testid="fold-chip"][data-fold="focus"]').click()
    await expect.soft(page.getByTestId('arc-position'), `${x.k}'s Position`).toHaveText(x.words)
    if (x.k === d) continue
    // Then put it in leaves it with its arc, and says agents are offered its tickets while that arc is in Now.
    await page.getByTestId('arc-what-approving').click()
    const when = page.getByTestId('arc-when')
    await expect.soft(when.locator('[data-place="leave"]'), `${x.k}'s leave chip`).toHaveText(`Leave with ${x.with}`)
    await expect.soft(when.locator('[data-place="leave"]'), `${x.k}'s leave chip`).toHaveAttribute('aria-checked', 'true')
    await expect.soft(when, `${x.k}'s offered line`).toContainText(`Agents are offered the tickets only while ${x.with} is in Now, top first.`)
    // Put in Next on its own instead, its tickets wait for it in Now, not for the arc it goes with.
    await when.locator('[data-place="next"]').click()
    await expect.soft(when, `${x.k}'s offered line once put in Next`).toContainText(`Agents are offered the tickets only while ${x.k} is in Now, top first.`)
  }
})
