// A note that looks like a decision's answer points to the decision card
// (R209 item 5, BAT-48). While a decision on the ticket waits on the
// writer, the composer in use names it, "PA-D1 waits on your answer:" with
// its question and Answer on its card, which opens the card over the
// ticket with the words typed in its comment; the person still chooses an
// option, and Send waits for one. The writer's own note offers the same in
// its menu, "Answer PA-D1 with these words…". A note posted instead stays a
// note: Baton never takes it as the answer.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn } from './support/api'
import { decision, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { LOOKS, append, lookName, newTicket, setLook } from './support/ticket'

const QUESTION = 'Ship the export to all workspaces now, or to Project A first?'

// The scene: impl-1 raises a decision that blocks the ticket and waits on
// lead, and says so in a note.
async function scene(lead: Lead) {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Export last month’s orders', { goal: 'October’s orders exported for the accounts.' })
  const d = await raise(impl.session, {
    question: QUESTION,
    addressee: 'lead',
    blocks: [t],
    options: [
      { key: 'A', label: 'All workspaces now' },
      { key: 'B', label: 'Project A first' },
    ],
  })
  const theirs = await append(impl.session, t, { type: 'note', body: `October’s export checks out. Whether it ships to every workspace is ${d.key}, which waits on lead.` })
  return { t, d, theirs, impl }
}

const composerText = (page: Page) => page.getByRole('textbox', { name: 'New entry' })
const cardDialog = (page: Page, key: string) => page.getByRole('dialog', { name: `Answer ${key}` })

// Posts the composer's text; the new entry's id.
async function post(page: Page): Promise<string> {
  const res = page.waitForResponse((r) => r.request().method() === 'POST' && /\/v1\/tickets\/[^/]+\/entries$/.test(new URL(r.url()).pathname))
  await page.getByTestId('composer-add').click()
  return (await (await res).json()).entry.id
}

// Closes the card, its comment typed: the dialog asks before dropping it.
async function closeCard(page: Page, key: string) {
  await page.keyboard.press('Escape')
  await page.getByTestId('dialog-discard-confirm').click()
  await expect(cardDialog(page, key)).toBeHidden()
}

test('the composer names a decision waiting on the writer and carries the words to its card; Send waits for an option', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const { t, d } = await scene(lead)
  await page.goto(`/t/${t}`)
  // At rest the box is quiet; in use it names the decision.
  await expect(page.getByTestId('composer-decision')).toHaveCount(0)
  await composerText(page).fill('Go')
  const line = page.getByTestId('composer-decision')
  await expect(line).toHaveCount(1)
  await expect(line).toHaveText(`${d.key} waits on your answer: ${QUESTION}Answer on its card`)
  await line.getByRole('button', { name: 'Answer on its card' }).click()
  const dialog = cardDialog(page, d.key)
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('textbox', { name: /^Comment/ })).toHaveValue('Go')
  // No option is chosen for the person: Send waits for one.
  await expect(dialog.locator('[data-testid="option"][data-chosen]')).toHaveCount(0)
  await expect(dialog.getByTestId('send')).toBeDisabled()
  await expect(dialog).toContainText('Nothing chosen yet.')
  expect((await decision(lead.web, d.key)).state).toBe('open')
  await dialog.getByTestId('option').nth(1).click()
  await dialog.getByTestId('send').click()
  await expect(dialog.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  const got = await decision(lead.web, d.key)
  expect(got.state).toBe('answered')
  expect(got.answer?.comment ?? got.answers?.[0]?.comment).toBe('Go')
  // Its words went to the card: the composer is empty, no draft left behind.
  await expect(composerText(page)).toHaveValue('')
})

test('words typed in the composer after the card was sent and closed stay, once its answer has gone', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 8_000)
  const { t, d } = await scene(lead)
  await page.goto(`/t/${t}`)
  await composerText(page).fill('Go')
  await page.getByTestId('composer-decision-answer').click()
  const dialog = cardDialog(page, d.key)
  await dialog.getByTestId('option').nth(1).click()
  await dialog.getByTestId('send').click()
  // Closed as the answer counts on; a new note is begun meanwhile.
  await expect(dialog.getByTestId('undo')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(page.getByTestId('held-line')).toBeVisible()
  await composerText(page).fill('The accounts want a date column too.')
  await expect(page.getByTestId('toast').filter({ hasText: `Sent: ${d.key}` })).toBeVisible({ timeout: 15_000 })
  const got = await decision(lead.web, d.key)
  expect(got.answer?.comment ?? got.answers?.[0]?.comment).toBe('Go')
  await expect(composerText(page)).toHaveValue('The accounts want a date column too.')
})

test('past two decisions the composer has one line to Decide, which lists only this ticket’s', async ({ leadPage: page, lead }) => {
  const { t, d, impl } = await scene(lead)
  // One more blocks the ticket and one is about it: the composer counts
  // both, from the set Decide lists (item 5's rulings).
  const options = [{ key: 'A', label: 'One' }, { key: 'B', label: 'Two' }]
  const more = [
    await raise(impl.session, { question: 'Which week does the export start?', addressee: 'lead', blocks: [t], options }),
    await raise(impl.session, { question: 'Which format do the accounts read?', addressee: 'lead', about: [t], options }),
  ]
  // Another ticket's decision is not this ticket's.
  const other = await newTicket(lead.web, 'Archive September’s orders')
  const elsewhere = await raise(impl.session, { question: 'Archive or delete?', addressee: 'lead', blocks: [other], options: [{ key: 'A', label: 'Archive' }, { key: 'B', label: 'Delete' }] })
  await page.goto(`/t/${t}`)
  await composerText(page).fill('Go')
  await expect(page.getByTestId('composer-decision')).toHaveCount(2)
  const link = page.getByTestId('composer-decision-more').getByRole('link', { name: 'and 1 more decision waits on you' })
  await expect(link).toHaveAttribute('href', `/?view=decisions&ticket=${t}`)
  await link.click()
  // The words typed in the composer would go with the page: it asks first (BAT-314).
  await page.getByTestId('leave-discard').getByRole('button', { name: 'Discard' }).click()
  // In view on arrival, on a phone too (item 5's rulings).
  await expect(page.getByTestId('filter-ticket')).toContainText(`For ${t}`)
  await expect(page.getByTestId('filter-ticket')).toBeInViewport()
  await expect(page.getByTestId('filter-ticket-clear')).toBeInViewport()
  for (const k of [d.key, ...more.map((m) => m.key)]) await expect(page.getByText(k, { exact: true }).first()).toBeVisible()
  await expect(page.getByText(elsewhere.key, { exact: true })).toHaveCount(0)
  await page.getByTestId('filter-ticket-clear').click()
  await expect(page.getByText(elsewhere.key, { exact: true }).first()).toBeVisible()
})

test('a note posted while a decision waits stays a note, and its menu offers the words to the card', async ({ leadPage: page, lead }) => {
  const { t, d, theirs } = await scene(lead)
  await page.goto(`/t/${t}`)
  await composerText(page).fill('Go')
  const id = await post(page)
  const mine = page.locator(`[data-entry="${id}"]`).first()
  await expect(mine).toBeVisible()
  // Baton never takes the note as the decision's answer.
  expect((await decision(lead.web, d.key)).state).toBe('open')
  await mine.getByTestId('entry-menu').click()
  const menu = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: /^Note by lead/ }) })
  await menu.getByRole('button', { name: new RegExp(`^Answer ${d.key} with these words…`) }).click()
  await expect(menu).toBeHidden()
  const dialog = cardDialog(page, d.key)
  await expect(dialog).toBeVisible()
  await expect(dialog.getByRole('textbox', { name: /^Comment/ })).toHaveValue('Go')
  await expect(dialog.locator('[data-testid="option"][data-chosen]')).toHaveCount(0)
  // Another's note offers nothing of the kind.
  await closeCard(page, d.key)
  await page.locator(`[data-entry="${theirs}"]`).first().getByTestId('entry-menu').click()
  const other = page.getByRole('dialog').filter({ has: page.getByRole('heading', { name: /^Note by impl-1/ }) })
  await expect(other).toBeVisible()
  await expect(other.getByRole('button', { name: /with these words/ })).toHaveCount(0)
})

// The owner's view, lead's, in Slate light and Graphite dark (R209 item 5).
const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`decision note screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const { t, d } = await scene(lead)
    await setLook(lead, look, { page, path: `/t/${t}` })
    await composerText(page).fill('Go')
    await page.getByTestId('composer-bar').evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('01-person-composer-decision-line')
    await page.getByTestId('composer-decision-answer').click()
    await expect(cardDialog(page, d.key)).toBeVisible()
    await shot('02-person-card-with-words')
    await closeCard(page, d.key)
    const mine = page.locator(`[data-entry="${await post(page)}"]`).first()
    await expect(mine).toBeVisible()
    await mine.getByTestId('entry-menu').click()
    await expect(page.getByRole('button', { name: new RegExp(`^Answer ${d.key} with these words…`) })).toBeVisible()
    await shot('03-person-note-menu')
  })

  // The coordinator's rulings: two lines, then one to Decide for the
  // ticket; the composer empty once its words went with the card.
  test(`decision note rulings screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`) })
    }
    const { t, d, impl } = await scene(lead)
    for (const q of ['Which week does the export start?', 'Which format do the accounts read?']) {
      await raise(impl.session, { question: q, addressee: 'lead', blocks: [t], options: [{ key: 'A', label: 'One' }, { key: 'B', label: 'Two' }] })
    }
    await setLook(lead, look, { page, path: `/t/${t}` })
    await composerText(page).fill('Go')
    await page.getByTestId('composer-bar').evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('05-person-composer-two-and-more')
    await page.getByTestId('composer-decision-more').getByRole('link').click()
    await expect(page.getByTestId('filter-ticket')).toBeVisible()
    await shot('06-person-decide-this-ticket')
    await undoWindow(page, 0)
    await page.goto(`/t/${t}`)
    await composerText(page).fill('Go')
    await page.getByTestId('composer-decision-answer').first().click()
    const dialog = cardDialog(page, d.key)
    await dialog.getByTestId('option').nth(1).click()
    await dialog.getByTestId('send').click()
    await expect(dialog.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(composerText(page)).toHaveValue('')
    await page.getByTestId('composer-bar').evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await shot('07-person-composer-empty-after-send')
  })
}
