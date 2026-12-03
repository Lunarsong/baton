// Playwright test 234 (readability plan, section 4's Decide rows; R466,
// R469, R472; d16b A): each row on Decide shows the question with its
// urgency at the right; one line of what it is about, in words, the
// ticket's title then "in the <name> project" or "in the <name> effort";
// who asked and when, with its pictures; and at the bottom right, small and
// muted, the deadline and the tickets that wait on it. No kind, no
// workspace, no options; a row with no ticket has no about line, and a
// search's closed decision names what it was about with no delay. On a
// phone the tab's first decision is open as its card and the urgency leads
// the asked line. j and Tab move row to row. Graphite dark, then light; axe
// on the rows.
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { answer, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { readabilityWorld } from './support/readability'
import { key, scrollsSideways, setLook } from './support/ticket'

test.use({ demo: false })

const axe = async (page: Page) => expect((await new AxeBuilder({ page }).include('[data-testid="decide-rows"]').analyze()).violations).toEqual([])
const box = async (l: Locator) => (await l.boundingBox())!
const px = (l: Locator, prop: string) => l.evaluate((e, p) => getComputedStyle(e).getPropertyValue(p), prop)

test('Decide’s rows say what each decision is about, who asked, and what waits on it, with no kind or workspace; dark, then light @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const phone = test.info().project.name === 'phone'
  const w = await readabilityWorld(lead.web, { effort: true })
  // A ticket in the effort, which a decision is about without blocking it;
  // a decision about the project itself; and one about no ticket.
  const impl = await agentOn(lead.web, 'PA', 'impl-3', 'box-c', 'implementer', ['read', 'write'])
  const split = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Refund the rest to the bank card', priority: 'normal', parent: w.effort, idempotency_key: key('split') }), 201, 'ticket in the effort').ticket.key as string
  const inEffort = await raise(impl.session, { question: 'Should a partial refund fill the gift card first?', addressee: 'lead', urgency: 'low', about: [split] })
  const ofArc = await raise(impl.session, { question: 'Should gift cards wait for the new checkout?', addressee: 'lead', urgency: 'low', about: [w.arc] })
  const none = await raise(impl.session, { question: 'Which receipt font?', addressee: 'lead', urgency: 'low' })

  await setLook(lead, { theme: 'dark', palette: 'graphite' }, { page, path: '/decide' })
  const row = (k: string) => page.locator(`[data-testid="decide-row"][data-key="${k}"]`)
  await expect(row(w.D2)).toBeVisible()

  // PA-D1 is the phone's open card; on a desktop its row says it all.
  if (phone) {
    await expect(page.getByTestId('queue-card')).toHaveAttribute('data-key', w.D)
    await expect(row(w.D)).toHaveCount(0)
  } else {
    await expect(row(w.D).getByTestId('row-question')).toHaveText('Should a discount code come off before or after the gift card?')
    await expect(row(w.D).getByTestId('row-about')).toHaveText(`Apply the discount code before the gift card · in the Gift cards project`)
    await expect(row(w.D).getByTestId('row-asked')).toContainText('impl-1 asked you · just now')
    await expect(row(w.D).getByTestId('row-delay')).toHaveText(new RegExp(`^(escalates|default applies) .+ · ${w.t6} waits on it$`))
  }
  // The about line in words: the ticket's title, then its project or effort, muted.
  await expect(row(w.D2).getByTestId('row-about')).toHaveText('Second payment for the rest · in the Gift cards project')
  await expect(row(w.D2).getByTestId('row-about-where')).toHaveText(' · in the Gift cards project')
  await expect(row(inEffort.key).getByTestId('row-about')).toHaveText('Refund the rest to the bank card · in the Gift card refunds effort')
  await expect(row(ofArc.key).getByTestId('row-about')).toHaveText('Gift cards · a project')
  await expect(row(none.key).getByTestId('row-about')).toHaveCount(0)
  // Who asked, in bold, and when, with the pictures as a count.
  await expect(row(w.D4).getByTestId('row-asked')).toContainText('impl-2 asked you · just now · 4 pictures')
  await expect(row(w.D4).getByTestId('row-asked').locator('b')).toHaveText('impl-2')
  // At the bottom right, the tickets that wait on it, the key in bold; nothing when nothing waits or comes due.
  await expect(row(w.D4).getByTestId('row-delay')).toHaveText(`${w.t4} waits on it`)
  await expect(row(w.D4).getByTestId('row-delay').locator('b')).toHaveText(w.t4)
  await expect(row(none.key).getByTestId('row-delay')).toHaveCount(0)
  // No kind, no workspace, no options.
  for (const k of [w.D2, w.D4, inEffort.key]) {
    const text = (await row(k).innerText()).replace(/\s+/g, ' ')
    expect(text).not.toMatch(/\b(scope|technical)\b/)
    expect(text).not.toMatch(/(^| · )PA( · |$)/)
    expect(text).not.toContain('asked by')
    expect(text).not.toContain('In the payment step')
  }

  // The sizes and places d16b A draws: the question at 16.5, the about line
  // at 14.5 under it, the asked line, and the waits at 12.5 at the row's right.
  const r4 = row(w.D4)
  expect(await px(r4.getByTestId('row-question'), 'font-size')).toBe('16.5px')
  expect(await px(r4.getByTestId('row-about'), 'font-size')).toBe('14.5px')
  expect(await px(r4.getByTestId('row-delay'), 'font-size')).toBe('12.5px')
  const [q, about, asked, delay, link] = await Promise.all([box(r4.getByTestId('row-question')), box(r4.getByTestId('row-about')), box(r4.getByTestId('row-asked')), box(r4.getByTestId('row-delay')), box(r4.getByRole('link'))])
  expect(about.y).toBeGreaterThanOrEqual(q.y + q.height - 1)
  expect(asked.y).toBeGreaterThanOrEqual(about.y + about.height - 1)
  expect(delay.y).toBeGreaterThanOrEqual(about.y + about.height - 1)
  expect(Math.abs(link.x + link.width - 17 - (delay.x + delay.width))).toBeLessThan(2)
  // On a phone the urgency leads the asked line; on a desktop it ends the question's line.
  const lead1 = r4.getByTestId('row-asked').locator('[data-level]')
  if (phone) {
    await expect(lead1).toBeVisible()
    expect((await box(lead1)).x).toBeLessThan(asked.x + 4)
    expect(await scrollsSideways(page)).toBe(false)
    const card = page.getByTestId('queue-card')
    expect((await box(card)).width).toBeLessThanOrEqual(390)
  } else {
    await expect(lead1).toBeHidden()
    expect(Math.abs(asked.y + asked.height - (delay.y + delay.height))).toBeLessThan(4)
  }
  await axe(page)

  // j moves from row to row, and Tab goes from a row to the next: a row
  // holds no stop of its own.
  if (!phone) {
    const links = page.getByTestId('decide-rows').getByTestId('decide-row').getByRole('link')
    await page.keyboard.press('j')
    await expect(links.nth(0)).toBeFocused()
    await page.keyboard.press('j')
    await expect(links.nth(1)).toBeFocused()
    // Safari moves to a link with Option-Tab.
    await page.keyboard.press(test.info().project.name === 'webkit' ? 'Alt+Tab' : 'Tab')
    await expect(links.nth(2)).toBeFocused()
  }

  await setLook(lead, { theme: 'light', palette: 'graphite' }, { page })
  await expect(row(w.D2).getByTestId('row-about')).toBeVisible()
  await axe(page)

  // A search's closed decision names what it was about, and nothing waits on it.
  want(await answer(lead.web, inEffort.key, { kind: 'option', option: 'A' }), 201, 'decision.answer')
  await page.getByTestId('decide-search').fill('partial refund')
  await page.getByTestId('decide-search').press('Enter')
  await expect(row(inEffort.key).getByTestId('row-about')).toHaveText('Refund the rest to the bank card · in the Gift card refunds effort')
  await expect(row(inEffort.key).getByTestId('row-delay')).toHaveCount(0)
  await expect(row(inEffort.key).getByTestId('row-asked')).toContainText('impl-3 asked you')
})
