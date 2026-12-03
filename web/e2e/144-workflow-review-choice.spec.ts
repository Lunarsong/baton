// The Workflow editor's review choice (R305, R306): an admin ticks a move's
// "A review by someone other than who did the work" on in review → awaiting
// approval, the move the rule is for, and sees "By another
// session" chosen; the save writes review_by_other "session". Unticking turns
// the rule off: the draft's change list shows it as a change, and the saved
// move has no review rule. Desktop and phone, with no sideways scroll. With
// BATON_SCREENS set, the move's rules are captured on a desktop, Slate light,
// before and after the box is ticked.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'
import { scrollsSideways, setLook } from './support/ticket'

const BOX = 'A review by someone other than who did the work'

/** Opens the editor's Moves view and the rules of the move named move. */
async function openRules(page: Page, phone: boolean, move: string) {
  await page.goto('/w/PA/admin/workflow')
  if (phone) await page.getByRole('combobox', { name: 'Show' }).selectOption('moves')
  else await page.getByRole('tab', { name: 'Moves' }).click()
  await page.getByRole('button', { name: `Rules for ${move}`, exact: true }).first().click()
  const rules = page.getByTestId('wf-rules')
  await expect(rules).toBeVisible()
  return rules
}

/** Applies the rules, checks the review's change list names change, and saves. */
async function applyAndSave(page: Page, change: RegExp) {
  await page.getByTestId('wf-rules-apply').click()
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  await expect(page.getByTestId('wf-review')).toBeVisible()
  await expect(page.getByTestId('wf-changes')).toContainText(change)
  // A stricter rule asks once more before it is saved (Save…).
  const confirm = (await page.getByTestId('wf-save').textContent()) === 'Save…'
  await page.getByTestId('wf-save').click()
  if (confirm) await page.getByTestId('wf-confirm-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
}

test('an admin ticks a move’s review rule and sees another session chosen; unticking turns it off', async ({ leadPage: page, lead }, info) => {
  const phone = info.project.name.includes('phone')
  const out = process.env.BATON_SCREENS
  const shots = out && !phone ? join(out, 'desktop', 'slate-light') : ''
  if (shots) {
    await setLook(lead, 'light')
    mkdirSync(shots, { recursive: true })
  }
  const c = (await config(lead.web)).config
  const named = (k: string) => c.workflow.states.find((s: any) => s.name === k)?.label || k
  // The move the rule is for: in review to awaiting approval.
  const i = c.workflow.transitions.findIndex((e: any) => e.from?.length === 1 && e.from[0] === 'in-review' && e.to === 'awaiting-approval' && !e.guards?.review_by_other)
  expect(i).toBeGreaterThanOrEqual(0)
  const edge = c.workflow.transitions[i]
  const move = `${named(edge.from[0])} → ${named(edge.to)}`
  const esc = move.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

  let rules = await openRules(page, phone, move)
  const box = rules.getByRole('checkbox', { name: BOX })
  await expect(box).not.toBeChecked()
  await expect(rules.getByTestId('wf-review-by')).toHaveCount(0)
  if (shots) await rules.screenshot({ path: join(shots, '04-review-rule-before.png') })
  await box.check()
  const who = rules.getByRole('radiogroup', { name: 'Who may review' })
  await expect(who.getByRole('radio', { name: /^By another session/ })).toBeChecked()
  await expect(who.getByRole('radio', { name: /^By another person or agent/ })).not.toBeChecked()
  expect(await scrollsSideways(page)).toBe(false)
  if (shots) {
    await rules.screenshot({ path: join(shots, '04-review-rule-after.png') })
    await page.screenshot({ path: join(shots, '04-review-rule-page.png') })
  }
  await applyAndSave(page, new RegExp(`${esc}: review by other none → "?session"?`))
  expect((await config(lead.web)).config.workflow.transitions[i].guards?.review_by_other).toBe('session')

  rules = await openRules(page, phone, move)
  await expect(rules.getByRole('checkbox', { name: BOX })).toBeChecked()
  await expect(rules.getByRole('radio', { name: /^By another session/ })).toBeChecked()
  await rules.getByRole('checkbox', { name: BOX }).uncheck()
  await expect(rules.getByTestId('wf-review-by')).toHaveCount(0)
  await applyAndSave(page, new RegExp(`${esc}: review by other "?session"? → none`))
  expect((await config(lead.web)).config.workflow.transitions[i].guards?.review_by_other).toBeUndefined()
})
