// Playwright test 15 (plan section 9): axe colour contrast (an automated
// accessibility check) on the board and the ticket page; slice 2b adds
// Decide and the decision card in each of its results; the look step adds
// Team, the account page and a form page (New ticket). Every page runs in
// the four looks, Slate and Graphite, each dark and light (look step plan,
// section 7). The pages hold what their contrast depends on: cards with
// labels and assignees, a waiting update, a human-only move, an agent's
// activity, a request waiting on the viewer, and a field's error.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { askToEnrol } from './support/approve'
import { answer, LINT_TEXT, queueItems, raise, undoWindow } from './support/decision'
import { boardReady, expect, test } from './support/fixtures'
import { LOOKS, lookName, pickMove, setLook } from './support/ticket'

async function contrast(page: Page, what: string, atLeast = 10) {
  // A control that has just changed eases into its colours (the kit's
  // transitions): the colours are read once they have settled.
  await page.waitForFunction(() => document.getAnimations().every((a) => !(a instanceof CSSTransition) || a.playState !== 'running'))
  const r = await new AxeBuilder({ page }).withRules(['color-contrast']).analyze()
  const found = r.violations.flatMap((v) => v.nodes.map((n) => `${what}: ${n.target.join(' ')}: ${n.failureSummary?.replace(/\s+/g, ' ')}`))
  expect(found, `${what}: colour contrast`).toEqual([])
  // The rule ran on real nodes, not on an empty page.
  expect(r.passes.find((p) => p.id === 'color-contrast')?.nodes.length ?? 0, what).toBeGreaterThanOrEqual(atLeast)
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`colour contrast on the board and the ticket page, ${theme}`, async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const t = (await lead.web.call('GET', '/v1/tickets/PA-1')).body.ticket
    want(await lead.web.call('PATCH', '/v1/tickets/PA-1', { expected_version: t.version, assignees: ['impl-1'] }), 200, 'ticket.update')
    want(await impl.session.call('PATCH', '/v1/tickets/PA-1', { expected_version: t.version + 1, title: 'Checkout flow: show the total before payment' }), 200, 'ticket.update')

    await setLook(lead, look, { page, path: '/w/PA/board' })
    await boardReady(page)
    // A move by the agent waits behind the updates control, which is checked too.
    const p2 = (await lead.web.call('GET', '/v1/tickets/PA-2')).body.ticket
    want(await impl.session.call('POST', '/v1/tickets/PA-2/transition', { expected_version: p2.version, to: 'ready' }), 200, 'ticket.transition')
    await expect(page.getByTestId('updates')).toBeVisible()
    await contrast(page, `board (${theme})`)

    // The ticket page's slice 2a parts: the summary with a tag, an open
    // finding and question, evidence, a hand-off, collapsed entries.
    const entry = (body: Record<string, unknown>) => impl.session.call('POST', '/v1/tickets/PA-1/entries', { idempotency_key: `contrast:${theme}:${body.type}:${Math.random()}`, ...body })
    const s1 = (await lead.web.call('GET', '/v1/tickets/PA-1/summary')).body.summary
    want(await lead.web.call('PATCH', '/v1/tickets/PA-1/summary', { expected_version: s1.version, status: 'Rounding **fixed** in `9c41e7a`.', status_confidence: 'inferred' }), 200, 'summary.update')
    want(await entry({ type: 'status', body: 'An older status.' }), 201, 'entry.append')
    want(await entry({ type: 'status', body: 'The newer status, with [a link](https://ci.example.org/runs/1).' }), 201, 'entry.append')
    want(await entry({ type: 'finding', body: 'Zero-value lines round to -0.00.', fields: { severity: 'blocker', at: 'checkout/totals.go:88' } }), 201, 'entry.append')
    want(await entry({ type: 'question', body: 'Which applies first?', fields: { addressee: 'lead' } }), 201, 'entry.append')
    want(await entry({ type: 'evidence', body: '50 of 50 runs pass.', confidence: 'verified', evidence: [{ url: 'https://ci.example.org/runs/8812' }], fields: { evidence_key: 'checkout-runs' } }), 201, 'entry.append')
    want(await entry({ type: 'handoff', fields: { stopped_at: 'F1 reproduced.', next: ['Fix the rounding'] } }), 201, 'entry.append')
    await page.goto('/t/PA-1')
    await expect(page.getByTestId('activity')).toContainText('impl-1 (implementer) on box-a')
    await expect(page.getByTestId('collapsed-entry').first()).toBeVisible()
    await contrast(page, `ticket page (${theme})`, 30)

    // The summary editor and the composer, open.
    await page.getByTestId('edit-summary').click()
    await expect(page.getByTestId('summary-editor')).toBeVisible()
    await contrast(page, `summary editor (${theme})`, 30)
    await page.getByTestId('summary-editor').getByRole('button', { name: 'Cancel' }).click()
    // The composer at the activity's end (the owner's report F3), as a question with its addressee, and Ask….
    const inline = page.getByTestId('composer-inline')
    await inline.getByLabel('Type').selectOption('question')
    await inline.getByLabel('New entry').focus()
    await contrast(page, `composer (${theme})`, 30)
    await inline.getByLabel('Type').selectOption('note')
    await page.getByTestId('ask-question').click()
    await expect(page.getByTestId('ask-dialog')).toBeVisible()
    await contrast(page, `Ask… (${theme})`, 8)
    await page.keyboard.press('Escape')

    // The missing-fields dialog's colours too; a modal leaves the page behind it inert.
    // The header's Move (round 1, R1-19).
    await pickMove(page, 'PA-1', 'wont-fix')
    await expect(page.getByRole('dialog')).toBeVisible()
    await contrast(page, `move dialog (${theme})`, 4)
  })
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`colour contrast on Decide and the decision card, ${theme}`, async ({ leadPage: page, lead }) => {
    await undoWindow(page, 0)
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
    const t = (await lead.web.call('GET', '/v1/tickets/PA-1')).body.ticket.key
    const overdue = await raise(impl.session, { question: 'Which locale formats the totals?', blocks: [t], urgency: 'urgent', default: { option: 'A', deadline: Date.now() + 1_000, on_deadline: 'keep_waiting' } })
    await raise(impl.session, { question: 'Do gift cards apply before shipping?', urgency: 'high' })
    const tech = await raise(impl.session, { question: 'Snap icons to whole pixels?', kind: 'technical', addressee: 'role:reviewer', requires_ratification: true })
    want(await answer(rev.session, tech.key, { kind: 'option', option: 'B', comment: 'Agree; cap the cache.' }), 201, 'decision.answer')
    await page.waitForTimeout(1_200)

    await setLook(lead, look, { page, path: '/decide' })
    // The queue: rows, and on a phone the tab's first decision open as its card (R121b).
    await expect(queueItems(page)).toHaveCount(2)
    await contrast(page, `Decide (${theme})`)
    await page.getByRole('tab', { name: /Ratify/ }).click()
    await expect(queueItems(page)).toHaveCount(1)
    await contrast(page, `Decide, Ratify (${theme})`)

    // The card: the recommendation, a chosen option, Change, its details (open by default, R99), then a lint refusal.
    await page.goto(`/d/${overdue.key}`)
    const card = page.getByTestId('decision-card')
    await card.getByTestId('option').nth(1).click()
    await card.getByTestId('mode-change').click()
    await card.getByTestId('change-text').fill(LINT_TEXT)
    await expect(card.getByTestId('card-details')).toBeVisible()
    await contrast(page, `decision card (${theme})`, 20)
    await page.getByTestId('send').click()
    await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'lint')
    await contrast(page, `decision card, refused by the lint (${theme})`, 20)
    await card.getByTestId('change-text').fill('B, but only for new carts.')
    await page.getByTestId('send').click()
    await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
    await contrast(page, `decision card, sent (${theme})`, 20)
    // The ticket's decisions block, with the answer in force.
    await page.goto(`/t/${t}`)
    await expect(page.getByTestId('block-decision')).toHaveCount(1)
    await contrast(page, `ticket with a decision (${theme})`, 20)
  })
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`colour contrast on Team, the account page and New ticket, ${theme}`, async ({ leadPage: page, lead, baton }) => {
    // Team of PA: an agent opened to its connections, a person, and a
    // request to connect waiting on the viewer (Waiting for you).
    await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    want(await lead.web.call('POST', '/v1/people', { handle: 'qa' }), 201, 'person.create')
    want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'qa', access: 'member', roles: [] }), 201, 'member.add')
    await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-n' })
    await setLook(lead, look, { page, path: '/team?ws=PA&open=impl-1' })
    await expect(page.locator('[data-testid="team-connections"][data-agent="impl-1"]')).toBeVisible()
    await expect(page.getByTestId('waiting-count')).toBeVisible()
    await contrast(page, `Team (${theme})`)

    // The account page: Appearance's cards and previews, Keyboard's switch,
    // the forms and the connections lead answers for.
    await page.goto('/me')
    await expect(page.getByTestId('setting-appearance')).toBeVisible()
    await expect(page.getByTestId('my-connection').first()).toBeVisible()
    await contrast(page, `the account page (${theme})`)
    // Keyboard's switch, off, then on again.
    await page.getByTestId('shortcuts-switch').click()
    await expect(page.getByText('Single-key shortcuts off.')).toBeVisible()
    await contrast(page, `the account page, single keys off (${theme})`)
    await page.getByTestId('shortcuts-switch').click()
    await expect(page.getByText('Single-key shortcuts on.')).toBeVisible()

    // A form page: New ticket, with a field's error shown.
    await page.goto('/w/PA/new')
    const form = page.getByTestId('new-ticket')
    await form.getByRole('button', { name: 'Create ticket' }).click()
    await expect(form.getByText('Required.').first()).toBeVisible()
    await contrast(page, `New ticket (${theme})`)
  })
}
