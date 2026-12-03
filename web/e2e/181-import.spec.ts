// Playwright spec 181-import (docs.html's Import dialog, R359): a person
// chooses a markdown file and its pictures from Docs' Import…; the dialog
// names the file, the sections found from its headings and the pictures it
// will upload, with an optional Path in the repository prefilled with the
// file's name, and a line saying how to bring its history as versions. The
// file comes in as version 1, its pictures as the document's attachments,
// and version 1 names the path given. More than 100 pictures are refused
// in the dialog, before anything is sent (R340, R352).
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { expect, test } from './support/fixtures'

// A 1×1 PNG.
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64')

const TEXT = `# Guest checkout

Pay with an email address alone, and find the order again later.

## What a guest sees

![The payment step](images/guest-pay.png)

## Finding an order later

The receipt carries a signed link. ![The link](images/order-link.png)
`

async function choose(page: Page, files: { name: string; mimeType: string; buffer: Buffer }[]) {
  const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.getByTestId('docs-import').click()])
  expect(chooser.isMultiple()).toBe(true)
  await chooser.setFiles(files)
}

test('Import… brings a markdown file in as version 1 with its pictures, the path given, and a line for its history (R359) @webkit', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/docs')
  await expect(page.getByTestId('docs-import')).toHaveText('Import…')
  await choose(page, [
    { name: 'guest-checkout.md', mimeType: 'text/markdown', buffer: Buffer.from(TEXT) },
    { name: 'guest-pay.png', mimeType: 'image/png', buffer: PNG },
  ])
  const dialog = page.getByRole('dialog', { name: 'Import guest-checkout.md' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByTestId('import-from')).toHaveText('From guest-checkout.md · 3 sections · 1 picture')
  await expect(dialog.getByTestId('import-sections').locator('li')).toHaveText(['1Guest checkout', '2What a guest sees · 1 picture', '3Finding an order later · 1 picture'])
  await expect(dialog.getByTestId('import-missing')).toHaveText('Not chosen, so it keeps its link: images/order-link.png')
  const path = dialog.getByLabel('Path in the repository')
  await expect(path).toHaveValue('guest-checkout.md')
  await expect(dialog.getByTestId('import-history')).toContainText('baton doc import --history')
  await expect(dialog.getByTestId('import-history')).toContainText('or ask the document’s agent to')
  // The command never breaks inside itself, at 390 too.
  expect(await dialog.getByTestId('import-history').locator('code').evaluate((e) => e.getClientRects().length), 'the command on one line').toBe(1)
  expect((await new AxeBuilder({ page }).include('dialog').analyze()).violations).toEqual([])
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(false)

  await path.fill('docs/design/guest-checkout.md')
  await dialog.getByRole('button', { name: 'Import as version 1' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/PA-\d+$/)
  const doc = page.url().split('/').pop()!
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc}`), 200, 'doc.read')
  expect(read.title).toBe('Guest checkout')
  expect(read.version).toBe(1)
  // The chosen picture is the document's attachment; the one not chosen keeps its link.
  const out = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc}/export`), 200, 'doc.export') as { text: string; pictures?: { name: string }[] }
  expect(out.text).toContain('The receipt carries a signed link.')
  expect(out.text).not.toContain('](images/guest-pay.png)')
  expect(out.text).toContain('](images/order-link.png)')
  expect(out.pictures?.length).toBe(1)
  const history = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc}/versions`), 200, 'doc.history')
  expect(JSON.stringify(history)).toContain('Imported from a repository: docs/design/guest-checkout.md')
})

test('the dialog refuses a file with words before its first heading, and a path that leaves the repository, before sending (R362)', async ({ leadPage: page }) => {
  const sent: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('/docs/import')) sent.push(r.url())
  })
  await page.goto('/w/PA/docs')
  await choose(page, [{ name: 'notes.md', mimeType: 'text/markdown', buffer: Buffer.from('Some notes first.\n\n# Notes\n\nText.\n') }])
  const notes = page.getByRole('dialog', { name: 'Import notes.md' })
  await expect(notes.getByTestId('import-refusal')).toHaveText('The file starts without a heading: every part of a document is under a heading. Put one (# Title) at its top, and choose it again.')
  await expect(notes.getByRole('button', { name: 'Import as version 1' })).toBeDisabled()
  await notes.getByRole('button', { name: 'Cancel' }).click()

  await choose(page, [{ name: 'guest.md', mimeType: 'text/markdown', buffer: Buffer.from('# Guest\n\nText.\n') }])
  const dialog = page.getByRole('dialog', { name: 'Import guest.md' })
  const path = dialog.getByLabel('Path in the repository')
  const go = dialog.getByRole('button', { name: 'Import as version 1' })
  await expect(go).toBeEnabled()
  await path.fill('../outside/guest.md')
  await expect(dialog).toContainText('Give a path inside the repository, without “..”.')
  await expect(path).toHaveAttribute('aria-invalid', 'true')
  await expect(go).toBeDisabled()
  await path.fill('/docs/guest.md')
  await expect(dialog).toContainText('Give the path from the repository’s top, without a leading /.')
  await expect(go).toBeDisabled()
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await path.fill('docs/guest.md')
  await expect(go).toBeEnabled()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  expect(sent).toEqual([])
})

test('the dialog refuses more than 100 pictures before sending, and says when no markdown file was chosen (R340, R352)', async ({ leadPage: page }) => {
  const sent: string[] = []
  page.on('request', (r) => {
    if (r.url().includes('/docs/import')) sent.push(r.url())
  })
  await page.goto('/w/PA/docs')
  await choose(page, [{ name: 'guest-pay.png', mimeType: 'image/png', buffer: PNG }])
  const none = page.getByRole('dialog', { name: 'Import a document' })
  await expect(none.getByTestId('import-refusal')).toHaveText('Choose a markdown file (.md), with the pictures it cites.')
  await expect(none.getByRole('button', { name: 'Import as version 1' })).toBeDisabled()
  // Choose again… starts afresh: the path is the new file's name.
  const [again] = await Promise.all([page.waitForEvent('filechooser'), none.getByRole('button', { name: 'Choose again…' }).click()])
  await again.setFiles([{ name: 'second.md', mimeType: 'text/markdown', buffer: Buffer.from('# Second\n\nText.\n') }])
  const second = page.getByRole('dialog', { name: 'Import second.md' })
  await expect(second.getByLabel('Path in the repository')).toHaveValue('second.md')
  await expect(second.getByLabel('Path in the repository')).toBeFocused()
  await second.getByRole('button', { name: 'Cancel' }).click()

  const n = 101
  // Ten steps of ten pictures and one more: a document's 64 sections hold them.
  const text = `# Many pictures\n\n${Array.from({ length: n }, (_, i) => `${i % 10 ? '' : `## Step ${i / 10 + 1}\n\n`}![step](images/s${i}.png)\n`).join('\n')}`
  await choose(page, [{ name: 'many.md', mimeType: 'text/markdown', buffer: Buffer.from(text) }, ...Array.from({ length: n }, (_, i) => ({ name: `s${i}.png`, mimeType: 'image/png', buffer: PNG }))])
  const dialog = page.getByRole('dialog', { name: 'Import many.md' })
  await expect(dialog.getByTestId('import-refusal')).toHaveText('The file cites 101 pictures you chose, and an import sends 100 at most. Import it with 100 pictures at most, and attach the rest to the document after.')
  const go = dialog.getByRole('button', { name: 'Import as version 1' })
  await expect(go).toBeDisabled()
  await go.click({ force: true })
  await page.waitForTimeout(300)
  expect(sent).toEqual([])
})
