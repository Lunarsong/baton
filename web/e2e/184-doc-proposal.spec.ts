// A proposed edit to a document (design-docs plan, section 6; doc-proposal.html,
// design-docs-phone.html; BAT-D48; R348): an agent's edit opens at
// /w/:ws/docs/:key?proposal=KEY, compared with the current version by
// section and by word, side by side from 700 pixels and in the text on a
// phone; the toggle switches, and the choice is kept across a reload. The
// lines over it say who made it and why it waits; the send bar's Approve is its one primary,
// and Edit before approving is drawn off until the editor comes.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn } from './support/api'
import { proposed } from './support/docProposal'
import { expect, test } from './support/fixtures'

async function box(sel: ReturnType<Page['locator']>) {
  const b = await sel.boundingBox()
  expect(b, 'on screen').not.toBeNull()
  return b!
}

test('A proposed edit shows side by side on a wide screen and in the text on a phone, and the choice is kept', async ({ leadPage: page, lead }) => {
  const d = await proposed(lead.web, 'box-184')
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Change to the document “Guest checkout: the design”')
  await expect(page.getByTestId('doc-proposal-meta')).toContainText('plan-1')
  await expect(page.getByTestId('doc-proposal-meta')).toContainText(`${d.key}, now version 1`)
  await expect(page.getByText('A guest opens the order from the receipt link.')).toBeVisible()

  const section = page.locator(`[data-testid="doc-proposal-section"][data-section="${d.order}"]`)
  await expect(section).toContainText('Finding an order later')
  await expect(section).toContainText('changed')
  await expect(section).toContainText('2 changes')
  await expect(page.getByTestId('doc-proposal-section')).toHaveCount(1)
  await expect(page.getByTestId('doc-proposal-unchanged')).toHaveText('Sections 1 and 3 are unchanged.')
  // Who made it, why it waits and what approving does, over the change; the side stands only with more to say.
  await expect(page.getByTestId('doc-proposal-meta')).toContainText('changes 1 section')
  await expect(page.getByTestId('doc-proposal-why')).toHaveText('plan-1, an agent, made this change. An agent’s change to a document waits for a person, or an agent allowed to approve. Approving saves it as version 2; earlier versions can be restored from History.')
  await expect(page.getByTestId('doc-proposal-effects')).toHaveCount(0)
  await expect(page.getByTestId('proposal-send-bar').getByRole('button', { name: 'Approve' })).toBeEnabled()

  const wide = (page.viewportSize()?.width ?? 1280) >= 700
  const mode = page.getByTestId('doc-proposal-mode')
  if (wide) {
    // Side by side by default: version 1 left of the proposal, on one line.
    await expect(mode).toHaveAttribute('data-view', 'sbs')
    await expect(mode.getByRole('radio', { name: 'Side by side' })).toBeChecked()
    const before = await box(section.getByTestId('doc-proposal-before'))
    const after = await box(section.getByTestId('doc-proposal-after'))
    expect(Math.abs(before.y - after.y), 'the columns share a line').toBeLessThan(2)
    expect(after.x, 'the proposal right of the version').toBeGreaterThanOrEqual(before.x + before.width - 1)
    await expect(section.getByTestId('doc-proposal-before')).toContainText('Version 1, current')
    await expect(section.getByTestId('doc-proposal-before').locator('del', { hasText: 'with its number and email,' })).toHaveCount(1)
    await expect(section.getByTestId('doc-proposal-after')).toContainText('Proposed by plan-1')
    await expect(section.getByTestId('doc-proposal-after').locator('ins', { hasText: 'from a receipt link,' })).toHaveCount(1)
    await expect(section.getByTestId('doc-proposal-after').locator('p')).toHaveCount(2)
    // With no side, the change takes the page's width, as the send bar does.
    const diff = await box(page.getByTestId('doc-proposal-diff'))
    const bar = await box(page.getByTestId('proposal-send-bar'))
    expect(Math.abs(diff.width - bar.width), 'the change as wide as the page').toBeLessThan(2)
    // Edit before approving is on for a person who may approve (R338).
    await expect(page.getByTestId('doc-proposal-edit')).toBeEnabled()
  } else {
    // In the text by default on a phone: one column, the words taken out and put in in one paragraph.
    await expect(mode).toHaveAttribute('data-view', 'inline')
    await expect(mode.getByRole('radio', { name: 'In the text' })).toBeChecked()
    // The toggle's two choices are 44-pixel targets, as design-docs-phone.html draws them.
    for (const l of await mode.locator('label').all()) expect((await box(l)).height, 'a 44-pixel target').toBeGreaterThanOrEqual(44)
    const first = section.getByTestId('doc-proposal-inline').locator('p').first()
    await expect(first.locator('del')).toContainText('with its number and email,')
    await expect(first.locator('ins')).toContainText('from a receipt link,')
    await expect(section.getByTestId('doc-proposal-inline').locator('p').nth(1).locator('ins')).toContainText('That link works for 30 days.')
    await expect(page.getByTestId('doc-proposal-edit')).toHaveCount(0)
  }
  await expect(section.locator('del').first()).toContainText('Taken out:')
  await expect(section.locator('ins').first()).toContainText('Put in:')
  const axe = await new AxeBuilder({ page }).include('main').analyze()
  expect(axe.violations).toEqual([])

  // The toggle switches, and the choice is kept in this browser across a reload.
  await mode.getByText(wide ? 'In the text' : 'Side by side').click()
  await expect(mode).toHaveAttribute('data-view', wide ? 'inline' : 'sbs')
  await page.reload()
  await expect(page.getByTestId('doc-proposal-mode')).toHaveAttribute('data-view', wide ? 'inline' : 'sbs')
  if (wide) {
    await expect(section.getByTestId('doc-proposal-inline').locator('p').first().locator('del')).toContainText('with its number and email,')
  } else {
    // Side by side on a phone stacks the version above the proposal.
    const before = await box(section.getByTestId('doc-proposal-before'))
    const after = await box(section.getByTestId('doc-proposal-after'))
    expect(after.y, 'the proposal under the version').toBeGreaterThanOrEqual(before.y + before.height - 1)
  }
})

// A member who may only read: on the web a person reads a proposal only if
// they may approve or deny it (proposal.get), so the link answers as one
// they can't see, with no Approve or Deny. doc-proposal.html's reader's bar
// ("You can comment on PA-P14") waits on that rule.
test('A reader opening a proposed edit is told they can’t see it, with no Approve or Deny', async ({ lead, baton, browser }, info) => {
  const d = await proposed(lead.web, 'box-184r')
  const reader = await humanOn(lead.web, 'PA', 'pat', 'viewer')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([reader.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto(`/w/PA/docs/${d.key}?proposal=${d.proposal}`)
  await expect(page.getByText(`${d.proposal} isn’t here, or you can’t see it.`)).toBeVisible()
  await expect(page.getByTestId('doc-proposal-section')).toHaveCount(0)
  await expect(page.getByTestId('proposal-send-bar')).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^(Approve|Deny|Edit before approving)/ })).toHaveCount(0)
  await expect(page.getByRole('radio', { name: /^(Approve|Deny)/ })).toHaveCount(0)
  expect((await new AxeBuilder({ page }).include('main').analyze()).violations).toEqual([])
  // The document itself stays the reader's to read.
  await page.goto(`/w/PA/docs/${d.key}`)
  await expect(page.getByTestId('doc-readonly')).toContainText('You can read this document')
  await ctx.close()
})
