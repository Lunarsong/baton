// A document's page (design-docs plan, section 6; doc.html,
// design-docs-phone.html; BAT-D47): the head with its title and About, the
// outline, every section under its heading, and each section's comments,
// beside it by default on a wide screen and under it, folded, when the
// person chooses so (doc.prefs, read back as comment_layout); below 1,100
// pixels always under, with the choice hidden. A thread takes replies, is
// resolved and reopened; a section takes a new comment. A link to a comment
// (the Dashboard's FYI row, R329) opens the document at it. A viewer reads and
// never writes.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { newArc } from './support/arcs'
import { move, raise } from './support/decision'
import { addLink } from './support/needs'
import { attach, ready } from './support/pictures'
import { newTicket } from './support/ticket'

const TEXT = '# Guest checkout\n\nPay with an email address alone.\n\n## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## What a guest sees\n\nThe payment step offers Continue as a guest beside sign-in.\n\n## What we leave out\n\n- A hidden account per email.\n'

interface Made {
  key: string
  sections: { id: string; heading: string }[]
}

async function newDoc(web: WebClient): Promise<Made> {
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: TEXT })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const key = (r.body as { doc: string }).doc
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { outline: { id: string; heading: string }[] }
  return { key, sections: read.outline }
}

async function comment(web: WebClient, key: string, section: string, body: string, reply_to?: string): Promise<string> {
  return (want(await web.call('POST', `/v1/workspaces/PA/docs/${key}/comments`, { section, body, reply_to }), 201, 'doc.comment') as { id: string }).id
}

function section(page: Page, id: string) {
  return page.locator(`[data-testid="doc-section"][data-section="${id}"]`)
}

async function box(_page: Page, sel: ReturnType<Page['locator']>) {
  const b = await sel.boundingBox()
  expect(b, 'on screen').not.toBeNull()
  return b!
}

test('A document reads as its sections, with each section’s comments beside it on a wide screen and under it on a phone', async ({ leadPage: page, lead }) => {
  const doc = await newDoc(lead.web)
  const guest = doc.sections.find((s) => s.heading === 'What a guest sees')!
  const first = await comment(lead.web, doc.key, guest.id, 'Should the email field come before the card?')

  await page.goto(`/w/PA/docs/${doc.key}`)
  await expect(page.getByRole('heading', { level: 1, name: 'Guest checkout: the design' })).toBeVisible()
  await expect(page.getByTestId('doc-section')).toHaveCount(doc.sections.length)
  await expect(section(page, guest.id).getByRole('heading', { level: 2 })).toContainText('What a guest sees')
  await expect(section(page, guest.id)).toContainText('The payment step offers Continue as a guest')
  // The section's own heading is drawn once, not again from its text.
  await expect(section(page, guest.id).getByText('What a guest sees', { exact: true })).toHaveCount(1)
  const thread = section(page, guest.id).locator(`[data-testid="doc-thread"][data-comment="${first}"]`)
  await expect(thread).toContainText('Should the email field come before the card?')
  await expect(thread).toContainText('lead')

  const wide = (page.viewportSize()?.width ?? 1280) >= 1100
  const prose = await box(page, section(page, guest.id).getByTestId('doc-prose'))
  const t = await box(page, thread)
  if (wide) {
    await expect(page.getByTestId('doc-outline')).toBeVisible()
    await expect(page.getByTestId('doc-comment-mode')).toBeVisible()
    expect(t.x, 'the thread sits beside the text').toBeGreaterThanOrEqual(prose.x + prose.width)
  } else {
    await expect(page.getByTestId('doc-comment-mode')).toBeHidden()
    expect(t.y, 'the thread sits under the text').toBeGreaterThanOrEqual(prose.y + prose.height)
    expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(false)
  }
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // A reply joins the thread.
  await thread.getByRole('button', { name: 'Reply' }).click()
  await thread.getByRole('textbox', { name: /Reply/ }).fill('People type the card last, so yes.')
  await thread.getByRole('button', { name: 'Send reply' }).click()
  await expect(thread.getByTestId('doc-comment')).toHaveCount(2)
  await expect(thread.getByTestId('doc-comment').nth(1)).toContainText('People type the card last, so yes.')

  // Resolve closes the thread where it is, saying who; Reopen brings it back.
  await thread.getByRole('button', { name: 'Resolve' }).click()
  await expect(thread).toContainText('Resolved by lead')
  await thread.getByRole('button', { name: 'Reopen' }).click()
  await expect(thread.getByRole('button', { name: 'Resolve' })).toBeVisible()

  // A new comment on a section from its Comment button.
  const problem = doc.sections.find((s) => s.heading === 'The problem')!
  await section(page, problem.id).getByRole('button', { name: 'Comment' }).click()
  await section(page, problem.id).getByRole('textbox', { name: 'Comment' }).fill('Which step do most shoppers leave at?')
  await section(page, problem.id).getByRole('button', { name: 'Comment', exact: true }).last().click()
  await expect(section(page, problem.id).getByTestId('doc-thread')).toContainText('Which step do most shoppers leave at?')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})

test('Under, folded: the person’s choice folds each section’s comments to a row, and Baton remembers it @desktop', async ({ leadPage: page, lead }) => {
  const doc = await newDoc(lead.web)
  const guest = doc.sections.find((s) => s.heading === 'What a guest sees')!
  await comment(lead.web, doc.key, guest.id, 'Should the email field come before the card?')

  await page.goto(`/w/PA/docs/${doc.key}`)
  const mode = page.getByTestId('doc-comment-mode')
  await expect(mode.getByRole('radio', { name: 'Beside' })).toBeChecked()
  const saved = page.waitForResponse((r) => r.url().includes('/v1/doc-prefs') && r.request().method() === 'POST')
  await mode.getByRole('radio', { name: 'Under, folded' }).check()
  expect((await saved).status()).toBe(200)
  const folded = section(page, guest.id).getByTestId('doc-folded')
  await expect(folded).toContainText('1 comment')
  await expect(folded).toContainText('lead: Should the email field come before the card?')
  await expect(folded).toHaveAttribute('aria-expanded', 'false')
  await expect(section(page, guest.id).getByTestId('doc-thread')).toHaveCount(0)
  const prose = await box(page, section(page, guest.id).getByTestId('doc-prose'))
  expect((await box(page, folded)).y).toBeGreaterThanOrEqual(prose.y + prose.height)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  await folded.click()
  await expect(section(page, guest.id).getByTestId('doc-thread')).toBeVisible()
  await section(page, guest.id).getByRole('button', { name: 'Fold' }).click()
  await expect(section(page, guest.id).getByTestId('doc-folded')).toBeVisible()

  // doc.read's comment_layout brings the choice back.
  await page.reload()
  await expect(page.getByTestId('doc-comment-mode').getByRole('radio', { name: 'Under, folded' })).toBeChecked()
  await expect(section(page, guest.id).getByTestId('doc-folded')).toBeVisible()
  await page.getByTestId('doc-comment-mode').getByRole('radio', { name: 'Beside' }).check()
  await expect(section(page, guest.id).getByTestId('doc-thread')).toBeVisible()
})

test('A link to a comment opens the document at that comment', async ({ leadPage: page, lead }) => {
  const doc = await newDoc(lead.web)
  const leave = doc.sections.find((s) => s.heading === 'What we leave out')!
  const id = await comment(lead.web, doc.key, leave.id, 'Should a guest’s orders join an account made later?')
  await page.goto(`/w/PA/docs/${doc.key}#comment-${id}`)
  const c = page.locator(`[data-testid="doc-comment"][data-comment="${id}"]`)
  await expect(c).toBeInViewport()
  await expect(c).toHaveAttribute('data-current', 'true')
})

test('A viewer reads a document and its comments, and never writes', async ({ lead, baton, browser }, info) => {
  const doc = await newDoc(lead.web)
  const guest = doc.sections.find((s) => s.heading === 'What a guest sees')!
  await comment(lead.web, doc.key, guest.id, 'Should the email field come before the card?')
  const viewer = await humanOn(lead.web, 'PA', 'pat', 'viewer')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([viewer.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto(`/w/PA/docs/${doc.key}`)
  await expect(page.getByRole('heading', { level: 1, name: 'Guest checkout: the design' })).toBeVisible()
  await expect(section(page, guest.id).getByTestId('doc-thread')).toContainText('Should the email field come before the card?')
  await expect(page.getByRole('button', { name: /^(Comment|Reply|Resolve|Reopen|Edit)$/ })).toHaveCount(0)
  await expect(page.getByTestId('doc-readonly')).toContainText('You can read this document')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Where comments sit is the viewer's own choice too (doc.prefs is Self).
  if ((page.viewportSize()?.width ?? 1280) >= 1100) {
    const saved = page.waitForResponse((r) => r.url().includes('/v1/doc-prefs') && r.request().method() === 'POST')
    await page.getByTestId('doc-comment-mode').getByRole('radio', { name: 'Under, folded' }).check()
    expect((await saved).status()).toBe(200)
    await expect(section(page, guest.id).getByTestId('doc-folded')).toBeVisible()
    await page.reload()
    await expect(page.getByTestId('doc-comment-mode').getByRole('radio', { name: 'Under, folded' })).toBeChecked()
  }
  await ctx.close()
})

/** A document whose section What a guest sees shows a picture uploaded to it, in version 2. */
async function withPicture(web: WebClient): Promise<{ doc: Made; guest: string; id: string }> {
  const doc = await newDoc(web)
  const guest = doc.sections.find((s) => s.heading === 'What a guest sees')!.id
  const id = await attach(web, doc.key, 'receipt-after.png', 'The receipt email.png')
  await ready(web, doc.key, id)
  const text = TEXT.replace('beside sign-in.\n', `beside sign-in.\n\n![The receipt email](attachment:${id})\n`)
  const saved = await web.call('PUT', `/v1/workspaces/PA/docs/${doc.key}`, { text, expected_version: 1 })
  expect([200, 201], `doc.save: ${JSON.stringify(saved.body)}`).toContain(saved.status)
  return { doc, guest, id }
}

async function loads(page: Page, section: string, id: string) {
  const pic = page.locator(`[data-testid="doc-section"][data-section="${section}"] button[data-picture="${id}"] img`)
  // The text is drawn once more when the names in it are read, so the picture is looked up again each time.
  await expect(async () => {
    await pic.scrollIntoViewIfNeeded({ timeout: 1_000 })
    expect(await pic.evaluate((i: HTMLImageElement) => (i.complete ? i.naturalWidth : 0), undefined, { timeout: 1_000 }), 'the picture loads').toBeGreaterThan(0)
  }).toPass({ timeout: 10_000 })
}

test('A section’s picture, uploaded to the document, shows in its text', async ({ leadPage: page, lead }) => {
  const { doc, guest, id } = await withPicture(lead.web)
  await page.goto(`/w/PA/docs/${doc.key}`)
  await loads(page, guest, id)
  await expect(page.getByTestId('doc-pictures-error')).toHaveCount(0)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})

test('When the document’s pictures cannot be read the page says so, with Try again, and then shows them', async ({ leadPage: page, lead }) => {
  const { doc, guest, id } = await withPicture(lead.web)
  const list = `**/v1/tickets/${doc.key}/attachments`
  await page.route(list, (route) =>
    route.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'Internal error', status: 500, code: 'internal', detail: 'The attachments could not be listed.', fix: 'Try again.', retryable: true }) }),
  )

  await page.goto(`/w/PA/docs/${doc.key}`)
  const notice = page.getByTestId('doc-pictures-error')
  await expect(notice).toContainText('This document’s pictures could not be read.')
  // Said once, in the head, above the outline and the text.
  const meta = await box(page, page.getByTestId('doc-meta'))
  const at = await box(page, notice)
  const first = await box(page, page.getByTestId('doc-section').first())
  expect(at.y, 'under the meta line').toBeGreaterThanOrEqual(meta.y + meta.height - 1)
  expect(first.y, 'above the text').toBeGreaterThanOrEqual(at.y + at.height - 1)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  await page.unroute(list)
  await notice.getByRole('button', { name: 'Try again' }).click()
  await expect(notice).toHaveCount(0)
  await loads(page, guest, id)
})

test('The meta line names who saved the version and when, and About gives each key its state, an arc its title, and marks one that changed', async ({ leadPage: page, lead }) => {
  const arc = await newArc(lead.web, 'Guest checkout')
  const receipt = await newTicket(lead.web, 'Send the receipt with the order number')
  const text = `## The problem\n\nA shopper stops at the sign-up step.\n\n## Finding an order later\n\nA guest finds an order with its number. ${receipt} sends the receipt with both.\n`
  const doc = await made(lead.web, { text, about: [arc, receipt] })
  // dev-2, not lead who made the document, saves version 2; then the ticket closes.
  const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
  const saved = await dev.call('PUT', `/v1/workspaces/PA/docs/${doc.key}`, { text: text.replace('stops at', 'leaves at'), expected_version: 1 })
  expect([200, 201], `doc.save: ${JSON.stringify(saved.body)}`).toContain(saved.status)
  want(await move(lead.web, receipt, 'wont-fix', { fields: { wont_fix_reason: 'The order email carries the link instead.' } }), 200, 'ticket.transition to wont-fix')
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc.key}`), 200, 'doc.read') as { version: number; saved_by: string; states?: Record<string, string>; titles?: Record<string, string> }
  expect([read.version, read.saved_by]).toEqual([2, 'dev-2'])
  expect(read.titles?.[arc], 'doc.read gives the project’s title').toBe('Guest checkout')
  expect(read.states?.[arc], 'doc.read gives the project’s state').toBeTruthy()

  await page.goto(`/w/PA/docs/${doc.key}`)
  // On a phone the line folds to one (design-docs-phone.html).
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  await expect(page.getByTestId('doc-saved')).toHaveText(phone ? /^dev-2 · version 2 · \S/ : /^Version 2, saved by dev-2 \S/)
  const about = page.getByTestId('doc-about')
  const a = about.locator(`[data-key="${arc}"]`)
  await expect(a).toContainText(arc)
  // In the arc page's words: "building" reads "Building" (R355).
  await expect(a).toContainText(`Guest checkout · ${words(read.states![arc]!)}`)
  await expect(a).toHaveAttribute('href', `/t/${arc}`)
  await expect(a).not.toHaveAttribute('data-changed', 'true')
  const r = about.locator(`[data-key="${receipt}"]`)
  await expect(r).toContainText(receipt)
  await expect(r).toContainText('closed')
  await expect(r).toHaveAttribute('data-changed', 'true')
  // The changed mark's edge: the chip's own at 1280; on a phone its ::before's, which draws the chip inside the 44-pixel target (R362).
  expect(await r.evaluate((e, p) => getComputedStyle(e, p ? '::before' : null).boxShadow, phone)).not.toBe('none')
  // As doc.html draws it: About under the meta line, above the outline and the text.
  const meta = await box(page, page.getByTestId('doc-meta'))
  const ab = await box(page, about)
  const first = await box(page, page.getByTestId('doc-section').first())
  expect(ab.y, 'About sits under the meta line').toBeGreaterThanOrEqual(meta.y + meta.height - 1)
  expect(first.y, 'the text sits under About').toBeGreaterThanOrEqual(ab.y + ab.height - 1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(false)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})

/** A state as the page words it: a label as written, a bare key with a capital and spaces. */
function words(w: string): string {
  return /^[a-z0-9]+([-_][a-z0-9]+)*$/.test(w) ? (w.charAt(0).toUpperCase() + w.slice(1)).replace(/[-_]/g, ' ') : w
}

async function made(web: WebClient, body: Record<string, unknown>): Promise<Made> {
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', ...body })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const key = (r.body as { doc: string }).doc
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { outline: { id: string; heading: string }[] }
  return { key, sections: read.outline }
}

test('A section’s text shows each ticket and arc it names as a chip with its state, as doc.html draws PA-D7', async ({ leadPage: page, lead }) => {
  const arc = await newArc(lead.web, 'Guest checkout')
  const receipt = await newTicket(lead.web, 'Send the receipt with the order number')
  const doc = await made(lead.web, { text: `## The problem\n\nA shopper stops at the sign-up step; ${arc} covers it.\n\n## Finding an order later\n\nA guest finds an order with its number. ${receipt} sends the receipt, and \`${receipt}\` in code stays as written.\n` })
  const [problem, later] = doc.sections
  const names = (want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc.key}?section=${later!.id}`), 200, 'doc.read section') as { names?: { name: string; state?: string }[] }).names ?? []
  const state = names.find((n) => n.name === receipt)?.state
  expect(state, 'doc.read gives the ticket’s state').toBeTruthy()

  await page.goto(`/w/PA/docs/${doc.key}`)
  const chip = section(page, later!.id).getByTestId('doc-name')
  await expect(chip).toHaveCount(1)
  await expect(chip).toContainText(receipt)
  // A ticket's state by its workflow's label (R31, R355), as the board names it.
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config') as { workflow?: { states?: { name: string; label?: string }[] } }
  const label = cfg.workflow?.states?.find((x) => x.name === state)?.label || state!
  expect(words(label), 'the chip says the state in words, not its key').not.toBe(state)
  await expect(chip).toContainText(words(label))
  await expect(chip).toHaveAttribute('href', `/t/${receipt}`)
  await expect(section(page, later!.id).locator('code')).toHaveText(receipt)
  await expect(section(page, problem!.id).getByTestId('doc-name')).toContainText(arc)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await chip.click()
  await expect(page).toHaveURL(new RegExp(`/t/${receipt}$`))
})

test('Linked here lists the arc whose Design row names the document, the decision whose Links name it, and each ticket linked to it; on a narrow screen it opens with the outline', async ({ leadPage: page, lead }) => {
  const arc = await newArc(lead.web, 'Guest checkout')
  const other = await newTicket(lead.web, 'Send the receipt with the order number')
  const doc = await made(lead.web, { text: TEXT, about: [arc] })
  await addLink(lead.web, other, { kind: 'relates-to', target: doc.key })
  // A look names the document by its address, on any host.
  const { key: asked } = await raise(lead.web, { looks: [{ url: `https://baton.example.org/w/PA/docs/${doc.key}`, label: 'The design', kind: 'design' }] })
  // A look at a section's address names that section (R351).
  const n = doc.sections.findIndex((o) => o.heading === 'What a guest sees') + 1
  const { key: atSection } = await raise(lead.web, { looks: [{ url: `https://baton.example.org/w/PA/docs/${doc.key}#${doc.sections[n - 1]!.id}`, label: 'The guest’s step', kind: 'design' }] })

  await page.goto(`/w/PA/docs/${doc.key}`)
  await expect(page.getByTestId('doc-section').first()).toBeVisible()
  const linked = page.getByTestId('doc-linked')
  if ((page.viewportSize()?.width ?? 1280) < 1000) {
    await expect(linked).toBeHidden()
    await page.getByTestId('doc-outline-row').click()
  }
  await expect(linked).toBeVisible()
  await expect(linked.getByText('Linked here', { exact: true })).toBeVisible()
  const rows = linked.getByRole('listitem')
  await expect(rows).toHaveCount(4)
  // The arc by its key and title, as doc.html writes "PA-40 Guest checkout" (R355).
  await expect(rows.nth(0).getByRole('link', { name: `${arc} Guest checkout` })).toHaveAttribute('href', `/t/${arc}`)
  await expect(rows.nth(0)).toContainText('The project’s Design row')
  const whole = rows.filter({ hasText: asked })
  await expect(whole).toContainText('Links: this document')
  await expect(whole.getByRole('link', { name: asked })).toHaveAttribute('href', `/d/${asked}`)
  await expect(rows.filter({ hasText: atSection })).toContainText(`Links: section ${n}`)
  await expect(rows.nth(3)).toContainText(other)
  await expect(rows.nth(3)).toContainText('Links to this document')
  await expect(rows.nth(3).getByRole('link', { name: other })).toHaveAttribute('href', `/t/${other}`)
})

test('Linked here says when its links could not be read, with Try again, never an empty list', async ({ leadPage: page, lead }) => {
  const arc = await newArc(lead.web, 'Guest checkout')
  const other = await newTicket(lead.web, 'Send the receipt with the order number')
  const doc = await made(lead.web, { text: TEXT, about: [arc] })
  await addLink(lead.web, other, { kind: 'relates-to', target: doc.key })
  const links = `**/v1/tickets/${doc.key}/links`
  await page.route(links, (route) =>
    route.fulfill({ status: 503, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'Unavailable', status: 503, code: 'internal', detail: 'The server is not answering.', fix: 'Try again.', retryable: true }) }),
  )

  await page.goto(`/w/PA/docs/${doc.key}`)
  await expect(page.getByTestId('doc-section').first()).toBeVisible()
  const linked = page.getByTestId('doc-linked')
  if ((page.viewportSize()?.width ?? 1280) < 1000) await page.getByTestId('doc-outline-row').click()
  await expect(linked).toBeVisible()
  const alert = linked.getByRole('alert')
  await expect(alert).toContainText('The links to this document could not be read.')
  const rows = linked.getByRole('listitem')
  await expect(rows).toHaveCount(1)
  await expect(rows.nth(0)).toContainText(arc)

  await page.unroute(links)
  await alert.getByRole('button', { name: 'Try again' }).click()
  await expect(alert).toHaveCount(0)
  await expect(rows).toHaveCount(2)
  await expect(rows.nth(1)).toContainText(other)
})

test('The outline marks the section on screen, and on a narrow screen its row names it', async ({ leadPage: page, lead }) => {
  const heads = ['The problem', 'What a guest sees', 'Finding an order later', 'What we leave out', 'Building it']
  const long = (h: string) => Array.from({ length: 8 }, (_, i) => `${h}, part ${i + 1}: a shopper without an account stops at the sign-up step, because checkout asks for a password before it takes payment.`).join('\n\n')
  const doc = await made(lead.web, { text: heads.map((h) => `## ${h}\n\n${long(h)}\n`).join('\n') })
  expect(doc.sections.map((x) => x.heading)).toEqual(heads)
  const link = (i: number) => page.getByTestId('doc-outline').locator(`a[href="#${doc.sections[i]!.id}"]`)
  const marked = page.getByTestId('doc-outline').locator('a[aria-current="true"]')
  const row = page.getByTestId('doc-outline-row')

  await page.goto(`/w/PA/docs/${doc.key}`)
  await expect(link(0)).toHaveAttribute('aria-current', 'true')
  await expect(row).toContainText('1 · The problem')
  await expect(row).toContainText('5 sections')
  await section(page, doc.sections[2]!.id).evaluate((e) => e.scrollIntoView())
  await expect(link(2)).toHaveAttribute('aria-current', 'true')
  await expect(marked).toHaveCount(1)
  await expect(row).toContainText('3 · Finding an order later')

  // A link to a section opens the document with that section marked.
  await page.goto('/w/PA/docs')
  await page.goto(`/w/PA/docs/${doc.key}#${doc.sections[3]!.id}`)
  await expect(link(3)).toHaveAttribute('aria-current', 'true')
  await expect(marked).toHaveCount(1)
  await expect(row).toContainText('4 · What we leave out')
})

test('The outline marks a short last section at the page’s end, and a section a link opened stays marked while a picture above it comes in', async ({ leadPage: page, lead }) => {
  const heads = ['The problem', 'What a guest sees', 'Finding an order later', 'What we leave out', 'Building it']
  const long = (h: string) => Array.from({ length: 8 }, (_, i) => `${h}, part ${i + 1}: a shopper without an account stops at the sign-up step, because checkout asks for a password before it takes payment.`).join('\n\n')
  const body = (pic?: string) => heads.map((h, i) => `## ${h}\n\n${i === 4 ? 'The payment step first, then the order page.' : long(h)}\n${pic && i === 2 ? `\n![The receipt email](attachment:${pic})\n` : ''}`).join('\n')
  const doc = await made(lead.web, { text: body() })
  const id = await attach(lead.web, doc.key, 'receipt-after.png', 'The receipt email.png')
  await ready(lead.web, doc.key, id)
  const saved = await lead.web.call('PUT', `/v1/workspaces/PA/docs/${doc.key}`, { text: body(id), expected_version: 1 })
  expect([200, 201], `doc.save: ${JSON.stringify(saved.body)}`).toContain(saved.status)
  const link = (i: number) => page.getByTestId('doc-outline').locator(`a[href="#${doc.sections[i]!.id}"]`)
  const marked = page.getByTestId('doc-outline').locator('a[aria-current="true"]')

  // At the page's end the last section is marked, though its top is low on the screen.
  await page.goto(`/w/PA/docs/${doc.key}`)
  await expect(link(0)).toHaveAttribute('aria-current', 'true')
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
  await expect(link(4)).toHaveAttribute('aria-current', 'true')
  await expect(marked).toHaveCount(1)
  await expect(page.getByTestId('doc-outline-row')).toContainText('5 · Building it')

  // The pictures' list comes after the jump, and the picture in the section above takes its place.
  let late = 0
  await page.route(`**/v1/tickets/${doc.key}/attachments`, async (route) => {
    await new Promise((r) => setTimeout(r, 1200))
    late++
    await route.continue()
  })
  await page.goto('/w/PA/docs')
  await page.goto(`/w/PA/docs/${doc.key}#${doc.sections[3]!.id}`)
  await expect(link(3)).toHaveAttribute('aria-current', 'true')
  await expect.poll(() => late, { message: 'the pictures’ list came' }).toBeGreaterThan(0)
  await expect(section(page, doc.sections[2]!.id).locator(`button[data-picture="${id}"] img`)).toBeAttached()
  await page.waitForTimeout(400)
  await expect(link(3)).toHaveAttribute('aria-current', 'true')
  await expect(marked).toHaveCount(1)
})

test('Typing @ in a new comment offers the workspace’s members, people and agents; the keys write the one chosen (R376)', async ({ leadPage: page, lead }) => {
  await humanOn(lead.web, 'PA', 'pat', 'member')
  await agentOn(lead.web, 'PA', 'build-agent', 'box-a', 'implementer')
  const doc = await newDoc(lead.web)
  await page.goto(`/w/PA/docs/${doc.key}`)
  const problem = doc.sections.find((s) => s.heading === 'The problem')!
  await section(page, problem.id).getByRole('button', { name: 'Comment' }).click()
  const text = section(page, problem.id).getByRole('textbox', { name: 'Comment' })
  await text.pressSequentially('Over to @')
  const offer = page.getByRole('listbox', { name: 'Members to mention' })
  await expect(offer.getByRole('option')).toHaveText([/@build-agent$/, /@pat$/])
  await text.pressSequentially('pa')
  await page.keyboard.press('Enter')
  await expect(text).toHaveValue('Over to @pat ')
})
