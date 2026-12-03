// Playwright test 34 (slice 2b plan, sections 6 and 7; appendix F20; ruling
// R45): batch mode stacks the page's cards with one Send and one undo
// window, then shows each card's own result: one sent, one amended since it
// was read (so not answered), one refused by the lint with its words kept
// and nothing stored. Undo stops the whole batch.
import { agentOn, want } from './support/api'
import { decision, LINT_PATH, LINT_TEXT, queueItems, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { openPicker } from './support/picker'
import { scrollsSideways } from './support/ticket'

test('a batch sends once, then each card shows its own result; undo stops it all @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 2_500)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const fine = await raise(impl.session, { question: 'Batch: which rounding mode do receipts use?', urgency: 'urgent' })
  const amended = await raise(impl.session, { question: 'Batch: do gift cards apply before shipping?', urgency: 'high' })
  const linted = await raise(impl.session, { question: 'Batch: where is the trace of the failing run?', urgency: 'normal' })

  await page.goto('/decide')
  await expect(queueItems(page)).toHaveCount(3)
  await page.getByTestId('batch-toggle').click()
  const cards = page.getByTestId('decision-card')
  await expect(cards).toHaveCount(3)
  const card = (k: string) => page.locator(`[data-testid="decision-card"][data-key="${k}"]`)

  // Undo first: nothing is sent.
  await card(fine.key).getByTestId('option').first().click()
  await page.getByTestId('batch-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('sending')).toBeVisible()
  await page.getByTestId('undo').click()
  await page.waitForTimeout(3_000)
  expect((await decision(lead.web, fine.key)).state).toBe('open')

  // Three answers: an option, a change to a decision about to be amended, and words the lint refuses.
  await card(amended.key).getByTestId('option').nth(1).click()
  await card(amended.key).getByTestId('mode-change').click()
  await card(amended.key).getByTestId('change-text').fill('B, but only for new carts.')
  await card(linted.key).getByTestId('mode-other').click()
  await card(linted.key).getByTestId('other-text').fill(LINT_TEXT)
  const lintDraft = await card(linted.key).getByTestId('other-text').inputValue()
  await expect(page.getByTestId('batch-send-bar').getByTestId('send')).toHaveText('Send 3 answers')
  await page.getByTestId('batch-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('sending')).toBeVisible()
  // The decision is amended inside the window, after the card read it.
  const v = (await decision(impl.session, amended.key)).version
  want(await impl.session.call('PATCH', `/v1/decisions/${amended.key}`, { expected_version: v, question: 'Batch: do gift cards apply before shipping, and before tax?', idempotency_key: `e2e:amend:${amended.key}` }), 200, 'decision.amend')

  // In words a first-timer follows (round 1, R1-20).
  await expect(page.getByTestId('batch-summary')).toHaveText('1 sent, 1 amended since read, 1 not sent: words to change, kept as written.', { timeout: 10_000 })
  await expect(card(fine.key).getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await expect(card(amended.key).getByTestId('card-result')).toHaveAttribute('data-outcome', 'amended')
  await expect(card(amended.key).getByTestId('card-result')).toContainText('before tax')
  await expect(card(linted.key).getByTestId('card-result')).toHaveAttribute('data-outcome', 'lint')
  await expect(card(linted.key).getByTestId('lint-mark')).toHaveText(LINT_PATH)
  // The draft is kept, as typed.
  await expect(card(linted.key).getByTestId('other-text')).toHaveValue(lintDraft)

  // Facts: one answered, the amended one still open, nothing stored for the refused one.
  expect((await decision(lead.web, fine.key)).state).toBe('answered')
  const a = await decision(lead.web, amended.key)
  expect(a.state).toBe('open')
  expect(a.answers ?? []).toHaveLength(0)
  const l = await decision(lead.web, linted.key)
  expect(l.state).toBe('open')
  expect(l.answers ?? []).toHaveLength(0)

  // The amended card is read again before it can be sent: until then only the refused words count.
  // The bar's words (round 1, R1-74).
  await expect(page.getByTestId('batch-send-bar').getByTestId('send-summary')).toHaveText('1 answer ready to send · 1 card to read again')
  await card(amended.key).getByTestId('reread').click()
  await expect(card(amended.key).getByTestId('card-question')).toHaveText('Batch: do gift cards apply before shipping, and before tax?')
  await card(linted.key).getByTestId('other-text').fill('👍🏽 The trace is attached to the run, as run 3.')
  await expect(page.getByTestId('batch-send-bar').getByTestId('send')).toHaveText('Send 2 answers')
  await page.getByTestId('batch-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('batch-summary')).toHaveText('2 sent.', { timeout: 10_000 })
  expect((await decision(lead.web, amended.key)).effective_answer.text).toBe('B, but only for new carts.')
  expect((await decision(lead.web, linted.key)).effective_answer.text).toBe('👍🏽 The trace is attached to the run, as run 3.')
  expect(await scrollsSideways(page)).toBe(false)
})

// The slice 2b review (r-14): each card of a batch is judged by its own
// workspace, so a card from a second project offers that project's agents
// and roles as delegates, never the first project's.
test('a batch offers each card the delegates of its own workspace', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PZ', name: 'Packaging', admin: 'lead' }), 201, 'workspace.create')
  const implA = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const implZ = await agentOn(lead.web, 'PZ', 'pack-1', 'box-z', 'packager')
  const a = await raise(implA.session, { question: 'Batch PA: which rounding mode do receipts use?' })
  const z = await raise(implZ.session, { question: 'Batch PZ: which archive format do releases use?' }, 'PZ')

  await page.goto('/decide')
  await expect(queueItems(page)).toHaveCount(2)
  await page.getByTestId('batch-toggle').click()
  const card = (k: string) => page.locator(`[data-testid="decision-card"][data-key="${k}"]`)
  for (const [k, mine, theirs] of [
    [a.key, 'impl-1', 'pack-1'],
    [z.key, 'pack-1', 'impl-1'],
  ]) {
    await card(k).getByTestId('mode-delegate').click()
    const picker = card(k).getByTestId('delegate-to')
    const panel = await openPicker(picker)
    await expect(panel.locator(`[role="option"][data-value="${mine}"]`)).toHaveCount(1)
    await expect(panel.locator(`[role="option"][data-value="${theirs}"]`)).toHaveCount(0)
    await panel.getByRole('combobox').press('Escape')
  }
})
