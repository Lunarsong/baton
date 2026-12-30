// Approving and denying a proposed edit (design-docs plan, section 6;
// doc-proposal.html; BAT-D52; R348): Approve counts down in the send bar
// with Undo and Send now, as every send does, and nothing is sent until it
// ends; Undo sends nothing. Send now saves the version with the proposal and
// its approver. Deny… asks why, and stays off until it has words. A version
// saved since (R350): another section's save is named and left out of the
// diff, and Approve stays on; the proposal's own section's makes the edit no
// longer apply, said before Approve and in doc_changed's answer. The page
// reads what approving saves from the server (doc.approval, R354, R357), so
// a renamed or moved section reads as the server names it, a version made
// by an approval names its approver, and a proposal decided a moment ago
// says so.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { approvalSections, proposed, PROPOSED, TEXT } from './support/docProposal'
import { expect, test } from './support/fixtures'
import { settled } from './support/settled'

async function state(web: WebClient, key: string): Promise<string> {
  return (want(await web.call('GET', `/v1/proposals/${key}`), 200, 'proposal.get') as { proposal: { state: string } }).proposal.state
}

async function version(web: WebClient, doc: string): Promise<number> {
  return (want(await web.call('GET', `/v1/workspaces/PA/docs/${doc}`), 200, 'doc.read') as { version: number }).version
}

test('Approve counts down with Undo and Send now; Undo sends nothing, and Send now saves the version', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const d = await proposed(lead.web, 'box-185a')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const bar = page.getByTestId('proposal-send-bar')
  await expect(bar).toContainText(`Approve ${d.proposal}: saves version 2 of Guest checkout: the design`)
  await bar.getByRole('button', { name: 'Approve' }).click()
  // The countdown: nothing is sent while it runs, and its second line names what it sends (doc-proposal.html).
  await expect(bar).toContainText(/in \d+ s/)
  await expect(bar.getByTestId('sending-what')).toHaveText(`${d.proposal} · version 2 of Guest checkout: the design`)
  await expect(bar.getByRole('button', { name: 'Send now' })).toBeVisible()
  expect(await state(lead.web, d.proposal)).toBe('pending')
  await bar.getByRole('button', { name: 'Undo' }).click()
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeVisible()
  // Past the countdown's 10 seconds, Undo has still sent nothing.
  await page.waitForTimeout(10_500)
  expect(await state(lead.web, d.proposal)).toBe('pending')
  expect(await version(lead.web, d.key)).toBe(1)

  await bar.getByRole('button', { name: 'Approve' }).click()
  await bar.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  await expect(page.getByTestId('proposal-send-bar')).toHaveCount(0)
  await expect(page.getByTestId('doc-proposal-after').getByRole('link', { name: 'History' })).toBeVisible()
  expect(await state(lead.web, d.proposal)).toBe('approved')
  const hist = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${d.key}/versions`), 200, 'doc.history') as { versions: { number: number; proposal?: string; approved_by?: string; by?: string }[] }
  expect(hist.versions[0]).toMatchObject({ number: 2, proposal: d.proposal, approved_by: 'lead', by: 'plan-1' })
})

test('Deny… asks why, stays off without words, and the proposer is told the reason', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185b')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const bar = page.getByTestId('proposal-send-bar')
  await bar.getByTestId('choose-deny').click()
  const reason = page.getByTestId('deny-reason')
  await expect(page.getByLabel(`Why deny ${d.proposal}?`)).toBeVisible()
  // The design's card (doc-proposal.html): the field over the bar, in one frame, with Cancel; Deny… moves focus to the field.
  await expect(reason, 'Deny… moves focus to the field').toBeFocused()
  const card = page.getByTestId('deny-card')
  await expect(card.getByTestId('deny-reason')).toBeVisible()
  await expect(card.getByTestId('proposal-send-bar')).toBeVisible()
  const [field, foot] = [await reason.boundingBox(), await bar.boundingBox()]
  expect(field!.y + field!.height, 'the field over the bar').toBeLessThanOrEqual(foot!.y)
  await bar.getByRole('button', { name: 'Cancel', exact: true }).click()
  await expect(reason).toHaveCount(0)
  await expect(bar.getByTestId('choose-deny'), 'Cancel leaves focus on Deny…').toBeFocused()
  await bar.getByTestId('choose-deny').click()
  await expect(reason).toBeFocused()
  await expect(bar.getByRole('button', { name: 'Deny', exact: true })).toBeDisabled()
  // Deny is the card's primary, as doc-proposal.html draws it.
  await expect(bar.getByRole('button', { name: 'Deny', exact: true })).toHaveAttribute('data-variant', 'primary')
  await settled(page)
  const axe =await new AxeBuilder({ page }).include('main').analyze()
  expect(axe.violations).toEqual([])
  await page.getByLabel(`Why deny ${d.proposal}?`).fill('Keep the order number: guests lose emails.')
  await bar.getByRole('button', { name: 'Deny', exact: true }).click()
  await expect(bar).toContainText(/in \d+ s/)
  await bar.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByTestId('proposal-denied')).toContainText('Keep the order number: guests lose emails.')
  await expect(reason).toHaveCount(0)
  expect(await state(lead.web, d.proposal)).toBe('denied')
  expect(await version(lead.web, d.key)).toBe(1)
})

test('The proposal’s own section saved since: approving answers doc_changed with its fix, and the page then says so before Approve', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185c')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const bar = page.getByTestId('proposal-send-bar')
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeEnabled()
  // Saved while the page is open: the server's answer says it.
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${d.key}`, { expected_version: 1, text: TEXT.replace('with its number and email', 'with its number or email'), note: 'Or' }), 200, 'doc.save')
  await bar.getByRole('button', { name: 'Approve' }).click()
  await bar.getByRole('button', { name: 'Send now' }).click()
  const refused = page.getByTestId('doc-proposal-refused')
  await expect(refused).toContainText(`${d.proposal} no longer applies.`)
  // The fix is the server's, word for word, as the notice before sending has it.
  await expect(refused).toContainText(`Deny ${d.proposal}, and plan-1 proposes again against version 2; or, as a person on the web, edit it before approving on version 2.`)
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeDisabled()
  expect(await state(lead.web, d.proposal)).toBe('pending')
  expect(await version(lead.web, d.key)).toBe(2)
  // Opened again, the page says it before anything is sent (doc-proposal.html's "no longer applies").
  await page.reload()
  const stale = page.getByTestId('doc-proposal-stale')
  await expect(stale).toContainText('Section 2 changed after this was proposed.')
  // The fix is the server's, word for word (doc_changed's, from doc.approval).
  await expect(stale).toContainText(`lead saved version 2, which changes section 2, so this edit no longer applies. Deny ${d.proposal}, and plan-1 proposes again against version 2; or, as a person on the web, edit it before approving on version 2.`)
  await expect(page.getByTestId('doc-proposal-moved')).toHaveCount(0)
  await expect(bar).toContainText(`${d.proposal} no longer applies`)
  await expect(bar).toContainText('Section 2 is now version 2’s')
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeDisabled()
  await expect(bar.getByTestId('choose-deny')).toBeEnabled()
})

const OTHER = TEXT.replace('- A hidden account per email.', '- A hidden account per email.\n- A guest wish list.')

test('Another section saved since: the page names who saved it, diffs only what approving changes, and Approve stays on', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185d')
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${d.key}`, { expected_version: 1, text: OTHER, note: 'Wish list' }), 200, 'doc.save')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  await expect(page.getByTestId('doc-proposal-moved')).toContainText('The document changed after this was proposed: lead saved version 2, which changes section 3 only. The changes below are against version 2.')
  await expect(page.getByTestId('doc-proposal-stale')).toHaveCount(0)
  // Only the proposal's section: the wish list stays, and never shows as taken out.
  const diff = page.getByTestId('doc-proposal-diff')
  await expect(diff.getByTestId('doc-proposal-section')).toHaveCount(1)
  await expect(diff.getByTestId('doc-proposal-section')).toHaveAttribute('data-section', d.order)
  await expect(diff).not.toContainText('wish list')
  const bar = page.getByTestId('proposal-send-bar')
  await expect(bar).toContainText(`Approve ${d.proposal}: saves version 3 of Guest checkout: the design`)
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeEnabled()
})

// The server applies the proposal onto the version saved since (R350).
test('Another section saved since, then Approve and Send now: a new version with both changes', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185e')
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${d.key}`, { expected_version: 1, text: OTHER, note: 'Wish list' }), 200, 'doc.save')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const bar = page.getByTestId('proposal-send-bar')
  await bar.getByRole('button', { name: 'Approve' }).click()
  await bar.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  expect(await state(lead.web, d.proposal)).toBe('approved')
  expect(await version(lead.web, d.key)).toBe(3)
  const text = (want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${d.key}/export`), 200, 'doc.export') as { text: string }).text
  expect(text).toContain('from a receipt link, as we settled.')
  expect(text).toContain('- A guest wish list.')
})

/** The page's sections as it draws them: each one's id and change, in order. */
async function pageSections(page: Page): Promise<string[][]> {
  const secs = page.getByTestId('doc-proposal-diff').getByTestId('doc-proposal-section')
  await expect(secs.first()).toBeVisible()
  return secs.evaluateAll((els) => els.map((e) => [e.getAttribute('data-section') ?? '', e.getAttribute('data-change') ?? '']))
}

test('A version saved by approving another edit is named with its proposer and its approver', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185f')
  // plan-1's second edit, to section 3, approved by lead: version 2.
  const leave = d.outline.find((s) => s.heading === 'What we leave out')!.id
  const b = want(await d.plan.call('POST', `/v1/workspaces/PA/docs/${d.key}/proposals`, { read: 1, text: OTHER, sections: [leave], reason: 'A wish list waits.', idempotency_key: `q-${d.key}` }), 201, 'doc.propose') as { proposal: string }
  const body = (want(await lead.web.call('GET', `/v1/proposals/${b.proposal}?full=true`), 200, 'proposal.get') as { proposal: { body: Record<string, unknown> } }).proposal.body
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${d.key}`, { ...body, proposal: b.proposal, idempotency_key: `a-${d.key}` }), 200, 'doc.save, approving')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  await expect(page.getByTestId('doc-proposal-moved')).toContainText('The document changed after this was proposed: plan-1’s edit, approved by lead, saved version 2, which changes section 3 only. The changes below are against version 2.')
  await expect(page.getByTestId('proposal-send-bar').getByRole('button', { name: 'Approve' })).toBeEnabled()
})

test('A renamed section reads as one section, renamed, as the server names it', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185g', { text: TEXT.replace('## Finding an order later', '## Finding an order') })
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const sec = page.getByTestId('doc-proposal-diff').getByTestId('doc-proposal-section')
  await expect(sec).toHaveCount(1)
  await expect(sec).toHaveAttribute('data-change', 'renamed')
  await expect(sec).toContainText('Finding an order')
  expect(await approvalSections(lead.web, d.key, d.proposal)).toEqual([[d.order, 'renamed']])
  expect(await pageSections(page)).toEqual([[d.order, 'renamed']])
})

const MOVED = '## Finding an order later\n\nA guest finds an order with its number and email, as we settled.\n\n## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## What we leave out\n\n- A hidden account per email.\n'

test('A moved section reads as the server names it', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185h', { text: MOVED, sections: (o) => [o[0]!.id] })
  const problem = d.outline[0]!.id
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  await expect(page.getByTestId('doc-proposal-meta')).toContainText('moves 1 section')
  expect(await approvalSections(lead.web, d.key, d.proposal)).toEqual([[problem, 'moved']])
  expect(await pageSections(page)).toEqual([[problem, 'moved']])
})

test('A proposal someone else decided a moment ago: the page says so, and Approve is off', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-185i')
  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  // The page's first read of the proposal is from before pat's denial; what it reads after is from after it.
  let first = true
  await page.route(
    (u) => u.pathname === `/v1/proposals/${d.proposal}`,
    async (route) => {
      if (!first) return route.continue()
      first = false
      const before = await route.fetch()
      want(await pat.call('POST', `/v1/proposals/${d.proposal}/deny`, { reason: 'Keep the order number.' }), 200, 'proposal.deny')
      await route.fulfill({ response: before })
    },
  )
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const closed = page.getByTestId('doc-proposal-closed')
  await expect(closed).toContainText(`${d.proposal} was decided a moment ago.`)
  await expect(closed).toContainText(`${d.proposal} is denied: it can no longer be approved, denied or withdrawn.`)
  await expect(page.getByTestId('proposal-denied')).toContainText('Keep the order number.')
  await expect(page.getByRole('button', { name: 'Approve' })).toHaveCount(0)
})

// Edit before approving (R330, R338, R348): the house editor where the diff was, sent with edited through the same countdown.
async function openEdit(page: Page) {
  await page.getByTestId('doc-proposal-edit').click()
  const field = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(field).toBeFocused()
  return field
}

async function versions(web: WebClient, doc: string) {
  return (want(await web.call('GET', `/v1/workspaces/PA/docs/${doc}/versions`), 200, 'doc.history') as { versions: { number: number; proposal?: string; approved_by?: string; edited?: boolean }[] }).versions
}

/** A version's whole text, read section by section. */
async function savedText(web: WebClient, doc: string, v: number) {
  const head = want(await web.call('GET', `/v1/workspaces/PA/docs/${doc}`), 200, 'doc.read') as { outline: { id: string }[] }
  return (await Promise.all(head.outline.map(async (o) => (want(await web.call('GET', `/v1/workspaces/PA/docs/${doc}?section=${o.id}&version=${v}`), 200, 'doc.read section') as { text: string }).text))).join('')
}

test('Edit before approving opens the editor on what approving saves; Approve counts down and saves the person’s text, approved with edits @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const d = await proposed(lead.web, 'box-185e')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const bar = page.getByTestId('proposal-send-bar')
  const field = await openEdit(page)
  // What approving saves: the proposal's text on the current version.
  expect(await field.inputValue()).toBe(PROPOSED)
  await expect(page.getByTestId('doc-proposal-diff')).toHaveCount(0)
  await field.fill(PROPOSED.replace('That link works for 30 days.', 'That link works for 7 days.'))
  await expect(bar).toContainText(`Approve ${d.proposal} with your edits: saves version 2 of Guest checkout: the design`)
  // The editor fills the first screen, so the bar docks at the screen's foot, as the decide page's does.
  const [foot, vh] = [(await bar.boundingBox())!, page.viewportSize()!.height]
  expect(foot.y + foot.height, 'the bar in view, at the screen’s foot').toBeLessThanOrEqual(vh + 1)
  expect(foot.y + foot.height).toBeGreaterThan(vh - 2)
  expect((await new AxeBuilder({ page }).include('main').analyze()).violations).toEqual([])
  // The edits are a draft: leaving asks first (R361).
  await page.getByRole('navigation', { name: 'Breadcrumb' }).getByRole('link', { name: 'Docs', exact: true }).click()
  await expect(page.getByTestId('leave-discard')).toBeVisible()
  await page.getByTestId('leave-discard').getByRole('button', { name: 'Keep editing' }).click()
  // Cancel with edits asks first, in the bar: Keep editing keeps them; Discard closes the editor, and it opens again on what approving saves.
  await bar.getByTestId('doc-proposal-edit-cancel').click()
  await expect(bar.getByText('Discard your edits?')).toBeVisible()
  await expect(bar.getByRole('button', { name: 'Keep editing' })).toBeFocused()
  await bar.getByRole('button', { name: 'Keep editing' }).click()
  // The ask's buttons go, so focus goes back to the editor, not to the page.
  await expect(field).toBeFocused()
  await expect(field).toHaveValue(/That link works for 7 days\./)
  await bar.getByTestId('doc-proposal-edit-cancel').click()
  await bar.getByRole('button', { name: 'Discard', exact: true }).click()
  await expect(field).toHaveCount(0)
  await expect(page.getByTestId('doc-proposal-diff')).not.toHaveCount(0)
  const again = await openEdit(page)
  expect(await again.inputValue()).toBe(PROPOSED)
  await again.fill(PROPOSED.replace('That link works for 30 days.', 'That link works for 7 days.'))
  await bar.getByRole('button', { name: 'Approve' }).click()
  await expect(bar.getByTestId('sending-what')).toHaveText(`${d.proposal} · version 2 of Guest checkout: the design, with your edits`)
  await expect(field).not.toBeEditable()
  expect(await state(lead.web, d.proposal)).toBe('pending')
  await bar.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  expect((await versions(lead.web, d.key))[0]).toMatchObject({ number: 2, proposal: d.proposal, approved_by: 'lead', edited: true })
  expect(await savedText(lead.web, d.key, 2), 'the person’s text, not the proposal’s').toBe(PROPOSED.replace('That link works for 30 days.', 'That link works for 7 days.'))
  // History says so.
  await page.getByTestId('doc-proposal-after').getByRole('link', { name: 'History' }).click()
  await expect(page.getByText('approved with edits by lead').first()).toBeVisible()
})

test('An edited approval on a document saved meanwhile keeps the refusal with the server’s fix; Carry my edits over carries them, and Approve saves @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const d = await proposed(lead.web, 'box-185f')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const bar = page.getByTestId('proposal-send-bar')
  const field = await openEdit(page)
  const mine = PROPOSED.replace('That link works for 30 days.', 'That link works for 7 days.')
  await field.fill(mine)
  // Another section saved while the person edits (R354).
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${d.key}`, { expected_version: 1, text: OTHER, note: 'Wish list' }), 200, 'doc.save')
  await bar.getByRole('button', { name: 'Approve' }).click()
  await bar.getByRole('button', { name: 'Send now' }).click()
  const refused = page.getByTestId('doc-proposal-refused')
  await expect(refused).toContainText('The document was saved while you edited.')
  await expect(refused).toContainText(`carry your edits into it, and approve ${d.proposal} again with expected_version 2.`)
  await expect(field).toHaveValue(mine)
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeDisabled()
  expect(await state(lead.web, d.proposal)).toBe('pending')
  expect(await version(lead.web, d.key)).toBe(2)
  await refused.getByRole('button', { name: 'Carry my edits over' }).click()
  await expect(refused).toHaveCount(0)
  expect(await field.inputValue()).toContain('That link works for 7 days.')
  expect(await field.inputValue()).toContain('- A guest wish list.')
  await expect(bar).toContainText(`Approve ${d.proposal} with your edits: saves version 3 of Guest checkout: the design`)
  await bar.getByRole('button', { name: 'Approve' }).click()
  await bar.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  expect((await versions(lead.web, d.key))[0]).toMatchObject({ number: 3, proposal: d.proposal, approved_by: 'lead', edited: true })
  // Version 3 holds the person's edit and the save made meanwhile.
  const saved = await savedText(lead.web, d.key, 3)
  expect(saved).toContain('That link works for 7 days.')
  expect(saved).toContain('- A guest wish list.')
})

test('Edit before approving a proposal that no longer applies opens on it carried onto the version saved, marked where both changed; Approve waits for the marks to go, then saves @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const d = await proposed(lead.web, 'box-185g')
  // The proposal's own section saved since (185c): approving it as proposed is refused.
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${d.key}`, { expected_version: 1, text: TEXT.replace('with its number and email', 'with its number or email'), note: 'Or' }), 200, 'doc.save')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  const bar = page.getByTestId('proposal-send-bar')
  await expect(page.getByTestId('doc-proposal-stale')).toContainText('Section 2 changed after this was proposed.')
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeDisabled()
  const field = await openEdit(page)
  // Both changed section 2: the proposal's text and version 2's, between the marks.
  const text = await field.inputValue()
  expect(text).toContain('<<<<<<< Yours\nA guest finds an order from a receipt link, as we settled.\n\nThat link works for 30 days.\n=======\nA guest finds an order with its number or email, as we settled.\n>>>>>>> Version 2, lead’s')
  await expect(page.getByTestId('doc-proposal-marks')).toContainText('Keep what you want and take the marks out, then Approve.')
  await expect(bar).toContainText(`Approve ${d.proposal} with your edits: saves version 3 of Guest checkout: the design`)
  await expect(bar).toContainText('Take out the marks first')
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeDisabled()
  expect((await new AxeBuilder({ page }).include('main').analyze()).violations).toEqual([])
  // The marks taken out, keeping both: Approve is on, and saves the person's text on version 2.
  const mine = PROPOSED.replace('That link works for 30 days.', 'That link works for 30 days, and the number or email still finds it.')
  await field.fill(mine)
  await expect(page.getByTestId('doc-proposal-marks')).toHaveCount(0)
  await expect(bar.getByRole('button', { name: 'Approve' })).toBeEnabled()
  await bar.getByRole('button', { name: 'Approve' }).click()
  await bar.getByRole('button', { name: 'Send now' }).click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible()
  expect((await versions(lead.web, d.key))[0]).toMatchObject({ number: 3, proposal: d.proposal, approved_by: 'lead', edited: true })
  const head = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${d.key}`), 200, 'doc.read') as { outline: { id: string }[] }
  const parts = await Promise.all(head.outline.map(async (o) => (want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${d.key}?section=${o.id}&version=3`), 200, 'doc.read section') as { text: string }).text))
  expect(parts.join('')).toBe(mine)
})
