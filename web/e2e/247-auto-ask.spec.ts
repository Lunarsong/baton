// Playwright spec 247-auto-ask (BAT-225): the Ask dialog's To starts at
// Automatic. On a ticket an agent works, the line names it ("Goes to
// impl-2: impl-2 holds this ticket's claim"); on a new question ticket, the board's pick
// from similar tickets. Send sends assign auto with no addressee, and
// fields.block with Wait for the answer; the toast names whom the server
// asked. With no agent that fits, the line says who answers instead: any
// person, the ticket waiting for one, with Wait on; a person on the ticket
// without it. Graphite dark and light, axe on the dialog and its open
// picker.
//
// W1_SHOTS names a folder for the pictures beside the design's
// assign-ask-C (w1-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Locator, Page, Request } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { assignWorld, ticketWithPaths } from './support/assign'
import { expect, test } from './support/fixtures'
import { moveTo } from './support/needs'
import { openPicker } from './support/picker'
import { openTicket, setLook, type Theme } from './support/ticket'

const shots = process.env.W1_SHOTS

async function shot(page: Page, name: string) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const at = `${test.info().project.name}-${page.viewportSize()!.width}`
  await page.screenshot({ path: join(shots, `w1-${name}-${at}.png`), animations: 'disabled' })
}

async function axe(page: Page, where: string) {
  expect((await new AxeBuilder({ page }).include(where).analyze()).violations).toEqual([])
}

/** q opens the dialog once the page listens for it. */
async function openAsk(page: Page): Promise<Locator> {
  const dlg = page.getByTestId('ask-dialog')
  await expect(async () => {
    if (!(await dlg.isVisible())) await page.keyboard.press('q')
    await expect(dlg).toBeVisible({ timeout: 1000 })
  }).toPass({ timeout: 10_000 })
  return dlg
}

/** The body of the next POST to a path matching path. */
function posted(page: Page, path: RegExp): Promise<Record<string, unknown>> {
  return page.waitForRequest((r: Request) => r.method() === 'POST' && path.test(new URL(r.url()).pathname)).then((r) => r.postDataJSON() as Record<string, unknown>)
}

async function questionOn(lead: WebClient, key: string) {
  const r = want(await lead.call('GET', `/v1/tickets/${key}/entries`, undefined, { type: 'question', state: 'all', limit: 20 }), 200, 'entry.list')
  return r.entries[0] as { id: string; addressee: string }
}

async function waitsOn(lead: WebClient, key: string): Promise<{ kind: string; target: string }[]> {
  return want(await lead.call('GET', `/v1/tickets/${key}`, undefined, { view: 'current' }), 200, 'ticket.get').current.waits?.waits ?? []
}

const hint = (dlg: Locator) => dlg.getByTestId('ask-to').locator('[id$="-hint"]')

test('on a ticket impl-2 holds, Automatic goes to impl-2; Wait sends block, the toast names impl-2, and one wait names the question @webkit', async ({ leadPage: page, lead }) => {
  const w = await assignWorld(lead.web)
  const key = await ticketWithPaths(lead.web, 'Gift card balance drops cents on refund', 'The refunded balance keeps its cents.', ['giftcards/balance.go'])
  await moveTo(lead.web, key, 'ready')
  want(await w.impl2.session.call('POST', `/v1/tickets/${key}/claim`, { idempotency_key: `take-${key}` }), 200, 'claim.take')

  await openTicket(page, key)
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    const dlg = await openAsk(page)
    await expect(dlg.getByTestId('ask-about-this')).toBeChecked()
    await expect(dlg.getByTestId('ask-to').getByTestId('picker-open')).toContainText('Automatic')
    await expect(hint(dlg)).toHaveText("Goes to impl-2: impl-2 holds this ticket's claim.")
    await axe(page, '[data-testid="ask-dialog"]')
    if (theme === 'dark') {
      await shot(page, 'ask')
      // Esc with focus on the field's button (the sheet's Done on a phone) closes the picker alone, not the dialog.
      const open = await openPicker(dlg.getByTestId('ask-to'))
      const done = open.getByTestId('picker-done')
      if (await done.isVisible()) await done.focus()
      else await dlg.getByTestId('ask-to').getByTestId('picker-open').focus()
      await page.keyboard.press('Escape')
      await expect(open).toHaveCount(0)
      await expect(dlg).toBeVisible()
    }
    const panel = await openPicker(dlg.getByTestId('ask-to'))
    await expect(panel.locator('[role="option"]').first()).toHaveAttribute('data-value', '@automatic')
    await axe(page, '[data-testid="ask-dialog"]')
    await page.keyboard.press('Escape')
    await expect(panel).toHaveCount(0)
    await page.keyboard.press('Escape')
    await expect(dlg).toBeHidden()
  }

  const dlg = await openAsk(page)
  await dlg.getByLabel('Question', { exact: true }).fill('Does the refund path round before or after the ledger write?')
  await dlg.getByTestId('ask-block').check()
  const sent = posted(page, new RegExp(`^/v1/tickets/${key}/entries$`))
  await dlg.getByTestId('ask-submit').click()
  expect((await sent).fields).toEqual({ assign: 'auto', block: true })
  await expect(page.getByRole('status').filter({ hasText: 'Asked impl-2. Its answer shows on the Dashboard, under You asked.' })).toBeVisible()
  const q = await questionOn(lead.web, key)
  expect(q.addressee).toBe('impl-2')
  expect((await waitsOn(lead.web, key)).filter((x) => x.kind === 'question').map((x) => x.target)).toEqual([q.id])
})

test('a new question ticket at Automatic goes to the board’s pick from similar tickets, made with assign auto', async ({ leadPage: page, lead }) => {
  await assignWorld(lead.web)
  await page.goto('/w/PA/board')
  const dlg = await openAsk(page)
  await expect(dlg.getByTestId('ask-about-new')).toBeChecked()
  await dlg.getByLabel('Question', { exact: true }).fill('Gift card balance shows the old amount after a partial refund')
  await expect(hint(dlg)).toHaveText(/^Goes to impl-2: it worked on \d+ similar tickets: PA-\d+/)
  await expect(hint(dlg).locator('b')).toHaveText('impl-2')
  const sent = posted(page, /^\/v1\/workspaces\/PA\/tickets$/)
  await dlg.getByTestId('ask-submit').click()
  const body = await sent
  expect([body.assign, body.assignees]).toEqual(['auto', []])
  await expect(page.getByRole('status').filter({ hasText: 'Asked impl-2. Its answer shows on the Dashboard, under You asked.' })).toBeVisible()
})

test('with no agent that fits, the line says who answers: any person with Wait on, the ticket waiting; a person on the ticket without it', async ({ leadPage: page, lead }) => {
  const key = await ticketWithPaths(lead.web, 'Weekly digest mail lists archived projects', 'The digest lists only live projects.', ['mail/digest.go'])
  await openTicket(page, key)
  const dlg = await openAsk(page)
  await expect(hint(dlg)).toHaveText('No agent fits yet: a person on this ticket answers.')
  await dlg.getByTestId('ask-block').check()
  await expect(hint(dlg)).toHaveText('No agent fits: any person here may answer, and the ticket waits for one.')
  await axe(page, '[data-testid="ask-dialog"]')
  await dlg.getByLabel('Question', { exact: true }).fill('Should archived projects drop out of the digest at once?')
  const sent = posted(page, new RegExp(`^/v1/tickets/${key}/entries$`))
  await dlg.getByTestId('ask-submit').click()
  expect((await sent).fields).toEqual({ assign: 'auto', block: true })
  await expect(page.getByRole('status').filter({ hasText: 'Asked any person. Its answer shows on the Dashboard, under You asked.' })).toBeVisible()
  const q = await questionOn(lead.web, key)
  expect(q.addressee).toBe('any_human')
  expect((await waitsOn(lead.web, key)).filter((x) => x.kind === 'question').map((x) => x.target)).toEqual([q.id])
})
