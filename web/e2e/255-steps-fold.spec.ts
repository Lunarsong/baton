// Playwright spec 255-steps-fold (BAT-241, BAT-D111, BAT-D113): while a
// project is built, a step's closed tickets fold into one line at its foot,
// "3 closed as won't fix", and leave its count ("5 of 5 done"); opened, each
// follows with its reason and "Replaced by PA-n". The plan's head reads
// "15 tickets · 5 won't fix", and How it is going counts the same. Steps
// fold by a mode: finished (the product's default) folds a step with
// nothing left to do; all_but_active folds every step but one being worked
// or waiting on the viewer. A folded step still shows a ticket waiting on a
// person or a decision. The workspace sets the default on Config; each
// person may choose otherwise on the plan's fold row, saved on their
// account. A step's own choice lasts the tab's session; a #step- link opens
// its step. Open all and Close all sit on the fold row.
//
// STEPS_SHOTS names a folder for the pictures (Graphite dark).
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { claimMove, move, raise, TO_APPROVAL } from './support/decision'
import { expect, test, type Lead } from './support/fixtures'
import { addLink, addWait, moveTo, toApproval } from './support/needs'
import { key, setLook } from './support/ticket'

test.use({ demo: false })

const SHOTS = process.env.STEPS_SHOTS
type Kind = 'done' | 'wont' | 'held' | 'review' | 'ready' | 'backlog'
interface T { title: string; kind: Kind; reason?: string; wait?: 'me' | 'other'; supersedes?: string }
interface Step { text: string; when: string; settle?: string; tickets: T[] }

const STEPS: Step[] = [
  { text: 'A shopper enters a gift card at checkout', when: 'In a test shop a gift card number is taken on the payment step, and a wrong one is turned away before any charge.', settle: 'https://ci.example.org/runs/9512', tickets: [
    { title: 'Gift card number field on the payment step', kind: 'done' },
    { title: 'Check a gift card number before charging it', kind: 'done' },
    { title: 'Scan a gift card with the phone camera', kind: 'wont', reason: 'The web checkout has no camera; the phone app arc takes it.' },
  ] },
  { text: 'Totals the server trusts', when: 'The payment call charges the server’s total, the gift card’s share first, rounded half up to the cent.', settle: 'https://ci.example.org/runs/9518', tickets: [
    { title: 'Subtract the card’s balance from the order total', kind: 'done' },
    { title: 'Round the gift card’s share half up to the cent', kind: 'done' },
    { title: 'Show what each card pays before paying', kind: 'done' },
    { title: 'Split one payment between two cards', kind: 'done', supersedes: 'Two payment intents for each order' },
    { title: 'Roll back both charges when one fails', kind: 'done' },
    { title: 'Two payment intents for each order', kind: 'wont', reason: 'One split payment does it; see the ticket that replaced it.' },
    { title: 'Recompute the totals in the browser', kind: 'wont', reason: 'The server’s total is the one charged.' },
    { title: 'Cache the totals for each basket', kind: 'wont', reason: 'Totals are cheap to compute; nothing to cache.' },
  ] },
  { text: 'Receipts and order emails say what the card paid', when: 'A shopper reads on the receipt and in the email how much the gift card paid and which card it was.', tickets: [
    { title: 'Keep the card’s last digits on the order', kind: 'done' },
    { title: 'Gift card line on the receipt', kind: 'held' },
    { title: 'Gift card line in the order email', kind: 'review' },
    { title: 'Receipts as PDFs with the card’s logo', kind: 'wont', reason: 'Receipts stay text this quarter.' },
  ] },
  { text: 'A refund goes back to the gift card first', when: 'Refunding an order paid partly by gift card puts the card’s share back on the card.', tickets: [
    { title: 'Read a refund’s cards from the order', kind: 'done' },
    { title: 'Refund the gift card, then the bank card', kind: 'ready', wait: 'me' },
    { title: 'Refund a partly used card', kind: 'backlog' },
  ] },
  { text: 'Asking for a balance again and again can’t run up the bill', when: 'A balance asked for again within moments is answered without calling the provider, and a client asking too often is told to wait.', tickets: [
    { title: 'Turn away a client that asks too often', kind: 'ready', wait: 'other' },
    { title: 'Keep a card’s balance for 30 seconds', kind: 'review' },
  ] },
  { text: 'Finance sees every gift card charge', when: 'The finance export lists each gift card charge beside the order it paid.', tickets: [] },
]

async function world(lead: Lead) {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const impl1 = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await humanOn(lead.web, 'PA', 'ops', 'member')
  const arc = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'arc', title: 'Gift cards at checkout', priority: 'normal', idempotency_key: key('arc') }), 201, 'ticket.create arc').ticket.key as string
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(planner.session, arc, 'shaping'), 200, 'claim and shape')
  for (const s of STEPS) want(await planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: s.text, done_when: s.when, idempotency_key: key('item') }), 201, 'item.add')
  want(await move(planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release')
  const placed = await move(lead.web, arc, 'building', { place: 'now:1' })
  if (placed.status !== 200) want(await move(lead.web, arc, 'building'), 200, 'approve the plan')
  let items = want(await lead.web.call('GET', `/v1/tickets/${arc}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string; text: string; version: number; position: number }[]
  items = [...items].sort((a, b) => a.position - b.position)
  const keys = new Map<string, string>()
  const plan: { open: { A: boolean; C: boolean }; tickets: { key: string; kind: Kind; reason?: string; wait?: string; by?: string }[] }[] = []
  for (const [i, s] of STEPS.entries()) {
    const row: (typeof plan)[number] = { open: { A: i === 2 || i === 3, C: !s.settle }, tickets: [] }
    for (const t of s.tickets) {
      const k = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: t.title, priority: 'normal', parent: arc, fields: { from_item: items[i]!.id }, summary: { goal: `${t.title}, as the shopper expects.` }, idempotency_key: key('step') }), 201, 'ticket.create from a step').ticket.key as string
      keys.set(t.title, k)
      if (t.kind === 'done') {
        await toApproval(lead.web, k)
        await moveTo(lead.web, k, 'approved')
        await moveTo(lead.web, k, 'done', { fields: { merged_revision: 'a1b2c3d4' } })
      } else if (t.kind === 'wont') await moveTo(lead.web, k, 'wont-fix', { fields: { wont_fix_reason: t.reason } })
      else if (t.kind === 'held') {
        await moveTo(lead.web, k, 'ready')
        want(await claimMove(impl1.session, k, 'in-progress'), 200, 'held by impl-1')
      } else if (t.kind === 'review') for (const [to, extra] of TO_APPROVAL.slice(0, 3)) await moveTo(lead.web, k, to, extra)
      else if (t.kind === 'ready') await moveTo(lead.web, k, 'ready')
      if (t.wait === 'me') await raise(impl1.session, { question: 'An expired gift card’s share: back to the card, or to the bank card?', addressee: 'lead', blocks: [k], options: [{ key: 'A', label: 'Back to the card, reopened for 30 days' }, { key: 'B', label: 'To the bank card' }], recommendation: { option: 'A', reason: 'What the terms page promises.' } })
      if (t.wait === 'other') await addWait(lead.web, k, { kind: 'actor', target: 'ops', reason: 'confirm the limit against the provider’s terms' })
      row.tickets.push({ key: k, kind: t.kind, reason: t.reason, wait: t.wait })
    }
    plan.push(row)
  }
  for (const s of STEPS) for (const t of s.tickets) if (t.supersedes) await addLink(lead.web, keys.get(t.title)!, { kind: 'supersedes', target: keys.get(t.supersedes)! })
  for (const r of plan) for (const t of r.tickets) if (t.kind === 'wont') t.by = [...keys].find(([title]) => STEPS.some((s) => s.tickets.some((x) => x.title === title && x.supersedes && keys.get(x.supersedes) === t.key)))?.[1]
  // Steps 1 and 2 settled done with their evidence.
  for (const [i, s] of STEPS.entries()) {
    if (!s.settle) continue
    want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${items[i]!.id}`, { expected_version: items[i]!.version, state: 'done', fields: { confidence: 'verified', evidence: [{ url: s.settle, url_kind: 'ci_run' }] }, idempotency_key: key('settle') }), 200, 'item done')
  }
  return { arc, plan, items }
}

const axe = async (page: Page) => (await new AxeBuilder({ page }).include('[data-testid="arc-plan"]').analyze()).violations

async function openPlan(page: Page, arc: string, hash = '') {
  await page.goto(`/t/${arc}${hash}`)
  await expect(page.getByTestId('arc-plan').getByTestId('arc-item')).toHaveCount(STEPS.length)
  await expect(page.getByTestId('arc-folded-count')).toBeVisible()
}

const steps = (page: Page) => page.getByTestId('arc-plan').getByTestId('arc-item')
const folded = (page: Page) => steps(page).evaluateAll((ss) => ss.map((s) => s.getAttribute('data-folded') === 'true'))
const foldedAre = (page: Page, want: boolean[]) => expect.poll(() => folded(page)).toEqual(want)
const ownFold = async (lead: Lead) => want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person.fold_steps

async function shoot(page: Page, name: string) {
  if (!SHOTS) return
  mkdirSync(SHOTS, { recursive: true })
  await page.evaluate(() => { for (const e of Array.from(document.querySelectorAll<HTMLElement>('body *'))) { const p = getComputedStyle(e).position; if (p === 'sticky' || p === 'fixed') e.style.position = 'static' } })
  const box = await page.getByTestId('arc-plan').evaluate((e) => { const r = e.getBoundingClientRect(); return { x: r.left + scrollX, y: r.top + scrollY, width: r.width, height: r.height } })
  await page.screenshot({ path: join(SHOTS, `${page.viewportSize()!.width}-${name}-plan.png`), fullPage: true, clip: box })
}

test('closed tickets fold into a line and leave the counts; finished steps fold by default; the person’s own mode, Open all, Close all, the tab’s choices and a #step- link', async ({ lead, leadPage: page }) => {
  test.setTimeout(300_000)
  const w = await world(lead)
  await setLook(lead, { palette: 'graphite', theme: 'dark' })
  await openPlan(page, w.arc)

  // The head and How it is going count the tickets not closed, then the closed ones in their label's words.
  await expect(page.getByTestId('arc-plan-head')).toContainText("2 of 6 steps done · 15 tickets · 5 won't fix")
  await expect(page.getByTestId('arc-going')).toContainText('From its 15 tickets')
  // finished, the product's default: the two settled steps fold.
  await foldedAre(page, [true, true, false, false, false, false])
  await expect(page.getByTestId('arc-folded-count')).toHaveText('2 of 6 steps folded')
  await expect(steps(page).nth(1).getByTestId('arc-step-state')).toContainText('5 of 5 done')
  await expect(steps(page).nth(1).getByTestId('arc-child')).toHaveCount(0)
  await expect(steps(page).nth(2).getByTestId('arc-closed-fold')).toHaveText("1 closed as won't fix")
  await expect(steps(page).nth(2).getByTestId('arc-child')).toHaveCount(3)
  await expect(page.getByTestId('arc-fold-finished')).toHaveAttribute('aria-pressed', 'true')
  expect(await axe(page)).toEqual([])
  await shoot(page, 'C')

  // Step 2 opened: its closed line, opened, lists each with its reason and what replaced it.
  await steps(page).nth(1).getByTestId('arc-step-fold').click()
  await expect(steps(page).nth(1)).toHaveAttribute('data-folded', 'false')
  const line = steps(page).nth(1).getByTestId('arc-closed-fold')
  await expect(line).toHaveText("3 closed as won't fix")
  await expect(line).toHaveAttribute('aria-expanded', 'false')
  await line.click()
  await expect(line).toHaveAttribute('aria-expanded', 'true')
  const closed = steps(page).nth(1).getByTestId('arc-closed-child')
  await expect(closed).toHaveCount(3)
  const replaced = w.plan[1]!.tickets.find((t) => t.by)!
  await expect(closed.filter({ hasText: replaced.key }).getByTestId('arc-closed-why')).toHaveText(`Replaced by ${replaced.by} · One split payment does it; see the ticket that replaced it.`)
  await expect(closed.nth(2).getByTestId('arc-closed-why')).toHaveText('Totals are cheap to compute; nothing to cache.')
  // The closed row's own link is its row; Replaced by is a link of its own, on top, which leaves the row's link its title.
  const closedRow = closed.filter({ hasText: replaced.key })
  await closedRow.getByRole('link').first().click({ trial: true, timeout: 3000 })
  await expect(closedRow.getByRole('link', { name: replaced.by!, exact: true })).toHaveAttribute('href', `/t/${replaced.by}`)
  await closedRow.getByRole('link', { name: replaced.by!, exact: true }).click({ trial: true, timeout: 3000 })
  expect(await axe(page)).toEqual([])
  await shoot(page, 'wontfix-open')

  // A step's own choice lasts the tab's session.
  await page.reload()
  await openPlan(page, w.arc)
  await foldedAre(page, [true, false, false, false, false, false])

  // The person's own mode, saved on their account: all but the step being worked (3) and the one waiting on them (4).
  await page.getByTestId('arc-fold-all_but_active').click()
  await expect(page.getByTestId('arc-fold-all_but_active')).toHaveAttribute('aria-pressed', 'true')
  await expect.poll(() => ownFold(lead)).toBe('all_but_active')
  await foldedAre(page, [true, false, false, false, true, true])
  // A folded step keeps a ticket waiting on a person, and says what is in review.
  await expect(steps(page).nth(4).getByTestId('arc-step-state')).toContainText('0 of 2 done, 1 in review')
  await expect(steps(page).nth(4).getByTestId('arc-child')).toHaveCount(1)
  await expect(steps(page).nth(4).getByTestId('arc-child')).toContainText('waits on ops')

  // Close all and Open all, from the keyboard: both stay on the row, so the one pressed keeps the focus.
  const closeAll = page.getByTestId('arc-close-all')
  const openAll = page.getByTestId('arc-open-all')
  // Drawn as the design's plain accent words: no underline, weight 600, a target at least 24 pixels tall.
  await expect(openAll).toHaveCSS('text-decoration-line', 'none')
  await expect(openAll).toHaveCSS('font-weight', '600')
  expect((await openAll.boundingBox())!.height).toBeGreaterThanOrEqual(24)
  await closeAll.focus()
  await page.keyboard.press('Enter')
  await foldedAre(page, [true, true, true, true, true, true])
  await expect.soft(closeAll).toBeFocused()
  await openAll.focus()
  await page.keyboard.press('Enter')
  await foldedAre(page, [false, false, false, false, false, false])
  await expect.soft(openAll).toBeFocused()
  // Close all, then a mode chosen: the mode's folding shows again.
  await closeAll.click()
  await foldedAre(page, [true, true, true, true, true, true])
  await page.getByTestId('arc-fold-finished').click()
  await foldedAre(page, [true, true, false, false, false, false])
  await expect.poll(() => ownFold(lead)).toBe('workspace')
  // Then a #step- link opens its step.
  await closeAll.click()
  const first = w.items.find((i) => i.text === STEPS[0]!.text)!.id
  await openPlan(page, w.arc, `#step-${encodeURIComponent(first)}`)
  await expect.poll(async () => (await folded(page))[0]).toBe(false)
  expect(await axe(page)).toEqual([])
})

test('the workspace’s default on Config, and a person back on it', async ({ lead, leadPage: page }) => {
  test.setTimeout(300_000)
  const w = await world(lead)
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: cfg.config_version, config: { ...cfg.config, fold_steps: 'all_but_active' } }), 200, 'config.change fold_steps')
  await setLook(lead, { palette: 'graphite', theme: 'dark' })
  await openPlan(page, w.arc)
  await foldedAre(page, [true, true, false, false, true, true])
  await expect(page.getByTestId('arc-fold-all_but_active')).toHaveAttribute('aria-pressed', 'true')
  // The workspace's default is marked in words, and the row fits the page.
  await expect(page.getByTestId('arc-fold-all_but_active')).toHaveText('All but active (default)')
  await expect(page.getByTestId('arc-fold-all_but_active')).toHaveAccessibleDescription('The workspace’s default fold')
  await expect(page.getByTestId('arc-fold-finished')).toHaveText('Finished')
  expect(await page.getByTestId('arc-fold-row').evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true)
  await shoot(page, 'A')
  // The person's own finished comes first; choosing the workspace's mode again follows the workspace.
  await page.getByTestId('arc-fold-finished').click()
  await foldedAre(page, [true, true, false, false, false, false])
  await expect.poll(() => ownFold(lead)).toBe('finished')
  await page.getByTestId('arc-fold-all_but_active').click()
  await expect.poll(() => ownFold(lead)).toBe('workspace')
  await foldedAre(page, [true, true, false, false, true, true])

  // A refused save: the mode goes back to the saved one, and the row says so.
  await page.route('**/v1/me', (r) =>
    r.request().method() === 'PATCH'
      ? r.fulfill({ status: 409, contentType: 'application/problem+json', body: JSON.stringify({ type: 'about:blank', title: 'Conflict', status: 409, code: 'version_conflict', detail: 'Your account changed meanwhile.' }) })
      : r.continue(),
  )
  await page.getByTestId('arc-fold-finished').click()
  await expect(page.getByTestId('arc-fold-error')).toHaveText('Finished could not be saved, so the saved fold shows. Your account changed meanwhile.')
  await expect(page.getByTestId('arc-fold-all_but_active')).toHaveAttribute('aria-pressed', 'true')
  await foldedAre(page, [true, true, false, false, true, true])
  expect(await axe(page)).toEqual([])
})
