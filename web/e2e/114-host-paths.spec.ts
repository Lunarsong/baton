// A path a reader needs, marked with its host (R209, BAT-29): an agent's
// entry shows each marked path in a box under the sentence, with its host
// and Copy, and a line saying who marked how many paths on which host; a
// person's refused home and drive paths are marked from the refusal's step
// and posted, the home path stored with its home variable; the Lint page
// lists the marked paths. With BATON_SCREENS set, the reader's view, the
// composer's step and the Lint page are captured in Slate light and
// Graphite dark.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { LOOKS, append, lookName, newTicket, openTicket, setLook } from './support/ticket'

const SCRIPT = String.raw`C:\Users\sam\Dev\tools\clean-captures.ps1`
const STORED = String.raw`%USERPROFILE%\Dev\tools\clean-captures.ps1`
const DRIVE = String.raw`D:\captures\run-3`
const AGENT_NOTE = `Please run the cleanup on win-1, in PowerShell as an administrator:\n[${SCRIPT}](host:win-1)\nIt empties [${DRIVE}](host:win-1) and keeps the last run.`
const PERSON_NOTE = `qa, please run ${SCRIPT} on win-1 while I am away. It empties ${DRIVE}.`

/** A ticket holding impl-2's note, which marks two paths on win-1. */
async function agentNote(lead: Parameters<typeof agentOn>[0]): Promise<string> {
  const impl = await agentOn(lead, 'PA', 'impl-2', 'win-1', 'implementer')
  const t = await newTicket(lead, 'Clear the old capture folders')
  await append(impl.session, t, { type: 'note', body: AGENT_NOTE })
  return t
}

/** Types a note in the ticket's composer and posts it. */
async function post(page: Page, body: string) {
  const composer = page.getByTestId('composer-inline')
  await composer.getByLabel('New entry').fill(body)
  await composer.getByTestId('composer-add').click()
}

test('an agent’s marked paths show in boxes under the sentence, each with its host and Copy, and a line names who marked them', async ({ leadPage: page, lead }) => {
  const t = await agentNote(lead.web)
  await openTicket(page, t)
  const body = page.getByTestId('entry-body').first()
  const boxes = body.getByTestId('host-path')
  await expect(boxes).toHaveCount(2)
  await expect(boxes.first().locator('code')).toHaveText(STORED)
  await expect(boxes.first()).toContainText('on win-1')
  await expect(boxes.nth(1).locator('code')).toHaveText(DRIVE)
  await expect(boxes.first().getByRole('button', { name: `Copy ${STORED}` })).toBeVisible()
  // The sentence goes on after the box.
  await expect(body).toContainText('It empties')
  await expect(body).not.toContainText('host:win-1')
  const note = page.getByTestId('host-marks-note').first()
  await expect(note).toHaveText('impl-2 marked 2 paths on win-1 · listed on the Lint page')
  await note.getByRole('link', { name: 'listed on the Lint page' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/admin\/lint$/)
  const row = page.getByTestId('lint-mark-row').first()
  await expect(row).toContainText(`${t} · note`)
  await expect(row).toContainText('win-1')
  await expect(row).toContainText('impl-2')
  // A phone stacks the row as a card: each bare value carries its column's name.
  await expect(row.locator('td[data-label="Host"]')).toHaveText('win-1')
  await expect(row.locator('td[data-label="Paths"]')).toHaveText('2')
  await expect(row.locator('td[data-label="Who"]')).toContainText('impl-2')
})

test('a refused home path and drive path are marked on the chosen host and posted; the home path is stored with %USERPROFILE%', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer')
  const t = await newTicket(lead.web, 'Clear the old capture folders')
  await openTicket(page, t)
  await post(page, PERSON_NOTE)
  const step = page.getByTestId('host-mark-step')
  await expect(step.getByRole('heading', { name: 'Mark them as paths on a host?' })).toBeVisible()
  await expect(step.getByTestId('host-mark-path-text')).toHaveText([SCRIPT, DRIVE])
  await expect(step).toContainText(`Stored as ${STORED}`)
  // The refusal above points at the step in one line, its matches under Details.
  const refusal = page.getByTestId('composer').getByRole('alert')
  await expect(refusal).toContainText('2 paths need a host: mark them below, or edit the text.')
  await expect(refusal).not.toContainText('Remove or replace')
  await expect(refusal.getByTestId('lint-matches')).toBeHidden()
  // One primary; the portable form is a suggestion beside it.
  await expect(step.getByRole('button', { name: `Write ${STORED} instead` })).toHaveCount(1)
  await expect(step.getByLabel('Host for both')).toHaveValue('win-1')
  await step.getByRole('button', { name: 'Mark and post' }).click()
  await expect(step).toHaveCount(0)
  const boxes = page.getByTestId('entry-body').first().getByTestId('host-path')
  await expect(boxes.locator('code')).toHaveText([STORED, DRIVE])
  const entries = want(await lead.web.call('GET', `/v1/tickets/${t}/entries`), 200, 'entry.list').entries
  const got = want(await lead.web.call('GET', `/v1/tickets/${t}/entries/${entries[0].id}`), 200, 'entry.get').entry
  expect(got.body).toBe(`qa, please run [${STORED}](host:win-1) on win-1 while I am away. It empties [${DRIVE}](host:win-1).`)
})

test('the portable form replaces its path in the draft, and the step goes on with the rest', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer')
  const t = await newTicket(lead.web, 'Clear the old capture folders')
  await openTicket(page, t)
  await post(page, PERSON_NOTE)
  const step = page.getByTestId('host-mark-step')
  await step.getByRole('button', { name: `Write ${STORED} instead` }).click()
  await expect(page.getByTestId('composer-inline').getByLabel('New entry')).toHaveValue(`qa, please run ${STORED} on win-1 while I am away. It empties ${DRIVE}.`)
  await expect(step.getByTestId('host-mark-path-text')).toHaveText([DRIVE])
  await expect(step.getByRole('heading', { name: 'Mark it as a path on a host?' })).toBeVisible()
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`host paths screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string, fullPage = true) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`), fullPage })
    }
    const t = await agentNote(lead.web)
    await setLook(lead, look, { page, path: `/t/${t}` })
    await openTicket(page, t)
    // The whole entry, as a reader opens it.
    const all = page.getByRole('button', { name: 'Show all' }).first()
    if (await all.isVisible()) await all.click()
    await page.getByTestId('entry-body').first().scrollIntoViewIfNeeded()
    await shot('01-reader-agent-note')
    // Each view's part alone, to read beside the design's views.
    const part = async (file: string, where: ReturnType<Page['locator']>) => where.screenshot({ path: join(dir, `${file}.png`) })
    await part('01-reader-agent-note-entry', page.getByTestId('entry-body').first().locator('..'))
    const t2 = await newTicket(lead.web, 'Clear the old capture folders on win-1')
    await openTicket(page, t2)
    await post(page, PERSON_NOTE)
    await expect(page.getByRole('alert').first()).toBeVisible()
    await page.getByRole('alert').first().scrollIntoViewIfNeeded()
    await shot('02-composer-refusal-step')
    await part('02-composer-refusal-step-composer', page.getByTestId('composer-inline'))
    await page.goto('/w/PA/admin/lint')
    await expect(page.getByTestId('lint-allow')).toBeVisible()
    await shot('03-lint-page')
    const marks = page.getByTestId('lint-marks')
    if (await marks.isVisible()) await part('03-lint-page-marks', marks)
  })
}
