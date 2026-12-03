// Every select leaves room for its arrow (slice 1 follow-up, from the
// owner's report that a select's text ran into its arrow): the browser's
// arrow is replaced by one drawn in the theme's muted text colour, inside
// the right padding kept for it, and a form's select is as tall as its text
// inputs, in both themes, at desktop and phone widths and in WebKit. Style
// only, so no guard: without the change these checks fail.
import type { Locator } from '@playwright/test'
import { expect, test } from './support/fixtures'
import { setLook } from './support/ticket'

/** The arrow is 12 pixels wide, 8 in from the right edge. */
const arrowRoom = 8 + 12 + 4

async function checkSelect(sel: Locator, what: string) {
  await expect(sel).toBeVisible()
  const m = await sel.evaluate((el) => {
    const cs = getComputedStyle(el)
    const muted = getComputedStyle(document.documentElement).getPropertyValue('--text-muted').trim().toLowerCase()
    return { appearance: cs.appearance, paddingRight: parseFloat(cs.paddingRight), image: cs.backgroundImage.toLowerCase(), muted, repeat: cs.backgroundRepeat }
  })
  expect(m.appearance, `${what}: the browser's own arrow is replaced`).toBe('none')
  expect(m.image, `${what}: the arrow is drawn in the theme's muted text colour`).toContain(`%23${m.muted.replace('#', '')}`)
  expect(m.repeat, `${what}: one arrow`).toBe('no-repeat')
  expect(m.paddingRight, `${what}: room for the arrow`).toBeGreaterThanOrEqual(arrowRoom)
}

for (const theme of ['dark', 'light'] as const) {
  test(`every select leaves room for its arrow, ${theme} theme @webkit`, async ({ leadPage: page, lead }) => {
    await setLook(lead, theme, { page, path: '/w/PA/board' })
    await expect(page.getByTestId('board')).toBeVisible()
    // Named by the words it shows (round 3, R3-43).
    await checkSelect(page.getByRole('combobox', { name: 'Lanes', exact: true }), 'the lanes select')

    await page.goto('/w/PA/new')
    const title = page.getByLabel('Title')
    await expect(title).toBeVisible()
    const inputHeight = (await title.boundingBox())!.height
    for (const name of ['Type', 'Priority']) {
      const sel = page.getByRole('combobox', { name })
      await checkSelect(sel, `the new ticket's ${name}`)
      expect((await sel.boundingBox())!.height, `the new ticket's ${name} is as tall as its title`).toBeCloseTo(inputHeight, 0)
    }

    await page.goto('/team?ws=PA')
    await page.getByRole('button', { name: 'Invite a person' }).click()
    const add = page.getByRole('dialog', { name: 'Invite a person to PA' })
    await checkSelect(add.getByRole('combobox', { name: 'Access' }), "the invitation's Access")
    await add.getByRole('button', { name: 'Cancel' }).click()
    // Team's Sort, in its toolbar.
    await checkSelect(page.getByRole('combobox', { name: 'Sort' }), "Team's Sort")

    // Slice 2a's selects: the stream's filters, the summary editor's tag,
    // the composer's type, ask, severity and confidence, and the menu's resolution.
    await page.goto('/t/PA-1')
    await expect(page.getByTestId('summary')).toBeVisible()
    await page.getByTestId('edit-summary').click()
    const editor = page.getByTestId('summary-editor')
    const statusSel = editor.getByRole('combobox', { name: 'Status confidence' })
    await checkSelect(statusSel, "the summary editor's Status confidence")
    await editor.getByRole('button', { name: 'Cancel' }).click()
    // The composer at the activity's end (the owner's report F3).
    const composer = page.getByTestId('composer-inline')
    await checkSelect(composer.getByRole('combobox', { name: 'Type' }), "the composer's Type")
    // A note's confidence waits behind a disclosure (round 2, R2-31); a status shows it.
    await composer.getByRole('combobox', { name: 'Type' }).selectOption('status')
    await checkSelect(composer.getByRole('combobox', { name: 'Confidence' }), "the composer's Confidence")
    const text = composer.getByLabel('New entry')
    await composer.getByRole('combobox', { name: 'Type' }).selectOption('question')
    // Addressed to is the grouped picker (BAT-226), no select.
    await expect(composer.getByTestId('composer-addressee').getByTestId('picker-open')).toBeVisible()
    await composer.getByRole('combobox', { name: 'Type' }).selectOption('finding')
    const severity = composer.getByRole('combobox', { name: 'Severity' })
    await checkSelect(severity, "the composer's Severity")
    // A select beside a text input is as tall as it.
    expect((await severity.boundingBox())!.height, "the composer's Severity is as tall as Where").toBeCloseTo((await composer.getByLabel('Where').boundingBox())!.height, 0)
    await expect(text).toBeVisible()
    await composer.getByLabel('Severity').selectOption('minor')
    await text.fill('A finding to resolve.')
    await composer.getByTestId('composer-add').click()
    await expect(text).toHaveValue('')
    // The stream's filters, once it holds an entry (round 1, R1-16: an
    // empty stream shows only its empty state).
    await page.getByTestId('filters-open').click()
    const filters = page.getByTestId('filters')
    for (const name of ['State', 'Author', 'Confidence']) await checkSelect(filters.getByRole('combobox', { name }), `the stream's ${name} filter`)
    if (await page.getByRole('dialog', { name: 'Filter entries' }).isVisible()) await page.keyboard.press('Escape')
    await page.getByTestId('entry-menu').first().click()
    const menu = page.getByRole('dialog')
    await menu.getByRole('button', { name: /^Resolve/ }).click()
    await checkSelect(menu.getByRole('combobox', { name: 'Resolved by' }), "the menu's Resolved by")
  })
}
