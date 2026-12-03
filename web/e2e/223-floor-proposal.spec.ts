// Playwright spec 223-floor-proposal (R444): an agent proposes a config
// change that lowers the human-only floor alone, with a reason, beside a
// plain config proposal. lead's Approve tab lists both, but Approve in a
// batch takes only the plain one; the lowering's card on /p/:key lists each
// lowered rule in the floor check's words, naming states by the labels lead
// gave them (R445), and says it is approved alone,
// and lead approves it there. A member neither reads nor lists it. With
// SHOTS_R444 set, the plain proposal's card and the lowering's card are
// captured, each outlined and labelled in the page's flow.
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { config, propose } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'

const shots = process.env.SHOTS_R444
const WHY = 'Agents triage the backlog now, so they close what will not be done.'

/**
 * Outlines each element and puts its label above it, in the page's flow,
 * with room around the outline so neither covers text; then captures the
 * page from the first.
 */
async function shoot(page: Page, marks: [Locator, string][], file: string) {
  for (const [el, label] of marks) {
    await el.evaluate((node, words) => {
      // A title's words sit in a span: outline its heading, a block.
      const box = (node.closest('h1') as HTMLElement | null) ?? (node as HTMLElement)
      const tag = document.createElement('div')
      tag.textContent = words
      tag.style.cssText = 'display:inline-block;margin:6px 0;padding:2px 8px;background:#e000e0;color:#fff;font:600 13px/1.4 system-ui;border-radius:4px'
      box.parentElement?.insertBefore(tag, box)
      const s = box.style
      s.outline = '3px solid #e000e0'
      s.outlineOffset = '4px'
      s.marginTop = s.marginBottom = '12px'
    }, label)
  }
  await marks[0][0].scrollIntoViewIfNeeded()
  await page.evaluate(() => window.scrollBy(0, -60))
  await page.screenshot({ path: join(shots!, file) })
}

test('a lowering of the floor is proposed alone, kept out of the batch, and approved on its own card (R444)', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const size = test.info().project.name === 'phone' ? '390' : '1280'
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  // lead names two states as the board shows them, so the card reads the
  // workflow's labels, not its keys (R445).
  const first = await config(lead.web)
  const named: Record<string, string> = { 'awaiting-approval': 'Awaiting approval', approved: 'Approved' }
  const labelled = structuredClone(first.config)
  for (const s of labelled.workflow.states) if (named[s.name]) s.label = named[s.name]
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: first.config_version, config: labelled }), 200, 'config.change')
  const base = await config(lead.web)
  const label = (name: string): string => base.config.workflow.states.find((s: any) => s.name === name)?.label ?? name

  // The lowering: the first human_only edge open to agents, and nothing else.
  const low = structuredClone(base.config)
  const edge = low.workflow.transitions.find((t: any) => t.guards?.human_only)
  delete edge.guards.human_only
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: base.config_version, config: low }, { ws: 'PA' }, WHY)
  // The plain one: a label added.
  const plain = await propose(coord.session, 'PA', 'config.change', { expected_version: base.config_version, config: { ...base.config, labels: [...base.config.labels, 'design'] } }, { ws: 'PA' }, 'Design work gets its own label.')

  // A member neither reads nor lists it.
  const member = await humanOn(lead.web, 'PA', 'mo', 'member')
  expect((await member.call('GET', `/v1/proposals/${key}`)).status).toBe(404)
  expect(want(await member.call('GET', '/v1/proposals', undefined, { workspace: 'PA' }), 200, 'proposal.list').proposals).toEqual([])

  // Approve lists both; the batch takes only the plain one.
  await page.goto('/decide?tab=approve')
  await expect(page.locator('[data-testid="approve-row"][data-kind="proposal"]')).toHaveCount(2)
  const toggle = page.getByTestId('approve-batch-toggle')
  await expect(toggle).toContainText('1 proposal')
  await toggle.click()
  const cards = page.getByTestId('proposal-card')
  await expect(cards).toHaveCount(1)
  await expect(cards.first()).toHaveAttribute('data-key', plain)

  // The plain proposal's card: no floor box.
  await page.goto(`/p/${plain}`)
  const plainCard = page.getByTestId('proposal-card')
  await expect(plainCard.getByTestId('proposal-reason')).toBeVisible()
  await expect(plainCard.getByTestId('proposal-lowers')).toHaveCount(0)
  if (shots) await shoot(page, [[plainCard, 'A config change that keeps the floor: no floor box']], `plain-${size}.png`)

  // The lowering's card lists each lowered move in the floor check's words,
  // naming states by their labels, as its title does (R445).
  await page.goto(`/p/${key}`)
  const card = page.getByTestId('proposal-card')
  const box = card.getByTestId('proposal-lowers')
  await expect(box).toContainText('This lowers the human-only floor.')
  await expect(box).toContainText('never in a batch')
  const rules = box.getByTestId('proposal-lowered')
  await expect(rules).toHaveCount(edge.from.length)
  for (const from of edge.from) await expect(rules.filter({ hasText: `Agents may now move a ticket from ${label(from)} to ${label(edge.to)}. Only people could before.` })).toHaveCount(1)
  const title = page.getByTestId('proposal-what')
  if (edge.from.length === 1) await expect(title).toHaveText(`Lower who must be a person: ${label(edge.from[0])} → ${label(edge.to)}`)
  if (shots) await shoot(page, [[title, 'Its title names the move in the workflow’s labels'], [box, 'Each lowered rule, in the workflow’s labels; approved alone']], `lowering-${size}.png`)

  // lead approves it there, alone.
  await page.reload()
  await page.getByTestId('proposal-send-bar').getByTestId('send').click()
  await expect(page.getByTestId('proposal-approved')).toBeVisible({ timeout: 15_000 })
  const now = await config(lead.web)
  expect(now.config_version).toBe(base.config_version + 1)
})
