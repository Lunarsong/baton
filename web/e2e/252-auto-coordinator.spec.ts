// Playwright spec 252-auto-coordinator (BAT-225 step 2): when the board is
// not sure and an agent holds the coordinator role, New ticket's line says
// the coordinator will be asked; Create asks it. The ticket's line says
// "Not sure who fits (best match impl-2, 1 similar ticket) · Waiting for
// the coordinator to assign it · plan-1", and the question in its activity
// is captioned "asked automatically". Once plan-1 assigns impl-2 and
// answers, the line says "Assigned to impl-2 by plan-1", its answer
// linked, and each press of the link goes to it; with the answer older
// than the entries loaded, the link is "the request", reached in the
// older pages. Each handle on the line stays whole, never broken after its
// hyphen at a phone's width, and the line keeps within the page. Graphite
// dark and light, axe on the form, the line and the question.
//
// W2_SHOTS names a folder for the pictures beside the design's
// assign-tkt-C (w2-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { assignWorld } from './support/assign'
import { expect, test } from './support/fixtures'
import { assign } from './support/needs'
import { append, appendAll, setLook, type Theme } from './support/ticket'

const shots = process.env.W2_SHOTS
const TITLE = 'Gift card balance is wrong after a partial refund'
// A goal that matches one ticket impl-2 worked on: the board is not sure.
const UNSURE_GOAL = 'The gift card balance is right after a partial refund.'
const WAITING = 'Not sure who fits (best match impl-2, 1 similar ticket) · Waiting for the coordinator to assign it · plan-1'

/**
 * The handles a line names that a narrow screen broke across two lines:
 * each one's text, as a range, lies on one line box. Also whether the line
 * runs past the page's width.
 */
async function brokenHandles(line: Locator, handles: string[]): Promise<{ broken: string[]; overflows: boolean }> {
  return line.evaluate((el, hs) => {
    const broken: string[] = []
    for (const h of hs) {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
      for (let n = walker.nextNode(); n; n = walker.nextNode()) {
        const at = (n.textContent ?? '').indexOf(h)
        if (at < 0) continue
        const r = document.createRange()
        r.setStart(n, at)
        r.setEnd(n, at + h.length)
        if (new Set(Array.from(r.getClientRects(), (b) => Math.round(b.top))).size > 1) broken.push(h)
      }
    }
    return { broken, overflows: el.getBoundingClientRect().right > document.documentElement.clientWidth }
  }, handles)
}

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const at = `${test.info().project.name}-${page.viewportSize()!.width}`
  await page.screenshot({ path: join(shots, `w2-${name}-${at}.png`), animations: 'disabled' })
}

async function axe(page: Page, where: string) {
  expect((await new AxeBuilder({ page }).include(where).analyze()).violations).toEqual([])
}

test('not sure with a coordinator: the preview says it will be asked, the ticket waits for plan-1, and its assignment and answer show on the line @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await assignWorld(lead.web)
  const form = page.getByTestId('new-ticket')
  const picker = form.getByTestId('new-assignees')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/w/PA/new' })
    await form.getByLabel('Type').selectOption('bug')
    await form.getByLabel('Title').fill(TITLE)
    await form.getByLabel(/^Goal/).fill(UNSURE_GOAL)
    await expect(picker.locator('[id$="-hint"]')).toHaveText(
      'Automatic: nobody yet. The board is not sure (best match impl-2, 1 similar ticket). The coordinator, plan-1, will be asked to assign it.',
    )
    await axe(page, '[data-testid="new-ticket"]')
  }
  await form.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const key = /\/t\/(PA-\d+)$/.exec(page.url())![1]
  const t = want(await lead.web.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket
  expect([t.assign_request?.to, t.assign_request?.state]).toEqual(['role:coordinator', 'open'])

  // Waiting for plan-1, whose session is live; the question captioned.
  const line = page.getByTestId('auto-assigned')
  const question = page.locator(`[data-entry="${t.assign_request.entry}"]`)
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    await expect(line).toHaveText(WAITING)
    await expect(line).toHaveAttribute('data-request', 'open')
    await expect(question.getByTestId('entry-to')).toHaveText('to role:coordinator')
    await expect(question.getByTestId('entry-asked-auto')).toHaveText('asked automatically')
    await axe(page, '[data-testid="auto-assigned"]')
    await axe(page, `[data-entry="${t.assign_request.entry}"]`)
    expect(await brokenHandles(line, ['impl-2', 'plan-1'])).toEqual({ broken: [], overflows: false })
    if (theme === 'dark') {
      await shot(page, 'tkt')
      await question.scrollIntoViewIfNeeded()
      await shot(page, 'tkt-question')
    }
  }

  // plan-1 assigns impl-2, which withdraws the request, then answers it.
  await assign(w.plan.session, key, ['impl-2'])
  const answer = await append(w.plan.session, key, { type: 'answer', body: 'impl-2: it worked on the gift card balance tickets.', fields: { target: t.assign_request.entry } })
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    await expect(line).toHaveText('Assigned to impl-2 by plan-1 · its answer')
    await expect(line).toHaveAttribute('data-request', 'assigned')
    await expect(question.getByTestId('entry-asked-auto')).toHaveText('asked automatically')
    await axe(page, '[data-testid="auto-assigned"]')
    expect(await brokenHandles(line, ['impl-2', 'plan-1'])).toEqual({ broken: [], overflows: false })
    if (theme === 'dark') await shot(page, 'tkt-assigned')
  }
  const link = line.getByTestId('auto-answer')
  await expect(link).toHaveAccessibleName("the coordinator's answer")
  await link.click()
  await expect(page).toHaveURL(new RegExp(`#entry-${answer}$`))
  await expect(page.locator(`[data-item="${answer}"]`)).toBeFocused()
  // A second press of the same link goes to the answer again.
  await link.click()
  await expect(page.locator(`[data-item="${answer}"]`)).toBeFocused()

  // With the answer older than the entries loaded, the line links the
  // request itself, which the stream reaches in its older pages; the
  // answer is then loaded and linked.
  await appendAll(w.plan.session, key, Array.from({ length: 21 }, (_, i) => ({ type: 'note', body: `Export check ${i + 1}: the balance is right.` })))
  await page.goto(`/t/${key}`)
  await expect(line).toHaveText('Assigned to impl-2 by plan-1 · the request')
  await shot(page, 'tkt-request')
  await link.click()
  await expect(page).toHaveURL(new RegExp(`#entry-${t.assign_request.entry}$`))
  await expect(page.locator(`[data-item="${t.assign_request.entry}"]`)).toBeFocused()
  await expect(line).toHaveText('Assigned to impl-2 by plan-1 · its answer')
})

// A coordinator's handle of the longest length (40 characters), in wide letters.
const LONG = 'mwmwmwmwmw-mwmwmwmwmw-mwmwmwmwmw-mwmwmww'

/**
 * Where the handles on a line lie: the short ones broken across lines, the
 * right edge of every handle's text, a punctuation mark after a handle that
 * fell to the next line, and the page's widths.
 */
async function handleBoxes(line: Locator, short: string[], long: string) {
  return line.evaluate(
    (el, [short, long]) => {
      const broken: string[] = []
      const strays: string[] = []
      let right = 0
      for (const h of [...short, long]) {
        const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
        for (let n = walker.nextNode(); n; n = walker.nextNode()) {
          const at = (n.textContent ?? '').indexOf(h)
          if (at < 0) continue
          const r = document.createRange()
          r.setStart(n, at)
          r.setEnd(n, at + h.length)
          const rects = Array.from(r.getClientRects())
          right = Math.max(right, ...rects.map((b) => b.right))
          if (h !== long && new Set(rects.map((b) => Math.round(b.top))).size > 1) broken.push(h)
          // The mark right after the handle, in this text node or the next one.
          let next: Text | null = n as Text
          let off = at + h.length
          if (off >= (n.textContent ?? '').length) {
            const w2 = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
            w2.currentNode = n
            next = w2.nextNode() as Text | null
            off = 0
          }
          const ch = next?.textContent?.[off]
          if (next && ch && /[,.;:)]/.test(ch)) {
            const m = document.createRange()
            m.setStart(next, off)
            m.setEnd(next, off + 1)
            const last = rects[rects.length - 1]
            if (Math.round(m.getBoundingClientRect().top) !== Math.round(last.top)) strays.push(`${h}${ch}`)
          }
        }
      }
      return { broken, strays, right: Math.round(right), page: document.documentElement.clientWidth, scroll: document.documentElement.scrollWidth }
    },
    [short, long] as [string[], string],
  )
}

for (const width of [320, 390]) {
  test.describe(`at ${width}`, () => {
    test.use({ viewport: { width, height: 800 } })
    test(`a handle wider than the line wraps inside the page at ${width}; the short ones stay whole @webkit`, async ({ leadPage: page, lead }) => {
      test.setTimeout(150_000)
      await assignWorld(lead.web)
      const wide = await agentOn(lead.web, 'PA', LONG, 'box-l', 'coordinator')
      const r = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: TITLE, type: 'bug', summary: { goal: UNSURE_GOAL }, assign: 'auto' }), 201, 'ticket.create')
      const key: string = r.ticket.key
      await assign(wide.session, key, ['impl-2'])
      await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: `/t/${key}` })
      const line = page.getByTestId('auto-assigned')
      await expect(line).toHaveAttribute('data-request', 'assigned')
      await expect(line).toContainText(`Assigned to impl-2 by ${LONG}`)
      const at = await handleBoxes(line, ['impl-2'], LONG)
      expect(at.right, JSON.stringify(at)).toBeLessThanOrEqual(at.page)
      expect(at).toMatchObject({ broken: [], strays: [], scroll: at.page })
      await shot(page, 'tkt-long-handle')
    })
  })
}
