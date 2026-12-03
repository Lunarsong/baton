// Playwright test 36 (slice 2b plan, sections 5 to 7; design 16's S8;
// appendix C4): decisions on the ticket page. With every summary field at
// its limit and the decisions block at its cap (3 decisions in force, each
// answer and comment at the 4,096-byte limit, one more and one superseded),
// at 1280x800 each decision keeps its lines' caps, the panel starts in view
// and the summary's column ends within 800 pixels (the owner's report F3
// moved the panel to the side column `ticket.html` draws, where C4's 19
// lines do not fit). A line is the block's own line height, as the page
// sets it. An open request's Answer opens the card in place and answers
// it there; the decision entries hold the words as written, an overridden
// one collapsed saying so; and the move dialog lists the blocking decision
// with a human's recorded "Move anyway".
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { answer, decision, decisionEntries, move, raise, ticketState, undoWindow, commentBox } from './support/decision'
import { expect, test } from './support/fixtures'
import { bytesOf, editSummary, newTicket, openTicket, scrollsSideways, text, pickMove } from './support/ticket'

async function bottom(page: Page, testid: string): Promise<number> {
  const b = (await page.getByTestId(testid).boundingBox())!
  return b.y + b.height
}

/** A box's lines: the height of its text (less its padding and border) over its own computed line height; and that line height. */
async function lines(l: Locator): Promise<{ n: number; line: number }> {
  return l.evaluate((e) => {
    const s = getComputedStyle(e)
    const line = parseFloat(s.lineHeight)
    if (!s.lineHeight.endsWith('px') || !(line > 0)) throw new Error(`a measured block sets no line height in pixels: ${s.lineHeight}`)
    const px = (v: string) => parseFloat(v) || 0
    const inner = e.getBoundingClientRect().height - px(s.paddingTop) - px(s.paddingBottom) - px(s.borderTopWidth) - px(s.borderBottomWidth)
    return { n: inner / line, line }
  })
}

for (const script of ['latin', 'cjk'] as const) {
  test(`S8: the decisions block at its cap keeps the top screen within 1280x800 (${script}) @desktop @webkit`, async ({ leadPage: page, lead }) => {
    test.setTimeout(120_000)
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const t = await newTicket(impl.session, text(200, script, 'Title '), {
      goal: text(300, script, 'Goal '),
      status: text(600, script, 'Status '),
      next_step: text(300, script, 'Next '),
      notes: text(2000, script, 'Notes '),
    })
    // Four decisions block the ticket, raised before any is answered.
    const ds = []
    for (let i = 0; i < 4; i++) ds.push(await raise(impl.session, { question: text(300, script, `Q${i} `), blocks: [t] }))
    for (const [i, d] of ds.entries()) {
      want(await answer(lead.web, d.key, { kind: 'change', option: 'A', text: bytesOf(4096, script, `Words ${i} `), comment: bytesOf(4096, script, `Comment ${i} `) }), 201, `decision.answer ${d.key}`)
    }
    // A later decision supersedes the first: a reversal, which lead answers.
    const later = await raise(impl.session, { question: text(300, script, 'Later '), supersedes: ds[0].key })
    expect((await decision(lead.web, later.key)).kind).toBe('reversal')
    want(await answer(lead.web, later.key, { kind: 'option', option: 'B', comment: bytesOf(4096, script, 'Later comment ') }), 201, 'decision.answer of the reversal')

    await page.goto(`/t/${t}`)
    await expect(page.getByTestId('top-screen')).toBeVisible()
    const block = page.getByTestId('block-decisions')
    await expect(block.getByTestId('block-decision')).toHaveCount(3)
    await expect(block.getByTestId('decisions-more')).toHaveText('+1 · +1 superseded')
    // Each decision keeps its caps: the question 2 lines once answered, the
    // answer as written 2, its comment 2, then who and when. The panel sits
    // in the side column beside the summary (the owner's report F3; the
    // blend's 360 pixels in `ticket.html`), where C4's 19 lines (3 decisions
    // of 6 lines and the "+n" line) do not fit: at this cap it runs below
    // the first screen, which the results record as a departure. The summary
    // column still ends within 800 pixels, and the panel starts in view.
    const b = (await block.boundingBox())!
    console.log(`S8 (${script}): decisions panel ${Math.round(b.height)} px, from ${Math.round(b.y)}; the summary column ends at ${Math.round(await bottom(page, 'top-left'))}`)
    for (const q of await block.getByTestId('block-question').all()) expect((await lines(q)).n, 'a question').toBeLessThanOrEqual(2.05)
    for (const q of await block.getByTestId('block-quote').all()) expect((await lines(q)).n, 'an answer').toBeLessThanOrEqual(2.05)
    for (const c of await block.getByTestId('block-comment').all()) expect((await lines(c)).n, 'a comment').toBeLessThanOrEqual(2.05)
    for (const d of await block.getByTestId('block-decision').all()) {
      const { line } = await lines(d)
      expect((await d.boundingBox())!.height, 'a decision: 8 lines and its padding').toBeLessThanOrEqual(8 * line + 72)
    }
    expect(b.y, 'the decisions panel starts in the first screen').toBeLessThan(400)
    expect(await bottom(page, 'top-left'), "the summary column's bottom is within 800 pixels").toBeLessThanOrEqual(800)
    expect(await scrollsSideways(page)).toBe(false)
    // The first decision's entry is collapsed, superseded by the later one's.
    await expect(page.locator(`[data-testid="collapsed-entry"][data-type="decision"]`).first()).toBeVisible()
  })
}

test('Answer opens the card in place; entries keep the words; an override collapses the old entry; the move dialog lists the decision @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await undoWindow(page, 0)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  const goal = { goal: 'Totals follow the decided rule.' }

  // An open request answered in place on its ticket.
  const t1 = await newTicket(lead.web, 'Ticket: the receipt order', goal)
  const d1 = await raise(impl.session, { blocks: [t1], urgency: 'high' })
  await openTicket(page, t1)
  const row = page.getByTestId('block-decision').filter({ hasText: d1.key })
  await expect(row).toHaveAttribute('data-state', 'open')
  await row.getByTestId('block-answer').click()
  const card = page.getByTestId('in-place-card').getByTestId('decision-card')
  await card.getByTestId('option').filter({ hasText: 'Discount first' }).click()
  await (await commentBox(card)).fill('Receipts too.\nAnd the email.')
  await page.getByTestId('in-place-card').getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await expect(page.getByTestId('block-decision').filter({ hasText: d1.key })).toHaveAttribute('data-state', 'answered')
  await expect(page.getByTestId('block-decision').filter({ hasText: d1.key }).getByTestId('block-comment')).toHaveText('Receipts too.\nAnd the email.')
  const e1 = await decisionEntries(lead.web, t1)
  expect(e1.map((e) => e.decision.comment)).toEqual(['Receipts too.\nAnd the email.'])

  // A decision key in the summary opens its answer in place.
  await editSummary(lead.web, t1, { status: `Settled by ${d1.key}: discount first.` })
  await openTicket(page, t1)
  await page.getByTestId('summary-status').locator(`button[data-decision-key="${d1.key}"]`).click()
  const peek = page.getByTestId('decision-peek')
  await expect(peek.getByTestId('peek-answer-comment')).toHaveText('Receipts too.\nAnd the email.')
  await page.keyboard.press('Escape')
  await expect(peek).toBeHidden()

  // An agent's answer, overridden by a human: the old entry collapses, saying so.
  const t2 = await newTicket(lead.web, 'Ticket: icon rendering', goal)
  const d2 = await raise(impl.session, {
    kind: 'technical',
    addressee: 'role:reviewer',
    blocks: [t2],
    question: 'Snap icons to whole pixels, or render vectors at each zoom?',
    options: [
      { key: 'A', label: 'Snap to whole pixels', explanation: 'Round positions.', trade_off: 'Small; slight misalignment' },
      { key: 'B', label: 'Render vectors per zoom', explanation: 'Rasterise at each zoom.', trade_off: 'Sharp; more memory' },
    ],
  })
  want(await answer(rev.session, d2.key, { kind: 'option', option: 'A', comment: 'Snap; the misalignment is under a pixel.' }), 201, 'decision.answer by rev-1')
  await page.goto(`/d/${d2.key}`)
  await page.getByTestId('action-override').click()
  const over = page.getByTestId('decision-card')
  await over.getByTestId('option').filter({ hasText: 'Render vectors per zoom' }).click()
  await over.getByTestId('override-text').fill('B: icons must stay sharp on the zoomed checkout.')
  await page.getByTestId('send').click()
  await expect(over.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await openTicket(page, t2)
  const collapsed = page.locator(`[data-testid="collapsed-entry"][data-type="decision"]`)
  await expect(collapsed).toHaveCount(1)
  await expect(collapsed.getByTestId('collapsed-why')).toContainText('overridden')
  await expect(page.locator('[data-testid="entry"][data-type="decision"]').getByTestId('decision-entry-text')).toHaveText('B: icons must stay sharp on the zoomed checkout.')

  // The move dialog names the blocking decision; a human moves anyway, on the record.
  const t3 = await newTicket(lead.web, 'Ticket: moved past a decision', goal)
  want(await move(lead.web, t3, 'ready'), 200, 'ticket.transition to ready')
  const d3 = await raise(impl.session, { blocks: [t3] })
  await openTicket(page, t3)
  // The header's Move (round 1, R1-19).
  await pickMove(page, t3, 'in-progress')
  const dialog = page.getByRole('dialog', { name: `${t3} is blocked` })
  await expect(dialog.getByTestId('blocked-wait')).toHaveAttribute('data-target', d3.key)
  await expect(dialog.getByRole('link', { name: d3.key })).toHaveAttribute('href', `/d/${d3.key}`)
  await dialog.getByRole('button', { name: 'Move anyway (recorded)', exact: true }).click()
  await expect(page.getByTestId('ticket-state')).toContainText('in-progress')
  expect(await ticketState(lead.web, t3)).toBe('in-progress')
  const feed = want(await lead.web.call('GET', `/v1/workspaces/PA/events?ticket=${t3}&types=ticket.transitioned&full=true`), 200, 'event.read')
  expect(JSON.stringify(feed.events.at(-1)?.data)).toContain(d3.key)
  expect(await scrollsSideways(page)).toBe(false)
})

// Round 3, R3-03 and R3-24: a ticket blocked by two decisions. Answering one
// in place says the ticket still waits on the other, never that it can move;
// the result is in view and holds focus once the block is read again and the
// answered row has moved below the open one, the dialog (beside the summary)
// still modal; Close puts focus back on its row.
test('answering one of two blocking decisions in place says the ticket still waits on the other @webkit', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Ticket: two decisions hold it', { goal: 'Totals follow the decided rule.' })
  const d1 = await raise(impl.session, { blocks: [t], question: 'Round each line, or the total?' })
  const d2 = await raise(impl.session, { blocks: [t], question: 'List the discount first?' })
  await openTicket(page, t)
  const row = page.getByTestId('block-decision').filter({ hasText: d1.key })
  await row.getByTestId('block-answer').click()
  const card = page.getByTestId('in-place-card').getByTestId('decision-card')
  await card.getByTestId('option').first().click()
  await page.getByTestId('in-place-card').getByTestId('send').click()
  const result = card.getByTestId('card-result')
  await expect(result).toHaveAttribute('data-outcome', 'sent')
  await expect(result).toContainText(`${t} still waits on ${d2.key}`)
  await expect(result).not.toContainText('can move now')
  await expect(page.getByTestId('block-decision').filter({ hasText: d1.key })).toHaveAttribute('data-state', 'answered')
  await expect(page.getByTestId('block-decision').first()).toContainText(d2.key)
  // Beside the summary (1000 pixels and up) the card is the kit's dialog; on a phone it is under its row.
  const dialog = page.getByTestId('in-place-dialog')
  if (page.viewportSize()!.width >= 1000) expect(await dialog.evaluate((d) => d.matches(':modal'))).toBe(true)
  else await expect(dialog).toHaveCount(0)
  await expect(result).toBeFocused()
  await expect(result).toBeInViewport()
  await page.getByTestId('in-place-close').click()
  await expect(page.getByTestId('in-place-card')).toHaveCount(0)
  await expect(page.getByTestId('block-decision').filter({ hasText: d1.key }).getByRole('link').first()).toBeFocused()
})
