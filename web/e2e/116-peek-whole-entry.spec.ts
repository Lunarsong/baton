// The board quick view's whole entry (BAT-63): an entry cut at two lines
// gets More, which shows it whole in place, and Less, which cuts it again;
// an entry that fits has neither. The entry's time links to it on the
// ticket's page, which opens at that entry.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { LOOKS, append, lookName, newTicket, setLook } from './support/ticket'

const LONG =
  'The release checklist has three parts that each need a person. ' +
  'First, the migration runs on a copy of the data and its timings go in the hand-off. '.repeat(5) +
  'The last line names the rollback owner.'
const SHORT = 'Short note: it fits.'

const peek = (page: Page) => page.getByTestId('ticket-peek')
const entry = (page: Page, text: string) => peek(page).getByTestId('peek-latest').getByTestId('peek-entry').filter({ hasText: text })

test('a cut entry shows whole in place with More, and Less cuts it again', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Peek: a note longer than two lines')
  await append(lead.web, t, { type: 'note', body: LONG })
  await append(lead.web, t, { type: 'note', body: SHORT })
  await page.goto(`/w/PA/board?peek=${t}`)
  const long = entry(page, 'The release checklist')
  await expect(long).toBeVisible()
  // Two lines by default: the end is not there, and More offers it.
  await expect(long.getByTestId('peek-entry-text')).not.toContainText('The last line names the rollback owner.')
  const more = long.getByTestId('peek-entry-more')
  await expect(more).toHaveText('More')
  await expect(more).toHaveAttribute('aria-expanded', 'false')
  const cutHeight = (await long.getByTestId('peek-entry-text').boundingBox())!.height
  expect(cutHeight, 'two lines of 20 pixels').toBeLessThanOrEqual(41)
  await more.click()
  await expect(long.getByTestId('peek-entry-text')).toContainText('The last line names the rollback owner.')
  await expect(more).toHaveText('Less')
  await expect(more).toHaveAttribute('aria-expanded', 'true')
  expect((await long.getByTestId('peek-entry-text').boundingBox())!.height).toBeGreaterThan(cutHeight)
  await more.click()
  await expect(more).toHaveText('More')
  expect((await long.getByTestId('peek-entry-text').boundingBox())!.height).toBeLessThanOrEqual(41)
  // An entry that fits its two lines has neither.
  await expect(entry(page, SHORT)).toBeVisible()
  await expect(entry(page, SHORT).getByTestId('peek-entry-more')).toHaveCount(0)
})

test('an entry’s time links to that entry on the ticket’s page', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Peek: the time is a link')
  const id = await append(lead.web, t, { type: 'note', body: LONG })
  await append(lead.web, t, { type: 'note', body: SHORT })
  await page.goto(`/w/PA/board?peek=${t}`)
  const time = entry(page, 'The release checklist').getByTestId('peek-entry-time')
  await expect(time).toHaveAttribute('href', `/t/${t}#entry-${id}`)
  await time.click()
  await expect(page).toHaveURL(new RegExp(`/t/${t}#entry-${id}$`))
  await expect(page.locator(`[data-item="${id}"]`)).toBeFocused()
  await expect(page.locator(`[data-item="${id}"]`)).toBeInViewport()
})

// Where nothing hovers, as on a phone, the time wears the app's link style at rest.
test('on a phone the entry’s time reads as a link at rest @phone', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Peek: the time reads as a link')
  await append(lead.web, t, { type: 'note', body: SHORT })
  await page.goto(`/w/PA/board?peek=${t}`)
  const time = entry(page, SHORT).getByTestId('peek-entry-time')
  await expect(time).toBeVisible()
  const look = await time.evaluate((el) => {
    const plain = document.createElement('a')
    plain.href = '#'
    plain.textContent = 'a link'
    el.parentElement!.append(plain)
    const at = getComputedStyle(el)
    const link = getComputedStyle(plain)
    const out = { hoverNone: matchMedia('(hover: none)').matches, line: at.textDecorationLine, color: at.color, linkColor: link.color, offset: at.textUnderlineOffset, linkOffset: link.textUnderlineOffset }
    plain.remove()
    return out
  })
  expect(look.hoverNone).toBe(true)
  expect(look.line).toBe('underline')
  expect(look.color).toBe(look.linkColor)
  expect(look.offset).toBe(look.linkOffset)
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`peek whole entry screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const t = await newTicket(lead.web, 'Check the totals before the release')
    await append(lead.web, t, { type: 'note', body: LONG })
    await append(lead.web, t, { type: 'note', body: SHORT })
    await setLook(lead, look, { page, path: `/w/PA/board?peek=${t}` })
    const long = entry(page, 'The release checklist')
    await long.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('01-person-peek-cut-entry')
    const more = long.getByTestId('peek-entry-more')
    if (await more.count()) {
      await more.click()
      await long.evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await shot('02-person-peek-entry-whole')
    }
    // The time opens the ticket's page at that entry.
    await long.getByTestId('peek-entry-time').click()
    await expect(page.locator('[data-testid="entry"]:focus')).toBeInViewport()
    await shot('03-person-ticket-at-entry')
  })
}
