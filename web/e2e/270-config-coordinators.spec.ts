// Config's Coordinators card (D51 A, D52 A): an admin reads the coordinators
// named, the role's holder and the Admin agents, 11 of 15 powers on; turns
// on two powers that are off by default, which shades their rows and shows
// the amber line naming the agents and the powers; Save asks first with the
// server's words, and the config keeps the two keys the server knows. A
// member who is not an admin reads the card with Show and no controls.
// With BATON_SCREENS set, the card is shot as the mock's A-1280, A-changed
// and A-member were, at each project's width.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import type { WebClient } from './support/api'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'
import { setLook } from './support/ticket'

const out = process.env.BATON_SCREENS
const FLOOR = 'lead-coord and triage-2 may now cancel a wait and close an external wait. Only people could before. Save asks first.'

async function agent(web: WebClient, handle: string, access: 'agent' | 'admin', roles: string[]) {
  want(await web.call('POST', '/v1/agents', { handle }), 201, 'agent.create')
  want(await web.call('POST', '/v1/workspaces/PA/members', { handle, access, roles }), 201, 'member.add')
}

const noSideways = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)

test('an admin turns on two powers off by default, sees the amber line, saves anyway, and a member reads the card', async ({ leadPage: page, lead, context, baton }, info) => {
  const shot = async (card: Locator, file: string) => {
    if (!out) return
    const dir = join(out, info.project.name)
    mkdirSync(dir, { recursive: true })
    // As the mock was shot: a viewport taller than the card, so the sticky bar draws over none of it.
    const size = page.viewportSize()!
    await page.setViewportSize({ width: size.width, height: 5200 })
    await page.waitForTimeout(300)
    await card.screenshot({ path: join(dir, `${file}.png`) })
    await page.setViewportSize(size)
  }
  await agent(lead.web, 'lead-coord', 'agent', ['implementer'])
  await agent(lead.web, 'triage-2', 'agent', ['coordinator'])
  await agent(lead.web, 'ops-admin', 'admin', [])
  const before = await config(lead.web)
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: { ...before.config, coordinators: { agents: ['lead-coord'], roles: ['coordinator'] } }, expected_version: before.config_version }), 200, 'config.put')

  // The mock's look, Graphite dark, for the shots beside it.
  if (out) await setLook(lead, { theme: 'dark', palette: 'graphite' })
  await page.goto('/w/PA/admin/config')
  await expect(page.getByTestId('cfg-sum-coordinators')).toHaveText('lead-coord, and role coordinator (2 agents); 11 of 15 powers on')
  await page.getByTestId('cfg-edit-coordinators').click()
  const card = page.getByTestId('cfg-card-coordinators')
  await expect(card.locator('[data-testid^="coord-power-"]')).toHaveCount(15)
  await expect(card.locator('[data-testid^="coord-power-"][data-on="true"]')).toHaveCount(11)
  await expect(card.getByTestId('coord-roles-hint')).toHaveText('Held now by triage-2. Only a person, or an agent with Admin, gives an agent this role, on Team.')
  await expect(card.getByTestId('coord-admins')).toContainText('whatever this card says: ops-admin.')
  await shot(card, 'A')
  await noSideways(page)

  for (const k of ['cancel_wait', 'close_external']) await card.getByTestId(`coord-power-${k}`).getByRole('switch').click()
  await expect(card.getByTestId('coord-power-cancel_wait')).toHaveAttribute('data-on', 'true')
  await expect(card.getByTestId('coord-power-cancel_wait')).toContainText('Default: off.')
  await expect(card.getByTestId('cfg-floor')).toHaveText(FLOOR)
  await expect(card.getByTestId('cfg-changes')).toHaveText('2 changes')
  await shot(card, 'A-changed')
  await noSideways(page)
  const axe = await new AxeBuilder({ page }).include('[data-testid="cfg-card-coordinators"]').analyze()
  expect(axe.violations).toEqual([])

  await card.getByTestId('cfg-save').click()
  const ask = page.getByTestId('cfg-floor-confirm')
  // The server knows every key the card writes: no coordinator_power_unknown, so Save asks.
  await expect(ask.or(card.getByTestId('cfg-card-problems'))).toBeVisible()
  await expect(card.getByTestId('coord-problem')).toHaveText([])
  await expect(ask).toContainText('Coordinators may now cancel a wait. Only people could before.')
  await expect(ask).toContainText('Coordinators may now close an external wait. Only people could before.')
  await expect(ask).toContainText('an agent could not propose it')
  await ask.getByRole('button', { name: 'Save anyway' }).click()
  await expect(ask).toHaveCount(0)
  await expect(page.getByTestId('coord-problem')).toHaveCount(0)
  await expect(page.getByTestId('cfg-sum-coordinators')).toHaveText('lead-coord, and role coordinator (2 agents); 13 of 15 powers on')
  const after = await config(lead.web)
  expect(after.config.coordinators).toEqual({ agents: ['lead-coord'], roles: ['coordinator'], powers: { cancel_wait: true, close_external: true } })

  const pat = await humanOn(lead.web, 'PA', 'pat', 'member')
  await context.clearCookies()
  await context.addCookies([pat.browserCookie(baton.url)])
  if (out) await setLook({ web: pat } as unknown as Parameters<typeof setLook>[0], { theme: 'dark', palette: 'graphite' })
  await page.goto('/w/PA/admin/config')
  await expect(page.getByTestId('cfg-edit-coordinators')).toHaveCount(0)
  // A member reads the members too: the count, the role's holder and the Admin agents.
  await expect(page.getByTestId('cfg-sum-coordinators')).toHaveText('lead-coord, and role coordinator (2 agents); 13 of 15 powers on')
  await page.getByTestId('cfg-show-coordinators').click()
  const shown = page.getByTestId('cfg-card-coordinators')
  await expect(shown.getByTestId('coord-roles-hint')).toContainText('Held now by triage-2.')
  await expect(shown.getByTestId('coord-admins')).toContainText('whatever this card says: ops-admin.')
  await expect(shown.getByTestId('coord-power-close')).toContainText('Close work: on')
  await expect(shown.getByTestId('coord-power-cancel_wait')).toContainText('Cancel a wait: on')
  await expect(shown.getByRole('switch')).toHaveCount(0)
  await expect(shown.getByRole('button', { name: /^(Remove|Add)/ })).toHaveCount(0)
  await expect(shown.getByTestId('cfg-save')).toHaveCount(0)
  await expect(shown).toContainText('Only an admin of PA may change them.')
  await shot(shown, 'A-member')
  await noSideways(page)
})
