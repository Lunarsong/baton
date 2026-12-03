// Playwright test 261: on the Dashboard's Approve list, a plan's row keeps
// the checkbox's column, as any other row with nothing to select does, so
// its workspace badge lines up with the ticket rows' badges. The plan is
// approved on its own page, so its row has no checkbox to tick: the column
// is an empty space, hidden from assistive technology.
import { agentOn, want } from './support/api'
import { newArc, shape } from './support/arcs'
import { heldTicket } from './support/claims'
import { TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { moveTo, reviewFirst } from './support/needs'

test.use({ demo: false })

test('a plan row on Approve keeps the checkbox column, so its workspace badge lines up with the ticket rows', async ({ lead, leadPage: page }) => {
  test.setTimeout(120_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const arc = await newArc(lead.web, 'One-page checkout')
  await shape(lead.web, planner, arc, ['Merge the address and payment steps', 'Keep the order summary in view'])
  const t = await heldTicket(lead.web, impl, 'Keep card numbers out of checkout error logs')
  await reviewFirst(lead.web, t, 'in-review')
  await moveTo(lead.web, t, 'in-review', TO_APPROVAL[2][1])
  await reviewFirst(lead.web, t, 'awaiting-approval')
  const v = want(await impl.session.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.version
  want(await impl.session.call('POST', `/v1/tickets/${t}/transition`, { expected_version: v, to: 'awaiting-approval' }), 200, `${t} to awaiting-approval`)

  await page.goto('/')
  const approve = page.locator('[data-testid="needs-section"][data-section="approve"]')
  const plan = approve.locator(`[data-testid="needs-row"][data-ticket="${arc}"]`)
  const ticket = approve.locator(`[data-testid="needs-row"][data-ticket="${t}"]`)
  await expect(plan).toHaveAttribute('data-arc-row', 'plan-review')
  await expect(ticket.getByTestId('needs-row-pick')).toBeVisible()
  // The plan's row has no checkbox to tick: nothing focusable, nothing read out.
  await expect(plan.getByRole('checkbox')).toHaveCount(0)
  const badge = (row: typeof plan) => row.locator('span[title="Project A"]').first()
  const [a, b] = [await badge(plan).boundingBox(), await badge(ticket).boundingBox()]
  expect(a && b && Math.round(a.x), 'the plan row\'s workspace badge lines up with the ticket row\'s').toBe(b && Math.round(b.x))
})
