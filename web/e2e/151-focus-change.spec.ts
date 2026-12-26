// Playwright spec 151-focus-change (arcs plan section 6 and 7): Change
// focus, /w/PA/arcs/focus, as docs/design/arcs/focus-change.html draws it.
// The draft: a move by the Move menu, a rank by Alt+↑, at least, a pause
// with its smaller arcs ticked; Before you save from focus.validate, its
// count the same as focus.validate's; the draft kept in this browser; a
// second session's save in between, met by Save (R190, FM-2); and the
// levels: none refused, propose proposing.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { arcsWorld, changeFocus, expect44, focusOf, newArc } from './support/arcs'
import { move as transition } from './support/decision'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

const rows = (page: Page, lane: string) => page.getByTestId(`fc-lane-${lane}`).locator('[data-testid^="fc-row"]').evaluateAll((els) => els.map((e) => e.getAttribute('data-key') ?? e.getAttribute('data-testid')))

/** Opens an arc's Move menu and picks an item. */
async function move(page: Page, arc: string, item: string) {
  await page.locator(`[data-key="${arc}"]`).getByTestId('fc-move').click()
  await page.locator(`[data-key="${arc}"] [data-move="${item}"]`).click()
}

/** The draft kept in this browser, as focus.change takes it. */
const kept = (page: Page) => page.evaluate(() => JSON.parse(localStorage.getItem('baton.focus-draft:PA') ?? 'null'))

async function memberAt(lead: WebClient, handle: string, arcs: 'none' | 'propose' | 'edit'): Promise<WebClient> {
  const web = await humanOn(lead, 'PA', handle, 'member')
  if (arcs !== 'none') {
    const m = want(await lead.call('GET', `/v1/workspaces/PA/members/${handle}`), 200, 'member.get')
    want(await lead.call('PATCH', `/v1/workspaces/PA/members/${handle}`, { expected_version: m.member.version, arcs }), 200, 'member.update arcs')
  }
  return web
}

test('full: moves, a rank, at least and a pause make the draft; Before you save counts as focus.validate does; Save writes the next version', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const v = (await focusOf(lead.web)).version
  await page.goto('/w/PA/arcs/focus')
  await expect(page.getByTestId('focus-change-page')).toBeVisible()
  expect(await rows(page, 'now')).toEqual([w.checkout, 'fc-row-loose'])
  expect(await rows(page, 'next')).toEqual([w.gifts])
  expect(await rows(page, 'paused')).toEqual([w.search, w.searchSmall])
  await expect(page.getByTestId('fc-review')).toContainText('No changes yet')
  await expect(page.getByTestId('fc-save')).toBeDisabled()
  await axe(page)
  // An arc's title is plain and bold, as on the Arcs page, its link the whole arc cell, 44 pixels (R279, B-S5, B-S4).
  const title = page.locator(`[data-testid="fc-row"][data-key="${w.checkout}"] a[href^="/t/"]`)
  await expect(title).toHaveCSS('text-decoration-line', 'none')
  await expect(title).toHaveCSS('font-weight', '800')
  await expect(title).toHaveCSS('color', await page.getByTestId('focus-change-page').evaluate((e) => getComputedStyle(e).color))
  await expect44(page.locator('[data-testid^="fc-row"] a[href^="/t/"]'))

  // The gifts arc into Now by its Move menu, then up past checkout by Alt+↑.
  await move(page, w.gifts, 'now')
  expect(await rows(page, 'now')).toEqual([w.checkout, w.gifts, 'fc-row-loose'])
  await page.locator(`[data-key="${w.gifts}"]`).getByRole('button', { name: `Move ${w.gifts} up` }).focus()
  await page.keyboard.press('Alt+ArrowUp')
  expect(await rows(page, 'now')).toEqual([w.gifts, w.checkout, 'fc-row-loose'])
  await expect(page.locator(`[data-key="${w.checkout}"]`).getByTestId('fc-from')).toHaveText('From Now 1')
  await page.locator(`[data-key="${w.gifts}"]`).getByTestId('fc-at-least').selectOption('1')

  // Pause checkout: the dialog, then focus back on its Move menu.
  await move(page, w.checkout, 'pause')
  const dlg = page.getByTestId('fc-pause-dialog')
  await expect(dlg).toContainText(`Pause ${w.checkout} and what it holds?`)
  await expect(dlg).toContainText('impl-1 finishes its step')
  await axe(page)
  // The check of the draft that pauses checkout: an earlier edit's check
  // may still be answering when the pause is confirmed.
  const validated = page.waitForResponse(
    (r) =>
      r.url().endsWith('/focus/validate') &&
      r.request().method() === 'POST' &&
      ((r.request().postDataJSON()?.paused ?? []) as { arc: string }[]).some((p) => p.arc === w.checkout),
  )
  await dlg.getByTestId('fc-pause-confirm').click()
  await expect(dlg).toBeHidden()
  await expect(page.locator(`[data-key="${w.checkout}"]`).getByTestId('fc-move')).toBeFocused()
  expect(await rows(page, 'paused')).toEqual([w.search, w.searchSmall, w.checkout])

  // Before you save: focus.validate's effects, and The changes counted as it counts them.
  const review = page.getByTestId('fc-review')
  await expect(review.getByTestId('fc-effects')).toContainText('1 hand-off')
  await expect(review.getByTestId('fc-see')).toContainText('impl-1 finishes its step on')
  await expect(review.getByTestId('fc-changes')).toContainText('Hold')
  const check = await (await validated).json()
  const counted = (check.changes?.length ?? 0) + (check.changes_count ?? 0)
  expect(counted).toBe(3)
  await expect(review.getByTestId('fc-change')).toHaveCount(counted)
  await expect(review.getByTestId('fc-count')).toHaveText(String(counted))

  // Kept in this browser: a reload shows the same draft.
  await page.reload()
  await expect(page.getByTestId('fc-row-loose')).toBeVisible()
  expect(await rows(page, 'now')).toEqual([w.gifts, 'fc-row-loose'])
  await expect(page.getByTestId('fc-save')).toBeEnabled()
  await page.getByTestId('fc-save').click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  const f = await focusOf(lead.web)
  expect(f.version).toBe(v + 1)
  expect(f.now.map((r: { arc: string }) => r.arc)).toEqual([w.gifts])
  expect(f.paused.map((p: { arc: string }) => p.arc)).toEqual([w.search, w.checkout])
  expect(await kept(page)).toBeNull()
})

test('smaller arcs: unticking one in the pause keeps it running, as an exception the changes list @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  await page.goto('/w/PA/arcs/focus')
  // Who holds work under it is read after the rows, and its line moves the button.
  await expect(page.locator(`[data-key="${w.search}"]`).getByTestId('fc-how-pause')).toContainText('finishes its step')
  await page.getByTestId('fc-smaller').click()
  const dlg = page.getByTestId('fc-pause-dialog')
  const box = dlg.getByTestId('fc-hold-box')
  await expect(box).toBeChecked()
  await box.uncheck()
  await expect(dlg).toContainText('Keeps running where')
  await dlg.getByTestId('fc-pause-confirm').click()
  await expect(page.getByTestId('fc-smaller')).toBeFocused()
  await expect(page.locator(`[data-key="${w.searchSmall}"]`)).toContainText(`Keeps running where ${w.search} was`)
  await expect(page.getByTestId('fc-changes')).toContainText(`inside ${w.search}`)
  await page.getByTestId('fc-save').click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  expect((await focusOf(lead.web)).paused[0].except).toEqual([w.searchSmall])
})

test('stale: a save meeting a second session’s version keeps the draft, says what changed, compares again, and saves after review', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const v = (await focusOf(lead.web)).version
  await page.goto('/w/PA/arcs/focus')
  await move(page, w.gifts, 'now')
  await expect(page.getByTestId('fc-change')).toHaveCount(2)
  // The check has run at version v, so the save is the first to meet the newer one.
  await expect(page.getByTestId('fc-effects')).toBeVisible()

  // Meanwhile a second session (pat, at edit) takes Arcs in Now to 4.
  const pat = await memberAt(lead.web, 'pat', 'edit')
  await changeFocus(pat, (b) => ({ ...b, now_max: 4 }))

  await page.getByTestId('fc-save').click()
  const stale = page.getByTestId('fc-stale')
  await expect(stale).toContainText(`Version ${v + 1} was saved while you drafted`)
  await expect(stale).toContainText('Saved by pat')
  // The draft is kept, and compared with the new version: its own move, and pat's 4 it would set back to 3.
  expect(await rows(page, 'now')).toEqual([w.checkout, w.gifts, 'fc-row-loose'])
  await expect(page.getByTestId('fc-meta')).toContainText(`version ${v + 1}`)
  await expect(page.getByTestId('fc-changes')).toContainText('at most 4')
  expect((await kept(page)).version).toBe(v + 1)
  expect((await focusOf(lead.web)).version).toBe(v + 1)

  // Reviewed, the person takes pat's 4 and saves again.
  await page.getByTestId('fc-now-max').selectOption('4')
  await expect(page.getByTestId('fc-changes')).not.toContainText('Projects in Now')
  await expect(page.getByTestId('fc-save')).toBeEnabled()
  await page.getByTestId('fc-save').click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  const f = await focusOf(lead.web)
  expect(f.version).toBe(v + 2)
  expect(f.now_max).toBe(4)
  expect(f.now.map((r: { arc: string }) => r.arc)).toEqual([w.checkout, w.gifts])
})

test('levels: none is refused; propose reads Propose, asks a reason and proposes', async ({ lead, browser, baton }, info) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const v = (await focusOf(lead.web)).version
  for (const [handle, level] of [['sam', 'none'], ['ria', 'propose']] as const) {
    const web = await memberAt(lead.web, handle, level)
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([web.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await other.goto('/w/PA/arcs/focus')
    if (level === 'none') {
      await expect(other.getByTestId('fc-refused')).toContainText('Your projects level here is none')
      await axe(other)
    } else {
      await expect(other.getByTestId('fc-meta')).toContainText('projects · propose')
      await move(other, w.gifts, 'now')
      await expect(other.getByTestId('fc-save')).toHaveText('Propose')
      await expect(other.getByTestId('fc-save')).toBeDisabled()
      await other.getByLabel('Why this change').fill('So gift cards ship with the release.')
      await expect(other.getByTestId('fc-save')).toBeEnabled()
      // Propose: proposal.create takes a person's web session for a focus change (R259, B2-G13); the focus stays.
      await other.getByTestId('fc-save').click()
      await expect(other).toHaveURL(/\/w\/PA\/arcs$/)
      const open = want(await lead.web.call('GET', '/v1/proposals', undefined, { workspace: 'PA', state: 'pending' }), 200, 'proposal.list').proposals.filter((p: { operation: string }) => p.operation === 'focus.change')
      expect(open).toHaveLength(1)
      const p = want(await lead.web.call('GET', `/v1/proposals/${open[0].key}`, undefined, { full: true }), 200, 'proposal.get').proposal
      expect(p.proposed.by).toMatchObject({ kind: 'human', handle: 'ria' })
      expect(p.reason).toBe('So gift cards ship with the release.')
      expect(p.body.now.map((r: { arc: string }) => r.arc)).toContain(w.gifts)
      expect((await focusOf(lead.web)).version).toBe(v)
    }
    await ctx.close()
  }
})

test('ideas (R347): an agent’s idea carries the Later rows’ Move menu and Shape this; Move to Now places it, and Save writes it into Now', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const theirs = await newArc(planner.session, 'Receipts by text message')
  const other = await newArc(planner.session, 'Cache the tax table')
  const gone = await newArc(planner.session, 'Split the checkout script bundle')
  await page.goto('/w/PA/arcs/focus')
  const ideas = page.getByTestId('fc-agent-ideas')
  await expect(ideas.getByTestId('fc-idea')).toHaveCount(3)
  await axe(page)
  // Each list button names its arc to a screen reader.
  await expect(ideas.getByRole('button', { name: `Move ${theirs}` })).toBeVisible()
  await move(page, theirs, 'now')
  expect(await rows(page, 'now')).toContain(theirs)
  // Shape this acts at once, apart from the draft: the move made before it is kept.
  await ideas.getByRole('button', { name: `Shape this: ${other}` }).click()
  await expect(page.getByText(`${other} waits for a planner.`)).toBeVisible()
  await expect(ideas.getByTestId('fc-idea')).toHaveCount(1)
  expect(want(await lead.web.call('GET', `/v1/tickets/${other}`), 200, 'ticket.get').ticket.state).toBe('to-shape')
  expect(await rows(page, 'now')).toContain(theirs)
  expect((await kept(page)).draft.now.map((r: { arc: string }) => r.arc)).toContain(theirs)
  await page.getByTestId('fc-save').click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  expect((await focusOf(lead.web)).now.map((r: { arc: string }) => r.arc)).toEqual([theirs])
  // Shaped by someone else a moment ago: the refusal says why, and the list is read again.
  await page.goto('/w/PA/arcs/focus')
  await expect(ideas.getByTestId('fc-idea')).toHaveCount(1)
  // In To shape with no planner on it, it reads as Arcs reads it (BAT-153).
  await expect(page.locator(`[data-testid="fc-row"][data-key="${other}"]`)).toContainText('Ready to shape')
  want(await transition(lead.web, gone, 'to-shape'), 200, 'shaped elsewhere')
  await ideas.getByRole('button', { name: `Shape this: ${gone}` }).click()
  // The refusal names the state by its label and says someone moved it (BAT-128).
  await expect(page.getByText(`Shape this was refused for ${gone}: Someone moved ${gone} to To shape a moment ago`)).toBeVisible()
  await expect(ideas).toHaveCount(0)
  // Placed in Now, it is still an idea: its page keeps the idea's call.
  await page.goto(`/t/${theirs}`)
  await expect(page.getByTestId('arc-call')).toHaveAttribute('data-call', 'idea')
})
