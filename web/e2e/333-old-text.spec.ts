// Playwright spec 333-old-text (BAT-32, BAT-D139 A): after a redaction the
// page says where the old text may still be. First a real one: the dialog
// says that Baton clears its database file by itself, and Server admin says
// when none is left. Then each other state, patched into the server's own
// answers, since a test's server is small, has room and is never PostgreSQL:
// the dialog before and after, to a person who runs the server and to one
// who doesn't, Lint's line and Server admin's line or notice, at 1280 and 390 pixels, in
// light and in dark. With SHOTS_OLD_TEXT set to a folder, each is pictured.
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import type { components } from '../src/api/schema'
import { agentOn, want, type WebClient } from './support/api'
import { proposal, propose } from './support/approve'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { settled } from './support/settled'
import { append, newTicket, scrollsSideways, setLook } from './support/ticket'

type Schemas = components['schemas']
type State = Schemas['RedactionOldText']['state']

const shots = process.env.SHOTS_OLD_TEXT
const phase = process.env.SHOTS_PHASE ?? 'after'
const SECRET = ['partner', 'staging', '7'].join('-')
const SCAN = 'Longer texts that hold the words, such as a request’s reason: Scan on Lint lists where they are, once no allowed text lets them through.'
const COPIES = 'Backups and other copies made before this: change a password or key that leaked, and have old backups deleted.'

/** A note that a scan finds, for the dialog. */
async function hit(web: WebClient) {
  await append(web, await newTicket(web, 'Redact a note', { goal: 'Gone.' }), { type: 'note', body: `The receipts match on ${SECRET}.` })
  want(await web.call('POST', '/v1/workspaces/PA/lint/rules', { rule: 'partner', kind: 'literal', pattern: SECRET, reason: 'The partner’s staging name', idempotency_key: `e2e:rule:${Date.now()}` }), 201, 'lint_rule.add')
}

const dialog = (page: Page) => page.getByTestId('redact-dialog')
/** Opens Redact… from the scan's first hit, in an object of that kind if given, on the page of the lint rules. */
async function openDialog(page: Page, object?: string) {
  await page.getByTestId('lint-scan-run').click()
  await page.locator(`[data-testid="lint-scan-hit"]${object ? `[data-object="${object}"]` : ''}`).getByTestId('lint-scan-redact').first().click()
  await expect(dialog(page).getByTestId('redact-places')).toBeVisible()
}
async function redact(page: Page) {
  await dialog(page).getByTestId('redact-reason').fill('partner name')
  await dialog(page).getByTestId('redact-confirm').fill('redact')
  await dialog(page).getByTestId('redact-apply').click()
  await expect(dialog(page).getByTestId('redact-done')).toBeVisible()
}

/** The part in both widths: pictured, inside the window, and without a fault that axe finds. */
async function look(page: Page, name: string, within: string, show = within) {
  for (const [width, height] of [
    [1280, 900],
    [390, 844],
  ] as const) {
    await page.setViewportSize({ width, height })
    await page.locator(show).last().scrollIntoViewIfNeeded({ timeout: 2_000 }).catch(() => {})
    await settled(page)
    if (shots) await page.screenshot({ path: join(shots, `${name}-${width}-${phase}.png`), animations: 'disabled' })
    expect.soft(await scrollsSideways(page), `${name} at ${width} px scrolls sideways`).toBe(false)
    expect.soft((await new AxeBuilder({ page }).include(within).analyze()).violations, `${name} at ${width} px`).toEqual([])
  }
  await page.setViewportSize({ width: 1280, height: 900 })
}

test('a redaction is cleared from the database file by itself, and Server admin says when none is left @desktop', async ({ leadPage: page, lead }) => {
  const { database } = want(await lead.web.call('GET', '/v1/admin/storage'), 200, 'admin.storage')
  test.skip(database.old_text === 'server', 'PostgreSQL’s files are its own server’s to clear')
  await hit(lead.web)
  await page.goto('/w/PA/admin/lint')
  await openDialog(page)
  await expect(dialog(page)).toContainText('The whole text is redacted, not only the part that partner matched.')
  await expect(dialog(page).getByTestId('redact-old-text')).toHaveText('Baton clears what you redact from its database file too, usually within a minute; whoever saves at that moment waits a little.')
  await redact(page)
  const rule = 'The lint rule partner: its pattern holds some words of the text you redacted. If they have to go too, edit the rule: a removed rule keeps its pattern. The rule’s history keeps only a code made from the old pattern, which shows no word but can confirm a guess.'
  await look(page, 'dialog-real-rule', '[data-testid="redact-dialog"]')
  await expect(dialog(page).getByTestId('redact-still').getByRole('listitem')).toHaveText([rule, 'Baton’s database file: Baton clears it on its own, usually within a minute. Server admin says when none is left.', COPIES.replace('before this:', 'before this, or before you edit the rule:')])
  await dialog(page).getByRole('link', { name: 'partner' }).click()
  await expect(dialog(page)).toHaveCount(0)
  await expect(page.locator('[data-testid="lint-rule"][data-rule="partner"]')).toBeInViewport()
  await page.goto('/admin#workspaces')
  await expect(page).toHaveURL(/\/admin#workspaces$/)
  // Whichever it says first, the page reads again until none waits.
  await expect(page.getByTestId('database-line')).toHaveText(/^Database [\d.]+ [KM]B · no old text of redactions left in its file$/, { timeout: 60_000 })
  expect(want(await lead.web.call('GET', '/v1/admin/storage'), 200, 'admin.storage').database).toMatchObject({ old_text: 'soon', not_cleared: 0 })
})

// Once the redaction is cleared, its rule is edited, as the dialog asks: Lint
// then says that the old pattern is still in the file, without a reload, and
// Server admin, in the end, that no redacted text is left. Lint's line is held
// back until it was read, since the clear takes only seconds.
test('a lint rule edited after a redaction leaves the file by itself, and Lint and Server admin say so @desktop', async ({ leadPage: page, lead }) => {
  const figures = async () => want(await lead.web.call('GET', '/v1/admin/storage'), 200, 'admin.storage').database
  test.skip((await figures()).old_text === 'server', 'PostgreSQL’s files are its own server’s to clear')
  await hit(lead.web)
  await page.goto('/w/PA/admin/lint')
  await openDialog(page)
  await redact(page)
  await dialog(page).getByRole('link', { name: 'partner' }).click()
  await expect.poll(async () => (await figures()).not_cleared, { timeout: 60_000 }).toBe(0)
  await page.reload()
  const row = page.locator('[data-testid="lint-rule"][data-rule="partner"]')
  await expect(row).toBeVisible()
  const line = page.getByTestId('lint-old-text')
  await expect(line).toHaveCount(0)
  await look(page, 'lint-rule-edit-1', '[data-testid="lint-page"]', '[data-testid="lint-rule"]')

  // The first answer after the edit stays, whatever the clear has done since.
  let first: unknown
  await page.route('**/v1/workspaces/PA/storage', async (route) => {
    const r = await route.fetch()
    const json = await r.json()
    first ??= json
    await route.fulfill({ response: r, json: { ...json, old_text: { state: 'soon', not_cleared: 1, rule_edits: 1 } } })
  })
  await row.getByRole('button', { name: 'Edit rule partner' }).click()
  await page.getByTestId('lint-rule-pattern').fill('larkspur')
  await page.getByTestId('lint-rule-save').click()
  await expect(line).toHaveText('The old text of edited lint rules or allowed texts is still in Baton’s database file: Baton clears it on its own, usually within a minute. Server admin says when none is left.')
  expect(first, 'Lint read the figure again after the edit').toBeDefined()
  await expect(page.getByTestId('lint-rule-dialog')).toHaveCount(0)
  await look(page, 'lint-rule-edit-2', '[data-testid="lint-page"]', '[data-testid="lint-old-text"]')
  await page.goto('/admin#workspaces')
  await expect(page.getByTestId('database-line')).toHaveText(/no old text of redactions left in its file$/, { timeout: 60_000 })
  expect(await figures()).toMatchObject({ old_text: 'soon', not_cleared: 0 })
})

// BAT-328: somebody let an address pass its rule long ago. Redact… says before
// that the allowed text keeps it, and after it leads to that text on Lint,
// where Edit takes the words out and Remove says that it doesn't. The note is
// found by a rule whose own pattern holds none of the words.
const ADDRESS = ['rosa.quill', 'customer.example'].join('@')
for (const theme of ['light', 'dark'] as const) {
  test(`an allowed text that holds the redacted words is named before and after, and edited on Lint, in ${theme} @desktop`, async ({ leadPage: page, lead }) => {
    test.setTimeout(120_000)
    const allow = async (pattern: string, reason: string) =>
      want(await lead.web.call('POST', '/v1/workspaces/PA/lint/allow', { rule: 'email', kind: 'literal', pattern, reason, idempotency_key: `e2e:allow:${pattern.length}:${Date.now()}` }), 201, 'lint_allow.add').allow.id as string
    await allow('help@shop.example', 'Our own desk')
    const id = await allow(ADDRESS, 'The customer who tests receipts')
    await append(lead.web, await newTicket(lead.web, 'Send the receipts again', { goal: 'Sent.' }), { type: 'note', body: `Send the receipts to ${ADDRESS} again.` })
    want(await lead.web.call('POST', '/v1/workspaces/PA/lint/rules', { rule: 'customer', kind: 're2', pattern: 'rosa[.]q[a-z]+', reason: 'A customer’s name', idempotency_key: `e2e:rule:${Date.now()}` }), 201, 'lint_rule.add')
    await setLook(lead, theme, { page, path: '/w/PA/admin/lint' })
    await page.reload()
    await openDialog(page)
    await look(page, `allowed-${theme}-1`, '[data-testid="redact-dialog"]', '[data-testid="redact-confirm"]')
    await expect.soft(dialog(page).getByTestId('redact-lint')).toHaveText('An allowed text for the rule email holds some of these words too, and stays as it is: edit it on the Lint page.')
    await redact(page)
    await look(page, `allowed-${theme}-2`, '[data-testid="redact-dialog"]')
    const line = dialog(page).getByTestId('redact-allow')
    await expect.soft(dialog(page).getByTestId('redact-still').getByRole('listitem')).toHaveText([
      'An allowed text for the rule email: it holds some words of the text you redacted, and members of PA can still read it. If they have to go too, edit it: a removed one keeps its text.',
      SCAN,
      /^Baton’s database file|^PostgreSQL’s own files/,
      COPIES.replace('before this:', 'before this, or before you edit the allowed text:'),
    ])
    await expect(dialog(page)).not.toContainText('quill')
    await line.getByRole('link').click({ timeout: 5_000 })
    await expect(dialog(page)).toHaveCount(0)
    await expect(page).toHaveURL(new RegExp(`/w/PA/admin/lint#allow-${id}$`))
    const row = page.locator(`[data-testid="lint-allow-row"][data-allow="${id}"]`)
    await expect(row).toBeInViewport()
    // The one she was led to is marked among the others.
    await expect(page.locator('[data-testid="lint-page"] tr[aria-current="true"]')).toHaveCount(1)
    await expect(row).toHaveAttribute('aria-current', 'true')
    await look(page, `allowed-${theme}-3`, '[data-testid="lint-page"]', `[data-allow="${id}"]`)
    // Remove says what it leaves, and Edit takes it out.
    await row.getByRole('button', { name: `Remove the allowed text ${ADDRESS}` }).click()
    await expect(page.getByTestId('lint-remove-dialog')).toContainText('Baton keeps a removed text in its records. If its words have to go, edit it first, then remove it.')
    await look(page, `allowed-${theme}-4`, '[data-testid="lint-remove-dialog"]')
    await page.getByTestId('lint-remove-dialog').getByRole('button', { name: 'Cancel' }).click()
    await row.getByRole('button', { name: `Edit the allowed text ${ADDRESS}` }).click()
    await expect(page.getByTestId('lint-allow-dialog')).toContainText('It passes the rule email. Once saved, a text it no longer covers meets that rule again.')
    await look(page, `allowed-${theme}-5`, '[data-testid="lint-allow-dialog"]')
    await page.getByTestId('lint-allow-pattern').fill('desk@customer.example')
    await page.getByTestId('lint-allow-reason').fill('The customer’s desk')
    await page.getByTestId('lint-allow-save').click()
    await expect(row.locator('code').first()).toHaveText('desk@customer.example')
    await expect(page.getByTestId('lint-page')).not.toContainText('quill')
    const now = want(await lead.web.call('GET', `/v1/workspaces/PA/lint/allow/${id}`), 200, 'lint_allow.get')
    expect(now.allow).toMatchObject({ id, rule: 'email', kind: 'literal', pattern: 'desk@customer.example', reason: 'The customer’s desk', version: 2 })
  })
}

// BAT-329: what an agent asked Lint to allow stays in its request. Redact…
// offers each request and each removed allowed text by the rule it is for, and
// says what becomes of a request still open, as its own page then does.
for (const theme of ['light', 'dark'] as const) {
  test(`a request for an allowed text that holds the redacted words is offered with them, in ${theme} @desktop`, async ({ leadPage: page, lead }) => {
    test.setTimeout(120_000)
    await undoWindow(page, 0)
    const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
    const asked = { rule: 'email', kind: 'literal', pattern: ADDRESS, reason: 'The customer who tests receipts' }
    const first = await propose(coord.session, 'PA', 'lint_allow.add', asked)
    const made = want(await lead.web.call('POST', '/v1/workspaces/PA/lint/allow', { ...asked, proposal: first }), 201, 'lint_allow.add').allow
    await append(lead.web, await newTicket(lead.web, 'Send the receipts again', { goal: 'Sent.' }), { type: 'note', body: `Send the receipts to ${ADDRESS} again.` })
    // Written while the address was let through: a reason that quotes it, which the redaction does not look for.
    const open = await propose(coord.session, 'PA', 'lint_allow.add', { ...asked, pattern: ADDRESS.slice(5), reason: `Receipts go to ${ADDRESS} first` })
    want(await lead.web.call('POST', `/v1/workspaces/PA/lint/allow/${made.id}/remove`, { reason: 'Not needed', expected_version: made.version }), 200, 'lint_allow.remove')
    want(await lead.web.call('POST', '/v1/workspaces/PA/lint/rules', { rule: 'customer', kind: 're2', pattern: 'rosa[.]q[a-z]+', reason: 'A customer’s name', idempotency_key: `e2e:rule:${Date.now()}` }), 201, 'lint_rule.add')
    await setLook(lead, theme, { page, path: '/w/PA/admin/lint' })
    await page.reload()
    await openDialog(page, 'entry')
    const also = dialog(page).getByRole('checkbox', { name: /allowed text|request|proposal|allow entry/ })
    await look(page, `asked-${theme}-1`, '[data-testid="redact-dialog"]', '[data-testid="redact-dialog"] h3')
    for (const name of ['a removed allowed text for the rule email', `request ${first}: an allowed text for the rule email`, `request ${open}: an allowed text for the rule email, still open: once redacted it can only be denied`])
      await expect.soft(dialog(page).getByRole('checkbox', { name, exact: true })).toBeVisible()
    await expect.soft(dialog(page)).not.toContainText('quill')
    await expect(also).toHaveCount(3)
    for (const box of await also.all()) await box.check()
    await redact(page)
    const scan = dialog(page).getByTestId('redact-scan')
    await expect(scan).toHaveText(SCAN)
    await look(page, `asked-${theme}-done`, '[data-testid="redact-dialog"]', '[data-testid="redact-scan"]')
    await scan.getByRole('link', { name: 'Lint' }).click()
    await expect(dialog(page)).toHaveCount(0)
    await page.getByTestId('lint-scan-run').click()
    await expect(page.locator('[data-testid="lint-scan-hit"][data-object="proposal"]').filter({ hasText: 'reason' }).first()).toBeVisible()
    for (const key of [first, open]) expect((await proposal(lead.web, key)).body.pattern).toMatch(/^redacted by lead/)
    await page.goto(`/p/${open}`)
    await expect(page.getByTestId('proposal-cannot-approve')).toHaveText('Its text was redacted after it was proposed, so it can only be denied.')
    await expect(page.getByTestId('proposal-send-bar').getByRole('button', { name: 'Approve' })).toHaveCount(0)
    await look(page, `asked-${theme}-2`, 'main')
    expect((await proposal(lead.web, open)).state).toBe('pending')
  })
}

// Following one name closes the dialog, so Lint marks all that it named.
for (const theme of ['light', 'dark'] as const) {
  test(`Lint marks every rule and allowed text that the redaction named, whichever was followed, in ${theme} @desktop`, async ({ leadPage: page, lead }) => {
    test.setTimeout(120_000)
    const allow = async (pattern: string, reason: string) =>
      want(await lead.web.call('POST', '/v1/workspaces/PA/lint/allow', { rule: 'email', kind: 'literal', pattern, reason, idempotency_key: `e2e:allow:${pattern.length}:${Date.now()}` }), 201, 'lint_allow.add').allow.id as string
    const ids = [await allow(ADDRESS, 'The customer who tests receipts'), await allow(ADDRESS.slice(5), 'The customer’s short address')]
    await allow('help@shop.example', 'Our own desk')
    await append(lead.web, await newTicket(lead.web, 'Send the receipts again', { goal: 'Sent.' }), { type: 'note', body: `Send the receipts to ${ADDRESS} again.` })
    want(await lead.web.call('POST', '/v1/workspaces/PA/lint/rules', { rule: 'customer', kind: 'literal', pattern: 'rosa.quill', reason: 'A customer’s name', idempotency_key: `e2e:rule:${Date.now()}` }), 201, 'lint_rule.add')
    await setLook(lead, theme, { page, path: '/w/PA/admin/lint' })
    await page.reload()
    await expect(page.getByTestId('lint-marked')).toHaveCount(0)
    await openDialog(page)
    await redact(page)
    const followed = dialog(page).getByTestId('redact-allow').getByRole('link').last()
    const id = (await followed.getAttribute('href'))!.match(/#allow-(la_\w+)/)![1]
    await followed.click()
    await expect(dialog(page)).toHaveCount(0)
    expect(decodeURIComponent(page.url())).not.toContain('quill')
    await expect(page.locator(`[data-allow="${id}"]`)).toBeInViewport()
    await expect(page.getByTestId('lint-allow').getByTestId('lint-marked')).toBeInViewport({ ratio: 1 })
    for (const row of [`[data-allow="${ids[0]}"]`, `[data-allow="${ids[1]}"]`, '[data-rule="customer"]']) await expect(page.locator(row)).toHaveAttribute('aria-current', 'true')
    await expect(page.locator('[data-testid="lint-page"] tr[aria-current="true"]')).toHaveCount(3)
    await expect(page.getByTestId('lint-rules').getByTestId('lint-marked')).toHaveText('The marked row holds some of the words that a redaction took out, unless edited since. If they have to go here too, edit it: a removed one keeps its text.')
    await expect(page.getByTestId('lint-allow').getByTestId('lint-marked')).toHaveText('The 2 marked rows hold some of the words that a redaction took out, unless edited since. If they have to go here too, edit them: a removed one keeps its text.')
    await look(page, `marked-${theme}-1`, '[data-testid="lint-page"]', '[data-testid="lint-rules"] h2')
  })
}

// Lint's list cuts a long row to fit. An edit starts from the whole text, so a
// save of another reason keeps every word that the list leaves out.
test('a long rule or allowed text is edited whole, and Remove says that a rule keeps its pattern @desktop', async ({ leadPage: page, lead }) => {
  const pattern = `${'the desk answers every letter of this customer, '.repeat(7)}and no other`
  const at = { rules: '', allow: '' }
  for (const what of ['rules', 'allow'] as const) {
    const made = want(await lead.web.call('POST', `/v1/workspaces/PA/lint/${what}`, { rule: what === 'rules' ? 'letters' : 'email', kind: 'literal', pattern, reason: 'What the desk was told to let pass, or to refuse, in the spring of that year', idempotency_key: `e2e:${what}:${Date.now()}` }), 201, what)
    at[what] = (made.rule ?? made.allow).id
  }
  await page.goto('/w/PA/admin/lint')
  for (const [what, name, get] of [['rules', 'rule', 'lint_rule.get'], ['allow', 'allow', 'lint_allow.get']] as const) {
    await page.getByTestId(what === 'rules' ? 'lint-rules' : 'lint-allow').getByRole('button', { name: /^Edit/ }).click()
    await expect(page.getByTestId(`lint-${name}-pattern`)).toHaveValue(pattern)
    await page.getByTestId(`lint-${name}-reason`).fill('Another reason')
    await page.getByTestId(`lint-${name}-save`).click()
    await expect(page.getByTestId(`lint-${name}-dialog`)).toHaveCount(0)
    const now = want(await lead.web.call('GET', `/v1/workspaces/PA/lint/${what}/${at[what]}`), 200, get)
    expect(now.rule ?? now.allow).toMatchObject({ pattern, reason: 'Another reason', version: 2 })
  }
  // Somebody else saves while the list is open: Edit has their text, and the row does too.
  want(await lead.web.call('PATCH', `/v1/workspaces/PA/lint/allow/${at.allow}`, { pattern: 'their text', reason: 'Theirs', expected_version: 2, idempotency_key: `e2e:theirs:${Date.now()}` }), 200, 'lint_allow.update')
  const row = page.getByTestId('lint-allow-row')
  await expect(row).toContainText('the desk answers')
  await row.getByRole('button', { name: /^Edit/ }).click()
  await expect(page.getByTestId('lint-allow-pattern')).toHaveValue('their text')
  await expect(row).toContainText('their text')
  await page.getByTestId('lint-allow-dialog').getByRole('button', { name: 'Cancel' }).click()
  await page.getByTestId('dialog-discard-confirm').click()
  await page.getByRole('button', { name: 'Remove rule letters' }).click()
  await expect(page.getByTestId('lint-remove-dialog')).toContainText('Baton keeps a removed rule’s pattern in its records. If its words have to go, edit it first, then remove it.')
})

/** For each state, what the dialog says of it before and after, to a person who runs the server and to one who doesn't. */
const DIALOG: Record<State, { before: [RegExp, RegExp]; after: [RegExp, RegExp] }> = {
  soon: { before: [/usually within a minute/, /usually within a minute/], after: [/Server admin says when none is left\.$/, /usually within a minute\..* Until then, Lint says that it is still there\.$/] },
  by_hand: { before: [/until you stop the server and run the command/, /until a person who runs this server clears it\.$/], after: [/Stop the server and run the command that Server admin shows\.$/, /Ask a person who runs this server to clear it.* Until then, Lint says that it is still there\.$/] },
  no_space: { before: [/until you make room/, /until a person who runs this server makes room\.$/], after: [/Make the room that Server admin names/, /Ask a person who runs this server to make room.* Until then, Lint says that it is still there\.$/] },
  failing: { before: [/until a later try succeeds or you clear it yourself; once you redact, Server admin shows how\.$/, /until a later try succeeds or a person who runs this server clears it\.$/], after: [/clearing it has failed since \d\d:\d\d\. Baton goes on trying; Server admin shows how to clear it yourself\.$/, /clearing it has failed since \d\d:\d\d\. Baton goes on trying; a person who runs this server can clear it, and Server admin shows them how\..* Until then, Lint says that it is still there\.$/] },
  server: { before: [/README says how you can/, /A person who runs this server can shorten it\.$/], after: [/README says how you can/, /A person who runs this server can shorten it\.$/] },
}

for (const theme of ['light', 'dark'] as const) {
  test(`the dialog in every state, before and after, in ${theme} @desktop`, async ({ leadPage: page, lead }) => {
    test.setTimeout(180_000)
    await hit(lead.web)
    let state: State = 'soon'
    let runsServer = true
    const old = (n: number): Schemas['RedactionOldText'] => (state === 'server' ? { state } : { state, not_cleared: n, ...(state === 'failing' ? { failing_since: Date.now() } : {}) })
    await page.route('**/v1/auth/session', async (route) => {
      const r = await route.fetch()
      const json = await r.json()
      if (json.person) json.person.operator = runsServer
      await route.fulfill({ response: r, json })
    })
    await page.route('**/v1/workspaces/PA/redactions/plan', async (route) => {
      const r = await route.fetch()
      await route.fulfill({ response: r, json: { ...(await r.json()), old_text: old(0) } })
    })
    // Nothing is redacted, so that the scan finds the note again for the next state.
    await page.route('**/v1/workspaces/PA/redactions', async (route) => {
      const done: Schemas['RedactionApplyOut'] = {
        event_seq: 1,
        redaction: { id: 'rd_1', marker: 'redacted by lead, 30 Dec: partner name', counts: { rows: 1, events: 1, copies: 0, files: 0, pictures: 0, responses: 0 }, old_text: old(1) },
      }
      await route.fulfill({ status: 201, json: done })
    })
    await setLook(lead, theme, { page, path: '/w/PA/admin/lint' })
    for (runsServer of theme === 'light' ? [true, false] : [true]) {
      await page.reload()
      for (state of ['soon', 'by_hand', 'no_space', 'failing', 'server'] as const) {
        const name = `dialog-${state}-${runsServer ? 'runs-it' : 'does-not'}-${theme}`
        const i = runsServer ? 0 : 1
        await openDialog(page)
        await look(page, `${name}-1`, '[data-testid="redact-dialog"]', '[data-testid="redact-confirm"]')
        await expect.soft(dialog(page).getByTestId('redact-old-text')).toHaveText(DIALOG[state].before[i])
        await redact(page)
        await look(page, `${name}-2`, '[data-testid="redact-dialog"]')
        const still = dialog(page).getByTestId('redact-still').getByRole('listitem')
        await expect.soft(still).toHaveText([DIALOG[state].after[i], COPIES])
        await expect.soft(still.getByRole('link', { name: 'Server admin' })).toHaveCount(runsServer && state !== 'server' ? 1 : 0)
        await expect.soft(still.getByRole('link', { name: 'Lint' })).toHaveCount(!runsServer && state !== 'server' ? 1 : 0)
        await dialog(page).getByRole('button', { name: 'Close' }).last().click()
      }
    }
  })

  test(`Lint’s line in every state, in ${theme} @desktop`, async ({ leadPage: page, lead }) => {
    test.setTimeout(120_000)
    let old: Schemas['RedactionOldText'] = { state: 'soon', not_cleared: 0 }
    await page.route('**/v1/auth/session', async (route) => {
      const r = await route.fetch()
      const json = await r.json()
      if (json.person) json.person.operator = false
      await route.fulfill({ response: r, json })
    })
    await page.route('**/v1/workspaces/PA/storage', async (route) => {
      const r = await route.fetch()
      await route.fulfill({ response: r, json: { ...(await r.json()), old_text: old } })
    })
    await setLook(lead, theme, { page, path: '/w/PA/admin/lint' })
    const states: [string, Schemas['RedactionOldText'], RegExp | null][] = [
      ['none', { state: 'soon', not_cleared: 0 }, null],
      ['server', { state: 'server' }, null],
      ['soon', { state: 'soon', not_cleared: 1 }, /^The old text of 1 redaction is still in Baton’s database file: Baton clears it on its own, usually within a minute\.$/],
      ['rule', { state: 'soon', not_cleared: 1, rule_edits: 1 }, /^The old text of edited lint rules or allowed texts is still in Baton’s database file: Baton clears it on its own, usually within a minute\.$/],
      ['by-hand', { state: 'by_hand', not_cleared: 2 }, /too large to clear while people work\. Ask a person who runs this server/],
      ['no-space', { state: 'no_space', not_cleared: 2 }, /too little room to clear it\. Ask a person who runs this server/],
      ['failing', { state: 'failing', not_cleared: 2, failing_since: Date.now() }, /has failed since \d\d:\d\d\. Baton goes on trying; a person who runs this server can clear it/],
    ]
    for (const [name, o, words] of states) {
      old = o
      const read = page.waitForResponse('**/v1/workspaces/PA/storage')
      await page.reload()
      await read
      await expect(page.getByTestId('lint-rules')).toBeVisible()
      await expect(page.getByTestId('lint-old-text')).toHaveCount(words ? 1 : 0)
      if (!words) continue
      await expect(page.getByTestId('lint-old-text')).toHaveText(words)
      await look(page, `lint-${name}-${theme}`, '[data-testid="lint-old-text"]')
    }
  })

  test(`Server admin in every state, in ${theme} @desktop`, async ({ leadPage: page, lead }) => {
    test.setTimeout(120_000)
    let database: Schemas['DatabaseFigures'] = { old_text: 'soon' }
    await page.route('**/v1/admin/storage*', async (route) => {
      const r = await route.fetch()
      await route.fulfill({ response: r, json: { ...(await r.json()), database } })
    })
    await setLook(lead, theme, { page, path: '/admin' })
    const line = page.getByTestId('database-line')
    const owed = page.getByTestId('database-owed')
    const command = 'baton redaction clear --data /srv/baton/data-of-the-office-server'
    const states: [string, Schemas['DatabaseFigures'], RegExp, boolean][] = [
      ['none', { old_text: 'soon', size_bytes: 318e6, not_cleared: 0 }, /no old text of redactions left in its file$/, false],
      ['soon', { old_text: 'soon', size_bytes: 318e6, not_cleared: 2 }, /the old text of 2 redactions leaves its file on its own/, false],
      ['rule', { old_text: 'soon', size_bytes: 318e6, not_cleared: 1, rule_edits: 1 }, /the old text of edited lint rules or allowed texts leaves its file on its own/, false],
      ['by-hand-none', { old_text: 'by_hand', size_bytes: 700e6, not_cleared: 0 }, /too large to clear the next while people work$/, false],
      ['server', { old_text: 'server' }, /^PostgreSQL’s own files may keep redacted text/, false],
      ['by-hand-rule', { old_text: 'by_hand', size_bytes: 700e6, not_cleared: 1, rule_edits: 1, command }, /old text of edited lint rules or allowed texts is still in the database file.*if it didn’t, this can wait.*Stop the server/, true],
      ['by-hand', { old_text: 'by_hand', size_bytes: 700e6, not_cleared: 3, command }, /old text of 3 redactions is still in the database file.*Stop the server/, true],
      ['by-hand-no-room', { old_text: 'by_hand', size_bytes: 700e6, not_cleared: 3, command, need_bytes: 1.4e9, free_bytes: 0.9e9, folder: '/srv/baton/data-of-the-office-server' }, /First make room: .* 500 MB more than there is/, true],
      ['failing', { old_text: 'failing', size_bytes: 318e6, not_cleared: 2, failing_since: Date.now(), command }, /old text of 2 redactions is still.*Clearing it has failed since \d\d:\d\d\. Baton goes on trying.*To clear it now, stop the server/, true],
      ['no-space', { old_text: 'no_space', size_bytes: 318e6, not_cleared: 1, need_bytes: 636e6, free_bytes: 400e6, folder: '/srv/baton' }, /old text of 1 redaction is still.*636 MB free on the disk that holds \/srv\/baton, 236 MB more/, true],
    ]
    for (const [name, d, words, notice] of states) {
      database = d
      await page.reload()
      await expect(notice ? owed : line).toHaveText(words)
      await expect(notice ? line : owed).toHaveCount(0)
      await expect(page.getByTestId('clear-command')).toHaveCount(d.command ? 1 : 0)
      const [tabs, store] = [await page.getByRole('tablist').boundingBox(), await page.getByTestId('storage-line').boundingBox()]
      expect(store!.y, 'the store’s line is under the tabs, not behind them').toBeGreaterThanOrEqual(tabs!.y + tabs!.height)
      await look(page, `admin-${name}-${theme}`, notice ? '[data-testid="database-owed"]' : '[data-testid="database-line"]')
    }
  })
}
