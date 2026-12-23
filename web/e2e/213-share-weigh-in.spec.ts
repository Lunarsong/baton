// Playwright test 213 (R406 part 4, BAT-184; design decision-audience,
// Option 2, pair-2-share, pair-2-lean and pair-2-weigh): lead shares a
// decision or an approval with two designers, ines and omar, at two levels.
// Weigh in: each leans with a line (omar sends his with Cmd or Ctrl+Enter
// on the card, which answers nothing), lead reads them by name and decides,
// and the answer lists the leanings it closed. Decide with I confirm: a
// designer answers and lead ratifies. An approval: ines, asked to weigh in,
// lands from her Needs row on its weigh-in card, not on a move, and leans;
// lead reads it and approves. The Share panel's chips are picked by a tap
// on a phone. On a weigh-in card c is never Change… (it creates a ticket,
// as anywhere) and d never Delegate…, Other is one of three columns wide,
// and the answer folds Other's words past four lines (R427).
import type { Locator, Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { config } from './support/approve'
import { commentBox, decision, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { goalTicket, toApproval } from './support/needs'
import { chipValues, pickIn } from './support/picker'
import { key } from './support/ticket'

test.use({ demo: false })

const Q = 'Which empty state should the Orders page show?'

const section = (page: Page, name: string) => page.locator(`[data-testid="needs-section"][data-section="${name}"]`)
const rowOf = (page: Page, name: string, words: string) => section(page, name).locator('li').filter({ hasText: words })

/** A tap on a phone, a click on a desktop: the Share panel is used by touch too. */
const press = (l: Locator) => (test.info().project.name === 'phone' ? l.tap() : l.click())

/** The design round's world: lead, design-1 (an agent), ines and omar (designers); design-1 asks lead. */
async function world(lead: { web: WebClient }) {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const design = await agentOn(lead.web, 'PA', 'design-1', 'box-d', 'implementer', ['read', 'write'])
  const ines = await humanOn(lead.web, 'PA', 'ines', 'member', ['designer'])
  const omar = await humanOn(lead.web, 'PA', 'omar', 'member', ['designer'])
  const r = want(
    await design.session.call('POST', '/v1/workspaces/PA/decisions', {
      question: Q, kind: 'scope', addressee: 'lead', idempotency_key: key('raise'),
      options: [{ key: 'A', label: 'A line and a button' }, { key: 'B', label: 'A picture, a line and a button' }, { key: 'C', label: 'Last week’s orders, greyed' }],
      recommendation: { option: 'B', reason: 'A new shop sees what an order will look like.' },
      fields: { context: 'A new shop opens Orders to a blank page.' },
    }),
    201,
    'decision.raise to lead',
  )
  return { ines, omar, d: r.decision.key as string }
}

/** lead shares from the Share panel: the role designer, picked from the list, at a level. */
async function share(panel: Locator, level: string, confirm = false) {
  const to = panel.getByTestId('share-to')
  await pickIn(to, 'role:designer', 'desig')
  expect(await chipValues(to)).toEqual(['role:designer'])
  await press(panel.getByTestId(`share-level-${level}`))
  if (confirm) await press(panel.getByTestId('share-confirm'))
  await press(panel.getByTestId('share-send'))
  await expect(panel).toHaveCount(0)
}

test('two designers weigh in, one with Cmd or Ctrl+Enter, and lead reads them by name, decides, and the answer lists them', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  const { ines, omar, d } = await world(lead)

  await page.goto(`/d/${d}`)
  await page.getByTestId('action-share').click()
  await share(page.getByTestId('share-panel'), 'weigh_in')
  await expect(page.getByTestId('lean-summary')).toHaveText('Weighing in: designer, 0 of 2')
  // Where option A's words start, to hold once the leanings sit under the options.
  const words = page.getByTestId('decision-card').locator('[data-testid="option"][data-option="A"]').getByTestId('option-label')
  const wordsAt = (await words.boundingBox())!.x

  // ines's Dashboard asks her view, and its link opens the weigh-in card: no Change, Other or Delegate.
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await page.goto('/')
  await expect(rowOf(page, 'decide', Q).getByTestId('needs-row-for')).toHaveText('lead asks your view')
  // Her Decide tab holds only the leaning it asks, and its line says so: no answer is asked of her.
  await page.goto('/decide?tab=decide')
  await expect(page.getByTestId('row-lean')).toHaveText('lead asks your view')
  await expect(page.getByTestId('tab-explanation')).toHaveText('Decisions that ask your view. Lean toward an option and say why in a line; whoever it asks decides.')
  await page.goto('/')
  await rowOf(page, 'decide', Q).getByTestId('needs-row-link').click()
  const card = page.getByTestId('decision-card')
  await expect(card.getByTestId('weigh-ask')).toContainText('lead asked your view.')
  await expect(card.getByTestId('card-modes')).toHaveCount(0)
  // On her weigh-in card c is never Change…: as on a card to ratify, it
  // keeps its meaning anywhere, Create a ticket in her one workspace (R427).
  await page.keyboard.press('c')
  await expect(page).toHaveURL(/\/w\/PA\/new$/)
  await page.goto(`/d/${d}`)
  await expect(card.getByTestId('weigh-ask')).toContainText('lead asked your view.')
  // d is never Delegate… there, and 2 still chooses.
  for (const k of ['d', '2']) await page.keyboard.press(k)
  await expect(card.locator('[data-testid="option"][data-option="B"] input')).toBeChecked()
  await expect(card.getByTestId('change-text')).toHaveCount(0)
  await expect(card.getByTestId('delegate-to')).toHaveCount(0)
  await (await commentBox(card)).fill('A new shop sees what an order looks like.')
  await page.getByTestId('lean-send').click()
  await expect(page.getByTestId('lean-bar')).toContainText('You lean B.')
  await page.goto('/')
  await expect(rowOf(page, 'decide', Q)).toHaveCount(0)

  // omar sends his with the key, on the card: a leaning, never an answer.
  await context.clearCookies()
  await context.addCookies([omar.browserCookie(baton.url)])
  const posts: string[] = []
  page.on('request', (r) => {
    if (r.method() === 'POST') posts.push(new URL(r.url()).pathname)
  })
  await page.goto(`/d/${d}`)
  await card.locator('[data-testid="option"][data-option="A"]').click()
  const box = await commentBox(card)
  await box.fill('Quickest to build; a picture can follow.')
  const leaned = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith(`/v1/decisions/${d}/lean`))
  await box.press('ControlOrMeta+Enter')
  expect((await leaned).status()).toBe(200)
  await expect(page.getByTestId('lean-bar')).toContainText('You lean A.')
  expect(posts.filter((p) => p.endsWith('/answers'))).toEqual([])
  expect((await decision(lead.web, d)).state).toBe('open')

  // lead reads them by name, under each option, and decides.
  await context.clearCookies()
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await undoWindow(page, 0)
  await page.goto(`/d/${d}`)
  await expect(page.getByTestId('lean-summary')).toHaveText('Weighing in: designer, 2 of 2 · 1 leans A, 1 leans B')
  await expect(card.getByTestId('leaners-B')).toContainText('1 leans B : ines')
  await expect(card.getByTestId('leaners-B').getByTestId('leaner-line')).toHaveText('ines: “A new shop sees what an order looks like.”')
  await expect(card.getByTestId('leaners-A')).toContainText('1 leans A : omar')
  // The leanings take rows of their own: the options' words stay where they were.
  expect((await words.boundingBox())!.x).toBe(wordsAt)
  await card.locator('[data-testid="option"][data-option="B"]').click()
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')

  // The answer closed the leanings and lists them.
  const got = await decision(lead.web, d)
  expect(got.state).toBe('answered')
  want(await ines.call('POST', `/v1/decisions/${d}/lean`, { idempotency_key: key('lean'), option: 'C' }), 409, 'a leaning after the answer')
  await page.reload()
  await expect(page.getByTestId('answer-leanings').locator('li')).toHaveText(['ines leaned B: “A new shop sees what an order looks like.”', 'omar leaned A: “Quickest to build; a picture can follow.”'])
})

test('a designer suggests something else in her own words, and lead reads them whole under the card (R422)', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  const { ines, d } = await world(lead)
  await page.goto(`/d/${d}`)
  await page.getByTestId('action-share').click()
  await share(page.getByTestId('share-panel'), 'weigh_in')

  // ines chooses Other after the options: a box for her words takes the line's place.
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await page.goto(`/d/${d}`)
  const card = page.getByTestId('decision-card')
  await expect(card.getByTestId('weigh-ask')).toContainText('or choose Other and say it in your own words')
  await press(card.getByTestId('lean-modes').getByTestId('mode-other'))
  // Other sits in one of the design's three columns, never the row's whole width (R427).
  const ways = (await card.getByTestId('lean-modes').boundingBox())!
  const otherWay = (await card.getByTestId('lean-modes').getByTestId('mode-other').boundingBox())!
  expect(otherWay.width / ways.width).toBeGreaterThan(0.28)
  expect(otherWay.width / ways.width).toBeLessThan(0.34)
  await expect(card.getByTestId('comment')).toHaveCount(0)
  await expect(card.getByTestId('add-comment')).toHaveCount(0)
  const words = ['Neither: show the shop’s best seller,', 'with a picture of it,', 'its price,', 'a button to add it,', 'and a line on what an order holds,', 'so the page is never blank.']
  await card.getByTestId('other-text').fill(words.join('\n'))
  await expect(page.getByTestId('lean-bar')).toContainText('You suggest something else')
  const leaned = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith(`/v1/decisions/${d}/lean`))
  await page.getByTestId('lean-send').click()
  expect((await leaned).status()).toBe(200)
  await expect(page.getByTestId('lean-bar')).toContainText('You suggest something else. lead sees your words with your name')
  const got = await decision(lead.web, d)
  expect(got.leanings).toEqual([expect.objectContaining({ by: 'ines', other: words.join('\n') })])
  expect(got.leanings[0].option).toBeUndefined()

  // lead reads it in Weighing in, and her words whole under the options, past four lines behind Show all.
  await context.clearCookies()
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await undoWindow(page, 0)
  await page.goto(`/d/${d}`)
  await expect(page.getByTestId('lean-summary')).toHaveText('Weighing in: designer, 1 of 2 · ines suggests something else')
  const other = card.getByTestId('leaners-other')
  await expect(other).toContainText('ines suggests something else')
  await expect(other.getByTestId('leaner-words')).toHaveAttribute('data-cut', 'true')
  await press(other.getByTestId('leaner-words-toggle'))
  await expect(other.getByTestId('leaner-words')).toHaveText(words.join('\n'))
  await expect(other.getByTestId('leaner-words').getByText('so the page is never blank.')).toBeVisible()

  // lead decides; the answer lists her words, folded past four lines behind Show all too (R427).
  await card.locator('[data-testid="option"][data-option="B"]').click()
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await page.reload()
  const answered = page.getByTestId('answer-leanings').getByTestId('answer-leaning-words')
  await expect(answered).toHaveAttribute('data-cut', 'true')
  await press(page.getByTestId('answer-leaning-words-toggle'))
  await expect(answered).toHaveText(words.join('\n'))
})

test('shared to decide with I confirm: a designer answers and lead ratifies', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(90_000)
  const { ines, d } = await world(lead)

  await page.goto(`/d/${d}`)
  await page.getByTestId('action-share').click()
  await share(page.getByTestId('share-panel'), 'decide', true)
  expect((await decision(lead.web, d)).addressees).toEqual(['lead', 'role:designer'])

  // ines's row says who shared it; she answers on the web.
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await undoWindow(page, 0)
  await page.goto('/')
  await expect(rowOf(page, 'decide', Q).getByTestId('needs-row-for')).toHaveText('for you, shared by lead')
  await page.goto(`/d/${d}`)
  const card = page.getByTestId('decision-card')
  await card.locator('[data-testid="option"][data-option="A"]').click()
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  expect((await decision(lead.web, d)).ratification).toBe('pending')

  // lead confirms it: the card is the ratification, ines's answer quoted.
  await context.clearCookies()
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await page.goto(`/d/${d}`)
  await expect(card.getByTestId('ratify-answer-who')).toContainText('ines')
  await page.getByTestId('send').click()
  await expect(card.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  expect((await decision(lead.web, d)).ratification).toBe('ratified')
})

test('an approval shared to weigh in: ines lands on its weigh-in card from the Dashboard, leans, and lead approves', async ({ lead, leadPage: page, baton, context }) => {
  test.setTimeout(120_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const ines = await humanOn(lead.web, 'PA', 'ines', 'member', ['designer'])
  // Only an owner approves or sends it back, so ines has no move of her own.
  const c = await config(lead.web)
  const cfg = structuredClone(c.config)
  for (const e of cfg.workflow.transitions) if (e.label === 'approve' || e.label === 'reject') e.guards = { ...(e.guards ?? {}), allowed_roles: ['owner'] }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: key('cfg'), expected_version: c.config_version, config: cfg }), 200, 'config.change')
  const t = await goalTicket(lead.web, 'Gift card codes at checkout')
  await toApproval(lead.web, t)

  await page.goto(`/t/${t}`)
  await page.getByTestId('approval-share').click()
  const panel = page.getByTestId('approval-share-panel')
  const to = panel.getByTestId('share-to')
  await pickIn(to, 'ines', 'ine')
  expect(await chipValues(to)).toEqual(['ines'])
  await press(panel.getByTestId('share-level-weigh_in'))
  await press(panel.getByTestId('share-send'))
  await expect(panel).toHaveCount(0)

  // ines's row asks her view and lands on the weigh-in card, with no move picker or review open.
  await context.clearCookies()
  await context.addCookies([ines.browserCookie(baton.url)])
  await page.goto('/')
  const row = rowOf(page, 'approve', 'Gift card codes')
  await expect(row.getByTestId('needs-row-for')).toHaveText('lead asks your view')
  await row.getByTestId('needs-row-link').click()
  const weigh = page.getByTestId('approval-weigh')
  await expect(weigh).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await weigh.getByTestId('approval-lean-approve').click()
  await weigh.getByTestId('approval-lean-line').fill('The codes match the shop’s.')
  await weigh.getByTestId('approval-lean-send').click()
  // Sent from the row, the leaning leaves the list, waits out the undo window and is Sent (R471, BAT-230).
  await expect(page.getByTestId('needs-sent')).toContainText(`Sent: your leaning on ${t}, approve. It left the list.`, { timeout: 15_000 })
  await expect(weigh).toHaveCount(0)

  // lead reads her leaning and approves.
  await context.clearCookies()
  await context.addCookies([lead.web.browserCookie(baton.url)])
  await page.goto(`/t/${t}`)
  await expect(page.getByTestId('approval-leaning')).toContainText('ines leans approve')
  await page.getByTestId('approval-review').click()
  const sheet = page.getByTestId('review-sheet')
  await sheet.getByTestId('review-approve').click()
  await expect(sheet.getByTestId('review-done')).toContainText(`Approved · ${t} moved to approved.`)
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.state).toBe('approved')
})
