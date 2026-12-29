// Playwright test 30 (slice 2a plan, sections 6 and 7; appendix C4): the
// ticket on a phone, below 700 pixels. The blocks come in C4's phone order
// (header, summary, flags, decisions, at a glance, the activity, details);
// Ask… and the filters fill the screen, and the composer at the activity's
// end fits it; tap targets are at least 44 pixels; nothing scrolls sideways,
// even with wide code, tables and long addresses. It runs only in the
// 390x844 touch project.
import type { Locator } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket, scrollsSideways } from './support/ticket'

async function height(l: Locator): Promise<number> {
  return (await l.boundingBox())?.height ?? 0
}

test.describe('@phone', () => {
  test('a finding’s “from” and the review it leads to stand a space apart', async ({ leadPage: page, lead }) => {
    const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-r', 'reviewer')
    const ticket = await newTicket(lead.web, 'Phone: a review with a finding')
    want(await rev.session.call('POST', `/v1/tickets/${ticket}/reviews`, { idempotency_key: 'phone-review', verdict: 'NOT-READY', body: 'Ran the suite.', findings: [{ severity: 'minor', text: 'The empty list has no words.' }] }), 200, 'review.submit')
    await openTicket(page, ticket)
    const link = page.getByTestId('entry-refs').getByRole('link', { name: /^the review of/ })
    await expect(link).toBeVisible()
    const gap = await link.evaluate((a) => {
      const word = document.createRange()
      word.setStart(a.parentNode!, 0)
      word.setEndBefore(a)
      return a.getBoundingClientRect().left - word.getBoundingClientRect().right
    })
    expect(gap, 'a space between from and the review').toBeGreaterThan(2)
  })

  test('phone order, collapsed blocks, full-screen composer and filters, 44-pixel targets, no sideways scroll', async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const long = `https://ci.example.org/runs/${'a'.repeat(220)}`
    const ticket = await newTicket(lead.web, 'Phone: the ticket on a small screen, with a title long enough to wrap', {
      goal: `The ticket reads well on a phone; see ${long}`,
      status: 'Checked at 390 pixels.',
      next_step: 'Check the composer.',
      notes: '```\n' + 'const total = subtotal + tax + shipping - discount - giftCard'.repeat(4) + '\n```',
      // A CI address an agent sent as the status's evidence: History draws it
      // as text, and it must wrap there too (round 2, R2-05).
      status_confidence: 'verified',
      status_evidence: [{ url: long }],
    })
    await append(impl.session, ticket, { type: 'finding', body: 'The composer overflows.', fields: { severity: 'major', at: 'web/src/pages/ticket/Composer.tsx:1' } })
    await append(impl.session, ticket, { type: 'question', body: 'Is 44 pixels enough?', fields: { addressee: 'lead' } })
    await append(impl.session, ticket, { type: 'evidence', body: `The run: ${long}`, fields: { evidence_key: 'phone-run' } })
    // A phone shows a block only when it holds something (round 2, R2-39), so
    // the ticket has a hand-off for the hand-off block to show; the note with
    // the wide table comes after it, so it is not collapsed by it.
    await append(impl.session, ticket, { type: 'handoff', fields: { stopped_at: 'Checked the composer at 390 pixels.', next: ['Check the filters'] } })
    await append(impl.session, ticket, { type: 'note', body: `| a | b | c | d | e | f | g |\n|---|---|---|---|---|---|---|\n| ${'wide cell | '.repeat(7)}\n\n${long}` })
    await openTicket(page, ticket)

    // C4's phone order, as ticket.html stacks below 1,000 pixels (the owner's report F3): header, summary, flags,
    // decisions, at a glance, then the activity and the details, in the
    // page's own order too, as a keyboard and a screen reader meet them.
    const blocks = ['header', 'summary', 'flags', 'decisions', 'glance', 'activity', 'details']
    const order = await page.evaluate(() => Array.from(document.querySelectorAll('[data-block]')).map((e) => e.getAttribute('data-block')))
    expect(order).toEqual(blocks)
    const tops = await Promise.all(blocks.filter((b) => b !== 'flags').map(async (b) => (await page.locator(`[data-block="${b}"]`).boundingBox())!.y))
    expect([...tops].sort((a, b) => a - b)).toEqual(tops)
    // At a glance: one 44-pixel line each, its count at the right; a line
    // leads into the activity, filtered to it.
    for (const b of ['findings', 'questions', 'evidence', 'handoff']) expect(await height(page.getByTestId(`glance-${b}`)), `${b}: a 44-pixel target`).toBeGreaterThanOrEqual(44)
    await expect(page.getByTestId('glance-findings')).toContainText('1 open')
    await page.getByTestId('glance-findings').tap()
    await expect(page.getByTestId('filters-chips').locator('[data-chip="finding"]')).toHaveAttribute('aria-checked', 'true')
    await expect(page.locator('[data-entry]')).toHaveCount(1)
    await expect(page.getByTestId('stream')).toContainText('The composer overflows.')
    // The open ones: the state filter behind Filter says so.
    await expect(page.getByTestId('filters-open')).toHaveText('Filter · 1')
    expect(await scrollsSideways(page)).toBe(false)

    // Targets: Ask, Edit, Move, the chips, Filter, Post and an entry's buttons.
    for (const id of ['ask-question', 'move-ticket', 'edit-summary', 'filters-open', 'composer-add']) expect(await height(page.getByTestId(id)), id).toBeGreaterThanOrEqual(44)
    for (const chip of await page.getByTestId('filters-chips').locator('[data-chip]').all()) expect(await height(chip)).toBeGreaterThanOrEqual(44)
    // An entry's "…", which holds Correct (round 1, R1-17), is a 44-pixel target.
    expect(await height(page.getByTestId('entry-menu').first())).toBeGreaterThanOrEqual(44)

    // The composer at the activity's end fits the screen, whatever its type.
    const inline = page.getByTestId('composer-inline')
    await inline.getByLabel('Type').selectOption('handoff')
    const fitsIn = (l: Locator) => l.evaluate((d) => Array.from(d.querySelectorAll<HTMLElement>('*')).every((e) => e.scrollWidth <= e.clientWidth + 1 || getComputedStyle(e).overflowX !== 'visible'))
    expect(await fitsIn(inline)).toBe(true)
    // The hand-off is its own card (ticket-2d.html): Cancel takes it back to a note.
    expect(await height(inline.getByTestId('handoff-cancel'))).toBeGreaterThanOrEqual(44)
    await inline.getByTestId('handoff-cancel').tap()
    expect(await height(inline.getByLabel('Type'))).toBeGreaterThanOrEqual(44)

    // Ask… fills the screen and fits it.
    await page.getByTestId('ask-question').tap()
    const ask = page.getByTestId('ask-dialog')
    const cb = (await ask.boundingBox())!
    expect(cb.width).toBeGreaterThanOrEqual(389)
    expect(cb.height).toBeGreaterThanOrEqual(800)
    expect(await fitsIn(ask)).toBe(true)
    // To is the grouped picker: its button is the target.
    expect(await height(ask.getByTestId('ask-to').getByTestId('picker-open')), 'To').toBeGreaterThanOrEqual(44)
    await ask.getByRole('button', { name: 'Close' }).tap()

    // The filters behind Filter fill the screen too.
    await page.getByTestId('filters-open').tap()
    const filters = page.getByRole('dialog', { name: 'Filter entries' })
    expect((await filters.boundingBox())!.width).toBeGreaterThanOrEqual(389)
    await filters.getByTestId('filters-clear').tap()
    await expect(page.getByTestId('filters-chips').locator('[data-chip="all"]')).toHaveAttribute('aria-checked', 'true')
    await filters.getByLabel('Author').selectOption('agent')
    expect(await height(filters.getByLabel('Author'))).toBeGreaterThanOrEqual(44)
    await filters.getByRole('button', { name: 'Show entries' }).tap()
    await expect(page.getByTestId('filters-open')).toHaveText('Filter · 1')
    await expect(page.getByTestId('stream-count')).toContainText('matching')

    // The summary editor fits, and the page never scrolls sideways.
    await page.getByTestId('edit-summary').tap()
    await expect(page.getByTestId('summary-editor')).toBeVisible()
    expect(await scrollsSideways(page)).toBe(false)
  })
})
