// Playwright test 244: staying reachable. Team shows each live agent
// session as listening while it holds baton wait's long-poll (event.read
// with wait), and as not listening, and for how long, when it does not. The
// person responsible for an agent that stopped listening for 20 minutes is
// told once in the bell, which links to Team: the sweep's 20 minutes run on
// the server's real clock, so that row is served (as 100-claims serves its
// stale ticket); the server's side is TestListenLapseToldOnce. With
// BATON_SCREENS set, it captures Team and the bell in Graphite dark.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn } from './support/api'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, setLook } from './support/ticket'

const out = process.env.BATON_SCREENS

test('a session that stops listening reads not listening, and its person is told', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(120_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const dark = LOOKS.find((l) => lookName(l) === 'graphite-dark')!
  if (out) await setLook(lead, dark, { page, path: '/team?ws=PA&chip=agents&open=all' })
  const shot = async (file: string) => {
    if (!out) return
    const dir = join(out, info.project.name, 'graphite-dark')
    mkdirSync(dir, { recursive: true })
    await page.screenshot({ path: join(dir, `${file}.png`), fullPage: true })
  }
  const row = page.getByTestId('connection').filter({ hasText: 'box-a' })

  // Just started, never listened: starting, not yet a lapse (past two
  // minutes it reads not listening for N min, which Vitest's listeningText
  // cases pin).
  await page.goto('/team?ws=PA&chip=agents&open=all')
  await expect(row.getByTestId('session-listening').first()).toHaveText(' · starting')
  await expect(row.getByTestId('session-listening').first()).toHaveAttribute('data-on', 'false')
  await shot('244-team-starting')

  // baton wait's long-poll held: listening, on the row and under Details.
  const held = impl.session.call('GET', '/v1/workspaces/PA/events', undefined, { after: '999999', wait: '30' })
  await expect
    .poll(async () => {
      await page.reload()
      return row.getByTestId('session-listening').first().textContent()
    })
    .toBe(' · listening')
  await expect(row.getByTestId('session-listening').first()).toHaveAttribute('data-on', 'true')
  await shot('244-team-listening')

  // The lapse, as the sweep tells the responsible person: one new bell row, linking to Team.
  await page.route('**/v1/notifications', async (route) => {
    const real = await (await route.fetch()).json()
    const at = Date.now() - 60_000
    real.notifications = [
      { id: `lapse:${impl.sessionId}`, kind: 'agent_not_listening', actor: 'impl-1', at, new: true, text: "impl-1's session on box-a has not listened for Baton's events since 14:02: start baton wait again" },
      ...real.notifications,
    ]
    real.new = (real.new ?? 0) + 1
    await route.fulfill({ json: real })
  })
  await page.goto('/')
  await page.getByTestId('bell').click()
  const lapse = page.getByTestId('bell-row').filter({ hasText: 'impl-1' })
  await expect(lapse).toHaveCount(1)
  await expect(lapse).toContainText('has not listened')
  await expect(lapse).toHaveAttribute('href', '/team')
  await shot('244-bell-not-listening')
  await held.catch(() => undefined)
})
