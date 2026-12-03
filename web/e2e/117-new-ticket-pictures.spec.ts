// Pictures pasted while creating a ticket (BAT-64): New ticket's description
// keeps a pasted picture in the browser, its chip and its reference shown at
// once and its picture in Preview from the browser's own copy; Create makes
// the ticket, sends the picture to it and points the description at it. A
// refused picture is named, and the ticket is still created.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { demoFile, pasteFile, ready } from './support/pictures'
import { LOOKS, lookName, setLook } from './support/ticket'

const HELD = /!\[Screenshot \d\d:\d\d\]\(attachment:(at_0000000000[0-9A-HJKMNP-TV-Z]{16})\)/
const STORED = /!\[Screenshot \d\d:\d\d\]\(attachment:(at_[0-9A-HJKMNP-TV-Z]{26})\)/
const TYPED = 'The receipt after the fix: '

/** Fills New ticket's title and description, and pastes a picture into the description. */
async function fillWithPicture(page: Page, title: string, picture: string) {
  await page.getByLabel('Title').fill(title)
  const notes = page.getByTestId('new-notes')
  await notes.click()
  await notes.pressSequentially(TYPED)
  await pasteFile(page, '[data-testid="new-notes"]', await demoFile(picture))
  return notes
}

const keyOf = (page: Page) => /\/t\/(PA-\d+)$/.exec(page.url())![1]

test('a picture pasted into a new ticket shows at once, and Create sends it and points the description at it', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/new')
  const notes = await fillWithPicture(page, 'Pictures before the ticket exists', 'receipt-after.png')
  const chip = page.getByTestId('upload-chip')
  await expect(chip).toHaveAttribute('data-state', 'held')
  await expect(chip).toContainText('Kept in this browser until you create the ticket')
  await expect(notes).toHaveValue(new RegExp(`^${TYPED}${HELD.source}$`))
  const held = HELD.exec(await notes.inputValue())![1]
  // Preview draws it from the browser's own copy.
  await page.locator('[data-markdown-editor]').filter({ has: notes }).getByRole('tab', { name: 'Preview' }).click()
  await expect(page.locator(`[data-picture="${held}"] img`)).toHaveAttribute('src', /^blob:/)

  await page.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = keyOf(page)
  const sum = want(await lead.web.call('GET', `/v1/tickets/${key}/summary`), 200, 'summary.get').summary
  expect(sum.notes).toMatch(new RegExp(`^${TYPED}${STORED.source}$`))
  const id = STORED.exec(sum.notes)![1]
  expect(id).not.toBe(held)
  expect(id.startsWith('at_0000000000')).toBe(false)
  await ready(lead.web, key, id)
  await page.reload()
  await expect(page.getByTestId('summary-notes').locator(`[data-picture="${id}"] img`)).toHaveAttribute('src', new RegExp(`/v1/tickets/${key}/attachments/${id}/thumbnail`))
})

test('a refused picture is named, and the ticket is still created without it', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/new')
  await fillWithPicture(page, 'A refused picture before the ticket exists', 'chunk.png')
  await expect(page.getByTestId('upload-chip')).toHaveAttribute('data-state', 'held')
  await page.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = keyOf(page)
  await expect(page.getByRole('alert').filter({ hasText: `${key} created.` }).first()).toContainText(/Screenshot \d\d:\d\d\.png: Not attached: .*redaction lint/)
  const sum = want(await lead.web.call('GET', `/v1/tickets/${key}/summary`), 200, 'summary.get').summary
  expect(sum.notes).toBe(TYPED)
})

test('a held picture whose reference was deleted by hand is not stored on the ticket made', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/new')
  const notes = await fillWithPicture(page, 'A picture taken back out by hand', 'receipt-after.png')
  await expect(notes).toHaveValue(new RegExp(`^${TYPED}${HELD.source}$`))
  await notes.fill(`${TYPED}none after all.`)
  await expect(page.getByTestId('upload-chip')).toHaveAttribute('data-state', 'held')
  await page.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = keyOf(page)
  const sum = want(await lead.web.call('GET', `/v1/tickets/${key}/summary`), 200, 'summary.get').summary
  expect(sum.notes).toBe(`${TYPED}none after all.`)
  const list = want(await lead.web.call('GET', `/v1/tickets/${key}/attachments?state=all`), 200, 'attachment.list')
  expect(list.attachments).toEqual([])
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`new ticket pictures screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    await setLook(lead, look, { page, path: '/w/PA/new' })
    const notes = await fillWithPicture(page, 'Check the totals before the release', 'receipt-after.png')
    const editor = page.locator('[data-markdown-editor]').filter({ has: notes })
    await expect(page.getByTestId('upload-chip')).toHaveAttribute('data-state', 'held')
    await editor.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('01-person-new-ticket-held')
    await editor.getByRole('tab', { name: 'Preview' }).click()
    // Preview takes the text box's place.
    const preview = page.getByTestId('new-notes-preview')
    await expect(preview.locator('[data-picture] img')).toHaveAttribute('src', /^blob:/)
    await preview.evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('02-person-new-ticket-preview')
    await page.getByRole('button', { name: 'Create ticket' }).click()
    await expect(page).toHaveURL(/\/t\/PA-\d+$/)
    const key = keyOf(page)
    const sum = want(await lead.web.call('GET', `/v1/tickets/${key}/summary`), 200, 'summary.get').summary
    await ready(lead.web, key, STORED.exec(sum.notes)![1])
    await page.reload()
    await expect(page.getByTestId('summary-notes').locator('[data-picture] img')).toBeVisible()
    await shot('03-person-ticket-with-picture')
    // A refused picture: the ticket is made, and the toast names it.
    await page.goto('/w/PA/new')
    await fillWithPicture(page, 'A refused picture before the ticket exists', 'chunk.png')
    await page.getByRole('button', { name: 'Create ticket' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'Not attached' }).first()).toBeVisible()
    await shot('04-person-refused-picture-named')
  })
}
