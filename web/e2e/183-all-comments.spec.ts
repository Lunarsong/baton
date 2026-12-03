// All comments (design-docs plan, section 6; doc.html's All comments panel,
// design-docs-phone.html's sheet; BAT-D47): the document's head holds All
// comments with its count of open threads. It opens every open thread, by
// section in the document's order, each group saying which section it is
// on: a column on the right in place of the margin's threads on a wide
// screen, under the text below 1,100 pixels, and a sheet on a phone. Reply
// and Resolve work there as beside a section, and choosing a thread marks
// its section in the text and scrolls to it. Its Resolved tab waits for
// doc.comments (R343, B1e).
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'

const TEXT = '# Guest checkout\n\nPay with an email address alone.\n\n## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## What a guest sees\n\nThe payment step offers Continue as a guest beside sign-in.\n\n## What we leave out\n\n- A hidden account per email.\n'

async function newDoc(web: WebClient): Promise<{ key: string; sections: { id: string; heading: string }[] }> {
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: TEXT })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const key = (r.body as { doc: string }).doc
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { outline: { id: string; heading: string }[] }
  return { key, sections: read.outline }
}

async function comment(web: WebClient, key: string, section: string, body: string, reply_to?: string): Promise<string> {
  return (want(await web.call('POST', `/v1/workspaces/PA/docs/${key}/comments`, { section, body, reply_to }), 201, 'doc.comment') as { id: string }).id
}

async function box(l: Locator) {
  const b = await l.boundingBox()
  expect(b, 'on screen').not.toBeNull()
  return b!
}

/** A document with three open threads on two sections, one with a reply. */
async function seeded(web: WebClient) {
  const doc = await newDoc(web)
  const guest = doc.sections.find((s) => s.heading === 'What a guest sees')!
  const leave = doc.sections.find((s) => s.heading === 'What we leave out')!
  const first = await comment(web, doc.key, guest.id, 'Should the email field come before the card?')
  await comment(web, doc.key, guest.id, 'People type the card last.', first)
  const second = await comment(web, doc.key, guest.id, 'Which address sends the receipt?')
  const third = await comment(web, doc.key, leave.id, 'Should a guest’s orders join an account made later?')
  return { doc, guest, leave, first, second, third }
}

function panelOf(page: Page, phone: boolean): Locator {
  return phone ? page.getByRole('dialog', { name: 'All comments' }) : page.getByRole('complementary', { name: 'All comments' })
}

test('All comments opens every open thread by section; Reply and Resolve work there, and choosing one marks its section', async ({ leadPage: page, lead }) => {
  const w = await seeded(lead.web)
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  await page.goto(`/w/PA/docs/${w.doc.key}`)
  const open = page.getByRole('button', { name: 'All comments, 3 open' })
  await expect(open).toBeVisible()
  await expect(open).toHaveAttribute('aria-expanded', 'false')
  await open.click()
  await expect(open).toHaveAttribute('aria-expanded', 'true')
  const panel = panelOf(page, phone)
  await expect(panel).toBeVisible()
  await expect(panel.getByRole('tab', { name: /Open\s*3/ })).toHaveAttribute('aria-selected', 'true')

  // Every open thread, grouped by section in the document's order.
  await expect(panel.getByTestId('doc-on-section')).toHaveText([/^On \d+ · What a guest sees$/, /^On \d+ · What we leave out$/])
  const threads = panel.getByTestId('doc-thread')
  await expect(threads).toHaveCount(3)
  await expect(threads.nth(0)).toContainText('Should the email field come before the card?')
  await expect(threads.nth(0)).toContainText('People type the card last.')
  await expect(threads.nth(2)).toContainText('Should a guest’s orders join an account made later?')

  if (!phone) {
    // In place of the margin's threads: a column right of the text.
    const sections = page.getByTestId('doc-section')
    await expect(sections.getByTestId('doc-thread')).toHaveCount(0)
    const text = await box(page.locator(`[data-testid="doc-section"][data-section="${w.guest.id}"] [data-testid="doc-prose"]`))
    expect((await box(panel)).x, 'the panel sits right of the text').toBeGreaterThanOrEqual(text.x + text.width)
  } else {
    expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(false)
  }
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // A reply joins the thread, in the panel.
  const one = panel.locator(`[data-testid="doc-thread"][data-comment="${w.second}"]`)
  await one.getByRole('button', { name: 'Reply' }).click()
  await one.getByRole('textbox', { name: /Reply/ }).fill('The shop’s own address.')
  await one.getByRole('button', { name: 'Send reply' }).click()
  await expect(one.getByTestId('doc-comment')).toHaveCount(2)
  await expect(one).toContainText('The shop’s own address.')

  // Resolve closes it where it is, saying who; the count drops.
  await one.getByRole('button', { name: 'Resolve' }).click()
  await expect(one).toContainText('Resolved by lead')
  await expect(page.getByRole('button', { name: 'All comments, 2 open' })).toBeVisible()
  // The counts and the threads shown agree: the head, the Open tab, the meta
  // line and the panel's open threads say 2; the one resolved stays in
  // place, marked resolved.
  await expect(panel.getByRole('tab', { name: /Open\s*2/ })).toBeVisible()
  // A phone's meta line folds to one with no counts (design-docs-phone.html).
  if (!phone) await expect(page.getByTestId('doc-meta')).toContainText('2 open comments')
  await expect(panel.locator('[data-testid="doc-thread"][data-state="open"]')).toHaveCount(2)
  await expect(panel.locator('[data-testid="doc-thread"][data-state="resolved"]')).toHaveCount(1)

  // Choosing a thread marks its section in the text and scrolls to it.
  const leave = page.locator(`[data-testid="doc-section"][data-section="${w.leave.id}"]`)
  await panel.getByRole('link', { name: /What we leave out/ }).click()
  if (phone) await expect(panel).toBeHidden()
  await expect(leave).toHaveAttribute('data-marked', 'true')
  await expect(leave.getByRole('heading', { level: 2 })).toBeInViewport()
})

test('Below 1,100 pixels the panel goes under the text, and closing it brings the threads back beside @desktop', async ({ leadPage: page, lead }) => {
  const w = await seeded(lead.web)
  await page.goto(`/w/PA/docs/${w.doc.key}`)
  await page.getByRole('button', { name: 'All comments, 3 open' }).click()
  const panel = panelOf(page, false)
  await expect(panel).toBeVisible()
  // Closed from the keyboard, focus goes back to the head's All comments.
  await page.getByRole('button', { name: 'Close All comments' }).focus()
  await page.keyboard.press('Enter')
  await expect(panel).toBeHidden()
  await expect(page.getByRole('button', { name: 'All comments, 3 open' })).toBeFocused()
  await expect(page.locator(`[data-testid="doc-section"][data-section="${w.guest.id}"]`).getByTestId('doc-thread')).toHaveCount(2)

  // Below 1,100 pixels comments sit under each section, and the choice hides.
  await page.setViewportSize({ width: 1050, height: 800 })
  await expect(page.getByTestId('doc-comment-mode')).toBeHidden()
  await page.getByRole('button', { name: 'All comments, 3 open' }).click()
  const sections = await box(page.locator('[data-testid="doc-section"]').last())
  expect((await box(panel)).y, 'the panel sits under the text').toBeGreaterThanOrEqual(sections.y + sections.height)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})

test('Resolved lists the threads resolved before, with who resolved each and Reopen; a thread resolved here stays in place and joins it', async ({ leadPage: page, lead }) => {
  const w = await seeded(lead.web)
  const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
  const r = await dev.call('POST', `/v1/workspaces/PA/docs/${w.doc.key}/comments/${w.third}/resolve`, {})
  expect(r.status, `doc.comment_resolve: ${JSON.stringify(r.body)}`).toBe(200)
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  const sec = (id: string) => page.locator(`[data-testid="doc-section"][data-section="${id}"]`)

  await page.goto(`/w/PA/docs/${w.doc.key}`)
  // The section says it has a resolved comment; open threads offer Resolve, never Reopen.
  await expect(sec(w.leave.id).getByTestId('doc-resolved-here')).toHaveText('1 resolved comment')
  await expect(sec(w.leave.id).getByTestId('doc-thread')).toHaveCount(0)
  await expect(sec(w.guest.id).getByTestId('doc-thread')).toHaveCount(2)
  await expect(sec(w.guest.id).getByRole('button', { name: 'Resolve' })).toHaveCount(2)
  await expect(page.getByRole('button', { name: 'Reopen' })).toHaveCount(0)

  await page.getByRole('button', { name: 'All comments, 2 open' }).click()
  const panel = panelOf(page, phone)
  await expect(panel.getByRole('tab', { name: 'Open 2' })).toHaveAttribute('aria-selected', 'true')
  await expect(panel.getByTestId('doc-thread')).toHaveCount(2)
  await expect(panel.getByRole('button', { name: 'Reopen' })).toHaveCount(0)
  await panel.getByRole('tab', { name: 'Resolved 1' }).click()
  const listed = panel.getByTestId('doc-thread')
  await expect(listed).toHaveCount(1)
  await expect(listed).toHaveAttribute('data-state', 'resolved')
  await expect(listed).toContainText('Should a guest’s orders join an account made later?')
  await expect(listed.getByTestId('doc-resolved-by')).toHaveText(/^Resolved by dev-2, \S/)
  await expect(listed.getByRole('button', { name: 'Resolve' })).toHaveCount(0)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Reopen: the thread leaves Resolved and is open again, in its section too.
  await listed.getByRole('button', { name: 'Reopen' }).click()
  await expect(panel.getByRole('tab', { name: 'Resolved 0' })).toBeVisible()
  // The thread left the list: focus moves to the Resolved tab, never to the page's body.
  await expect(panel.getByRole('tab', { name: 'Resolved 0' })).toBeFocused()
  await expect(panel.getByText('No resolved comments.')).toBeVisible()
  await panel.getByRole('tab', { name: 'Open 3' }).click()
  await expect(panel.getByTestId('doc-thread')).toHaveCount(3)
  await expect(sec(w.leave.id).getByTestId('doc-resolved-here')).toHaveCount(0)

  // Resolved here: the thread stays in place, says who resolved it, offers Reopen, and Resolved lists it.
  const second = panel.locator(`[data-testid="doc-thread"][data-comment="${w.second}"]`)
  await second.getByRole('button', { name: 'Resolve' }).click()
  await expect(second).toHaveAttribute('data-state', 'resolved')
  await expect(second.getByTestId('doc-resolved-by')).toHaveText('Resolved by lead, just now')
  await expect(second.getByRole('button', { name: 'Reopen' })).toBeFocused()
  await panel.getByRole('tab', { name: 'Resolved 1' }).click()
  await expect(panel.getByTestId('doc-thread')).toHaveCount(1)
  await expect(panel.getByTestId('doc-thread')).toHaveAttribute('data-comment', w.second)
})

test('A link to a comment past its section’s first ten opens the document at that comment', async ({ leadPage: page, lead }) => {
  const doc = await newDoc(lead.web)
  const guest = doc.sections.find((s) => s.heading === 'What a guest sees')!
  const ids: string[] = []
  for (let i = 1; i <= 11; i++) ids.push(await comment(lead.web, doc.key, guest.id, `Question ${i} about the payment step.`))
  const read = JSON.stringify(want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc.key}?section=${guest.id}`), 200, 'doc.read section'))
  const past = ids.filter((id) => !read.includes(id))
  expect(past, 'doc.read lists ten of the eleven').toHaveLength(1)

  await page.goto(`/w/PA/docs/${doc.key}#comment-${past[0]}`)
  const c = page.locator(`[data-testid="doc-comment"][data-comment="${past[0]}"]`)
  await expect(c).toBeInViewport()
  await expect(c).toHaveAttribute('data-current', 'true')
  await expect(c).toContainText(`Question ${ids.indexOf(past[0]!) + 1} about the payment step.`)
  await expect(page.locator(`[data-testid="doc-section"][data-section="${guest.id}"]`).getByTestId('doc-thread')).toHaveCount(11)

  // Resolved before the visit: the link shows it resolved in place, and Reopen opens it.
  want(await lead.web.call('POST', `/v1/workspaces/PA/docs/${doc.key}/comments/${past[0]}/resolve`, {}), 200, 'doc.comment.resolve')
  await page.reload()
  const t = page.locator(`[data-testid="doc-thread"][data-comment="${past[0]}"]`)
  await expect(t).toHaveAttribute('data-state', 'resolved')
  await t.getByRole('button', { name: 'Reopen' }).click()
  await expect(t).toHaveAttribute('data-state', 'open')
  await expect(t.getByRole('button', { name: 'Resolve' })).toBeFocused()
})

const LONG = 'A shopper without an account stops at the sign-up step, and the page asks for an email, a password and a name before anything else. '.repeat(6)

// Under load a frame can come before the render that draws the thread: here every frame does, and the page still scrolls to the comment.
test('A link to a comment past its section’s first ten scrolls to it when a frame comes before the render', async ({ leadPage: page, lead }) => {
  await page.addInitScript(() => {
    window.requestAnimationFrame = (cb: FrameRequestCallback) => {
      queueMicrotask(() => cb(performance.now()))
      return 0
    }
  })
  const r = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: `## The problem\n\n${LONG}\n\n## Why they stop\n\n${LONG}\n\n## What a guest sees\n\nThe payment step, then the receipt.\n` }), 201, 'doc.create') as { doc: string }
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${r.doc}`), 200, 'doc.read') as { outline: { id: string; heading: string }[] }
  const guest = read.outline.find((s) => s.heading === 'What a guest sees')!.id
  const ids: string[] = []
  for (let i = 1; i <= 11; i++) ids.push(await comment(lead.web, r.doc, guest, `Question ${i} about the payment step.`))
  const sec = JSON.stringify(want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${r.doc}?section=${guest}`), 200, 'doc.read section'))
  const past = ids.filter((id) => !sec.includes(id))
  expect(past, 'doc.read lists ten of the eleven').toHaveLength(1)
  await page.goto(`/w/PA/docs/${r.doc}#comment-${past[0]}`)
  const c = page.locator(`[data-testid="doc-comment"][data-comment="${past[0]}"]`)
  await expect(c).toHaveAttribute('data-current', 'true')
  await expect(c).toBeInViewport()
})

test('Resolve after another person resolved the thread says so and shows the thread as it is now', async ({ leadPage: page, lead }) => {
  const w = await seeded(lead.web)
  const dev = await humanOn(lead.web, 'PA', 'dev-2', 'member')
  await page.goto(`/w/PA/docs/${w.doc.key}`)
  const sec = page.locator(`[data-testid="doc-section"][data-section="${w.leave.id}"]`)
  const t = sec.locator(`[data-testid="doc-thread"][data-comment="${w.third}"]`)
  await expect(t).toHaveAttribute('data-state', 'open')
  want(await dev.call('POST', `/v1/workspaces/PA/docs/${w.doc.key}/comments/${w.third}/resolve`, {}), 200, 'doc.comment.resolve')
  await t.getByRole('button', { name: 'Resolve' }).click()
  await expect(page.getByTestId('doc-error')).toContainText('resolved already')
  await expect(t).toHaveCount(0)
  await expect(sec.getByTestId('doc-resolved-here')).toHaveText('1 resolved comment')
})

test('A failed read of the resolved comments says so, the Resolved tab claims no count, and Try again reads them', async ({ leadPage: page, lead }) => {
  const w = await seeded(lead.web)
  want(await lead.web.call('POST', `/v1/workspaces/PA/docs/${w.doc.key}/comments/${w.third}/resolve`, {}), 200, 'doc.comment.resolve')
  const failing = (u: URL) => u.pathname.endsWith('/comments') && u.searchParams.get('state') === 'resolved'
  await page.route(failing, (r) => r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Internal error', status: 500 }) }))
  await page.goto(`/w/PA/docs/${w.doc.key}`)
  await page.getByRole('button', { name: 'All comments, 2 open' }).click()
  const panel = panelOf(page, (page.viewportSize()?.width ?? 1280) < 700)
  await panel.getByRole('tab', { name: 'Resolved', exact: true }).click()
  await expect(panel.getByText('The resolved comments could not be read.')).toBeVisible()
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await page.unroute(failing)
  await panel.getByRole('button', { name: 'Try again' }).click()
  await expect(panel.getByRole('tab', { name: 'Resolved 1' })).toHaveAttribute('aria-selected', 'true')
  await expect(panel.getByTestId('doc-thread')).toHaveAttribute('data-comment', w.third)
  await expect(panel.getByText('The resolved comments could not be read.')).toHaveCount(0)
})

test('A link to a comment that is not in the document, or whose thread cannot be read, says so', async ({ leadPage: page, lead }) => {
  const w = await seeded(lead.web)
  const other = await newDoc(lead.web)
  const elsewhere = await comment(lead.web, other.key, other.sections[0]!.id, 'A comment on another document.')
  await page.goto(`/w/PA/docs/${w.doc.key}#comment-${elsewhere}`)
  await expect(page.getByTestId('doc-error')).toHaveText('The comment this link points to is not in this document.')

  await page.route((u) => u.pathname.endsWith('/comments') && u.searchParams.has('thread'), (r) => r.fulfill({ status: 500, contentType: 'application/problem+json', body: JSON.stringify({ title: 'Internal error', status: 500 }) }))
  await page.reload()
  await expect(page.getByTestId('doc-error')).toContainText('Opening the linked comment:')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})

test('A viewer reads every thread in All comments and answers none', async ({ lead, baton, browser }, info) => {
  const w = await seeded(lead.web)
  const viewer = await humanOn(lead.web, 'PA', 'pat', 'viewer')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([viewer.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto(`/w/PA/docs/${w.doc.key}`)
  await page.getByRole('button', { name: 'All comments, 3 open' }).click()
  const panel = panelOf(page, (page.viewportSize()?.width ?? 1280) < 700)
  await expect(panel.getByTestId('doc-thread')).toHaveCount(3)
  await expect(panel.getByRole('button', { name: /^(Reply|Resolve|Reopen)$/ })).toHaveCount(0)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await ctx.close()
})
