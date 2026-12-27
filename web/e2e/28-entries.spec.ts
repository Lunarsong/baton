// Playwright test 28 (slice 2a plan, sections 6 and 7): typed entries in
// the browser. The composer writes each type with its own fields; a
// correction collapses its target to a line naming it, and Expand reads
// it whole; a finding is resolved from its menu; an answer from the
// question's addressee closes it; the filter chips narrow the stream; new
// entries from others wait behind "n new entries".
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { openPicker } from './support/picker'
import { opensAsNote } from './support/reply'
import { ageSummarySignal, append, editSummary, key, newTicket, openTicket } from './support/ticket'

test('the composer at rest takes one press on a bar button: Use a template… opens under it, and the tools come in as the press ends (review-46a F1) @webkit', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Entries: one press on a box at rest', { goal: 'A press on the composer’s bar lands on its button.' })
  want(await lead.web.call('POST', '/v1/workspaces/PA/templates/press-note', { target_kind: 'entry', target: 'note', fields: [], sections: [{ heading: 'What' }], idempotency_key: key('tpl') }), 200, 'template.create')
  await openTicket(page, ticket)
  const composer = page.getByTestId('composer-inline')
  const tpl = composer.getByTestId('composer-template')
  await tpl.scrollIntoViewIfNeeded()
  // At rest: the text and the bar, no tools.
  await expect(composer.getByTestId('md-toolbar')).toBeHidden()
  // One press as a hand gives it, held 90 ms: the button stays under it until it ends.
  const b = (await tpl.boundingBox())!
  await page.mouse.move(b.x + b.width / 2, b.y + b.height / 2)
  await page.mouse.down()
  await page.waitForTimeout(90)
  expect(Math.round((await tpl.boundingBox())!.y)).toBe(Math.round(b.y))
  await page.mouse.up()
  await expect(tpl).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByTestId('composer-template-panel').getByTestId('composer-template-item')).toHaveCount(1)
  await expect(composer.getByTestId('md-toolbar')).toBeVisible()
})

test('each type from the composer, with its own fields @webkit', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Entries: one of each', { goal: 'Every entry type is written from the page.' })
  await openTicket(page, ticket)
  await expect(page.getByTestId('stream-empty')).toBeVisible()

  // The composer at the activity's end (the owner's report F3): the type, its fields, Post; the text clears.
  const count = async () => want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries`, undefined, { state: 'all', limit: 50 }), 200, 'entry.list').entries.length
  const add = async (type: string, fill: (d: Locator) => Promise<void>) => {
    const before = await count()
    const d = page.getByTestId('composer-inline')
    await d.getByLabel('Type').selectOption(type)
    await fill(d)
    await d.getByTestId('composer-add').click()
    await expect.poll(count).toBe(before + 1)
    // Every text the composer then shows is clear, whichever type's fields it shows.
    await expect(d.locator('textarea').first()).toBeVisible()
    for (const area of await d.locator('textarea').all()) await expect(area).toHaveValue('')
  }
  await add('note', (d) => d.getByLabel('New entry').fill('The receipt lists the discount first.'))
  await add('status', (d) => d.getByLabel('New entry').fill('Rounding fixed; CI running.'))
  await add('question', async (d) => {
    await d.getByLabel('New entry').fill('Should the receipt show the gift card last?')
    // The asker is never offered (ruling R94): lead, the only human member, asks any human.
    const panel = await openPicker(d.getByTestId('composer-addressee'))
    await expect(panel.locator('[role="option"][data-value="lead"]')).toHaveCount(0)
    await panel.locator('[role="option"][data-value="any_human"]').click()
    await expect(panel).toHaveCount(0)
  })
  await add('evidence', async (d) => {
    await d.getByLabel('Evidence key').fill('checkout-runs')
    await d.getByLabel('New entry').fill('50 of 50 combined-code runs pass.')
    await d.getByLabel('Confidence').selectOption('verified')
    await expect(d.getByText('A verified tag needs evidence')).toBeVisible()
    await d.getByLabel('Evidence', { exact: true }).fill('https://ci.example.org/runs/8812')
  })
  await add('finding', async (d) => {
    await d.getByLabel('Severity').selectOption('blocker')
    await d.getByLabel('Where').fill('checkout/totals.go:88')
    await d.getByLabel('New entry').fill('Zero-value lines round to -0.00.')
  })
  await add('handoff', async (d) => {
    await d.getByLabel('Stopped at').fill('F1 reproduced at 9c41e7a.')
    await d.getByLabel('Next steps').fill('Fix the rounding\nRe-run the suite')
    // Where the work is folds behind its optional disclosure (round 3, R3-34).
    await d.getByTestId('composer-where').locator('summary').click()
    await d.getByLabel('Branch').fill('fix/checkout-totals')
  })
  // After a hand-off the composer starts again: its default type, a note, empty (R183, B2-G15).
  await expect(page.getByTestId('composer-inline').getByTestId('composer-type')).toHaveValue('note')
  await expect(page.getByTestId('composer-inline').locator('textarea[name="body"]')).toHaveValue('')

  const list = want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries`, undefined, { state: 'all', limit: 50 }), 200, 'entry.list').entries
  expect(list.map((e: { type: string }) => e.type)).toEqual(['handoff', 'finding', 'evidence', 'question', 'status', 'note'])
  const finding = list.find((e: { type: string }) => e.type === 'finding')
  expect(finding).toMatchObject({ number: 'F1', severity: 'blocker', at: 'checkout/totals.go:88', state: 'open' })
  expect(list.find((e: { type: string }) => e.type === 'evidence')).toMatchObject({ evidence_key: 'checkout-runs', confidence: 'verified' })
  expect(list.find((e: { type: string }) => e.type === 'question')).toMatchObject({ addressee: 'any_human', state: 'open' })

  // At a glance counts them, and the timeline shows each (the owner's report
  // F3).
  await expect(page.getByTestId('glance-findings')).toContainText('1 open')
  await expect(page.getByTestId('glance-questions')).toContainText('1 open')
  await expect(page.getByTestId('glance-evidence')).toContainText('1 current')
  await expect(page.getByTestId('handoff-line')).toContainText('by lead')
  const stream = page.getByTestId('stream')
  await expect(stream.locator('[data-entry][data-type="finding"]')).toContainText('Finding F1')
  await expect(stream.locator('[data-entry][data-type="finding"]')).toContainText('Zero-value lines round to -0.00.')
  await expect(stream.locator('[data-entry][data-type="question"]')).toContainText('Should the receipt show the gift card last?')
  await expect(stream.locator('[data-entry][data-type="question"]').getByTestId('entry-to')).toHaveText('to any human')
  await expect(stream.locator('[data-entry][data-type="evidence"]')).toContainText('checkout-runs')
  const handoff = stream.locator('[data-entry][data-type="handoff"]')
  await expect(handoff).toContainText('F1 reproduced at 9c41e7a.')
  await expect(handoff).toContainText('Fix the rounding')
})

test('a correction collapses its target naming it; resolve, reply and answer; filters', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const ticket = await newTicket(lead.web, 'Entries: correct, resolve, answer', { goal: 'Entries close as they should.' })
  const wrong = await append(impl.session, ticket, { type: 'note', body: 'Rounding happens before the discount.' })
  const finding = await append(impl.session, ticket, { type: 'finding', body: 'Zero-value lines round to -0.00.', fields: { severity: 'blocker', at: 'checkout/totals.go:88' } })
  const question = await append(impl.session, ticket, { type: 'question', body: 'Which applies first, the code or the card?', fields: { addressee: 'lead' } })
  await openTicket(page, ticket)

  // Reply on the agent's finding (BAT-78), beside its "…": a note to impl-1,
  // which impl-1's needs name. What the ticket's box already holds stays.
  const box = page.getByTestId('composer-inline').getByLabel('New entry')
  await box.fill('Half a thought.')
  const replyTo = page.locator(`[data-entry="${finding}"]`).getByTestId('entry-reply-to')
  const [at, dots] = [(await replyTo.boundingBox())!, (await page.locator(`[data-entry="${finding}"]`).getByTestId('entry-menu').boundingBox())!]
  expect([at.y, at.height, Math.round(at.x + at.width) <= Math.round(dots.x)]).toEqual([dots.y, dots.height, true])
  if (test.info().project.name === 'phone') expect(Math.min(at.width, at.height)).toBeGreaterThanOrEqual(44)
  // Where a head is full, its time is short and whole, never cut away.
  if (test.info().project.name === 'phone') {
    await page.setViewportSize({ width: 360, height: 844 })
    const time = page.locator(`[data-entry="${wrong}"] header time`)
    expect(await time.evaluate((e: HTMLElement) => [e.innerText, e.scrollWidth <= e.clientWidth])).toEqual(['now', true])
    await page.setViewportSize({ width: 390, height: 844 })
  }
  await replyTo.click()
  const toImpl = await opensAsNote(page, 'impl-1', ticket)
  await page.keyboard.type('which currency?')
  await toImpl.getByTestId('composer-add').click()
  await expect(toImpl).toBeHidden()
  const told = page.locator('[data-testid="entry"][data-type="note"]').filter({ hasText: 'which currency?' })
  await expect(told).toBeVisible()
  const fyi = want(await impl.session.call('GET', '/v1/needs'), 200, 'needs.get').sections.find((x: { section: string }) => x.section === 'fyi')
  expect(fyi.checks.map((c: { source: string; object: string }) => [c.source, c.object])).toEqual([['mention', await told.getAttribute('data-entry')]])
  await expect(box).toHaveValue('Half a thought.')
  await box.fill('')

  // Correct the agent's note: it collapses to a line naming the correction.
  const note = page.locator(`[data-entry="${wrong}"]`)
  // Correct is in the entry's "…" menu (round 1, R1-17).
  await note.getByTestId('entry-menu').click()
  await page.getByRole('dialog').getByTestId('entry-correct').click()
  const correct = page.getByRole('dialog', { name: 'Correct an entry' })
  await expect(correct.getByTestId('composer-target')).toContainText('Rounding happens before the discount.')
  await correct.getByLabel('Text').fill('Rounding happens after the discount; the bug is the gift-card order.')
  await correct.getByTestId('composer-add').click()
  await expect(correct).toBeHidden()
  const collapsedNote = page.locator(`[data-testid="collapsed-entry"][data-entry="${wrong}"]`)
  await expect(collapsedNote).toBeVisible()
  const why = collapsedNote.getByTestId('collapsed-why')
  await expect(why).toContainText('corrected by')
  const correction = want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries/${wrong}`), 200, 'entry.get').entry
  expect(correction.why.by).toMatch(/^e_/)
  // The link names the correction by its type and time (polish batch, audit F16); its id is in the title.
  await expect(why.getByRole('link')).toHaveText(/^the correction of \d\d:\d\d$/)
  await expect(why.getByRole('link')).toHaveAttribute('title', correction.why.by)
  await collapsedNote.getByTestId('expand').click()
  await expect(page.getByTestId('entry-whole').filter({ hasText: 'Rounding happens before the discount.' })).toBeVisible()

  // Resolve the finding from its menu, with a revision.
  await page.locator(`[data-entry="${finding}"]`).getByTestId('entry-menu').click()
  const menu = page.getByRole('dialog', { name: /F1 blocker finding/i })
  await menu.getByRole('button', { name: /^Resolve/ }).click()
  await menu.getByLabel('Resolved by').selectOption('revision')
  await menu.getByLabel('Revision').fill('9c41e7a')
  await menu.getByTestId('move-submit').click()
  await expect(menu).toBeHidden()
  await expect(page.locator(`[data-testid="collapsed-entry"][data-entry="${finding}"]`)).toContainText('resolved')
  await expect(page.getByTestId('glance-findings')).toContainText('None open')
  expect(want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries/${finding}`), 200, 'entry.get').entry).toMatchObject({ state: 'resolved', resolution: { revision: '9c41e7a' } })

  // lead, the addressee, replies: the answer closes the question.
  await page.locator(`[data-entry="${question}"]`).getByTestId('entry-reply').click()
  const reply = page.getByRole('dialog', { name: 'Reply to the question' })
  await reply.getByLabel('Text').fill('The code first; list it above the card on the receipt.')
  await reply.getByTestId('composer-add').click()
  await expect(reply).toBeHidden()
  // Nothing open is left: At a glance says so on each line.
  await expect(page.getByTestId('glance-questions')).toContainText('None open · 1 answered')
  // The note and the finding have collapsed, each to its line; the question
  // stays whole, and its answer is an item of its own after it, to which its
  // "1 answer" leads (R121b).
  await expect(page.locator(`[data-testid="collapsed-entry"][data-entry="${wrong}"]`)).toBeVisible()
  await expect(page.locator(`[data-testid="collapsed-entry"][data-entry="${finding}"]`)).toBeVisible()
  const asked = page.locator(`[data-testid="entry"][data-entry="${question}"]`)
  await expect(asked).toHaveAttribute('data-state', 'answered')
  const answered = page.locator('[data-testid="entry"][data-type="answer"]')
  await expect(answered).toContainText('The code first; list it above the card on the receipt.')
  await expect(answered.getByTestId('entry-answer-to')).toHaveText(/^to impl-1’s question of \d\d:\d\d$/)
  await asked.getByTestId('entry-answers').click()
  await expect(answered).toBeFocused()

  // Filters: the Findings chip; then only entries by agents, then by humans,
  // behind Filter (the owner's report F3: the chips with counts are in view,
  // the rest behind one quiet control).
  const chips = page.getByTestId('filters-chips')
  await expect(chips.locator('[data-chip="finding"]')).toContainText('1')
  await chips.locator('[data-chip="finding"]').click()
  await expect(page.locator('[data-entry]')).toHaveCount(1)
  await expect(page.getByTestId('stream-count')).toContainText('1 of 1 entry matching')
  await chips.locator('[data-chip="all"]').click()
  await filter(page, (f) => f.getByLabel('Author').selectOption('agent'))
  await expect(page.getByTestId('stream-count')).toContainText('3 of 3 entries matching')
  await filter(page, (f) => f.getByLabel('Author').selectOption('human'))
  await expect(told).toBeVisible()
  await expect(page.getByTestId('stream-count')).toContainText('3 of 3 entries matching')
})

/** Sets a filter behind Filter: under the activity's head, or on a phone in the full-screen filters dialog. */
async function filter(page: Page, set: (f: Locator) => Promise<unknown>) {
  if (test.info().project.name === 'phone') {
    await page.getByTestId('filters-open').click()
    const d = page.getByRole('dialog', { name: 'Filter entries' })
    await set(d.getByTestId('filters'))
    await d.getByRole('button', { name: 'Show entries' }).click()
    await expect(d).toBeHidden()
    return
  }
  const panel = page.getByTestId('filters')
  if (!(await panel.isVisible())) await page.getByTestId('filters-open').click()
  await set(panel)
}

test("another's new entries wait behind n new entries while the pointer is on the timeline, and load at once, marked new, when it is not (R175)", async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const ticket = await newTicket(lead.web, 'Entries: live', { goal: 'Nothing moves under the reader.' })
  const first = await append(impl.session, ticket, { type: 'note', body: 'First note.' })
  await openTicket(page, ticket)
  await expect(page.locator('[data-entry]')).toHaveCount(1)
  await page.locator('[data-entry]').first().hover()
  await append(impl.session, ticket, { type: 'note', body: 'Second note.' })
  await append(impl.session, ticket, { type: 'status', body: 'Third: a status.' })
  await expect(page.getByTestId('new-entries')).toHaveText('2 new entries: show')
  // Nothing moved meanwhile.
  await expect(page.locator('[data-entry]')).toHaveCount(1)
  await expect(page.locator('[data-entry]').first()).toHaveAttribute('data-entry', first)
  await page.getByTestId('new-entries').click()
  await expect(page.locator('[data-entry]')).toHaveCount(3)
  await expect(page.getByTestId('new-entries')).toHaveCount(0)
  // The pointer and the focus away from the timeline: the next loads at once, marked new.
  await page.mouse.move(0, 0)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await append(impl.session, ticket, { type: 'note', body: 'Fourth note.' })
  await expect(page.locator('[data-entry]')).toHaveCount(4)
  await expect(page.locator('[data-entry]').last()).toHaveAttribute('data-fresh', '')
  await expect(page.getByTestId('stream-arrived')).toHaveText('1 new entry shown')
  await expect(page.getByTestId('new-entries')).toHaveCount(0)
  // The status is in the top screen's history of signals: the summary is behind 30 minutes later, not now.
  // No flag shows no line (round 1, R1-16).
  await expect(page.getByTestId('flag-behind')).toHaveCount(0)
})

test('summary behind: the flag on the ticket and the board card say so, with an icon, and an edit clears it', async ({ leadPage: page, lead, baton }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const ticket = await newTicket(lead.web, 'Entries: the summary falls behind', { goal: 'The summary keeps up.', status: 'Started.' })
  await append(impl.session, ticket, { type: 'status', body: 'Rounding fixed; the summary does not say so yet.' })
  await openTicket(page, ticket)
  await expect(page.getByTestId('flag-behind')).toHaveCount(0)
  // Test only: 31 minutes pass for the signal (the server's clock cannot move here).
  await ageSummarySignal(baton, ticket)
  await page.reload()
  await expect(page.getByTestId('flag-behind')).toContainText('Summary behind: it does not reflect a status entry from 31 min ago')
  await expect(page.getByTestId('flag-behind').locator('svg')).toHaveCount(1)
  await page.goto('/w/PA/board')
  const card = page.locator(`[data-testid="card"][data-key="${ticket}"]`)
  await expect(card).toContainText('Summary behind')
  await expect(card.getByText('Summary behind').locator('svg')).toHaveCount(1)

  await editSummary(lead.web, ticket, { status: 'Rounding fixed.' })
  await page.goto(`/t/${ticket}`)
  await expect(page.getByTestId('flag-behind')).toHaveCount(0)
})
