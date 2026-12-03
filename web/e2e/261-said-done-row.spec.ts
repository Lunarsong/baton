// Playwright test 261 (BAT-251; BAT-D50 B): an agent said the work is done
// on a ticket still in progress, and its person's Check row offers Move it…
// and Not done. Move it… moves the ticket into review through
// ticket.transition, asking in its dialog for the fields the move needs;
// Not done takes the row from the person and changes nothing on the
// ticket. The agent's notes are real, so said_done.dismiss finds them; the
// row is served (needs.get edited in flight), since a new workspace leaves
// behind_check_after_h.said_done unset (no row) and a test cannot wait the
// hours before one falls due. With BATON_SHOTS set to a
// folder, the test also saves the row in Graphite dark there.
import type { Page } from '@playwright/test'
import { agentOn, want, type AgentSession, type WebClient } from './support/api'
import { heldTicket } from './support/claims'
import { expect, test } from './support/fixtures'
import { rewrite } from './support/rewrite'
import { key, setLook } from './support/ticket'

/** The agent's note on t saying the work is done; its row's id, e<workspace>.<seq>. */
async function saidDone(agent: AgentSession, t: string, body: string): Promise<string> {
  const out = want(await agent.session.call('POST', `/v1/tickets/${t}/entries`, { idempotency_key: key('note'), type: 'note', body }), 201, 'entry.append note')
  expect(out.warnings?.map((w: { code: string }) => w.code)).toContain('done_unmoved')
  return `e1.${out.event_seq}`
}

/** Serves t's said-done row in the person's Check until gone(t) says it left. */
async function serve(page: Page, rows: { id: string; ticket: string }[], gone: Set<string>) {
  await page.route('**/v1/needs**', async (route) => {
    if (new URL(route.request().url()).searchParams.get('fields') === 'counts') return route.fallback()
    await rewrite(route, (json) => {
      const sections = json.sections ?? []
      let check = sections.find((s: { section: string }) => s.section === 'check')
      if (!check) sections.push((check = { section: 'check', count: 0, checks: [] }))
      const said = rows
        .filter((r) => !gone.has(r.ticket))
        .map((r) => ({ id: r.id, at: Date.now() - 3_600_000, source: 'behind', workspace: 'PA', ticket: r.ticket, actor: 'impl-1', code: 'done_unmoved', what: "impl-1 said it's done, but it's still in In progress", read: 'ticket.get', state: 'in-progress', span_s: 5 * 3600 }))
      check.checks = [...said, ...(check.checks ?? [])]
      check.count += said.length
      return { ...json, sections }
    })
  })
}

async function version(lead: WebClient, t: string): Promise<[number, string]> {
  const got = want(await lead.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket
  return [got.version, got.state]
}

test('the said-done row: Not done leaves the ticket as it is and the row leaves; Move it… asks for the fields and moves it into review', async ({ leadPage: page, lead }, info) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer', ['read', 'write', 'claim'])
  const notDone = await heldTicket(lead.web, impl, 'Round refunds per line')
  const moveIt = await heldTicket(lead.web, impl, 'Show refund status on the order page')
  const rows = [
    { id: await saidDone(impl, notDone, 'Fixed in 9c41e7a and installed on the server.'), ticket: notDone },
    { id: await saidDone(impl, moveIt, 'Merged and deployed to the server.'), ticket: moveIt },
  ]
  const gone = new Set<string>()
  await serve(page, rows, gone)
  const shots = process.env.BATON_SHOTS
  if (shots) await setLook(lead, { palette: 'graphite', theme: 'dark' })
  await page.goto('/')
  const row = (t: string) => page.locator(`[data-testid="needs-check-row"][data-source="behind"]`, { hasText: t })
  await expect(row(notDone).getByTestId('needs-said-done-move')).toHaveText('Move it…')
  await expect(row(notDone).getByTestId('needs-said-done-not')).toHaveText('Not done')
  // The row falls due after behind_check_after_h.said_done, so its why never says "for a day".
  await expect(row(notDone)).toContainText("Said it's done, not moved since")
  await expect(row(notDone)).not.toContainText('for a day')
  if (shots) {
    await expect(page.locator('#main [role="status"][data-state="live"]')).toHaveText('Live')
    await row(notDone).evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await page.screenshot({ path: `${shots}/said-done-row-${info.project.name === 'phone' ? 390 : 1280}.png`, fullPage: false })
  }

  const before = await version(lead.web, notDone)
  const dismissed = page.waitForResponse((r) => r.url().endsWith('/v1/said-done/dismiss'))
  await row(notDone).getByTestId('needs-said-done-not').click()
  const res = await dismissed
  expect(res.status()).toBe(200)
  expect(await res.json()).toMatchObject({ dismissed: 1 })
  gone.add(notDone)
  await expect(page.getByText(`Not done: ${notDone} stays where it is`)).toBeVisible()
  await expect(row(notDone)).toHaveCount(0)
  expect(await version(lead.web, notDone)).toEqual(before)

  await row(moveIt).getByTestId('needs-said-done-move').click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText(moveIt)
  await dialog.getByLabel(/head revision/i).fill('9c41e7a')
  const verification = dialog.getByRole('group', { name: 'Verification' })
  await verification.getByLabel('Check, row 1').fill('Refund totals on the order page')
  await verification.getByLabel('Result, row 1').fill('pass')
  await verification.getByLabel('Evidence, row 1').fill('The totals match the refund.')
  if (shots) await page.screenshot({ path: `${shots}/said-done-move-${info.project.name === 'phone' ? 390 : 1280}.png`, fullPage: false })
  await dialog.getByRole('button', { name: /^Move/ }).click()
  await expect(dialog).toBeHidden()
  await expect.poll(async () => (await version(lead.web, moveIt))[1]).toBe('in-review')
})

test('the Agents and claims card shows how agents move tickets: a new workspace has claim moves and release moves back on', async ({ leadPage: page, lead }, info) => {
  const shots = process.env.BATON_SHOTS
  if (shots) await setLook(lead, { palette: 'graphite', theme: 'dark' })
  await page.goto('/w/PA/admin/config#agents')
  await expect(page.getByTestId('claim-moves')).toHaveAttribute('data-on', 'true')
  await expect(page.getByTestId('release-moves-back')).toHaveAttribute('data-on', 'true')
  await expect(page.getByTestId('flow-checks')).toHaveValue('warn')
  // The person's said-done row is off until an admin sets its hours.
  await expect(page.getByTestId('cfg-check-after-said-done')).toHaveAttribute('placeholder', 'Off')
  if (shots) {
    // Flow checks down to Done words, all six rows in one picture.
    const top = await page.getByText('Flow checks', { exact: true }).boundingBox()
    const end = await page.locator('#cfg-done-words-hint').boundingBox()
    const scroll = await page.evaluate(() => window.scrollY)
    const width = page.viewportSize()!.width
    if (top && end) {
      await page.screenshot({ path: `${shots}/config-rows-${info.project.name === 'phone' ? 390 : 1280}.png`, fullPage: true, clip: { x: 0, y: top.y + scroll - 16, width, height: end.y + end.height - top.y + 32 } })
    }
  }
})
