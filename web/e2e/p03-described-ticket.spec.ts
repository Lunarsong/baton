// Playwright test p03 (the polish batch, round 0; ruling R94, audit F05):
// New ticket has a Goal and a Description, each in the shared editor with
// its toolbar, sent as the summary in ticket.create, byte for byte. The
// ticket is described when it is made, and moves to ready, which needs a
// goal, without being opened again.
import { want } from './support/api'
import { utf8 } from './support/decision'
import { expect, test } from './support/fixtures'
import { pickMove } from './support/ticket'

test('create a described ticket and move it to ready @webkit', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/new')
  const form = page.getByTestId('new-ticket')
  await form.getByLabel('Title').fill('Receipts: list the discount above the gift card')
  const goal = form.getByTestId('new-goal')
  const notes = form.getByTestId('new-notes')
  // Each field's own editor, found from the field: a `has` locator is
  // queried inside each editor, so it takes a single step (review q-02).
  for (const id of ['new-goal', 'new-notes']) await expect(form.locator('[data-markdown-editor]').filter({ has: page.getByTestId(id) }).getByRole('toolbar')).toBeVisible()
  const goalText = '  Receipts list the **discount** first.  '
  const notesText = '## Steps\n1. Apply a discount code.\n2. Pay part by gift card.\n\n> The terms page says discount first. Café 👍🏽'
  await goal.fill(goalText)
  await notes.fill(notesText)
  // Backlog, chosen over Automatic's ready (D34 A), so the move is the
  // person's: Automatic would file it in ready itself.
  await form.getByTestId('new-state').selectOption('backlog')
  await form.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page.getByTestId('ticket-page')).toBeVisible()
  const t = new URL(page.url()).pathname.split('/').pop()!

  // The server holds what the boxes held.
  const s = want(await lead.web.call('GET', `/v1/tickets/${t}/summary`), 200, 'summary.get').summary
  expect(utf8(s.goal ?? s.fields?.goal)).toEqual(utf8(goalText))
  expect(utf8(s.notes ?? s.fields?.notes)).toEqual(utf8(notesText))
  await expect(page.getByTestId('summary')).toContainText('discount')

  // It moves to ready at once: the goal is already there.
  // The header's Move (round 1, R1-19).
  await pickMove(page, t, 'ready')
  await expect(page.getByTestId('missing-fields')).toHaveCount(0)
  await expect(page.getByTestId('ticket-state')).toContainText('ready')
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.state).toBe('ready')
})

test('a goal over its limit is refused in the form, before anything is sent', async ({ leadPage: page }) => {
  await page.goto('/w/PA/new')
  const form = page.getByTestId('new-ticket')
  await form.getByLabel('Title').fill('Too long a goal')
  await form.getByTestId('new-goal').fill('x'.repeat(301))
  let sent = 0
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().endsWith('/v1/workspaces/PA/tickets')) sent++
  })
  await form.getByRole('button', { name: 'Create ticket' }).click()
  await expect(form.getByText('At most 300 characters; 1 over.')).toBeVisible()
  expect(sent).toBe(0)
})
