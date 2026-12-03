// Playwright test p04 (the polish batch, round 0; ruling R92): every card
// with a send bar has exactly one primary action, and no two of its
// controls carry the same label. On /approve and /p/:key the one action is
// the bar's Approve; Deny… on the card asks for the reason and turns the
// bar into Deny. In the Approve tab's batch each card chooses Approve or
// Deny and the batch's bar says Send. A decision card keeps its
// option-then-Send pattern.
import type { Locator } from '@playwright/test'
import { agentOn, want } from './support/api'
import { askToEnrol, config, propose } from './support/approve'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'

/**
 * The visible buttons in the scopes: their labels (the aria-label, else the
 * text) have no duplicate, and exactly one is the send action (a primary
 * or danger button, the kit's data-variant); that one's label.
 */
async function oneAction(scopes: Locator[], what: string): Promise<string> {
  // Each button once, though scopes may nest: the bar is the card's footer
  // on /approve and /p/:key (critique C-09).
  const seen = new Set<string>()
  const buttons: { name: string; variant: string }[] = []
  for (const sc of scopes) {
    const found = await sc.locator('button').evaluateAll((bs) =>
      bs
        .filter((b) => (b as HTMLElement).checkVisibility())
        .map((b) => {
          const el = b as HTMLElement
          el.dataset.p04 ??= Math.random().toString(36).slice(2)
          return { id: el.dataset.p04, name: (b.getAttribute('aria-label') ?? b.textContent ?? '').replace(/\s+/g, ' ').trim(), variant: b.getAttribute('data-variant') ?? '' }
        }),
    )
    for (const b of found) {
      if (seen.has(b.id)) continue
      seen.add(b.id)
      buttons.push({ name: b.name, variant: b.variant })
    }
  }
  const names = buttons.map((b) => b.name)
  expect(names.filter((n, i) => names.indexOf(n) !== i), `${what}: no two controls share a label (${names.join(' | ')})`).toEqual([])
  const actions = buttons.filter((b) => b.variant === 'primary' || b.variant === 'danger')
  expect(actions.map((b) => b.name), `${what}: one primary action`).toHaveLength(1)
  return actions[0].name
}

test('/approve and /p/:key: one Approve, in the bar; Deny… asks why and the bar says Deny @webkit', async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])

  // /approve.
  const ask = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-q' })
  await page.goto('/approve')
  await page.getByTestId('approve-code').fill(ask.userCode)
  await page.getByTestId('approve-code-go').click()
  const card = page.getByTestId('request-card')
  const bar = page.getByTestId('approve-send-bar')
  await expect(card).toHaveAttribute('data-state', 'pending')
  expect(await oneAction([card, bar], '/approve')).toBe('Approve')
  await card.getByTestId('choose-deny').click()
  await expect(card.getByTestId('deny-reason')).toBeFocused()
  expect(await oneAction([card, bar], '/approve, denying')).toBe('Deny')
  // Don't deny goes back to approving.
  await card.getByTestId('cancel-deny').click()
  await expect(card.getByTestId('deny-reason')).toHaveCount(0)
  expect(await oneAction([card, bar], '/approve, back')).toBe('Approve')

  // /p/:key.
  const before = await config(lead.web)
  const key = await propose(coord.session, 'PA', 'config.change', { expected_version: before.config_version, config: { ...before.config, labels: [...(before.config.labels ?? []), 'web-ui'] } }, { ws: 'PA' }, 'A label for the web UI.')
  await page.goto(`/p/${key}`)
  const pc = page.getByTestId('proposal-card')
  const pbar = page.getByTestId('proposal-send-bar')
  await expect(pc).toHaveAttribute('data-state', 'pending')
  expect(await oneAction([pc, pbar], '/p/:key')).toBe('Approve')
  await pc.getByTestId('choose-deny').click()
  expect(await oneAction([pc, pbar], '/p/:key, denying')).toBe('Deny')
})

test("the Approve tab's batch: each card chooses, the batch's bar sends; a decision card keeps option-then-Send", async ({ leadPage: page, baton, lead }) => {
  test.setTimeout(90_000)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const m = want(await lead.web.call('GET', '/v1/workspaces/PA/members/impl-1'), 200, 'member.get').member
  await propose(coord.session, 'PA', 'member.update', { expected_version: m.version, roles: ['implementer', 'reviewer'] }, { ws: 'PA', handle: 'impl-1' }, 'impl-1 reviews too.')
  await askToEnrol(baton, { agent: 'impl-1', host: 'box-b', workspaces: [{ workspace: 'PA', role: 'implementer' }] })

  await page.goto('/decide?tab=approve')
  await page.getByTestId('approve-batch-toggle').click()
  const bar = page.getByTestId('approve-batch-send-bar')
  for (const id of ['request-card', 'proposal-card']) {
    const c = page.getByTestId(id)
    await expect(c).toBeVisible()
    expect(await oneAction([c, bar], `the batch's ${id}`)).toMatch(/^Send/)
  }

  // A decision card on its page: options, then the one Send in the bar
  // docked under it (decision.html).
  const d = await raise(impl.session, { question: 'Round each line, or the total?' })
  await page.goto(`/d/${d.key}`)
  const dc = page.getByTestId('decision-card')
  await expect(dc).toBeVisible()
  expect(await oneAction([dc, page.getByTestId('send-bar')], 'a decision card')).toBe('Send')
})
