// Playwright spec 253-auto-coordinator-away (BAT-225 step 2): the
// coordinator asked has no live session, so the ticket's line says "plan-1
// assigns it when it next starts a session" to everyone, from
// assign_request's holders_away: a member (sam) reads it too, and only an
// admin also reads when it was last used. On a new server where nobody holds the coordinator
// role, nobody is asked: an admin reads under the no-fit line whom to give
// the role, with a link to Team, and the line leaves out its own sentence
// saying nobody holds it. Graphite dark and light,
// axe on the line.
//
// W2_SHOTS names a folder for the pictures beside the design's
// assign-none-C (w2-…), dark.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { assignWorld } from './support/assign'
import { expect, test } from './support/fixtures'
import { setLook, type Theme } from './support/ticket'

const shots = process.env.W2_SHOTS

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

/** A bug filed with assign auto, as New ticket files it; its key and assign_request. */
async function autoTicket(lead: WebClient, title: string, goal: string) {
  const r = want(await lead.call('POST', '/v1/workspaces/PA/tickets', { title, type: 'bug', summary: { goal }, assign: 'auto' }), 201, 'ticket.create')
  return { key: r.ticket.key as string, request: r.assign_request as { entry?: string; to?: string; state?: string; unasked?: string } }
}

test('the coordinator has no live session: plan-1 assigns it when it next starts one, a member reads it too, and the admin also reads when it was last used @webkit', async ({ leadPage: page, lead, browser, baton }) => {
  test.setTimeout(180_000)
  const w = await assignWorld(lead.web)
  want(await w.plan.session.call('POST', `/v1/sessions/${w.plan.sessionId}/end`, {}), 200, 'session.end')
  const { key, request } = await autoTicket(lead.web, 'Gift card balance is wrong after a partial refund', 'The gift card balance is right after a partial refund.')
  expect([request.to, request.state]).toEqual(['role:coordinator', 'open'])
  const line = page.getByTestId('auto-assigned')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    await expect(line).toHaveText(
      // \s before each separator: a non-breaking space keeps it from starting a line.
      /^Not sure who fits \(best match impl-2, 1 similar ticket\)\s· Waiting for the coordinator to assign it\s· plan-1 assigns it when it next starts a session\s· last used (just now|\d+ min ago)$/,
    )
    await axe(page, '[data-testid="auto-assigned"]')
    if (theme === 'dark') await shot(page, 'away')
  }
  // sam, a member and no admin: the same away line, without when it was last used.
  const ctx = await browser.newContext({ ...test.info().project.use, baseURL: baton.url })
  await ctx.addCookies([w.sam.browserCookie(baton.url)])
  const p = await ctx.newPage()
  // The look a new member starts with, following the system's dark.
  await p.emulateMedia({ colorScheme: 'dark' })
  await p.goto(`/t/${key}`)
  await expect(p.getByTestId('auto-assigned')).toHaveText(
    /^Not sure who fits \(best match impl-2, 1 similar ticket\)\s· Waiting for the coordinator to assign it\s· plan-1 assigns it when it next starts a session$/,
  )
  await axe(p, '[data-testid="auto-assigned"]')
  await shot(p, 'away-member')
  await ctx.close()
})

test('nobody holds the coordinator role: the admin reads under the no-fit line whom to give the role, linked to Team, said once @webkit', async ({ leadPage: page, lead }) => {
  const { key, request } = await autoTicket(lead.web, 'Weekly digest mail lists archived projects', 'The digest lists only live projects.')
  expect(request).toEqual({ to: 'role:coordinator', unasked: 'no_holder' })
  const line = page.getByTestId('auto-assigned')
  for (const theme of ['dark', 'light'] as Theme[]) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: `/t/${key}` })
    // The admin's hint says nobody holds the role; the line does not say it again.
    await expect(line).toContainText('Not assigned: no agent has worked on a ticket like this yet. Any agent whose role may start it can take it now it is in Ready.')
    await expect(line).not.toContainText('Nobody was asked')
    const hint = line.getByTestId('auto-coordinator-hint')
    await expect(hint).toHaveText('Give an agent the coordinator role to have it decide when the board is not sure: Team › Agents')
    await expect(hint.getByRole('link', { name: 'Team › Agents' })).toHaveAttribute('href', '/team?ws=PA&chip=agents')
    await axe(page, '[data-testid="auto-assigned"]')
    if (theme === 'dark') await shot(page, 'none')
  }
})
