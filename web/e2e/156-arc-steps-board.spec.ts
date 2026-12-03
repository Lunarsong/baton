// Playwright spec 156-arc-steps-board (arcs plan section 6's Arc steps and
// the board rows; plan section 7's a09): the board as
// docs/design/arcs/arc-steps-compare.html draws it. Tickets only: each card
// names its nearest arc, a paused arc's cards say "Paused" ("Paused ·
// finishing" while held), and a column's count leaves them out, its head
// saying "n paused". Lanes: arc gives each arc a lane named by its key, title
// and step, and one lane, No arc, to loose work; a card in an arc's lane has
// no arc line.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { arcsWorld } from './support/arcs'
import { expect, test } from './support/fixtures'

async function axe(page: Page) {
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
}

const titleOf = async (lead: WebClient, key: string) => want(await lead.call('GET', `/v1/tickets/${key}`), 200, 'ticket.get').ticket.title as string

test("the board names each card's arc, says paused in words, and Lanes: arc groups the cards by arc", async ({ leadPage: page, lead, isMobile }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const children = want(await lead.web.call('GET', `/v1/workspaces/PA/tickets?parent=${w.search}&limit=50`), 200, 'ticket.list arc').tickets as { key: string; title: string; state: string }[]
  const tags = children.find((t) => t.title === 'Fuzzy match on tags')!.key
  const fuzzy = children.find((t) => t.title === 'Fuzzy title match')!.key
  const [search, checkout] = [await titleOf(lead.web, w.search), await titleOf(lead.web, w.checkout)]

  await page.goto('/w/PA/board')
  const lanes = page.getByRole('combobox', { name: 'Lanes', exact: true })
  await lanes.selectOption('none')
  const card = (k: string) => page.locator(`[data-testid="card"]:has([data-card-link="${k}"])`)
  if (isMobile) await page.getByRole('tab', { name: /^ready/ }).click()
  // A ticket under the paused arc names it, its key and title, then its
  // steps led by its type word (R465), and says Paused; the column's count
  // leaves it out and its head says how many.
  await expect(card(tags).getByTestId('card-arc-name')).toHaveText(`${w.search} ${search}`)
  await expect(card(tags).getByTestId('card-arc-steps')).toHaveText('Project · 0 of 1 step')
  await expect(card(tags).getByTestId('card-paused')).toHaveText('Paused')
  // A loose ticket has no arc line.
  await expect(card(w.loose[0]).getByTestId('card-arc')).toHaveCount(0)
  await expect(card(w.loose[0]).getByTestId('card-paused')).toHaveCount(0)
  if (isMobile) {
    await expect(page.getByRole('tab', { name: /^ready/ }).getByTestId('tab-paused')).toHaveText('1 paused')
    await page.getByRole('tab', { name: /^in-progress/ }).click()
  } else {
    const ready = page.locator('[data-testid="column-head"][data-state="ready"]')
    // In the head beside the count, as the design draws it; not on the note.
    await expect(ready.locator('header').getByTestId('column-paused')).toHaveText('1 paused')
    await expect(ready.getByTestId('column-note').getByTestId('column-paused')).toHaveCount(0)
    const all = await page.locator('section[data-state="ready"] [data-testid="card"]').count()
    await expect(ready.getByTestId('column-count')).toHaveText(String(all - 1))
  }
  // Its held ticket finishes: "Paused · finishing".
  await expect(card(fuzzy).getByTestId('card-paused')).toHaveText('Paused · finishing')
  await axe(page)

  // Lanes: arc, in the focus's order: the arc in Now first, the paused arc
  // with its step and "paused", then No arc for loose work.
  await lanes.selectOption('arc')
  const heads = page.getByTestId('lane-head')
  // The lanes come with the cards; each arc's title and step once the arcs are read.
  await expect(heads.filter({ hasText: w.checkout }).getByTestId('lane-step')).toHaveText('Building')
  await expect(heads.filter({ hasText: w.search }).getByTestId('lane-step')).toHaveText('Building · paused')
  const named = await heads.evaluateAll((hs) => hs.map((h) => [h.querySelector('[data-testid="lane-arc"]')?.textContent ?? '', h.querySelector('[data-testid="lane-step"]')?.textContent ?? '']))
  const at = (k: string) => named.findIndex(([n]) => n.includes(k))
  expect(named[at(w.checkout)]).toEqual([`${w.checkout}${checkout}`, 'Building'])
  expect(named[at(w.search)]).toEqual([`${w.search}${search}`, 'Building · paused'])
  expect(named[named.length - 1]).toEqual(['No project', 'Loose work'])
  expect(at(w.checkout)).toBeLessThan(at(w.search))
  // A card in an arc's lane needs no arc line, and still says Paused.
  await expect(card(fuzzy).getByTestId('card-arc')).toHaveCount(0)
  await expect(card(fuzzy).getByTestId('card-paused')).toHaveText('Paused · finishing')
  await axe(page)
})

test("the workflow editor's Arc workflow tab shows the arc workflow in force: its steps, its moves and who makes each", async ({ leadPage: page }) => {
  await page.goto('/w/PA/admin/workflow?tab=arc')
  const sections = page.getByRole('tablist', { name: "The project workflow's sections" })
  await expect(page.getByTestId('wf-arc-head')).toContainText('Project workflow · 8 steps · 20 moves.')
  // The ticket draft's "No changes. This is version N" line is not the arc
  // workflow's; the tab says once where the arc workflow changes.
  await expect(page.getByTestId('wf-unchanged')).toHaveCount(0)
  await expect(page.getByText('edit arc_workflow in Advanced (JSON)')).toHaveCount(1)
  await expect(page.getByTestId('wf-arc-steps').locator('tbody tr')).toHaveCount(8)
  await expect(page.getByTestId('wf-arc-steps').locator('tbody tr').nth(3)).toContainText('Plan reviewReviewThe projects approvers')
  // No ticket state on the tab: the board's map is not drawn.
  await expect(page.getByTestId('wf-moves')).toHaveCount(0)
  await axe(page)
  // Moves opens on the plan's approval, below the table, with who makes it.
  await sections.getByRole('tab', { name: 'Moves' }).click()
  await expect(page.getByTestId('wf-arc-move').getByRole('heading')).toHaveText('Plan review → Building')
  await expect(page.getByTestId('wf-arc-move-label')).toHaveText('Approve plan')
  await expect(page.getByTestId('wf-arc-move-who')).toHaveText('A person at edit level, or an agent at edit and approve: the projects permission decides')
  await page.getByRole('button', { name: 'Done → Building, human only' }).click()
  await expect(page.getByTestId('wf-arc-move-label')).toHaveText('Reopen')
  await expect(page.getByTestId('wf-arc-move-who')).toHaveText('A person at edit level, with a reason; never an agent')
  await axe(page)
  await sections.getByRole('tab', { name: 'Required fields' }).click()
  await expect(page.getByTestId('wf-arc-fields').locator('tbody tr')).toHaveCount(8)
  await axe(page)
})
