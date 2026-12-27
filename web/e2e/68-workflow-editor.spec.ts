// The workflow editor at /w/:ws/admin/workflow (slice 2d plan, sections 6
// and 7; docs/design/blend/workflow-editor.html): a state added and given
// moves on the map, saved after the review and its confirm; then, holding a
// ticket, removed with a map, so the ticket moves to a kept state and none
// is stranded. With BATON_SCREENS set, the editor's views are captured in
// each look beside the drawn page and each of its frames: the tabs, the
// dialogs, the review, its confirm, a workflow saved meanwhile and the
// toast after the save on top of it, the editor with no changes, and a
// member's view.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { config } from './support/approve'
import { move, ticketState } from './support/decision'
import { expect, test } from './support/fixtures'

const info = () => test.info()
import { LOOKS, lookName, newTicket, setLook } from './support/ticket'

async function openEditor(page: Page) {
  await page.goto('/w/PA/admin/workflow')
  await expect(page.getByTestId('wf-lane').locator('button[data-key]').first()).toBeVisible()
}

const col = (page: Page, key: string) => page.getByTestId('wf-lane').locator(`button[data-key="${key}"]`)

/** On a phone, the selected state's own view (Edit <state>), where its fields and Remove… are. */
async function editSelected(page: Page) {
  if (!info().project.name.includes('phone')) return
  await page.getByTestId('wf-edit').click()
  await expect(page.getByTestId('wf-state-view')).toBeVisible()
}

async function allowFromSelected(page: Page, to: string) {
  await page.getByTestId('wf-allow').click()
  await page.getByRole('menuitem', { name: to, exact: true }).or(page.getByRole('button', { name: to, exact: true })).last().click()
  await expect(page.getByTestId('wf-rules')).toBeVisible()
  await page.getByTestId('wf-rules-apply').click()
}

async function reviewAndSave(page: Page, confirm: boolean, reads: string[] = []) {
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  const sheet = page.getByTestId('wf-review')
  await expect(sheet).toBeVisible()
  for (const words of reads) await expect(page.getByTestId('wf-changes')).toContainText(words)
  await expect(page.getByTestId('wf-save')).toHaveText(confirm ? 'Save…' : 'Save')
  await page.getByTestId('wf-save').click()
  if (confirm) {
    await expect(page.getByTestId('wf-confirm')).toBeVisible()
    await page.getByTestId('wf-confirm-save').click()
  }
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
}

test('a state added on the map, then removed while it holds a ticket, strands none', async ({ leadPage: page, lead }) => {
  const before = await config(lead.web)
  const initial: string = before.config.workflow.initial
  const initialLabel: string = before.config.workflow.states.find((s: any) => s.name === initial)?.label ?? initial

  await openEditor(page)
  await expect(page.getByTestId('wf-lane').locator('button[data-key]')).toHaveCount(before.config.workflow.states.length)
  await expect(page.getByTestId('wf-svg')).toBeVisible()

  // Add Needs design after the initial state, and the moves into and out of it.
  await col(page, initial).click()
  await page.getByTestId('wf-add').click()
  await page.getByTestId('wf-add-dialog').getByLabel('Display name').fill('Needs design')
  await page.getByTestId('wf-add-go').click()
  await expect(col(page, 'needs-design')).toHaveAttribute('aria-pressed', 'true')
  await expect(col(page, 'needs-design')).toContainText('new')
  await allowFromSelected(page, initialLabel)
  await col(page, initial).click()
  await allowFromSelected(page, 'Needs design')
  await expect(page.getByTestId('wf-sel')).toContainText('Needs design')
  // What is new says what it is made with (BAT-298).
  await reviewAndSave(page, true, ['State Needs design added (key needs-design)', 'Category: ', `Allows Needs design → ${initialLabel}`, 'No rules: anyone who may move tickets can make it.'])
  await expect(page.getByText(`Saved: version ${before.config_version + 1}.`, { exact: true })).toBeVisible()
  const added = await config(lead.web)
  expect(added.config_version).toBe(before.config_version + 1)
  expect(added.config.workflow.states.map((s: any) => s.name)).toContain('needs-design')

  // A ticket in Needs design; removing the state asks where it goes.
  const t = await newTicket(lead.web, 'Remapped by the editor')
  want(await move(lead.web, t, 'needs-design'), 200, 'ticket.transition')
  await openEditor(page)
  await col(page, 'needs-design').click()
  await editSelected(page)
  await page.getByTestId('wf-remove').click()
  const dialog = page.getByTestId('wf-remove-dialog')
  await expect(dialog).toContainText(`1 ticket is in Needs design (${t})`)
  await expect(dialog.getByRole('radio')).toHaveCount(1)
  await page.getByTestId('wf-remove-go').click()
  await expect(col(page, 'needs-design')).toBeDisabled()
  await page.getByTestId('wf-review-open').click()
  await expect(page.getByTestId('wf-effects')).toContainText(`Moves 1 ticket from Needs design to ${initialLabel} (${t})`)
  await page.getByTestId('wf-save').click()
  await expect(page.getByTestId('wf-confirm')).toContainText(`Moves 1 ticket from Needs design to ${initialLabel}`)
  await page.getByTestId('wf-confirm-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  // The toast names the ticket the save moved and where it is now, as drawn (R191).
  await expect(page.getByText(`Saved: version ${added.config_version + 1}. ${t} is in ${initialLabel}.`, { exact: true })).toBeVisible()

  expect(await ticketState(lead.web, t)).toBe(initial)
  const after = await config(lead.web)
  expect(after.config.workflow.states.map((s: any) => s.name)).not.toContain('needs-design')
  // A save with no edit is not offered: the stored config is the one the editor holds.
  await openEditor(page)
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
})

// R195 (2d.md, "How changes are counted"): a removed state is one change,
// its moves listed under it and not counted again, in the bar, the review's
// heading, its rows and its footer; a phone's review shows four rows, then
// "N more changes" (workflow-editor-phone.html, the review). The draft is
// one this browser keeps, as the editor resumes it: QA, with five moves and
// a ticket, removed with its ticket mapped to the initial state, two
// descriptions changed and five moves added, 8 changes in all, as drawn.
// With BATON_SCREENS set, the review is captured in each look beside the
// drawn frame.
test('a removed state is one change, its moves listed under it, and a phone folds the review past four', async ({ leadPage: page, lead, browser }) => {
  if (out) test.setTimeout(180_000)
  const phone = info().project.name.includes('phone')
  const before = await config(lead.web)
  const c = structuredClone(before.config)
  const initial: string = c.workflow.initial
  const named = (k: string) => c.workflow.states.find((s: any) => s.name === k)?.label || k
  expect(c.workflow.states.map((s: any) => s.name)).toEqual(expect.arrayContaining(['in-progress', 'wont-fix']))
  c.workflow.states.splice(1, 0, { name: 'qa', category: 'active', label: 'QA' })
  c.workflow.transitions.push({ from: [initial, 'in-progress'], to: 'qa' }, { from: ['qa'], to: initial }, { from: ['qa'], to: 'in-progress' })
  c.workflow.transitions.find((e: any) => e.to === 'wont-fix').from.push('qa')
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: c }), 200, 'config.change')
  const t = await newTicket(lead.web, 'Checked in QA')
  want(await move(lead.web, t, 'qa'), 200, 'ticket.transition')

  const stored = await config(lead.web)
  const d = structuredClone(stored.config)
  d.workflow.states = d.workflow.states.filter((s: any) => s.name !== 'qa')
  d.workflow.transitions = d.workflow.transitions
    .filter((e: any) => e.to !== 'qa')
    .map((e: any) => ({ ...e, from: e.from.filter((f: string) => f !== 'qa') }))
    .filter((e: any) => e.from.length > 0)
  d.workflow.states[0].description = 'Ideas, not yet ready.\nSay "later" to park one.'
  d.workflow.states[1].description = 'Pick from here when nothing of yours is in progress'
  const from = d.workflow.states.filter((s: any) => !['done', 'closed'].includes(s.category)).map((s: any) => s.name)
  const into = d.workflow.states.filter((s: any) => ['backlog', 'ready', 'active'].includes(s.category)).map((s: any) => s.name)
  const has = (a: string, b: string) => d.workflow.transitions.some((e: any) => e.to === b && e.from.includes(a))
  const added = from.flatMap((a: string) => into.filter((b: string) => b !== a && !has(a, b)).map((b: string) => [a, b])).slice(0, 5)
  expect(added).toHaveLength(5)
  // A person's moves: one an agent may make never folds.
  for (const [a, b] of added) d.workflow.transitions.push({ from: [a], to: b, guards: { human_only: true } })
  const kept = JSON.stringify({ version: stored.config_version, draft: { cfg: d, map: { qa: initial } } })
  await page.addInitScript((v) => localStorage.setItem('baton.workflow-draft:PA', v), kept)

  const rows = page.getByTestId('wf-changes').locator(':scope > li')
  const review = async () => {
    await expect(page.getByTestId('wf-bar')).toContainText('8 changes')
    await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
    await page.getByTestId('wf-review-open').click()
    await expect(page.getByTestId('wf-review')).toBeVisible()
    await expect(page.locator('#wf-rv-ch')).toHaveText('Changes · 8')
    await expect(page.getByTestId('wf-review-sum')).toContainText('8 changes, moves 1 ticket')
    const removal = rows.filter({ hasText: 'State QA' })
    await expect(removal).toHaveCount(1)
    await expect(removal).toContainText(`State QA, its 1 ticket to ${named(initial)}`)
    for (const words of ['With its 5 moves: ', `${named(initial)} ⇄ QA`, `${named('in-progress')} ⇄ QA`, `QA → ${named('wont-fix')}`]) await expect(removal).toContainText(words)
    await expect(page.getByTestId('wf-changes')).not.toContainText('Stops allowing')
    if (phone) {
      await expect(rows).toHaveCount(5)
      await expect(page.getByTestId('wf-changes-more')).toHaveText('4 more changes, all new moves')
    } else await expect(rows).toHaveCount(8)
  }

  if (out) {
    for (const look of LOOKS) {
      const dir = join(out, info().project.name, lookName(look))
      mkdirSync(dir, { recursive: true })
      const drawn = await browser.newPage({ viewport: page.viewportSize()!, deviceScaleFactor: phone ? 3 : 1 })
      await drawn.goto(mock(phone ? 'workflow-editor-phone.html' : 'workflow-editor.html', look))
      await drawn.waitForTimeout(300)
      const frame = phone ? drawn.locator('figure.device').filter({ has: drawn.locator('figcaption', { hasText: 'Review and save: the changes' }) }) : drawn.locator('section.mock-view[aria-label="Mock-up: the review"]')
      await frame.screenshot({ path: join(dir, '00-mock-r195-review.png') })
      await drawn.close()
      await setLook(lead, look, { page, path: '/w/PA/admin/workflow' })
      await review()
      await page.waitForTimeout(200)
      await page.screenshot({ path: join(dir, 'r195-review.png') })
      if (phone) {
        await page.getByTestId('wf-changes-more').click()
        await expect(rows).toHaveCount(8)
        await page.getByTestId('wf-changes').scrollIntoViewIfNeeded()
        await page.screenshot({ path: join(dir, 'r195-review-more.png') })
      }
      await page.keyboard.press('Escape')
    }
  }

  await openEditor(page)
  await review()
  if (phone) {
    await page.getByTestId('wf-changes-more').click()
    await expect(rows).toHaveCount(8)
    await expect(page.getByTestId('wf-changes-more')).toHaveCount(0)
  }
  // A description with a line break reads as written: each of its lines on a line of its own, marked as added, no quotes around it.
  const described = rows.filter({ hasText: 'Ideas, not yet ready.' })
  await expect(described).toHaveCount(1)
  expect(await described.innerText()).toMatch(/description\s[^"“]*Ideas, not yet ready\.\n[^"“]*Say "later" to park one\./)
  await page.getByTestId('wf-save').click()
  await expect(page.getByTestId('wf-confirm')).toContainText(`Moves 1 ticket from QA to ${named(initial)}`)
  await page.getByTestId('wf-confirm-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  expect(await ticketState(lead.web, t)).toBe(initial)
  const after = await config(lead.web)
  expect(after.config.workflow.states.map((s: any) => s.name)).not.toContain('qa')
})

test('a label change saves after the review with one more click, and no confirm', async ({ leadPage: page, lead }) => {
  const before = await config(lead.web)
  const key: string = before.config.workflow.states[1].name
  // The board's way in, and Advanced (JSON) and back.
  await page.goto('/w/PA/board')
  await page.getByTestId('board-workflow').click()
  await expect(page).toHaveURL(/\/w\/PA\/admin\/workflow$/)
  await page.getByRole('link', { name: /^Advanced/ }).click()
  await page.getByTestId('config-workflow').click()
  await expect(page.getByTestId('wf-lane').locator('button[data-key]').first()).toBeVisible()
  if (info().project.name.includes('phone')) {
    await col(page, key).click()
    await editSelected(page)
    await page.getByLabel('Display name').fill('Renamed column')
  } else await page.getByLabel(`Display name of ${key}`).fill('Renamed column')
  await reviewAndSave(page, false)
  const after = await config(lead.web)
  expect(after.config.workflow.states[1].label).toBe('Renamed column')
  expect(after.config.workflow.states[1].name).toBe(key)
})

test('a new order of the columns that gives a coordinator a move names the move, and the save asks (BAT-301)', async ({ leadPage: page, lead }) => {
  const { config: cfg, config_version: v } = await config(lead.web)
  const [first, second]: string[] = cfg.workflow.states.map((x: { name: string }) => x.name)
  const transitions = [...cfg.workflow.transitions, { from: [second], to: first, guards: { human_only: true } }]
  const named = { ...cfg, workflow: { ...cfg.workflow, transitions }, coordinators: { roles: ['coordinator'], powers: { review_moves: false } } }
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: v, config: named }), 200, 'config.change')
  await openEditor(page)
  if (info().project.name.includes('phone')) {
    await col(page, first).click()
    await editSelected(page)
    await page.getByTestId('wf-state-view').getByRole('button', { name: 'Move down' }).click()
  } else await page.getByLabel(`Display name of ${first}`).press('Alt+ArrowDown')
  await reviewAndSave(page, true, ['Column order: ', 'A coordinator can now make ', 'by the power “Other people-only moves”'])
  expect((await config(lead.web)).config.workflow.states[0].name).toBe(second)
})

/** Gives a state a display name in the editor, at either width. */
async function rename(page: Page, key: string, name: string) {
  if (info().project.name.includes('phone')) {
    await col(page, key).click()
    await editSelected(page)
    await page.getByLabel('Display name').fill(name)
  } else await page.getByLabel(`Display name of ${key}`).fill(name)
}

/**
 * Saves a draft that changes one display name, which pat's save in another
 * session has overtaken, and checks the review it reopens on: the draft is
 * put on top of pat's save (R190, FM-2).
 */
async function saveOvertaken(page: Page, v: number, said: RegExp, touches: string) {
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  await page.getByTestId('wf-save').click()
  const alert = page.getByTestId('wf-meanwhile')
  await expect(alert).toContainText(new RegExp(`^pat saved the workflow while you worked \\(version ${v}, \\d\\d:\\d\\d\\): ${said.source}`))
  await expect(alert).toContainText(`Your change is compared with version ${v} again; ${touches}`)
  await expect(page.getByTestId('wf-review-sum')).toContainText('1 change, no ticket moves')
  await expect(page.getByTestId('wf-review-sum')).toContainText(`Saved as version ${v + 1}, on top of pat’s`)
}

test('a save in another session meanwhile is kept under yours: both changes survive', async ({ leadPage: page, lead }) => {
  const before = await config(lead.web)
  const key: string = before.config.workflow.states[1].name
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  await openEditor(page)
  await rename(page, key, 'Picked up')
  // Checked before pat's save, so the save meets it as a version conflict.
  await expect(page.getByTestId('wf-bar')).toContainText('1 change · checked: nothing stops a save')
  // pat saves Done's description while the lead's draft is open.
  const theirs = structuredClone(before.config)
  theirs.workflow.states.find((x: any) => x.name === 'done').description = 'Shipped and checked'
  want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: theirs }), 200, 'config.change')
  const v = before.config_version + 1
  await saveOvertaken(page, v, /Done’s description changed\./, 'it does not touch what pat changed.')
  // The review lists only the lead's change, not pat's set back.
  await expect(page.getByTestId('wf-review')).not.toContainText('Shipped and checked')
  await page.getByTestId('wf-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  await expect(page.getByText(`Saved: version ${v + 1}, on top of pat’s.`, { exact: true })).toBeVisible()
  const after = await config(lead.web)
  expect(after.config_version).toBe(v + 1)
  expect(after.config.workflow.states[1].label).toBe('Picked up')
  expect(after.config.workflow.states.find((x: any) => x.name === 'done').description).toBe('Shipped and checked')
})

test('a change both sessions made keeps yours, and the alert names it', async ({ leadPage: page, lead }) => {
  const before = await config(lead.web)
  const st = before.config.workflow.states[1]
  const key: string = st.name
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  await openEditor(page)
  await rename(page, key, 'Picked up')
  await expect(page.getByTestId('wf-bar')).toContainText('1 change · checked: nothing stops a save')
  const theirs = structuredClone(before.config)
  theirs.workflow.states[1].label = 'Started'
  want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: theirs }), 200, 'config.change')
  const v = before.config_version + 1
  const name: string = st.label || key
  await saveOvertaken(page, v, new RegExp(`${name}’s display name changed\\.`), `you both changed ${name}’s display name, and yours is kept.`)
  await expect(page.getByTestId('wf-review')).toContainText('display name Started → Picked up')
  await page.getByTestId('wf-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  const after = await config(lead.web)
  expect(after.config_version).toBe(v + 1)
  expect(after.config.workflow.states[1].label).toBe('Picked up')
})

test('a check after a save in another session puts the draft on top before any save: the bar keeps your count, and the review opens on the alert', async ({ leadPage: page, lead }) => {
  const before = await config(lead.web)
  const key: string = before.config.workflow.states[1].name
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  await openEditor(page)
  await rename(page, key, 'Picked up')
  await expect(page.getByTestId('wf-bar')).toContainText('1 change · checked: nothing stops a save')
  const theirs = structuredClone(before.config)
  theirs.workflow.states.find((x: any) => x.name === 'done').description = 'Shipped and checked'
  want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: theirs }), 200, 'config.change')
  const v = before.config_version + 1
  // The lead edits on; this edit's check is the first to meet pat's save.
  await (info().project.name.includes('phone') ? page.getByLabel('Display name') : page.getByLabel(`Display name of ${key}`)).fill('Picked up first')
  // R190: the count is the lead's own change, not pat's set back as another.
  await expect(page.getByTestId('wf-bar')).toContainText('1 change · checked: nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  const alert = page.getByTestId('wf-meanwhile')
  await expect(alert).toContainText(new RegExp(`^pat saved the workflow while you worked \\(version ${v}, \\d\\d:\\d\\d\\): Done’s description changed\\.`))
  await expect(alert).toContainText(`Your change is compared with version ${v} again; it does not touch what pat changed.`)
  await expect(page.getByTestId('wf-review-sum')).toContainText('1 change, no ticket moves')
  await expect(page.getByTestId('wf-review-sum')).toContainText(`Saved as version ${v + 1}, on top of pat’s`)
  await expect(page.getByTestId('wf-review')).not.toContainText('Shipped and checked')
  await page.getByTestId('wf-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  await expect(page.getByText(`Saved: version ${v + 1}, on top of pat’s.`, { exact: true })).toBeVisible()
  const after = await config(lead.web)
  expect(after.config_version).toBe(v + 1)
  expect(after.config.workflow.states[1].label).toBe('Picked up first')
  expect(after.config.workflow.states.find((x: any) => x.name === 'done').description).toBe('Shipped and checked')
})

/** pat saves Triage, an empty state reached from the initial one, on top of the config start. */
async function patAddsTriage(pat: Awaited<ReturnType<typeof humanOn>>, start: any) {
  const initial: string = start.config.workflow.initial
  const added = structuredClone(start.config)
  added.workflow.states.splice(1, 0, { name: 'triage', category: start.config.workflow.states[0].category, label: 'Triage' })
  added.workflow.transitions.push({ from: [initial], to: 'triage' }, { from: ['triage'], to: initial })
  want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: start.config_version, config: added }), 200, 'config.change')
}

/** The initial state of the config start, as the editor names it. */
function initialName(start: any): string {
  const initial: string = start.config.workflow.initial
  return start.config.workflow.states.find((s: any) => s.name === initial)?.label || initial
}

// R196: the saved-meanwhile alert counts what pat changed as the review
// counts a draft (2d.md, "How changes are counted"): a state pat added is
// one change, and each move added with it a change of its own.
test('a state another session added is one change in the alert, and each move added with it is one more', async ({ leadPage: page, lead }) => {
  const start = await config(lead.web)
  const other: string = start.config.workflow.states[1].name
  const initial: string = start.config.workflow.initial
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  await openEditor(page)
  await rename(page, other, 'Picked up')
  await expect(page.getByTestId('wf-bar')).toContainText('1 change · checked: nothing stops a save')
  // pat adds Triage and its two moves while the lead's draft is open.
  await patAddsTriage(pat, start)
  const v = start.config_version + 1
  await page.getByTestId('wf-review-open').click()
  await page.getByTestId('wf-save').click()
  // The server lists the moves by from and to, in key order.
  const allows = [`${initial}->triage`, `triage->${initial}`].sort().map((k) => `Allows ${k.split('->').map((s) => (s === 'triage' ? 'Triage' : initialName(start))).join(' → ')}`)
  await expect(page.getByTestId('wf-meanwhile')).toContainText(`pat saved the workflow while you worked (version ${v}`)
  await expect(page.getByTestId('wf-meanwhile')).toContainText(`: State Triage added (key triage); ${allows.join('; ')}.`)
})

test('a state another session removed stays removed, and the alert lists your change dropped with it', async ({ leadPage: page, lead }) => {
  const start = await config(lead.web)
  const other: string = start.config.workflow.states[1].name
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  // pat adds Triage; the lead's draft renames it and another state.
  await patAddsTriage(pat, start)
  await openEditor(page)
  await rename(page, other, 'Picked up')
  // The draft is kept in this browser, so the editor opens on it again.
  await openEditor(page)
  await rename(page, 'triage', 'Sorting')
  // Checked against the version the draft was read at; then pat removes Triage while it is open.
  await expect(page.getByTestId('wf-bar')).toContainText('2 changes · checked: nothing stops a save')
  want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: start.config_version + 1, config: start.config }), 200, 'config.change')
  const v = start.config_version + 2
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  await page.getByTestId('wf-save').click()
  await expect(page.getByTestId('wf-meanwhile')).toContainText(`pat saved the workflow while you worked (version ${v}`)
  // R196: pat's removal is one change, the two moves removed with Triage in its clause.
  await expect(page.getByTestId('wf-meanwhile')).toContainText(`: State Triage removed, with its 2 moves: ${initialName(start)} ⇄ Triage.`)
  // R191: the removal stands; the alert lists what of yours went with it, and says the state can come back.
  await expect(page.getByTestId('wf-dropped')).toHaveText('pat removed Triage, so your change to it was dropped: Triage’s display name. You can add the state back.')
  await expect(page.getByTestId('wf-review-sum')).toContainText(`1 change, no ticket moves`)
  await page.getByTestId('wf-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  await expect(page.getByText(`Saved: version ${v + 1}, on top of pat’s.`, { exact: true })).toBeVisible()
  const after = await config(lead.web)
  expect(after.config.workflow.states.map((x: any) => x.name)).not.toContain('triage')
  expect(after.config.workflow.states.find((x: any) => x.name === other).label).toBe('Picked up')
})

test('a draft whose only change went with a state another session removed leaves nothing to save, and says what was dropped', async ({ leadPage: page, lead }) => {
  const start = await config(lead.web)
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  await patAddsTriage(pat, start)
  await openEditor(page)
  await rename(page, 'triage', 'Sorting')
  await expect(page.getByTestId('wf-bar')).toContainText('1 change · checked: nothing stops a save')
  want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: start.config_version + 1, config: start.config }), 200, 'config.change')
  const v = start.config_version + 2
  await page.getByTestId('wf-review-open').click()
  await page.getByTestId('wf-save').click()
  await expect(
    page.getByText(
      new RegExp(`^pat saved the workflow while you worked \\(version ${v}, \\d\\d:\\d\\d\\): .+ pat removed Triage, so your change to it was dropped: Triage’s display name\\. You can add the state back\\. Nothing else is left to save\\.$`),
    ),
  ).toBeVisible()
  await expect(page.getByTestId('wf-review')).toHaveCount(0)
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  expect((await config(lead.web)).config_version).toBe(v)
})

test('a save meanwhile that holds every change of yours leaves nothing to save, and says so', async ({ leadPage: page, lead }) => {
  const before = await config(lead.web)
  const st = before.config.workflow.states[1]
  const key: string = st.name
  const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
  await openEditor(page)
  await rename(page, key, 'Picked up')
  await expect(page.getByTestId('wf-bar')).toContainText('1 change · checked: nothing stops a save')
  const theirs = structuredClone(before.config)
  theirs.workflow.states[1].label = 'Picked up'
  want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: theirs }), 200, 'config.change')
  const v = before.config_version + 1
  await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
  await page.getByTestId('wf-review-open').click()
  await page.getByTestId('wf-save').click()
  await expect(page.getByText(new RegExp(`^pat saved the workflow while you worked \\(version ${v}, \\d\\d:\\d\\d\\): .+ It holds all your changes, so nothing is left to save\\.$`))).toBeVisible()
  await expect(page.getByTestId('wf-review')).toHaveCount(0)
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  const after = await config(lead.web)
  expect(after.config_version).toBe(v)
  expect(after.config.workflow.states[1].label).toBe('Picked up')
})

test('a problem is drawn on its column and its row, and Save stays off until it is fixed', async ({ leadPage: page, lead }) => {
  const c = (await config(lead.web)).config
  const key: string = c.workflow.initial
  const name: string = c.workflow.states.find((s: any) => s.name === key)?.label || key
  test.skip(info().project.name.includes('phone'), 'a phone draws problems under the map: 70-workflow-phone')
  await openEditor(page)
  const box = page.getByLabel(`${name} awaits a human`)
  // Awaits a human is a switch with its state in words, as drawn (workflow-editor.html) and as the phone's.
  await expect(box).toHaveAttribute('role', 'switch')
  await expect(page.locator('label', { has: box })).toHaveText('Off')
  await box.check()
  await expect(page.locator('label', { has: box })).toHaveText('On')
  const bar = page.getByTestId('wf-bar-problems')
  await expect(bar).toHaveText('1 problem stops the save')
  // As drawn, the bar offers Go to the first in place of Discard… while a problem stands (R191).
  await expect(page.getByTestId('wf-bar').getByRole('button', { name: 'Discard…' })).toHaveCount(0)
  await expect(col(page, key)).toHaveClass(/bad/)
  await expect(box).toHaveAttribute('aria-invalid', 'true')
  const notice = page.getByTestId('wf-problem')
  await expect(notice).toContainText(`${name} waits for a person, but no human-only move leads from ${name} to an open state`)
  await expect(notice).toContainText(`Make a move from ${name} to an open state human only, or turn Awaits a human off.`)
  // Go to the first goes to the first problem; the review keeps Save off and links back to the row.
  await page.getByTestId('wf-go-first').click()
  await expect(page.locator(`#wf-p-${key}`)).toBeFocused()
  await page.getByTestId('wf-review-open').click()
  await expect(page.getByTestId('wf-save')).toBeDisabled()
  await page.getByTestId('wf-violations').getByRole('button', { name: 'Go to it' }).click()
  await expect(page.getByTestId('wf-review')).toHaveCount(0)
  await expect(page.locator(`#wf-p-${key}`)).toBeFocused()
  // The state's moves, where it is fixed.
  await notice.getByRole('button', { name: `${name}’s moves` }).click()
  await expect(page.getByTestId('wf-moves')).toBeVisible()
  if (info().project.name.includes('phone')) await page.getByRole('combobox', { name: 'Show' }).selectOption('states')
  else await page.getByRole('tab', { name: 'States' }).click()
  await page.getByLabel(`${name} awaits a human`).uncheck()
  await expect(page.getByTestId('wf-problem')).toHaveCount(0)
  await expect(col(page, key)).not.toHaveClass(/bad/)
})

test('a member sees the map and who may change it, with no fields and no bar', async ({ leadPage: page, lead, baton, context }) => {
  const dev = await humanOn(lead.web, 'PA', 'dev', 'member')
  await context.addCookies([dev.browserCookie(baton.url)])
  await page.goto('/w/PA/admin/workflow')
  // As drawn (workflow-editor.html, a member's view): the line names the admins, then the map alone.
  await expect(page.getByTestId('wf-readonly')).toHaveText(/^How tickets move on .+’s board\. Only admins change it: (.+, )?lead( and .+)?\.$/)
  await expect(page.getByTestId('wf-map')).toBeVisible()
  await expect(page.getByRole('tablist')).toHaveCount(0)
  await expect(page.getByRole('table')).toHaveCount(0)
  await expect(page.getByTestId('workflow-page').getByRole('textbox')).toHaveCount(0)
  await expect(page.getByRole('link', { name: /^Advanced/ })).toHaveCount(0)
  await expect(page.getByTestId('wf-unchanged')).toHaveCount(0)
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
})

const out = process.env.BATON_SCREENS
const mock = (name: string, look: { palette: string; theme: string }) => `file://${fileURLToPath(new URL(`../../docs/design/blend/${name}`, import.meta.url))}?p=${look.palette === 'graphite' ? 'b' : 'c'}&t=${look.theme}`

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`editor screens beside the drawn page, ${theme} @webkit`, async ({ leadPage: page, lead, browser }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (name: string, full = true) => {
      // A whole page is taken from the top, so a sticky header or bar is drawn in its place, not over the content.
      if (full) await page.evaluate(() => window.scrollTo(0, 0))
      await page.waitForTimeout(200)
      await page.screenshot({ path: join(dir, `${name}.png`), fullPage: full })
    }
    const phone = info.project.name.includes('phone')
    // The drawn page, in a context of its own: it is a file, off the app's origin.
    const drawn = await browser.newPage({ viewport: page.viewportSize()!, deviceScaleFactor: phone ? 3 : 1 })
    await drawn.goto(mock(phone ? 'workflow-editor-phone.html' : 'workflow-editor.html', look))
    await drawn.waitForTimeout(300)
    await drawn.screenshot({ path: join(dir, '00-mock.png'), fullPage: true })
    await drawn.close()
    await setLook(lead, look, { page, path: '/w/PA/admin/workflow' })
    await expect(page.getByTestId('wf-lane').locator('button[data-key]').first()).toBeVisible()
    await shot('01-editor')
    const first = page.getByTestId('wf-lane').locator('button[data-key]').nth(1)
    await first.click()
    await page.getByTestId('wf-add').click()
    await page.getByTestId('wf-add-dialog').getByLabel('Display name').fill('Needs design')
    await page.getByTestId('wf-add-go').click()
    await expect(page.getByTestId('wf-bar')).toContainText('nothing stops a save')
    await shot('02-draft')
    await page.getByTestId('wf-review-open').click()
    await expect(page.getByTestId('wf-review')).toBeVisible()
    await shot('03-review', false)
    await page.keyboard.press('Escape')
    if (phone) await page.getByRole('combobox', { name: 'Show' }).selectOption('moves')
    else await page.getByRole('tab', { name: 'Moves' }).click()
    await shot('04-moves')
    await page.getByRole('button', { name: /^Rules for / }).first().click()
    await expect(page.getByTestId('wf-rules').or(page.getByTestId('wf-split'))).toBeVisible()
    await shot('05-rules', false)
    await page.keyboard.press('Escape')
    await first.click()
    await editSelected(page)
    await page.getByTestId('wf-remove').click()
    await expect(page.getByTestId('wf-remove-dialog')).toBeVisible()
    await shot('06-remove', false)
    await page.keyboard.press('Escape')
    if (phone) await page.goBack()
    // A problem that stops a save, on its column and row (on a phone, under the map).
    const c = (await config(lead.web)).config
    const key: string = c.workflow.initial
    if (phone) {
      await col(page, key).click()
      await editSelected(page)
    } else await page.getByRole('tab', { name: 'States' }).click()
    await page.getByLabel(`${c.workflow.states.find((s: any) => s.name === key)?.label || key} awaits a human`).check()
    if (phone) await page.goBack()
    await expect(page.getByTestId('wf-problem')).toBeVisible()
    await shot('07-problems')
  })
}

/** A drawn frame's file name: "Mock-up: the Moves tab" is 00-mock-the-moves-tab. */
const frameFile = (label: string) => `00-mock-${label.replace(/^Mock-up: /, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')}.png`

/** Shows a tab: a tab on a desktop, the Show select on a phone. */
async function showTab(page: Page, phone: boolean, id: string, label: string) {
  if (phone) await page.getByRole('combobox', { name: 'Show' }).selectOption(id)
  else await page.getByRole('tab', { name: label }).click()
}

for (const look of LOOKS) {
  const theme = lookName(look)
  test(`the editor's other frames beside the drawn ones, ${theme} @webkit`, async ({ leadPage: page, lead, baton, browser, context }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const shot = async (name: string, full = true) => {
      await page.waitForTimeout(200)
      await page.screenshot({ path: join(dir, `${name}.png`), fullPage: full })
    }
    const phone = info.project.name.includes('phone')
    // Each drawn frame on its own, to set beside the capture of the same view.
    const drawn = await browser.newPage({ viewport: page.viewportSize()!, deviceScaleFactor: phone ? 3 : 1 })
    await drawn.goto(mock(phone ? 'workflow-editor-phone.html' : 'workflow-editor.html', look))
    await drawn.waitForTimeout(300)
    for (const frame of await drawn.locator('section.mock-view[aria-label^="Mock-up: "]').all()) await frame.screenshot({ path: join(dir, frameFile((await frame.getAttribute('aria-label'))!)) })
    await drawn.close()

    // QA holds a ticket, so removing it asks where the ticket goes.
    const before = await config(lead.web)
    const c = structuredClone(before.config)
    const initial: string = c.workflow.initial
    c.workflow.states.splice(1, 0, { name: 'qa', category: 'active', label: 'QA' })
    c.workflow.transitions.push({ from: [initial], to: 'qa' }, { from: ['qa'], to: initial })
    want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: before.config_version, config: c }), 200, 'config.change')
    const t = await newTicket(lead.web, 'Refund rules for gift cards')
    want(await move(lead.web, t, 'qa'), 200, 'ticket.transition')

    await setLook(lead, look, { page, path: '/w/PA/admin/workflow' })
    await expect(page.getByTestId('wf-unchanged')).toBeVisible()
    await shot('18-unchanged')
    await showTab(page, phone, 'fields', 'Required fields')
    await expect(page.getByTestId('wf-fields')).toBeVisible()
    await shot('14-fields')
    await showTab(page, phone, 'authority', 'Authority')
    await expect(page.getByTestId('wf-authority')).toBeVisible()
    // R189's FM-3: the tab says where authority is edited, and links there.
    await expect(page.getByTestId('wf-authority').getByTestId('authority-line')).toContainText('authority is edited in Config')
    await expect(page.getByTestId('wf-authority').getByTestId('authority-line')).not.toContainText('JSON above')
    await expect(page.getByTestId('wf-authority-config')).toHaveAttribute('href', '/w/PA/admin/config#authority')
    await shot('15-authority')
    await showTab(page, phone, 'states', 'States')
    await col(page, 'qa').click()
    await editSelected(page)
    await page.getByTestId('wf-remove').click()
    await page.getByTestId('wf-remove-go').click()
    await expect(col(page, 'qa')).toBeDisabled()
    await page.getByTestId('wf-review-open').click()
    await page.getByTestId('wf-save').click()
    await expect(page.getByTestId('wf-confirm')).toBeVisible()
    await shot('16-confirm', false)
    // Someone saves meanwhile: the confirm's save is reviewed again, never saved blind.
    // The alert names who saved, when and in which version, and what changed
    // (R189, FM-2), and the draft is put on top of that save (R190): here
    // pat's, in another session, as drawn.
    const pat = await humanOn(lead.web, 'PA', 'pat', 'admin')
    const now = await config(lead.web)
    const theirs = structuredClone(now.config)
    theirs.workflow.states.find((x: any) => x.name === 'done').description = 'Shipped and checked'
    want(await pat.call('PUT', '/v1/workspaces/PA/config', { expected_version: now.config_version, config: theirs }), 200, 'config.change')
    await page.getByTestId('wf-confirm-save').click()
    // QA's removal, its two moves under it, is the draft's one change (R195).
    await expect(page.getByTestId('wf-meanwhile')).toContainText(
      new RegExp(
        `^pat saved the workflow while you worked \\(version ${now.config_version + 1}, \\d\\d:\\d\\d\\): Done’s description changed\\.Your change is compared with version ${now.config_version + 1} again; it does not touch what pat changed\\.`,
      ),
    )
    await expect(page.getByTestId('wf-review-sum')).toContainText(`Saved as version ${now.config_version + 2}, on top of pat’s`)
    await shot('17-meanwhile', false)
    // Saved, the toast names the version, whose save it is on top of, and where the moved ticket is, as drawn (R191).
    await page.getByTestId('wf-save').click()
    await page.getByTestId('wf-confirm-save').click()
    await expect(page.getByText(new RegExp(`^Saved: version ${now.config_version + 2}, on top of pat’s\\. ${t} is in .+\\.$`))).toBeVisible()
    await shot('20-saved', false)

    // A member's view: the map, and who may change it.
    const dev = await humanOn(lead.web, 'PA', 'dev', 'member')
    await context.addCookies([dev.browserCookie(baton.url)])
    await setLook({ ...lead, web: dev }, look, { page, path: '/w/PA/admin/workflow' })
    await expect(page.getByTestId('wf-readonly')).toBeVisible()
    await shot('19-member')
  })
}
