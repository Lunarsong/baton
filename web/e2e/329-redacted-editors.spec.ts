// An editor that is open while its words are redacted (BAT-78): what the
// person typed stays, they are told before any of it is saved, and nothing
// they did not write is saved again.
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { append, editSummary, key, newTicket, openTicket, writeDb } from './support/ticket'

type Target = { object: string; id: string; field: string }

async function redact(web: WebClient, targets: Target[]): Promise<void> {
  const plan = want(await web.call('POST', '/v1/workspaces/PA/redactions/plan', { targets }), 200, 'plan')
  want(await web.call('POST', '/v1/workspaces/PA/redactions', { targets, reason: 'a token', as_of_seq: plan.as_of_seq, idempotency_key: key('r') }), 201, 'apply')
}

const TOLD = /redacted while you wrote.*may still hold them/

test('a document’s section and its whole text, open as its words are redacted: told before a save, and no other section’s old words are saved @webkit', async ({ leadPage: page, lead, baton }) => {
  const doc = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Refunds: the design', text: '# Refunds\n\nMarblewren is the account.\n\n### Limits\n\nTen a day.\n' }), 201, 'doc').doc as string
  const now = async () => {
    const head = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc}`), 200, 'doc')
    const texts = await Promise.all(head.outline.map((o: { id: string }) => lead.web.call('GET', `/v1/workspaces/PA/docs/${doc}?section=${o.id}`).then((r) => want(r, 200, 'section').text as string)))
    return { version: head.version as number, text: texts.join('') }
  }
  await page.goto(`/w/PA/docs/${doc}`)
  await page.getByTestId('doc-section-edit').nth(1).click()
  await page.locator('textarea').first().fill('Twenty a day.')
  const whole = await page.context().newPage()
  await whole.goto(`/w/PA/docs/${doc}/edit`)
  const box = whole.locator('#whole-text')
  await box.press('ControlOrMeta+End')
  await whole.keyboard.type('And ten a night.')
  const typed = await box.inputValue()
  await redact(lead.web, [{ object: 'document_version', id: await writeDb(baton, "SELECT id FROM document_version WHERE text LIKE '%Marblewren%'"), field: 'text' }])

  // Saved at once, before the page has heard of it.
  await whole.getByTestId('doc-whole-save').click()
  await expect(whole.getByTestId('redacted-under')).toContainText(TOLD)
  await expect(box).toHaveValue(typed)
  expect((await now()).version, 'nothing was saved').toBe(1)

  await page.getByTestId('doc-edit-save').click()
  await expect(page.getByTestId('redacted-under')).toContainText(TOLD)
  await expect(page.locator('textarea').first()).toHaveValue('Twenty a day.')
  await page.getByTestId('doc-edit-save').click()
  await expect(page.getByTestId('doc-edit-save')).toHaveCount(0)
  const saved = await now()
  expect(saved.version).toBe(2)
  expect(saved.text).toMatch(/^# Refunds\n\nredacted by lead[^\n]*\n\n### Limits\n\nTwenty a day\.\n$/)

  // A new section, whose text began from no old words: its save waits too, and says why.
  await page.getByTestId('doc-add-section').last().click()
  await page.getByTestId('doc-edit-heading').fill('Nights')
  await redact(lead.web, [{ object: 'document_version', id: await writeDb(baton, "SELECT id FROM document_version WHERE number = 2"), field: 'text' }])
  await page.getByTestId('doc-edit-save').click()
  await expect(page.getByTestId('redacted-under')).toContainText(TOLD)
  expect((await now()).version).toBe(2)
  await page.getByTestId('doc-edit-save').click()
  await expect(page.getByTestId('doc-edit-save')).toHaveCount(0)
  expect((await now()).text).toMatch(/redacted by lead[^\n]*\n\n### Limits\n\n### Nights\n$/)
})

test('a summary and a decision being amended, open as their words are redacted: what is untouched is let go of and never sent back', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  await editSummary(lead.web, t, { goal: 'Marblewren pays once.', next_step: 'Ask Marblewren.' })
  const d = await raise(lead.web, { question: 'Does Marblewren keep the account?', addressee: 'any_human' })
  await openTicket(page, t)
  await page.getByTestId('edit-summary').click()
  const goal = page.getByTestId('summary-editor').locator('textarea').first()
  await goal.press('ControlOrMeta+End')
  await page.keyboard.type(' And never twice.')
  const amend = await page.context().newPage()
  await amend.goto(`/d/${d.key}`)
  await amend.getByTestId('action-amend').click()
  const dialog = amend.getByRole('dialog')
  await expect(dialog.getByLabel('Question')).toHaveValue(/Marblewren/)
  await dialog.getByLabel('Urgency').selectOption('high')
  await redact(lead.web, [
    { object: 'summary', id: t, field: 'goal' },
    { object: 'summary', id: t, field: 'next_step' },
    { object: 'decision', id: d.key, field: 'question' },
  ])
  await expect(page.getByTestId('redacted-under')).toContainText(TOLD)
  await expect(goal).toHaveValue('Marblewren pays once. And never twice.')
  await expect(goal).toBeFocused()
  await expect(page.getByTestId('summary-editor')).not.toContainText('Ask Marblewren')

  await expect(dialog.getByLabel('Question')).toHaveValue(/^redacted by/, { timeout: 18_000 })
  await amend.getByTestId('amend-send').click()
  await expect(dialog).toHaveCount(0)
  const after = want(await lead.web.call('GET', `/v1/decisions/${d.key}`), 200, 'decision').decision
  expect([after.question.slice(0, 11), after.urgency]).toEqual(['redacted by', 'high'])
})

test('a redaction elsewhere disturbs nobody who is typing, and an entry unfolded over the Board lets go of its words', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  const e = await append(lead.web, t, { type: 'note', body: `${'The export leaves out refunds made twice. '.repeat(20)}Marblewren.` })
  const d = await raise(lead.web, { question: 'Which account pays?', addressee: 'any_human' })
  await page.goto(`/w/PA/board?peek=${t}`)
  await page.getByTestId('peek-entry-more').first().click()
  await expect(page.getByTestId('peek-latest')).toContainText('Marblewren')
  const at = (p: Page) => p.evaluate(() => {
    const a = document.activeElement as HTMLTextAreaElement
    return { id: a.id, value: a.value, caret: a.selectionStart, top: Math.round(a.getBoundingClientRect().top), scroll: a.scrollTop, open: document.querySelectorAll('dialog[open], details[open]').length }
  })
  const typing = async (path: string, field: (p: Page) => Promise<void>) => {
    const p = await page.context().newPage()
    await p.goto(path)
    await field(p)
    await p.keyboard.type('Half a thought')
    await p.keyboard.press('ArrowLeft')
    await p.waitForTimeout(700)
    return p
  }
  const open = [
    await typing('/w/PA/new', (p) => p.locator('main input[type=text], main textarea').first().click()),
    await typing('/w/PA/decide/new', (p) => p.locator('main textarea').first().click()),
    await typing('/w/PA/admin/config', async (p) => {
      await p.getByTestId('cfg-json').click()
      await p.locator('main textarea').first().click()
    }),
    await typing(`/d/${d.key}`, async (p) => {
      await p.getByTestId('action-withdraw').click()
      await p.getByTestId('withdraw-reason').click()
    }),
  ]
  const was = await Promise.all(open.map(at))
  for (const w of was) expect(w.value).toContain('Half a though')
  const last = (want(await lead.web.call('GET', '/v1/needs?fields=counts'), 200, 'counts') as { last_redaction?: string }).last_redaction ?? ''
  const heard = Promise.all(open.map((p) => p.waitForResponse(async (r) => r.url().includes('fields=counts') && (((await r.json()) as { last_redaction?: string }).last_redaction ?? '') > last, { timeout: 20_000 })))
  await redact(lead.web, [{ object: 'entry', id: e, field: 'body' }])
  await expect(page.getByTestId('peek-latest')).not.toContainText('Marblewren', { timeout: 18_000 })
  await heard
  await page.waitForTimeout(1_000)
  expect(await Promise.all(open.map(at))).toEqual(was)
})

test('a ticket being edited as its title is redacted: told as the page hears of it, and the save is the person’s', async ({ leadPage: page, lead }) => {
  const { ticket } = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { title: 'Pay Marblewren by post' }), 201, 'ticket')
  await page.goto(`/t/${ticket.key}`)
  await page.getByTestId('edit-ticket').click()
  const form = page.getByTestId('edit-form')
  await form.locator('[name=title]').fill('Pay the desk by post')
  await redact(lead.web, [{ object: 'ticket', id: ticket.key, field: 'title' }])
  await expect(form.getByTestId('redacted-under')).toContainText(TOLD, { timeout: 18_000 })
  await expect(form.locator('[name=title]')).toHaveValue('Pay the desk by post')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${ticket.key}`), 200, 'ticket').ticket.title).toBe('Pay the desk by post')
})

const REFUSED = { status: 500, contentType: 'application/problem+json', body: '{"type":"urn:baton:problem:internal","title":"Internal","status":500,"code":"internal","detail":"No.","fix":"","retryable":true}' }

test('a document’s read again after a redaction is refused: what is typed in a section and in the whole text stays, and is saved', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const doc = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Refunds: the limits', text: '# Refunds\n\nOnce.\n\n### Limits\n\nTen a day.\n' }), 201, 'doc').doc as string
  const e = await append(lead.web, await newTicket(lead.web, 'The October export leaves out refunds'), { type: 'note', body: 'Marblewren.' })
  await page.goto(`/w/PA/docs/${doc}`)
  await page.getByTestId('doc-section-edit').nth(1).click()
  const section = page.locator('textarea').first()
  await section.fill('Twenty a day.')
  const whole = await page.context().newPage()
  await whole.goto(`/w/PA/docs/${doc}/edit`)
  const box = whole.locator('#whole-text')
  await box.press('ControlOrMeta+End')
  await whole.keyboard.type('And ten a night.')
  const of = `**/v1/workspaces/PA/docs/${doc}*`
  for (const p of [page, whole]) await p.route(of, (r) => (r.request().method() === 'GET' ? r.fulfill(REFUSED) : r.continue()))
  const refused = Promise.all([page, whole].map((p) => p.waitForResponse((r) => r.status() === 500, { timeout: 25_000 })))
  await redact(lead.web, [{ object: 'entry', id: e, field: 'body' }])
  await refused
  await page.waitForTimeout(500)
  await expect(section).toHaveValue('Twenty a day.')
  await expect(box).toHaveValue(/And ten a night\./)
  for (const p of [page, whole]) await p.unroute(of)
  await page.getByTestId('doc-edit-save').click()
  await expect(page.getByTestId('doc-edit-save')).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc}`), 200, 'doc').version).toBe(2)
})

test('a section of a redacted document keeps its heading’s level as it is saved, and untouched makes no version', async ({ leadPage: page, lead, baton }) => {
  const doc = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Refunds: the rules', text: '# Refunds\n\nTealwren is the account.\n\n### Limits\n\nTen a day.\n' }), 201, 'doc').doc as string
  await redact(lead.web, [{ object: 'document_version', id: await writeDb(baton, "SELECT id FROM document_version WHERE text LIKE '%Tealwren%'"), field: 'text' }])
  const head = async () => want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc}`), 200, 'doc') as { version: number; outline: { heading: string; level: number }[] }
  const edit = page.getByTestId('doc-section-edit').nth(1)
  const save = page.getByTestId('doc-edit-save')
  await page.goto(`/w/PA/docs/${doc}`)
  await edit.click()
  await save.click()
  await expect(save).toHaveCount(0)
  expect((await head()).version, 'untouched').toBe(1)
  await edit.click()
  await page.locator('textarea').first().fill('Twenty a day.')
  await save.click()
  await expect(save).toHaveCount(0)
  const now = await head()
  expect([now.version, ...now.outline.map((o) => `${o.level} ${o.heading}`)]).toEqual([2, '1 Refunds', '3 Limits'])
})

test('a ticket’s entries, refused as they are read again after a redaction, are read again though older ones were asked for meanwhile', async ({ leadPage: page, lead }) => {
  test.setTimeout(60_000)
  const t = await newTicket(lead.web, 'The October export leaves out refunds')
  let last = ''
  for (let i = 0; i < 60; i++) last = await append(lead.web, t, { type: 'note', body: i === 59 ? 'Marblewren pays.' : `Refund ${i}.` })
  await openTicket(page, t)
  const words = page.getByText('Marblewren pays.')
  await expect(words.first()).toBeVisible()
  let refuse = true
  await page.route(`**/v1/tickets/${t}/entries?*`, (r) => (refuse && !r.request().url().includes('cursor=') && r.request().method() === 'GET' ? r.fulfill(REFUSED) : r.continue()))
  const no = page.waitForResponse((r) => r.status() === 500 && r.url().includes('/entries?'))
  await redact(lead.web, [{ object: 'entry', id: last, field: 'body' }])
  await no
  const older = page.waitForResponse((r) => r.url().includes('cursor=') && r.status() === 200)
  await page.getByTestId('load-older').click()
  await older
  refuse = false
  await expect(words).toHaveCount(0, { timeout: 8_000 })
})
