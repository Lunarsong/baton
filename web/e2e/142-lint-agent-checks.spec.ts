// The Lint page's agent checks (R297): an agent's note that asks a person
// is kept with ask_as_question, and the admin's Lint page counts it under
// the agent, its place a link to the note itself; desktop and phone, with
// no sideways scroll. With BATON_SCREENS set, the Lint page with two
// agents' counts, an answer sent as a note among them (R306), is captured in
// Slate light and Graphite dark, with the warnings the real calls returned
// beside the pictures.
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, newTicket, scrollsSideways, setLook } from './support/ticket'

test('an agent’s ask left in a note is counted on the Lint page, linking to the note', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Round the receipt total per line', { goal: 'The receipt matches the cart.' })
  const body = 'The cart totals now round per line. @lead should the receipt show the old total too?'
  const r = want(await impl.session.call('POST', `/v1/tickets/${t}/entries`, { idempotency_key: `ask-${t}`, type: 'note', body }), 201, 'entry.append')
  expect((r.warnings ?? []).map((w: { code: string }) => w.code)).toEqual(['ask_as_question'])
  const entry = r.entry.id as string

  await page.goto('/w/PA/admin/lint')
  const panel = page.getByTestId('lint-agent-checks')
  const row = panel.locator('[data-testid="lint-agent-row"][data-agent="impl-1"]')
  await expect(row).toBeVisible()
  const counts = row.getByTestId('lint-agent-count')
  await expect(counts.nth(0)).toHaveAttribute('data-count', '1')
  await expect(counts.nth(1)).toHaveAttribute('data-count', '0')
  await expect(counts.nth(2)).toHaveAttribute('data-count', '0')
  const link = counts.nth(0).getByRole('link', { name: `${t} · entry` })
  await expect(link).toHaveAttribute('href', `/t/${t}#entry-${entry}`)
  expect(await scrollsSideways(page)).toBe(false)
  await link.click()
  await expect(page).toHaveURL(new RegExp(`/t/${t}#entry-${entry}$`))
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`agent checks screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const impl1 = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const impl2 = await agentOn(lead.web, 'PA', 'impl-2', 'box-b', 'implementer')
    const warned: { call: string; warnings: unknown }[] = []
    const note = async (who: typeof impl1, title: string, body: string) => {
      const t = await newTicket(lead.web, title, { goal: 'The receipt matches the cart.' })
      const r = want(await who.session.call('POST', `/v1/tickets/${t}/entries`, { idempotency_key: `ask-${t}`, type: 'note', body }), 201, 'entry.append')
      warned.push({ call: `${who.handle} entry.append note on ${t}`, warnings: r.warnings })
    }
    await note(impl1, 'Round the receipt total per line', 'The cart totals now round per line. @lead should the receipt show the old total too?')
    await note(impl1, 'Show the discount on the receipt', 'The discount line is in. @lead do you want it above or below the subtotal?')
    await note(impl2, 'Gift card balance on the receipt', 'The balance prints after the total. @lead is that the place you want?')
    const d = await raise(impl2.session, { context: 'The screenshot of the receipt is on the ticket.' })
    warned.push({ call: `impl-2 decision.raise ${d.key}`, warnings: d.reply.warnings })
    // lead asks impl-1 on a ticket, and impl-2's note after it is kept with
    // answer_as_note (R306).
    const t = await newTicket(lead.web, 'Print the gift card number on the receipt', { goal: 'The receipt matches the cart.' })
    want(await lead.web.call('POST', `/v1/tickets/${t}/entries`, { idempotency_key: `q-${t}`, type: 'question', fields: { addressee: 'impl-1' }, body: 'Should the receipt print the whole gift card number?' }), 201, 'entry.append')
    const a = want(await impl2.session.call('POST', `/v1/tickets/${t}/entries`, { idempotency_key: `n-${t}`, type: 'note', body: 'Only its last four digits print, as the card terms ask.' }), 201, 'entry.append')
    expect((a.warnings ?? []).map((w: { code: string }) => w.code)).toEqual(['answer_as_note'])
    warned.push({ call: `impl-2 entry.append note on ${t}`, warnings: a.warnings })
    writeFileSync(join(dir, 'warnings.json'), JSON.stringify(warned, null, 2) + '\n')

    await setLook(lead, look, { page, path: '/w/PA/admin/lint' })
    const panel = page.getByTestId('lint-agent-checks')
    await expect(panel.locator('[data-testid="lint-agent-row"]')).toHaveCount(2)
    await page.waitForTimeout(300)
    await page.screenshot({ path: join(dir, '02-lint-page.png'), fullPage: true })
    await panel.scrollIntoViewIfNeeded()
    await panel.screenshot({ path: join(dir, '01-lint-agent-checks.png') })
  })
}
