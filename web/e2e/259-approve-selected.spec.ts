// Playwright test 259 (BAT-248): Approve selected on the Dashboard's Approve
// section. Seven tickets wait on lead's approval, more than the section
// shows before Show more. Select all, by keyboard, selects all seven, the
// folded rows too, and says so; one row unticked leaves six. The confirm
// lists the six from the rows already read. Approve approves each ticket
// on its own: one with an open blocker finding is refused alone, and the
// result line names it in plain words with a link; the rest are
// approved, and the unticked one still waits.
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { heldTicket } from './support/claims'
import { TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { moveTo, reviewFirst } from './support/needs'
import { shot } from './support/shots'

test.use({ demo: false })

const TITLES = [
  'Round invoice totals per line',
  'Gift card balance shows the wrong currency',
  'Search orders by the customer’s email',
  'Receipts list the shop’s tax number',
  'Rate limit for balance checks',
  'Refunds over $500 name a second approver',
  'Retry a failed upload three times',
]

const section = (page: Page) => page.locator('[data-testid="needs-section"][data-section="approve"]')

test('Approve selected: Select all takes the folded rows, the confirm lists them, and a refused ticket is named with its reason', async ({ lead, leadPage: page }, ti) => {
  test.setTimeout(240_000)
  const name = `259-${ti.project.name === 'phone' ? '390' : '1280'}`
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  // impl-1 holds each ticket; lead reviews it; impl-1 sends it for lead's approval.
  const keys: string[] = []
  for (const title of TITLES) {
    const t = await heldTicket(lead.web, impl, title)
    await reviewFirst(lead.web, t, 'in-review')
    await moveTo(lead.web, t, 'in-review', TO_APPROVAL[2][1])
    await reviewFirst(lead.web, t, 'awaiting-approval')
    const v = want(await impl.session.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.version
    want(await impl.session.call('POST', `/v1/tickets/${t}/transition`, { expected_version: v, to: 'awaiting-approval' }), 200, `${t} to awaiting-approval`)
    keys.push(t)
  }
  // An open blocker finding on the first: its approval is refused alone.
  const [blocked, unticked] = [keys[0], keys[1]]
  want(await impl.session.call('POST', `/v1/tickets/${blocked}/entries`, { idempotency_key: 'p259-finding', type: 'finding', body: 'Zero-value lines round to -0.00.', fields: { severity: 'blocker' } }), 201, 'entry.append finding')
  const bv = want(await lead.web.call('GET', `/v1/tickets/${blocked}`), 200, 'ticket.get').ticket.version
  const refused = await lead.web.call('POST', `/v1/tickets/${blocked}/transition`, { expected_version: bv, to: 'approved' })
  expect(`${refused.status} ${refused.body.code}`, 'the blocked ticket alone is refused').toBe('409 blocked')
  // The result says it in plain words, its key once, with no API path.
  const why = `${blocked}: 1 blocker finding is open. Resolve or decline it, then approve.`

  await page.addInitScript(() => (localStorage.setItem('baton.palette', 'graphite'), localStorage.setItem('baton.theme', 'dark')))
  await page.goto('/')
  const sec = section(page)
  await expect(sec).toHaveAttribute('data-count', '7')
  // More rows than the section shows: some fold behind Show more.
  await expect(sec.getByTestId('needs-more')).toBeVisible()
  const shownRows = await sec.getByTestId('needs-row-pick').count()
  expect(shownRows).toBeLessThan(7)

  // Select all, by keyboard: every approval of the section, the folded ones too, with its count.
  const all = sec.getByTestId('approve-select-all')
  await expect(sec.getByTestId('approve-selected-bar')).toContainText('Select all 7')
  await all.focus()
  await page.keyboard.press('Space')
  await expect(all).toBeChecked()
  await expect(sec.getByTestId('approve-selected')).toHaveText('Approve selected (7)')
  // Untick one row shown: six are chosen, and Select all is part-way.
  const pickOf = (k: string) => sec.getByLabel(`Select ${k}`)
  const shownKey = (await sec.getByTestId('needs-row-pick').first().getAttribute('aria-label'))!.replace('Select ', '')
  const skip = shownKey === blocked ? unticked : shownKey
  await expect(pickOf(skip)).toBeVisible()
  await pickOf(skip).focus()
  await page.keyboard.press('Space')
  await expect(pickOf(skip)).not.toBeChecked()
  await expect(sec.getByTestId('approve-selected')).toHaveText('Approve selected (6)')
  expect(await all.evaluate((el: HTMLInputElement) => el.indeterminate)).toBe(true)
  await shot(page, `${name}-selected`)

  // The confirm, by keyboard: the six chosen, folded ones too, from the rows already read.
  await sec.getByTestId('approve-selected').focus()
  await page.keyboard.press('Enter')
  const dialog = page.getByTestId('approve-confirm')
  await expect(dialog).toBeVisible()
  const chosen = keys.filter((k) => k !== skip)
  await expect(dialog.getByTestId('approve-confirm-row')).toHaveCount(6)
  expect(await dialog.getByTestId('approve-confirm-row').evaluateAll((els) => els.map((e) => e.getAttribute('data-key')).sort())).toEqual([...chosen].sort())
  await expect(dialog.getByTestId('approve-confirm-go')).toHaveText('Approve 6')
  await shot(page, `${name}-confirm`)
  // Escape closes it and approves nothing; Enter on Approve selected opens it again.
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await sec.getByTestId('approve-selected').focus()
  await page.keyboard.press('Enter')
  await dialog.getByTestId('approve-confirm-go').focus()
  await page.keyboard.press('Enter')

  // The result: five approved, the blocked one named in plain words with a link.
  const result = sec.getByTestId('approve-result')
  await expect(result).toContainText('Approved 5. 1 not approved:')
  const not = result.getByTestId('approve-not')
  await expect(not).toHaveCount(1)
  await expect(not).toHaveAttribute('data-key', blocked)
  await expect(not).toHaveText(why)
  await expect(not.getByRole('link', { name: blocked })).toHaveAttribute('href', `/t/${blocked}`)
  await expect(sec).toHaveAttribute('data-count', '2')
  await shot(page, `${name}-result`)

  // On the server: the five approved, the blocked one and the unticked one still wait.
  for (const k of keys) {
    const st = want(await lead.web.call('GET', `/v1/tickets/${k}`), 200, 'ticket.get').ticket.state
    expect(`${k} ${st}`).toBe(`${k} ${k === blocked || k === skip ? 'awaiting-approval' : 'approved'}`)
  }
  // The link opens the refused ticket.
  await not.getByRole('link', { name: blocked }).click()
  await expect(page).toHaveURL(new RegExp(`/t/${blocked}$`))
})
