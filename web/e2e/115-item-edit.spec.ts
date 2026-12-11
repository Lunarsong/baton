// Editing an item on the web (BAT-65): the item's "…" holds Edit…, whose
// dialog shows the item whole and changes its words, what done means and
// its owner, a member or a role, sending only what changed. An agent's
// proposed change reads on its card in the dialog's words.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn, want } from './support/api'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { addItem, goalTicket } from './support/needs'
import { LOOKS, lookName, openTicket, setLook } from './support/ticket'

test('Edit… on an item changes its words, what done means and its owner', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const t = await goalTicket(lead.web, 'Edit: a ticket with an item')
  const it = await addItem(lead.web, t, { text: 'Check the cap’s tests', owner: 'lead' })

  await openTicket(page, t)
  const row = page.getByTestId('items-block').locator(`[data-testid="item"][data-id="${it.id}"]`)
  await row.getByTestId('item-menu').click()
  await row.getByTestId('item-edit-open').click()

  const dialog = page.getByTestId('edit-item')
  await expect(dialog.getByRole('heading')).toHaveText('Edit the item')
  await expect(dialog.getByTestId('edit-item-text')).toHaveValue('Check the cap’s tests')
  await expect(dialog.getByTestId('edit-item-owner')).toHaveValue('lead')
  // An owner is changed, never cleared.
  await expect(dialog.getByTestId('edit-item-owner').locator('option[value=""]')).toHaveCount(0)
  await dialog.getByTestId('edit-item-text').fill('Check the cap’s tests on both totals')
  await dialog.getByTestId('edit-item-when').fill('Both totals have a passing test')
  await dialog.getByTestId('edit-item-owner').selectOption('role:reviewer')
  await page.getByTestId('edit-item-send').click()
  await expect(dialog).toHaveCount(0)
  await expect(row).toContainText('Check the cap’s tests on both totals')
  await expect(row).toContainText('Done when: Both totals have a passing test')
  await expect(row).toContainText('role reviewer')

  const after = want(await lead.web.call('GET', `/v1/tickets/${t}/items/${it.id}`), 200, 'item.get').item
  expect(after).toMatchObject({ text: 'Check the cap’s tests on both totals', done_when: 'Both totals have a passing test', owner: 'role:reviewer', version: 2 })
})

test('an agent’s proposed item change reads as words on its card, and a person approves it', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const t = await goalTicket(lead.web, 'Edit: an item an agent proposes to change')
  const it = await addItem(lead.web, t, { text: 'Check the totals', owner: 'lead' })
  const p = want(
    await coord.session.call('POST', '/v1/workspaces/PA/proposals', { operation: 'item.update', params: { key: t, id: it.id }, body: { expected_version: 1, fields: { text: 'Check both totals', owner: 'coord-1', done_when: '' } }, reason: 'I am writing the totals’ tests.', idempotency_key: `e2e:itemp:${Date.now()}` }),
    201,
    'proposal.create',
  ).proposal

  await page.goto(`/p/${p.key}`)
  const card = page.getByTestId('item-proposal')
  await expect(card).toContainText(`What it changes on ${t}’s item`)
  // What it is now and what it becomes, the words taken out and put in marked.
  await expect(card.locator('dt')).toHaveText(['Item', 'Owner', 'Done when'])
  await expect(card.locator('dd').nth(0).locator('del')).toHaveText('Taken out: the')
  await expect(card.locator('dd').nth(0).locator('ins')).toHaveText('Put in: both')
  await expect(card.locator('dd').nth(1).locator('del')).toHaveText('Taken out: lead')
  await expect(card.locator('dd').nth(1).locator('ins')).toHaveText('Put in: coord-1')
  await expect(card.locator('dd').nth(2)).toHaveText('Cleared')
  await expect(page.getByTestId('proposal-what')).toHaveText(`Change an item on ${t}`)
  await expect(page.getByTestId('proposal-fields')).toHaveCount(0)
  await page.getByRole('button', { name: /^Approve/ }).last().click()
  await expect(page.locator('#main').getByText(/approved/i).first()).toBeVisible()
  const after = want(await lead.web.call('GET', `/v1/tickets/${t}/items/${it.id}`), 200, 'item.get').item
  expect(after).toMatchObject({ text: 'Check both totals', owner: 'coord-1', version: 2 })
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`item edit screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
    const t = await goalTicket(lead.web, 'Check the totals before the release')
    const it = await addItem(lead.web, t, { text: 'Check the totals', owner: 'lead' })
    await setLook(lead, look, { page, path: `/t/${t}` })
    await openTicket(page, t)
    // The person's view: the item's menu, then its Edit… dialog.
    const row = page.getByTestId('items-block').locator(`[data-testid="item"][data-id="${it.id}"]`)
    await row.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await row.getByTestId('item-menu').click()
    await shot('01-person-item-menu')
    await row.getByTestId('item-edit-open').click()
    await expect(page.getByTestId('edit-item')).toBeVisible()
    await shot('02-person-item-edit-dialog')
    // An agent's proposed change, as the person sees it under Approve and on its page.
    const p = want(
      await coord.session.call('POST', '/v1/workspaces/PA/proposals', { operation: 'item.update', params: { key: t, id: it.id }, body: { expected_version: 1, fields: { text: 'Check both totals', owner: 'coord-1', done_when: 'Both totals have a passing test' } }, reason: 'I am writing the totals’ tests.', idempotency_key: `e2e:itemshot:${theme}:${Date.now()}` }),
      201,
      'proposal.create',
    ).proposal
    await page.goto('/decide?tab=approve')
    await expect(page.locator('[data-testid="approve-row"][data-kind="proposal"]')).toBeVisible()
    await shot('03-person-approve-tab')
    await page.goto(`/p/${p.key}`)
    await expect(page.getByTestId('item-proposal')).toBeVisible()
    await shot('04-person-item-proposal-card')
  })
}
