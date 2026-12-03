// Playwright test p01 (the polish batch, round 0; ruling R94; R248): Ask…
// on a ticket is the obvious way to ask anyone a question, agents
// included. It opens the one Ask dialog with this ticket chosen. The
// addressee picker lists people, agents, roles and any human; it never
// offers the asker, and says when a choice comes back to them. The agent
// answers with an answer entry, which shows on the ticket and closes the
// question.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { openPicker, pickIn } from './support/picker'
import { append, newTicket, openTicket } from './support/ticket'

test('Ask… asks an agent a question, and its answer shows on the ticket @webkit', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator')
  const t = await newTicket(lead.web, 'Ask: the receipts template', { goal: 'Receipts use the shop template.' })
  await openTicket(page, t)

  await page.getByTestId('ask-question').click()
  const ask = page.getByTestId('ask-dialog')
  await expect(ask).toBeVisible()
  await expect(ask.getByTestId('ask-about-this')).toBeChecked()
  await expect(ask.getByLabel('To', { exact: true })).toBeFocused()
  const to = ask.getByTestId('ask-to')
  await expect(to.getByTestId('picker-open')).toContainText('Automatic')
  // Never the asker; the agent, under Agents; roles and any human too.
  const panel = await openPicker(to)
  await expect(panel.locator('[role="option"][data-value="lead"]')).toHaveCount(0)
  await expect(panel.getByRole('group', { name: 'Agents' }).locator('[role="option"][data-value="coord-1"]')).toContainText('coord-1')
  await expect(panel.locator('[role="option"][data-value="any_human"]')).toHaveCount(1)
  await expect(panel.getByRole('group', { name: 'Roles' }).locator('[role="option"][data-value="role:coordinator"]')).toHaveCount(1)
  // A role the asker holds comes back to them, and the dialog says so.
  await panel.locator('[role="option"][data-value="role:owner"]').click()
  await expect(panel).toHaveCount(0)
  await expect(ask.getByTestId('ask-back')).toContainText('This goes to you, as role owner')
  await pickIn(to, 'coord-1')
  await expect(ask.getByTestId('ask-back')).toHaveCount(0)
  await ask.getByLabel('Question', { exact: true }).fill('Which receipts template does the shop use?')
  await ask.getByTestId('ask-submit').click()
  await expect(ask).toBeHidden()

  const entries = () => lead.web.call('GET', `/v1/tickets/${t}/entries`, undefined, { state: 'all', limit: 20 }).then((r) => want(r, 200, 'entry.list').entries as { id: string; type: string; addressee?: string; state: string }[])
  const q = (await entries()).find((e) => e.type === 'question')!
  expect(q).toMatchObject({ addressee: 'coord-1', state: 'open' })
  // The question is in the timeline, saying whom it is to; At a glance counts it
  // (the owner's report F3).
  const asked = page.locator(`[data-entry="${q.id}"]`)
  await expect(asked).toContainText('Which receipts template does the shop use?')
  await expect(asked.getByTestId('entry-to')).toHaveText('to coord-1')
  await expect(page.getByTestId('glance-questions')).toContainText('1 open')

  // The agent answers with an answer entry: the ticket shows it, and the
  // question is answered. With the pointer on the timeline it waits behind
  // "1 new entry" (R175), and still waits once the answer draws "coord-1
  // answered your question" above the page, which moves the timeline from
  // under the pointer: the page moving itself shows no news.
  await asked.hover()
  await append(coord.session, t, { type: 'answer', body: 'The shop template, version 3.', fields: { target: q.id } })
  await expect(page.getByTestId('new-entries')).toBeVisible()
  await expect(page.getByTestId('asked-bar')).toBeVisible()
  await page.waitForTimeout(1_000)
  await expect(page.getByTestId('new-entries')).toBeVisible()
  await page.getByTestId('new-entries').click()
  await expect(page.getByTestId('stream')).toContainText('The shop template, version 3.')
  await expect.poll(async () => (await entries()).find((e) => e.id === q.id)?.state).toBe('answered')
  // At a glance counts it answered; the answer is an item of its own, to
  // the question, and the question's "1 answer" leads to it (R121b).
  await expect(page.getByTestId('glance-questions')).toContainText('None open · 1 answered')
  const answer = page.locator('[data-testid="entry"][data-type="answer"]')
  await expect(answer).toContainText('The shop template, version 3.')
  await expect(answer.getByTestId('entry-answer-to')).toContainText('lead’s question of')
  await page.locator(`[data-entry="${q.id}"]`).getByTestId('entry-answers').click()
  await expect(answer).toBeFocused()
})

test('the raise form links to Ask… on its ticket, which opens the Ask dialog on it', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Ask: from the raise form', { goal: 'A question, not a decision.' })
  await page.goto(`/w/PA/decide/new?blocks=${t}`)
  await expect(page.getByTestId('raise-question-or-decision')).toContainText('A question asks for information')
  await page.getByTestId('raise-ask-instead').click()
  await expect(page).toHaveURL(new RegExp(`/t/${t}$`))
  const ask = page.getByTestId('ask-dialog')
  await expect(ask).toBeVisible()
  await expect(ask.getByTestId('ask-about-this')).toBeChecked()
})
