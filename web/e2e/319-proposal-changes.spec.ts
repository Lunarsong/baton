// A config change says the same wherever a person approves it (BAT-298): on
// its proposal's own page, in Approve together and in the workflow editor's
// review, each state and move by its name, in the words of the rule's
// dialog. Approve together folds a long list, says how many rows it folds,
// and never folds a rule that is taken away.
import { agentOn, want } from './support/api'
import { config, propose } from './support/approve'
import { expect, test } from './support/fixtures'
import { scrollsSideways } from './support/ticket'

const RULES = ['Read the ticket first.', 'Keep a claim under a day.', 'Hand off with a note.', 'Leave the board as you found it.', 'Name the tests that cover your change.', 'Ask before you widen a ticket.'].join('\n')

test('a proposal’s page and Approve together say a workflow change as its review does', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(90_000)
  const phone = info.project.name.includes('phone')
  let base = (await config(lead.web)) as any
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: { ...base.config, agent_rules: RULES }, expected_version: base.config_version }), 200, 'config.change')
  base = await config(lead.web)
  const coord = await agentOn(lead.web, 'PA', 'planner-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const send = (cfg: any, why: string) => propose(coord.session, 'PA', 'config.change', { expected_version: base.config_version, config: cfg }, { ws: 'PA' }, why)

  const wanted = structuredClone(base.config)
  const { states, transitions } = wanted.workflow
  for (const s of states.slice(0, 3)) s.description = 'Said again, in fewer words.'
  transitions.push({ from: ['backlog'], to: 'in-review', guards: { requires_handoff: true } })
  const free = transitions.filter((t: any) => t.guards?.requires_claim && t.from.length === 1).at(-1)
  delete free.guards.requires_claim
  wanted.agent_rules = RULES.replace('under a day', 'under half a day')
  wanted.arc_workflow = structuredClone(base.arc_workflow_effective)
  wanted.arc_workflow.transitions.find((t: any) => t.to === 'to-shape' && t.from.includes('idea')).guards.requires_reason = true
  const key = await send(wanted, 'Small fixes go straight to review, and a project says why it is shaped.')
  const other = structuredClone(base.config)
  other.workflow.states.find((s: any) => s.name === 'ready').label = 'Up next'
  const second = await send(other, 'Ready read as done to two people.')

  const label = (k: string) => states.find((s: any) => s.name === k)?.label || k
  const dropped = `${label(free.from[0])} → ${label(free.to)}: drops “A claim on the ticket, for an agent”`
  const rows = async (within: ReturnType<typeof page.locator>) => {
    await expect(within.getByTestId('wf-changes')).toBeVisible()
    const more = within.getByTestId('wf-changes-more')
    if (await more.count()) await more.click()
    await expect(more).toHaveCount(0)
    const texts = async (id: string) => within.getByTestId(id).locator(':scope > li').allInnerTexts()
    return { tickets: await texts('wf-changes'), projects: await texts('wf-changes-project') }
  }

  await page.goto(`/w/PA/admin/workflow?proposal=${key}`)
  await expect(page.locator('#wf-pr-ch')).toHaveText('Changes · 7')
  const review = await rows(page.locator('body'))
  expect(review.tickets).toHaveLength(6)
  expect(review.projects).toHaveLength(1)
  expect(review.projects[0]).toContain('adds “A reason, given with the move”')

  // Its own page: the same rows, whole on a desktop.
  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  await expect(card.getByTestId('wf-changes')).toContainText(dropped)
  await expect(card.getByTestId('wf-changes-more')).toHaveCount(phone ? 1 : 0)
  expect(await rows(card)).toEqual(review)
  await expect(card).not.toContainText(/workflow\.|\[\d+\]/)
  expect(await scrollsSideways(page)).toBe(false)

  // Approve together: the first four rows, the rule taken away and the agent rules, the rest counted.
  await page.goto('/decide?tab=approve')
  await page.getByTestId('approve-batch-toggle').click()
  const long = page.locator(`[data-testid="proposal-card"][data-key="${key}"]`)
  await expect(long.getByTestId('wf-changes')).toContainText(dropped)
  // What agents are told is a section, drawn whatever its place.
  await expect(long.getByTestId('wf-changes').locator('[data-testid="wf-change-lines"]')).toHaveCount(1)
  await expect(long.getByTestId('wf-changes-more')).toHaveText('1 more change')
  await expect(page.locator(`[data-testid="proposal-card"][data-key="${second}"]`).getByTestId('wf-changes')).toContainText('Up next: display name Ready → Up next')
  expect(await scrollsSideways(page)).toBe(false)
  expect(await rows(long)).toEqual(review)
})
