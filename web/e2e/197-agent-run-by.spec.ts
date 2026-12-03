// The responsible human beside an agent (R367, BAT-140): the agent's tag
// reads "lead’s agent" in place of "Agent" beside its name in the ticket's
// head, on the claim line and in the peek; a person keeps no tag. The board
// card says it in its held chip's hover text and accessible name, and draws
// nothing more. Every e2e agent's connection names lead.
import { oneHeld } from './support/claims'
import { boardReady, card, expect, showColumn, test } from './support/fixtures'
import { assign } from './support/needs'
import { openTicket } from './support/ticket'

test('an agent on a ticket names its responsible human: the head, the claim line, the board card and the peek @webkit', async ({ leadPage: page, lead }) => {
  const { held } = await oneHeld(lead.web)
  await assign(lead.web, held, ['impl-1', 'lead'])

  await openTicket(page, held)
  const head = page.getByTestId('header-assignees')
  await expect(head.locator('[data-handle="impl-1"]')).toContainText('lead’s agent')
  await expect(head.locator('[data-handle="lead"]')).not.toContainText('agent')
  const line = page.getByTestId('hold-line')
  await expect(line.getByTestId('hold-agent-tag')).toHaveText('lead’s agent')
  await expect(line.getByTestId('hold-holder')).toHaveText('Held by impl-1 lead’s agent · box-b')

  await page.goto('/w/PA/board')
  await boardReady(page)
  await showColumn(page, 'in-progress')
  const chip = card(page, held).getByTestId('card-held')
  await expect(chip).toHaveAttribute('title', /^Held by impl-1 on box-b, lead’s agent; lease \d+ min left$/)
  await expect(chip).toHaveAccessibleName(/^Held by impl-1 on box-b, lead’s agent; lease \d+ min left$/)
  // Heard and hovered, not drawn: the chip's words name no one, impl-1 being an assignee.
  await expect(chip).toHaveText(/^held · \d+ min$/)

  await card(page, held).locator('[data-card-link]').click()
  const peek = page.getByTestId('ticket-peek')
  await expect(peek.getByTestId('header-assignees').locator('[data-handle="impl-1"]')).toContainText('lead’s agent')
  await expect(peek.getByTestId('header-assignees').locator('[data-handle="lead"]')).not.toContainText('agent')
})
