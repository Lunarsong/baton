// Playwright test p14 (the polish batch, round 0; the critique's ugly
// findings C-05, C-08, C-10, C-14, C-15 and C-16): a focused editor shows
// a field's focus ring, as the blend's composer draws it; Decide's tab strip stays put across its tabs;
// /approve keeps a decision page's frame; a sticky bar keeps a field clear of it;
// the request card's warnings are one box with a count; and on a phone
// "PA as implementer" stays one line. The approval pages head with a
// breadcrumb and their subject in words (C-12).
import { agentOn } from './support/api'
import { askToEnrol, config, NEW_ADDRESS, propose, proposal } from './support/approve'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket } from './support/ticket'

test('a focused editor shows a field’s focus ring @desktop', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Editor: the focus ring', { goal: 'The editor looks focused as every control does.' })
  await openTicket(page, t)
  // The composer, the activity's last item (ticket.html's .composer.in-use):
  // its edge in the accent and the 3-pixel ring a focused field shows.
  const dialog = page.getByTestId('composer-inline')
  await dialog.getByLabel('New entry').focus()
  await page.keyboard.press('End')
  const frame = dialog.locator('[data-markdown-editor]').first()
  const ring = await frame.evaluate((e) => {
    const target = e.querySelector('[class*="frame"]') ?? e
    const cs = getComputedStyle(target)
    const probe = document.createElement('span')
    probe.style.color = 'var(--accent)'
    e.append(probe)
    const accent = getComputedStyle(probe).color
    probe.remove()
    return { edge: cs.borderTopColor, shadow: cs.boxShadow, accent }
  })
  expect(ring.edge).toBe(ring.accent)
  expect(ring.shadow).toMatch(/0px 0px 0px 3px/)
})

test('Decide’s tab strip stays where it is on every tab @desktop', async ({ leadPage: page }) => {
  await page.goto('/decide')
  const strip = page.getByRole('tablist', { name: 'Decisions' })
  await expect(strip).toBeVisible()
  const y = (await strip.boundingBox())!.y
  await strip.getByRole('tab', { name: /Approve/ }).click()
  await expect(page.getByTestId('approve-tab')).toBeVisible()
  expect(Math.abs((await strip.boundingBox())!.y - y)).toBeLessThan(2)
  await strip.getByRole('tab', { name: /Ratify/ }).click()
  expect(Math.abs((await strip.boundingBox())!.y - y)).toBeLessThan(2)
})

test('/approve keeps a decision page’s 1,000-pixel frame, and its warnings are one box with a count @desktop', async ({ leadPage: page, baton }) => {
  const ask = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, from: NEW_ADDRESS, scopes: ['read', 'write', 'decide'] })
  await page.goto(`/approve/${ask.id}`)
  const card = page.getByTestId('request-card')
  await expect(card).toBeVisible()
  // C-09: the Send bar is the card's own footer, as on a decision card.
  await expect(card.getByTestId('approve-send-bar')).toBeVisible()
  const approve = (await page.getByTestId('approve-page').boundingBox())!
  // A decision's frame (decision.html's 1,000 pixels), centred; the Decisions view is the Dashboard's wider one.
  const vw = page.viewportSize()!.width
  expect(Math.abs(approve.width - 1000)).toBeLessThan(2)
  expect(Math.abs(approve.x - (vw - 1000) / 2)).toBeLessThan(2)
  const ticks = card.getByTestId('request-warnings').locator('[data-tick]')
  const n = await ticks.count()
  expect(n).toBeGreaterThan(1)
  await expect(card.getByTestId('warning-count')).toHaveText(`${n} warnings to check · 0 checked`)
  await ticks.first().locator('input').check()
  await expect(card.getByTestId('warning-count')).toHaveText(`${n} warnings to check · 1 checked`)
  // The rows have no fill of their own: the box has it.
  const rowBg = await ticks.first().evaluate((e) => getComputedStyle(e).backgroundColor)
  expect(rowBg).toBe('rgba(0, 0, 0, 0)')
  // A sticky bar keeps a field clear of it: focus scrolling leaves room.
  expect(await page.evaluate(() => getComputedStyle(document.documentElement).scrollPaddingBottom)).not.toBe('auto')
})

test('on a phone the grant row keeps “PA as implementer” on one line @phone', async ({ leadPage: page, baton }) => {
  const ask = await askToEnrol(baton, { agent: 'coord-3', newAgent: true })
  await page.goto(`/approve/${ask.id}`)
  const card = page.getByTestId('request-card')
  await expect(card).toBeVisible()
  // The row sits under "Role, address and token", folded as the blend's request card draws it.
  await card.getByTestId('grant-more').locator('summary').click()
  const box = card.locator('[class*="wsRow"]').first()
  await expect(box).toBeVisible()
  const [check, field] = await box.evaluate((row) => {
    const kids = Array.from(row.children) as HTMLElement[]
    return kids.slice(0, 2).map((k) => k.getBoundingClientRect().top)
  })
  expect(Math.abs(check - field)).toBeLessThan(24)
})

test('the approval pages: a breadcrumb, the subject in words, and the request as "Connection request" (C-12, R97’s words) @desktop', async ({ leadPage: page, lead, baton }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const before = await config(lead.web)
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'web-ui'] } }, { ws: 'PA' }, 'A label for the web UI.')
  const p = await proposal(lead.web, key)
  await page.goto(`/p/${key}`)
  // The crumbs: Dashboard, then the Approve tab, named Approvals so it is not
  // read as the card's own Approve (round 1, R1-26), then the item.
  // The tab's own word (round 2, R2-57).
  await expect(page.getByTestId('proposal-crumbs').getByRole('link')).toHaveText(['Dashboard', 'Approve'])
  await expect(page.getByTestId('proposal-crumbs')).toContainText(key)
  await expect(page.getByTestId('proposal-card').getByTestId('proposal-send-bar')).toBeVisible()
  // A one-line config change is titled by what it does (round 1, R1-29).
  expect(p.what).not.toBe('Add label web-ui')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Add label web-ui')
  await expect(page.getByTestId('proposal-what')).toHaveCount(1)

  const ask = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-q' })
  await page.goto(`/approve/${ask.id}`)
  await expect(page.getByTestId('approve-crumbs').getByRole('link')).toHaveText(['Dashboard', 'Approve'])
  await expect(page.getByTestId('approve-crumbs')).toContainText('box-q')
  const eyebrow = page.getByTestId('request-card').getByText('Connection request', { exact: true })
  await expect(eyebrow).toHaveAttribute('title', ask.id)
})

test('on a phone an inline editor keeps its tabs and tools on one row (C-06) @phone', async ({ leadPage: page }) => {
  await page.goto('/w/PA/new')
  const goal = page.locator('[data-markdown-editor][data-variant="inline"]').first()
  await expect(goal).toBeVisible()
  const tabs = goal.getByRole('tablist')
  const tools = goal.getByRole('toolbar', { name: 'Formatting' })
  await expect(tools).toBeVisible()
  test.skip((await tabs.count()) === 0, 'this inline editor has no tabs')
  const [a, b] = [(await tabs.boundingBox())!, (await tools.boundingBox())!]
  expect(Math.abs(a.y + a.height / 2 - (b.y + b.height / 2))).toBeLessThan(8)
})

test('a summary field’s tools float without a band of their own (C-07) @desktop', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Editor: the summary form', { goal: 'Fields without bands.' })
  await openTicket(page, t)
  await page.getByTestId('edit-summary').click()
  const editor = page.getByTestId('summary-editor')
  await expect(editor).toBeVisible()
  const bars = editor.locator('[data-markdown-editor] [role="toolbar"]')
  await expect(bars.first()).toBeVisible()
  const bg = await bars.first().evaluate((tb) => {
    const bar = tb.parentElement!
    return bar.querySelector('[role="tablist"]') ? 'has tabs' : getComputedStyle(bar).backgroundColor
  })
  expect(['rgba(0, 0, 0, 0)', 'has tabs']).toContain(bg)
})
