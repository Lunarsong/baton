// An entry's words on one line are plain text (BAT-91, R283), a question's
// own words first (R288): a question that starts with a fenced block reads
// as its question line, then the block's words, in You asked, in the
// addressee's Answer row and in the ticket's bar once answered; on its
// ticket the entry draws its Markdown whole, in the order written, and the
// page itself never scrolls sideways. A question ticket made from such a
// question is titled with its question line (R284, R288). The workspace a new ticket goes to is a
// field (BAT-92, R283, R284): from the Dashboard at All workspaces, with a
// workspace used last, New ticket and Ask show a Workspace select starting
// there, and from a workspace's board Ask's starts at that workspace, To
// taking the first focus; a change keeps what was written, and the ticket
// is made in the one chosen. A person with one workspace to file in sees
// neither select.
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import type { Lead } from './support/fixtures'
import { LOOKS, append, lookName, newTicket, setLook } from './support/ticket'

const LONG = 'Three levels: the summary row for each month, the line per order with its refunds and chargebacks, and the raw export the shop’s own report gives, which holds every column whether or not the accounts read it.'
const ASK = 'Which level should the accounts file start from?'
// The owner's shape: a fenced block of one long line of prose, a blank line, then the question.
const Q = ['```', LONG, '```', '', ASK].join('\n')
const PLAIN = `${ASK} ${LONG}`
const A = '**Start from** the `line per order` level: it keeps `may_approve` as its own column.'
const A_PLAIN = 'Start from the line per order level: it keeps may_approve as its own column.'

async function twoWorkspaces(lead: Lead) {
  const ws = want(await lead.web.call('GET', '/v1/workspaces?limit=200'), 200, 'workspace.list').workspaces ?? []
  if (!ws.some((w: { key: string }) => w.key === 'PB')) want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'lead' }), 201, 'workspace.create')
}

const answerSection = (page: Page) => page.locator('[data-testid="needs-section"][data-section="answer"]')

/** The Dashboard at All workspaces, You asked open. */
async function youAsked(page: Page) {
  await page.goto('/')
  const sec = answerSection(page)
  const fold = sec.getByTestId('needs-asked')
  await expect(fold).toBeVisible()
  if ((await fold.getAttribute('aria-expanded')) !== 'true') await fold.click()
  return sec
}

/** A row's key, then the question's plain words from their start, its own line first, whole or cut by the row's budget. */
async function plainRow(link: Locator, t: string) {
  await expect(link).toHaveText(new RegExp(`^${t}Which level should the accounts file start from\\? Three levels: the summary row`))
  const words = ((await link.textContent()) ?? '').slice(t.length).replace(/…$/, '')
  expect(PLAIN.startsWith(words), `"${words}" is the plain words' start`).toBe(true)
}

/** The page itself does not scroll sideways: its scrolling element is no wider than the window shows. */
async function noSideScroll(page: Page, where: string) {
  const w = await page.evaluate(() => ({ scroll: document.scrollingElement!.scrollWidth, client: document.scrollingElement!.clientWidth }))
  expect(w.scroll, `${where}: the page's scrollWidth ${w.scroll} against its width ${w.client}`).toBeLessThanOrEqual(w.client)
}

/** The workspace used last is PA: its board was shown, then the Dashboard at All workspaces. */
async function usedLastPA(page: Page) {
  await page.goto('/w/PA/board')
  await expect(page.getByTestId('quick-actions')).toBeVisible()
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
}

test('a question that starts with a fenced block reads plain, its question line first, in You asked, in the addressee’s Answer row, and in the ticket’s bar once answered', async ({ leadPage: page, lead, baton, context }) => {
  const ana = await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
  const t = await newTicket(lead.web, 'Export last month’s orders')
  const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'ana' } })

  const mine = (await youAsked(page)).locator(`li[data-object="${q}"]`)
  await plainRow(mine.getByTestId('needs-row-link'), t)
  await noSideScroll(page, 'Dashboard, You asked open')

  await context.addCookies([ana.browserCookie(baton.url)])
  await page.goto('/')
  const theirs = answerSection(page).locator(`li[data-object="${q}"]`)
  await plainRow(theirs.getByTestId('needs-row-link'), t)

  await append(ana, t, { type: 'answer', body: A, fields: { target: q } })
  await context.addCookies([lead.web.browserCookie(baton.url)])
  const answered = (await youAsked(page)).locator(`li[data-object="${q}"]`)
  await plainRow(answered.getByTestId('needs-row-link'), t)
  await expect(answered.getByTestId('needs-answer')).toHaveText(`ana’s answer:${A_PLAIN}`)

  await page.goto(`/t/${t}`)
  await expect(page.getByTestId('asked-bar-line')).toHaveText(/^“Which level should the accounts file start from\?” · /)
  // On its ticket the question draws its Markdown whole, in the order written: the fenced block is a code block before the question.
  const entry = page.locator(`#entry-${q}`)
  await expect(entry.locator('pre')).toContainText(LONG)
  await expect(entry).toContainText(new RegExp(`${LONG}[\\s\\S]*${ASK.replace('?', '\\?')}`))
  // Its long line scrolls in the block's own box; the page does not.
  await noSideScroll(page, 'the ticket')
})

test('New ticket from the Dashboard at All workspaces shows the Workspace select at the one used last; a change keeps the title and description, and the ticket is made there', async ({ leadPage: page, lead }) => {
  await twoWorkspaces(lead)
  await usedLastPA(page)
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-new').click()
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  const where = page.getByLabel('Workspace', { exact: true })
  await expect(where).toHaveValue('PA')
  await expect(where.locator('option[value="PB"]')).toHaveText('Project B (PB)')
  await page.getByLabel('Title').fill('Reconcile the refunds file')
  await page.getByLabel('Description (optional)').fill('The bank’s totals, line by line.')
  await where.selectOption('PB')
  await expect(page).toHaveURL(/\/w\/PB\/new$/)
  await expect(page.getByLabel('Workspace', { exact: true })).toHaveValue('PB')
  await expect(page.getByLabel('Title')).toHaveValue('Reconcile the refunds file')
  await expect(page.getByLabel('Description (optional)')).toHaveValue('The bank’s totals, line by line.')
  await page.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/t\/PB-\d+$/)
  await expect(page.getByTestId('ticket-title')).toHaveText('Reconcile the refunds file')
})

test('Ask from a board starts its Workspace select there, and from the Dashboard at All workspaces at the one used last, To first; the question ticket is made in the one chosen, titled with the question’s own line', async ({ leadPage: page, lead }) => {
  await twoWorkspaces(lead)
  await page.goto('/w/PB/board')
  await expect(page.getByTestId('quick-actions')).toBeVisible()
  await page.keyboard.press('q')
  let dlg = page.getByTestId('ask-dialog')
  await expect(dlg.getByLabel('Workspace', { exact: true })).toHaveValue('PB')
  await expect(dlg.getByLabel('To', { exact: true })).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(dlg).toBeHidden()

  await usedLastPA(page)
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-ask').click()
  dlg = page.getByTestId('ask-dialog')
  const where = dlg.getByLabel('Workspace', { exact: true })
  await expect(where).toHaveValue('PA')
  await expect(dlg.getByLabel('To', { exact: true })).toBeFocused()
  await where.selectOption('PB')
  await pickIn(dlg.getByTestId('ask-to'), 'any_human')
  await dlg.getByLabel('Question', { exact: true }).fill(Q)
  await dlg.getByTestId('ask-submit').click()
  await expect(page).toHaveURL(/\/t\/PB-\d+$/)
  await expect(page.getByTestId('ticket-title')).toHaveText(ASK)
})

test('a person with one workspace to file in sees no Workspace select on New ticket or Ask', async ({ leadPage: page, lead, baton, context }) => {
  const ana = await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
  await context.addCookies([ana.browserCookie(baton.url)])
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-new').click()
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  await expect(page.getByLabel('Title')).toBeVisible()
  await expect(page.getByLabel('Workspace', { exact: true })).toHaveCount(0)
  await page.goto('/')
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-ask').click()
  const dlg = page.getByTestId('ask-dialog')
  await expect(dlg.getByLabel('To', { exact: true })).toBeVisible()
  await expect(dlg.getByLabel('Workspace', { exact: true })).toHaveCount(0)
})

// The owner's pictures (R283), lead's view in Project A and Project B; with
// BATON_SCREENS only. Slate light at 1280 and 390; Graphite dark, You asked
// and New ticket at 1280.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`plain words and workspace field screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    const full = theme === 'slate-light'
    test.skip(!full && info.project.name !== 'desktop', 'Graphite dark at 1280 only')
    test.setTimeout(180_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(400)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    await twoWorkspaces(lead)
    const ana = await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
    const t = await newTicket(lead.web, 'Export last month’s orders')
    const q = await append(lead.web, t, { type: 'question', body: Q, fields: { addressee: 'ana' } })
    await setLook(lead, look, { page, path: '/w/PA/board' })
    await expect(page.getByTestId('quick-actions')).toBeVisible()

    const row = (await youAsked(page)).locator(`li[data-object="${q}"]`)
    await row.scrollIntoViewIfNeeded()
    await shot('01-you-asked-fenced-question')
    if (full) {
      await page.goto(`/t/${t}`)
      const entry = page.locator(`#entry-${q}`)
      await expect(entry.locator('pre')).toBeVisible()
      await entry.evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await shot('03-ticket-question-entry')
      const pre = await entry.locator('pre').evaluate((el) => ({ scrollWidth: el.scrollWidth, clientWidth: el.clientWidth, overflowX: getComputedStyle(el).overflowX, whiteSpace: getComputedStyle(el).whiteSpace }))
      writeFileSync(join(dir, '03-ticket-question-entry-pre.json'), `${JSON.stringify(pre)}\n`)
      await append(ana, t, { type: 'answer', body: A, fields: { target: q } })
      await page.goto(`/t/${t}`)
      await expect(page.getByTestId('asked-bar')).toBeVisible()
      await shot('02-ticket-bar-answered')
      if (info.project.name === 'desktop') {
        // For the coordinator: the question's own line first, the fenced block after it.
        const t2 = await newTicket(lead.web, 'Choose the accounts file’s level')
        const q2 = await append(lead.web, t2, { type: 'question', body: [ASK, '', '```', LONG, '```'].join('\n'), fields: { addressee: 'ana' } })
        const row2 = (await youAsked(page)).locator(`li[data-object="${q2}"]`)
        await row2.scrollIntoViewIfNeeded()
        await shot('04-you-asked-question-first')
      }
    }
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
    await page.getByTestId('quick-actions').click()
    await page.getByTestId('quick-new').click()
    await expect(page.getByLabel('Title')).toBeVisible()
    await shot('05-new-ticket-from-all-workspaces')
    if (!full) return
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
    await page.getByTestId('quick-actions').click()
    await page.getByTestId('quick-ask').click()
    await expect(page.getByTestId('ask-dialog')).toBeVisible()
    await shot('06-ask-from-all-workspaces')
    // R284: from a workspace's board, the select starts there and To has the focus.
    await page.goto('/w/PB/board')
    await expect(page.getByTestId('quick-actions')).toBeVisible()
    await page.getByTestId('quick-actions').click()
    await page.getByTestId('quick-ask').click()
    await expect(page.getByTestId('ask-dialog').getByLabel('To', { exact: true })).toBeFocused()
    await shot('06b-ask-from-a-board')
  })
}

// BAT-D74's pictures (R288), with BATON_SCREENS only: lead's view, Slate
// light, the Dashboard at All workspaces with You asked open, each in a fresh
// world where lead's only open question is unanswered and holds the same
// words written in one order or the other; a and b both read the question
// line first. The same ticket, the same addressee and the same scroll, so
// the two strips line up.
const OPTIONS = [
  { option: 'a', body: Q, says: 'the fenced block first, then the question' },
  { option: 'b', body: [ASK, '', '```', LONG, '```'].join('\n'), says: 'the question first, then the fenced block' },
]
for (const { option, body, says } of OPTIONS) {
  test(`decision picture ${option}: You asked holding lead's only open question, ${says}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    const dir = join(out!, 'decision')
    mkdirSync(dir, { recursive: true })
    await twoWorkspaces(lead)
    await humanOn(lead.web, 'PA', 'ana', 'member', ['implementer'])
    const t = await newTicket(lead.web, 'Export last month’s orders')
    const q = await append(lead.web, t, { type: 'question', body, fields: { addressee: 'ana' } })
    await setLook(lead, LOOKS.find((l) => lookName(l) === 'slate-light')!, { page, path: '/w/PA/board' })
    const sec = await youAsked(page)
    await expect(sec.getByTestId('needs-asked-row')).toHaveCount(1)
    await expect(sec.locator(`li[data-object="${q}"]`)).toBeVisible()
    // The fold 120 pixels from the window's top, in both worlds alike.
    await sec.getByTestId('needs-asked').evaluate((el) => window.scrollTo({ top: Math.max(0, el.getBoundingClientRect().top + window.scrollY - 120), behavior: 'instant' }))
    await page.waitForTimeout(400)
    await page.screenshot({ path: join(dir, `07-${option}-you-asked-${info.project.name}.png`) })
  })
}
