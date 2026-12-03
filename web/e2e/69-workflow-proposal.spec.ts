// An agent's workflow proposal reviewed in the editor (slice 2d plan,
// sections 6 and 7; workflow-editor.html, "An agent's proposal"): the
// editor's banner while it waits; the review at ?proposal= drawing the
// workflow as proposed against the current one, its changes and what
// approving does; Approve through the send bar applies the body as
// proposed. A version saved since it was proposed says so; Copy into my
// draft leaves it waiting, and Deny… asks why. With BATON_SCREENS set, the
// review, the banner and a stale proposal are captured in each look.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { config, propose, proposal } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, setLook } from './support/ticket'

/** The stored config with Approved merged into Done: Approve leads straight to Done. */
function withoutApproved(cfg: any): any {
  const c = structuredClone(cfg)
  c.workflow.states = c.workflow.states.filter((s: any) => s.name !== 'approved')
  c.workflow.transitions = c.workflow.transitions
    .filter((t: any) => !(t.to === 'done' && t.from.length === 1 && t.from[0] === 'approved'))
    .map((t: any) => ({ ...t, to: t.to === 'approved' ? 'done' : t.to, from: t.from.filter((f: string) => f !== 'approved') }))
    .filter((t: any) => t.from.length > 0) // a move only out of Approved (the send back) goes with it
  if (c.columns) delete c.columns.approved
  return c
}

const WHY = 'Approval is the last step now, so Approved only adds a column.'

/**
 * The lead first takes the people-only marks off Approved and its moves: an
 * agent proposes removing what only people may do (R395) only alone (R444),
 * and this proposal changes more; a person may change it (R82b).
 */
async function openApproved(lead: { web: any }) {
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  for (const s of cfg.workflow.states) if (s.name === 'approved') delete s.awaits_human
  cfg.workflow.transitions = cfg.workflow.transitions.map((t: any) => {
    if (t.to !== 'approved' && !t.from.includes('approved')) return t
    const { human_only: _, ...guards } = t.guards ?? {}
    return { ...t, guards }
  })
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: cfg }), 200, 'config.change')
}

async function proposeMerge(lead: { web: any }, handle: string, host: string) {
  const coord = await agentOn(lead.web, 'PA', handle, host, 'coordinator', ['read', 'write', 'propose'])
  await openApproved(lead)
  const before = await config(lead.web)
  const wanted = withoutApproved(before.config)
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: wanted }, { ws: 'PA' }, WHY)
  return { key, before, wanted }
}

const removed = (page: Page, key: string) => page.getByTestId('wf-lane').locator(`button[data-key="${key}"]`)

test('a proposal waits in the editor’s banner, is reviewed as the map and approved as proposed', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const { key, before, wanted } = await proposeMerge(lead, 'coord-1', 'box-p')

  await page.goto('/w/PA/admin/workflow')
  const banner = page.getByTestId('wf-proposal-banner').filter({ hasText: key })
  await expect(banner).toContainText('coord-1 proposes a change to this workflow')
  await banner.getByRole('link', { name: `Review ${key}` }).click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/admin/workflow\\?proposal=${key}$`))

  const view = page.getByTestId('wf-proposal')
  await expect(view.getByRole('heading', { level: 1 })).toContainText(`${key}:`)
  // The header names the proposer, as drawn (workflow-editor.html): who, the role, and when.
  await expect(view.getByTestId('wf-proposer')).toHaveText(/coord-1\s*Agent\s*as coordinator · \S/)
  await expect(view).toContainText(WHY)
  await expect(page.getByRole('link', { name: key, exact: true })).toHaveAttribute('href', `/p/${key}`)
  await expect(removed(page, 'approved')).toBeDisabled()
  await expect(removed(page, 'approved')).toHaveAttribute('aria-label', /removed by the proposal/)
  // The key names the dotted line, as drawn (workflow-editor.html, an agent's proposal).
  await expect(view.locator('p[aria-label="Key"]')).toContainText('dotted: removed by the proposal')
  await expect(page.getByTestId('wf-changes')).toContainText('approved')
  // Approved's removal is one change, the moves removed with it listed under it and not counted again (R195).
  const rows = page.getByTestId('wf-changes').locator(':scope > li')
  await expect(rows.filter({ hasText: /^−Removed: State \S+ removed/ })).toContainText('With its 4 moves: ')
  await expect(page.getByTestId('wf-changes')).not.toContainText('Stops allowing')
  await expect(page.locator('#wf-pr-ch')).toHaveText(`Changes · ${await rows.count()}`)
  await expect(page.getByTestId('wf-effects')).toBeVisible()
  await expect(page.getByTestId('wf-proposal-stale')).toHaveCount(0)

  const bar = page.getByTestId('proposal-send-bar')
  await expect(bar.getByTestId('send-summary')).toContainText(`Approve ${key}: saves version ${before.config_version + 1}`)
  await bar.getByTestId('send').click()
  await expect(page.getByTestId('proposal-approved')).toContainText('Approved by lead', { timeout: 10_000 })

  const after = await config(lead.web)
  expect(after.config_version).toBe(before.config_version + 1)
  expect(after.config.workflow).toEqual(wanted.workflow)
  expect((await proposal(lead.web, key)).state).toBe('approved')
})

test('a proposal made before a save says so; Copy into my draft leaves it waiting, and Deny asks why', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 1_000)
  const { key, before } = await proposeMerge(lead, 'coord-2', 'box-q')
  // Someone saves meanwhile.
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'meanwhile'] } }), 200, 'config.change')

  await page.goto(`/w/PA/admin/workflow?proposal=${key}`)
  await expect(page.getByTestId('wf-proposal-stale')).toContainText(`version ${before.config_version + 1} is saved now`)
  const bar = page.getByTestId('proposal-send-bar')
  await expect(bar.getByTestId('send')).toBeDisabled()

  await page.getByTestId('wf-proposal-copy').click()
  await expect(page).toHaveURL(/\/w\/PA\/admin\/workflow$/)
  await expect(removed(page, 'approved')).toBeDisabled()
  await expect(page.getByTestId('wf-bar')).toBeVisible()
  expect((await proposal(lead.web, key)).state).toBe('pending')

  await page.goto(`/w/PA/admin/workflow?proposal=${key}`)
  // A stale proposal cannot be approved, so the bar starts at Deny, off until it says why.
  await expect(bar.getByTestId('send-summary')).toContainText(`Deny ${key}`)
  await expect(bar.getByTestId('send')).toBeDisabled()
  await page.getByLabel(`Why deny ${key}?`).fill('Made before the meanwhile label; propose it again.')
  await bar.getByTestId('send').click()
  await expect.poll(async () => (await proposal(lead.web, key)).state, { timeout: 10_000 }).toBe('denied')
})

const out = process.env.BATON_SCREENS

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`a proposal's review beside the drawn page, ${theme} @webkit`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(90_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const { key, before } = await proposeMerge(lead, `coord-${theme}`, `box-${theme}`)
    await setLook(lead, look, { page, path: `/w/PA/admin/workflow?proposal=${key}` })
    await expect(page.getByTestId('wf-changes')).toBeVisible()
    await page.waitForTimeout(200)
    await page.screenshot({ path: join(dir, '08-proposal.png'), fullPage: true })
    await page.goto('/w/PA/admin/workflow')
    await expect(page.getByTestId('wf-proposal-banner').first()).toBeVisible()
    await page.screenshot({ path: join(dir, '09-proposal-banner.png'), fullPage: false })
    // Stale: a version saved since the proposal was made.
    want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'meanwhile'] } }), 200, 'config.change')
    await page.goto(`/w/PA/admin/workflow?proposal=${key}`)
    await expect(page.getByTestId('wf-proposal-stale')).toBeVisible()
    await page.waitForTimeout(200)
    await page.screenshot({ path: join(dir, '30-proposal-stale.png'), fullPage: true })
  })
}
