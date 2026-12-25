// Playwright test 4 (plan section 9): drag backlog to ready; a drop on done
// is refused, the allowed targets are shown and the card returns; drag
// in-progress to in-review, get the prompt for exactly head_revision and
// verification, fill it in, and the card moves. The refused drop on done
// drags the awaiting-approval card, the one in view beside done at
// 1280x800 (see dragCard).
import type { Page } from '@playwright/test'
import { boardReady, card, column, dragCard, expect, test } from './support/fixtures'

test.describe('@desktop', () => {
  test('drags cards: an allowed move, a refused drop, and the missing-fields prompt @webkit', async ({ leadPage: page, lead }) => {
    const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
    const inState = (st: string): string[] => board.columns.find((c: { state: string }) => c.state === st).cards.map((c: { key: string }) => c.key)
    const [fromBacklog] = inState('backlog')
    const [refused] = inState('awaiting-approval')
    const [working] = inState('in-progress')
    expect(fromBacklog && refused && working, 'the demo has tickets in backlog, awaiting-approval and in-progress').toBeTruthy()

    await page.goto('/w/PA/board')
    await boardReady(page)

    // While dragging, only the columns the workflow allows from backlog light up.
    await expectHighlights(page, fromBacklog, ['ready', 'wont-fix'])

    // backlog -> ready: allowed, and the card moves at once.
    await dragCard(page, fromBacklog, 'ready')
    await expect(column(page, 'ready').locator(`[data-key="${fromBacklog}"]`)).toBeVisible()
    await expect(page.getByText(`${fromBacklog} moved to Ready.`)).toBeVisible()
    await expect.poll(async () => (await lead.web.call('GET', `/v1/tickets/${fromBacklog}`)).body.ticket.state).toBe('ready')

    // awaiting-approval -> done: refused; the allowed targets are shown and the card stays.
    await dragCard(page, refused, 'done')
    const dialog = page.getByRole('dialog', { name: `${refused} was not moved` })
    await expect(dialog).toBeVisible()
    await expect(dialog).toContainText('cannot move from Awaiting approval to Done')
    await expect(dialog.getByTestId('allowed-targets')).toHaveText("Approved (human-only); In review (human-only); Won't fix (human-only; needs won’t fix reason)")
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(column(page, 'awaiting-approval').locator(`[data-key="${refused}"]`)).toBeVisible()
    await expect(column(page, 'done').locator('[data-testid="card"]')).toHaveCount(0)
    expect((await lead.web.call('GET', `/v1/tickets/${refused}`)).body.ticket.state).toBe('awaiting-approval')

    // in-progress -> in-review: the dialog asks for exactly head_revision and verification.
    await dragCard(page, working, 'in-review')
    const fields = page.getByTestId('missing-fields')
    await expect(fields).toBeVisible()
    await expect(fields).toContainText('This move needs 2 more fields: Head revision, Verification.')
    await expect(fields.getByRole('textbox')).toHaveCount(4) // the revision, and one table row of three cells
    await expect(fields.locator('[data-field="fields.verification"]')).toBeVisible()
    // The card has not moved yet.
    await expect(column(page, 'in-progress').locator(`[data-key="${working}"]`)).toBeVisible()

    // A revision that is not hexadecimal is caught before sending.
    await fields.getByLabel('Head revision').fill('not-hex')
    await fields.getByLabel('Check, row 1').fill('unit tests')
    await fields.getByLabel('Result, row 1').fill('pass')
    await fields.getByLabel('Evidence, row 1').fill('go test ./... ok')
    await page.getByRole('button', { name: 'Move to In review' }).click()
    await expect(fields).toContainText('7 to 40 hexadecimal characters.')

    await fields.getByLabel('Head revision').fill('a1b2c3d4')
    await page.getByRole('button', { name: 'Move to In review' }).click()
    await expect(fields).toBeHidden()
    await expect(column(page, 'in-review').locator(`[data-key="${working}"]`)).toBeVisible()

    const t = (await lead.web.call('GET', `/v1/tickets/${working}`, undefined, { full: true })).body.ticket
    expect(t.state).toBe('in-review')
    expect(t.fields).toMatchObject({ head_revision: 'a1b2c3d4', verification: [{ check: 'unit tests', result: 'pass', evidence: 'go test ./... ok' }] })
  })
})

/** Starts a drag of key, checks which columns light up, and drops it back. */
async function expectHighlights(page: Page, key: string, want: string[]) {
  const box = await card(page, key).boundingBox()
  if (!box) throw new Error(`${key} is not on the board`)
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2 + 30, box.y + box.height / 2 + 10, { steps: 5 })
  await expect(page.locator('[data-testid="column"][data-drop="allowed"]').first()).toBeVisible()
  const lit = await page.locator('[data-testid="column"][data-drop="allowed"]').evaluateAll((els) => els.map((e) => e.getAttribute('data-state')))
  expect([...new Set(lit)]).toEqual(want)
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 5 })
  await page.mouse.up()
  await expect(page.locator('[data-testid="column"][data-drop="allowed"]')).toHaveCount(0)
}
