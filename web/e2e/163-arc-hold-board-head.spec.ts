// Playwright spec 163 (hotfix batch 21): an arc its planner holds shows the
// ticket page's claim line under its strip, its Brief first under it and its
// Progress panel after (R309, BAT-103, R468), its Decisions panel's empty line, and at 390 Edit
// brief filling its row with no dashes between the steps; the board's column
// head keeps a state's name whole on one line, the + inside the column, and
// "‖ n paused" whole, beside the name where it fits, else on the head's
// second line, at 1280, 1440 and 1700, read once; a phone's state tabs name each state
// by its label (BAT-111, R31); Team says what the arcs permission is and
// names one workspace's admins; Plan review opened from the Dashboard on a phone
// shows "‹ Dashboard" and its place in the Approve section's whole order and
// count, through Show more and a filter that leaves out a row ahead of it, How it is going above the plan, and
// When you approve after the plan and the no-gos.
import type { Locator } from '@playwright/test'
import { agentOn, want } from './support/api'
import { arcsWorld, newArc, shape } from './support/arcs'
import { claimMove, move } from './support/decision'
import { goalTicket, toApproval } from './support/needs'
import { key } from './support/ticket'
import { expect, test } from './support/fixtures'

const top = async (l: Locator) => (await l.boundingBox())!.y

test('an arc its planner holds: the claim line under the strip, the Brief above Progress; released, neither', async ({ leadPage: page, lead }) => {
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead.web, 'Gift receipts by email')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(planner.session, arc, 'shaping'), 200, 'claim and shape')
  want(await planner.session.call('POST', '/v1/claims/renew', { tickets: [arc], progress: { note: 'Reading the refund flow first.' } }), 200, 'claim.renew with progress')

  await page.goto(`/t/${arc}`)
  const hold = page.getByTestId('hold-line')
  await expect(hold).toContainText('plan-1')
  const progress = page.getByTestId('progress-block')
  await expect(progress.getByTestId('progress-note')).toContainText('Reading the refund flow first.')
  const brief = page.getByTestId('arc-brief')
  await expect(brief).toBeVisible()
  await expect.poll(async () => (await top(hold)) - (await top(page.getByTestId('arc-strip')))).toBeGreaterThan(0)
  await expect.poll(async () => (await top(hold)) - (await top(progress))).toBeLessThan(0)
  // At 390 as at 1280, the Brief comes first, under the claim line, and Progress after it (R468).
  await expect.poll(async () => (await top(hold)) - (await top(brief))).toBeLessThan(0)
  await expect.poll(async () => (await top(brief)) - (await top(progress))).toBeLessThan(0)
  // The arc's own Decisions panel, folded under the plan (d15c), says what it counts.
  await page.locator('[data-testid="fold-chip"][data-fold="decisions"]').click()
  await expect(page.getByTestId('decisions-none')).toHaveText('None on this project, and its tickets wait on none.')
  if (page.viewportSize()!.width < 700) {
    // At 390 Edit brief fills its row beside the menu, and the steps draw no dashes; a hairline still sets the exit apart (arcs.css .stepper).
    const row = (await page.getByTestId('ticket-actions').boundingBox())!
    expect.soft((await page.getByTestId('edit-brief').boundingBox())!.width, 'Edit brief fills its row').toBeGreaterThan(row.width - 64)
    const dashes = await page.getByTestId('arc-strip').locator('li').evaluateAll((els) => els.filter((e) => getComputedStyle(e, '::before').content !== 'none' && getComputedStyle(e, '::before').height === '1px').length)
    expect(dashes, 'no dashes between the steps').toBe(0)
  }

  // In shaping, an active state, the claim ends with a hand-off.
  want(await planner.session.call('POST', `/v1/tickets/${arc}/handoff`, { idempotency_key: key('handoff'), release: true, stopped_at: 'Read the refund flow.' }), 201, 'handoff.write with release')
  await page.reload()
  await expect(page.getByTestId('arc-brief')).toBeVisible()
  await expect(page.getByTestId('hold-line')).toHaveCount(0)
  await expect(page.getByTestId('progress-block')).toHaveCount(0)
})

test('@desktop the board at 1280 and 1440: in-progress whole on one line, "‖ 1 paused" whole beside it where it fits, else on the head\'s second line; a long name wraps whole with the + inside its column', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  await arcsWorld(lead.web)
  await page.goto('/w/PA/board')
  const head = page.locator('[data-testid="column-head"][data-state="in-progress"]')
  const name = head.getByTestId('column-name')
  await expect(head.getByTestId('column-paused')).toBeVisible()
  await expect(name).toHaveText('In progress')
  const cut = (l: Locator) => l.evaluate((e) => e.scrollWidth > e.clientWidth)
  const oneLine = async () => (await name.boundingBox())!.height <= 21
  expect(await cut(name), 'in-progress is not cut').toBe(false)
  expect(await oneLine(), 'in-progress on one line').toBe(true)

  // "‖ 1 paused" is never cut and never hidden: whole inside its column's
  // head and every box between that clips. Beside the name, on its line,
  // where it fits; else on the head's second line, the note's.
  const placed = (h: Locator) =>
    h.getByTestId('column-paused').evaluate((e) => {
      if (!e.checkVisibility({ opacityProperty: true, visibilityProperty: true })) return 'hidden'
      const b = e.getBoundingClientRect()
      const n = e.closest('[data-testid="column-head"]')!.querySelector('[data-testid="column-name"]')!.getBoundingClientRect()
      for (let c = e.parentElement; c; c = c.parentElement) {
        const k = c.getBoundingClientRect()
        const inside = b.left >= k.left - 0.5 && b.right <= k.right + 0.5 && b.top >= k.top - 0.5 && b.bottom <= k.bottom + 0.5
        if ((getComputedStyle(c).overflow !== 'visible' || c.dataset.testid === 'column-head') && !inside) return `cut by ${c.dataset.testid ?? c.tagName}`
        if (c.dataset.testid === 'column-head') break
      }
      if ([e, ...Array.from(e.querySelectorAll('*'))].some((d) => d.scrollWidth > d.clientWidth + 0.5)) return 'cut inside'
      const mid = (b.top + b.bottom) / 2
      if (e.closest('header') && mid > n.top && mid < n.bottom) return 'beside the name'
      if (e.closest('[data-testid="column-note"]') && mid > n.bottom) return 'on the second line'
      return 'elsewhere'
    })
  const ready = page.locator('[data-testid="column-head"][data-state="ready"]')
  const soft = expect.configure({ soft: true })
  await soft.poll(() => placed(head), 'in-progress at 1280: no room beside the name').toBe('on the second line')
  // A screen reader reads the words once: the room's clipped copy is hidden from it.
  await soft.poll(async () => (await head.ariaSnapshot()).match(/paused/g)?.length ?? 0, 'a screen reader reads "1 paused" once').toBe(1)
  await soft.poll(() => placed(ready), 'ready at 1280: room beside its name').toBe('beside the name')
  // At 1440 in-progress's head leaves 39 pixels beside its name for 66: the
  // second line still. Its words come up beside the name from about 1600.
  await page.setViewportSize({ width: 1440, height: 800 })
  await soft.poll(() => placed(head), 'in-progress at 1440: no room beside the name yet').toBe('on the second line')
  await soft.poll(() => placed(ready), 'ready at 1440: room beside its name').toBe('beside the name')
  soft(await oneLine(), 'in-progress on one line at 1440').toBe(true)
  await page.setViewportSize({ width: 1700, height: 800 })
  await soft.poll(() => placed(head), 'in-progress at 1700: room beside the name').toBe('beside the name')
  soft(await oneLine(), 'in-progress on one line at 1700').toBe(true)
  await page.setViewportSize({ width: 1280, height: 800 })
  await soft.poll(() => placed(head), 'in-progress back at 1280').toBe('on the second line')

  const c = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const cfg = structuredClone(c.config)
  cfg.workflow.states.find((s: { name: string }) => s.name === 'in-progress').label = 'awaiting-customer-approval'
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: cfg }), 200, 'config.change label')
  await page.reload()
  await expect(name).toHaveText('awaiting-customer-approval')
  expect(await cut(name), 'the long name is not cut').toBe(false)
  await soft.poll(() => placed(head), 'beside a long name: no room').toBe('on the second line')
  const box = (await head.boundingBox())!
  const add = (await head.getByTestId('column-add').boundingBox())!
  expect(add.x + add.width, 'the + inside its column').toBeLessThanOrEqual(box.x + box.width + 0.5)
})

test('@phone the board at 390: no column heads; each state named whole on one line in its tab, inside the strip', async ({ leadPage: page, lead }) => {
  await arcsWorld(lead.web)
  await page.goto('/w/PA/board')
  // At 390 the states are tabs over one column; the heads' row is not drawn.
  await expect(page.locator('[data-testid="column-head"][data-state="in-progress"]')).toBeHidden()
  const strip = page.getByRole('tablist', { name: 'States' })
  const tab = strip.getByRole('tab', { name: /In progress/ })
  await tab.scrollIntoViewIfNeeded()
  await expect(tab).toContainText('In progress')
  expect(await tab.evaluate((e) => e.scrollWidth > e.clientWidth), 'in-progress is not cut').toBe(false)
  const s = (await strip.boundingBox())!
  const t = (await tab.boundingBox())!
  expect(t.y, 'the tab inside the strip').toBeGreaterThanOrEqual(s.y - 0.5)
  expect(t.y + t.height, 'the tab on one line, inside the strip').toBeLessThanOrEqual(s.y + s.height + 0.5)

  // A tab names its state by its label where one is set, as the desktop's head does (R31).
  const c = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const cfg = structuredClone(c.config)
  cfg.workflow.states.find((x: { name: string }) => x.name === 'in-progress').label = 'awaiting-customer-approval'
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: cfg }), 200, 'config.change label')
  await page.reload()
  await expect(strip.getByRole('tab', { name: /awaiting-customer-approval/ })).toBeVisible()
  await expect(strip.getByRole('tab', { name: /In progress/ })).toHaveCount(0)
})

test('@desktop Team says what the arcs permission is and, in one workspace, names its admins', async ({ leadPage: page }) => {
  await page.goto('/team?ws=PA')
  const grant = page.getByTestId('team-arcs-grant')
  await expect(grant).toContainText('The projects permission decides who may change the focus')
  await expect(grant.getByTestId('team-arcs-admins')).toContainText('lead')
})

test('@phone plan review from the Dashboard: ‹ Dashboard and its place for crumbs, How it is going above the plan', async ({ leadPage: page, lead }) => {
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  test.setTimeout(150_000)
  // An approval in PB, ahead of the arc in the section's order: a filter to PA leaves it out, and the place still counts it.
  const pbs = want(await lead.web.call('GET', '/v1/workspaces?limit=200'), 200, 'workspace.list').workspaces ?? []
  if (!pbs.some((w: { key: string }) => w.key === 'PB')) want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'lead' }), 201, 'workspace.create')
  const pb = await goalTicket(lead.web, 'Track parcels in the order history', 'PB')
  await toApproval(lead.web, pb, (await agentOn(lead.web, 'PB', 'impl-3', 'box-d', 'implementer', ['read', 'write'])).session)
  const arc = await newArc(lead.web, 'Gift receipts by email', { fields: { no_gos: ['No receipt before the payment clears'] } })
  await shape(lead.web, planner, arc, ['A receipt template', 'Send it on a refund'])
  // Six plans to approve, with the demo's PA-6 and PB's: The Dashboard lists five, then Show more.
  const others: string[] = []
  for (const title of ['Gift tags', 'Gift notes', 'Gift wrap', 'Gift boxes', 'Gift bags']) {
    others.push(await newArc(lead.web, title))
    await shape(lead.web, planner, others[others.length - 1]!, ['One item'])
  }

  await page.goto('/')
  const approve = page.locator('[data-testid="needs-section"][data-section="approve"]')
  // Its place in the section's whole order, of the section's count as its head shows it.
  const rows = approve.locator('[data-testid="needs-row"]')
  await expect(rows.and(page.locator(`[data-ticket="${arc}"][data-arc-row="plan-review"]`))).toHaveCount(1)
  await expect(rows).toHaveCount(5)
  const of = Number(await approve.getAttribute('data-count'))
  expect(of).toBeGreaterThan(5)
  const n = (await rows.evaluateAll((els, k) => els.findIndex((e) => e.getAttribute('data-ticket') === k), arc)) + 1
  const p = await rows.evaluateAll((els, k) => els.findIndex((e) => e.getAttribute('data-ticket') === k), pb)
  expect(p >= 0 && p < n - 1, "PB's approval is listed ahead of the project").toBe(true)
  const link = (k: string) => approve.locator(`[data-testid="needs-row"][data-ticket="${k}"][data-arc-row="plan-review"]`).getByTestId('needs-row-link')
  await link(arc).click()
  await expect(page).toHaveURL(new RegExp(`/t/${arc}$`))
  const back = page.getByTestId('ticket-back')
  await expect(back.getByRole('link', { name: 'Dashboard' })).toHaveAttribute('href', '/')
  await expect.soft(page.getByTestId('ticket-back-place')).toHaveText(`${n} of ${of} to approve`)
  await expect(page.getByTestId('ticket-crumbs')).toHaveCount(0)
  // The plan comes first under the call, Plan review's account folded under it; When you approve opens under the call, one click away (d15c).
  const more = page.getByTestId('arc-more')
  await expect(more).toBeVisible()
  await expect.poll(async () => (await top(more)) - (await top(page.getByTestId('arc-plan')))).toBeGreaterThan(0)
  await page.getByTestId('arc-what-approving').click()
  const when = page.getByTestId('arc-when')
  await expect(when).toBeVisible()
  await expect.poll(async () => (await top(when)) - (await top(page.getByTestId('arc-plan')))).toBeLessThan(0)
  await expect.poll(async () => (await top(when)) - (await top(page.getByTestId('arc-brief').getByText('No receipt before the payment clears')))).toBeGreaterThan(0)

  // Show more lists the rest; a row's place is the same.
  await page.goto('/')
  await approve.getByTestId('needs-more').click()
  await expect(rows).toHaveCount(of)
  const last = (await rows.nth(of - 1).getAttribute('data-ticket'))!
  await link(last).click()
  await expect(page.getByTestId('ticket-back-place')).toHaveText(`${of} of ${of} to approve`)
  // Under a filter, the place is the section's still, PB's approval ahead of the arc counted.
  await page.goto('/?ws=PA')
  await expect(approve.locator(`[data-ticket="${pb}"]`)).toHaveCount(0)
  await expect(link(arc)).toHaveAttribute('data-place', `${n}/${of}`)
  await link(arc).click()
  await expect(page.getByTestId('ticket-back-place')).toHaveText(`${n} of ${of} to approve`)

  // Opened by its address from elsewhere, the crumbs are back (a reload keeps the place, as the history entry does).
  await page.goto('/w/PA/board')
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('ticket-crumbs')).toBeVisible()
  await expect(page.getByTestId('ticket-back')).toHaveCount(0)
})
