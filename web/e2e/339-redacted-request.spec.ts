// An agent's request whose text is redacted while it waits can only be denied
// (BAT-329). Every page that decides it says so before any press, one that was
// open already too, and offers Deny, not Approve: the request's own page,
// Approve together, a document's, a workflow's and the focus's. With
// SHOTS_REDACTED_REQUEST set to a folder, each is pictured at 1280 and 390
// pixels, the first two in light and in dark.
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, want, type WebClient } from './support/api'
import { config, propose } from './support/approve'
import { arcsWorld, focusBody, focusOf } from './support/arcs'
import { undoWindow } from './support/decision'
import { proposed } from './support/docProposal'
import { expect, test } from './support/fixtures'
import { settled } from './support/settled'
import { key, scrollsSideways, setLook } from './support/ticket'

const shots = process.env.SHOTS_REDACTED_REQUEST
const phase = process.env.SHOTS_PHASE ?? 'after'
const ADDRESS = ['rosa.quill', 'customer.example'].join('@')
const ONLY = 'Its text was redacted after it was proposed, so it can only be denied.'

/** Takes the words of one field of a request out, as an admin does. */
async function redact(web: WebClient, request: string, field: string): Promise<void> {
  const targets = [{ object: 'proposal', id: request, field }]
  const plan = want(await web.call('POST', '/v1/workspaces/PA/redactions/plan', { targets }), 200, 'plan')
  want(await web.call('POST', '/v1/workspaces/PA/redactions', { targets, reason: 'an address', as_of_seq: plan.as_of_seq, idempotency_key: key('r') }), 201, 'apply')
}

/** The page in both widths, opened in each where its path is given: pictured, inside the window, and without a fault that axe finds. */
async function look(page: Page, name: string, within = 'main', open?: string) {
  for (const [width, height] of [
    [1280, 900],
    [390, 844],
  ] as const) {
    await page.setViewportSize({ width, height })
    if (open) await page.goto(open)
    await page.locator(within).last().scrollIntoViewIfNeeded()
    await settled(page)
    if (shots) await page.screenshot({ path: join(shots, `${name}-${width}-${phase}.png`), animations: 'disabled' })
    expect.soft(await scrollsSideways(page), `${name} at ${width} px scrolls sideways`).toBe(false)
    expect.soft((await new AxeBuilder({ page }).include(within).analyze()).violations, `${name} at ${width} px`).toEqual([])
  }
  await page.setViewportSize({ width: 1280, height: 900 })
}

for (const theme of ['light', 'dark'] as const) {
  test(`a request says that it can only be denied before any press, on its own page and in Approve together, in ${theme} @desktop`, async ({ leadPage: page, lead }) => {
    test.setTimeout(120_000)
    await undoWindow(page, 0)
    const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
    const ask = (pattern: string) => propose(coord.session, 'PA', 'lint_allow.add', { rule: 'email', kind: 'literal', pattern, reason: 'Receipts are tested with it' }, {}, 'The notes on receipts name it.')
    const open = await ask(ADDRESS)
    const other = await ask('help@shop.example')
    const bar = page.getByTestId('proposal-send-bar')
    const said = page.getByTestId('proposal-cannot-approve')

    // Open before the redaction, Approve chosen: the page hears of it.
    await setLook(lead, theme, { page, path: `/p/${open}` })
    await expect(bar.getByRole('button', { name: 'Approve' })).toBeEnabled()
    await redact(lead.web, open, 'body.pattern')
    await expect.soft(said).toHaveText(ONLY, { timeout: 18_000 })
    await expect.soft(page.locator('main')).not.toContainText('quill')
    await expect.soft(page.getByTestId('deny-reason')).toBeVisible()

    // Opened after it.
    await page.goto(`/p/${open}`)
    await expect(bar).toBeVisible()
    await look(page, `page-${theme}`)
    await expect.soft(said).toHaveText(ONLY)
    await expect.soft(bar.getByRole('button', { name: 'Approve' })).toHaveCount(0)
    await expect.soft(bar.getByRole('button', { name: 'Deny' })).toBeVisible()
    await page.setViewportSize({ width: 390, height: 844 })
    await expect.soft(page.getByTestId('deny-reason')).toBeEditable()
    await page.setViewportSize({ width: 1280, height: 900 })

    // In Approve together the other request is approved, this one denied.
    await page.goto('/decide?tab=approve')
    await expect.soft(page.locator(`[data-testid="approve-row"][data-id="${open}"]`)).toContainText('redacted')
    await expect(page.locator(`[data-testid="approve-row"][data-id="${other}"]`)).not.toContainText('redacted')
    await page.getByTestId('approve-batch-toggle').click()
    const card = (k: string) => page.locator(`[data-testid="proposal-card"][data-key="${k}"]`)
    await expect(card(open).getByTestId('choose-deny')).toBeVisible()
    await look(page, `together-${theme}`, `[data-testid="proposal-card"][data-key="${open}"]`)
    await expect.soft(card(open).getByTestId('proposal-cannot-approve')).toHaveText(ONLY)
    await expect.soft(card(open).getByTestId('choose-approve')).toBeDisabled()
    await expect(card(other).getByTestId('proposal-cannot-approve')).toHaveCount(0)
    await card(other).getByTestId('choose-approve').click()
    await card(open).getByTestId('choose-deny').click()
    await card(open).getByTestId('deny-reason').fill('Ask again without the address')
    await page.getByTestId('approve-batch-send-bar').getByTestId('send').click()
    await expect(page.getByTestId('approve-batch-summary')).toHaveText('2 items done.', { timeout: 15_000 })
  })
}

test('a document’s, a workflow’s and the focus’s page say it too, and offer Deny @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const arcs = await arcsWorld(lead.web)
  const f = await focusOf(lead.web)
  const focus = await propose(arcs.planner.session, 'PA', 'focus.change', { expected_version: f.version, ...focusBody(f), next: [], release: { ...f.release, name: 'Rosa’s release' } }, { ws: 'PA' }, 'It is named for its customer.')
  const d = await proposed(lead.web, 'box-d')
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  cfg.labels = [...(cfg.labels ?? []), 'rosa-quill']
  const flow = await propose(coord.session, 'PA', 'config.change', { expected_version: c.config_version, config: cfg }, { ws: 'PA' }, 'A label for her tickets.')
  await redact(lead.web, focus, 'body.release.name')
  await redact(lead.web, d.proposal, 'body.text')
  await redact(lead.web, flow, `body.config.labels[${cfg.labels.length - 1}]`)

  for (const [name, path, line, deny] of [
    ['document', `/w/PA/docs/${d.key}?proposal=${d.proposal}`, 'proposal-redacted', 'deny-reason'],
    ['workflow', `/w/PA/admin/workflow?proposal=${flow}`, 'proposal-redacted', 'deny-reason'],
    ['focus', `/w/PA/arcs/focus?proposal=${focus}`, 'fp-deny-only', 'fp-deny'],
  ] as const) {
    await page.goto(path)
    await expect(page.getByTestId('proposal-send-bar').or(page.getByTestId('fp-foot'))).toBeVisible()
    await look(page, name, 'main', path)
    await expect.soft(page.getByTestId(line), name).toContainText(ONLY)
    await expect.soft(page.getByTestId(deny), name).toBeVisible()
    await expect.soft(page.getByRole('button', { name: 'Approve', exact: true }), name).toHaveCount(0)
    if (name === 'document') continue
    // On a phone its Deny… is on the first screen, and leads to the reason.
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto(path)
    await expect(page.getByTestId(line)).toBeInViewport({ ratio: 1 })
    await page.getByRole('button', { name: 'Deny…' }).first().click()
    await expect(name === 'focus' ? page.getByTestId('fp-deny-dialog') : page.getByTestId('deny-reason')).toBeInViewport()
    if (name === 'workflow') await expect(page.getByTestId('deny-reason')).toBeFocused()
    await page.setViewportSize({ width: 1280, height: 900 })
  }
})
