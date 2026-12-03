// Playwright test p25 (the owner's report 2 of 3, 2026-10-17; findings F3
// and F4, and a question the owner asked from a ticket): the ticket page as
// the blend's ticket.html draws it, the call to approve a ticket that waits
// on the person looking, and a question that says whom it is for. Each runs
// on the desktop and the phone, in both themes; the first two in WebKit too.
//
// - F3: breadcrumbs ending on the key, the title alone with Ask…, Edit and
//   Move (the one primary action), the facts in groups; the Summary panel
//   with its foot; the activity as a timeline, oldest first, an answer an
//   item of its own that its question's "1 answer" leads to (R121b), a
//   finding's Resolve inside it, chips with counts and one quiet Filter,
//   the composer its last item, a quiet box until it is in use (R121b);
//   Decisions, At a glance and Details beside it, or after the summary on a
//   phone; nothing cut, nothing sideways.
// - F4: "Waiting for your approval" under the title when the ticket's state
//   awaits a human and the viewer may make the move, saying how long it has
//   waited; Review and approve is then the page's one primary action, Move
//   steps back, and it opens the review step, which sends nothing until its
//   Approve, and whose Reject… asks why (slice 2c plan, section 6; ruling
//   27). A ticket in any other state asks nothing. The board's card says
//   "For you · Approve", and its column how many are for you (ruling 18).
// - A question: choosing Question in the composer shows whom it is to, starting
//   at the ticket's one assignee, else the agent that last updated the
//   summary; it is easy to change, and the timeline says "to <addressee>".
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { boardReady, expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import { append, editSummary, newTicket, openTicket, scrollsSideways, setLook } from './support/ticket'

const onPhone = () => test.info().project.name === 'phone'

/** The page's visible primary buttons, by their words (R92: one per view). */
async function primaries(page: Page): Promise<string[]> {
  return page.locator('[data-testid="ticket-page"] button[data-variant="primary"]').evaluateAll((bs) =>
    bs.filter((b) => (b as HTMLElement).checkVisibility()).map((b) => (b.getAttribute('aria-label') ?? b.textContent ?? '').replace(/\s+/g, ' ').trim()),
  )
}

/** The demo's ticket waiting in awaiting-approval. */
async function awaitingKey(lead: { web: { call: (m: string, p: string) => Promise<{ body: any }> } }): Promise<string> {
  const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
  const key = board.columns.find((c: { state: string }) => c.state === 'awaiting-approval')?.cards?.[0]?.key
  expect(key, 'the demo has a ticket in awaiting-approval').toBeTruthy()
  return key
}

for (const theme of ['dark', 'light'] as const) {
  test(`F3: the ticket reads as ticket.html draws it: header, summary, timeline and the side (${theme}) @webkit`, async ({ leadPage: page, lead }) => {
    test.setTimeout(90_000)
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const rev = await agentOn(lead.web, 'PA', 'rev-1', 'box-b', 'reviewer', ['read', 'write', 'decide'])
    const t = await newTicket(impl.session, 'Apply discount codes at checkout', { goal: 'Customers enter one discount code at checkout and see the reduced total before they pay.' })
    const tv = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket
    want(await lead.web.call('PATCH', `/v1/tickets/${t}`, { expected_version: tv.version, assignees: ['impl-1', 'lead'] }), 200, 'ticket.update')
    await editSummary(impl.session, t, { status: 'Code entry and validation are done.', next_step: "Send the server's total to the payment call.", notes: 'Applies to the **checkout flow** only.\n\n- One code per order\n- Codes ignore case' })
    await append(lead.web, t, { type: 'note', body: 'Keep the code field folded behind *Have a code?*.' })
    const q = await append(impl.session, t, { type: 'question', body: 'Should an expired code show its expiry date?', fields: { addressee: 'lead' } })
    const a = await append(lead.web, t, { type: 'answer', body: 'Only the message.', fields: { target: q } })
    const ev = await append(rev.session, t, { type: 'evidence', body: 'Test run: 41 passed, 1 failed.', fields: { evidence_key: 'checkout-runs' }, evidence: [{ url: 'https://ci.example.org/runs/8812' }] })
    const f = await append(rev.session, t, { type: 'finding', body: 'A 100% code still calls the payment with an amount of 0.', fields: { severity: 'major', at: 'checkout/total.ts:88' }, evidence: [{ entry: ev }] })
    const d = await raise(impl.session, { question: 'Can a discount code stack with a gift card on the same order?', blocks: [t], urgency: 'high' })

    await setLook(lead, theme, { page, path: `/t/${t}` })
    await openTicket(page, t)

    // The header: crumbs, the title, the actions at its right, the facts in groups.
    const crumbs = page.getByTestId('ticket-crumbs')
    await expect(crumbs.getByRole('link', { name: 'Board' })).toHaveAttribute('href', '/w/PA/board')
    await expect(crumbs).toContainText(t)
    // The heading is the title alone, as ticket.html's is; the key is the crumbs' last item.
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Apply discount codes at checkout')
    await expect(crumbs.locator('[aria-current="page"]')).toHaveText(t)
    await expect(page.getByTestId('ticket-state')).toHaveText('backlog')
    await expect(page.getByTestId('header-assignees').locator('[data-handle="impl-1"]')).toContainText('lead’s agent')
    await expect(page.getByTestId('header-assignees').locator('[data-handle="lead"]')).not.toContainText('Agent')
    await expect(page.getByTestId('summary-age')).toContainText('Summary updated')
    for (const id of ['ask-question', 'edit-summary', 'move-ticket']) await expect(page.getByTestId(id)).toBeVisible()
    expect(await primaries(page), 'Move is the one primary action').toEqual([expect.stringMatching(/^Move/)])
    if (!onPhone()) {
      // The actions on the title's row, at its right; the facts on one line.
      const title = (await page.getByTestId('ticket-title').boundingBox())!
      const move = (await page.getByTestId('move-ticket').boundingBox())!
      expect(move.x).toBeGreaterThan(title.x + title.width - 1)
      expect(Math.abs(move.y - title.y)).toBeLessThan(12)
      expect((await page.getByTestId('header-meta').boundingBox())!.height).toBeLessThanOrEqual(30)
    }

    // The summary: goal, status, next step with its arrow, description; who, when and the revision.
    const summary = page.getByTestId('summary')
    for (const [row, words] of [
      ['summary-goal', 'Customers enter one discount code'],
      ['summary-status', 'Code entry and validation are done.'],
      ['summary-next_step', "Send the server's total to the payment call."],
      ['summary-notes', 'Applies to the checkout flow only.'],
    ] as const)
      await expect(summary.getByTestId(row)).toContainText(words)
    await expect(summary.getByTestId('summary-next_step').locator('svg')).toHaveCount(1)
    await expect(summary.getByTestId('summary-notes').locator('li')).toHaveCount(2)
    await expect(summary.getByTestId('summary-foot')).toContainText('Summary by impl-1')
    await expect(summary.getByTestId('summary-foot')).toContainText('revision 2')

    // The activity: chips with counts, then a timeline, oldest first.
    const stream = page.getByTestId('stream')
    await expect(stream.getByRole('heading', { name: 'Activity' })).toBeVisible()
    const chips = page.getByTestId('filters-chips')
    for (const [chip, n] of [
      ['all', '5'],
      ['note', '1'],
      ['question', '2'],
      ['finding', '1'],
      ['evidence', '1'],
    ] as const)
      await expect(chips.locator(`[data-chip="${chip}"]`)).toContainText(n)
    await expect(page.getByTestId('filters-open')).toHaveText('Filter')
    const order = await stream.locator('[data-entry]').evaluateAll((es) => es.map((e) => e.getAttribute('data-entry')))
    expect(order).toEqual([expect.any(String), q, a, ev, f])
    // The question's state and whom it was to; its answer an item of its own
    // on the rail, "Answer to" the question, which its "1 answer" leads to (R121b).
    const question = stream.locator(`[data-entry="${q}"]`)
    await expect(question).toHaveAttribute('data-state', 'answered')
    await expect(question).toContainText('answered')
    await expect(question.getByTestId('entry-to')).toHaveText('to lead')
    const answer = stream.locator(`[data-entry="${a}"]`)
    await expect(question.locator(`[data-entry="${a}"]`)).toHaveCount(0)
    await expect(answer.locator('xpath=ancestor::li[1]').locator('[aria-hidden="true"] svg').first()).toBeVisible()
    await expect(answer.getByTestId('entry-answer-to')).toHaveText(/^to impl-1’s question of \d\d:\d\d$/)
    await expect(answer.getByTestId('entry-answer-to').getByRole('link')).toHaveAttribute('title', q)
    const qb = (await question.boundingBox())!
    const ab = (await answer.boundingBox())!
    expect(Math.abs(ab.x - qb.x), 'the answer on the rail, level with its question').toBeLessThan(1)
    if (onPhone()) expect((await question.getByTestId('entry-answers').boundingBox())!.height, 'a 44-pixel target on touch').toBeGreaterThanOrEqual(44)
    await question.getByTestId('entry-answers').click()
    await expect(answer).toBeFocused()
    await answer.getByTestId('entry-answer-to').getByRole('link').click()
    await expect(question).toBeFocused()
    // The author with the agent's tag; the evidence's link row; a finding's actions inside it.
    await expect(stream.locator(`[data-entry="${f}"]`).locator('[data-handle="rev-1"]')).toContainText('Agent')
    await expect(stream.locator(`[data-entry="${ev}"]`).getByRole('link', { name: /ci\.example\.org\/runs\/8812/ })).toHaveAttribute('href', 'https://ci.example.org/runs/8812')
    const finding = stream.locator(`[data-entry="${f}"]`)
    await expect(finding.getByTestId('entry-at')).toHaveText('checkout/total.ts:88')
    await expect(finding.getByRole('link', { name: /Evidence: checkout-runs of \d\d:\d\d/ })).toBeVisible()
    await expect(finding.getByTestId('entry-resolve')).toBeVisible()
    // Each entry's "…" names what it is for and when, as ticket.html's do.
    await expect(finding.getByTestId('entry-menu')).toHaveAccessibleName(/^More for finding F1 of /)
    await expect(question.getByTestId('entry-menu')).toHaveAccessibleName(/^More for the question of /)
    // The composer, the timeline's last item on its own mark, after the last
    // entry: at rest one quiet box, the text, the type, "⌘ Enter to post"
    // and Post (R121b).
    const composer = page.getByTestId('composer-inline')
    expect((await composer.boundingBox())!.y).toBeGreaterThan((await finding.boundingBox())!.y)
    await expect(stream.getByRole('list', { name: 'Entries, oldest first' }).getByTestId('composer-item').getByTestId('composer-inline')).toBeVisible()
    await expect(composer.getByLabel('Type')).toHaveValue('note')
    const quiet = async (rest: boolean) => {
      await expect(composer.getByRole('toolbar')).toHaveCount(rest ? 0 : 1)
      await expect(composer.getByRole('tab')).toHaveCount(rest ? 0 : 2)
      await expect(composer.getByTestId('composer-proof')).toHaveCount(rest ? 0 : 1)
    }
    await quiet(true)
    await expect(composer.getByTestId('composer-add')).toHaveText('Post')
    if (!onPhone()) {
      await expect(composer).toContainText('to post')
      expect((await composer.boundingBox())!.height, 'the blend’s box: the text’s 76 pixels and the bar’s 32-pixel select').toBeLessThanOrEqual(132)
    }
    // In use: the editor's tabs and tools under the text, over the bar, and the disclosure under the box.
    const area = composer.getByTestId('composer-body')
    const inBox = async () => (await area.boundingBox())!.y - (await composer.boundingBox())!.y
    const before = await inBox()
    await area.click()
    await quiet(false)
    expect(await inBox(), 'nothing above the text moves').toBe(before)
    const text = (await area.boundingBox())!
    expect((await composer.getByRole('toolbar').boundingBox())!.y).toBeGreaterThan(text.y + text.height - 1)
    expect((await composer.getByLabel('Type').boundingBox())!.y).toBeGreaterThan((await composer.getByRole('toolbar').boundingBox())!.y)
    // A press outside an empty box puts it back at rest; a typed one stays in use.
    await page.getByTestId('summary').click({ position: { x: 4, y: 4 } })
    await quiet(true)
    await area.fill('A draft.')
    await page.getByTestId('summary').click({ position: { x: 4, y: 4 } })
    await quiet(false)
    await area.fill('')
    await page.getByTestId('summary').click({ position: { x: 4, y: 4 } })
    await quiet(true)

    // The side: Waits (slice 2c), Decisions (the open one first, blocking,
    // with its urgency), At a glance (one line each, leading into the
    // activity), Details.
    const side = page.getByTestId('ticket-page').getByRole('complementary', { name: 'Waits, decisions, at a glance and details' })
    if (!onPhone()) await expect(side).toBeVisible()
    const decisions = page.getByTestId('block-decisions')
    // A region named by its heading, which counts the ticket's decisions.
    await expect(page.getByRole('region', { name: /^Decisions/ })).toBeVisible()
    await expect(decisions.getByRole('heading', { name: /^Decisions/ })).toContainText('1')
    const row = decisions.getByTestId('block-decision').filter({ hasText: d.key })
    await expect(row).toContainText('Blocks this ticket')
    await expect(row).toContainText('high')
    await expect(row.getByTestId('block-answer')).toBeVisible()
    await expect(page.getByTestId('glance-findings')).toContainText('1 open')
    await expect(page.getByTestId('glance-questions')).toContainText('None open · 1 answered')
    await expect(page.getByTestId('glance-evidence')).toContainText('1 current')
    await expect(page.getByTestId('glance-handoff')).toContainText('None yet')
    // At a glance's rows lead into the activity as links, as ticket.html's do.
    for (const id of ['glance-findings', 'glance-questions', 'glance-evidence']) await expect(page.getByTestId(id)).toHaveRole('link')
    const details = page.getByTestId('details')
    for (const words of ['Labels', 'Workspace', 'Created', 'by impl-1', 'Last change']) await expect(details).toContainText(words)
    // Nothing in Details is a cut sentence.
    const cut = await details.locator('dd, p').evaluateAll((es) => es.filter((e) => e.scrollWidth > e.clientWidth + 1 || getComputedStyle(e).textOverflow === 'ellipsis').length)
    expect(cut).toBe(0)

    // Where the side sits: beside the summary on the desktop, after it on a phone.
    const sb = (await summary.boundingBox())!
    const db = (await decisions.boundingBox())!
    if (onPhone()) expect(db.y).toBeGreaterThan(sb.y + sb.height - 1)
    else {
      // Waits first in the side column, level with the summary; Decisions under it (ticket-2c.html).
      const wb = (await page.getByTestId('waits-block').boundingBox())!
      expect(db.x).toBeGreaterThan(sb.x + sb.width - 1)
      expect(Math.abs(wb.y - sb.y)).toBeLessThan(2)
      expect(db.y).toBeGreaterThan(wb.y + wb.height - 1)
      // The side column stays 16 pixels under the 56-pixel app bar while the
      // page scrolls, as ticket.html's .side-col does, when it fits the
      // window; with Waits in it (slice 2c), here it does not, and it
      // scrolls with the page so none of it is out of reach.
      const sideBox = (await side.boundingBox())!
      if (sideBox.height + 56 + 32 <= 800) {
        await expect(side).toHaveAttribute('data-stick', '')
        await page.evaluate(() => window.scrollTo(0, 400))
        await expect.poll(async () => Math.round((await side.boundingBox())!.y)).toBe(72)
        await page.evaluate(() => window.scrollTo(0, 0))
      } else await expect(side).not.toHaveAttribute('data-stick', '')
    }

    // At a glance's Findings leads into the activity, filtered to the open findings.
    await page.getByTestId('glance-findings').click()
    await expect(chips.locator('[data-chip="finding"]')).toHaveAttribute('aria-checked', 'true')
    await expect(stream.locator('[data-entry]')).toHaveCount(1)
    await expect(page.getByTestId('filters-open')).toHaveText('Filter · 1')
    expect(await scrollsSideways(page)).toBe(false)
  })
}

for (const theme of ['dark', 'light'] as const) {
  test(`F4: a ticket waiting for the viewer's approval says so, and Review and approve is the one primary action (${theme}) @webkit`, async ({ leadPage: page, lead }) => {
    const key = await awaitingKey(lead)
    await setLook(lead, theme, { page, path: `/t/${key}` })
    await openTicket(page, key)

    // The call (slice 2c plan, section 6): how long it has waited, and one
    // primary that opens the review step, which sends nothing (ruling 27).
    const call = page.getByTestId('approval-call')
    await expect(call).toBeVisible()
    await expect(call.getByRole('heading', { name: 'Waiting for your approval' })).toBeVisible()
    await expect(call.getByTestId('approval-line')).toHaveText(/^For .+\. Review the work, then approve or reject it\.$/)
    await expect(call.getByTestId('approval-review')).toHaveText('Review and approve')
    // Under the title, before the summary.
    const cb = (await call.boundingBox())!
    expect(cb.y).toBeGreaterThan((await page.getByTestId('ticket-title').boundingBox())!.y)
    expect(cb.y).toBeLessThan((await page.getByTestId('summary').boundingBox())!.y)
    // One primary action (R92): Review and approve; Move steps back.
    expect(await primaries(page)).toEqual(['Review and approve'])
    await expect(page.getByTestId('move-ticket')).toHaveAttribute('data-variant', 'secondary')

    // The review step shows the work and sends nothing on open.
    await call.getByTestId('approval-review').click()
    const sheet = page.getByTestId('review-sheet')
    await expect(sheet.getByTestId('review-what')).toContainText(`Approve moves ${key} from awaiting-approval to approved.`)
    expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.state).toBe('awaiting-approval')
    // Reject… asks why; Reject stays off until the field has words; Cancel goes back.
    await sheet.getByTestId('review-reject').click()
    await expect(sheet.getByTestId('review-reject-send')).toBeDisabled()
    await sheet.getByTestId('review-cancel-reject').click()
    await expect(sheet.getByTestId('review-approve')).toBeVisible()
    expect(want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.state).toBe('awaiting-approval')

    // Approve: the move on the record, by the web session; the step says what was done.
    await sheet.getByTestId('review-approve').click()
    await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${key} moved to approved.`)
    await sheet.getByRole('button', { name: 'Close' }).click()
    await expect(page.getByTestId('ticket-state')).toHaveText('approved')
    await expect(call).toHaveCount(0)
    expect(await primaries(page), 'Move is the primary action again').toEqual([expect.stringMatching(/^Move/)])
    const after = want(await lead.web.call('GET', `/v1/tickets/${key}`, undefined, { full: true }), 200, 'ticket.get').ticket
    expect(after.state).toBe('approved')
    expect(after.changed.by).toMatchObject({ handle: 'lead', credential: 'web_session' })
    expect(await scrollsSideways(page)).toBe(false)
  })
}

test('F4: a state that does not await a human asks nothing, though a human-only close is allowed from it', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Approval: nothing to approve in backlog', { goal: 'No call to action.' })
  await openTicket(page, t)
  await expect(page.getByTestId('approval-call')).toHaveCount(0)
  expect(await primaries(page)).toEqual([expect.stringMatching(/^Move/)])
})

for (const theme of ['dark', 'light'] as const) {
  test(`F4: the board's card says For you · Approve, and its column how many are for you (${theme})`, async ({ leadPage: page, lead }) => {
    const key = await awaitingKey(lead)
    await setLook(lead, theme, { page, path: '/w/PA/board' })
    await boardReady(page)
    const column = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body.columns.find((c: { state: string }) => c.state === 'awaiting-approval')
    const waiting = column.cards.length
    if (onPhone()) {
      await page.getByRole('tab', { name: /awaiting-approval/ }).click()
      await expect(page.getByRole('tab', { name: /awaiting-approval/ }).getByTestId('tab-for-you')).toHaveText(`${column.for_you} for you`)
    } else await expect(page.locator('[data-testid="column-head"][data-state="awaiting-approval"]').getByTestId('column-for-you')).toHaveText(`${column.for_you} of ${waiting} for you`)
    const card = page.locator(`[data-testid="card"][data-key="${key}"]`)
    await expect(card.getByTestId('for-you')).toHaveText('For you · Approve')
    // One mark (ruling 18): no wait badge beside it.
    await expect(card.getByTestId('card-waiting')).toHaveCount(0)
    expect(await scrollsSideways(page)).toBe(false)
  })
}

for (const theme of ['dark', 'light'] as const) {
  test(`A question says whom it is for, from the one assignee or the summary's agent, and the timeline says so (${theme})`, async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    await agentOn(lead.web, 'PA', 'rev-1', 'box-b', 'reviewer')
    // One assignee: Automatic's line says the question goes to it, and why.
    const t = await newTicket(lead.web, 'Questions: to the assignee', { goal: 'Each question is owed to someone.' })
    const tv = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket
    want(await lead.web.call('PATCH', `/v1/tickets/${t}`, { expected_version: tv.version, assignees: ['impl-1'] }), 200, 'ticket.update')
    await setLook(lead, theme, { page, path: `/t/${t}` })
    await openTicket(page, t)

    const composer = page.getByTestId('composer-inline')
    await expect(composer.getByTestId('composer-addressee')).toHaveCount(0)
    await composer.getByLabel('Type').focus()
    await composer.getByLabel('Type').selectOption('question')
    const to = composer.getByTestId('composer-addressee')
    await expect(to.getByTestId('picker-open')).toContainText('Automatic')
    await expect(to.locator('[id$="-hint"]')).toHaveText("Goes to impl-1: impl-1 is this ticket's only assignee.")
    await composer.getByLabel('New entry').fill('Which rounding rule does the receipt use?')
    await composer.getByTestId('composer-add').click()
    await expect(composer.getByLabel('New entry')).toHaveValue('')
    const entries = async () => want(await lead.web.call('GET', `/v1/tickets/${t}/entries`, undefined, { state: 'all', limit: 20 }), 200, 'entry.list').entries as { id: string; type: string; addressee?: string }[]
    await expect.poll(async () => (await entries()).filter((e) => e.type === 'question').map((e) => e.addressee)).toEqual(['impl-1'])
    const first = (await entries()).find((e) => e.type === 'question')!
    await expect(page.locator(`[data-entry="${first.id}"]`).getByTestId('entry-to')).toHaveText('to impl-1')

    // Easy to change: another addressee, in the same picker.
    await pickIn(to, 'any_human')
    await composer.getByLabel('New entry').fill('Does anyone know the shop’s receipt template?')
    await composer.getByTestId('composer-add').click()
    await expect.poll(async () => (await entries()).filter((e) => e.type === 'question').map((e) => e.addressee)).toEqual(['any_human', 'impl-1'])
    const second = (await entries()).find((e) => e.addressee === 'any_human')!
    await expect(page.locator(`[data-entry="${second.id}"]`).getByTestId('entry-to')).toHaveText('to any human')

    // Ask… names the same addressee, in the one Ask dialog (R248).
    await page.getByTestId('ask-question').click()
    const ask = page.getByTestId('ask-dialog')
    await expect(ask.getByTestId('ask-to').locator('[id$="-hint"]')).toHaveText("Goes to impl-1: impl-1 is this ticket's only assignee.")
    await page.keyboard.press('Escape')
    await expect(ask).toBeHidden()

    // Two assignees: the agent that last updated the summary.
    const t2 = await newTicket(lead.web, 'Questions: to the summary’s agent', { goal: 'Each question is owed to someone.' })
    const tv2 = want(await lead.web.call('GET', `/v1/tickets/${t2}`), 200, 'ticket.get').ticket
    want(await lead.web.call('PATCH', `/v1/tickets/${t2}`, { expected_version: tv2.version, assignees: ['impl-1', 'rev-1'] }), 200, 'ticket.update')
    await editSummary(impl.session, t2, { status: 'Reproduced the rounding.' })
    await openTicket(page, t2)
    const c2 = page.getByTestId('composer-inline')
    await c2.getByLabel('Type').focus()
    await c2.getByLabel('Type').selectOption('question')
    await expect(c2.getByTestId('composer-addressee').locator('[id$="-hint"]')).toHaveText("Goes to impl-1: impl-1 last wrote this ticket's summary.")
    expect(await scrollsSideways(page)).toBe(false)
  })
}

test('R121b: the ticket opened in place on the board draws the quiet composer, and an answer says whose question it answers', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Answers in place', { goal: 'The panel reads as the page does.' })
  const q = await append(impl.session, t, { type: 'question', body: 'Should an expired code show its expiry date?', fields: { addressee: 'lead' } })
  await append(lead.web, t, { type: 'answer', body: 'Only the message.', fields: { target: q } })
  await page.goto(`/w/PA/board?peek=${t}`)
  const panel = page.getByTestId('ticket-peek')
  const answer = panel.locator('[data-testid="peek-entry"][data-type="answer"]')
  await expect(answer).toContainText('Only the message.')
  await expect(answer.getByTestId('peek-answer-to')).toHaveText(/^to impl-1’s question of \d\d:\d\d$/)
  // The composer under the latest entries: at rest the text and its bar; in use, the editor's tools.
  const composer = panel.getByTestId('composer-inline')
  await expect(composer.getByTestId('composer-add')).toBeVisible()
  await expect(composer.getByRole('toolbar')).toHaveCount(0)
  await expect(composer.getByTestId('composer-proof')).toHaveCount(0)
  await composer.getByTestId('composer-body').click()
  await expect(composer.getByRole('toolbar', { name: 'Formatting' })).toBeVisible()
  await expect(composer.getByTestId('composer-proof')).toBeVisible()
  expect(await scrollsSideways(page)).toBe(false)
})
