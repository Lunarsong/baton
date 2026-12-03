// Playwright spec 157-team-arcs (arcs plan section 6's Team row; plan
// section 7's a10): Team's Connections grid has the arcs permission as its
// eighth column. Each cell reads its connection's level in words ("Propose",
// "Edit", "Edit and approve", or "–" for none) and opens the four levels,
// team-arcs-permission.html's for an agent; a pick marks the cell pending,
// the review names the level as the page's chip, and a save sends the set
// whole, the new level confirmed. A save of another permission keeps the
// level the connection holds.
import AxeBuilder from '@axe-core/playwright'
import type { Page, Request } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

/** The next connection.update_batch the page sends. */
function batch(page: Page): Promise<Request> {
  return page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname === '/v1/connections/updates')
}

test("Team's Arcs column reads each connection's level and changes it, keeping it through another change", async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  await agentOn(lead.web, 'PA', 'plan-2', 'box-q', 'coordinator', ['read', 'write', 'arcs_approve'])
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await page.goto('/team?view=connections')
  const row = (host: string) => page.getByTestId('grid-row').and(page.locator(`[data-host="${host}"]`))
  await expect(page.getByTestId('grid-arcs-head')).toHaveText('projects')
  await expect(row('box-p').getByTestId('grid-arcs')).toContainText('Propose')
  await expect(row('box-q').getByTestId('grid-arcs')).toContainText('Edit and approve')
  await expect(row('box-a').getByRole('button', { name: 'projects for impl-1 on box-a: none' })).toHaveText(/–/)
  await axe(page)

  // The cell opens the four levels with what each allows; a pick marks it pending.
  const open = row('box-p').getByRole('button', { name: 'projects for plan-1 on box-p: propose only' })
  await open.click()
  const levels = page.getByRole('group', { name: /Projects permission/ })
  await expect(levels.getByRole('radio')).toHaveCount(4)
  await expect(levels.getByRole('radio', { name: /Propose only/ })).toBeChecked()
  await expect(levels).toContainText('Changes the focus, and also approves plans and accepts outcomes.')
  await axe(page)
  await levels.getByRole('radio', { name: /^Edit\s*Changes the focus itself/ }).click()
  await expect(levels).toHaveCount(0)
  await expect(row('box-p').getByRole('button', { name: 'projects for plan-1 on box-p: edit, was propose only' })).toBeFocused()
  await expect(row('box-p').getByTestId('grid-arcs')).toHaveAttribute('data-sign', '+')
  // Another permission on a row at a level: the save keeps the level.
  await row('box-q').getByRole('checkbox', { name: 'attach for plan-2 on box-q' }).check()
  await expect(page.getByTestId('grid-save')).toContainText('2 changes on 2 connections')

  await page.getByTestId('grid-review').click()
  const review = page.getByTestId('grid-review-dialog')
  await expect(review.getByTestId('grid-review-row').filter({ hasText: 'plan-1' })).toContainText('+ projects · edit')
  await expect(review.getByTestId('grid-review-row').filter({ hasText: 'plan-1' })).toContainText('− projects · propose only')
  await expect(review).toContainText('may change the focus itself')
  await axe(page)
  const sent = batch(page)
  await page.getByTestId('grid-save-now').click()
  const body = (await sent).postDataJSON() as { updates: { handle: string; scopes: string[]; confirm?: string[] }[] }
  const by = (h: string) => body.updates.find((u) => u.handle === h)!
  expect([[...by('plan-1').scopes].sort(), by('plan-1').confirm]).toEqual([['arcs', 'read', 'write'], ['arcs']])
  expect([[...by('plan-2').scopes].sort(), by('plan-2').confirm]).toEqual([['arcs_approve', 'attach', 'read', 'write'], undefined])
  await expect(row('box-p').getByTestId('grid-changed')).toBeVisible()
  await expect(row('box-p').getByRole('button', { name: 'projects for plan-1 on box-p: edit' })).toBeVisible()
  await expect(row('box-q').getByTestId('grid-arcs')).toContainText('Edit and approve')
})

// team-arcs-permission.html for a person: the People table's Arcs cell after
// access, and the opened row's levels under Access, saved by member.update.
test("a person's arcs permission: the Arcs cell, and the opened row's levels saved with member.update", async ({ leadPage: page, lead, baton }) => {
  const qa = await humanOn(lead.web, 'PA', 'qa', 'member')
  await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  await page.goto('/team?ws=PA')
  const cell = (h: string) => page.locator(`#member-${h}`).getByTestId('team-arcs-cell')
  await expect(cell('lead')).toHaveText('projects · editas admin')
  await expect(cell('qa')).toHaveText('–No projects permission')
  await expect(cell('plan-1')).toHaveText('projects · propose only')

  // An admin holds edit by its access: words, no choice.
  await page.locator('#member-lead').getByTestId('team-row-toggle').click()
  await expect(page.getByTestId('team-arcs-admin')).toContainText('lead holds edit as an admin of PA.')
  await page.locator('#member-lead').getByTestId('team-row-toggle').click()

  // An agent's connection card names its level as the chip does.
  await page.locator('#member-plan-1').getByTestId('team-row-toggle').click()
  await expect(page.getByTestId('connection-permissions').locator('[data-scope="arcs_propose"]')).toHaveText('projects · Propose only')
  await page.locator('#member-plan-1').getByTestId('team-row-toggle').click()

  await page.locator('#member-qa').getByTestId('team-row-toggle').click()
  const set = page.getByRole('region', { name: 'qa’s projects permission' })
  await expect(page.getByTestId('team-access-head')).toHaveText('Accessin PA, which an admin here changes')
  await expect(set.getByRole('radio')).toHaveCount(3)
  await expect(set.getByRole('radio', { name: 'None' })).toBeChecked()
  await expect(set.getByRole('button', { name: /^Save/ })).toBeDisabled()
  await expect(set.getByTestId('team-arcs-unsaved')).toHaveCount(0)

  // A pick: Not saved, the level marked in the list, what saving does.
  await set.getByRole('radio', { name: 'Edit' }).check()
  await expect(set.getByTestId('team-arcs-unsaved')).toHaveText('Not saved')
  await expect(set.getByRole('list', { name: 'What each level allows' }).locator('li[data-on]')).toHaveAttribute('data-level', 'edit')
  await expect(set.getByTestId('team-arcs-conseq')).toHaveText('Saving lets qa change the focus, move projects forward and answer proposals. Each change qa makes to the focus is a focus version that names qa.')
  await expect(set).toContainText('Nothing changes until you save. qa’s access stays member.')
  await expect(cell('qa')).toHaveText('–No projects permission')
  await axe(page)

  // Cancel goes back to the level held, focus on it; the arrow keys move the choice.
  await set.getByRole('button', { name: /^Cancel/ }).click()
  await expect(set.getByRole('radio', { name: 'None' })).toBeChecked()
  await expect(set.getByRole('radio', { name: 'None' })).toBeFocused()
  await page.keyboard.press('ArrowRight')
  await expect(set.getByRole('radio', { name: 'Propose only' })).toBeChecked()
  await expect(set.getByTestId('team-arcs-conseq')).toContainText('Saving lets qa propose a change to the focus')
  await page.keyboard.press('ArrowRight')
  await expect(set.getByRole('radio', { name: 'Edit' })).toBeChecked()

  const sent = page.waitForRequest((r) => r.method() === 'PATCH' && new URL(r.url()).pathname === '/v1/workspaces/PA/members/qa')
  await set.getByRole('button', { name: /^Save/ }).click()
  const body = (await sent).postDataJSON() as Record<string, unknown>
  expect([Object.keys(body).sort(), body.arcs]).toEqual([['arcs', 'expected_version'], 'edit'])
  await expect(cell('qa')).toHaveText('projects · edit')
  await expect(set.getByTestId('team-arcs-unsaved')).toHaveCount(0)
  await expect(set.getByRole('radio', { name: 'Edit' })).toBeFocused()
  const listed = want(await lead.web.call('GET', '/v1/workspaces/PA/members'), 200, 'member.list') as { members: { handle: string; arcs?: string; access: string }[] }
  expect(listed.members.find((m) => m.handle === 'qa')).toMatchObject({ arcs: 'edit', access: 'member' })

  // A viewer who is not an admin sees the Access head, as the page draws it
  // for everyone, and no choice of level.
  await page.context().clearCookies()
  await page.context().addCookies([qa.browserCookie(baton.url)])
  await page.goto('/team?ws=PA')
  await page.locator('#member-qa').getByTestId('team-row-toggle').click()
  await expect(page.getByTestId('team-access-head')).toHaveText('Accessin PA, which an admin here changes')
  await expect(page.getByTestId('team-arcs')).toHaveCount(0)
  await expect(page.getByRole('region', { name: 'qa’s projects permission' })).toHaveCount(0)
})

test("under All workspaces, a person's opened row has a panel for each workspace the viewer administers, each with its tile and saved alone", async ({ leadPage: page, lead }) => {
  await humanOn(lead.web, 'PA', 'qa', 'member')
  const ada = await humanOn(lead.web, 'PA', 'ada', 'member')
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
  want(await lead.web.call('POST', '/v1/workspaces/ATLAS/members', { handle: 'qa', access: 'member' }), 201, 'member.add qa to ATLAS')
  // BETA's admin is ada; lead is a member there, so qa's BETA membership shows, without a panel.
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'BETA', name: 'Beta', admin: 'ada' }), 201, 'workspace.create BETA')
  for (const handle of ['lead', 'qa']) want(await ada.call('POST', '/v1/workspaces/BETA/members', { handle, access: 'member' }), 201, `member.add ${handle} to BETA`)
  const level = async (ws: string) => (want(await lead.web.call('GET', `/v1/workspaces/${ws}/members`), 200, 'member.list') as { members: { handle: string; arcs?: string }[] }).members.find((m) => m.handle === 'qa')?.arcs ?? 'none'

  await page.goto('/team')
  await page.locator('#member-qa').getByTestId('team-row-toggle').click()
  const arcs = page.getByTestId('team-arcs')
  const sets = arcs.getByTestId('team-arcs-set')
  await expect(sets).toHaveCount(2)
  const named = await sets.evaluateAll((els) => els.map((el) => `${el.getAttribute('data-ws')}: ${el.getAttribute('aria-label')}`))
  expect(named.sort()).toEqual(['ATLAS: qa’s projects permission in ATLAS', 'PA: qa’s projects permission in PA'])
  await expect(arcs.locator('[data-ws="BETA"]')).toHaveCount(0)
  for (const ws of ['ATLAS', 'PA']) await expect(page.getByRole('region', { name: `qa’s projects permission in ${ws}` })).toContainText(ws)
  await axe(page)

  // Edit saved in ATLAS changes ATLAS alone.
  const atlas = page.getByRole('region', { name: 'qa’s projects permission in ATLAS' })
  await atlas.getByRole('radio', { name: 'Edit', exact: true }).check()
  await expect(atlas.getByTestId('team-arcs-unsaved')).toHaveText('Not saved')
  await expect(page.getByRole('region', { name: 'qa’s projects permission in PA' }).getByTestId('team-arcs-unsaved')).toHaveCount(0)
  const sent = page.waitForRequest((r) => r.method() === 'PATCH' && new URL(r.url()).pathname === '/v1/workspaces/ATLAS/members/qa')
  await atlas.getByRole('button', { name: /^Save/ }).click()
  await sent
  await expect(atlas.getByTestId('team-arcs-unsaved')).toHaveCount(0)
  await expect(atlas.getByRole('radio', { name: 'Edit', exact: true })).toBeChecked()
  await expect(page.getByRole('region', { name: 'qa’s projects permission in PA' }).getByRole('radio', { name: 'None', exact: true })).toBeChecked()
  expect([await level('ATLAS'), await level('PA'), await level('BETA')]).toEqual(['edit', 'none', 'none'])
})
