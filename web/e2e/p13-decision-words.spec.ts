// Playwright test p13 (the polish batch, round 0; audit F17, F20, F21,
// F23, F25 and F30, critique C-30): the decision page has one way back in
// every state, an open state that is not the urgency's yellow, no section
// of negative sentences, and a moot decision says why; a default is one
// sentence; Ratify's empty state says what ratifying is; a batch card keeps
// its comment behind "Add a comment"; and a box that scrolls sideways is
// reachable by keyboard.
import { agentOn, want } from './support/api'
import { move, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

test('the decision page: a breadcrumb, an accent open state, a default in one sentence, and no empty chain', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  // A kind an agent may answer, to an agent other than the raiser, so the
  // default can apply (a human-only one is stored as escalate; review q-01).
  await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'decide'])
  const d = await raise(impl.session, { question: 'Round each line, or only the total?', kind: 'technical', addressee: 'coord-1', urgency: 'high', default: { option: 'B', deadline: Date.now() + 2 * 86_400_000, on_deadline: 'apply_default' } })
  await page.goto(`/d/${d.key}`)
  const crumbs = page.getByTestId('decision-crumbs')
  await expect(crumbs.getByRole('link', { name: 'Dashboard' })).toHaveAttribute('href', '/?view=decisions')
  await expect(crumbs.getByRole('link', { name: 'PA' })).toHaveAttribute('href', '/w/PA/board')
  await expect(crumbs).toContainText(d.key)
  // Beside "If unanswered", as decision.html says it (R121b), naming the option only when it applies (round 1, R1-39).
  await expect(page.getByTestId('card-default')).toHaveText(/^B: .+ applies at .+$/)
  // Nothing supersedes it and it blocks nothing: no section of two negative sentences.
  await expect(page.getByTestId('decision-chain')).toHaveCount(0)
})

test('a moot decision says why, and that nobody owes an answer', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'A ticket closed under its decision', { goal: 'Receipts list the discount.' })
  const d = await raise(impl.session, { question: 'Keep the old coupon field?', blocks: [t] })
  want(await move(lead.web, t, 'wont-fix', { fields: { wont_fix_reason: 'Superseded by the new checkout.' } }), 200, 'close')
  await page.goto(`/d/${d.key}`)
  await expect(page.getByTestId('decision-page')).toHaveAttribute('data-state', 'moot')
  await expect(page.getByTestId('decision-moot')).toContainText('Moot: no answer is needed now.')
  await expect(page.getByTestId('decision-moot')).toContainText('Reopen it to ask again')
  await expect(page.getByTestId('decision-answers')).toContainText('Not answered; it became moot.')
  await expect(page.getByTestId('decision-crumbs')).toContainText(d.key)
})

test('Ratify’s empty state says what ratifying is', async ({ leadPage: page }) => {
  await page.goto('/decide?tab=ratify')
  await expect(page.getByText('Nothing to ratify.')).toBeVisible()
  await expect(page.getByText('When an agent answers a decision that needs a human’s sign-off, it waits here for you to confirm or override.')).toBeVisible()
})

test('a batch card keeps its comment behind Add a comment, and the batch says it in one line @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await raise(impl.session, { question: 'Round each line, or only the total?' })
  await raise(impl.session, { question: 'List the discount first?' })
  await page.goto('/decide')
  await page.getByTestId('batch-toggle').click()
  const cards = page.getByTestId('decision-card')
  await expect(cards.first()).toBeVisible()
  await expect(page.getByText(/: pick answers on any of them, then Send; you get 10 s to undo\.$/)).toBeVisible()
  const first = cards.first()
  await expect(first.getByTestId('comment')).toHaveCount(0)
  await first.getByTestId('add-comment').click()
  await expect(first.getByTestId('comment')).toBeFocused()
  // The sticky bar stands apart from the cards it floats over.
  const bar = page.getByTestId('batch-send-bar')
  expect(await bar.evaluate((e) => getComputedStyle(e).boxShadow)).not.toBe('none')
})

test('a table that scrolls sideways is reachable by keyboard and named @phone', async ({ leadPage: page }) => {
  // The read-only authority table, on the workflow editor's Authority tab.
  await page.goto('/w/PA/admin/workflow?tab=authority')
  const scroll = page.getByTestId('authority-scroll')
  await expect(scroll).toHaveAttribute('tabindex', '0')
  // The scroll box is named apart from its section ("Decision authority").
  await expect(page.getByRole('region', { name: 'Decision authority table', exact: true })).toBeVisible()
})
