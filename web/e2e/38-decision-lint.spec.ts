// Playwright test 38 (slice 2b plan, section 7; acceptance I13; appendix
// D4): an answer the redaction lint refuses stores nothing and is never
// rewritten. The card marks each match in the words as sent, with its fix,
// and keeps the draft exactly as typed for the human to edit; the edited
// words are then stored byte for byte. On a phone and a desktop.
import { agentOn } from './support/api'
import { decision, LINT_PATH, LINT_TEXT, raise, undoWindow, utf8, commentBox } from './support/decision'
import { expect, test } from './support/fixtures'
import { scrollsSideways } from './support/ticket'

test('a lint refusal marks each match with its fix, keeps the draft, and stores nothing @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { question: 'Lint: where is the trace of the failing run?' })

  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.getByTestId('mode-other').click()
  await card.getByTestId('other-text').fill(LINT_TEXT)
  const comment = 'Second path: ' + LINT_PATH + '\nthanks'
  await (await commentBox(card)).fill(comment)
  const typed = await card.getByTestId('other-text').inputValue()
  await page.getByTestId('send').click()

  const result = card.getByTestId('card-result')
  await expect(result).toHaveAttribute('data-outcome', 'lint')
  // Each match is marked where it is, after the emoji, under the words and the comment it is in.
  await expect(card.getByTestId('lint-text').getByTestId('lint-mark')).toHaveText(LINT_PATH)
  await expect(card.getByTestId('lint-comment').getByTestId('lint-mark')).toHaveText(LINT_PATH)
  await expect(card.getByTestId('lint-text')).toContainText(LINT_TEXT)
  await expect(card.getByTestId('lint-text').getByTestId('lint-fix')).toContainText(`${LINT_PATH} is a local path.`)
  // The marks sit under their text boxes.
  const box = (await card.getByTestId('other-text').boundingBox())!
  const marks = (await card.getByTestId('lint-text').boundingBox())!
  expect(marks.y).toBeGreaterThanOrEqual(box.y + box.height)
  // Nothing was stored, and the draft is as typed.
  const after = await decision(lead.web, d.key)
  expect(after.state).toBe('open')
  expect(after.answers ?? []).toHaveLength(0)
  await expect(card.getByTestId('other-text')).toHaveValue(typed)
  await expect(card.getByTestId('comment')).toHaveValue(comment)
  expect(await scrollsSideways(page)).toBe(false)

  // The human edits the words; the edit is stored byte for byte.
  const edited = typed.replace(LINT_PATH, 'the run 3 trace, attached to the run')
  await card.getByTestId('other-text').fill(edited)
  await card.getByTestId('comment').fill('thanks')
  await page.getByTestId('send').click()
  await expect(result).toHaveAttribute('data-outcome', 'sent')
  const stored = await decision(lead.web, d.key)
  expect(utf8(stored.effective_answer.text)).toEqual(utf8(edited))
  expect(stored.effective_answer.comment).toBe('thanks')
})
