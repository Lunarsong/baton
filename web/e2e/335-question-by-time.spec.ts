// A question that names no one comes to a person by time, as the agent that
// had it is gone, with no event (BAT-313): an open Dashboard looks when the
// bar's counts say to, and shows it as it shows news. It takes at least five
// minutes on the server's clock, so the page's first reads are served as
// they are while an agent has the question; the server's side is
// TestUnnamedQuestionLook.
import type { Page } from '@playwright/test'
import { agentOn } from './support/api'
import { expect, test } from './support/fixtures'
import { rewrite } from './support/rewrite'
import { append, newTicket, scrollsSideways } from './support/ticket'

const answer = (page: Page) => page.locator('[data-testid="needs-section"][data-section="answer"]')

test('a question that comes by time shows on an open Dashboard, with no event and no reload', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Refunds in the October export')
  await append(impl.session, t, { type: 'question', body: 'Which rounding does the export use?' })

  // The question is with an agent for the next 4 seconds: the bar's counts say when to look, the page's read shows it nowhere.
  let until = 0
  const away = () => !until || Date.now() < until
  await page.route('**/v1/needs**', (route) =>
    rewrite(route, (real) => {
      if (!away()) return
      real.counts.answer--
      real.counts.total--
      for (const sec of real.sections ?? []) if (sec.section === 'answer') Object.assign(sec, { count: 0, rows: [] })
      if (route.request().url().includes('fields=counts')) {
        until ||= Date.now() + 4_000
        real.look_again_s = 4
      }
    }),
  )
  await page.goto('/')
  await expect.poll(() => until).toBeGreaterThan(0)
  await expect(page.locator('[data-testid="needs-section"]').first()).toBeVisible()
  expect(await answer(page).getByText('Which rounding does the export use?').count()).toBe(0)

  const bar = page.getByTestId('needs-new')
  const row = answer(page).getByText('Which rounding does the export use?')
  await expect(row.or(bar).first()).toBeVisible({ timeout: 10_000 })
  if (await bar.isVisible()) await bar.click()
  await expect(row).toBeVisible()
  expect(await scrollsSideways(page)).toBe(false)
})
