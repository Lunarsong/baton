// Team's Add agent (R214) in the browser: today's enrolment of an agent is
// its last row, A new agent…, which opens Enrol an agent.
import type { Locator, Page } from '@playwright/test'
import { expect } from './fixtures'

/** Add agent, then A new agent…: the Enrol an agent dialog. */
export async function openEnrol(page: Page): Promise<Locator> {
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  await page.getByTestId('add-agent').locator('[data-testid="agent-picker-row"][data-new]').click()
  const enrol = page.getByRole('dialog', { name: 'Enrol an agent' })
  await expect(enrol).toBeVisible()
  return enrol
}
