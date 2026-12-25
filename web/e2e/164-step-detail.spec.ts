// Playwright spec 164-step-detail (BAT-143 part 1, the owner's option A;
// BAT-145): a plan step's detail on the arc page, "Details" at the end of
// its Done when, closed by default, opening beneath the step at 12 lines
// with Show all; Expand all beside the plan's head when two or more steps
// have one; the step's edit with its Detail folded; and the ticket made
// from a step, which shows the step under its Goal and names it in words.
import { want } from './support/api'
import { arcsWorld, newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { key } from './support/ticket'
import { expect, test } from './support/fixtures'

const LONG = ['The provider refunds one charge per call.', '', '### How the parts are sent', '', ...Array.from({ length: 24 }, (_, i) => `- Part ${i + 1} is its own call, keyed by the order and the card.`), '', 'The last line of the long detail.'].join('\n')
const SHORT = 'A declined part is retried once a day for a day.\n\nSupport sees it on the order.'

test('a step’s Details toggle: closed by default, opened by keyboard beneath the step at 12 lines, Show all, Expand all outside the head; the step’s edit with its Detail folded @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Split refunds across cards')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const add = async (text: string, done_when: string, detail?: string) =>
    want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when, detail, idempotency_key: key('item') }), 201, 'item.add').item.id as string
  await add('A refund can be split across cards', 'Support splits one refund across two cards', LONG)
  await add('Each part goes back to its card', 'Each part lands on its own card within a minute')
  await add('A declined part is retried', 'The other parts still go through', SHORT)
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  await page.goto(`/t/${arc}`)
  const plan = page.getByTestId('arc-plan')
  const steps = plan.getByTestId('arc-item')
  await expect(steps).toHaveCount(3)
  // Closed by default; only the steps with a detail have the toggle; the head's words stay as they were.
  const toggles = plan.getByTestId('step-details')
  await expect(toggles).toHaveCount(2)
  await expect(steps.nth(1).getByTestId('step-details')).toHaveCount(0)
  await expect(plan.getByTestId('step-detail')).toHaveCount(0)
  await expect(plan.getByRole('heading', { name: 'Review the plan: 3 steps' })).toBeVisible()
  const first = steps.nth(0).getByTestId('step-details')
  await expect(first).toHaveAttribute('aria-expanded', 'false')
  await expect(first).toHaveAccessibleName('Details of step 1')

  // By keyboard: the detail opens beneath its step, the region the toggle controls.
  await first.focus()
  await page.keyboard.press('Enter')
  await expect(first).toHaveAttribute('aria-expanded', 'true')
  const region = page.getByRole('region', { name: 'Details of step 1' })
  await expect(region).toBeVisible()
  expect(await region.getAttribute('id')).toBe(await first.getAttribute('aria-controls'))
  await expect(steps.nth(0).getByTestId('step-detail')).toBeVisible()
  // At most 12 lines, then Show all; Show all shows the rest.
  const body = region.getByTestId('step-detail-body')
  const line = await body.evaluate((e) => parseFloat(getComputedStyle(e).lineHeight))
  expect((await body.boundingBox())!.height).toBeLessThanOrEqual(12 * line + 1)
  await expect(region.getByText('The last line of the long detail.')).not.toBeInViewport()
  const all = region.getByTestId('step-detail-body-toggle')
  await expect(all).toHaveText(/Show all/)
  await all.focus()
  await page.keyboard.press('Enter')
  await expect(all).toHaveText(/Show less/)
  await expect(region.getByText('The last line of the long detail.')).toBeVisible()
  // Space on the toggle closes it again.
  await first.focus()
  await page.keyboard.press('Space')
  await expect(first).toHaveAttribute('aria-expanded', 'false')
  await expect(region).toHaveCount(0)

  // Expand all opens both, each at its cap; Collapse all closes them; it is no part of the head's words.
  const expand = plan.getByTestId('arc-expand-all')
  await expect(expand).toHaveText('Expand all')
  await expand.click()
  await expect(plan.getByTestId('step-detail')).toHaveCount(2)
  await expect(page.getByRole('region', { name: 'Details of step 3' })).toContainText('Support sees it on the order.')
  await expect(expand).toHaveText('Collapse all')
  await expect(plan.getByRole('heading', { name: 'Review the plan: 3 steps' })).toBeVisible()
  await expand.click()
  await expect(plan.getByTestId('step-detail')).toHaveCount(0)

  // The step's edit, for a person at edit level: Step, Done when, and the Detail folded; saved with item.update.
  await steps.nth(1).getByTestId('arc-step-menu').click()
  await page.getByTestId('arc-step-edit').click()
  const dlg = page.getByRole('dialog', { name: 'Edit the step' })
  await expect(dlg.getByLabel('Step')).toHaveValue('Each part goes back to its card')
  await expect(dlg.getByLabel('Done when (optional)')).toHaveValue('Each part lands on its own card within a minute')
  await expect(dlg.getByTestId('edit-item-owner')).toHaveCount(0)
  const fold = dlg.getByTestId('edit-item-detail')
  await expect(fold).not.toHaveAttribute('open', '')
  await fold.locator('summary').click()
  // The Detail's hint sits above its editor, as drawn (R379).
  const hintBox = await fold.getByTestId('edit-item-detail-hint').boundingBox()
  const editorBox = await fold.locator('textarea').boundingBox()
  expect(hintBox!.y + hintBox!.height).toBeLessThanOrEqual(editorBox!.y)
  await fold.locator('textarea').fill('Refund each part with `payments.refund`, keyed by the card.')
  await dlg.getByRole('button', { name: 'Save the step' }).click()
  await expect(dlg).toHaveCount(0)
  const edited = steps.nth(1).getByTestId('step-details')
  await expect(edited).toHaveAccessibleName('Details of step 2')
  await edited.click()
  await expect(page.getByRole('region', { name: 'Details of step 2' })).toContainText('Refund each part with payments.refund, keyed by the card.')
  await expect(plan.getByTestId('arc-expand-all')).toHaveText('Expand all')
})

test('the ticket made from a step shows it under the Goal with its detail folded, and its Details panel names the step in words, linking to the plan (BAT-145)', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Split refunds to cards')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const ids: string[] = []
  for (const [text, done_when, detail] of [
    ['A refund can be split across cards', 'Support splits one refund', undefined],
    ['Each part goes back to its card', 'Each part lands on its own card', LONG],
  ] as const)
    ids.push(want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when, detail, idempotency_key: key('item') }), 201, 'item.add').item.id)
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release')
  want(await move(lead.web, arc, 'building'), 200, 'approve plan')
  const t = want(
    await w.planner.session.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Refund each part to its card', priority: 'normal', parent: arc, fields: { from_item: ids[1] }, summary: { goal: 'Each card’s part goes back to that card, once.' }, idempotency_key: key('child') }),
    201,
    'ticket.create from step 2',
  ).ticket.key as string
  await page.goto(`/t/${t}`)
  const row = page.getByTestId('summary-from-plan')
  await expect(row).toContainText('From the plan')
  await expect(row).toContainText(`${arc} · step 2 of 2`)
  await expect(row).toContainText('Each part goes back to its card')
  await expect(row).toContainText('Each part lands on its own card')
  // Folded: the detail opens from Details, at its 12-line cap.
  const toggle = row.getByTestId('from-plan-details')
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(row.getByTestId('step-detail')).toHaveCount(0)
  await toggle.click()
  await expect(row.getByTestId('step-detail')).toContainText('The provider refunds one charge per call.')
  await expect(row.getByTestId('step-detail-body-toggle')).toHaveText(/Show all/)
  // The Details panel names the step in words and links to the arc's plan; never the item's id.
  const named = page.getByTestId('detail-from-plan')
  await expect(named).toHaveText(`${arc}, step 2: Each part goes back to its card`)
  await expect(named).toHaveAttribute('href', `/t/${arc}#plan`)
  await expect(page.getByText(ids[1]!)).toHaveCount(0)
  await expect(page.getByText('From item', { exact: true })).toHaveCount(0)
  await named.click()
  await expect(page).toHaveURL(new RegExp(`/t/${arc}#plan$`))
  await expect(page.getByTestId('arc-plan')).toBeVisible()

  // A ticket under that one, on step 1 of the same arc: its page names the
  // arc's step, not one of its parent's.
  const below = want(
    await w.planner.session.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Say which card got what', priority: 'normal', parent: t, fields: { from_item: ids[0] }, idempotency_key: key('ticket') }),
    201,
    'ticket.create below, from step 1',
  ).ticket.key as string
  await page.goto(`/t/${below}`)
  await expect(page.getByTestId('summary-from-plan')).toContainText(`${arc} · step 1 of 2`)
  await expect(page.getByTestId('detail-from-plan')).toHaveText(new RegExp(`^${arc}, step 1: `))
  await expect(page.getByTestId('detail-from-plan')).toHaveAttribute('href', `/t/${arc}#plan`)
})
