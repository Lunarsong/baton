// Playwright spec 230-needs-start-here (R464, R469; design-work/readability/
// d15c): Start here is one card above the rows, in both groupings, when one
// item stands out: overdue, high urgency, or holding up someone's work (a
// ticket it blocks, the agent with a live claim on that ticket). It says
// why, has one button that opens its row in place, and its row is drawn
// once: on the card, not in its section or its project's group, whose
// counts are one less. When nothing stands out there is no card. Graphite
// dark, then light, with axe on the card.
//
// W1_SHOTS names a folder for the batch's pictures of the page with no
// Start here (w1-nostart-…); W1_PHASE ends their names, after by default.
import AxeBuilder from '@axe-core/playwright'
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { want } from './support/api'
import { answer } from './support/decision'
import { expect, test } from './support/fixtures'
import { needs } from './support/needs'
import { readabilityWorld } from './support/readability'
import { setLook, type Theme } from './support/ticket'

// The world makes its own workspace PA, so no demo.
test.use({ demo: false })

const shots = process.env.W1_SHOTS
const phase = process.env.W1_PHASE ?? 'after'

async function shot(page: Page, name: string, theme: Theme, first = false) {
  if (!shots) return
  mkdirSync(shots, { recursive: true })
  await page.evaluate(() => document.fonts.ready)
  const path = join(shots, `w1-${name}-${test.info().project.name}-${page.viewportSize()!.width}-${theme}-${phase}.png`)
  await page.screenshot({ path, fullPage: !first, animations: 'disabled' })
}

const chip = (page: Page, name: 'Kind' | 'Project') => page.getByTestId('needs-group').getByRole('radio', { name })

async function choose(page: Page, name: 'Kind' | 'Project') {
  const saved = page.waitForResponse((r) => new URL(r.url()).pathname === '/v1/me' && r.request().method() === 'PATCH')
  await chip(page, name).click()
  expect((await saved).status()).toBe(200)
  await expect(chip(page, name)).toHaveAttribute('aria-checked', 'true')
}

/** The list's parts in page order: Start here, sections by name, projects by key, the tail's divider. */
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

type Read = { start?: { why: string; holds?: string; waiting?: string; row: { object?: string } }; sections: { section: string; count: number }[] }
const countOf = (n: Read, name: string) => n.sections.find((s) => s.section === name)!.count

test('Start here: the item that stands out, why, one button, its row drawn once by kind and by project; dark then light, axe on the card @webkit', async ({ leadPage: page, lead, isMobile }) => {
  test.setTimeout(180_000)
  const w = await readabilityWorld(lead.web)
  // PA-D4 and PA-D5 are the decision page's (d16b); the Dashboard's world is d15c's.
  for (const k of [w.D4, w.D5]) want(await answer(lead.web, k, { kind: 'option', option: 'A' }), 201, `decision.answer ${k}`)
  // The server's pick: PA-D1, for its high urgency.
  const n: Read = await needs(lead.web)
  expect(n.start).toMatchObject({ why: 'urgency', row: { object: w.D } })
  const decide = countOf(n, 'decide')

  const card = page.getByTestId('needs-start')
  const elsewhere = page.locator(`[data-testid="needs-row"][data-object="${w.D}"]`)
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/' })
    await expect(card).toBeVisible()
    if (theme === 'light') await choose(page, 'Kind')
    // The card: its name, its row, why, and its one button.
    await expect(card.getByRole('heading', { level: 2 })).toHaveText('Start here')
    await expect(card.getByTestId('needs-start-row')).toHaveAttribute('data-object', w.D)
    await expect(card.getByTestId('needs-start-row')).toContainText('Should a discount code come off before or after the gift card?')
    // Its title wraps whole, as d15c draws it at 390: no line cut, none spilling over the meta.
    const title = await card.getByTestId('needs-row-link').locator('span').last().evaluate((t) => ({ cut: t.scrollHeight > t.clientHeight + 1, bottom: t.getBoundingClientRect().bottom }))
    expect(title.cut).toBe(false)
    expect(title.bottom).toBeLessThanOrEqual((await card.getByTestId('needs-row-meta').first().boundingBox())!.y + 1)
    await expect(card.getByTestId('needs-start-why')).toHaveText(`high urgency · blocks ${w.t6} · impl-1 waits on it`)
    await expect(card.getByTestId('needs-start-go')).toHaveCount(1)
    await expect(card.getByTestId('needs-start-go')).toHaveText(`Decide ${w.D}`)
    await expect(card.getByTestId('needs-start-go')).toHaveAttribute('aria-expanded', 'false')
    // By kind: the card first, its row drawn once, Decide's count one less than the server's.
    await expect.poll(() => parts(page)).toEqual(['start', 'decide', 'approve', 'answer', 'check', 'tail', 'fyi'])
    await expect(elsewhere).toHaveCount(0)
    const sec = page.locator('[data-testid="needs-section"][data-section="decide"]')
    await expect(sec).toHaveAttribute('data-count', String(decide - 1))
    await expect(sec.getByTestId('needs-section-count')).toHaveText(String(decide - 1))
    await expect(sec.getByTestId('needs-row')).toHaveCount(decide - 1)
    if (isMobile) expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
    expect((await new AxeBuilder({ page }).include('[data-testid="needs-start"]').analyze()).violations).toEqual([])

    // By project: the card first, its project's group next without its row.
    await choose(page, 'Project')
    await expect.poll(() => parts(page)).toEqual(['start', `project:${w.arc}`, `project:${w.rarc}`, 'project:', 'tail', 'check', 'fyi'])
    await expect(elsewhere).toHaveCount(0)
    await expect(card.getByTestId('needs-start-row')).toHaveCount(1)
    const gift = page.getByTestId('needs-project').first()
    // Gift cards: PA-D2, PA-D3 and Check's row (d15c's 3).
    await expect(gift).toHaveAttribute('data-count', '3')
    await expect(gift.locator(`[data-object="${w.D2}"]`)).toHaveCount(1)
    expect((await new AxeBuilder({ page }).include('[data-testid="needs-start"]').analyze()).violations).toEqual([])
  }

  // The one button opens its row in place (R471) and gives way to it; the full page is one click away.
  await card.getByTestId('needs-start-go').click()
  const open = card.getByTestId('needs-open-item')
  await expect(open.getByTestId('needs-open-place')).toHaveText(/^Decide · 1 of \d+$/)
  await expect(open.getByTestId('needs-open-decision')).toHaveAttribute('data-key', w.D)
  await expect(card.getByTestId('needs-start-go')).toHaveCount(0)
  await open.getByTestId('needs-open-page').click()
  await expect(page).toHaveURL(new RegExp(`/d/${w.D}$`))
})

test('Start here says what an item holds up and who waits on it; with nothing that stands out there is no card @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await readabilityWorld(lead.web)
  for (const k of [w.D4, w.D5]) want(await answer(lead.web, k, { kind: 'option', option: 'A' }), 201, `decision.answer ${k}`)
  const card = page.getByTestId('needs-start')
  await setLook(lead, { palette: 'graphite', theme: 'dark' }, { page, path: '/' })
  await expect(card.getByTestId('needs-start-row')).toHaveAttribute('data-object', w.D)

  // PA-D1 answered: PA-D2 blocks PA-5, which impl-2 holds a live claim on.
  want(await answer(lead.web, w.D, { kind: 'option', option: 'A' }), 201, `decision.answer ${w.D}`)
  let n: Read = await needs(lead.web)
  expect(n.start).toMatchObject({ why: 'holds', holds: 'PA-5', waiting: 'impl-2', row: { object: w.D2 } })
  await page.reload()
  await expect(card.getByTestId('needs-start-row')).toHaveAttribute('data-object', w.D2)
  await expect(card.getByTestId('needs-start-why')).toHaveText('blocks PA-5 · impl-2 waits on it')
  await expect(card.getByTestId('needs-start-go')).toHaveText(`Decide ${w.D2}`)
  await expect(page.locator(`[data-testid="needs-row"][data-object="${w.D2}"]`)).toHaveCount(0)

  // PA-D2 answered: PA-D3 blocks PA-7, which no agent has claimed; low urgency, still holding it up.
  want(await answer(lead.web, w.D2, { kind: 'option', option: 'A' }), 201, `decision.answer ${w.D2}`)
  n = await needs(lead.web)
  expect(n.start).toMatchObject({ why: 'holds', holds: 'PA-7', row: { object: w.D3 } })
  expect(n.start!.waiting).toBeUndefined()
  await page.reload()
  await expect(card.getByTestId('needs-start-why')).toHaveText('blocks PA-7')
  // Decide's only row is on the card: its section is not drawn, and the tail's line does not call it empty.
  await expect.poll(() => parts(page)).toEqual(['start', 'approve', 'answer', 'check', 'tail', 'fyi'])
  // (Answering on PA-6 read its reply: FYI may have no news now.)
  await expect(page.getByTestId('needs-empty-kinds')).toHaveText(/^Not waiting on you\. Nothing to ratify, unblock or review[.;]/)

  // PA-D3 answered: a plan to approve, two questions and a Check row, none overdue, urgent or holding up work: no card.
  want(await answer(lead.web, w.D3, { kind: 'option', option: 'A' }), 201, `decision.answer ${w.D3}`)
  n = await needs(lead.web)
  expect(n.start).toBeUndefined()
  for (const theme of ['dark', 'light'] as const) {
    await setLook(lead, { palette: 'graphite', theme }, { page, path: '/' })
    await expect(page.getByTestId('needs-section').first()).toBeVisible()
    if (theme === 'light') await choose(page, 'Kind')
    await expect(card).toHaveCount(0)
    await expect.poll(() => parts(page)).toEqual(['approve', 'answer', 'check', 'tail', 'fyi'])
    await expect(page.getByTestId('needs-empty-kinds')).toHaveText(/^Not waiting on you\. Nothing to decide, ratify, unblock or review[.;]/)
    await shot(page, 'nostart-kind', theme)
    await shot(page, 'nostart-kind-first', theme, true)
    await choose(page, 'Project')
    await expect(card).toHaveCount(0)
    await expect(page.getByTestId('needs-project').first()).toBeVisible()
    await shot(page, 'nostart-project', theme)
    await shot(page, 'nostart-project-first', theme, true)
  }
})
