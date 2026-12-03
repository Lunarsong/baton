// The whole text (R344; docs/design/blend/doc-edit-a.html): the head's More
// for this document holds Edit the whole text, which opens the document's
// whole text in the house editor, with the title as the page's heading (doc.save
// takes no title) and the sections found so far beside it from 1000 px. Save
// sends doc.save with a note; Cancel asks first when anything changed; a
// section being written with changes asks before the page is left; a save
// refused because someone saved meanwhile keeps the text and opens theirs.
// Desktop and phone, axe while writing.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { arriveWithHistory, leavingAsks } from './support/leaving'
import { demoFile, ready } from './support/pictures'
import { savedAs } from './support/saved'

const TEXT = '## The problem\n\nA guest has no account.\n\n## What a guest sees\n\nAn email and the card.\n\n## Building it\n\nPA-41 builds the form.\n'
const MOVED = '## Building it\n\nPA-41 builds the form.\n\n## The problem\n\nA guest has no account.\n\n## What a guest sees\n\nAn email and the card.\n'

interface Read {
  version: number
  outline: { id: string; heading: string }[]
}

async function newDoc(web: WebClient, title: string): Promise<{ key: string; ids: string[] }> {
  const r = want(await web.call('POST', '/v1/workspaces/PA/docs', { title, text: TEXT }), 201, 'doc.create') as { doc: string }
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${r.doc}`), 200, 'doc.read') as Read
  return { key: r.doc, ids: read.outline.map((o) => o.id) }
}

async function whole(web: WebClient, key: string): Promise<{ version: number; headings: string[]; text: string }> {
  const head = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as Read
  const parts = await Promise.all(head.outline.map(async (o) => (want(await web.call('GET', `/v1/workspaces/PA/docs/${key}?section=${o.id}&version=${head.version}`), 200, 'doc.read section') as { text: string }).text))
  return { version: head.version, headings: head.outline.map((o) => o.heading), text: parts.join('') }
}

async function openWhole(page: Page) {
  await page.getByRole('button', { name: 'More for this document' }).click()
  await page.getByRole('button', { name: 'Edit the whole text' }).click()
}

async function sideways(page: Page): Promise<boolean> {
  return page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
}

test('Edit the whole text from More opens the whole text under the title, and Save saves it with a note', async ({ leadPage: page, lead }) => {
  const { key } = await newDoc(lead.web, 'Guest checkout: the design')
  await page.goto(`/w/PA/docs/${key}`)
  await openWhole(page)
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}/edit$`))
  await expect(page.getByRole('heading', { level: 1, name: 'Guest checkout: the design' })).toBeVisible()
  await expect(page.getByTestId('doc-whole-version')).toHaveText(/^Editing version 1, saved by lead/)
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  const found = page.getByRole('complementary', { name: 'Sections, from the headings' })
  if ((page.viewportSize()?.width ?? 0) >= 1000) await expect(found.getByRole('listitem')).toHaveText([/The problem/, /What a guest sees/, /Building it/])
  else await expect(found).toBeHidden()
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await sideways(page)).toBe(false)

  await text.fill(MOVED)
  if ((page.viewportSize()?.width ?? 0) >= 1000) await expect(found.getByRole('listitem')).toHaveText([/Building it/, /The problem/, /What a guest sees/])
  await page.getByRole('textbox', { name: 'What changed' }).fill('Building it first')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))
  await expect(page.getByTestId('doc-saved')).toHaveText(savedAs(page, 2))
  const after = await whole(lead.web, key)
  expect(after.version).toBe(2)
  expect(after.headings).toEqual(['Building it', 'The problem', 'What a guest sees'])
})

test('Cancel asks first when the text changed, and Keep editing keeps it', async ({ leadPage: page, lead }) => {
  const { key } = await newDoc(lead.web, 'Cancel asks first')
  await page.goto(`/w/PA/docs/${key}/edit`)
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  // Nothing changed: Cancel goes back at once.
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))

  await page.goto(`/w/PA/docs/${key}/edit`)
  await text.fill(MOVED)
  // The ask draws buttons of its own, not Save restyled: Save's blue would
  // fade out under Keep editing's words for 120 ms, too faint while it does.
  const save = await page.getByTestId('doc-whole-save').elementHandle()
  await page.getByRole('button', { name: 'Cancel' }).click()
  const ask = page.getByRole('alertdialog', { name: 'Discard your text?' })
  await expect(ask.getByRole('button', { name: 'Keep editing' })).toBeFocused()
  expect(await save!.evaluate((n) => n.isConnected)).toBe(false)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(ask).toHaveCount(0)
  await expect(text).toHaveValue(MOVED)
  // The ask's buttons go, so focus goes back to the editor, not to the page.
  await expect(text).toBeFocused()
  await page.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('alertdialog', { name: 'Discard your text?' }).getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))
  expect((await whole(lead.web, key)).version).toBe(1)
})

test('Edit the whole text while a section being written has changes asks first', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'Leaving a section asks first')
  await page.goto(`/w/PA/docs/${key}`)
  const s2 = page.locator(`[data-testid="doc-section"][data-section="${ids[1]}"]`)
  await s2.getByRole('button', { name: 'Edit section 2' }).click()
  await s2.getByRole('textbox', { name: 'Section 2’s text' }).fill('An email alone.')
  await openWhole(page)
  const ask = page.getByRole('alertdialog', { name: 'Discard your text?' })
  await expect(ask).toBeVisible()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(s2.getByRole('textbox', { name: 'Section 2’s text' })).toHaveValue('An email alone.')
  await openWhole(page)
  await page.getByRole('alertdialog', { name: 'Discard your text?' }).getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}/edit$`))
  await expect(page.getByRole('textbox', { name: 'Text', exact: true })).toHaveValue(TEXT)
})

test('a save refused because someone saved meanwhile keeps your text, and Carry mine over puts it onto their version', async ({ leadPage: page, lead }) => {
  const { key } = await newDoc(lead.web, 'Someone saved meanwhile')
  await page.goto(`/w/PA/docs/${key}/edit`)
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  await text.fill(MOVED)
  // dev-2 saves section 3 meanwhile.
  const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
  want(await dev.call('PUT', `/v1/workspaces/PA/docs/${key}`, { text: TEXT.replace('PA-41 builds the form.', 'PA-41 and PA-42 build it.'), expected_version: 1 }), 200, 'doc.save by dev-2')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByRole('alert')).toContainText('Not saved: dev-2 saved version 2 while you edited version 1.')
  await expect(page.getByRole('alert')).toContainText('dev-2 changed section 3, Building it.')
  await expect(page.getByRole('textbox', { name: 'Your text, not saved' })).toHaveValue(MOVED)
  await expect(page.getByRole('button', { name: 'Copy my text' })).toBeVisible()
  // Save's button is gone: the focus goes to what was refused.
  await expect(page.getByTestId('doc-whole-refused')).toBeFocused()
  // Their change beside what you read, and what Carry mine over will do.
  await expect(page.getByTestId('doc-whole-theirs')).toContainText('PA-42')
  await expect(page.getByTestId('doc-whole-overlap')).toHaveText('You moved sections; dev-2 changed 3. Nothing overlaps.')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await sideways(page)).toBe(false)
  expect((await whole(lead.web, key)).version).toBe(2)

  // Carry mine over: lead's order, with dev-2's text in the section lead moved.
  await page.getByRole('button', { name: 'Carry mine over to version 2' }).click()
  await expect(page.getByTestId('doc-whole-version')).toHaveText(/^Editing version 2, saved by dev-2/)
  await expect(text).toHaveValue(MOVED.replace('PA-41 builds the form.', 'PA-41 and PA-42 build it.'))
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))
  const after = await whole(lead.web, key)
  expect(after.version).toBe(3)
  expect(after.headings).toEqual(['Building it', 'The problem', 'What a guest sees'])
  expect(after.text).toContain('PA-41 and PA-42 build it.')
})

test('Save refuses while Carry mine over’s marks remain, and saves once they are taken out', async ({ leadPage: page, lead }) => {
  const { key } = await newDoc(lead.web, 'Both changed a section')
  await page.goto(`/w/PA/docs/${key}/edit`)
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  await text.fill(TEXT.replace('PA-41 builds the form.', 'PA-41 builds the form and the link.'))
  const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
  want(await dev.call('PUT', `/v1/workspaces/PA/docs/${key}`, { text: TEXT.replace('PA-41 builds the form.', 'PA-42 builds it.'), expected_version: 1 }), 200, 'doc.save by dev-2')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page.getByTestId('doc-whole-overlap')).toContainText('Both changed Building it')
  await page.getByRole('button', { name: 'Carry mine over to version 2' }).click()
  await expect(text).toHaveValue(/<<<<<<< Yours\nPA-41 builds the form and the link\.\n=======\nPA-42 builds it\.\n>>>>>>> Version 2/)
  const marks = page.getByTestId('doc-whole-marks')
  await expect(marks).toHaveAttribute('role', 'status')
  // Save with the marks in: refused, said, nothing sent.
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(marks).toHaveAttribute('role', 'alert')
  await expect(marks).toContainText('Not saved.')
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}/edit$`))
  expect((await whole(lead.web, key)).version).toBe(2)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  // Chosen, marks out: Save saves.
  await text.fill(TEXT.replace('PA-41 builds the form.', 'PA-41 builds the form and the link; PA-42 builds it.'))
  await expect(marks).toHaveCount(0)
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))
  const after = await whole(lead.web, key)
  expect(after.version).toBe(3)
  expect(after.text).toContain('PA-41 builds the form and the link; PA-42 builds it.')
})

test('the sections beside the text are links: the one the caret is in is marked, and one clicked takes the caret to its heading', async ({ leadPage: page, lead }) => {
  test.skip((page.viewportSize()?.width ?? 0) < 1000, 'the list of sections shows from 1000 px')
  const { key } = await newDoc(lead.web, 'Sections as links')
  await page.goto(`/w/PA/docs/${key}/edit`)
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  const long = TEXT.replace('An email and the card.', Array.from({ length: 60 }, (_, i) => `Line ${i + 1} of what a guest sees.`).join('\n\n'))
  await text.fill(long)
  const rows = page.getByRole('complementary', { name: 'Sections, from the headings' }).getByRole('link')
  await expect(rows).toHaveText([/The problem/, /What a guest sees/, /Building it/])
  // The list sits to the text's right, at this width and at 1000 px.
  const size = page.viewportSize()!
  for (const width of [size.width, 1000]) {
    await page.setViewportSize({ width, height: size.height })
    const t = (await text.boundingBox())!
    const l = (await page.getByRole('complementary', { name: 'Sections, from the headings' }).boundingBox())!
    expect(l.x).toBeGreaterThanOrEqual(t.x + t.width)
    expect(l.y).toBeLessThan(t.y + t.height)
  }
  await page.setViewportSize(size)
  // Section 3, below the fold: the caret goes to its heading, which comes into view.
  await rows.nth(2).click()
  await expect(rows.nth(2)).toHaveAttribute('aria-current', 'true')
  await expect(page.locator('aside a[aria-current]')).toHaveCount(1)
  await expect(text).toBeFocused()
  const at = long.indexOf('## Building it')
  expect(await text.evaluate((t: HTMLTextAreaElement) => [t.selectionStart, t.selectionEnd])).toEqual([at, at])
  expect(await text.evaluate((t) => t.scrollTop)).toBeGreaterThan(0)
  // The caret moved by the mouse, then by keys: the mark follows it.
  await text.evaluate((t) => (t.scrollTop = 0))
  await text.click({ position: { x: 16, y: 12 } })
  await expect(rows.nth(0)).toHaveAttribute('aria-current', 'true')
  for (let i = 0; i < 4; i++) await page.keyboard.press('ArrowDown')
  await expect(rows.nth(1)).toHaveAttribute('aria-current', 'true')
  await expect(page.locator('aside a[aria-current]')).toHaveCount(1)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})

test('a picture put in the whole text is saved with it, and one taken out before the save is withdrawn', async ({ leadPage: page, lead }) => {
  const { key } = await newDoc(lead.web, 'Pictures in the whole text')
  await page.goto(`/w/PA/docs/${key}/edit`)
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  // The caret at the end of the last section: a picture goes in where the caret is.
  await text.evaluate((t: HTMLTextAreaElement) => {
    t.focus()
    t.setSelectionRange(t.value.length, t.value.length)
  })
  const f = await demoFile('receipt-after.png', 'The receipt.png')
  await page.getByTestId('doc-whole-text-file').setInputFiles({ name: f.name, mimeType: 'image/png', buffer: Buffer.from(f.bytes) })
  await expect(text).toHaveValue(/The receipt\]\(attachment:[^)]+\)/)
  const g = await demoFile('receipt-before.png', 'Taken out.png')
  await page.getByTestId('doc-whole-text-file').setInputFiles({ name: g.name, mimeType: 'image/png', buffer: Buffer.from(g.bytes) })
  await expect(text).toHaveValue(/Taken out\]\(attachment:[^)]+\)/)
  await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeEnabled()
  await text.fill((await text.inputValue()).replace(/!\[Taken out\]\(attachment:[^)]+\)/, ''))
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))
  const after = await whole(lead.web, key)
  expect(after.version).toBe(2)
  expect(after.text).toMatch(/The receipt\]\(attachment:[^)]+\)/)
  expect(after.text).not.toMatch(/Taken out/)
  // The save's withdrawal of the picture taken out lands after the page goes.
  const listed = async () => (want(await lead.web.call('GET', `/v1/tickets/${key}/attachments`), 200, 'attachment.list') as { attachments: { id: string; state: string }[] }).attachments.filter((a) => a.state !== 'withdrawn')
  await expect.poll(async () => (await listed()).length).toBe(1)
  await ready(lead.web, key, (await listed())[0]!.id)
  await page.reload()
  await expect(page.getByTestId('doc-section').locator('img')).toBeVisible()
})

test('leaving the whole text while it has changes asks first, by a link, Back, Forward, a reload or closing the tab', async ({ leadPage: page, lead }) => {
  const { key } = await newDoc(lead.web, 'Leaving the whole text')
  await arriveWithHistory(
    page,
    async () => {
      await page.getByRole('link', { name: 'Leaving the whole text' }).click()
      await openWhole(page)
    },
    new RegExp(`/w/PA/docs/${key}/edit$`),
  )
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  await text.fill(`${TEXT}\nTyped, not saved.\n`)
  await leavingAsks(page, text, `${TEXT}\nTyped, not saved.\n`, new RegExp(`/w/PA/docs/${key}$`))
  expect((await whole(lead.web, key)).version).toBe(1)
})

test('a picture put in the whole text above its first heading lands after the heading, and the save is taken (R361)', async ({ leadPage: page, lead }) => {
  const { key } = await newDoc(lead.web, 'A picture above the heading')
  await page.goto(`/w/PA/docs/${key}/edit`)
  const text = page.getByRole('textbox', { name: 'Text', exact: true })
  await expect(text).toHaveValue(TEXT)
  await text.evaluate((t: HTMLTextAreaElement) => {
    t.focus()
    t.setSelectionRange(0, 0)
  })
  const f = await demoFile('receipt-after.png', 'The receipt.png')
  await page.getByTestId('doc-whole-text-file').setInputFiles({ name: f.name, mimeType: 'image/png', buffer: Buffer.from(f.bytes) })
  await expect(text).toHaveValue(/^## The problem\n\n!\[The receipt\]\(attachment:[^)]+\)\n\nA guest has no account\./)
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${key}$`))
  const after = await whole(lead.web, key)
  expect(after.version).toBe(2)
  expect(after.text).toMatch(/^## The problem\n\n!\[The receipt\]\(attachment:[^)]+\)/)
})
