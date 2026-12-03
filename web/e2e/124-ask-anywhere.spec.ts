// Ask from anywhere (D68 B; ask-1.html, ask-choices.html question 3 B;
// R241, R243): q opens the Ask dialog on every page. Away from a ticket,
// About starts at a new question ticket: labelled question, titled with the
// question, its first entry the question, assigned to whom it asks only when
// that is a member. On a ticket, About starts there, and the question may
// block it. Another ticket is found by its key exactly, or by words. The
// toast says where the answer will show.
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { openPicker, pickIn } from './support/picker'
import type { Lead } from './support/fixtures'
import { key as idemKey, newTicket, openTicket } from './support/ticket'

const Q = 'Did October’s export include refunds?'
const TOAST = 'Asked impl-2. Its answer shows on the Dashboard, under You asked.'

// openAsk presses q until the dialog shows: a press that lands before the
// page listens for it opens nothing.
async function openAsk(page: Page) {
  const dlg = page.getByTestId('ask-dialog')
  await expect(async () => {
    if (!(await dlg.isVisible())) await page.keyboard.press('q')
    await expect(dlg).toBeVisible({ timeout: 1000 })
  }).toPass({ timeout: 10_000 })
  await expect(dlg.getByLabel('To', { exact: true })).toBeFocused()
  return dlg
}

async function questionsOn(lead: Lead, key: string) {
  const r = await lead.web.call('GET', `/v1/tickets/${key}/entries`, undefined, { state: 'all', limit: 20 })
  return (want(r, 200, 'entry.list').entries as { id: string; type: string; addressee?: string; state: string }[]).filter((e) => e.type === 'question')
}

test('q on the Dashboard asks an agent in a new question ticket, labelled question and assigned to it; a role leaves it unassigned', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  await page.goto('/?ws=PA')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  const dlg = await openAsk(page)
  await expect(dlg.getByTestId('ask-about-new')).toBeChecked()
  await expect(dlg.getByTestId('ask-about-this')).toHaveCount(0)
  // To never offers the asker; impl-2 is chosen in place of Automatic.
  const panel = await openPicker(dlg.getByTestId('ask-to'))
  await expect(panel.locator('[role="option"][data-value="lead"]')).toHaveCount(0)
  await panel.locator('[role="option"][data-value="impl-2"]').click()
  await expect(panel).toHaveCount(0)
  await dlg.getByLabel('Question', { exact: true }).fill(`${Q}\n\nThe totals differ from the bank’s.`)
  await dlg.getByTestId('ask-submit').click()
  await expect(page.getByRole('status').filter({ hasText: TOAST })).toBeVisible()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = /\/t\/(PA-\d+)$/.exec(page.url())![1]
  const t = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket
  expect(t).toMatchObject({ title: Q, labels: ['question'], assignees: ['impl-2'] })
  const qs = await questionsOn(lead, key)
  expect(qs).toHaveLength(1)
  expect(qs[0]).toMatchObject({ addressee: 'impl-2', state: 'open' })

  // A role is no member: its question ticket is left unassigned.
  await page.goto('/?ws=PA')
  const again = await openAsk(page)
  await pickIn(again.getByTestId('ask-to'), 'role:implementer')
  await again.getByLabel('Question', { exact: true }).fill('Who owns the refunds export?')
  await again.getByTestId('ask-submit').click()
  await expect(page.getByRole('status').filter({ hasText: 'Asked role implementer. Its answer shows on the Dashboard, under You asked.' })).toBeVisible()
  await expect(page).not.toHaveURL(new RegExp(`/t/${key}$`))
  const key2 = /\/t\/(PA-\d+)$/.exec(page.url())![1]
  const t2 = want(await lead.web.call('GET', `/v1/tickets/${key2}`), 200, 'ticket.get').ticket
  expect(t2).toMatchObject({ labels: ['question'] })
  expect(t2.assignees ?? []).toEqual([])
})

test('q on a ticket asks there, and Wait for the answer blocks the ticket with a question wait', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  await openTicket(page, t)
  const dlg = await openAsk(page)
  await expect(dlg.getByTestId('ask-about-this')).toBeChecked()
  await expect(dlg.getByText('Export last month’s orders')).toBeVisible()
  await pickIn(dlg.getByTestId('ask-to'), 'impl-2')
  await dlg.getByLabel('Question', { exact: true }).fill(Q)
  await dlg.getByLabel(`Wait for the answer before ${t} moves on`).check()
  await dlg.getByTestId('ask-submit').click()
  await expect(page.getByRole('status').filter({ hasText: TOAST })).toBeVisible()
  await expect(dlg).toBeHidden()
  await expect(page).toHaveURL(new RegExp(`/t/${t}$`))
  const [q] = await questionsOn(lead, t)
  expect(q).toMatchObject({ addressee: 'impl-2', state: 'open' })
  await expect(page.locator(`[data-entry="${q.id}"]`)).toContainText(Q)
  const waits = want(await lead.web.call('GET', `/v1/tickets/${t}/waits`), 200, 'wait.list').waits as { kind: string; target: string }[]
  expect(waits).toEqual([expect.objectContaining({ kind: 'question', target: q.id })])
})

test('Another ticket: a key finds that ticket exactly, and words find among the tickets, whom it asks first', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const mine = await newTicket(lead.web, 'Zorvex the refunds too', { goal: 'October’s refunds exported beside the orders.' })
  const made = await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: 'Zorvex the receipts', type: 'task', priority: 'normal', assignees: ['impl-2'], idempotency_key: idemKey('create') })
  const theirs = want(made, 201, 'ticket.create').ticket.key as string
  await page.goto('/?ws=PA')
  const dlg = await openAsk(page)
  await pickIn(dlg.getByTestId('ask-to'), 'impl-2')
  await dlg.getByLabel('Question', { exact: true }).fill(Q)
  await dlg.getByTestId('ask-about-other').check()
  const find = dlg.getByTestId('ask-find')
  await expect(dlg.getByText('A key finds that ticket.')).toBeVisible()
  // Words: both Zorvex tickets, impl-2's first.
  await find.fill('zorvex')
  await expect(dlg.locator('[data-testid^="ask-other-"]')).toHaveCount(2)
  await expect(dlg.locator('[data-testid^="ask-other-"]').first()).toHaveAttribute('data-testid', `ask-other-${theirs}`)
  // A key, in any case: that ticket alone, chosen.
  await find.fill(mine.toLowerCase())
  await expect(dlg.locator('[data-testid^="ask-other-"]')).toHaveCount(1)
  await expect(dlg.getByTestId(`ask-other-${mine}`)).toBeChecked()
  await dlg.getByTestId('ask-submit').click()
  await expect(page.getByRole('status').filter({ hasText: TOAST })).toBeVisible()
  expect(await questionsOn(lead, mine)).toEqual([expect.objectContaining({ addressee: 'impl-2', state: 'open' })])
  expect(await questionsOn(lead, theirs)).toEqual([])
})
