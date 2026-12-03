// Playwright test 41 (slice 2b follow-up plan, section 7; ruling R52):
// every field the API calls markdown is edited with the one editor. The
// manifest (src/lib/markdownFields.ts, which a unit test checks against
// the schema's format: markdown fields) names each field and the form
// that binds it; this test opens every such form in the browser, finds the
// field's control inside the shared editor with its toolbar, formats a
// word with Cmd or Ctrl+B, sends the form, and checks the server holds the
// box's words byte for byte. A field that no form offers is listed as such.
import type { Locator, Page } from '@playwright/test'
import { MARKDOWN_FIELDS } from '../src/lib/markdownFields'
import { agentOn, want } from './support/api'
import { config } from './support/approve'
import { newArc, shape } from './support/arcs'
import { decision, raise, utf8 } from './support/decision'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import { newTicket, openTicket, pickMove } from './support/ticket'

const seen = new Set<string>()

/** The field's control: a textarea carrying its key, inside the shared editor, beside its toolbar. */
async function control(page: Page | Locator, key: string): Promise<Locator> {
  const editor = page.locator(`[data-markdown-editor]:has(textarea[data-api-field="${key}"])`)
  await expect(editor, key).toHaveCount(1)
  await expect(editor.getByRole('toolbar', { name: 'Formatting' }), `${key}'s toolbar`).toBeVisible()
  seen.add(key)
  return editor.locator(`textarea[data-api-field="${key}"]`)
}

/** Fills a box with words and makes one of them bold with the shortcut; the box's value. */
async function fillBold(area: Locator, words: string, bold: string): Promise<string> {
  await area.fill(words)
  const at = words.indexOf(bold)
  await area.evaluate((el: HTMLTextAreaElement, [a, b]) => {
    el.focus()
    el.setSelectionRange(a, b)
  }, [at, at + bold.length])
  await area.press('ControlOrMeta+b')
  const v = await area.inputValue()
  expect(v).toContain(`**${bold}**`)
  return v
}

test('every markdown field a form offers renders the shared editor, and the server stores what the box holds @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)

  // summary.update: the four fields, edited in place.
  const t1 = await newTicket(lead.web, 'Editor fields: the summary', { goal: 'Old goal.' })
  await openTicket(page, t1)
  await page.getByTestId('edit-summary').click()
  const editor = page.getByTestId('summary-editor')
  const sent: Record<string, string> = {}
  for (const [f, words, b] of [
    ['goal', 'Totals follow the decided rule.', 'decided'],
    ['status', 'Rounding fixed; CI running.', 'fixed'],
    ['next_step', 'Merge after review.', 'review'],
    ['notes', 'Context:\n- terms page\n- receipts', 'terms'],
  ] as const) {
    sent[f] = await fillBold(await control(editor, `summary.update ${f}`), words, b)
  }
  await editor.getByTestId('summary-save').click()
  await expect(editor).toBeHidden()
  const s1 = want(await lead.web.call('GET', `/v1/tickets/${t1}/summary`), 200, 'summary.get').summary
  for (const f of ['goal', 'status', 'next_step', 'notes'] as const) expect(utf8(s1[f] ?? s1.fields?.[f]), f).toEqual(utf8(sent[f]))

  // ticket.transition summary.*: a move into a state that needs all four asks for them in the editor.
  const c = await config(lead.web)
  const states = c.config.workflow.states.map((st: { name: string; required_fields?: string[] }) => (st.name === 'ready' ? { ...st, required_fields: ['summary.goal', 'summary.status', 'summary.next_step', 'summary.notes'] } : st))
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, workflow: { ...c.config.workflow, states } } }), 200, 'config.change')
  const t2 = await newTicket(lead.web, 'Editor fields: a move')
  await openTicket(page, t2)
  // The header's Move (round 1, R1-19).
  await pickMove(page, t2, 'ready')
  const fields = page.getByTestId('missing-fields')
  await expect(fields).toBeVisible()
  const moved: Record<string, string> = {}
  for (const [f, words, b] of [
    ['goal', 'A goal written in the move.', 'goal'],
    ['status', 'A status written in the move.', 'status'],
    ['next_step', 'A next step written in the move.', 'next'],
    ['notes', 'Notes written in the move.', 'Notes'],
  ] as const) {
    moved[f] = await fillBold(await control(fields, `ticket.transition summary.${f}`), words, b)
  }
  await page.getByRole('dialog').getByRole('button', { name: 'Move to ready' }).click()
  await expect(fields).toBeHidden()
  const s2 = want(await lead.web.call('GET', `/v1/tickets/${t2}/summary`), 200, 'summary.get').summary
  for (const f of ['goal', 'status', 'next_step', 'notes'] as const) expect(utf8(s2[f] ?? s2.fields?.[f]), f).toEqual(utf8(moved[f]))

  // entry.append body: the composer.
  await openTicket(page, t1)
  // The composer at the activity's end, its tools in once it has focus (R121b).
  const composer = page.getByTestId('composer-inline')
  await composer.getByTestId('composer-body').focus()
  const box = await control(composer, 'entry.append body')
  const body = await fillBold(box, 'The receipt lists the discount first.', 'discount')
  await composer.getByTestId('composer-add').click()
  await expect(box).toHaveValue('')
  const rows = want(await lead.web.call('GET', `/v1/tickets/${t1}/entries`, undefined, { limit: 10 }), 200, 'entry.list').entries
  const e = want(await lead.web.call('GET', `/v1/tickets/${t1}/entries/${rows[0].id}`), 200, 'entry.get').entry
  expect(utf8(e.body)).toEqual(utf8(body))

  // decision.raise fields.context: the raise form.
  await page.goto('/w/PA/decide/new')
  const form = page.getByTestId('raise-form')
  await form.getByTestId('raise-question').fill('Round each line, or the total?')
  await form.getByTestId('raise-label-0').fill('Each line')
  await form.getByTestId('raise-trade-0').fill('Matches the receipt')
  await form.getByTestId('raise-label-1').fill('The total')
  await form.getByTestId('raise-trade-1').fill('One rounding')
  await pickIn(form.getByTestId('raise-addressee'), 'role:owner')
  const context = await fillBold(await control(form, 'decision.raise fields.context'), 'The terms page says round the total.', 'total')
  await form.getByTestId('raise-submit').click()
  await expect(page.getByTestId('decision-page')).toBeVisible()
  const key = (await page.getByTestId('decision-page').getAttribute('data-key'))!
  expect(utf8((await decision(lead.web, key)).context)).toEqual(utf8(context))

  // decision.amend fields.context: the amend dialog on the raiser's own request.
  const own = await raise(lead.web, { question: 'Show the code used on the receipt?', urgency: 'low' })
  await page.goto(`/d/${own.key}`)
  await page.getByTestId('action-amend').click()
  const dialog = page.getByRole('dialog')
  const amended = await fillBold(await control(dialog, 'decision.amend fields.context'), 'Asked by support twice this week.', 'twice')
  await dialog.getByRole('button', { name: /^Amend/ }).click()
  await expect(dialog).toBeHidden()
  expect(utf8((await decision(lead.web, own.key)).context)).toEqual(utf8(amended))

  // ticket.create summary.goal and summary.notes: the new-ticket form's Goal and Description (ruling R94).
  await page.goto('/w/PA/new')
  const create = page.getByTestId('new-ticket')
  await create.getByLabel('Title').fill('Editor fields: a described ticket')
  const goal = await fillBold(await control(create, 'ticket.create summary.goal'), 'Receipts list the discount first.', 'discount')
  const notes = await fillBold(await control(create, 'ticket.create summary.notes'), 'Steps:\n1. Apply a code\n2. Pay by gift card', 'Steps')
  await create.getByRole('button', { name: 'Create ticket' }).click()
  await expect(page).toHaveURL(/\/t\/PA-\d+$/)
  const made = new URL(page.url()).pathname.split('/').pop()!
  const s3 = want(await lead.web.call('GET', `/v1/tickets/${made}/summary`), 200, 'summary.get').summary
  expect(utf8(s3.goal ?? s3.fields?.goal), 'goal').toEqual(utf8(goal))
  expect(utf8(s3.notes ?? s3.fields?.notes), 'notes').toEqual(utf8(notes))

  // config.change config.agent_rules: the Config page's Agents and claims card.
  await page.goto('/w/PA/admin/config#agents')
  const panel = page.getByTestId('cfg-card-agents')
  const rules = await fillBold(await control(panel, 'config.change config.agent_rules'), 'Ask the owner with a question, never in a note.', 'question')
  await panel.getByTestId('cfg-save').click()
  await expect(page.getByText(/^Agents and claims: saved as config version \d+\.$/)).toBeVisible()
  expect(utf8(want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get').config.agent_rules)).toEqual(utf8(rules))

  // item.update fields.detail: a plan step's edit on the arc page, its Detail folded (BAT-143).
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead.web, 'Editor fields: a step with a detail')
  await shape(lead.web, planner, arc, ['Receipts list the discount'])
  await page.goto(`/t/${arc}`)
  await page.getByTestId('arc-step-menu').click()
  await page.getByTestId('arc-step-edit').click()
  const stepDialog = page.getByRole('dialog', { name: 'Edit the step' })
  await stepDialog.getByTestId('edit-item-detail').locator('summary').click()
  const detail = await fillBold(await control(stepDialog, 'item.update fields.detail'), 'Sort the lines by discount first.', 'discount')
  await stepDialog.getByRole('button', { name: 'Save the step' }).click()
  await expect(stepDialog).toBeHidden()
  const step = want(await lead.web.call('GET', `/v1/tickets/${arc}/items`), 200, 'item.list').items[0]
  expect(utf8(want(await lead.web.call('GET', `/v1/tickets/${arc}/items/${step.id}`), 200, 'item.get').item.detail)).toEqual(utf8(detail))

  // Every field the manifest says a form binds was found in its form.
  const offered = Object.entries(MARKDOWN_FIELDS)
    .filter(([, f]) => 'site' in f)
    .map(([k]) => k)
    .sort()
  expect([...seen].sort()).toEqual(offered)
})
