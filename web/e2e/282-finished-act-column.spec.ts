// Finished at 1280 (l3/shots/C-finished-1280): each coordinator's act's
// undo lies whole inside its row's last column and the table, as the mock
// draws "Restore to Shaping…" beside the Now chip.
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { key as idemKey } from './support/ticket'

test.use({ demo: false })

test("@desktop Finished's act column holds Restore to Shaping… inside the table", async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const coord = await agentOn(lead.web, 'PA', 'lead-coord', 'box-k', 'planner', ['read', 'write', 'claim', 'decide', 'arcs'])
  const c = await config(lead.web)
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, coordinators: { agents: ['lead-coord'] } } }),
    200,
    'config.change names lead-coord',
  )
  const arc = await newArc(lead.web, 'Search that forgives typos')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(coord.session, arc, 'shaping'), 200, 'claim and shape')
  want(await move(coord.session, arc, 'dropped', { reason: 'no budget this quarter' }), 200, 'the coordinator drops it')

  await page.goto('/?view=finished&by=coordinators')
  const list = page.getByTestId('finished')
  const restore = list.getByTestId('finished-row').filter({ hasText: arc }).getByTestId('finished-row-restore')
  await expect(restore).toHaveText('Restore to Shaping…')
  const table = (await list.getByRole('table').boundingBox())!
  const cell = (await restore.locator('xpath=..').boundingBox())!
  const button = (await restore.boundingBox())!
  expect(button.x + button.width, 'the button ends inside its cell').toBeLessThanOrEqual(cell.x + cell.width + 0.5)
  expect(button.x + button.width, 'the button ends inside the table').toBeLessThanOrEqual(table.x + table.width - 1)
  // Whole: its words are not cut short.
  expect(await restore.evaluate((b) => [b, ...Array.from(b.querySelectorAll('*'))].every((e) => e.scrollWidth <= e.clientWidth))).toBe(true)
  // A longer state's name ends in an ellipsis inside the column.
  await restore.locator('span').evaluate((e) => (e.textContent = 'Restore to Waiting for the vendor’s security sign-off…'))
  const long = (await restore.boundingBox())!
  expect(long.x + long.width, 'a long name stays inside its cell').toBeLessThanOrEqual(cell.x + cell.width + 0.5)
  expect(await restore.locator('span').evaluate((e) => e.scrollWidth > e.clientWidth)).toBe(true)
})

test("@desktop Finished's Workspace, Done by and Now hold long names inside their columns", async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Platform reliability and incident response', admin: 'lead' }), 201, 'workspace.create PA')
  const handle = 'release-train-coordinator-bot'
  const coord = await agentOn(lead.web, 'PA', handle, 'box-k', 'planner', ['read', 'write', 'claim', 'decide', 'arcs'])
  const c = await config(lead.web)
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: idemKey('cfg'), expected_version: c.config_version, config: { ...c.config, coordinators: { agents: [handle] } } }),
    200,
    'config.change names the coordinator',
  )
  const arc = await newArc(lead.web, 'Search that forgives typos')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(coord.session, arc, 'shaping'), 200, 'claim and shape')
  want(await move(coord.session, arc, 'dropped', { reason: 'no budget this quarter' }), 200, 'the coordinator drops it')

  await page.goto('/?view=finished&by=coordinators')
  const row = page.getByTestId('finished').getByTestId('finished-row').filter({ hasText: arc })
  await expect(row.getByTestId('finished-by')).toContainText(handle)
  // A long state's chip, as a workflow may name one.
  const cells = row.getByRole('cell')
  await cells.nth(4).locator('*').last().evaluate((e) => (e.textContent = 'Waiting for the vendor’s security sign-off'))
  // Workspace, Done by and Now: each holds its content inside its own column, the row inside the table.
  // The cell itself is checked too: Workspace is a cell of bare text, with no element inside it.
  for (const [i, name] of [[2, 'Workspace'], [3, 'Done by'], [4, 'Now']] as const) {
    const out = await cells.nth(i).evaluate((cell) => {
      const right = cell.getBoundingClientRect().right
      return [cell, ...Array.from(cell.querySelectorAll('*'))]
        .filter((e) => {
          const st = getComputedStyle(e)
          const clips = st.overflowX === 'hidden' || st.overflowX === 'clip'
          return e.getBoundingClientRect().right > right + 0.5 || (!clips && e.scrollWidth > e.clientWidth + 1 && st.display !== 'inline')
        })
        .map((e) => e.outerHTML.slice(0, 80))
    })
    expect(out, `${name}: nothing overflows its column`).toEqual([])
    const box = (await cells.nth(i).boundingBox())!
    const next = (await cells.nth(i + 1).boundingBox())!
    expect(box.x + box.width, `${name} ends before the next column begins`).toBeLessThanOrEqual(next.x + 0.5)
  }
  const table = (await page.getByTestId('finished').getByRole('table').boundingBox())!
  const last = (await cells.last().boundingBox())!
  expect(last.x + last.width, 'the row ends inside the table').toBeLessThanOrEqual(table.x + table.width + 0.5)
})
