// Playwright test 245: a default role for new agents. An enrolment request
// that names no role in a workspace asks for the workspace's default role
// (its config's default_role, implementer in a new workspace): the approval
// page shows that default as the role it gives, and the approver may pick
// another, which the agent then holds. With BATON_SCREENS set, it captures
// the approval page in Graphite dark.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { want } from './support/api'
import { askToEnrol } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, setLook } from './support/ticket'

const out = process.env.BATON_SCREENS

test('a request naming no role asks for the default role, which the approver changes @webkit', async ({ leadPage: page, lead, baton }, info) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_500)
  const ask = await askToEnrol(baton, { agent: 'coord-9', newAgent: true, host: 'box-r', workspaces: [{ workspace: 'PA' }] })
  const dark = LOOKS.find((l) => lookName(l) === 'graphite-dark')!
  const path = `/approve?code=${ask.userCode}`
  if (out) await setLook(lead, dark, { page, path })
  else await page.goto(path)

  const card = page.getByTestId('request-card')
  await expect(card).toHaveAttribute('data-state', 'pending')
  await expect(card.getByTestId('fact-workspaces')).toHaveText('PA as implementer (its default role)')
  // The default role and its field show unfolded, above Address and token; the send bar names it too.
  await expect(page.getByTestId('approve-send-bar')).toContainText('PA implementer')
  const role = card.getByTestId('grant-role-PA')
  await expect(role).toBeVisible()
  await expect(role).toHaveValue('implementer')
  await expect(card.getByTestId('grant-more').locator('summary')).toContainText('Address and token')
  await expect(card).toContainText('The default role in PA: the request names none.')
  if (out) {
    const dir = join(out, info.project.name, 'graphite-dark')
    mkdirSync(dir, { recursive: true })
    await page.screenshot({ path: join(dir, '245-approve-default-role.png'), fullPage: true })
  }

  // The approver picks another role; the card says what was asked.
  await role.fill('reviewer')
  await expect(card).toContainText('The request names no role; the default in PA is implementer.')
  await card.getByTestId('tick-user_code_prefilled').check()
  await card.getByTestId('tick-new_agent').check()
  const bar = page.getByTestId('approve-send-bar')
  await expect(bar.getByTestId('send')).toBeEnabled()
  await bar.getByTestId('send').click()
  await expect(card.getByTestId('request-waiting')).toContainText('Waiting for box-r to pick up its token', { timeout: 10_000 })
  await expect
    .poll(async () => want(await lead.web.call('GET', '/v1/workspaces/PA/members/coord-9'), 200, 'member.get').member.roles)
    .toEqual(['reviewer'])
})
