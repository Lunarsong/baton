// Playwright test 217 (R409): a finished arc leaves the focus by itself. An
// arc in Now accepted from Checking on its page leaves Now in the same move,
// and the focus history says so as a change by the system; the Arcs page
// ends with Finished recently, closed until opened, which lists it as
// accepted by lead. With Config's "When an arc finishes" set to move up the
// first arc in Next, that arc joins the end of Now. A done arc a lane still
// lists (a focus change may name one, with a warning) offers Done · remove
// from focus, and so does a dropped arc a pause still lists as its
// exception, on its row under the pause. On Change focus and in its pause
// dialog such an exception is never kept running and leaves the draft
// only when Dropped · remove from focus is chosen. A done exception with a
// ready ticket made under it after says the ticket is still offered. A done
// arc reopened on its page while the focus names its most arcs is kept and
// not placed: a toast gives the reply's focus_full words, and the history
// records the reopen.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { arcsWorld, builtArc, changeFocus, child, focusOf, newArc, toChecking, type ArcsWorld, type BuiltArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

const arcsIn = (f: any, lane: 'now' | 'next' | 'paused'): string[] => ((f[lane] ?? []) as { arc: string }[]).map((r) => r.arc)

/** The built arc in Now's first place, then in Checking. */
async function checkingInNow(lead: WebClient): Promise<{ w: ArcsWorld; b: BuiltArc }> {
  const w = await arcsWorld(lead)
  const b = await builtArc(lead, w)
  await changeFocus(lead, (f) => ({ ...f, now: [{ arc: b.arc, at_least: 1 }, ...(f.now as unknown[])], loose_at: (f.loose_at as number) + 1 }))
  await toChecking(lead, w, b)
  expect(arcsIn(await focusOf(lead), 'now')[0]).toBe(b.arc)
  return { w, b }
}

test('an arc accepted from Checking leaves Now by itself; the history says why, by the system; Finished recently lists it, accepted by lead', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const { w, b } = await checkingInNow(lead.web)
  const v = (await focusOf(lead.web)).version

  await page.goto(`/t/${b.arc}`)
  const strip = page.getByTestId('arc-strip')
  await expect(strip.locator('[aria-current="step"]')).toHaveText('Checking')
  await page.getByTestId('arc-approve').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText(`Accept the outcome of ${b.arc}?`)
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(strip.locator('[aria-current="step"]')).toHaveText('Done')

  // The same move wrote the focus: out of Now, the freed place left free.
  const f = await focusOf(lead.web)
  expect(f.version).toBe(v + 1)
  expect(arcsIn(f, 'now')).toEqual([w.checkout])
  expect(arcsIn(f, 'next')).toEqual([w.gifts])

  await page.goto('/w/PA/arcs')
  const now = page.getByTestId('lane-now')
  await expect(now.locator(`[data-testid="arc-row"][data-key="${w.checkout}"]`)).toBeVisible()
  await expect(now.locator(`[data-key="${b.arc}"]`)).toHaveCount(0)
  const line = page.getByTestId('arcs-version').first()
  await expect(line).toContainText(`${b.arc} is done, so it leaves Now.`)
  await expect(line).toContainText(`Version ${v + 1} · system`)

  // Finished recently ends the focus, closed until opened: the newest first, each linking to its arc.
  const fin = page.getByTestId('arcs-finished')
  await expect(fin).toBeVisible()
  await expect(fin).not.toHaveAttribute('open')
  await fin.locator('summary').click()
  const rows = fin.getByTestId('arc-finished')
  await expect(rows).toHaveCount(2)
  await expect(rows.nth(0)).toHaveAttribute('data-key', b.arc)
  await expect(rows.nth(0)).toContainText(/accepted by lead (just now|1 min ago)/)
  await expect(rows.nth(1)).toHaveAttribute('data-key', w.dropped)
  await expect(rows.nth(1)).toContainText(/dropped by lead (just now|\d+ min ago)/)
  await expect(fin).toContainText('Done or dropped in the last 14 days.')
  await axe(page)
  await rows.nth(0).getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/t/${b.arc}$`))
})

test('with When an arc finishes set to move up on Config, the first arc in Next joins the end of Now', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const { w, b } = await checkingInNow(lead.web)

  await page.goto('/w/PA/admin/config#capacity')
  const card = page.getByTestId('cfg-card-capacity')
  const pick = card.getByLabel('When a project finishes', { exact: true })
  await expect(pick).toHaveValue('free')
  await expect(pick).toHaveAttribute('data-testid', 'cfg-arc-finished')
  await pick.selectOption('move_up')
  await expect(card).toContainText('was: leave its place free')
  await expect(card).toContainText('the first project in Next moves up to the end of Now')
  await card.getByTestId('cfg-save').click()
  await expect(page.getByRole('status').filter({ hasText: 'Capacity' })).toContainText(/Capacity: saved as config version \d+\./)
  await expect(page.getByTestId('cfg-sum-capacity')).toContainText('Next’s first moves up when a project finishes')
  expect(want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get').config.arc_finished).toBe('move_up')

  want(await move(lead.web, b.arc, 'done'), 200, 'accept the outcome')
  const f = await focusOf(lead.web)
  // After the arcs already in Now, above the loose row that is last.
  expect(arcsIn(f, 'now')).toEqual([w.checkout, w.gifts])
  expect(f.loose_at).toBeGreaterThanOrEqual(2)
  expect(arcsIn(f, 'next')).toEqual([])

  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('lane-now').locator(`[data-testid="arc-row"][data-key="${w.gifts}"]`)).toBeVisible()
  await expect(page.getByTestId('lane-next').locator(`[data-key="${w.gifts}"]`)).toHaveCount(0)
  await expect(page.getByTestId('arcs-version').first()).toContainText(`${b.arc} is done, so it leaves Now; ${w.gifts} moves up from Next.`)
})

test('a done arc a lane still lists offers Done · remove from focus, which takes it out of the focus', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const b = await builtArc(lead.web, w)
  await toChecking(lead.web, w, b)
  // Accepted in Later: in no lane, so the move writes no focus.
  const v = (await focusOf(lead.web)).version
  want(await move(lead.web, b.arc, 'done'), 200, 'accept the outcome')
  expect((await focusOf(lead.web)).version).toBe(v)
  // A focus change may still name a done arc: arc_closed warns and refuses nothing.
  await changeFocus(lead.web, (f) => ({ ...f, next: [...(f.next as unknown[]), { arc: b.arc }] }))
  expect(arcsIn(await focusOf(lead.web), 'next')).toEqual([w.gifts, b.arc])

  await page.goto('/w/PA/arcs')
  const row = page.getByTestId('lane-next').locator(`[data-testid="arc-row"][data-key="${b.arc}"]`)
  const remove = row.getByTestId('arc-remove-finished')
  await expect(remove).toHaveText('Done · remove from focus')
  await expect(remove).toHaveAccessibleName(`Remove ${b.arc} from the focus`)
  await expect(page.getByTestId('lane-next').getByTestId('arc-remove-finished')).toHaveCount(1)
  await axe(page)
  await remove.click()
  await expect(page.getByRole('status').filter({ hasText: b.arc })).toContainText(`${b.arc} is out of the focus.`)
  await expect(page.getByTestId('lane-next').locator(`[data-key="${b.arc}"]`)).toHaveCount(0)
  await expect(page.getByTestId('lane-next').locator(`[data-testid="arc-row"][data-key="${w.gifts}"]`)).toBeVisible()
  expect(arcsIn(await focusOf(lead.web), 'next')).toEqual([w.gifts])
})

test('a dropped arc a pause still lists as its exception offers Dropped · remove from focus on its row under the pause', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  // Dropped while held with its parent, as no exception: the move writes no focus.
  const v = (await focusOf(lead.web)).version
  want(await move(lead.web, w.searchSmall, 'dropped', { reason: 'Typo hints wait for the new index.' }), 200, 'drop the smaller arc')
  expect((await focusOf(lead.web)).version).toBe(v)
  // A focus change may still name it as the pause's exception: arc_closed warns and refuses nothing.
  await changeFocus(lead.web, (f) => ({ ...f, paused: [{ arc: w.search, except: [w.searchSmall] }] }))
  expect((await focusOf(lead.web)).paused[0].except).toEqual([w.searchSmall])

  await page.goto('/w/PA/arcs')
  const paused = page.getByTestId('lane-paused')
  const row = paused.locator(`[data-testid="arc-row-inside"][data-key="${w.searchSmall}"]`)
  await expect(row).toContainText('Not offered')
  const remove = row.getByTestId('arc-remove-finished')
  await expect(remove).toHaveText('Dropped · remove from focus')
  await expect(remove).toHaveAccessibleName(`Remove ${w.searchSmall} from the focus`)
  await axe(page)
  await remove.click()
  await expect(page.getByRole('status').filter({ hasText: w.searchSmall })).toContainText(`${w.searchSmall} is out of the focus.`)
  await expect(paused.locator(`[data-key="${w.searchSmall}"]`)).toHaveCount(0)
  await expect(paused.locator(`[data-testid="arc-row"][data-key="${w.search}"]`)).toBeVisible()
  const f = await focusOf(lead.web)
  expect(arcsIn(f, 'paused')).toEqual([w.search])
  expect(f.paused[0].except ?? []).toEqual([])
})

/** e2e 217's dropped exception, with a second smaller arc held with the pause: the paused search arc lists the dropped one as its exception. */
async function droppedException(lead: WebClient): Promise<{ w: ArcsWorld; filters: string }> {
  const w = await arcsWorld(lead)
  const filters = await newArc(lead, 'Filters for search results', { parent: w.search })
  want(await move(lead, filters, 'to-shape'), 200, 'shape this, inside')
  want(await move(lead, w.searchSmall, 'dropped', { reason: 'Typo hints wait for the new index.' }), 200, 'drop the smaller arc')
  await changeFocus(lead, (f) => ({ ...f, paused: [{ arc: w.search, except: [w.searchSmall] }] }))
  expect((await focusOf(lead)).paused[0].except).toEqual([w.searchSmall])
  return { w, filters }
}

test('on Change focus a dropped exception is not kept running, and leaves the focus only when Dropped · remove from focus is chosen', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const { w, filters } = await droppedException(lead.web)
  await page.goto('/w/PA/arcs/focus')
  const fp = page.getByTestId('fc-lane-paused')
  const row = fp.locator(`[data-testid="fc-row-inside"][data-key="${w.searchSmall}"]`)
  await expect(row).toContainText('Not offered')
  await expect(row).not.toContainText('running')
  const remove = row.getByTestId('fc-remove-finished')
  await expect(remove).toHaveText('Dropped · remove from focus')
  await expect(remove).toHaveAccessibleName(`Remove ${w.searchSmall} from the focus`)
  // How it pauses counts the held smaller arc alone.
  const how = fp.getByTestId('fc-how-pause')
  await expect(how).toContainText(`Holds 1 effort, ${filters}. None kept running.`)
  await axe(page)

  // The pause dialog lists the dropped arc apart, with no box; its choices kept as they are leave the draft as it is.
  await how.getByTestId('fc-smaller').click()
  const dlg = page.getByTestId('fc-pause-dialog')
  await expect(dlg.getByTestId('fc-hold-box')).toHaveCount(1)
  const inDialog = dlg.locator(`[data-testid="fc-hold-finished"][data-key="${w.searchSmall}"]`)
  await expect(inDialog).toContainText('Not offered')
  await expect(inDialog.getByTestId('fc-remove-finished')).toHaveText('Dropped · remove from focus')
  await expect(dlg).not.toContainText('running where')
  await axe(page)
  await dlg.getByTestId('fc-pause-confirm').click()
  await expect(dlg).toHaveCount(0)
  await expect(page.getByTestId('fc-review')).toContainText('No changes yet')

  // Chosen on its row, it leaves the draft, the changes say so, and the save takes it out of the focus.
  await remove.click()
  await expect(row).toHaveCount(0)
  const changes = page.getByTestId('fc-changes')
  await expect(changes).toContainText(`${w.searchSmall} · listed inside ${w.search}`)
  await expect(changes).toContainText(`${w.searchSmall} · out of the focus`)
  await expect(changes).not.toContainText('Runs on')
  await page.getByTestId('fc-save').click()
  await expect.poll(async () => (await focusOf(lead.web)).paused[0].except ?? []).toEqual([])
  expect(arcsIn(await focusOf(lead.web), 'paused')).toEqual([w.search])
})

test('a done exception with a ready ticket made under it after says the ticket is still offered, on Arcs and on Change focus, and an agent takes it', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await arcsWorld(lead.web)
  const b = await builtArc(lead.web, w)
  await toChecking(lead.web, w, b)
  want(await move(lead.web, b.arc, 'done'), 200, 'accept the outcome')
  // Inside the paused search arc, so the pause may list it as its exception.
  want(await lead.web.call('POST', `/v1/tickets/${b.arc}/links`, { kind: 'child-of', target: w.search, idempotency_key: `inside-${Date.now()}` }), 201, 'the done arc inside the paused arc')
  const late = await child(lead.web, b.arc, 'Codes in the receipt email')
  want(await move(lead.web, late, 'ready'), 200, 'the late ticket ready')
  await changeFocus(lead.web, (f) => ({ ...f, paused: [{ arc: w.search, except: [b.arc] }] }))

  await page.goto('/w/PA/arcs')
  const row = page.getByTestId('lane-paused').locator(`[data-testid="arc-row-inside"][data-key="${b.arc}"]`)
  await expect(row).toContainText('1 ticket still offered')
  await expect(row).not.toContainText('Not offered')
  await expect(row.getByTestId('arc-remove-finished')).toHaveText('Done · remove from focus')
  await page.goto('/w/PA/arcs/focus')
  const fcRow = page.getByTestId('fc-lane-paused').locator(`[data-testid="fc-row-inside"][data-key="${b.arc}"]`)
  await expect(fcRow).toContainText('1 ticket still offered')
  await expect(fcRow.getByTestId('fc-remove-finished')).toHaveText('Done · remove from focus')
  // As the words say: the server runs the exception in Now, so an agent may take the ticket.
  want(await claimMove(w.impl1.session, late, 'in-progress'), 200, 'an agent claims the late ticket')
})

test('a done arc reopened while the focus names its most arcs is kept and not placed: the toast says so, to place it by hand, and the history records it', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await arcsWorld(lead.web)
  const b = await builtArc(lead.web, w)
  await toChecking(lead.web, w, b)
  want(await move(lead.web, b.arc, 'done'), 200, 'accept the outcome')
  // The focus filled to its most arcs (50), counting a pause's exceptions, the done arc not among them.
  const f = await focusOf(lead.web)
  const listed = arcsIn(f, 'now').length + arcsIn(f, 'next').length + ((f.paused ?? []) as { except?: string[] }[]).reduce((n, p) => n + 1 + (p.except?.length ?? 0), 0)
  const more = await Promise.all(Array.from({ length: 50 - listed }, (_, i) => newArc(lead.web, `Filler outcome ${i + 1}`)))
  await changeFocus(lead.web, (fb) => ({ ...fb, next: [...(fb.next as unknown[]), ...more.map((arc) => ({ arc }))] }))
  const v = (await focusOf(lead.web)).version

  await page.goto(`/t/${b.arc}`)
  const strip = page.getByTestId('arc-strip')
  await page.getByTestId('arc-reopen').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await dlg.getByRole('textbox').fill('The receipt still shows the full price.')
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(strip.locator('[aria-current="step"]')).toHaveText('Building')
  await expect(page.getByTestId('toast').filter({ hasText: `The focus is full, so ${b.arc} is not placed; place it by hand.` })).toBeVisible()

  // Kept, and not placed: a version that changes nothing, which the history records.
  const g = await focusOf(lead.web)
  expect(g.version).toBe(v + 1)
  expect([...arcsIn(g, 'now'), ...arcsIn(g, 'next')]).not.toContain(b.arc)
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('arcs-version').first()).toContainText(`${b.arc} reopened while the focus was full, so it was not placed.`)
})
