// Playwright test p38 (BAT-309): a ticket's number an agent writes in a
// text is a link to its page: in a decision's context, question and options'
// table, in a ticket's description and an entry; for a reader of its
// workspace only, never in code or an address. Copied text is what was
// typed. A document's number leads to the document's ticket, and one that is
// not there to the page that says so.
import AxeBuilder from '@axe-core/playwright'
import { agentOn, want } from './support/api'
import { commentBox, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { shot } from './support/shots'
import { append, newTicket, openTicket, scrollsSideways, setLook } from './support/ticket'

test('a ticket’s number in a text is a link to its page, and the text copies as typed', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const first = await newTicket(lead.web, 'Split the order total')
  const doc = (want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout', text: '# Guest checkout\n\nPay with an email address alone.\n' }), 201, 'doc.create') as { doc: string }).doc
  const typed = `${first} splits the total and ${doc} says why. It reads UTF-8, not OTHER-3; PA-99999 is not there.`
  const t = await newTicket(lead.web, 'Show the split on the receipt', { notes: `${typed} Run \`split ${first}\` first.` })
  await append(impl.session, t, { type: 'note', body: `Waits on ${first}.` })
  const d = await raise(impl.session, {
    question: `Does ${first} ship before ${t}?`,
    context: `${typed}\n\nThe run is at https://ci.example.org/${first}.`,
    options: [
      { key: 'A', label: `Ship ${first} first`, explanation: 'The receipt follows a day later.' },
      { key: 'B', label: 'Ship both at once', explanation: 'Both a day later.' },
    ],
    about: [t],
  })

  // The decision's card and page: its context and question; an option is a control, so its words stay words.
  for (const look of ['dark', 'light'] as const) {
    await setLook(lead, look, { page, path: `/d/${d.key}` })
    const ctx = page.getByTestId('card-context')
    await expect(ctx.getByTestId('key-link')).toHaveText([first, doc, 'PA-99999'])
    await expect(page.getByTestId('decision-question').getByTestId('key-link')).toHaveText([first, t])
    await expect(page.getByTestId('option').getByTestId('key-link')).toHaveCount(0)
    expect(await scrollsSideways(page)).toBe(false)
    const r = await new AxeBuilder({ page }).include('[data-testid="decision-card"]').analyze()
    expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])
    await shot(page, `keys-${test.info().project.name}-${look}`)
  }
  const copied = await page.getByTestId('card-context').locator('p').first().evaluate((p) => {
    getSelection()!.selectAllChildren(p)
    return getSelection()!.toString()
  })
  expect(copied.trim()).toBe(typed)

  // A half-written answer is asked about before a key leaves it.
  const card = page.getByTestId('decision-card')
  const link = page.getByTestId('card-context').getByRole('link', { name: first, exact: true })
  await card.getByTestId('option').first().click()
  const comment = await commentBox(card)
  await comment.fill('Only if the total')
  await link.click()
  const ask = page.getByTestId('leave-discard')
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(ask).toBeHidden()
  await expect(comment).toHaveValue('Only if the total')

  // In the same tab, and Back leads to the decision.
  await link.click()
  await ask.getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(new RegExp(`/t/${first}$`))
  await expect(page.getByTestId('ticket-page')).toContainText('Split the order total')
  await page.goBack()
  await page.getByTestId('card-context').getByRole('link', { name: doc, exact: true }).click()
  await expect(page.locator('main')).toContainText('Guest checkout')
  await page.goBack()
  await page.getByTestId('card-context').getByRole('link', { name: 'PA-99999' }).click()
  await expect(page.locator('main')).toContainText('PA-99999')
  await shot(page, `keys-${test.info().project.name}-not-there`)

  await openTicket(page, t)
  await expect(page.getByTestId('summary').getByTestId('key-link').first()).toHaveText(first)
  await expect(page.locator('code').getByTestId('key-link')).toHaveCount(0)
  await expect(page.locator('[data-entry]').getByTestId('key-link').filter({ hasText: first }).first()).toBeVisible()
})
