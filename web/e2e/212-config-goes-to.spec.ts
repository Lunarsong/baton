// Playwright test 212 (R407, BAT-184; design decision-audience, cfg-3): a
// decision kind's Goes to. lead sets scope's Goes to in Config's Decisions
// card's picker, which offers people and roles and no agent (the server
// refuses one there); lead and role:designer are kept. design-1 then
// raises a scope decision asking lead alone: the reply's goes_to_added names role:designer, the decision asks
// lead and role:designer, it counts in the Dashboard for ines, a designer, and the
// decision page names everyone it asks.
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { chipValues, openPicker, pickIn } from './support/picker'
import { key } from './support/ticket'

test.use({ demo: false })

const Q = 'Which empty state should the Orders page show?'

const rowFor = (page: Page, words: string) => page.locator('[data-testid="needs-section"][data-section="decide"] li').filter({ hasText: words }).getByTestId('needs-row-for')

test('lead sets a kind’s Goes to in Config, and an agent’s raise of the kind asks them too', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const design = await agentOn(lead.web, 'PA', 'design-1', 'box-d', 'implementer', ['read', 'write'])
  const ines = await humanOn(lead.web, 'PA', 'ines', 'member', ['designer'])
  const scopeOf = async () => want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get').config.decision_kinds.find((k: { name: string }) => k.name === 'scope')

  // Config, Decisions: scope's row has Goes to, empty.
  await page.goto('/w/PA/admin/config')
  await page.getByTestId('cfg-edit-decisions').click()
  const dec = page.getByTestId('cfg-card-decisions')
  const scope = dec.locator('[data-testid="cfg-kinds-row"][data-name="scope"]')
  const goes = dec.getByTestId('cfg-kind-goes-scope')
  await expect.poll(() => chipValues(goes)).toEqual([])
  await expect(goes.getByTestId('picker-open')).toContainText('Only whom it asks')

  // The picker offers people and the roles a writer holds, never an agent.
  const panel = await openPicker(goes)
  await expect(panel.locator('[role="group"] > :first-child')).toHaveText([/^People · /, /^Roles · /])
  for (const v of ['ines', 'lead', 'role:designer', 'role:implementer']) await expect(panel.locator(`[role="option"][data-value="${v}"]`)).toHaveCount(1)
  await expect(panel.locator('[role="option"][data-value="design-1"]')).toHaveCount(0)
  await panel.getByRole('combobox').press('Escape')
  await expect(scope).not.toHaveAttribute('data-bad', 'true')

  // lead and the designers are kept, and the row reads them back.
  await pickIn(goes, ['lead', 'role:designer'])
  await dec.getByRole('button', { name: 'Save decisions' }).click()
  await expect(page.getByTestId('cfg-sum-decisions')).toBeVisible()
  // The card's closed line says who decides the kind now.
  await expect(page.getByTestId('cfg-sum-decisions')).toContainText('scope: lead and designer decide')
  // It leads the line, and the line fits its card at 1280, as drawn.
  if (test.info().project.name === 'desktop') expect(await page.getByTestId('cfg-sum-decisions').evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0)
  expect((await scopeOf()).goes_to).toEqual(['lead', 'role:designer'])
  await page.reload()
  await page.getByTestId('cfg-edit-decisions').click()
  await expect.poll(() => chipValues(dec.getByTestId('cfg-kind-goes-scope'))).toEqual(['lead', 'role:designer'])

  // design-1 raises scope asking lead alone: the kind adds role:designer, and the reply says so.
  const r = want(
    await design.session.call('POST', '/v1/workspaces/PA/decisions', {
      question: Q, kind: 'scope', addressee: 'lead', idempotency_key: key('raise'),
      options: [{ key: 'A', label: 'A line and a button' }, { key: 'B', label: 'A picture, a line and a button' }],
      recommendation: { option: 'B', reason: 'A new shop sees what an order will look like.' },
      fields: { context: 'A new shop opens Orders to a blank page.' },
    }),
    201,
    'decision.raise to lead',
  )
  expect(r.warnings).toContainEqual(expect.objectContaining({
    code: 'goes_to_added', field: 'addressees',
    detail: "Added role:designer to whom it asks: a 'scope' decision goes to them too (the kind's goes_to in the config).",
  }))
  const d = r.decision.key
  expect(want(await lead.web.call('GET', `/v1/decisions/${d}`), 200, 'decision.get').decision.addressees).toEqual(['lead', 'role:designer'])

  // It counts for lead and for ines, and the decision page names them all.
  expect(want(await lead.web.call('GET', '/v1/needs'), 200, 'needs.get lead').counts.decide).toBe(1)
  expect(want(await ines.call('GET', '/v1/needs'), 200, 'needs.get ines').counts.decide).toBe(1)
  await page.goto(`/d/${d}`)
  await expect(page.getByTestId('card-asked')).toContainText('design-1 asked you and designer (ines)')
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await page.goto('/')
  await expect(rowFor(page, Q)).toHaveText('for you, as designer, and lead')
})

// Review 40a F1: the Decisions line fits its card by width, not by a count
// of its parts. With handles of 40 characters, the most a handle takes, the
// kind's own audience is longer than the card at 1280: the card names the
// kind that has its own audience (review 42b S1), and the whole line is its
// title. On a phone the line wraps, whole.
test('the Decisions line fits its card at 1280 with handles of 40 characters', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const [a, b, c] = ['priyanka-ramaswamy-venkatanarayanan-lead', 'maximilian-oberhauser-schwarzenberg-dsgn', 'charlotte-fitzgerald-worthington-reviews']
  for (const h of [a, b, c]) {
    expect(h).toHaveLength(40)
    await humanOn(lead.web, 'PA', h, 'member')
  }
  const read = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const kinds = read.config.decision_kinds.map((k: { name: string }) => (k.name === 'scope' ? { ...k, goes_to: [a, b], weighs_in: [c] } : k))
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: read.config_version, config: { ...read.config, decision_kinds: kinds } }), 200, 'config.change')

  await page.goto('/w/PA/admin/config')
  const sum = page.getByTestId('cfg-sum-decisions')
  await expect(sum).toBeVisible()
  const whole = `scope: ${a} and ${b} decide; ${c} weighs in`
  if (test.info().project.name === 'desktop') {
    expect(await sum.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0)
    await expect(sum).toHaveText(/^\d+ kinds · scope has its own audience · \d+ more by role · others may answer$/)
    await expect(sum).toHaveAttribute('title', new RegExp(whole))
  } else {
    await expect(sum).toContainText(whole)
    expect(await sum.evaluate((e) => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(0)
  }
})
