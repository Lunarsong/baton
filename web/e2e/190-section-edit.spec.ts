// A section in place (R344; docs/design/blend/doc-edit-b.html): a section's
// Edit turns it into the house editor where it sits, with its comments
// still beside it; Save section saves the whole text through doc.save with
// a note; Add a section opens a new one in place after the section it sits
// under; Cancel asks first when anything changed. When someone saved
// meanwhile, the page sends again onto the new version when only other
// sections changed, and shows theirs beside yours, saving nothing, when the
// same section changed. Desktop and phone, axe while writing.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { arriveWithHistory, crumbs, leavingAsks } from './support/leaving'
import { demoFile, ready } from './support/pictures'
import { savedAs } from './support/saved'
import { settled } from './support/settled'

const TEXT = '## The problem\n\nA guest has no account.\n\n## What a guest sees\n\nAn email and the card.\n\n## Building it\n\nPA-41 builds the form.\n'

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

function section(page: Page, id: string) {
  return page.locator(`[data-testid="doc-section"][data-section="${id}"]`)
}

async function sideways(page: Page): Promise<boolean> {
  return page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
}

async function openEditor(page: Page, id: string, n: number) {
  await section(page, id).getByRole('button', { name: `Edit section ${n}` }).click()
  await expect(section(page, id)).toHaveAttribute('data-editing', 'true')
}

test('a section is edited in place, with its comments beside it, and Save section saves it with a note', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'Guest checkout: the design')
  want(await lead.web.call('POST', `/v1/workspaces/PA/docs/${key}/comments`, { section: ids[1], body: 'Should the email field come first?' }), 201, 'doc.comment')
  await page.goto(`/w/PA/docs/${key}`)
  await expect(section(page, ids[1]!).getByText('An email and the card.')).toBeVisible()
  await openEditor(page, ids[1]!, 2)
  const s2 = section(page, ids[1]!)
  await expect(s2.getByRole('textbox', { name: 'Heading' })).toHaveValue('What a guest sees')
  await expect(s2.getByRole('textbox', { name: 'Heading' })).toBeFocused()
  const body = s2.getByRole('textbox', { name: 'Section 2’s text' })
  await expect(body).toHaveValue('An email and the card.')
  await expect(s2.getByText('Section 2 of version 1')).toBeVisible()
  // The comment stays with the section while it is written: beside the editor at 1280, under it on a phone.
  const comment = s2.getByText('Should the email field come first?')
  await expect(comment).toBeVisible()
  const ed = (await body.boundingBox())!
  const cm = (await comment.boundingBox())!
  if ((page.viewportSize()?.width ?? 0) >= 1000) {
    expect(cm.x).toBeGreaterThanOrEqual(ed.x + ed.width)
    expect(cm.y).toBeLessThan(ed.y + ed.height)
  } else expect(cm.y).toBeGreaterThanOrEqual(ed.y + ed.height)
  // Other sections keep their Edit.
  await expect(section(page, ids[0]!).getByRole('button', { name: 'Edit section 1' })).toBeVisible()
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await sideways(page)).toBe(false)

  await s2.getByRole('textbox', { name: 'Heading' }).fill('What a guest gives')
  await body.fill('An email alone, then the card.')
  await s2.getByRole('textbox', { name: 'What changed' }).fill('A guest gives an email alone')
  await s2.getByRole('button', { name: 'Save section' }).click()
  await expect(s2).not.toHaveAttribute('data-editing', 'true')
  await expect(page.getByTestId('doc-saved')).toHaveText(savedAs(page, 2))
  await expect(page.getByRole('heading', { name: /What a guest gives/ })).toBeVisible()
  await expect(page.getByText('An email alone, then the card.')).toBeVisible()
  const after = await whole(lead.web, key)
  expect(after.version).toBe(2)
  expect(after.text).toBe(TEXT.replace('## What a guest sees\n\nAn email and the card.', '## What a guest gives\n\nAn email alone, then the card.'))
  const hist = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${key}/versions`), 200, 'doc.history') as { versions: { number: number; note?: string }[] }
  expect(hist.versions.find((v) => v.number === 2)?.note).toBe('A guest gives an email alone')
})

test('Add a section opens a new one in place and saves it after the section it sits under', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'Saved carts: the design')
  await page.goto(`/w/PA/docs/${key}`)
  await section(page, ids[0]!).getByRole('button', { name: 'Add a section after section 1' }).click()
  const add = page.getByTestId('doc-section-new')
  await expect(add.getByText('New section after section 1')).toBeVisible()
  await add.getByRole('textbox', { name: 'Heading' }).fill('Gift cards later')
  await add.getByRole('textbox', { name: 'The new section’s text' }).fill('A guest pays by card only for now.')
  await settled(page)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await add.getByRole('button', { name: 'Add section' }).click()
  await expect(add).toHaveCount(0)
  await expect(page.getByTestId('doc-saved')).toHaveText(savedAs(page, 2))
  const after = await whole(lead.web, key)
  expect(after.headings).toEqual(['The problem', 'Gift cards later', 'What a guest sees', 'Building it'])
  expect(after.text).toContain('A guest has no account.\n\n## Gift cards later\n\nA guest pays by card only for now.\n\n## What a guest sees')
  await expect(page.locator('[data-testid="doc-section"]').nth(1)).toContainText('A guest pays by card only for now.')
})

test('Cancel asks first when anything changed, and Keep editing keeps it', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'Cancel asks first')
  await page.goto(`/w/PA/docs/${key}`)
  // Nothing changed: Cancel closes at once.
  await openEditor(page, ids[2]!, 3)
  await section(page, ids[2]!).getByRole('button', { name: 'Cancel' }).click()
  await expect(section(page, ids[2]!)).not.toHaveAttribute('data-editing', 'true')
  await expect(page.getByRole('alertdialog')).toHaveCount(0)

  await openEditor(page, ids[2]!, 3)
  const s3 = section(page, ids[2]!)
  await s3.getByRole('textbox', { name: 'Section 3’s text' }).fill('PA-41 builds the form and the receipt.')
  // The ask draws buttons of its own, not Save section restyled, whose blue
  // would fade out under Keep editing's words for 120 ms.
  const save = await s3.getByTestId('doc-edit-save').elementHandle()
  await s3.getByRole('button', { name: 'Cancel' }).click()
  const ask = page.getByRole('alertdialog', { name: 'Discard your text?' })
  await expect(ask).toBeVisible()
  // The ask takes focus to Keep editing, so Enter keeps the text.
  await expect(ask.getByRole('button', { name: 'Keep editing' })).toBeFocused()
  expect(await save!.evaluate((n) => n.isConnected)).toBe(false)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(ask).toHaveCount(0)
  await expect(s3.getByRole('textbox', { name: 'Section 3’s text' })).toHaveValue('PA-41 builds the form and the receipt.')
  // The ask's buttons go, so focus goes back to the editor, not to the page.
  await expect(s3.getByRole('textbox', { name: 'Section 3’s text' })).toBeFocused()
  await s3.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('alertdialog', { name: 'Discard your text?' }).getByRole('button', { name: 'Discard' }).click()
  await expect(s3).not.toHaveAttribute('data-editing', 'true')
  await expect(s3.getByText('PA-41 builds the form.')).toBeVisible()
  expect((await whole(lead.web, key)).version).toBe(1)
})

test('a save sent while another section changed is sent again onto the new version, keeping both', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'Another section changed')
  await page.goto(`/w/PA/docs/${key}`)
  await openEditor(page, ids[0]!, 1)
  const s1 = section(page, ids[0]!)
  await s1.getByRole('textbox', { name: 'Section 1’s text' }).fill('A guest has no account and no password.')
  // dev-2 saves section 3 meanwhile.
  const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
  want(await dev.call('PUT', `/v1/workspaces/PA/docs/${key}`, { text: TEXT.replace('PA-41 builds the form.', 'PA-41 and PA-42 build it.'), expected_version: 1 }), 200, 'doc.save by dev-2')
  await s1.getByRole('button', { name: 'Save section' }).click()
  await expect(s1).not.toHaveAttribute('data-editing', 'true')
  await expect(page.getByTestId('doc-saved')).toHaveText(savedAs(page, 3))
  const after = await whole(lead.web, key)
  expect(after.version).toBe(3)
  expect(after.text).toContain('A guest has no account and no password.')
  expect(after.text).toContain('PA-41 and PA-42 build it.')
  await expect(page.getByText('PA-41 and PA-42 build it.')).toBeVisible()
})

test('a save refused because the same section changed shows theirs beside yours, saves nothing, and Carry mine over saves yours', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'The same section changed')
  await page.goto(`/w/PA/docs/${key}`)
  await openEditor(page, ids[1]!, 2)
  const s2 = section(page, ids[1]!)
  await s2.getByRole('textbox', { name: 'Section 2’s text' }).fill('An email, the card, and a link to the order.')
  const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
  want(await dev.call('PUT', `/v1/workspaces/PA/docs/${key}`, { text: TEXT.replace('An email and the card.', 'An email and the card, nothing else.'), expected_version: 1 }), 200, 'doc.save by dev-2')
  await s2.getByRole('button', { name: 'Save section' }).click()
  const refused = s2.getByTestId('doc-edit-refused')
  await expect(refused).toContainText('Not saved: section 2 changed while you wrote.')
  await expect(refused).toContainText('dev-2 saved version 2')
  // Save section's button is gone: the focus goes to what was refused.
  await expect(refused).toBeFocused()
  // The word diffs name the sentence both changed.
  await expect(refused).toContainText('Both changed the first sentence.')
  // Each column marks what its side put in against version 1, read aloud as "Put in:".
  await expect(refused.getByTestId('doc-edit-theirs')).toContainText(/Version 2, dev-2’s\s*An email and the\s*Taken out: card\.\s*Put in: card, nothing else\./)
  await expect(refused.getByTestId('doc-edit-theirs').locator('ins')).toHaveText('Put in: card, nothing else.')
  await expect(refused.getByTestId('doc-edit-yours').locator('ins').first()).toBeVisible()
  // Yours, without what it took out, reads as what lead wrote.
  const yours = await refused.getByTestId('doc-edit-yours').locator('p').evaluate((p) => {
    const c = p.cloneNode(true) as HTMLElement
    c.querySelectorAll('del, ins > span').forEach((e) => e.remove())
    return c.textContent
  })
  expect(yours).toBe('An email, the card, and a link to the order.')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await sideways(page)).toBe(false)
  // Nothing was saved over dev-2's version.
  expect((await whole(lead.web, key)).version).toBe(2)

  await refused.getByRole('button', { name: 'Carry mine over' }).click()
  await expect(s2.getByText('Section 2 of version 2')).toBeVisible()
  await expect(s2.getByRole('textbox', { name: 'Section 2’s text' })).toHaveValue('An email, the card, and a link to the order.')
  await s2.getByRole('button', { name: 'Save section' }).click()
  await expect(s2).not.toHaveAttribute('data-editing', 'true')
  const after = await whole(lead.web, key)
  expect(after.version).toBe(3)
  expect(after.text).toContain('An email, the card, and a link to the order.')
})

test('another Edit or Add a section while an editor has changes asks first, and the outline tags what is being written', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'Switching asks first')
  await page.goto(`/w/PA/docs/${key}`)
  const rows = page.getByTestId('doc-outline').locator('li')
  // Nothing typed: another Edit switches at once.
  await openEditor(page, ids[2]!, 3)
  await expect(rows.nth(2)).toContainText('Editing')
  await openEditor(page, ids[0]!, 1)
  await expect(section(page, ids[2]!)).not.toHaveAttribute('data-editing', 'true')
  await expect(rows.nth(0)).toContainText('Editing')
  await expect(rows.nth(2)).not.toContainText('Editing')
  // Typed text: another section's Edit asks first, in Cancel's words.
  const s1 = section(page, ids[0]!)
  await s1.getByRole('textbox', { name: 'Section 1’s text' }).fill('A guest has no account yet.')
  await section(page, ids[2]!).getByRole('button', { name: 'Edit section 3' }).click()
  const ask = page.getByRole('alertdialog', { name: 'Discard your text?' })
  await expect(ask).toBeVisible()
  await expect(ask.getByRole('button', { name: 'Keep editing' })).toBeFocused()
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(ask).toHaveCount(0)
  await expect(s1).toHaveAttribute('data-editing', 'true')
  await expect(s1.getByRole('textbox', { name: 'Section 1’s text' })).toHaveValue('A guest has no account yet.')
  await expect(s1.getByRole('textbox', { name: 'Section 1’s text' })).toBeFocused()
  await expect(section(page, ids[2]!)).not.toHaveAttribute('data-editing', 'true')
  // Add a section asks the same; Discard opens the new one there.
  await section(page, ids[1]!).getByRole('button', { name: 'Add a section after section 2' }).click()
  await expect(ask).toBeVisible()
  await ask.getByRole('button', { name: 'Discard' }).click()
  const fresh = page.getByTestId('doc-section-new')
  await expect(fresh.getByRole('textbox', { name: 'Heading' })).toBeFocused()
  await expect(s1).not.toHaveAttribute('data-editing', 'true')
  await expect(s1.getByText('A guest has no account.')).toBeVisible()
  await fresh.getByRole('textbox', { name: 'Heading' }).fill('Gift cards later')
  // The outline shows the new section, not saved, and the sections after it move down one.
  await expect(rows.nth(2)).toContainText('Gift cards later')
  await expect(rows.nth(2)).toContainText('New, not saved')
  await expect(rows.nth(3).locator('span').first()).toHaveText('4')
  await expect(page.getByTestId('doc-outline-row')).toContainText('3 · New section')
  await expect(section(page, ids[2]!).getByRole('button', { name: 'Edit section 4' })).toBeVisible()
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect((await whole(lead.web, key)).version).toBe(1)
})

test('a picture put in while writing a section is saved with it', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'A picture in a section')
  await page.goto(`/w/PA/docs/${key}`)
  await openEditor(page, ids[1]!, 2)
  const s2 = section(page, ids[1]!)
  const f = await demoFile('receipt-after.png', 'The receipt.png')
  await s2.getByTestId('doc-edit-text-file').setInputFiles({ name: f.name, mimeType: 'image/png', buffer: Buffer.from(f.bytes) })
  const box = s2.getByRole('textbox', { name: 'Section 2’s text' })
  await expect(box).toHaveValue(/\]\(attachment:[^)]+\)/)
  // A second picture, taken out of the text again before saving, is withdrawn; the first stays.
  const g = await demoFile('receipt-before.png', 'Taken out.png')
  await s2.getByTestId('doc-edit-text-file').setInputFiles({ name: g.name, mimeType: 'image/png', buffer: Buffer.from(g.bytes) })
  await expect(box).toHaveValue(/Taken out\]\(attachment:[^)]+\)/)
  await expect(s2.getByRole('button', { name: 'Save section' })).toBeEnabled()
  await box.fill((await box.inputValue()).replace(/!\[Taken out\]\(attachment:[^)]+\)/, ''))
  await s2.getByRole('button', { name: 'Save section' }).click()
  await expect(s2).not.toHaveAttribute('data-editing', 'true')
  // The saved section names the picture at once, or shows it where its thumbnail is made already.
  await expect(s2.getByText(/The receipt/).or(s2.getByRole('button', { name: 'Open the picture: The receipt' })).first()).toBeVisible()
  const after = await whole(lead.web, key)
  expect(after.version).toBe(2)
  expect(after.text).toMatch(/\]\(attachment:[^)]+\)/)
  // The save's withdrawal of the picture taken out lands after the section closes.
  const listed = async () => (want(await lead.web.call('GET', `/v1/tickets/${key}/attachments`), 200, 'attachment.list') as { attachments: { id: string; state: string }[] }).attachments.filter((a) => a.state !== 'withdrawn')
  await expect.poll(async () => (await listed()).length).toBe(1)
  const kept = await listed()
  await ready(lead.web, key, kept[0]!.id)
  // With no reload: the page finds out by itself (spec 321).
  await expect(s2.getByRole('button', { name: 'Open the picture: The receipt' }).locator('img')).toBeVisible({ timeout: 15_000 })
})

test('a picture put in while writing a section is withdrawn when the person leaves without saving', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'A picture left behind')
  await page.goto(`/w/PA/docs/${key}`)
  await openEditor(page, ids[1]!, 2)
  const s2 = section(page, ids[1]!)
  const f = await demoFile('receipt-after.png', 'Left behind.png')
  await s2.getByTestId('doc-edit-text-file').setInputFiles({ name: f.name, mimeType: 'image/png', buffer: Buffer.from(f.bytes) })
  await expect(s2.getByRole('textbox', { name: 'Section 2’s text' })).toHaveValue(/Left behind\]\(attachment:[^)]+\)/)
  const listed = async () => (want(await lead.web.call('GET', `/v1/tickets/${key}/attachments`), 200, 'attachment.list') as { attachments: { id: string; state: string }[] }).attachments.filter((a) => a.state !== 'withdrawn')
  await expect.poll(async () => (await listed()).length).toBe(1)
  // Leaving by a link asks first; Discard leaves, and the picture nothing saved goes with the text.
  await crumbs(page).getByRole('link', { name: 'Docs', exact: true }).click()
  await page.getByTestId('leave-discard').getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)
  await expect.poll(async () => (await listed()).length).toBe(0)
  expect((await whole(lead.web, key)).version).toBe(1)
})

test('a save whose network fails keeps the text and the editor, with the notice, and saves once the network is back', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'A save that fails')
  await page.goto(`/w/PA/docs/${key}`)
  await openEditor(page, ids[1]!, 2)
  const s2 = section(page, ids[1]!)
  const body = s2.getByRole('textbox', { name: 'Section 2’s text' })
  await body.fill('Kept when the network fails.')
  const at = `**/v1/workspaces/PA/docs/${key}`
  await page.route(at, (r) => (r.request().method() === 'PUT' ? r.abort('internetdisconnected') : r.continue()))
  await s2.getByRole('button', { name: 'Save section' }).click()
  await expect(s2.getByText('Not saved', { exact: true })).toBeVisible()
  await expect(s2).toHaveAttribute('data-editing', 'true')
  await expect(body).toHaveValue('Kept when the network fails.')
  await expect(s2.getByRole('button', { name: 'Save section' })).toBeEnabled()
  expect((await whole(lead.web, key)).version).toBe(1)
  await page.unroute(at)
  await s2.getByRole('button', { name: 'Save section' }).click()
  await expect(s2).not.toHaveAttribute('data-editing', 'true')
  expect((await whole(lead.web, key)).text).toContain('Kept when the network fails.')
})

test('leaving the page while a section has changes asks first, by a link, Back, Forward, a reload or closing the tab; a saved section lets it go', async ({ leadPage: page, lead }) => {
  const { key, ids } = await newDoc(lead.web, 'Leaving a section')
  await arriveWithHistory(page, () => page.getByRole('link', { name: 'Leaving a section' }).click(), new RegExp(`/w/PA/docs/${key}$`))
  await openEditor(page, ids[1]!, 2)
  const s2 = section(page, ids[1]!)
  const body = s2.getByRole('textbox', { name: 'Section 2’s text' })
  await body.fill('Typed, not saved.')
  await leavingAsks(page, body, 'Typed, not saved.', /\/w\/PA\/docs$/)
  expect((await whole(lead.web, key)).version).toBe(1)
  // Once the section is saved, nothing is held: a link leaves at once.
  await page.goto(`/w/PA/docs/${key}`)
  await openEditor(page, ids[1]!, 2)
  await body.fill('Typed and saved.')
  await s2.getByRole('button', { name: 'Save section' }).click()
  await expect(s2).not.toHaveAttribute('data-editing', 'true')
  await crumbs(page).getByRole('link', { name: 'Docs', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)
  await expect(page.getByTestId('leave-discard')).toBeHidden()
})

test('the quick-action “+” and the shell’s key for a new ticket ask first too, while a section has changes', async ({ leadPage: page, lead }) => {
  // They leave by navigate() in code, not by a link (lib/drafts leaveThen).
  const { key, ids } = await newDoc(lead.web, 'Leaving by the plus')
  await page.goto(`/w/PA/docs/${key}`)
  await openEditor(page, ids[1]!, 2)
  const body = section(page, ids[1]!).getByRole('textbox', { name: 'Section 2’s text' })
  await body.fill('Typed, not saved.')
  const here = page.url()
  const ask = page.getByTestId('leave-discard')
  const keep = ask.getByRole('button', { name: 'Keep editing' })
  const plusNew = async () => {
    await page.getByTestId('quick-actions').click()
    await page.getByTestId('quick-new').click()
  }
  await plusNew()
  await expect(ask).toBeVisible()
  await expect(keep).toBeFocused()
  expect(page.url()).toBe(here)
  await keep.click()
  await expect(ask).toBeHidden()
  await expect(body).toHaveValue('Typed, not saved.')
  // The menu item that asked is gone with the closed menu: focus goes back to the "+".
  await expect(page.getByTestId('quick-actions')).toBeFocused()
  // The shell's key, pressed outside the field.
  await page.getByRole('heading', { level: 1 }).click()
  await page.keyboard.press('c')
  await expect(ask).toBeVisible()
  expect(page.url()).toBe(here)
  await keep.click()
  await expect(body).toHaveValue('Typed, not saved.')
  // The workspace switcher in the app bar asks first too (on a wide screen, where the bar shows it).
  if ((page.viewportSize()?.width ?? 1280) >= 700) {
    await page.getByTestId('workspace-switcher-name').click()
    await page.getByRole('listbox', { name: 'Workspaces' }).getByRole('option', { name: 'All workspaces' }).click()
    await expect(ask).toBeVisible()
    expect(page.url()).toBe(here)
    await keep.click()
    await expect(body).toHaveValue('Typed, not saved.')
  }
  // Discard goes on to New ticket.
  await plusNew()
  await ask.getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  await expect(ask).toBeHidden()
})
