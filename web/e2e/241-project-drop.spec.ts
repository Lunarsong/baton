// Playwright spec 241-project-drop (BAT-232): a project past Idea drops from
// its page's ⋯ menu. Wherever ticket.get's next_transitions lets a person
// drop it, someone at the projects permission's edit level finds Drop… last
// in the menu; it opens the dialog an idea's Drop… opens (Why?, required,
// then Drop), and the project moves to Dropped. In Plan review and in
// Building, in both themes: Cancel first, with focus back on the menu's
// button, then a drop with a reason; axe reads the dialog each time. An
// idea keeps its Drop… button and has the menu's too. A member at propose
// sees the menu without Drop…. M agrees with the menu: in Idea, To shape,
// Plan review and Building, the move picker's Dropped opens the same Drop…
// dialog, which asks why; a member at propose is offered no Dropped there.
// In Building, M's move back to Shaping opens Send back to shaping…'s
// dialog, as the page's button does.
//
// DROP_SHOTS names a folder for the pictures; DROP_PHASE (before or after,
// after by default) ends each picture's name.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { newArc, shape } from './support/arcs'
import { claimMove, move } from './support/decision'
import { setLook, type Theme } from './support/ticket'
import { expect, test } from './support/fixtures'

const shots = process.env.DROP_SHOTS
const phase = process.env.DROP_PHASE ?? 'after'

async function shot(page: Page, name: string, theme: Theme) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(shots, `${name}-${page.viewportSize()!.width}-${test.info().project.name}-${theme}-${phase}.png`), animations: 'disabled' })
}

/** Axe on the dialog, once no transition runs: Drop fades in as the reason is typed. */
async function dialogAxe(page: Page) {
  await page.waitForFunction(() => document.getAnimations().every((a) => !(a instanceof CSSTransition) || a.playState !== 'running'))
  return (await new AxeBuilder({ page }).include('[data-testid="arc-move-dialog"]').analyze()).violations
}

/** Opens the page's ⋯ menu. */
async function openMenu(page: Page) {
  await page.getByTestId('ticket-menu').click()
  await expect(page.getByTestId('ticket-copy-link')).toBeVisible()
}

test('a project in Plan review and in Building drops from its ⋯ menu with a reason, in both themes; an idea keeps its button; a member at propose sees no Drop… @webkit', async ({ leadPage: page, lead, browser, baton }) => {
  test.setTimeout(150_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const review = await newArc(lead.web, 'Gift card balance on the account page')
  await shape(lead.web, planner, review, ['Balance read from the card provider'])
  const building = await newArc(lead.web, 'Search that forgives typos')
  await shape(lead.web, planner, building, ['Fuzzy match on titles'])
  want(await move(lead.web, building, 'building'), 200, 'approve plan')
  const idea = await newArc(lead.web, 'Receipts by email')
  const still = await newArc(lead.web, 'Invoices in one click')
  await shape(lead.web, planner, still, ['One-click invoice from an order'])

  const cases: [string, string, Theme, Theme][] = [
    [review, 'Plan review', 'dark', 'light'],
    [building, 'Building', 'light', 'dark'],
  ]
  for (const [arc, label, first, second] of cases) {
    await setLook(lead, first, { page, path: `/t/${arc}` })
    await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText(label)
    await openMenu(page)
    await shot(page, `drop-menu-${label.toLowerCase().replace(' ', '-')}`, first)
    const item = page.getByTestId('ticket-drop')
    await expect(item).toHaveText('Drop…')
    await item.click()
    const dlg = page.getByTestId('arc-move-dialog')
    await expect(dlg).toContainText(`Drop ${arc}?`)
    await expect(dlg).toContainText(`${arc} moves to Dropped.`)
    await expect(dlg).toContainText('Your reason is kept on the project.')
    await expect(dlg.getByTestId('arc-move-confirm')).toBeDisabled()
    expect(await dialogAxe(page)).toEqual([])
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(dlg).toHaveCount(0)
    await expect(page.getByTestId('ticket-menu')).toBeFocused()

    await setLook(lead, second, { page, path: `/t/${arc}` })
    await openMenu(page)
    await page.getByTestId('ticket-drop').click()
    await dlg.getByRole('textbox', { name: 'Why?' }).fill('The provider’s own page covers it.')
    await expect(dlg.getByTestId('arc-move-confirm')).toBeEnabled()
    expect(await dialogAxe(page)).toEqual([])
    await shot(page, `drop-dialog-${label.toLowerCase().replace(' ', '-')}`, second)
    await dlg.getByTestId('arc-move-confirm').click()
    await expect(dlg).toHaveCount(0)
    await expect(page.getByTestId('arc-strip').locator('[data-mark="aside"]')).toHaveText('Dropped')
    expect(want(await lead.web.call('GET', `/v1/tickets/${arc}`), 200, 'ticket.get').ticket.state).toBe('dropped')
    // Dropped, the menu has no Drop….
    await openMenu(page)
    await expect(page.getByTestId('ticket-drop')).toHaveCount(0)
    await page.keyboard.press('Escape')
  }

  // An idea: its call's Drop… stays, and the menu has one too, opening the same dialog.
  await page.goto(`/t/${idea}`)
  await expect(page.getByTestId('arc-drop')).toBeVisible()
  await openMenu(page)
  await page.getByTestId('ticket-drop').click()
  await expect(page.getByTestId('arc-move-dialog')).toContainText(`${idea} moves to Dropped; no planner is offered it.`)
  await page.getByTestId('arc-move-dialog').getByRole('button', { name: 'Cancel' }).click()

  // A member at propose: the menu, no Drop…, and no Drop… button on the idea.
  const sam: WebClient = await humanOn(lead.web, 'PA', 'sam', 'member')
  const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/sam'), 200, 'member.get')
  want(await lead.web.call('PATCH', '/v1/workspaces/PA/members/sam', { expected_version: m.member.version, arcs: 'propose' }), 200, 'member.update arcs')
  const ctx = await browser.newContext({ baseURL: baton.url, viewport: test.info().project.use.viewport ?? undefined })
  await ctx.addCookies([sam.browserCookie(baton.url)])
  const p = await ctx.newPage()
  for (const key of [idea, still]) {
    await p.goto(`/t/${key}`)
    await expect(p.getByTestId('arc-call')).toBeVisible()
    await expect(p.getByTestId('arc-drop')).toHaveCount(0)
    await openMenu(p)
    await expect(p.getByTestId('ticket-drop')).toHaveCount(0)
  }
  await ctx.close()
})

/** Opens the move picker with M, from the page itself. */
async function pressM(page: Page) {
  await expect(page.getByTestId('arc-strip')).toBeVisible()
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await page.keyboard.press('m')
  await expect(page.getByRole('dialog', { name: /^Move PA-\d+$/ })).toBeVisible()
}

test('M on a project offers Dropped only as the ⋯ menu offers Drop…, and opens its dialog, which asks why, in every state; a member at propose is offered none @webkit', async ({ leadPage: page, lead, browser, baton }) => {
  test.setTimeout(150_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const idea = await newArc(lead.web, 'Receipts by email')
  const toShape = await newArc(lead.web, 'Invoices in one click')
  want(await move(lead.web, toShape, 'to-shape'), 200, 'shape this')
  const review = await newArc(lead.web, 'Gift card balance on the account page')
  await shape(lead.web, planner, review, ['Balance read from the card provider'])
  const building = await newArc(lead.web, 'Search that forgives typos')
  await shape(lead.web, planner, building, ['Fuzzy match on titles'])
  want(await move(lead.web, building, 'building'), 200, 'approve plan')
  const picker = page.getByRole('dialog', { name: /^Move PA-\d+$/ })
  const dlg = page.getByTestId('arc-move-dialog')
  for (const [arc, name] of [[idea, 'idea'], [toShape, 'to-shape'], [review, 'plan-review'], [building, 'building']]) {
    await setLook(lead, 'dark', { page, path: `/t/${arc}` })
    await pressM(page)
    await expect(picker.locator('[data-item="dropped"]')).toBeVisible()
    if (name === 'plan-review') await shot(page, 'drop-m-picker-plan-review', 'dark')
    await picker.locator('[data-item="dropped"]').click()
    await expect(picker).toHaveCount(0)
    await expect(dlg).toContainText(`Drop ${arc}?`)
    await expect(dlg.getByRole('textbox', { name: 'Why?' })).toBeVisible()
    await expect(dlg.getByTestId('arc-move-confirm')).toBeDisabled()
    if (name === 'plan-review') await shot(page, 'drop-m-dialog-plan-review', 'dark')
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(dlg).toHaveCount(0)
    expect(want(await lead.web.call('GET', `/v1/tickets/${arc}`), 200, 'ticket.get').ticket.state).toBe(name)
  }
  // Dropped by M, with a reason, as Drop… drops it.
  await setLook(lead, 'dark', { page, path: `/t/${building}` })
  await pressM(page)
  await picker.locator('[data-item="dropped"]').click()
  await dlg.getByRole('textbox', { name: 'Why?' }).fill('The search provider covers typos already.')
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(dlg).toHaveCount(0)
  await expect(page.getByTestId('arc-strip').locator('[data-mark="aside"]')).toHaveText('Dropped')

  // A member at propose: M never lists Dropped.
  const sam: WebClient = await humanOn(lead.web, 'PA', 'sam', 'member')
  const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/sam'), 200, 'member.get')
  want(await lead.web.call('PATCH', '/v1/workspaces/PA/members/sam', { expected_version: m.member.version, arcs: 'propose' }), 200, 'member.update arcs')
  const ctx = await browser.newContext({ baseURL: baton.url, viewport: test.info().project.use.viewport ?? undefined })
  await ctx.addCookies([sam.browserCookie(baton.url)])
  const p = await ctx.newPage()
  await p.goto(`/t/${review}`)
  await pressM(p)
  await expect(p.getByRole('dialog', { name: /^Move PA-\d+$/ }).locator('[data-item="dropped"]')).toHaveCount(0)
  await ctx.close()
})

test('M on a project in Building sends it back to shaping through Send back to shaping…’s dialog, which asks why @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const building = await newArc(lead.web, 'Search that forgives typos')
  await shape(lead.web, planner, building, ['Fuzzy match on titles'])
  want(await move(lead.web, building, 'building'), 200, 'approve plan')
  const picker = page.getByRole('dialog', { name: /^Move PA-\d+$/ })
  const dlg = page.getByTestId('arc-move-dialog')
  // The page's own button opens the dialog M must open.
  await setLook(lead, 'dark', { page, path: `/t/${building}` })
  await page.getByTestId('arc-send-back').click()
  const title = `Send ${building} back to shaping?`
  await expect(dlg).toContainText(title)
  await dlg.getByRole('button', { name: 'Cancel' }).click()
  await expect(dlg).toHaveCount(0)

  await pressM(page)
  await expect(picker.locator('[data-item="shaping"]')).toBeVisible()
  await shot(page, 'back-m-picker-building', 'dark')
  await picker.locator('[data-item="shaping"]').click()
  // Whichever step the pick opened, once it asks for its words.
  await expect(page.getByRole('dialog').getByRole('textbox')).toBeVisible()
  await shot(page, 'back-m-picked-building', 'dark')
  await expect(picker).toHaveCount(0)
  await expect(dlg).toContainText(title)
  await expect(dlg).toContainText('Your reason is kept on the project.')
  await expect(dlg.getByRole('textbox', { name: 'Why?' })).toBeVisible()
  await expect(dlg.getByTestId('arc-move-confirm')).toBeDisabled()
  expect(await dialogAxe(page)).toEqual([])
  await dlg.getByRole('button', { name: 'Cancel' }).click()
  await expect(dlg).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${building}`), 200, 'ticket.get').ticket.state).toBe('building')

  // Sent back by M, with a reason, as the button sends it.
  await pressM(page)
  await picker.locator('[data-item="shaping"]').click()
  await dlg.getByRole('textbox', { name: 'Why?' }).fill('Typos in names need their own step.')
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(dlg).toHaveCount(0)
  await expect.poll(async () => want(await lead.web.call('GET', `/v1/tickets/${building}`), 200, 'ticket.get').ticket.state).toBe('shaping')
})

test('M on a project in Plan review, Checking and Done opens the dialog of Send back… or Reopen…, as its button does @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const review = await newArc(lead.web, 'Gift card balance on the account page')
  await shape(lead.web, planner, review, ['Balance read from the card provider'])
  const checking = await newArc(lead.web, 'Search that forgives typos')
  await shape(lead.web, planner, checking, ['Fuzzy match on titles'])
  want(await move(lead.web, checking, 'building'), 200, 'approve plan')
  want(await claimMove(planner.session, checking, 'checking'), 200, 'the planner takes it to Checking')
  want(await planner.session.call('POST', `/v1/tickets/${checking}/claim/release`, { idempotency_key: `release-${checking}` }), 200, 'claim.release')
  const done = await newArc(lead.web, 'Receipts by email')
  await shape(lead.web, planner, done, ['Send the receipt'])
  want(await move(lead.web, done, 'building'), 200, 'approve plan')
  want(await claimMove(planner.session, done, 'checking'), 200, 'the planner takes it to Checking')
  want(await planner.session.call('POST', `/v1/tickets/${done}/claim/release`, { idempotency_key: `release-${done}` }), 200, 'claim.release')
  want(await move(lead.web, done, 'done'), 200, 'accept the outcome')
  const picker = page.getByRole('dialog', { name: /^Move PA-\d+$/ })
  const dlg = page.getByTestId('arc-move-dialog')
  for (const [arc, state, button, to, title] of [
    [review, 'plan-review', 'arc-send-back', 'shaping', 'Send the plan back to plan-1?'],
    [checking, 'checking', 'arc-send-back', 'building', 'Send the outcome back to plan-1?'],
    [done, 'done', 'arc-reopen', 'building', `Reopen ${done}?`],
  ] as const) {
    await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${arc}` })
    // The page's own button names the dialog M must open.
    await page.getByTestId(button).first().click()
    await expect(dlg.getByRole('heading').first()).toHaveText(title)
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(dlg).toHaveCount(0)
    await pressM(page)
    await picker.locator(`[data-item="${to}"]`).click()
    await expect(picker).toHaveCount(0)
    await expect(dlg.getByRole('heading').first()).toHaveText(title)
    await expect(dlg.getByRole('textbox')).toBeVisible()
    await expect(dlg.getByTestId('arc-move-confirm')).toBeDisabled()
    await shot(page, `m-dialog-${state}`, 'dark')
    await dlg.getByRole('button', { name: 'Cancel' }).click()
    await expect(dlg).toHaveCount(0)
    expect(want(await lead.web.call('GET', `/v1/tickets/${arc}`), 200, 'ticket.get').ticket.state).toBe(state)
  }
})

test('M pressed on a control opens the dialog of Send back… or Reopen…, and its Cancel or Esc returns focus to that control @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const review = await newArc(lead.web, 'Gift card balance on the account page')
  await shape(lead.web, planner, review, ['Balance read from the card provider'])
  const done = await newArc(lead.web, 'Receipts by email')
  await shape(lead.web, planner, done, ['Send the receipt'])
  want(await move(lead.web, done, 'building'), 200, 'approve plan')
  want(await claimMove(planner.session, done, 'checking'), 200, 'the planner takes it to Checking')
  want(await planner.session.call('POST', `/v1/tickets/${done}/claim/release`, { idempotency_key: `release-${done}` }), 200, 'claim.release')
  want(await move(lead.web, done, 'done'), 200, 'accept the outcome')
  const picker = page.getByRole('dialog', { name: /^Move PA-\d+$/ })
  const dlg = page.getByTestId('arc-move-dialog')
  for (const [arc, button, to] of [
    [review, 'arc-send-back', 'shaping'],
    [done, 'arc-reopen', 'building'],
  ] as const) {
    await page.goto(`/t/${arc}`)
    const control = page.getByTestId(button).first()
    for (const close of ['Cancel', 'Escape'] as const) {
      await control.focus()
      await expect(control).toBeFocused()
      await page.keyboard.press('m')
      await expect(picker).toBeVisible()
      await picker.locator(`[data-item="${to}"]`).click()
      await expect(picker).toHaveCount(0)
      await expect(dlg).toBeVisible()
      if (close === 'Cancel') await dlg.getByRole('button', { name: 'Cancel' }).click()
      else await page.keyboard.press('Escape')
      await expect(dlg).toHaveCount(0)
      await expect(control, `${arc}: ${close}`).toBeFocused()
    }
    // The picker itself, closed by Esc, returns focus to the control too.
    await control.focus()
    await page.keyboard.press('m')
    await expect(picker).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(picker).toHaveCount(0)
    await expect(control).toBeFocused()
  }
})
