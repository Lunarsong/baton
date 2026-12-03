// Playwright spec 231-needs-group (R464, R469, R472, R474; design-work/
// readability/d15c, d17b C4): The Dashboard's "Group by: kind · project" sits in
// the head, saved for the person through me.update and kept after a reload.
// By kind, today's sections in today's order, each row with R472's line
// naming its project (and effort) over its title. By project, each project
// under its name, key, count and Open the project, in the order of its first
// row; an effort's rows under its parent, the effort named on the row; rows
// in no project last, under "Not in a project"; each row with its kind in
// small capitals. Rows carry R465's line (StepsLine). In both groupings the
// empty kinds and FYI come after a dashed divider, quieter, and Check's
// Acknowledge stays on Check's own line there when its rows are grouped.
// Graphite dark, then light, with axe on each grouping.
//
// W1_SHOTS names a folder for the batch's pictures; W1_PHASE (before or
// after, after by default) ends each picture's name.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { answer, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { needs } from './support/needs'
import { readabilityWorld } from './support/readability'
import { setLook, type Theme } from './support/ticket'

// The world makes its own workspace PA, so no demo.
test.use({ demo: false })

const shots = process.env.W1_SHOTS
const phase = process.env.W1_PHASE ?? 'after'

/** The page as `w1-<name>-<project>-<width>-<theme>-<phase>.png`, whole or its first screen. */
async function shot(page: Page, name: string, theme: Theme, first = false) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const path = join(shots, `w1-${name}-${test.info().project.name}-${page.viewportSize()!.width}-${theme}-${phase}.png`)
  await page.screenshot({ path, fullPage: !first, animations: 'disabled' })
}

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

/** The list's parts in page order: Start here, sections by name, projects by key ("project:" for no project), the tail's divider. */
function parts(page: Page): Promise<string[]> {
  return page.getByTestId('needs-list').evaluate((list) =>
    Array.from(list.querySelectorAll('[data-testid="needs-start"], [data-testid="needs-section"], [data-testid="needs-project"], [data-testid="needs-tail"]')).map((e) => {
      const id = e.getAttribute('data-testid')!
      if (id === 'needs-section') return e.getAttribute('data-section')!
      if (id === 'needs-project') return `project:${e.getAttribute('data-arc')}`
      return id.replace('needs-', '')
    }),
  )
}

const chip = (page: Page, name: 'Kind' | 'Project') => page.getByTestId('needs-group').getByRole('radio', { name })

/** Clicks a grouping's chip and waits for me.update to save it. */
async function choose(page: Page, name: 'Kind' | 'Project') {
  const saved = page.waitForResponse((r) => new URL(r.url()).pathname === '/v1/me' && r.request().method() === 'PATCH')
  await chip(page, name).click()
  const res = await saved
  expect(res.status()).toBe(200)
  expect(JSON.parse(res.request().postData()!)).toMatchObject({ needs_group: name.toLowerCase() })
  await expect(chip(page, name)).toHaveAttribute('aria-checked', 'true')
}

const TAIL = 'Not waiting on you. Nothing to ratify, unblock or review; news since you last looked:'

test('Group by: kind or project, saved for the person; projects in the order of their first row, an effort’s rows under its parent, no project last, and the quiet tail in both @webkit', async ({ leadPage: page, lead, isMobile }) => {
  test.setTimeout(240_000)
  const w = await readabilityWorld(lead.web, { effort: true })
  // PA-D4 and PA-D5 are the decision page's (d16b); the Dashboard's world is d15c's.
  for (const k of [w.D4, w.D5]) want(await answer(lead.web, k, { kind: 'option', option: 'A' }), 201, `decision.answer ${k}`)
  // A decision on the effort's ticket, and one on PA-12 in no project: Decide
  // lists the loose one before Receipts' approval, so "Not in a project"
  // comes last by rule, not by the order of the rows.
  const inEffort = want(await lead.web.call('GET', `/v1/workspaces/PA/tickets?parent=${w.effort}&limit=50`), 200, 'ticket.list effort').tickets as { key: string; title: string }[]
  const split = inEffort.find((t) => t.title === 'Split a partial refund')!.key
  const impl3 = await agentOn(lead.web, 'PA', 'impl-3', 'box-c', 'implementer', ['read', 'write'])
  const choices = [{ key: 'A', label: 'The gift card first' }, { key: 'B', label: 'The bank card first' }]
  const dE = await raise(impl3.session, { question: 'Should a partial refund fill the gift card before the bank card?', kind: 'scope', addressee: 'lead', blocks: [split], urgency: 'normal', options: choices, recommendation: { option: 'A', reason: 'The terms page says the card first.' } })
  const dL = await raise(impl3.session, { question: 'Should the footer’s links open the help centre in the same tab?', kind: 'scope', addressee: 'lead', blocks: [w.loose], urgency: 'normal', options: [{ key: 'A', label: 'The same tab' }, { key: 'B', label: 'A new tab' }], recommendation: { option: 'A', reason: 'The shop stays where it was.' } })

  // The server's side (S1): the effort's row names the effort, and the read names it under its parent.
  const n = await needs(lead.web)
  const sec = (name: string) => (n.sections as { section: string; count: number; rows?: { object?: string; arc?: string }[] }[]).find((s) => s.section === name)!
  expect(sec('decide').rows!.find((r) => r.object === dE.key)!.arc).toBe(w.effort)
  expect(sec('decide').rows!.find((r) => r.object === dL.key)!.arc).toBeUndefined()
  expect(n.arcs).toContainEqual(expect.objectContaining({ key: w.effort, title: 'Gift card refunds', parent: w.arc }))
  // Start here's row is drawn once, on its card (S1b sends `start`).
  const start: string | undefined = n.start?.row.object ?? n.start?.row.ticket
  const lead1 = n.start ? ['start'] : []
  const notStart = (keys: string[]) => keys.filter((k) => k !== start)

  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/' })
    await expect(page.getByTestId('needs-group')).toBeVisible()
    if (theme === 'light') {
      // Saved in dark, kept in light: the page opens by project; back to kind for the light pass.
      await expect(chip(page, 'Project')).toHaveAttribute('aria-checked', 'true')
      await expect(page.getByTestId('needs-project').first()).toBeVisible()
      await axe(page)
      await choose(page, 'Kind')
    } else await expect(chip(page, 'Kind')).toHaveAttribute('aria-checked', 'true')

    // By kind: today's sections in today's order, the empty kinds one line in the tail, then FYI.
    await expect(page.getByTestId('needs-project')).toHaveCount(0)
    await expect.poll(() => parts(page)).toEqual([...lead1, 'decide', 'approve', 'answer', 'check', 'tail', 'fyi'])
    await expect(page.getByTestId('needs-empty-kinds')).toHaveText(TAIL)
    const decide = page.locator('[data-testid="needs-section"][data-section="decide"]')
    // R472: the project over a row's title, and its effort; nothing for a row in no project.
    await expect(decide.locator(`[data-object="${w.D2}"]`).getByTestId('needs-row-project')).toHaveText('Gift cards')
    await expect(decide.locator(`[data-object="${dE.key}"]`).getByTestId('needs-row-project')).toHaveText('Gift cards › Gift card refunds')
    await expect(decide.locator(`[data-object="${dL.key}"]`).getByTestId('needs-row-project')).toHaveCount(0)
    await expect(page.locator(`[data-testid="needs-section"][data-section="answer"] [data-ticket="${w.r3}"]`).getByTestId('needs-row-project')).toHaveText(/^Receipts a shopper/)
    // R465: a project's own row has its steps; FYI's ticket its type and state; no kind in small capitals.
    const approve = page.locator('[data-testid="needs-section"][data-section="approve"]')
    await expect(approve.getByTestId('needs-row-link')).toHaveText(`Plan for ${w.rarc} ${w.titles[w.rarc]}`)
    await expect(approve.getByTestId('needs-row-type')).toHaveText(/^Project ·\s*2 of 8 steps$/)
    await expect(approve.getByTestId('needs-row-project')).toHaveCount(0)
    await expect(page.getByTestId('needs-fyi-row').getByTestId('needs-row-type')).toHaveText(/^Task ·\s*in-progress$/)
    await expect(page.getByTestId('needs-row-kind')).toHaveCount(0)
    if (isMobile) expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
    await axe(page)
    if (theme === 'light') break

    // By project: saved through me.update.
    await choose(page, 'Project')
    const groups = page.getByTestId('needs-project')
    await expect.poll(() => parts(page)).toEqual([...lead1, `project:${w.arc}`, `project:${w.rarc}`, 'project:', 'tail', 'check', 'fyi'])
    await expect(groups.locator('h2')).toHaveText(['Gift cards', w.titles[w.rarc]!, 'Not in a project'])
    const gift = groups.nth(0)
    await expect(gift.getByTestId('needs-project-open')).toHaveAttribute('href', `/t/${w.arc}`)
    await expect(groups.nth(2).getByTestId('needs-project-open')).toHaveCount(0)
    // Gift cards: its decisions in Decide's order, the effort's among them, then Check's row; each with its kind.
    const giftRows = gift.locator('li[data-testid="needs-row"], li[data-testid="needs-check-row"]')
    const giftDecide = notStart(sec('decide').rows!.filter((r) => r.arc === w.arc || r.arc === w.effort).map((r) => r.object!))
    expect(await gift.locator('li[data-testid="needs-row"]').evaluateAll((ls) => ls.map((l) => `${l.getAttribute('data-section')} ${l.getAttribute('data-object')}`))).toEqual(giftDecide.map((k) => `decide ${k}`))
    await expect(giftRows.last()).toHaveAttribute('data-source', 'steps_without_tickets')
    await expect(gift).toHaveAttribute('data-count', String(giftDecide.length + 1))
    await expect(gift.locator(`[data-object="${w.D2}"]`).getByTestId('needs-row-kind')).toHaveText('Decide')
    await expect(gift.locator(`[data-object="${dE.key}"]`).getByTestId('needs-row-kind')).toHaveText('Decide · in Gift card refunds')
    await expect(giftRows.last().getByTestId('needs-row-kind')).toHaveText('Check')
    // A group's name says its project; FYI's row in the tail, in no group, still names its own.
    await expect(groups.getByTestId('needs-row-project')).toHaveCount(0)
    await expect(page.getByTestId('needs-fyi-row').getByTestId('needs-row-project')).toHaveText('Gift cards')
    // Receipts: its plan to approve, with its steps, named under its group's head without its own name; then the question on PA-11.
    const receipts = groups.nth(1).locator('li')
    await expect(receipts).toHaveCount(2)
    await expect(receipts.nth(0).getByTestId('needs-row-kind')).toHaveText('Approve')
    await expect(receipts.nth(0).getByTestId('needs-row-link')).toHaveText('Its plan: 8 steps, waiting for your approval')
    await expect(receipts.nth(0).getByTestId('needs-row-type')).toHaveText(/^Project ·\s*2 of 8 steps$/)
    await expect(receipts.nth(1)).toHaveAttribute('data-ticket', w.r3)
    await expect(receipts.nth(1).getByTestId('needs-row-kind')).toHaveText('Answer')
    // Not in a project: the decision on PA-12, then its question.
    const loose = groups.nth(2).locator('li')
    expect(await loose.evaluateAll((ls) => ls.map((l) => [l.getAttribute('data-section'), l.getAttribute('data-ticket')]))).toEqual([
      ['decide', w.loose],
      ['answer', w.loose],
    ])
    // The tail: the same line, Check's own line holding Acknowledge for its grouped row, then FYI.
    await expect(page.getByTestId('needs-empty-kinds')).toHaveText(TAIL)
    const check = page.locator('[data-testid="needs-section"][data-section="check"]')
    await expect(check).toHaveAttribute('data-grouped', 'true')
    await expect(check.getByTestId('needs-acknowledge')).toBeVisible()
    await expect(check.getByTestId('needs-check-row')).toHaveCount(0)
    await expect(page.getByTestId('needs-fyi-row')).toHaveCount(1)
    if (isMobile) expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
    await axe(page)

    // Kept for the person: after a reload, and in the account.
    await page.reload()
    await expect(chip(page, 'Project')).toHaveAttribute('aria-checked', 'true')
    await expect(groups).toHaveCount(3)
    expect(want(await lead.web.call('GET', '/v1/auth/session'), 200, 'auth.session').person.needs_group).toBe('project')
  }
})

// The pictures (plan section 7, W1), in d15c's world: PA-D4 and PA-D5
// answered, no effort. By kind, whole and its first screen, then by project
// where the page has Group by (a base build has none). Only with W1_SHOTS.
test('pictures: The Dashboard by kind and by project, Graphite dark then light @webkit', async ({ leadPage: page, lead }) => {
  test.skip(!shots, 'W1_SHOTS names no folder')
  test.setTimeout(180_000)
  const w = await readabilityWorld(lead.web)
  for (const k of [w.D4, w.D5]) want(await answer(lead.web, k, { kind: 'option', option: 'A' }), 201, `decision.answer ${k}`)
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/' })
    await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
    const grouped = (await page.getByTestId('needs-group').count()) > 0
    if (grouped && (await chip(page, 'Kind').getAttribute('aria-checked')) !== 'true') await choose(page, 'Kind')
    await shot(page, 'kind', theme)
    await shot(page, 'kind-first', theme, true)
    if (!grouped) continue
    await choose(page, 'Project')
    await expect(page.getByTestId('needs-project').first()).toBeVisible()
    await shot(page, 'project', theme)
    await shot(page, 'project-first', theme, true)
  }
})
