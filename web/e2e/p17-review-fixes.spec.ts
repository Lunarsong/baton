// Playwright test p17 (the polish batch, round 0's second stage; the
// read-only review of round 0, q-04, q-06, q-09, q-10 and q-11): a select's
// hint and error reach a screen reader; a role held only by agents that may
// not answer the kind is named in the raise form; two editors on one form
// have toolbars of different names; the kind the form changed for an agent
// says so, and comes back; and focus stays in the Send bar across its
// countdown.
import { agentOn } from './support/api'
import { raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'

test('the raise form: a described addressee, a role of agents that may not answer, and a kind that comes back @webkit', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'decide'])
  await page.goto('/w/PA/decide/new')
  const form = page.getByTestId('raise-form')
  const to = form.getByTestId('raise-addressee')
  const kind = form.getByTestId('raise-kind')

  // q-04: the addressee's hint, and once refused its error, describe it.
  await expect(to.getByTestId('picker-open')).toHaveAccessibleDescription('Who answers it: a person, an agent, a role or any human.')
  await form.getByTestId('raise-question').fill('Which receipts template?')
  await form.getByTestId('raise-label-0').fill('The shop template')
  await form.getByTestId('raise-label-1').fill('A new template')
  await form.getByTestId('raise-submit').click()
  await expect(to.getByTestId('picker-open')).toHaveAccessibleDescription(/Choose who answers\.$/)
  await expect(to.getByTestId('picker-open')).toHaveAttribute('aria-invalid', 'true')

  // q-06: role coordinator is held only by coord-1, an agent, and scope is
  // humans only: nobody could answer it as addressed, and the form says so.
  await pickIn(to, 'role:owner')
  await kind.selectOption('scope')
  await pickIn(to, 'role:coordinator')
  await expect(form.getByTestId('raise-role-agents')).toHaveText('Only agents hold role coordinator, and none of them may answer scope, which is humans only: address a person, or another role.')
  await kind.selectOption('process')
  await expect(form.getByTestId('raise-role-agents')).toHaveCount(0)

  // q-11: scope, chosen, then an agent: the kind follows and says so; back
  // to a person, the chosen kind returns.
  await pickIn(to, 'role:owner')
  await kind.selectOption('scope')
  await pickIn(to, 'coord-1')
  await expect(kind).not.toHaveValue('scope')
  const changed = await kind.inputValue()
  await expect(form.getByTestId('raise-kind-changed')).toHaveText(`Kind changed to ${changed}: coord-1 may not answer scope.`)
  await pickIn(to, 'role:owner')
  await expect(kind).toHaveValue('scope')
  await expect(form.getByTestId('raise-kind-changed')).toHaveCount(0)
})

test('two editors on one form have toolbars named for their fields (q-09)', async ({ leadPage: page }) => {
  await page.goto('/w/PA/new')
  const form = page.getByTestId('new-ticket')
  await expect(form.getByRole('toolbar', { name: 'Formatting: Goal (optional)', exact: true })).toHaveCount(1)
  await expect(form.getByRole('toolbar', { name: 'Formatting: Description (optional)', exact: true })).toHaveCount(1)
})

test('focus moves from Send to Undo when the countdown starts, and back to Send after Undo (q-10) @desktop', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 5_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { question: 'Round each line, or only the total?' })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  await card.getByTestId('option').first().click()
  // The Send bar docked under the card (decision.html).
  const bar = page.getByTestId('send-bar')
  await bar.getByTestId('send').focus()
  await page.keyboard.press('Enter')
  await expect(bar.getByTestId('undo')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(bar.getByTestId('send')).toBeFocused()
})
