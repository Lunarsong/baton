// BAT-D32 (the owner's answer: "We want to allow agents make the moves"):
// an admin turns on Agents shape projects on the Config page's Agents and
// claims card, Save asks first because it lowers the human-only floor, and
// then an agent at the projects permission's Edit level moves a project
// from Idea to To shape itself; the project's history names the agent as
// the move's actor. Off, the same agent is refused human_only.
// With it off, an agent proposes several projects' moves in one proposal
// (arcs.move); the person approving unticks one, and it stays in Idea.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn, want } from './support/api'
import { config, proposal, propose } from './support/approve'
import { newArc } from './support/arcs'
import { move, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, setLook } from './support/ticket'

test('an admin turns on Agents shape projects, and an agent at Edit moves a project from Idea to To shape', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'arcs'])
  const arc = await newArc(lead.web, 'Checkout redesign')
  const refused = await move(coord.session, arc, 'to-shape')
  expect(refused.status).toBe(403)
  expect(refused.body.code).toBe('human_only')

  const before = await config(lead.web)
  expect(before.config.agents_may_shape).toBeUndefined()
  await page.goto('/w/PA/admin/config#agents')
  const setting = page.getByTestId('agents-may-shape')
  await expect(setting).toHaveAttribute('data-on', 'false')
  await expect(setting).toContainText('Only people move a project from Idea to To shape')
  await setting.getByRole('switch').click()
  await expect(setting).toHaveAttribute('data-on', 'true')
  await expect(setting).toContainText('move a project from Idea to To shape themselves')
  const card = page.getByTestId('cfg-card-agents')
  await card.getByTestId('cfg-save').click()
  const ask = page.getByTestId('cfg-floor-confirm')
  await expect(ask).toContainText("Agents at the projects permission's edit level may now move a project from Idea to To shape. Only people could before.")
  await ask.getByRole('button', { name: 'Save anyway' }).click()
  await expect(ask).toHaveCount(0)
  await expect(page.getByTestId('cfg-sum-agents')).toContainText('agents shape projects')
  const after = await config(lead.web)
  expect(after.config_version).toBe(before.config_version + 1)
  expect(after.config).toEqual({ ...before.config, agents_may_shape: true })

  want(await move(coord.session, arc, 'to-shape'), 200, 'the agent’s Shape this')
  await page.goto(`/t/${arc}`)
  const history = page.getByTestId('history')
  await history.locator('summary').click()
  const ev = history.locator('[data-type="ticket.transitioned"]').first()
  await expect(ev).toContainText('moved from idea to to-shape')
  await expect(ev.getByTestId('identity-line')).toContainText('coord-1')
  const got = want(await lead.web.call('GET', `/v1/tickets/${arc}`), 200, 'ticket.get') as { ticket: { state: string; changed: { by: { handle: string } } } }
  expect(got.ticket.state).toBe('to-shape')
  expect(got.ticket.changed.by.handle).toBe('coord-1')
})

/** Three projects in Idea; their keys. */
async function threeIdeas(lead: { web: Parameters<typeof newArc>[0] }): Promise<string[]> {
  return [await newArc(lead.web, 'Checkout redesign'), await newArc(lead.web, 'Seats for four'), await newArc(lead.web, 'Gift cards')]
}

/** coord-1's one proposal of Shape this for each project; its key. */
async function proposeShapes(coord: Awaited<ReturnType<typeof agentOn>>, arcs: string[]): Promise<string> {
  return propose(coord.session, 'PA', 'arcs.move', { moves: arcs.map((key) => ({ key, to: 'to-shape', expected_version: 1 })) }, {}, 'All three are ready to shape.')
}

/** A project renamed by the lead after it was proposed, so its move is refused as a version conflict. */
async function renamed(lead: { web: Parameters<typeof newArc>[0] }, key: string): Promise<void> {
  want(await lead.web.call('PATCH', `/v1/tickets/${key}`, { expected_version: 1, title: 'Old games, renamed' }), 200, 'ticket.update')
}

test('with the switch off, an agent proposes four projects’ Shape this in one proposal; the person unticks one and approves the rest, and the page says what became of each', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose', 'arcs'])
  const arcs = await threeIdeas(lead)
  const refused = await coord.session.call('POST', '/v1/workspaces/PA/arcs/moves', { moves: [{ key: arcs[0], to: 'to-shape', expected_version: 1 }], idempotency_key: `e2e:arcs:${Date.now()}` })
  expect(refused.status).toBe(403)
  expect(refused.body.code).toBe('human_only')
  arcs.push(await newArc(lead.web, 'Old games'))
  const k = await proposeShapes(coord, arcs)
  await renamed(lead, arcs[3])

  await page.goto(`/p/${k}`)
  const list = page.getByTestId('arcs-proposal')
  // The heading names the first three moves; the list names every one.
  await expect(page.getByRole('heading', { level: 1 })).toHaveText(`Move 4 projects: ${arcs[0]} to To shape, ${arcs[1]} to To shape, ${arcs[2]} to To shape and 1 more`)
  await expect(list).toContainText('The moves · 4 of 4 ticked')
  const rows = list.getByTestId('arcs-move')
  await expect(rows).toHaveCount(4)
  await expect(rows.nth(1)).toContainText(`${arcs[1]} Seats for four`)
  await expect(rows.nth(1)).toContainText('Idea → To shape')
  // Each tick is named by its project and its move, and Space unticks it.
  const tick = page.getByRole('checkbox', { name: `${arcs[1]} Seats for four Idea → To shape`, exact: true })
  await tick.focus()
  await page.keyboard.press('Space')
  await expect(tick).not.toBeChecked()
  await expect(list).toContainText('The moves · 3 of 4 ticked')
  await expect(page.getByTestId('send-summary')).toHaveText(`Approve: Move 3 of 4 projects: ${arcs[0]} to To shape, ${arcs[2]} to To shape, ${arcs[3]} to To shape`)
  await page.getByRole('button', { name: /^Approve/ }).last().click()
  // The decided page says which moves were made, left out and refused, and why.
  await expect(page.getByTestId('proposal-approved')).toContainText(
    `2 of 4 projects moved to To shape; ${arcs[1]} left in Idea (unticked); ${arcs[3]} not moved: `,
  )
  await expect(rows.nth(3)).toHaveAttribute('data-outcome', 'refused')
  await expect(rows.nth(1)).toContainText('Left in Idea: unticked, so not moved to To shape')
  const p = await proposal(lead.web, k)
  expect(p.state).toBe('approved')
  expect((p.arcs ?? []).map((a: { outcome?: string; code?: string }) => [a.outcome, a.code])).toEqual([['made', undefined], ['skipped', undefined], ['made', undefined], ['refused', 'version_conflict']])
  const state = async (t: string) => (want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get') as { ticket: { state: string } }).ticket.state
  expect([await state(arcs[0]), await state(arcs[1]), await state(arcs[2]), await state(arcs[3])]).toEqual(['to-shape', 'idea', 'to-shape', 'idea'])
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`project moves proposal screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (file: string) => {
      await page.waitForTimeout(300)
      await page.screenshot({ path: join(dir, `${file}.png`), fullPage: true })
    }
    await undoWindow(page, 0)
    const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose', 'arcs'])
    const arcs = await threeIdeas(lead)
    const one = await propose(coord.session, 'PA', 'ticket.transition', { to: 'to-shape', expected_version: 1 }, { key: arcs[0] }, 'Ready to shape.')
    const old = await newArc(lead.web, 'Old games')
    const k = await proposeShapes(coord, arcs.slice(1).concat(old, await newArc(lead.web, 'Board night')))
    await setLook(lead, look, { page, path: `/p/${one}` })
    await expect(page.getByTestId('move-proposal')).toBeVisible()
    await shot('01-person-single-move-proposal')
    await page.goto(`/p/${k}`)
    await expect(page.getByTestId('arcs-proposal')).toBeVisible()
    await shot('02-person-project-moves-proposal')
    await page.getByTestId('arcs-move').nth(1).getByTestId('arcs-move-tick').uncheck()
    await shot('03-person-project-moves-one-unticked')
    // Old games is renamed since, so its move is refused: the decided page names each move's outcome.
    await renamed(lead, old)
    await page.getByRole('button', { name: /^Approve/ }).last().click()
    await expect(page.getByTestId('proposal-approved')).toBeVisible()
    await shot('04-person-project-moves-decided')
  })
}
