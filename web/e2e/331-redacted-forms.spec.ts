// Forms that write over a text redacted while they are open (BAT-318): a
// move's summary fields, a hand-off's summary edit and the ticket's own
// form let go of what nobody typed over and keep what was typed; and after
// a refusal the next press waits for the text as it reads now, so one
// press is enough. A template's editor and a leaning's line, whose saves
// nothing refuses, let go of the words as the page hears of the redaction.
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { config } from './support/approve'
import { raise, ticketState } from './support/decision'
import { expect, test } from './support/fixtures'
import { editSummary, key, newTicket, openTicket, pickMove, writeDb } from './support/ticket'
import { approvalWeighIn, leaningsOn } from './support/weighIn'

type Target = { object: string; id: string; field: string }

async function redact(web: WebClient, ...targets: Target[]): Promise<void> {
  const plan = want(await web.call('POST', '/v1/workspaces/PA/redactions/plan', { targets }), 200, 'plan')
  want(await web.call('POST', '/v1/workspaces/PA/redactions', { targets, reason: 'a token', as_of_seq: plan.as_of_seq, idempotency_key: key('r') }), 201, 'apply')
}

const TOLD = /may still hold them/
const summary = async (web: WebClient, t: string) => want(await web.call('GET', `/v1/tickets/${t}/summary`), 200, 'summary.get').summary as Record<string, string>

test('a move’s form: what was typed stays through a redaction, an empty field stays empty, its notice lets go of the redacted words, and the move is made', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const c = await config(lead.web)
  const states = c.config.workflow.states.map((st: { name: string }) => (st.name === 'ready' ? { ...st, required_fields: ['summary.status', 'summary.next_step'] } : st))
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { expected_version: c.config_version, config: { ...c.config, workflow: { ...c.config.workflow, states } } }), 200, 'config.change')
  const t = await newTicket(lead.web, 'Pay the desk', { goal: 'It is paid once.' })
  await openTicket(page, t)
  await pickMove(page, t, 'ready')
  const form = page.getByTestId('missing-fields')
  await form.getByLabel('Summary status').fill('Built. The desk pays.')
  await editSummary(lead.web, t, { status: 'Marblewren pays.', next_step: 'Ask Marblewren.' })
  await form.getByLabel('Summary next step').fill('Close it.')
  const send = page.getByRole('dialog').getByRole('button', { name: 'Move to Ready' })
  await send.click()
  await expect(page.getByTestId('move-conflict')).toContainText('Marblewren pays.')
  await form.getByLabel('Summary next step').fill('')
  await redact(lead.web, { object: 'summary', id: t, field: 'status' }, { object: 'summary', id: t, field: 'next_step' })
  await expect(form.getByTestId('redacted-under')).toContainText(TOLD, { timeout: 18_000 })
  await expect(form).not.toContainText('Marblewren')
  await expect(form.getByLabel('Summary status')).toHaveValue('Built. The desk pays.')
  await expect(form.getByLabel('Summary next step')).toHaveValue('')
  await form.getByLabel('Summary next step').fill('Close it.')
  await send.click()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(await ticketState(lead.web, t)).toBe('ready')
  expect(await summary(lead.web, t)).toMatchObject({ status: 'Built. The desk pays.', next_step: 'Close it.' })
})

test('a hand-off’s summary edit over a redaction: refused once in plain words, then handed off', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Pay the desk', { goal: 'It is paid once.' })
  await editSummary(lead.web, t, { status: 'Marblewren pays.' })
  await openTicket(page, t)
  const card = page.getByTestId('composer-inline')
  await card.getByLabel('Type').selectOption('handoff')
  await card.getByLabel('Stopped at').fill('The desk is told.')
  await card.getByTestId('handoff-summary-on').check()
  await card.getByLabel('Status').fill('The desk pays.')
  await redact(lead.web, { object: 'summary', id: t, field: 'status' })
  await card.getByTestId('composer-add').click()
  const said = card.locator('[data-code="text_redacted"]')
  await expect(said).toContainText(`Words of ${t}’s summary were redacted`)
  await expect(said.getByText(/over_redacted/)).toBeHidden()
  expect((await summary(lead.web, t)).status).toMatch(/^redacted by lead/)
  await expect(card.getByLabel('Status')).toHaveValue('The desk pays.')
  await card.getByTestId('composer-add').click()
  await expect.poll(async () => (await summary(lead.web, t)).status).toBe('The desk pays.')
})

test('a ticket’s form lets go of a redacted title nobody typed over, and saves the rest', async ({ leadPage: page, lead }) => {
  const { ticket } = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: 'Pay Marblewren by post' }), 201, 'ticket')
  await openTicket(page, ticket.key)
  await page.getByTestId('edit-ticket').click()
  const form = page.getByTestId('edit-form')
  await form.locator('[name=priority]').selectOption('high')
  await redact(lead.web, { object: 'ticket', id: ticket.key, field: 'title' })
  await expect(form.locator('[name=title]')).toHaveValue(/^redacted by lead/, { timeout: 18_000 })
  await expect(form.getByTestId('redacted-under')).toHaveCount(0)
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0, { timeout: 10_000 })
  const now = want(await lead.web.call('GET', `/v1/tickets/${ticket.key}`), 200, 'ticket').ticket
  expect([now.title.slice(0, 16), now.priority]).toEqual(['redacted by lead', 'high'])
})

test('after a refusal one press is enough: Save waits for the text as it reads now, in an item, a decision and a document; a ticket’s form says it at once', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(90_000)
  // Each read of what is edited is slow, so a press made at once comes before it.
  const slow = (path: RegExp) => page.route(path, async (r) => {
    if (r.request().method() === 'GET') await new Promise((ok) => setTimeout(ok, 1_500))
    await r.continue().catch(() => undefined)
  })
  const twice = async (p: Page, save: string, gone: string) => {
    await p.getByTestId(save).click()
    await expect(p.getByTestId('redacted-under')).toContainText(TOLD)
    await p.getByTestId(save).click()
    await expect(p.getByTestId(gone)).toHaveCount(0)
  }
  const t = await newTicket(lead.web, 'Pay the desk')
  const item = want(await lead.web.call('POST', `/v1/tickets/${t}/items`, { text: 'Call Marblewren', idempotency_key: key('i') }), 201, 'item.add').item.id as string
  await openTicket(page, t)
  await page.getByTestId('item-menu').first().click()
  await page.getByTestId('item-edit-open').click()
  await page.getByTestId('edit-item-text').fill('Call the desk')
  await slow(/\/items\/[^/]+$/)
  await redact(lead.web, { object: 'item', id: item, field: 'text' })
  await twice(page, 'edit-item-send', 'edit-item')
  expect((want(await lead.web.call('GET', `/v1/tickets/${t}/items/${item}`), 200, 'item').item as { text: string }).text).toBe('Call the desk')

  const d = await raise(lead.web, { question: 'Does Marblewren keep the account?', addressee: 'any_human' })
  await page.goto(`/d/${d.key}`)
  await page.getByTestId('action-amend').click()
  await page.getByRole('dialog').getByLabel('Question').fill('Does the desk keep the account?')
  await slow(/\/v1\/decisions\/[^/]+$/)
  await redact(lead.web, { object: 'decision', id: d.key, field: 'question' })
  await twice(page, 'amend-send', 'amend-send')
  expect(want(await lead.web.call('GET', `/v1/decisions/${d.key}`), 200, 'decision').decision.question).toBe('Does the desk keep the account?')

  const doc = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Refunds', text: '# Refunds\n\nMarblewren pays.\n\n### Limits\n\nTen a day.\n' }), 201, 'doc').doc as string
  await page.goto(`/w/PA/docs/${doc}`)
  await page.getByTestId('doc-section-edit').nth(1).click()
  await page.locator('textarea').first().fill('Twenty a day.')
  await slow(/\/docs\/[^/]+(\?.*)?$/)
  await redact(lead.web, { object: 'document_version', id: await writeDb(baton, "SELECT id FROM document_version WHERE text LIKE '%Marblewren%'"), field: 'text' })
  await twice(page, 'doc-edit-save', 'doc-edit-save')

  const { ticket } = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: 'Pay Marblewren by post' }), 201, 'ticket')
  await openTicket(page, ticket.key)
  await page.getByTestId('edit-ticket').click()
  const form = page.getByTestId('edit-form')
  await form.locator('[name=title]').fill('Pay the desk by post')
  await slow(/\/v1\/tickets\/[^/]+(\?.*)?$/)
  await redact(lead.web, { object: 'ticket', id: ticket.key, field: 'title' })
  const save = form.getByRole('button', { name: 'Save' })
  await save.click()
  await expect(form.getByTestId('redacted-under')).toContainText(TOLD)
  await save.click()
  await expect(form).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${ticket.key}`), 200, 'ticket').ticket.title).toBe('Pay the desk by post')
})

test('a template’s editor lets go of a redacted hint nobody typed over, says so of one that was, and saves neither', async ({ leadPage: page, lead }) => {
  const at = '/v1/workspaces/PA/templates/till-note'
  const sections = [
    { heading: 'What was seen', hint: 'Marblewren saw it.' },
    { heading: 'What to do', hint: 'Ask Marblewren.' },
  ]
  want(await lead.web.call('POST', at, { target_kind: 'entry', target: 'note', fields: [], sections, activate: true, idempotency_key: key('tpl') }), 200, 'template.edit')
  const id = want(await lead.web.call('GET', at), 200, 'template.get').template.id as string
  await page.goto('/w/PA/templates/till-note/edit')
  const hint = (i: number) => page.getByTestId('template-edit-section').nth(i).getByLabel('Hint')
  await expect(hint(0)).toHaveValue('Marblewren saw it.')
  await page.getByTestId('template-edit-section').nth(0).getByLabel('Heading').fill('What the desk saw')
  await redact(lead.web, { object: 'template_version', id, field: 'sections[0].hint' })
  await expect(hint(0)).toHaveValue(/^redacted by lead/, { timeout: 18_000 })
  await expect(page.getByTestId('redacted-under')).toHaveCount(0)
  await hint(1).fill('Ask the desk.')
  await redact(lead.web, { object: 'template_version', id, field: 'sections[1].hint' })
  await expect(page.getByTestId('redacted-under')).toContainText(TOLD, { timeout: 18_000 })
  await page.getByTestId('template-save').click()
  await expect(page).toHaveURL(/\/templates\/till-note$/)
  const saved = want(await lead.web.call('GET', at), 200, 'template.get').template
  expect(saved.version).toBe(2)
  expect(saved.sections).toEqual([
    { heading: 'What the desk saw', hint: expect.stringMatching(/^redacted by lead/) },
    { heading: 'What to do', hint: 'Ask the desk.' },
  ])
})

test.describe('a leaning', () => {
  test.use({ demo: false })
  test('its line lets go of the redacted words while it is being changed, and what was typed over them is kept and said', async ({ lead, leadPage: page, baton, context }) => {
    const { ticket: t, ines } = await approvalWeighIn(lead.web)
    const lean = (line: string) => ines.call('POST', `/v1/tickets/${t}/approval/lean`, { lean: 'approve', line, idempotency_key: key('lean') })
    want(await lean('Marblewren checked the codes.'), 200, 'approval.lean')
    await context.clearCookies()
    await context.addCookies([ines.browserCookie(baton.url)])
    await page.goto(`/t/${t}`)
    const card = page.getByTestId('approval-weigh')
    const line = card.getByTestId('approval-lean-line')
    const hide = async () => {
      await redact(lead.web, { object: 'leaning', id: await writeDb(baton, "SELECT id FROM leaning WHERE subject = 'approval'"), field: 'line' })
    }
    await card.getByTestId('approval-lean-change').click()
    await expect(line).toHaveValue('Marblewren checked the codes.')
    await hide()
    await expect(line).toHaveValue(/^redacted by lead/, { timeout: 18_000 })
    await expect(card.getByTestId('redacted-under')).toHaveCount(0)
    await line.fill('The desk checked the codes.')
    await card.getByTestId('approval-lean-send').click()
    await expect.poll(async () => (await leaningsOn(lead.web, t))[0]?.line).toBe('The desk checked the codes.')
    await card.getByTestId('approval-lean-change').click()
    await line.fill('The desk checked the codes twice.')
    await hide()
    await expect(card.getByTestId('redacted-under')).toContainText(TOLD, { timeout: 18_000 })
    await expect(line).toHaveValue('The desk checked the codes twice.')
  })
})
