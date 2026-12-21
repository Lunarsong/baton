// A move whose ticket changed while its dialog held typed text, on the
// ticket page and on the board: the dialog stays with the text and says
// who changed the ticket; pressed again it sends the move, unless the
// ticket is in another state now, which it says, sending nothing.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { move, ticketState, ticketVersion } from './support/decision'
import { boardReady, expect, test } from './support/fixtures'
import { key as idemKey, newTicket, openTicket } from './support/ticket'

test.use({ demo: false })

async function picture(page: Page, name: string) {
  const dir = process.env.C65_SHOTS
  if (!dir) return
  mkdirSync(dir, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  await page.screenshot({ path: join(dir, `${name}-${page.viewportSize()!.width}.png`), animations: 'disabled' })
}

const WHY = 'The export page is being replaced next month.'

/** From the open move picker into Won't fix, whose dialog asks why: the reason typed, not sent. */
async function askWhy(page: Page) {
  await page.getByRole('dialog').locator('[data-item="wont-fix"]').click()
  const box = page.getByTestId('missing-fields').getByRole('textbox').first()
  await box.fill(WHY)
  return { box, send: page.getByRole('dialog').getByRole('button', { name: "Move to Won't fix" }), conflict: page.getByTestId('move-conflict') }
}

async function world(web: WebClient) {
  want(await web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = await agentOn(web, 'PA', 'impl-1', 'box-b', 'implementer', ['read', 'write', 'claim'])
  const t = await newTicket(web, 'Old export button flickers', { goal: 'It ships.' })
  const edit = async () =>
    want(await impl.session.call('PATCH', `/v1/tickets/${t}`, { idempotency_key: idemKey('edit'), expected_version: await ticketVersion(web, t), title: 'Old export button flickers on hover' }), 200, 'impl-1 edits it')
  return { t, edit }
}

test('on the ticket page, a move keeps what was typed when the ticket changed, and sends it when pressed again', async ({ lead, leadPage: page }) => {
  const { t, edit } = await world(lead.web)
  await openTicket(page, t)
  await page.getByTestId('move-ticket').first().click()
  const d = await askWhy(page)
  await edit()
  await d.send.click()
  await expect(d.conflict).toContainText(`${t} changed since you loaded it: impl-1 on box-b edited it. It was not moved.`)
  await expect(d.box).toHaveValue(WHY)
  expect(await ticketState(lead.web, t)).toBe('backlog')
  await picture(page, 'ticket-move-conflict')
  await d.send.click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect.poll(() => ticketState(lead.web, t)).toBe('wont-fix')
})

test('on the board, a move keeps what was typed and is not sent once the ticket has moved', async ({ lead, leadPage: page }) => {
  const { t, edit } = await world(lead.web)
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.locator(`[data-card-link="${t}"]`).focus()
  await page.keyboard.press('m')
  const d = await askWhy(page)
  await edit()
  await d.send.click()
  await expect(d.conflict).toContainText('impl-1 on box-b edited it.')
  want(await move(lead.web, t, 'ready'), 200, 'lead moves it elsewhere')
  await d.send.click()
  await expect(d.conflict).toContainText('It is in ready now, so this move was not made.')
  await expect(d.box).toHaveValue(WHY)
  await expect(d.send).toBeDisabled()
  await picture(page, 'board-move-conflict-moved')
  expect(await ticketState(lead.web, t)).toBe('ready')
})
