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
  await expect(page.getByTestId('wf-changes')).toContainText('Approved')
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

// One edit to a rule that several moves share is one change, its moves
// beneath it, in a proposal's review and in the editor's (2d.md, "How
// changes are counted"): three descriptions, and the name and the reason of
// the moves into wont-fix, 5 changes in all. A phone shows four of them in
// both, then "1 more change". With BATON_SCREENS set, both are captured.
test('one edit to a rule several moves share is one change in a proposal’s review and the editor’s', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(90_000)
  const phone = info.project.name.includes('phone')
  const coord = await agentOn(lead.web, 'PA', 'coord-shared', 'box-s', 'coordinator', ['read', 'write', 'propose'])
  const before = await config(lead.web)
  const wanted = structuredClone(before.config)
  const rule = wanted.workflow.transitions.find((t: any) => t.to === 'wont-fix' && t.from.length > 2)
  expect(rule.label ?? '').toBe('')
  expect(rule.guards?.requires_reason).toBeFalsy()
  rule.label = 'drop'
  rule.guards = { ...rule.guards, requires_reason: true }
  for (const s of wanted.workflow.states.slice(0, 3)) s.description = 'Said again, in fewer words.'
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: wanted }, { ws: 'PA' }, 'A ticket that is dropped says why.')

  const named = (k: string) => wanted.workflow.states.find((s: any) => s.name === k)?.label || k
  const share = `${rule.from.length} moves that share a rule: `
  const list = page.getByTestId('wf-changes')
  const rows = list.locator(':scope > li')
  const more = page.getByTestId('wf-changes-more')
  const reads = async (heading: string, shot: string) => {
    await expect(rows.first()).toBeVisible()
    if (out) {
      const dir = join(out, info.project.name)
      mkdirSync(dir, { recursive: true })
      await list.scrollIntoViewIfNeeded()
      await page.screenshot({ path: join(dir, `${shot}.png`) })
    }
    await expect(page.locator(heading)).toHaveText('Changes · 5')
    if (phone) {
      await expect(rows).toHaveCount(5)
      await expect(more).toHaveText('1 more change')
      await more.click()
    }
    await expect(more).toHaveCount(0)
    await expect(rows).toHaveCount(5)
    await expect(rows.nth(3)).toContainText(`${share}label none → drop`)
    await expect(rows.nth(4)).toContainText(`${share}adds “A reason, given with the move”`)
    for (const row of [rows.nth(3), rows.nth(4)]) for (const from of rule.from) await expect(row).toContainText(`${named(from)} → ${named('wont-fix')}`)
  }

  if (out && !phone) await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(`/w/PA/admin/workflow?proposal=${key}`)
  await reads('#wf-pr-ch', 'shared-rule-proposal')

  await page.getByTestId('wf-proposal-copy').click()
  await expect(page.getByTestId('wf-bar')).toContainText('5 changes')
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  await expect(page.getByTestId('wf-review-sum')).toContainText('5 changes, no ticket moves')
  await reads('#wf-rv-ch', 'shared-rule-review')
  want(await lead.web.call('POST', `/v1/proposals/${key}/deny`, { reason: 'Not now.' }), 200, 'proposal.deny')
})

// A proposal that changes the project workflow says each rule and move it
// changes, under the project workflow's name, and a new move says its rules
// beneath it, in the words of the rule's dialog (BAT-298). The editor's
// review says the same. With BATON_SCREENS set, both are captured.
test('a proposal says what it changes in the project workflow, and the rules of a new move', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(90_000)
  const phone = info.project.name.includes('phone')
  const coord = await agentOn(lead.web, 'PA', 'coord-steps', 'box-t', 'coordinator', ['read', 'write', 'propose'])
  const before = (await config(lead.web)) as any
  const wanted = structuredClone(before.config)
  const steps = structuredClone(before.arc_workflow_effective)
  const shape = steps.transitions.find((t: any) => t.to === 'to-shape' && t.from.includes('idea'))
  expect(shape.guards.human_only).toBe(true)
  expect(shape.guards.requires_reason).toBeFalsy()
  shape.guards.requires_reason = true
  expect(steps.transitions.some((t: any) => t.to === 'plan-review' && t.from.includes('building'))).toBe(false)
  steps.transitions.push({ from: ['building'], to: 'plan-review', label: 'review again', guards: { human_only: true, requires_reason: true } })
  wanted.arc_workflow = steps
  expect(wanted.workflow.transitions.some((t: any) => t.to === 'in-review' && t.from.includes('backlog'))).toBe(false)
  wanted.workflow.transitions.push({ from: ['backlog'], to: 'in-review', guards: { requires_handoff: true, no_open: { questions: true } } })
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: wanted }, { ws: 'PA' }, 'A project says why it is shaped.')

  const of = (wf: any) => (k: string) => wf.states.find((s: any) => s.name === k)?.label || k
  const [state, step] = [of(wanted.workflow), of(steps)]
  const reads = async (heading: string, shot: string) => {
    const tickets = page.getByTestId('wf-changes').locator(':scope > li')
    const projects = page.getByTestId('wf-changes-project').locator(':scope > li')
    await expect(projects.first()).toBeVisible()
    if (out) {
      const dir = join(out, info.project.name)
      mkdirSync(dir, { recursive: true })
      await page.getByTestId('wf-changes').scrollIntoViewIfNeeded()
      await page.screenshot({ path: join(dir, `${shot}.png`) })
    }
    await expect(page.locator(heading)).toHaveText('Changes · 3')
    await expect(page.getByRole('heading', { name: 'Project workflow', exact: true })).toHaveCount(1)
    await expect(tickets).toHaveCount(1)
    await expect(tickets).toContainText(`Allows ${state('backlog')} → ${state('in-review')}`)
    await expect(tickets).toContainText('Before it moves: No open questions; A hand-off written.')
    await expect(projects).toHaveCount(2)
    const again = projects.filter({ hasText: `Allows ${step('building')} → ${step('plan-review')}` })
    await expect(again).toContainText('Label: review again. Human only. Before it moves: A reason, given with the move.')
    await expect(projects.filter({ hasText: `${step('idea')} → ${step('to-shape')}` })).toContainText('adds “A reason, given with the move”')
  }

  if (out && !phone) await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto(`/w/PA/admin/workflow?proposal=${key}`)
  await reads('#wf-pr-ch', 'project-workflow-proposal')
  await page.getByTestId('wf-proposal-copy').click()
  await expect(page.getByTestId('wf-bar')).toContainText('3 changes')
  await page.getByTestId('wf-review-open').click()
  await reads('#wf-rv-ch', 'project-workflow-review')
  want(await lead.web.call('POST', `/v1/proposals/${key}/deny`, { reason: 'Not now.' }), 200, 'proposal.deny')
})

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
