// Playwright spec 152-focus-proposal (arcs plan section 6 and 7): the focus
// proposal, /w/PA/arcs/focus?proposal=KEY, as
// docs/design/arcs/focus-proposal.html draws it. An agent's proposal read
// whole: the change against the focus as it is, Now if you approve, Details
// with who approves, If you approve from focus.validate; Approve through the
// Send bar writes the next version and Focus versions name the proposal;
// Deny with a reason; Change… copies it into the draft; the levels; a stale
// proposal; and a person's own web proposal, withdrawn (R262).
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { rewrite } from './support/rewrite'
import { humanOn, want, type WebClient } from './support/api'
import { propose, proposal } from './support/approve'
import { arcsWorld, changeFocus, expect44, focusBody, focusOf, type ArcsWorld } from './support/arcs'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

async function memberAt(lead: WebClient, handle: string, arcs: 'none' | 'propose' | 'edit'): Promise<WebClient> {
  const web = await humanOn(lead, 'PA', handle, 'member')
  if (arcs !== 'none') {
    const m = want(await lead.call('GET', `/v1/workspaces/PA/members/${handle}`), 200, 'member.get')
    want(await lead.call('PATCH', `/v1/workspaces/PA/members/${handle}`, { expected_version: m.member.version, arcs }), 200, 'member.update arcs')
  }
  return web
}

/** plan-1 proposes the gift cards arc out of Next into Now 2 with at least 2 agents; its key. */
async function proposeGifts(lead: WebClient, w: ArcsWorld): Promise<string> {
  const f = await focusOf(lead)
  const b = focusBody(f)
  return propose(w.planner.session, 'PA', 'focus.change', { expected_version: f.version, ...b, now: [...(b.now as object[]), { arc: w.gifts, at_least: 2 }], next: [] }, { ws: 'PA' }, 'Gift cards ship with the release, so the phone app needs them in Now.')
}

const open = (page: Page, k: string) => page.goto(`/w/PA/arcs/focus?proposal=${k}`)

test('full: the change against the focus as it is; Approve writes the next version, and Focus versions name the proposal', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const k = await proposeGifts(lead.web, w)
  const v = (await focusOf(lead.web)).version
  // From the Arcs page through its banner, so the page read before the approval is the one that must refresh.
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('lane-now').locator(`[data-key="${w.gifts}"]`)).toHaveCount(0)
  await page.getByTestId('arcs-proposal-review').click()
  await expect(page.getByTestId('fp-page')).toContainText('Gift cards in the phone app')
  // Its title keeps the place with its number: a no-break space, so a phone never wraps the 2 alone.
  await expect(page.getByTestId('fp-page').locator('h1')).toHaveText(/^Gift cards in the phone app to Now \d$/)
  await expect(page.getByTestId('fp-why')).toContainText('Gift cards ship with the release')
  // The change: the arc out of Next and into Now 2, with Now's rows as context and the rest staying.
  const diff = page.getByTestId('fp-diff').getByTestId('fp-diff-row')
  await expect(diff.and(page.locator('[data-sign="+"]'))).not.toHaveCount(0)
  await expect(diff.and(page.locator('[data-sign="-"]'))).not.toHaveCount(0)
  await expect(diff.and(page.locator('[data-sign=""]'))).not.toHaveCount(0)
  await expect(page.getByTestId('fp-stays')).toBeVisible()
  await expect(page.getByTestId('fp-lane-now').locator(`[data-key="${w.gifts}"]`)).toBeVisible()
  await expect(page.getByTestId('fp-lane-now').locator(`[data-key="${w.checkout}"]`)).toBeVisible()
  await expect(page.getByTestId('fp-details')).toContainText(`Focus version ${v}. It is still the current version.`)
  await expect(page.getByTestId('fp-approvers')).toContainText('lead')
  await expect(page.getByTestId('fp-effects')).toBeVisible()
  await axe(page)

  // Approve, and wait out the Send bar's undo.
  await page.getByTestId('fp-approve').click()
  await expect(page.getByTestId('fp-countdown')).toContainText('Approving in')
  await expect(page.getByTestId('fp-outcome')).toContainText(`Approved: focus version ${v + 1} is saved`, { timeout: 20_000 })
  const f = await focusOf(lead.web)
  expect(f.version).toBe(v + 1)
  expect(f.now.map((r: { arc: string }) => r.arc)).toEqual([w.checkout, w.gifts])
  expect((await proposal(lead.web, k)).state).toBe('approved')

  // It still tells the change it made, with the next step and nothing left to approve.
  await expect(page.getByRole('heading', { level: 1 })).not.toHaveText('No change to the focus')
  await expect(page.getByTestId('approve-next')).toBeVisible()
  await expect(page.getByTestId('fp-review')).toHaveCount(0)
  // Back through the app's own link: the Arcs page read before shows the new focus, and the version's line names the proposal and who approved it.
  await page.getByTestId('fp-outcome').getByRole('link', { name: 'Back to Projects' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  await expect(page.getByTestId('lane-now').locator(`[data-key="${w.gifts}"]`)).toBeVisible()
  await expect(page.getByTestId('arcs-version').first()).toContainText(`proposal ${k}, approved by lead`)
  await expect(page.getByTestId('arcs-proposal')).toHaveCount(0)
})

test('deny with a reason, focus back on Deny after Cancel; Change… copies another into the draft and leaves it open', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const k = await proposeGifts(lead.web, w)
  const v = (await focusOf(lead.web)).version
  await open(page, k)
  await page.getByTestId('fp-deny').click()
  await expect(page.getByTestId('fp-deny-dialog')).toBeVisible()
  await expect(page.getByTestId('fp-deny-confirm')).toBeDisabled()
  await page.getByTestId('fp-deny-dialog').getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByTestId('fp-deny')).toBeFocused()
  await page.getByTestId('fp-deny').click()
  await page.getByTestId('fp-deny-dialog').getByLabel('Why').fill('Checkout first: the release needs it whole.')
  await page.getByTestId('fp-deny-confirm').click()
  await expect(page.getByTestId('fp-countdown')).toContainText('Denying in')
  await page.getByTestId('fp-send-now').click()
  await expect(page.getByTestId('fp-outcome')).toContainText(`${k} is denied`)
  const denied = await proposal(lead.web, k)
  expect(denied.state).toBe('denied')
  expect(denied.deny_reason).toBe('Checkout first: the release needs it whole.')
  expect((await focusOf(lead.web)).version).toBe(v)

  // Change…: another proposal copied into the draft kept in this browser; the proposal stays open.
  const k2 = await proposeGifts(lead.web, w)
  await open(page, k2)
  // Change… covers no other line: its box stays inside its sentence's, and on a phone it is a 44-pixel target (screen 3).
  const copy = page.getByTestId('fp-copy')
  const [cb, pb] = [await copy.boundingBox(), await copy.locator('xpath=..').boundingBox()]
  expect(cb!.y).toBeGreaterThanOrEqual(pb!.y - 0.5)
  expect(cb!.y + cb!.height).toBeLessThanOrEqual(pb!.y + pb!.height + 0.5)
  if (info.project.name === 'phone') await expect44(copy)
  await copy.click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs\/focus$/)
  await expect(page.getByTestId('fc-lane-now').locator(`[data-key="${w.gifts}"]`)).toBeVisible()
  expect((await proposal(lead.web, k2)).state).toBe('pending')
})

test('levels: none is refused, edit approves; a proposal the focus has moved past reads stale and cannot be approved', async ({ leadPage: page, lead, browser, baton }, info) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const k = await proposeGifts(lead.web, w)
  for (const [handle, level] of [['sam', 'none'], ['eve', 'edit']] as const) {
    const web = await memberAt(lead.web, handle, level)
    const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
    await ctx.addCookies([web.browserCookie(baton.url)])
    const other = await ctx.newPage()
    await open(other, k)
    if (level === 'none') {
      await expect(other.getByTestId('fp-refused')).toContainText('Your projects level here is none')
    } else {
      await expect(other.getByTestId('fp-approve')).toBeEnabled()
      await expect(other.getByTestId('fp-deny')).toBeVisible()
      await expect(other.getByTestId('fp-approvers')).toContainText('eve')
    }
    await axe(other)
    await ctx.close()
  }
  // The focus moves on: the proposal is against an older version.
  await changeFocus(lead.web, (b) => ({ ...b, now_max: 4 }))
  await open(page, k)
  await expect(page.getByTestId('fp-stale')).toBeVisible()
  await expect(page.getByTestId('fp-approve')).toBeDisabled()
  await axe(page)
})

// R281: the offer reads the proposal's may_approve, never the arcs level.
test('at edit level, a proposal whose may_approve is absent shows no Waits on you, Change… or Approve; Deny… stays (R281)', async ({ lead, browser, baton }, info) => {
  const w = await arcsWorld(lead.web)
  const k = await proposeGifts(lead.web, w)
  const web = await memberAt(lead.web, 'ivy', 'edit')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([web.browserCookie(baton.url)])
  const other = await ctx.newPage()
  // The server's view, less may_approve: what a viewer the approval would refuse reads.
  await other.route((u) => u.pathname === `/v1/proposals/${k}`, (route) =>
    rewrite(route, (json) => {
      expect(json.proposal.may_approve).toBe(true)
      delete json.proposal.may_approve
    }),
  )
  await open(other, k)
  const fp = other.getByTestId('fp-page')
  await expect(other.getByTestId('fp-deny')).toBeVisible()
  await expect(other.getByTestId('fp-approve')).toHaveCount(0)
  await expect(other.getByTestId('fp-copy')).toHaveCount(0)
  await expect(fp.getByText('Waits on you', { exact: true })).toHaveCount(0)
  await expect(fp).toContainText('You can’t approve it; you can deny it.')
  await ctx.close()
})

// R262: a person reads their own web focus proposal and withdraws it while open.
test('a person’s own web proposal: Withdraw in place of Approve and Deny, and withdrawn (R262)', async ({ lead, browser, baton }, info) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const v = (await focusOf(lead.web)).version
  const ria = await memberAt(lead.web, 'ria', 'propose')
  const f = await focusOf(lead.web)
  const b = focusBody(f)
  const k = want(await ria.call('POST', '/v1/workspaces/PA/proposals', { idempotency_key: `ria-${Date.now()}`, operation: 'focus.change', params: { ws: 'PA' }, body: { expected_version: f.version, ...b, now: [...(b.now as object[]), { arc: w.gifts, at_least: 1 }], next: [], now_max: 4 }, reason: 'So gift cards ship with the release.' }), 201, 'proposal.create from the web').proposal.key
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([ria.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await open(page, k)
  // The change's place column holds its longest place on one line, clear of the words beside it.
  const row = page.getByTestId('fp-diff').getByTestId('fp-diff-row').filter({ hasText: 'Projects in Now' }).first()
  await expect(row).toBeVisible()
  const place = await row.evaluate((li) => {
    const [m, pl, tx] = Array.from(li.children) as HTMLElement[]
    const r = document.createRange()
    r.selectNodeContents(pl)
    const boxes = Array.from(r.getClientRects())
    r.selectNodeContents(m)
    return { lines: new Set(boxes.map((x) => Math.round(x.top))).size, left: Math.min(...boxes.map((x) => x.left)), right: Math.max(...boxes.map((x) => x.right)), sign: r.getBoundingClientRect().right, words: tx.getBoundingClientRect().left }
  })
  expect(place.lines).toBe(1)
  expect(place.right).toBeLessThanOrEqual(place.words)
  expect(place.sign + 4).toBeLessThanOrEqual(place.left)
  await expect(page.getByTestId('fp-withdraw')).toBeVisible()
  await expect(page.getByTestId('fp-approve')).toHaveCount(0)
  await expect(page.getByTestId('fp-deny')).toHaveCount(0)
  await axe(page)
  await page.getByTestId('fp-withdraw').click()
  await expect(page.getByTestId('fp-withdraw-dialog')).toBeVisible()
  await page.getByTestId('fp-withdraw-dialog').getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByTestId('fp-withdraw')).toBeFocused()
  await page.getByTestId('fp-withdraw').click()
  await page.getByTestId('fp-withdraw-confirm').click()
  await expect(page.getByTestId('fp-outcome')).toContainText(`${k} is withdrawn`)
  expect((await proposal(lead.web, k)).state).toBe('withdrawn')
  expect((await focusOf(lead.web)).version).toBe(v)
  await ctx.close()
})

test('a person’s own proposal is neither their Arcs banner nor a row on their Approve page (R262)', async ({ lead, browser, baton }, info) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const theirs = await proposeGifts(lead.web, w)
  const tom = await memberAt(lead.web, 'tom', 'edit')
  const b = focusBody(await focusOf(lead.web))
  const own = want(await tom.call('POST', '/v1/workspaces/PA/proposals', { idempotency_key: `tom-${Date.now()}`, operation: 'focus.change', params: { ws: 'PA' }, body: { ...b, expected_version: (await focusOf(lead.web)).version, loose_at: 3 }, reason: 'Loose work after the second arc.' }), 201, 'proposal.create from the web').proposal.key
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([tom.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto('/w/PA/arcs')
  await expect(page.getByTestId('arcs-proposal-head')).toHaveText(/^plan-1 proposes /)
  await expect(page.getByTestId('arcs-proposal')).not.toContainText('more proposal')
  await page.goto('/decide?tab=approve')
  const rows = page.locator('[data-testid="approve-row"]:not([data-kind="approval"])')
  await expect(rows).toHaveCount(1)
  await expect(rows).toContainText(theirs)
  await expect(rows).not.toContainText(own)
  await ctx.close()
})
