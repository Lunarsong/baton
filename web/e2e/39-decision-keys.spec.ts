// Playwright test 39 (slice 2b plan, section 6; appendix C5's key map): g d
// opens the Dashboard's Decisions; j and k move between rows and Enter opens one; on the card
// 1 to 6 choose an option, c opens Change and puts the cursor in it, keys
// typed there are words, not shortcuts, Cmd or Ctrl+Enter sends, and u
// undoes inside the window; o opens Other, d Delegate. The help dialog
// lists the card's keys.
import { agentOn } from './support/api'
import { decision, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'

test('the decision keys: g d, j, k, Enter, 1 to 6, c, o, d, Ctrl+Enter and u @desktop @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_500)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const first = await raise(impl.session, { question: 'Keys: which is the urgent one?', urgency: 'urgent' })
  const second = await raise(impl.session, { question: 'Keys: which is the low one?', urgency: 'low' })

  await page.goto('/w/PA/board')
  await expect(page.getByTestId('board')).toBeVisible()
  await page.keyboard.press('g')
  await page.keyboard.press('d')
  await expect(page).toHaveURL(/\/\?view=decisions$/)
  const rows = page.getByTestId('decide-row')
  await expect(rows).toHaveCount(2)
  await expect(rows.nth(0)).toHaveAttribute('data-key', first.key)
  await page.keyboard.press('j')
  await page.keyboard.press('k')
  await page.keyboard.press('j')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/d/${second.key}$`))

  const card = page.getByTestId('decision-card')
  await expect(card.getByTestId('option')).toHaveCount(2)
  await page.keyboard.press('2')
  await expect(card.getByTestId('option').nth(1)).toHaveAttribute('data-chosen', '')
  await page.keyboard.press('1')
  await expect(card.getByTestId('option').nth(0)).toHaveAttribute('data-chosen', '')
  // c opens Change and puts the cursor in it; keys typed there are words.
  await page.keyboard.press('c')
  await expect(card.getByTestId('change-text')).toBeFocused()
  await page.keyboard.type('2 o d u: words, not keys')
  await expect(card.getByTestId('change-text')).toHaveValue('2 o d u: words, not keys')
  await expect(card.getByTestId('option').nth(0)).toHaveAttribute('data-chosen', '')
  // Ctrl+Enter sends from the text box; u, once out of it, undoes.
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(page.getByTestId('sending')).toBeVisible()
  await page.getByTestId('undo').focus()
  await page.keyboard.press('u')
  await expect(page.getByTestId('send')).toBeVisible()
  await page.waitForTimeout(2_000)
  expect((await decision(lead.web, second.key)).state).toBe('open')

  // o and d open Other and Delegate (scope is delegable), each with the cursor in it.
  // Somewhere to put focus that is not a text box: the page's breadcrumb
  // (round 1, R1-10 took the key link out of the card on its own page).
  const away = page.getByTestId('decision-crumbs').getByRole('link', { name: 'Dashboard' })
  await away.focus()
  await page.keyboard.press('o')
  await expect(card.getByTestId('other-text')).toBeFocused()
  await away.focus()
  await page.keyboard.press('d')
  await expect(card.getByTestId('delegate-to').getByTestId('picker-open')).toBeFocused()
  await away.focus()
  await page.keyboard.press('c')
  await expect(card.getByTestId('change-text')).toHaveValue('2 o d u: words, not keys')
  await page.keyboard.press('ControlOrMeta+Enter')
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent', { timeout: 10_000 })
  const d = await decision(lead.web, second.key)
  expect(d.effective_answer).toMatchObject({ kind: 'change', option: 'A', text: '2 o d u: words, not keys' })

  // The help dialog lists the card's keys.
  await page.getByTestId('decision-page').click({ position: { x: 2, y: 2 } })
  await page.keyboard.press('?')
  const help = page.getByRole('dialog', { name: 'Keyboard shortcuts' })
  await expect(help.getByText('On a decision card')).toBeVisible()
  await expect(help.getByText('Undo the send')).toBeVisible()
})
