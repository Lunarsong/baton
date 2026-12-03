// The composer starts as an answer when a question to the writer is open
// (R209 item 1; replies-compose.html view 2, replies-phone.html view 2):
// the type reads Answer, the bar names the question, Post reads Answer,
// and the posted entry reads "Answer to impl-2’s question of 13:02". Post
// as a note instead switches all three, and the note leaves the question
// open.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { LOOKS, append, lookName, newTicket, setLook } from './support/ticket'

const ASK = 'Run scripts/export.sh for October and tell me when it is done. It needs the production read key, which I do not hold.'

// impl-2 asks lead; lead asks impl-2 how; impl-2 says.
async function scene(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const q = await append(impl.session, t, { type: 'question', body: ASK, fields: { addressee: 'lead' } })
  const mine = await append(lead.web, t, { type: 'question', body: 'What is the exact command?', fields: { addressee: 'impl-2' } })
  await append(impl.session, t, { type: 'note', body: 'From the repository’s root: `scripts/export.sh --month 2026-10`. It takes about ten minutes.' })
  return { t, q, mine }
}

const composerText = (page: Page) => page.getByRole('textbox', { name: 'New entry' })
const typeSelect = (page: Page) => page.getByTestId('composer-inline').locator('select[name="type"]')
const entry = (page: Page, id: string) => page.locator(`[data-testid="entry"][data-entry="${id}"]`)

async function post(page: Page): Promise<string> {
  const res = page.waitForResponse((r) => r.request().method() === 'POST' && /\/v1\/tickets\/[^/]+\/entries$/.test(new URL(r.url()).pathname))
  await page.getByTestId('composer-add').click()
  return (await (await res).json()).entry.id
}

test('the composer starts as an answer to impl-2’s question, and the posted entry reads as its answer', async ({ leadPage: page, lead }) => {
  const { t, q, mine } = await scene(lead)
  await page.goto(`/t/${t}`)
  await expect(typeSelect(page)).toHaveValue('answer')
  const to = page.locator('select[name="target"]')
  await expect(to).toHaveValue(q)
  await expect(to.locator('option:checked')).toHaveText(/^impl-2’s question of \d\d:\d\d$/)
  await expect(page.getByTestId('composer-add')).toHaveText('Answer')
  await composerText(page).click()
  await expect(page.getByTestId('composer-question').locator('b')).toHaveText(/^Answers impl-2’s question of \d\d:\d\d:$/)
  await expect(page.getByTestId('composer-question')).toContainText('Run scripts/export.sh for October')
  await composerText(page).fill('Done.')
  const id = await post(page)
  const posted = entry(page, id)
  await expect(posted.getByTestId('entry-type')).toHaveText('Answer')
  await expect(posted.getByTestId('entry-answer-to')).toHaveText(/^to impl-2’s question of \d\d:\d\d$/)
  // lead's own question to impl-2 is not lead's to answer: the composer is a note again.
  await expect(typeSelect(page)).toHaveValue('note')
  await expect(page.getByTestId('composer-add')).toHaveText('Post')
  await expect(page.locator(`#entry-${mine}`)).toHaveAttribute('data-state', 'open')
  await expect(page.locator(`#entry-${q}`)).toHaveAttribute('data-state', 'answered')
})

test('Post as a note instead switches the type, the bar and Post at once; the note leaves the question open', async ({ leadPage: page, lead }) => {
  const { t, q } = await scene(lead)
  await page.goto(`/t/${t}`)
  await composerText(page).click()
  await page.getByTestId('composer-question-switch').click()
  await expect(typeSelect(page)).toHaveValue('note')
  await expect(page.locator('select[name="target"]')).toHaveCount(0)
  await expect(page.getByTestId('composer-add')).toHaveText('Post note')
  await expect(page.getByTestId('composer-question').locator('b')).toHaveText(/^impl-2 asked you at \d\d:\d\d:$/)
  await expect(page.getByTestId('composer-question-switch')).toHaveText('Post as its answer instead')
  await composerText(page).fill('Done.')
  const id = await post(page)
  await expect(entry(page, id).getByTestId('entry-type')).toHaveText('Note')
  await expect(page.locator(`#entry-${q}`)).toHaveAttribute('data-state', 'open')
  // The question is still open: the next entry starts as its answer again.
  await expect(typeSelect(page)).toHaveValue('answer')
  await expect(page.getByTestId('composer-add')).toHaveText('Answer')
})

test('the board’s quick view starts as the answer too, and posts it', async ({ leadPage: page, lead }) => {
  const { t, q } = await scene(lead)
  await page.goto(`/w/PA/board?peek=${t}`)
  const peek = page.getByTestId('ticket-peek')
  const type = peek.getByTestId('composer-inline').locator('select[name="type"]')
  await expect(type).toHaveValue('answer')
  const to = peek.locator('select[name="target"]')
  await expect(to).toHaveValue(q)
  await expect(to.locator('option:checked')).toHaveText(/^impl-2’s question of \d\d:\d\d$/)
  await expect(peek.getByTestId('composer-add')).toHaveText('Answer')
  await peek.getByRole('textbox', { name: 'New entry' }).click()
  await expect(peek.getByTestId('composer-question').locator('b')).toHaveText(/^Answers impl-2’s question of \d\d:\d\d:$/)
  await peek.getByRole('textbox', { name: 'New entry' }).fill('Done.')
  const res = page.waitForResponse((r) => r.request().method() === 'POST' && /\/v1\/tickets\/[^/]+\/entries$/.test(new URL(r.url()).pathname))
  await peek.getByTestId('composer-add').click()
  const sent = await res
  expect(sent.request().postDataJSON()).toMatchObject({ type: 'answer', fields: { target: q } })
  const body = (await sent.json()) as { entry: { type: string; question_state?: string } }
  expect(body.entry.type).toBe('answer')
  expect(body.entry.question_state).toBe('answered')
  // lead's own question to impl-2 stays: the quick view's composer is a note again.
  await expect(type).toHaveValue('note')
  await expect(peek.getByTestId('composer-add')).toHaveText('Post')
})

// The owner's view, lead's, in Slate light and Graphite dark: the
// composer as lead writes "Done.", as a note instead, and the answer posted.
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`composer answer screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const { t, q } = await scene(lead)
    await setLook(lead, look, { page, path: `/t/${t}` })
    await composerText(page).click()
    await composerText(page).fill('Done.')
    await page.getByTestId('composer-add').evaluate((el) => el.scrollIntoView({ block: 'end' }))
    await shot('01-person-ticket-composer-answer')
    const sw = page.getByTestId('composer-question-switch')
    if (await sw.count()) {
      await sw.click()
      await page.getByTestId('composer-add').evaluate((el) => el.scrollIntoView({ block: 'end' }))
      await shot('02-person-ticket-composer-note')
      await sw.click()
    }
    await post(page)
    await expect(page.locator(`#entry-${q}`)).toBeVisible()
    await page.locator(`#entry-${q}`).evaluate((el) => el.scrollIntoView({ block: 'start' }))
    await shot('03-person-ticket-answer-posted')
  })

  // The board's quick view, lead's: the composer as lead writes "Done.".
  test(`composer answer quick view screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const { t } = await scene(lead)
    await setLook(lead, look, { page, path: `/w/PA/board?peek=${t}` })
    const peek = page.getByTestId('ticket-peek')
    await peek.getByRole('textbox', { name: 'New entry' }).click()
    await peek.getByRole('textbox', { name: 'New entry' }).fill('Done.')
    await peek.getByTestId('composer-add').evaluate((el) => el.scrollIntoView({ block: 'end' }))
    await page.waitForTimeout(300)
    await page.screenshot({ path: join(dir, '04-person-board-peek-composer-answer.png') })
  })
}
