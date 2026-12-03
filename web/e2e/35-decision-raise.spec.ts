// Playwright test 35 (slice 2b plan, sections 6 and 7; design 8; appendix
// A6): raising a decision from a ticket. The form says who can answer each
// kind, refuses a deadline before the kind's earliest before anything is
// sent, and raises a decision that blocks the ticket. A default that cannot
// apply to a humans-only request is stored as escalate, and the raiser is
// told. A ticket that carries a human's decision asks the next request to
// supersede it or leave it in force; one carrying more than Leaves in force
// lists is told so, and the request leaves them all in force (BAT-39).
import { agentOn, want } from './support/api'
import { answer, decision, raise, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import { newTicket, openTicket, scrollsSideways } from './support/ticket'

/** A datetime-local value, minutes from now. */
function inMinutes(m: number): string {
  const d = new Date(Date.now() + m * 60_000)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`
}

test('a decision raised from a ticket blocks it; an early deadline is refused in the form @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer', ['read', 'write', 'decide'])
  const t = await newTicket(lead.web, 'Raise: icon rendering at every zoom', { goal: 'Icons stay sharp at every zoom level.' })

  await openTicket(page, t)
  await page.getByTestId('ask-decision').click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/decide/new\\?blocks=${t}$`))
  const form = page.getByTestId('raise-form')
  // The ticket it came from is chosen under Blocks, a token with its title (R105's pickers).
  await expect(form.getByTestId('raise-blocks').getByTestId('picked')).toHaveAttribute('data-key', t)
  await expect(form.getByTestId('raise-blocks').getByTestId('picked')).toContainText('Raise: icon rendering at every zoom')
  await form.getByTestId('raise-question').fill('Snap icons to whole pixels, or render vectors at each zoom?')
  await form.getByTestId('raise-label-0').fill('Snap to whole pixels')
  await form.getByTestId('raise-trade-0').fill('Small; slight misalignment')
  await form.getByTestId('raise-label-1').fill('Render vectors per zoom')
  await form.getByTestId('raise-trade-1').fill('Sharp; more memory')
  await form.getByTestId('raise-rec').selectOption('B')
  await form.getByTestId('raise-kind').selectOption('technical')
  await pickIn(form.getByTestId('raise-addressee'), 'role:reviewer')
  // One clause after its lead-in (round 3, R3-48).
  await expect(form.getByTestId('raise-who')).toHaveText('Who can answer: any human member, or an agent it is addressed to or that holds the role addressed.')

  // A default and a deadline start off (audit F10): choosing one shows its fields.
  await expect(form.getByTestId('raise-with-default')).not.toBeChecked()
  await expect(form.getByTestId('raise-deadline')).toHaveCount(0)
  await form.getByTestId('raise-with-default').check()
  // technical needs at least 4 hours: an hour is refused here, before anything is sent.
  await form.getByTestId('raise-deadline').fill(inMinutes(60))
  let raised = 0
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().endsWith('/v1/workspaces/PA/decisions')) raised++
  })
  await form.getByTestId('raise-submit').click()
  await expect(form.getByText(/technical allows a deadline no earlier than/)).toBeVisible()
  expect(raised).toBe(0)

  await form.getByTestId('raise-deadline').fill(inMinutes(5 * 60))
  await form.getByTestId('raise-on-deadline').selectOption('apply_default')
  await form.getByTestId('raise-submit').click()
  await expect(page.getByTestId('decision-page')).toBeVisible()
  const key = await page.getByTestId('decision-page').getAttribute('data-key')
  const d = await decision(lead.web, key!)
  expect(d).toMatchObject({ kind: 'technical', addressee: 'role:reviewer', state: 'open', blocks: [t], recommendation: { option: 'B' }, default: { option: 'B', on_deadline: 'apply_default' } })
  expect(d.options.map((o: { label: string; trade_off: string }) => [o.label, o.trade_off])).toEqual([
    ['Snap to whole pixels', 'Small; slight misalignment'],
    ['Render vectors per zoom', 'Sharp; more memory'],
  ])
  // The ticket's decisions block shows it, open.
  await openTicket(page, t)
  await expect(page.getByTestId('block-decision').filter({ hasText: key! })).toHaveAttribute('data-state', 'open')
  expect(await scrollsSideways(page)).toBe(false)
})

test('a default that cannot apply is stored as escalate; a ticket with a human decision asks for supersedes or unrelated @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const t = await newTicket(lead.web, 'Raise: the receipt order', { goal: 'Receipts list the discount first.' })

  // A scope request to role owner is humans only: apply_default becomes escalate, and the toast says so.
  await page.goto(`/w/PA/decide/new?blocks=${t}`)
  const form = page.getByTestId('raise-form')
  await form.getByTestId('raise-question').fill('List the discount above the gift card on receipts?')
  await form.getByTestId('raise-label-0').fill('Discount above')
  await form.getByTestId('raise-label-1').fill('Gift card above')
  await form.getByTestId('raise-kind').selectOption('scope')
  await pickIn(form.getByTestId('raise-addressee'), 'role:owner')
  await form.getByTestId('raise-with-default').check()
  await form.getByTestId('raise-on-deadline').selectOption('apply_default')
  await expect(form.getByText('Only humans may answer it, so the default cannot apply: it is stored as escalate.')).toBeVisible()
  await form.getByTestId('raise-submit').click()
  await expect(page.getByRole('status').filter({ hasText: /escalate/ }).first()).toBeVisible()
  const first = await page.getByTestId('decision-page').getAttribute('data-key')
  const d = await decision(lead.web, first!)
  expect(d.default.on_deadline).toBe('escalate')
  expect(d.on_deadline_sent).toBe('apply_default')

  // lead answers it on the web: a human-backed decision on the ticket.
  want(await answer(lead.web, first!, { kind: 'option', option: 'A' }), 201, 'decision.answer')

  // The next request on the ticket must supersede it or leave it in force.
  await page.goto(`/w/PA/decide/new?blocks=${t}`)
  await form.getByTestId('raise-question').fill('Show the gift card balance on receipts?')
  await form.getByTestId('raise-label-0').fill('Show it')
  await form.getByTestId('raise-label-1').fill('Leave it out')
  // The addressee has no default (ruling R94).
  await pickIn(form.getByTestId('raise-addressee'), 'role:owner')
  await form.getByTestId('raise-submit').click()
  await expect(page.locator('[data-code="supersedes_or_unrelated_required"]')).toBeVisible()
  await form.getByTestId('raise-unrelated').fill(first!)
  await form.getByTestId('raise-submit').click()
  await expect(page.getByTestId('decision-page')).toBeVisible()
  const second = await page.getByTestId('decision-page').getAttribute('data-key')
  const d2 = await decision(lead.web, second!)
  expect(d2.unrelated_to).toEqual([first])
  expect(d2.blocks).toEqual([t])
  // The first decision stays in force.
  expect((await decision(lead.web, first!)).in_force).toBe(true)
})

test('a ticket carrying 21 answered decisions: the form says Leaves in force cannot list them, and Ask leaves every one in force (BAT-39)', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  await undoWindow(page, 0)
  const t = await newTicket(lead.web, 'Raise: the receipt footer', { goal: 'Receipts end with the store hours.' })
  // 21 answered decisions on the ticket, each leaving those before it in force.
  const keys: string[] = []
  for (let i = 1; i <= 21; i++) {
    const r = await raise(lead.web, { question: `Receipt footer, question ${i}: show the store hours?`, blocks: [t], ...(keys.length ? { unrelated_to: [...keys] } : {}) })
    want(await answer(lead.web, r.key, { kind: 'option', option: 'A' }), 201, 'decision.answer')
    keys.push(r.key)
  }

  await page.goto(`/w/PA/decide/new?blocks=${t}`)
  const form = page.getByTestId('raise-form')
  await form.getByTestId('raise-question').fill('Print the receipt footer in bold?')
  await form.getByTestId('raise-label-0').fill('Bold')
  await form.getByTestId('raise-label-1').fill('Regular')
  await pickIn(form.getByTestId('raise-addressee'), 'role:owner')
  await expect(form.getByTestId('raise-unrelated-all')).toHaveCount(0)
  await form.getByTestId('raise-submit').click()
  await expect(page.locator('[data-code="supersedes_or_unrelated_required"]')).toBeVisible()
  await expect(form.getByTestId('raise-unrelated-all')).toHaveText(
    'The tickets it blocks carry 21 answered decisions, more than Leaves in force lists (20). Asking leaves every one of them in force, and the decision names each.',
  )
  await form.getByTestId('raise-submit').click()
  await expect(page.getByTestId('decision-page')).toBeVisible()
  const d = await decision(lead.web, (await page.getByTestId('decision-page').getAttribute('data-key'))!)
  expect([...d.unrelated_to].sort()).toEqual([...keys].sort())
  expect(d.blocks).toEqual([t])
  expect((await decision(lead.web, keys[0])).in_force).toBe(true)
})
