// Playwright test 220 (R411, BAT-191): approving an arc places it, and an
// arc outside Now says why its tickets wait. An arc in no lane starts Then
// put it in at Now while Now has room, so Approve plan puts it there in the
// same move, and its leave chip says what leaving means. A building arc
// outside Now says so in its head, with Put it in Now (or Next while Now is
// full) at the arcs permission's edit level, Change focus… at propose level,
// and the words alone below that.
import { humanOn, want, agentOn, type WebClient } from './support/api'
import { changeFocus, focusOf, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'

test.use({ demo: false })

/** Checkout approved into Now 1; Gift wrap in Plan review; Refunds and Search approved with no place, so building in no lane. */
async function world(web: WebClient): Promise<{ checkout: string; wrap: string; refunds: string; search: string }> {
  want(await web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const planner = await agentOn(web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const checkout = await newArc(web, 'Checkout that takes gift cards')
  await shape(web, planner, checkout, ['Totals for gift cards'])
  want(await move(web, checkout, 'building', { place: 'now:1' }), 200, 'approve checkout into Now 1')
  const refunds = await newArc(web, 'Refunds to a gift card')
  await shape(web, planner, refunds, ['Refund to the card'])
  want(await move(web, refunds, 'building'), 200, 'approve refunds, placed nowhere')
  const search = await newArc(web, 'Search that forgives typos')
  await shape(web, planner, search, ['Fuzzy match on titles'])
  want(await move(web, search, 'building'), 200, 'approve search, placed nowhere')
  const wrap = await newArc(web, 'Gift wrap at checkout')
  await shape(web, planner, wrap, ['A wrap option on the payment step'])
  return { checkout, wrap, refunds, search }
}

test('approving an arc in no lane puts it in Now by default, its leave chip saying its tickets aren’t offered', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await world(lead.web)
  const version = (await focusOf(lead.web)).version as number
  await page.goto(`/t/${w.wrap}`)
  // When you approve is one click away, under the call (d15c).
  await page.getByTestId('arc-what-approving').click()
  const when = page.getByTestId('arc-when')
  await expect(when.getByRole('radio', { name: `Now after ${w.checkout}`, exact: true })).toHaveAttribute('aria-checked', 'true')
  const leave = when.locator('[data-place="leave"]')
  await expect(leave).toHaveText('Leave out of the focusits tickets aren’t offered')
  await expect(leave).toHaveAttribute('aria-checked', 'false')
  // In Plan review it is not yet building: no Not in Now line.
  await expect(page.getByTestId('arc-outside-now')).toHaveCount(0)
  await page.getByTestId('arc-approve').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText(`It goes into Now after ${w.checkout}, as focus version ${version + 1}.`)
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Building')
  await expect(page.getByTestId('arc-place')).toContainText('Now 2')
  await expect(page.getByTestId('arc-outside-now')).toHaveCount(0)
  const f = await focusOf(lead.web)
  expect(f.version).toBe(version + 1)
  expect((f.now as { arc: string }[]).map((r) => r.arc)).toEqual([w.checkout, w.wrap])
})

test('with Now full, approving an arc in no lane puts it in Next by default', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await world(lead.web)
  await changeFocus(lead.web, (b) => ({ ...b, now_max: 1 }))
  await page.goto(`/t/${w.wrap}`)
  // When you approve is one click away, under the call (d15c).
  await page.getByTestId('arc-what-approving').click()
  const when = page.getByTestId('arc-when')
  await expect(when.locator('[data-place="next"]')).toHaveAttribute('aria-checked', 'true')
  // Now can't take it: its chip says so and can't be picked, so the approval isn't refused focus_invalid.
  await expect(when.locator('[data-place="now"]')).toBeDisabled()
  await expect(when.locator('[data-place="now"]')).toContainText('is full (1 of 1)')
  await page.getByTestId('arc-approve').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText('It goes into Next')
  await page.getByTestId('arc-move-dialog').getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-place')).toContainText('Next')
  expect(((await focusOf(lead.web)).next as { arc: string }[]).map((r) => r.arc)).toEqual([w.wrap])
})

test('a building arc outside Now says so in its head: Put it in Now, then Next while Now is full, Change focus… at propose level, the words alone at none', async ({ leadPage: page, lead, baton, browser }, info) => {
  test.setTimeout(150_000)
  const w = await world(lead.web)
  const line = page.getByTestId('arc-outside-now')
  await page.goto(`/t/${w.refunds}`)
  await expect(line).toHaveText(/^Not in Now: agents aren’t offered its tickets until it is\.\s*Put it in Now$/)
  const before = (await focusOf(lead.web)).version as number
  await line.getByTestId('arc-outside-put').click()
  await expect(line).toHaveCount(0)
  await expect(page.getByTestId('arc-place')).toContainText('Now 2')
  const f = await focusOf(lead.web)
  expect(f.version).toBe(before + 1)
  expect((f.now as { arc: string }[]).map((r) => r.arc)).toEqual([w.checkout, w.refunds])

  // Now full: Put it in Next; once in Next, Change focus… picks what leaves Now.
  await changeFocus(lead.web, (b) => ({ ...b, now_max: 2 }))
  await page.goto(`/t/${w.search}`)
  await expect(line.getByTestId('arc-outside-put')).toHaveText('Put it in Next')
  await line.getByTestId('arc-outside-put').click()
  await expect(page.getByTestId('arc-place')).toContainText('Next')
  await expect(line.getByTestId('arc-outside-put')).toHaveCount(0)
  await expect(line.getByTestId('arc-outside-change')).toHaveAttribute('href', '/w/PA/arcs/focus')
  expect(((await focusOf(lead.web)).next as { arc: string }[]).map((r) => r.arc)).toEqual([w.search])

  // ria at propose gets Change focus…, as the Arcs page offers it; rob at none, the words alone.
  for (const [who, arcs] of [['ria', 'propose'], ['rob', 'none']] as const) {
    const web = await humanOn(lead.web, 'PA', who, 'member')
    const m = want(await lead.web.call('GET', `/v1/workspaces/PA/members/${who}`), 200, 'member.get')
    if (arcs !== 'none') want(await lead.web.call('PATCH', `/v1/workspaces/PA/members/${who}`, { expected_version: m.member.version, arcs }), 200, 'member.update arcs')
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([web.browserCookie(baton.url)])
    const p = await ctx.newPage()
    await p.goto(`/t/${w.search}`)
    const theirs = p.getByTestId('arc-outside-now')
    await expect(theirs).toContainText('Not in Now: agents aren’t offered its tickets until it is.')
    await expect(theirs.getByTestId('arc-outside-put')).toHaveCount(0)
    await expect(theirs.getByTestId('arc-outside-change')).toHaveCount(arcs === 'propose' ? 1 : 0)
    await ctx.close()
  }
})

test('a stale Put it in Now reads the focus again and tries once more by itself; stale twice, it says so in a person’s words', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await world(lead.web)
  const stale = { type: 'about:blank', title: 'Version conflict', status: 409, code: 'version_conflict', detail: 'Focus PA is at version 2; you sent 1. Read focus.get, merge into current and resend with expected_version 2.' }
  let refuse = 2
  let puts = 0
  await page.route('**/v1/workspaces/PA/focus', (route) => {
    if (route.request().method() !== 'PUT') return route.continue()
    puts++
    if (refuse-- > 0) return route.fulfill({ status: 409, contentType: 'application/problem+json', body: JSON.stringify(stale) })
    return route.continue()
  })
  const line = page.getByTestId('arc-outside-now')
  await page.goto(`/t/${w.refunds}`)
  await line.getByTestId('arc-outside-put').click()
  const moved = page.getByTestId('arc-outside-moved')
  await expect(moved).toHaveText(`${w.refunds} isn’t in Now: the focus changed while this saved, and again as it tried once more. Nothing was saved, so try again.`)
  expect(puts).toBe(2)
  // Stale once: the second try saves it, with no second click.
  refuse = 1
  await line.getByTestId('arc-outside-put').click()
  await expect(line).toHaveCount(0)
  await expect(page.getByTestId('arc-place')).toContainText('Now 2')
  expect(puts).toBe(4)
  expect(((await focusOf(lead.web)).now as { arc: string }[]).map((r) => r.arc)).toEqual([w.checkout, w.refunds])
})

test('before any focus is saved, When you approve says agents are offered the tickets as any others; once one is, only while the arc is in Now', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const wrap = await newArc(lead.web, 'Gift wrap at checkout')
  await shape(lead.web, planner, wrap, ['A wrap option on the payment step'])
  expect((await focusOf(lead.web)).version).toBe(0)
  await page.goto(`/t/${wrap}`)
  // When you approve is one click away, under the call (d15c).
  await page.getByTestId('arc-what-approving').click()
  const when = page.getByTestId('arc-when')
  await expect(when).toContainText(`No focus is saved yet, so agents are offered the tickets as any others; once one is, only while ${wrap} is in Now, top first.`)
  await expect(when.locator('[data-place="leave"]')).toHaveAttribute('aria-checked', 'true')
  await page.getByTestId('arc-approve').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText('It stays in Later. Until a focus is saved, agents are offered its tickets as any others.')
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('arc-move-dialog')).toHaveCount(0)
  // Version 1 saved: the words are the usual ones, and an arc in no lane starts at Now.
  await changeFocus(lead.web, (b) => ({ ...b, now_max: 2 }))
  await expect(when).toContainText(`Agents are offered the tickets only while ${wrap} is in Now, top first.`)
  await expect(when.locator('[data-place="now"]')).toHaveAttribute('aria-checked', 'true')
  await when.locator('[data-place="leave"]').click()
  await page.getByTestId('arc-approve').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText('It stays in Later. Its tickets wait until you rank it in Now.')
})

/** Checkout in Now 1, then Now full (1 of 1); Gift cards in Next; under it, Card balance building in no lane and Card refunds in Plan review. */
async function nested(web: WebClient): Promise<{ cards: string; balance: string; refunds: string }> {
  want(await web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const planner = await agentOn(web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const checkout = await newArc(web, 'Checkout that takes gift cards')
  await shape(web, planner, checkout, ['Totals for gift cards'])
  want(await move(web, checkout, 'building', { place: 'now:1' }), 200, 'approve checkout into Now 1')
  const cards = await newArc(web, 'Gift cards')
  await shape(web, planner, cards, ['Sell a card'])
  want(await move(web, cards, 'building', { place: 'next' }), 200, 'approve gift cards into Next')
  const balance = await newArc(web, 'Card balance', { parent: cards })
  await shape(web, planner, balance, ['Show the balance'])
  want(await move(web, balance, 'building'), 200, 'approve card balance, placed nowhere')
  const refunds = await newArc(web, 'Card refunds', { parent: cards })
  await shape(web, planner, refunds, ['Refund to the card'])
  await changeFocus(web, (b) => ({ ...b, now_max: 1 }))
  return { cards, balance, refunds }
}

test('with Now full, an arc under an arc in Next gets Change focus…, not Put it in Next, and its plan starts with Leave with that arc (R412)', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await nested(lead.web)
  const line = page.getByTestId('arc-outside-now')
  await page.goto(`/t/${w.balance}`)
  await expect(line).toContainText('Not in Now: agents aren’t offered its tickets until it is.')
  await expect(line.getByTestId('arc-outside-change')).toHaveAttribute('href', '/w/PA/arcs/focus')
  await expect(line.getByTestId('arc-outside-put')).toHaveCount(0)
  await page.goto(`/t/${w.refunds}`)
  // When you approve is one click away, under the call (d15c).
  await page.getByTestId('arc-what-approving').click()
  const when = page.getByTestId('arc-when')
  // It goes with the arc in Next (R412): its place names that arc, and leaving it there is the first choice.
  await expect(page.getByTestId('arc-place')).toContainText(`Next · with ${w.cards}`)
  await expect(when.locator('[data-place="leave"]')).toHaveText(`Leave with ${w.cards}`)
  await expect(when.locator('[data-place="leave"]')).toHaveAttribute('aria-checked', 'true')
  await expect(when.locator('[data-place="next"]')).toHaveAttribute('aria-checked', 'false')
  await expect(when).toContainText(`Agents are offered the tickets only while ${w.cards} is in Now, top first.`)
})

test('a Now picked before Now filled falls back to Next once its chip can’t be picked', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await world(lead.web)
  await page.goto(`/t/${w.wrap}`)
  // When you approve is one click away, under the call (d15c).
  await page.getByTestId('arc-what-approving').click()
  const when = page.getByTestId('arc-when')
  const now = when.locator('[data-place="now"]')
  await now.click()
  await expect(now).toHaveAttribute('aria-checked', 'true')
  await changeFocus(lead.web, (b) => ({ ...b, now_max: 1 }))
  await expect(now).toBeDisabled()
  await expect(now).toHaveAttribute('aria-checked', 'false')
  await expect(when.locator('[data-place="next"]')).toHaveAttribute('aria-checked', 'true')
  await page.getByTestId('arc-approve').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText('It goes into Next')
  await page.getByTestId('arc-move-dialog').getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-place')).toContainText('Next')
  expect(((await focusOf(lead.web)).next as { arc: string }[]).map((r) => r.arc)).toEqual([w.wrap])
})
