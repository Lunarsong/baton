// The Dashboard's rows for the asker (R241, R243; ask-choices.html question 1 B
// and 2 C). impl-2's answer to lead's question shows under Answer, which
// is otherwise empty: the "Nothing" line, then You asked, open, counted
// until lead acts, the row naming whom it asked, the answer, and Accept,
// Reply and Reopen. On Basic a question ticket stays open on Accept, since
// its one finished move needs a reason: the toast says why and links it;
// on a workflow whose move to done needs nothing, Accept closes it.
// Reopen leaves the question open, listed and not counted. A reply on a
// ticket lead filed shows under FYI, with Open and Mark read.
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { counts } from './support/needs'
import { append, key as idemKey, newTicket } from './support/ticket'

const Q = 'Did October’s export include refunds?'
const A = 'Yes. Refunds are rows with a negative total: 214 of them, in the same file.'

// A question ticket as Ask makes it, lead's question on it, and impl-2's answer.
async function answered(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
  const t = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: Q, type: 'task', priority: 'normal', labels: ['question'], assignees: ['impl-2'], idempotency_key: idemKey('create') }), 201, 'ticket.create').ticket.key as string
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'impl-2' } })
  await append(impl.session, t, { type: 'answer', body: A, fields: { target: q } })
  return { impl, t, q }
}

const answer = (page: Page) => page.locator('[data-testid="needs-section"][data-section="answer"]')

test('an answer to lead’s question: under Answer’s You asked, counted until Accept; on Basic the question ticket stays open, and the toast says why', async ({ leadPage: page, lead }) => {
  const { t, q } = await answered(lead)
  expect((await counts(lead.web)).answers).toBe(1)
  await page.goto('/')
  const sec = answer(page)
  await expect(sec).toHaveAttribute('data-empty', 'true')
  await expect(sec.getByText('Nothing to answer.')).toBeVisible()
  const fold = sec.getByTestId('needs-asked')
  await expect(fold).toHaveAttribute('aria-expanded', 'true')
  await expect(fold).toHaveText(/You asked\s*1\s*· counted until you act/)
  const row = sec.locator(`li[data-object="${q}"]`)
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^to impl-2asked \d\d:\d\danswered \d\d:\d\d$/)
  await expect(row.getByTestId('needs-answer')).toHaveText(`impl-2’s answer:${A}`)
  await expect(row.getByTestId('needs-reply')).toHaveAttribute('href', `/t/${t}?reply=${q}`)
  await expect(row.getByTestId('needs-reopen')).toBeVisible()
  await row.getByTestId('needs-accept').click()
  const toast = page.getByRole('status').filter({ hasText: `You accepted impl-2’s answer. ${t} stays open: its move to` })
  await expect(toast).toContainText("its move to Won't fix needs a reason.")
  await expect(toast.getByRole('link', { name: t })).toHaveAttribute('href', `/t/${t}`)
  await expect(row).toHaveCount(0)
  expect((await counts(lead.web)).answers).toBe(0)
  const got = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get')
  expect(got.ticket.state).toBe('backlog')
})

test('on a workflow whose move to done needs nothing, Accept closes the question ticket, and the toast says so', async ({ leadPage: page, lead }) => {
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  for (const st of cfg.workflow.states) if (st.name === 'done') delete st.required_fields
  cfg.workflow.transitions.push({ from: ['backlog'], to: 'done' })
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('config'), expected_version: c.config_version, config: cfg }), 200, 'config.change')
  const { t, q } = await answered(lead)
  await page.goto('/')
  const row = answer(page).locator(`li[data-object="${q}"]`)
  await row.getByTestId('needs-accept').click()
  await expect(page.getByRole('status').filter({ hasText: `You accepted impl-2’s answer, and ${t} is closed: done.` })).toBeVisible()
  await expect(row).toHaveCount(0)
  expect((await counts(lead.web)).answers).toBe(0)
  const got = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get')
  expect(got.ticket.state).toBe('done')
})

test('Reopen: the question is open again, listed under You asked and not counted', async ({ leadPage: page, lead }) => {
  const { q } = await answered(lead)
  await page.goto('/')
  const sec = answer(page)
  await sec.locator(`li[data-object="${q}"]`).getByTestId('needs-reopen').click()
  await expect(page.getByRole('status').filter({ hasText: 'is open again.' })).toBeVisible()
  await expect(sec.getByTestId('needs-asked')).toHaveText(/You asked\s*1\s*· not counted/)
  await sec.getByTestId('needs-asked').click()
  const row = sec.locator(`li[data-object="${q}"]`)
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^to impl-2asked \d\d:\d\d$/)
  await expect(row.getByTestId('needs-accept')).toHaveCount(0)
  expect((await counts(lead.web)).answers).toBe(0)
})

test('a reply on a ticket lead filed: under FYI, Open opens the entry, and Mark read clears it', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'implementer')
  const t = await newTicket(lead.web, 'A print view for invoices', { goal: 'Invoices print on one page.' })
  const note = await append(coord.session, t, { type: 'note', body: 'Three layouts are drawn in the brief; layout B fits A4 and Letter.' })
  await page.goto('/')
  const row = page.locator('[data-testid="needs-fyi-row"][data-source="reply"]')
  await expect(row.getByRole('link', { name: `${t} A print view for invoices` })).toBeVisible()
  // R465: the ticket's type and state lead the meta.
  await expect(row.getByTestId('needs-row-type')).toHaveText(/^Task ·\s*backlog$/)
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^Task ·\s*backlogyou filed ita reply at \d\d:\d\d$/)
  await expect(row.getByTestId('needs-reply-words')).toHaveText('coord-1’s note:Three layouts are drawn in the brief; layout B fits A4 and Letter.')
  await expect(row.getByTestId('needs-open')).toHaveAttribute('href', `/t/${t}#entry-${note}`)
  await row.getByTestId('needs-mark-read').click()
  await expect(row).toHaveCount(0)
})
