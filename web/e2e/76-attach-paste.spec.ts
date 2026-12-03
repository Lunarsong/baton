// Playwright test 76 (slice 4 plan, sections 6 and 7; R38; rulings 32 and
// 34): a screenshot pasted into the shared editor uploads under its chip,
// and only once the server has stored it does its reference go in at the
// caret; the posted note stores the typed bytes and the reference, and shows
// the picture inline from Baton's own origin; an image from another server
// stays a link; a refusal says the rule and the fix and adds nothing; a
// discarded draft's picture is withdrawn; the description shows a picture as
// a one-line chip. A paste before the ticket exists is spec 117's. Every page is
// watched for a request to another origin (support/fixtures).
import { want } from './support/api'
import { expect, test } from './support/fixtures'
import { attach, demoFile, pasteFile, ready } from './support/pictures'
import { append, editSummary, newTicket, openTicket } from './support/ticket'

const REF = /!\[Screenshot \d\d:\d\d\]\(attachment:(at_[0-9A-HJKMNP-TV-Z]{26})\)/

test('a pasted screenshot goes in once stored, posts as typed, and shows inline from Baton', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Paste a screenshot', { goal: 'Pictures in notes.' })
  await openTicket(page, ticket)
  const box = page.getByTestId('composer-inline')
  const area = box.getByTestId('composer-body')
  await area.click()
  const typed = 'On a phone the masked code sits on its own line:\n'
  await area.pressSequentially(typed)
  await pasteFile(page, '[data-testid="composer-inline"] textarea', await demoFile('receipt-after.png'))
  await expect(box.getByTestId('upload-chip')).toHaveCount(0, { timeout: 15_000 })
  await expect(area).toHaveValue(new RegExp(`^${typed.replace(/\n/g, '\\n')}${REF.source}$`))
  const text = await area.inputValue()
  const id = REF.exec(text)![1]
  await box.getByTestId('composer-add').click()
  await expect(area).toHaveValue('')

  // Stored byte for byte: what was typed, then the reference.
  const list = want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries`, undefined, { limit: 5 }), 200, 'entry.list')
  const note = want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries/${list.entries[0].id}`), 200, 'entry.get').entry
  expect(note.body).toBe(text)
  expect((note.refs ?? []).map((r: { id: string }) => r.id)).toEqual([id])

  // Inline, from Baton's own thumbnail path, opening the viewer.
  await ready(lead.web, ticket, id)
  await page.reload()
  const img = page.locator(`[data-testid="entry"] button[data-picture="${id}"] img`)
  // At its content's address (v, R212 item 5), so the browser keeps it.
  await expect(img).toHaveAttribute('src', new RegExp(`^/v1/tickets/${ticket}/attachments/${id}/thumbnail\\?v=[0-9a-f]{12}$`))
  await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0)).toBe(true)
  // It opens in place (R473); its Full screen opens the viewer.
  await page.locator(`[data-testid="entry"] button[data-picture="${id}"]`).click()
  const inPlace = page.locator('[data-testid="entry"] [data-testid="picture-in-place"]')
  await expect(inPlace.locator('img')).toHaveAttribute('src', new RegExp(`^/v1/tickets/${ticket}/attachments/${id}/content\\?v=[0-9a-f]{12}$`))
  await inPlace.getByTestId('picture-full-screen').click()
  const viewer = page.getByTestId('image-viewer')
  await expect(viewer).toBeVisible()
  await expect(viewer.getByTestId('viewer-image')).toHaveAttribute('src', new RegExp(`^/v1/tickets/${ticket}/attachments/${id}/content\\?v=[0-9a-f]{12}$`))
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
  // Back on the picture, open in place where the thumbnail was.
  await expect(inPlace.getByTestId('picture-full-screen')).toBeFocused()
})

test('an image from another server stays a link, and an unlisted reference shows as typed', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Outside pictures', { goal: 'Links only.' })
  await append(lead.web, ticket, { type: 'note', body: 'The partner’s email: ![partner’s order email](https://cdn.example.org/mail.png)' })
  await append(lead.web, ticket, { type: 'note', body: 'Quoted: `![x](attachment:at_01JBAAAAAAAAAAAAAAAAAAAAAA)` in code.' })
  await openTicket(page, ticket)
  await expect(page.getByRole('link', { name: /image: partner’s order email \(cdn\.example\.org\)/ })).toBeVisible()
  await expect(page.locator('[data-testid="entry"] img')).toHaveCount(0)
  await expect(page.getByText('![x](attachment:at_01JBAAAAAAAAAAAAAAAAAAAAAA)')).toBeVisible()
})

test('a refused paste says the rule and the fix, and leaves the text as typed', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'A refused paste', { goal: 'Nothing stored.' })
  await openTicket(page, ticket)
  const box = page.getByTestId('composer-inline')
  const area = box.getByTestId('composer-body')
  await area.click()
  await area.fill('Typed before the paste.')
  await pasteFile(page, '[data-testid="composer-inline"] textarea', await demoFile('chunk.png'))
  const chip = box.getByTestId('upload-chip')
  await expect(chip).toHaveAttribute('data-state', 'refused', { timeout: 15_000 })
  await expect(chip).toContainText('Not attached')
  await expect(chip).toContainText('home-path')
  await expect(chip).toContainText('Nothing was added to your text.')
  await expect(area).toHaveValue('Typed before the paste.')
  await chip.getByRole('button', { name: /Dismiss/ }).click()
  await expect(chip).toHaveCount(0)
  const files = want(await lead.web.call('GET', `/v1/tickets/${ticket}/attachments`, undefined, { state: 'all' }), 200, 'attachment.list')
  expect(files.total).toBe(0)
})

test('a discarded draft’s pasted picture is withdrawn', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Discard a draft', { goal: 'Nothing left behind.' })
  const note = await append(lead.web, ticket, { type: 'note', body: 'The layout is the phone’s.' })
  await openTicket(page, ticket)
  // The composer's dialog: Correct… (Ask… is the Ask dialog, R248).
  await page.locator(`[data-entry="${note}"]`).getByTestId('entry-menu').click()
  await page.getByRole('dialog').getByTestId('entry-correct').click()
  const dialog = page.getByRole('dialog', { name: 'Correct an entry' })
  const area = dialog.getByTestId('composer-body')
  await area.fill('Is this the right layout? ')
  await pasteFile(page, 'dialog [data-testid="composer-body"]', await demoFile('b-phone.png'))
  await expect(area).toHaveValue(REF, { timeout: 15_000 })
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: /Discard/ }).click()
  await expect(dialog).toHaveCount(0)
  await expect
    .poll(async () => want(await lead.web.call('GET', `/v1/tickets/${ticket}/attachments`, undefined, { state: 'withdrawn' }), 200, 'attachment.list').total)
    .toBe(1)
})

test('the description shows a picture as a one-line chip, and at its size behind Show more', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Description pictures', { goal: 'C4 holds.' })
  const id = await attach(lead.web, ticket, 'receipt-before.png')
  await ready(lead.web, ticket, id)
  const long = Array.from({ length: 8 }, (_, i) => `Line ${i + 1} of the background.`).join('\n\n')
  await editSummary(lead.web, ticket, { notes: `Today: ![The order email today](attachment:${id})\n\n${long}` })
  await openTicket(page, ticket)
  const notes = page.getByTestId('summary-notes')
  const chip = notes.locator(`button[data-picture="${id}"]`)
  await expect(chip).toHaveText('The order email today')
  const h = await chip.evaluate((el) => el.getBoundingClientRect().height)
  expect(h).toBeLessThanOrEqual(44)
  await notes.getByTestId('more-notes').click()
  const full = notes.locator(`button[data-picture="${id}"] img`)
  await expect(full).toHaveAttribute('srcset', new RegExp('thumbnail\\?size=800&v=[0-9a-f]{12} 2x'))
})
