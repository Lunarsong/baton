// Playwright spec 305-sort-steps (BAT-182, BAT-D125): on a project's page
// one press asks the agent that wrote the plan to put the tickets that are
// on no step where they belong. The agent, a real client session, sees the
// ask in baton needs and does the job from the ask's own text alone, a held
// ticket's refusal among it; it answers, and the page says what it did and
// what is left without a reload. Two people pressing at once ask once. A
// viewer sees no line, a planner with no connection gives no button, and
// with every ticket on a step the answer stands alone in the list's place.
// A ticket's own page reads its project's plan and the project once each.
//
// SORT_STEPS_SHOTS names a folder for the pictures: 1280, 960 and 390
// pixels, light and dark.
import AxeBuilder from '@axe-core/playwright'
import { execFile } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, symlinkSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import type { Browser, Page, TestInfo } from '@playwright/test'
import { agentOn, humanOn, want, type AgentSession, type WebClient } from './support/api'
import { child, heldChild, newArc, shape } from './support/arcs'
import { move } from './support/decision'
import { binary } from './support/env'
import { expect, test, type Lead } from './support/fixtures'
import { moveTo, toApproval } from './support/needs'
import { key, setLook } from './support/ticket'

const SHOTS = process.env.SORT_STEPS_SHOTS
const STEPS = ['Enter a gift card at checkout', 'Gift card balance on the account page', 'Refunds go back to the gift card', 'Support can look a gift card up']
/** The tickets on no step, each with the step it belongs to, 0 for none: one is finished, and one is held. */
const LOOSE: [string, number][] = [
  ['A spent card still shows a balance for a minute', 2],
  ['Balance page is blank for a card with no uses', 2],
  ['Terms page names the old card partner', 0],
  ['Refund email names the wrong card', 3],
  ['Order search ignores middle names', 0],
  ['Field accepts spaces in the card number', 1],
  ['Balance is read twice on each visit', 2],
  ['Partial refund goes to the bank card', 3],
]

interface World {
  arc: string
  planner: AgentSession
  /** The tickets on no step, in LOOSE's order. */
  loose: string[]
  /** What the project's questions are, newest first. */
  asks: () => Promise<any[]>
}

/** A project being built, its plan by the agent name, with a ticket on step 1 and tickets on none: the first is done, the last is held by impl-1. */
async function world(lead: Lead, { steps = STEPS, loose = LOOSE.map(([t]) => t), title = 'Gift cards at checkout', name = 'plan-1' } = {}): Promise<World> {
  const planner = await agentOn(lead.web, 'PA', name, 'box-p', 'coordinator')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  // Its person has confirmed the planner's connection: a question to it reaches someone.
  want(await lead.web.call('POST', `/v1/agents/${name}/connections/${planner.connectionId}/confirm`, { expected_version: want(await lead.web.call('GET', `/v1/agents/${name}/connections/${planner.connectionId}`), 200, 'connection.get').connection.version }), 200, 'connection.confirm')
  const arc = await newArc(lead.web, title)
  await shape(lead.web, planner, arc, steps)
  want(await move(lead.web, arc, 'building'), 200, 'approve plan')
  const items = want(await lead.web.call('GET', `/v1/tickets/${arc}/items?state=all&limit=50`), 200, 'item.list').items
  // The planner owns the steps it wrote, and moves a held ticket onto one of those; step 3 is lead's now, so the held ticket needs the project's claim.
  want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${items[2].id}`, { expected_version: items[2].version, fields: { owner: 'lead' }, idempotency_key: key('owner') }), 200, 'item.update owner')
  want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Gift card field in the order summary', priority: 'normal', parent: arc, fields: { from_item: items[0].id }, summary: { goal: 'A shopper enters a card.' }, idempotency_key: key('on-step') }), 201, 'a ticket on a step')
  const made: string[] = []
  for (const t of loose.slice(0, -1)) made.push(await child(lead.web, arc, t))
  made.push(await heldChild(lead.web, impl, arc, loose.at(-1)!))
  if (made.length > 1) {
    await toApproval(lead.web, made[0]!)
    await moveTo(lead.web, made[0]!, 'approved')
    await moveTo(lead.web, made[0]!, 'done', { fields: { merged_revision: 'a1b2c3d4' } })
  }
  return { arc, planner, loose: made, asks: async () => want(await lead.web.call('GET', `/v1/tickets/${arc}/entries?type=question&state=all&limit=50`), 200, 'entry.list').entries }
}

/** plan-1's real client on a machine of its own: runs a line as a shell does, with baton on its path. */
async function client(lead: Lead) {
  const dir = mkdtempSync(join(tmpdir(), 'baton-sort-'))
  symlinkSync(binary(), join(dir, 'baton'))
  const added = want(await lead.web.call('POST', '/v1/agents/plan-1/connections', { host_label: 'box-q', workspaces: ['PA'], scopes: ['read', 'write'], responsible: 'lead' }), 201, 'connection.add')
  const run = (line: string) =>
    new Promise<{ code: number; out: string }>((done) =>
      execFile('bash', ['-c', line], { env: { ...process.env, PATH: `${dir}:${process.env.PATH}`, BATON_CONFIG_DIR: join(dir, 'config') }, maxBuffer: 1 << 24 }, (e, stdout, stderr) => done({ code: e ? 1 : 0, out: stdout + stderr })),
    )
  const ok = async (line: string) => {
    const r = await run(line)
    if (r.code) throw new Error(`${line}\n${r.out}`)
    return r.out
  }
  await ok(`baton enroll --server ${lead.web.baton.apiUrl} --host-label box-q --code ${added.enrolment_code}`)
  await ok('baton session start --role PA=coordinator')
  return { run, ok, json: async (line: string) => JSON.parse(await ok(line)), end: () => rmSync(dir, { recursive: true, force: true }) }
}

const line = (page: Page) => page.getByTestId('arc-sort')
const wide = (page: Page) => (page.viewportSize()?.width ?? 0) > 500
const fits = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBe(0)

/** The line and what is around it, at each width and theme; the page is left as it was. */
async function shoot(page: Page, lead: Lead, name: string) {
  await fits(page)
  if (!SHOTS) return
  mkdirSync(SHOTS, { recursive: true })
  const was = page.viewportSize()!
  for (const theme of ['light', 'dark'] as const)
    for (const width of wide(page) ? [1280, 960] : [390]) {
      await page.setViewportSize({ width, height: 844 })
      await setLook(lead, theme, { page })
      await expect(line(page)).toBeVisible()
      await line(page).evaluate((el) => window.scrollTo(0, el.getBoundingClientRect().top + window.scrollY - 300))
      await fits(page)
      await page.screenshot({ path: join(SHOTS, `${width}-${name}-${theme}.png`) })
    }
  await page.setViewportSize(was)
}

async function pageOf(browser: Browser, info: TestInfo, who: WebClient): Promise<Page> {
  const ctx = await browser.newContext({ ...info.project.use, baseURL: who.baton.url })
  await ctx.addCookies([who.browserCookie(who.baton.url)])
  return ctx.newPage()
}

test('one press asks the planner, who sorts the tickets from the ask alone, and the page says what it did', async ({ browser, leadPage: page, lead }, info) => {
  test.setTimeout(240_000)
  const w = await world(lead)
  const agent = await client(lead)
  try {
    const mira = await humanOn(lead.web, 'PA', 'mira', 'admin')
    const other = await pageOf(browser, info, mira)
    for (const p of [page, other]) {
      await p.goto(`/t/${w.arc}`)
      await expect(line(p)).toContainText('8 tickets are on no step. plan-1 wrote the plan and can put each where it belongs.')
    }
    const button = (p: Page) => line(p).getByRole('button', { name: 'Ask plan-1 to sort them' })
    expect((await new AxeBuilder({ page }).include('[data-testid="arc-sort"]').analyze()).violations).toEqual([])
    await shoot(page, lead, 'offer')

    // Two people press at once: plan-1 is asked once, both pages say so, and neither is refused.
    await Promise.all([button(page).click(), button(other).click()])
    for (const p of [page, other]) {
      await expect(p.getByTestId('arc-sort-said')).toHaveText('plan-1 was asked to put 8 tickets on steps, just now.')
      await expect(line(p).getByRole('button')).toHaveCount(0)
      await expect(line(p).getByRole('alert')).toHaveCount(0)
    }
    await expect(page.getByTestId('arc-sort-said')).toBeFocused()
    expect(await w.asks()).toHaveLength(1)
    await other.context().close()
    await shoot(page, lead, 'asked')

    // The agent, from here on, knows what baton needs printed and what the ask says, and nothing else.
    const needs = await agent.ok('baton needs')
    expect(needs).toContain(`Put the 8 tickets of ${w.arc} that are on no step`)
    const answer = needs.match(new RegExp(`baton call entry\\.append key=${w.arc} --body '.*"type":"answer".*'`))![0]
    const id = answer.match(/"target":"(e_[0-9A-Z]+)"/)![1]!
    expect(needs).toContain('baton call entry.get key=')
    const ask: string = (await agent.json(needs.match(/baton call entry\.get key=\S+ id=ID/)![0].replace('ID', id))).entry.body
    const call = (op: string) => ask.match(new RegExp(`\`(baton call ${op.replace('.', '\\.')} [^\`]+)\``))![1]!
    const named = ask.match(/^Tickets on no step: (.+)$/m)![1]!.split(', ')
    expect(named).toEqual(w.loose)
    const step = (n: number) => ask.match(new RegExp(`^${n}  (i_\\S+)  (.+)$`, 'm'))!
    expect(STEPS.map((_, i) => step(i + 1)[2])).toEqual(STEPS)
    const rows = (await agent.json(call('ticket.list'))).tickets as { key: string; title: string; version: number; item?: string }[]
    expect(rows.filter((r) => !r.item).map((r) => r.key).sort()).toEqual([...named].sort())
    for (const op of ['ticket.get', 'item.list']) await agent.ok(call(op))
    const put = (k: string, n: number) => call('ticket.update').replace(/key=\S+/, `key=${k}`).replace('VERSION', String(rows.find((r) => r.key === k)!.version)).replace('STEP ID', step(n)[1]!)
    const held: string[] = []
    for (const k of named) {
      const n = LOOSE.find(([t]) => t === rows.find((r) => r.key === k)!.title)![1]
      if (!n) continue
      const r = await agent.run(put(k, n))
      if (r.code) {
        // The held one: the refusal says it moves with the project's claim, as the ask does.
        expect(r.out).toContain(`Claim ${w.arc}`)
        held.push(put(k, n))
      }
    }
    expect(held).toHaveLength(1)
    await expect(page.getByTestId('arc-sort-said')).toContainText('5 are on steps so far.')
    await agent.ok(call('claim.take'))
    await agent.ok(held[0]!)
    await agent.ok(call('handoff.write'))
    const words = `${w.loose[2]} and ${w.loose[4]} fit no step: the terms page and order search are not in the plan.`
    await agent.ok(answer.replace('"body":""', `"body":"${words}"`))

    // Without a reload: where the eight are, plan-1's own words, and the two that are left, with nothing to press.
    await expect(page.getByTestId('arc-sort-said')).toHaveText(`6 of 8 are on steps. plan-1 answered just now: “${words}”`)
    await expect(line(page).getByRole('button')).toHaveCount(0)
    await expect(page.getByTestId('arc-added').locator('h3')).toContainText('2')
    expect(await agent.ok('baton needs')).not.toContain('that are on no step')
    await shoot(page, lead, 'answered')

    // A person moves one of the two: the count is of where they are now.
    const items = want(await lead.web.call('GET', `/v1/tickets/${w.arc}/items?state=all&limit=50`), 200, 'item.list').items
    const place = async (k: string) => {
      const version = want(await lead.web.call('GET', `/v1/tickets/${k}`), 200, 'ticket.get').ticket.version
      want(await lead.web.call('PATCH', `/v1/tickets/${k}`, { expected_version: version, fields: { from_item: items[3].id }, idempotency_key: key('place') }), 200, 'ticket.update')
    }
    await place(w.loose[2]!)
    await expect(page.getByTestId('arc-sort-said')).toContainText('7 of 8 are on steps. plan-1 answered')
    // One more ticket is added on no step: the ask is offered again, under the last answer.
    const late = await child(lead.web, w.arc, 'Gift card email is sent twice')
    await expect(page.getByTestId('arc-sort-offer')).toContainText('2 tickets are on no step.')
    await expect(button(page)).toBeVisible()
    await shoot(page, lead, 'again')
    // Each on a step: the answer stands alone in the list's place.
    await place(w.loose[4]!)
    await place(late)
    await expect(page.getByTestId('arc-added')).toHaveCount(0)
    await expect(page.getByTestId('arc-sorted')).toContainText('All 8 are on steps. plan-1 answered')
    await expect(page.getByTestId('arc-sort-offer')).toHaveCount(0)
    await shoot(page, lead, 'alone')
  } finally {
    agent.end()
  }
})

test('nobody is asked in vain: a viewer sees no line, and a planner with no connection gives no button', async ({ browser, leadPage: page, lead }, info) => {
  test.setTimeout(150_000)
  const w = await world(lead, { loose: LOOSE.slice(5).map(([t]) => t) })
  const viewer = await pageOf(browser, info, await humanOn(lead.web, 'PA', 'pat', 'viewer'))
  await viewer.goto(`/t/${w.arc}`)
  await expect(viewer.getByTestId('arc-added')).toBeVisible()
  await expect(line(viewer)).toHaveCount(0)
  await viewer.context().close()

  want(await lead.web.call('POST', `/v1/agents/plan-1/connections/${w.planner.connectionId}/revoke`, { reason: 'The machine is gone' }), 200, 'connection.revoke')
  await page.goto(`/t/${w.arc}`)
  await expect(line(page)).toHaveText('3 tickets are on no step. plan-1 wrote the plan and cannot be asked just now: put each on its step from the ticket’s own page.')
  await expect(line(page).getByRole('button')).toHaveCount(0)
  await shoot(page, lead, 'nobody')

  // Once the project is finished no ticket of it moves, so the line goes.
  want(await move(lead.web, w.arc, 'dropped', { reason: 'The card partner left.' }), 200, 'drop the project')
  await page.reload()
  await expect(page.getByTestId('arc-added')).toBeVisible()
  await expect(line(page)).toHaveCount(0)
})

test('the longest names, step words and a long answer stay in the page', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const long = (s: string) => `${s} `.repeat(20).slice(0, 199).trimEnd()
  const name = 'planner-of-the-gift-cards-at-the-checkout'.slice(0, 40)
  const w = await world(lead, { name, title: long('Gift cards at checkout'), steps: [long('Shoppers pay with a gift card and see what is left on it'), `Unbroken${'x'.repeat(180)}`, STEPS[2]!], loose: LOOSE.slice(5).map(([t]) => t) })
  await page.goto(`/t/${w.arc}`)
  const button = line(page).getByRole('button', { name: `Ask ${name} to sort them` })
  await expect(button).toBeVisible()
  expect(await button.evaluate((el) => [el.scrollWidth - el.clientWidth, Math.max(0, el.getBoundingClientRect().right - el.closest('[data-testid="arc-sort"]')!.getBoundingClientRect().right)])).toEqual([0, 0])
  await shoot(page, lead, 'long-offer')
  await button.click()
  await expect(page.getByTestId('arc-sort-said')).toContainText('was asked to put 3 tickets on steps')
  await fits(page)
  const [ask] = await w.asks()
  const words = `**${w.loose.join(', ')}** fit no step.\n\n- ${long('The bank card is refunded by the bank’s own page')}\n- https://shop.example.com/${'a'.repeat(120)}\n- ${long('The visits are counted elsewhere, by the page that lists them')}`
  want(await w.planner.session.call('POST', `/v1/tickets/${w.arc}/entries`, { type: 'answer', body: words, fields: { target: ask.id }, idempotency_key: key('answer') }), 201, 'the answer')
  await expect(page.getByTestId('arc-sort-said')).toContainText(`None of 3 is on a step. ${name} answered`)
  await shoot(page, lead, 'long')
  await line(page).getByRole('link', { name: 'Read the whole answer' }).click()
  await expect(page.getByText('The visits are counted elsewhere').first()).toBeVisible()
  await fits(page)
})

test('a ticket’s page reads its project’s plan and the project once each, for its Plan step row, on a step or on none', async ({ leadPage: page, lead }, info) => {
  test.setTimeout(120_000)
  const w = await world(lead, { loose: LOOSE.slice(6).map(([t]) => t) })
  const rows = want(await lead.web.call('GET', `/v1/workspaces/PA/tickets?parent=${w.arc}&limit=50`), 200, 'ticket.list').tickets as { key: string }[]
  const onStep = rows.map((r) => r.key).find((k) => !w.loose.includes(k))!
  let reads: string[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (r.method() === 'GET' && u.pathname.startsWith('/v1/') && u.pathname !== '/v1/events') reads.push(u.pathname + u.search)
  })
  for (const [k, says] of [[w.loose[0]!, `On no step of ${w.arc}’s plan`], [onStep, `${w.arc} · step 1 of 4`]] as const) {
    reads = []
    await page.goto(`/t/${k}`)
    await expect(page.getByTestId('summary-from-plan')).toContainText(says)
    await page.waitForTimeout(1500)
    // The plan's items, and the project itself, whose state says whether the ticket may still be moved: each once.
    const ofProject = reads.map((r) => r.split('?')[0]!.slice('/v1/tickets/'.length)).filter((r) => r === w.arc || r.startsWith(`${w.arc}/`))
    expect(ofProject.sort()).toEqual([w.arc, `${w.arc}/items`])
    const twice = reads.filter((r, n) => reads.indexOf(r) !== n)
    info.annotations.push({ type: 'reads', description: `${says}: ${reads.length}, twice: ${twice.join(' ') || 'none'}` })
    console.log(`reads of ${says}: ${reads.length}, twice: ${twice.join(' ') || 'none'}`)
    expect(twice).toEqual([])
  }
})
