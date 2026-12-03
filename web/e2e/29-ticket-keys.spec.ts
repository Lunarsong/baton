// Playwright test 29 (slice 2a plan, sections 6 and 7; appendix C5): the
// ticket page by keyboard alone. e edits the summary and Ctrl or Cmd+Enter
// saves it; a adds an entry; j and k move between entries; x expands a
// collapsed one; r replies to a question; . opens an entry's menu; m moves
// the ticket; ? lists the ticket's keys. Shortcuts are suspended while a
// text field has focus.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { append, newTicket, openTicket } from './support/ticket'

const focusedEntry = (page: import('@playwright/test').Page) => page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset.item ?? '')

test('the ticket by keyboard: e, a, j, k, x, r, . and ? @webkit', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const ticket = await newTicket(lead.web, 'Keys: the ticket by keyboard', { goal: 'Every action has a key.' })
  const old = await append(impl.session, ticket, { type: 'status', body: 'Old status.' })
  const status = await append(impl.session, ticket, { type: 'status', body: 'New status.' })
  const question = await append(impl.session, ticket, { type: 'question', body: 'Is the receipt order decided?', fields: { addressee: 'lead' } })
  await openTicket(page, ticket)

  // ? lists the ticket's keys.
  await page.keyboard.press('?')
  const help = page.getByRole('dialog', { name: 'Keyboard shortcuts' })
  await expect(help).toContainText('On a ticket')
  await expect(help).toContainText('Edit the summary')
  await expect(help).toContainText("Open the entry's menu")
  await page.keyboard.press('Escape')
  await expect(help).toBeHidden()

  // e edits the summary; typing e or a in a field types it; Ctrl+Enter saves.
  await page.keyboard.press('e')
  const editor = page.getByTestId('summary-editor')
  await expect(editor.getByLabel('Goal')).toBeFocused()
  await page.keyboard.type(' Each key is listed.')
  await expect(editor.getByLabel('Goal')).toHaveValue('Every action has a key. Each key is listed.')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(editor).toBeHidden()
  await expect(page.getByTestId('summary-goal')).toContainText('Each key is listed.')
  await expect(page.getByTestId('edit-summary')).toBeFocused()
  // Esc on an unchanged editor just closes it.
  await page.keyboard.press('e')
  await expect(editor).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(editor).toBeHidden()

  // j and k move between entries in the timeline's order, oldest first (the
  // owner's report F3): the first status's line, the newer status, the
  // question.
  await page.keyboard.press('j')
  await expect.poll(() => focusedEntry(page)).toBe(old)
  // x expands the collapsed status in place, and again hides it.
  await page.keyboard.press('x')
  await expect(page.locator(`[data-entry="${old}"]`).locator('..').getByTestId('entry-whole')).toContainText('Old status.')
  await page.keyboard.press('x')
  await expect(page.locator(`[data-entry="${old}"]`).locator('..').getByTestId('entry-whole')).toHaveCount(0)
  await page.keyboard.press('j')
  await expect.poll(() => focusedEntry(page)).toBe(status)
  await page.keyboard.press('j')
  await expect.poll(() => focusedEntry(page)).toBe(question)
  await page.keyboard.press('k')
  await expect.poll(() => focusedEntry(page)).toBe(status)
  await page.keyboard.press('j')
  await expect.poll(() => focusedEntry(page)).toBe(question)

  // r replies to the focused question; Ctrl+Enter adds the answer.
  await page.keyboard.press('r')
  const reply = page.getByRole('dialog', { name: 'Reply to the question' })
  await expect(reply.getByLabel('Text')).toBeFocused()
  await page.keyboard.type('Yes: the code first.')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(reply).toBeHidden()
  expect(want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries/${question}`), 200, 'entry.get').entry.state).toBe('answered')

  // . opens the focused entry's menu.
  await page.keyboard.press('k')
  await page.keyboard.press('.')
  await expect(page.getByRole('dialog')).toBeVisible()
  await page.keyboard.press('Escape')

  // a puts the cursor in the composer at the activity's end (the owner's
  // report F3); keys typed there are text, and Ctrl or Cmd+Enter posts it.
  await page.keyboard.press('a')
  const composer = page.getByTestId('composer-inline')
  await expect(composer.getByLabel('New entry')).toBeFocused()
  await page.keyboard.type('a note typed with e, a, j and x.')
  await expect(composer.getByLabel('New entry')).toHaveValue('a note typed with e, a, j and x.')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(composer.getByLabel('New entry')).toHaveValue('')
  await expect(page.locator('[data-testid="entry"]').filter({ hasText: 'a note typed with e, a, j and x.' })).toBeVisible()
  await composer.getByLabel('New entry').blur()

  // m opens the move picker.
  await page.keyboard.press('m')
  await expect(page.getByRole('dialog', { name: `Move ${ticket}` })).toBeVisible()
  await page.keyboard.press('Escape')
})
