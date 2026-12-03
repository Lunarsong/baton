// Playwright spec 221-menu-whole (BAT-192): a "…" menu inside a box that
// clips shows every option whole, opened mid-window and at the window's
// foot (support/menus.ts). Change focus's Move menu on each lane's bottom
// arc and the last on the page: a lane's rounded box hides what overflows it;
// and a document history's last version menu, in its list's rounded box.
// BAT-193: a menu opened at the window's foot opens just above its button,
// whole: a ticket's item and wait menus and its composer's Use a template…
// and Cite an attachment…, the arc page's step menu, Team's level panel,
// and the workflow's Add and Add a role.
import type { Locator } from '@playwright/test'
import { agentOn, want } from './support/api'
import { arcsWorld, newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { expectAtFoot, expectWhole } from './support/menus'
import { addItem, addWait, goalTicket } from './support/needs'
import { attach } from './support/pictures'
import { key, openTicket } from './support/ticket'

test('BAT-192: each lane’s bottom Move menu, and the last on the page, shows every option whole, mid-window and at the window’s foot', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await arcsWorld(lead.web)
  await page.goto('/w/PA/arcs/focus')
  await expect(page.getByTestId('focus-change-page')).toBeVisible()
  await expectWhole(page, [
    ...['now', 'next', 'paused', 'later'].map((l): [string, Locator] => [l, page.getByTestId(`fc-lane-${l}`).getByTestId('fc-row').last().getByTestId('fc-move')]),
    ['the page’s last', page.getByTestId('fc-move').last()],
  ])
})

test('BAT-192: a document’s history shows its last version’s menu whole: the list’s rounded box hides what overflows it', async ({ leadPage: page, lead }) => {
  const r = await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Menus shown whole', text: '## One\n\nFirst words.\n' })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const key = (r.body as { doc: string }).doc
  for (const [v, words] of [[1, 'Second words.'], [2, 'Third words.']] as const) {
    want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${key}`, { expected_version: v, text: `## One\n\n${words}\n`, note: words }), 200, 'doc.save')
  }
  await page.goto(`/w/PA/docs/${key}/history`)
  await expect(page.getByTestId('doc-version')).toHaveCount(3)
  await expectWhole(page, [['the last version', page.getByTestId('doc-version-more').last()]])
})

test('BAT-193: a ticket’s last item and wait menus, and its composer’s Use a template… and Cite an attachment…, open just above their button at the window’s foot', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Menus at the foot: a ticket with items and waits')
  for (let i = 1; i <= 8; i++) await addItem(lead.web, t, { text: `Check receipt run ${i}`, owner: 'lead' })
  for (let i = 1; i <= 14; i++) await addWait(impl.session, t, { kind: 'ticket', target: await goalTicket(lead.web, `Menus at the foot: what it waits on ${i}`), reason: `run ${i} lands first` })
  want(await lead.web.call('POST', '/v1/workspaces/PA/templates/foot-evidence', { target_kind: 'entry', target: 'evidence', fields: [], sections: [{ heading: 'What was run' }, { heading: 'What it showed' }], idempotency_key: key('tpl') }), 200, 'template.create')
  await attach(lead.web, t, 'receipt-after.png')
  await openTicket(page, t)
  // Every wait shown, so on a desktop the side column is taller than the window and the last wait sits past its first screen.
  const waits = page.getByTestId('waits-block')
  if (await waits.getByTestId('waits-more').count()) await waits.getByTestId('waits-more').click()
  await expect(waits.getByTestId('wait-menu')).toHaveCount(14)
  await expectAtFoot(page, [
    ['the last item', page.getByTestId('items-block').getByTestId('item-menu').last()],
    ['the last wait', waits.getByTestId('wait-menu').last()],
  ])
  // Evidence, which has Cite; the composer stays open while it is in use, so its menus come last.
  const composer = page.getByTestId('composer-inline')
  await composer.getByLabel('Type').selectOption('evidence')
  // In use first: its tools come in over the bar, so the bar stands where it stays while each menu is open, and Cite is in it.
  await composer.locator('textarea[name=body]').click()
  await expect(composer.getByTestId('cite-attachment')).toBeVisible()
  await expectAtFoot(page, [
    ['Use a template…', composer.getByTestId('composer-template')],
    ['Cite an attachment…', composer.getByTestId('cite-attachment')],
  ])
})

test('BAT-193: the arc page’s last step menu opens just above its button at the window’s foot', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Menus at the foot: refunds across cards')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  for (let i = 1; i <= 8; i++) want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: `Refund part ${i} goes back to its card`, done_when: `Part ${i} lands on its card`, idempotency_key: key('item') }), 201, 'item.add')
  // Still shaping: in plan review a phone pins the approval's buttons over the window's foot.
  await page.goto(`/t/${arc}`)
  const steps = page.getByTestId('arc-plan').getByTestId('arc-item')
  await expect(steps).toHaveCount(8)
  // On a phone the floating + covers the foot's right end, where the "…" sits: it stands over the +, and its one option fits under it.
  await expectAtFoot(page, [['the last step', steps.last().getByTestId('arc-step-menu')]], test.info().project.name === 'phone' ? ['the last step'] : [])
})

test('BAT-193: Team’s last arcs level panel opens just above its button at the window’s foot', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  for (let i = 1; i <= 8; i++) await agentOn(lead.web, 'PA', `foot-${i}`, `box-f${i}`, 'implementer')
  await page.goto('/team?view=connections')
  const rows = page.getByTestId('grid-row')
  await expect(rows.nth(7)).toBeVisible()
  await expectAtFoot(page, [['the last connection’s arcs', page.getByTestId('grid-arcs-open').last()]])
  // It lines up with its button's end on a desktop, and with its start on a phone, where the Arcs cell has a row of its own.
  const open = page.getByTestId('grid-arcs-open').last()
  await open.click()
  const [b, p] = [(await open.boundingBox())!, (await page.getByTestId('grid-arcs-open-panel').last().boundingBox())!]
  const phone = test.info().project.name === 'phone'
  expect(Math.round(phone ? p.x - b.x : p.x + p.width - (b.x + b.width))).toBeLessThanOrEqual(2)
  expect(Math.round(phone ? p.x - b.x : p.x + p.width - (b.x + b.width))).toBeGreaterThanOrEqual(-2)
})

test('BAT-193: the workflow’s Add and Add a role open just above their button at the window’s foot', async ({ leadPage: page, lead }) => {
  for (let i = 1; i <= 3; i++) await agentOn(lead.web, 'PA', `foot-${i}`, `box-f${i}`, 'implementer')
  await page.goto('/w/PA/admin/workflow?tab=limits')
  const adds = page.getByTestId('wf-limits').locator('button[data-testid^="lt-add-"]')
  await expect(adds).toHaveCount(3)
  const ids = await adds.evaluateAll((els) => els.map((e) => e.getAttribute('data-testid')!))
  // Claim limits' Adds sit in the tab's first screen: the roles' on desktop and phone, the agents' on desktop.
  await expectAtFoot(page, ids.map((id): [string, Locator] => [id, page.getByTestId(id)]), test.info().project.name === 'phone' ? ['lt-add-roles'] : ['lt-add-roles', 'lt-add-agents'])
})

test('an open fixed menu follows its button when the page’s layout moves the button (review-46a F2)', async ({ leadPage: page, lead }) => {
  const t = await goalTicket(lead.web, 'Menus and a moving page')
  for (let i = 1; i <= 8; i++) await addItem(lead.web, t, { text: `Check receipt run ${i}`, owner: 'lead' })
  await openTicket(page, t)
  const button = page.getByTestId('items-block').getByTestId('item-menu').nth(3)
  await button.evaluate((e) => e.scrollIntoView({ block: 'center' }))
  await button.click()
  const panel = page.getByTestId('item-menu-panel').nth(3)
  await expect(panel.locator('button').first()).toBeVisible()
  // The panel's top past its button's foot (6, under it), and the button's top.
  const at = () => panel.evaluate((p) => ({ gap: p.getBoundingClientRect().top - p.parentElement!.querySelector(':scope > button')!.getBoundingClientRect().bottom, top: p.parentElement!.querySelector(':scope > button')!.getBoundingClientRect().top }))
  await expect.poll(async () => Math.abs((await at()).gap - 6)).toBeLessThanOrEqual(1)
  const before = (await at()).top
  // Something comes in above the items while the menu is open (a live row, a notice): the button moves down, and the panel with it.
  await page.getByTestId('items-block').evaluate((e) => {
    const d = document.createElement('div')
    d.style.height = '60px'
    e.before(d)
  })
  await expect.poll(async () => (await at()).top - before).toBeGreaterThanOrEqual(60)
  await expect.poll(async () => Math.abs((await at()).gap - 6)).toBeLessThanOrEqual(1)
  await expect(panel).toBeVisible()
})
