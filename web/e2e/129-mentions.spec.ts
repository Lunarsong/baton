// @mentions on the web (BAT-67; R214, R254). An @handle naming a member
// shows in the ticket's stream as the member's name, linking to the
// member's row on Team; a handle naming no member, and one in code, stay as
// typed. An entry by someone else that mentions lead shows under lead's FYI,
// "mentioned you at", with Open and Mark read. Typing "@" in the composer
// offers the workspace's members, in the window even at its foot; the keys,
// or a tap, write "@handle ".
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import type { Lead } from './support/fixtures'
import { append, key as idemKey, newTicket } from './support/ticket'

// Pat, a person in PA with a name of their own; no session is needed to be mentioned.
async function pat(lead: Lead) {
  want(await lead.web.call('POST', '/v1/people', { handle: 'pat', display_name: 'Pat Lee', idempotency_key: idemKey('person') }), 201, 'person.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'pat', access: 'member', roles: [] }), 201, 'member.add')
}

const entry = (page: Page, id: string) => page.locator(`[data-testid="entry"][data-entry="${id}"]`)
// The composer's text stays a text box while it offers members.
const composerText = (page: Page) => page.getByRole('textbox', { name: 'New entry' })

test('an @handle naming a member shows as the member’s name, linking to the member on Team; @nobody and code stay as typed', async ({ leadPage: page, lead }) => {
  await pat(lead)
  const t = await newTicket(lead.web, 'Refund rows in the October export', { goal: 'The export lists refunds as their own rows.' })
  const note = await append(lead.web, t, { type: 'note', body: 'Ask @pat about the totals, and @nobody else. The flag is `@pat` in the config.' })
  await page.goto(`/t/${t}`)
  const e = entry(page, note)
  const link = e.getByTestId('mention')
  await expect(link).toHaveCount(1)
  await expect(link).toHaveText('@Pat Lee')
  await expect(link).toHaveAttribute('href', '/team?ws=PA&open=pat')
  await expect(e).toContainText('and @nobody else')
  await expect(e.locator('code')).toHaveText('@pat')
  await link.click()
  await expect(page).toHaveURL(/\/team\?ws=PA&open=pat$/)
})

test('@Lead, @Pat and @Coord-1 name their members whatever the capitals: lead is told under FYI, and each is linked, a member with no name as typed (R417)', async ({ leadPage: page, lead }) => {
  await pat(lead)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'implementer')
  const t = await newTicket(coord.session, 'A print view for invoices', { goal: 'Invoices print on one page.' })
  const note = await append(coord.session, t, { type: 'note', body: '@Lead, layout B fits A4. @Pat and @Coord-1 checked it; the flag is `@Lead`.' })
  await page.goto('/')
  const row = page.locator('[data-testid="needs-fyi-row"][data-source="mention"]')
  await expect(row).toHaveCount(1)
  await expect(row.getByTestId('needs-open')).toHaveAttribute('href', `/t/${t}#entry-${note}`)
  await page.goto(`/t/${t}`)
  const links = entry(page, note).getByTestId('mention')
  await expect(links).toHaveCount(3)
  await expect(links.nth(0)).toHaveAttribute('href', '/team?ws=PA&open=lead')
  await expect(links.nth(1)).toHaveText('@Pat Lee')
  await expect(links.nth(2)).toHaveText('@Coord-1')
  await expect(links.nth(2)).toHaveAttribute('href', '/team?ws=PA&open=coord-1')
  await expect(entry(page, note).locator('code')).toHaveText('@Lead')
})

test('an entry that mentions lead shows under FYI, “mentioned you at”; Open opens the entry, and Mark read clears it', async ({ leadPage: page, lead }) => {
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'implementer')
  const t = await newTicket(coord.session, 'A print view for invoices', { goal: 'Invoices print on one page.' })
  const note = await append(coord.session, t, { type: 'note', body: '@lead, layout B fits A4 and Letter: is one page enough?' })
  await page.goto('/')
  const row = page.locator('[data-testid="needs-fyi-row"][data-source="mention"]')
  await expect(row).toHaveCount(1)
  await expect(row.getByRole('link', { name: `${t} A print view for invoices` })).toBeVisible()
  // R465: the ticket's type and state lead the meta.
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^Task ·\s*backlogmentioned you at \d\d:\d\d$/)
  await expect(row.getByTestId('needs-reply-words')).toHaveText('coord-1’s note:@lead, layout B fits A4 and Letter: is one page enough?')
  await expect(row.getByTestId('needs-open')).toHaveAttribute('href', `/t/${t}#entry-${note}`)
  await row.getByTestId('needs-mark-read').click()
  await expect(row).toHaveCount(0)
})

test('typing @ in the composer offers the members; the keys write the one chosen, and the posted entry shows the name', async ({ leadPage: page, lead }) => {
  await pat(lead)
  await agentOn(lead.web, 'PA', 'impl-2', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Refund rows in the October export', { goal: 'The export lists refunds as their own rows.' })
  await page.goto(`/t/${t}`)
  const text = composerText(page)
  await text.click()
  await text.pressSequentially('Over to @')
  const offer = page.getByRole('listbox', { name: 'Members to mention' })
  await expect(offer).toBeVisible()
  // Every member but lead, the writer.
  await expect(offer.getByRole('option')).toHaveText(['impl-2@impl-2', 'Pat Lee@pat'])
  await text.pressSequentially('pa')
  await expect(offer.getByRole('option')).toHaveText(['Pat Lee@pat'])
  await expect(text).toHaveAttribute('aria-activedescendant', (await offer.getByRole('option').getAttribute('id'))!)
  await page.keyboard.press('Enter')
  await expect(text).toHaveValue('Over to @pat ')
  await expect(offer).toHaveCount(0)
  // Escape closes a list without leaving the composer or its text.
  await text.pressSequentially('and @imp')
  await expect(offer.getByRole('option')).toHaveText(['impl-2@impl-2'])
  await page.keyboard.press('Escape')
  await expect(offer).toHaveCount(0)
  await expect(text).toHaveValue('Over to @pat and @imp')
  await expect(text).toBeFocused()
  await text.pressSequentially('l-2 for the rows.')
  const res = page.waitForResponse((r) => r.request().method() === 'POST' && /\/v1\/tickets\/[^/]+\/entries$/.test(new URL(r.url()).pathname))
  await page.getByTestId('composer-add').click()
  const id = (await (await res).json()).entry.id as string
  await expect(entry(page, id).getByTestId('mention')).toHaveText(['@Pat Lee', '@impl-2'])
})

test('at the window’s foot the offer opens in view, every member in it', async ({ leadPage: page, lead }) => {
  await pat(lead)
  await agentOn(lead.web, 'PA', 'impl-2', 'box-a', 'implementer')
  await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'implementer')
  const t = await newTicket(lead.web, 'Refund rows in the October export', { goal: 'The export lists refunds as their own rows.' })
  // A stream long enough that the composer can sit at the window's foot.
  for (let i = 1; i <= 6; i++) await append(lead.web, t, { type: 'note', body: `Step ${i} of the export: the rows are read, matched and written.` })
  await page.goto(`/t/${t}`)
  const text = composerText(page)
  await text.evaluate((el) => el.scrollIntoView({ block: 'end' }))
  const foot = page.viewportSize()!.height
  const at = (await text.boundingBox())!
  expect(at.y + at.height, 'the composer at the window’s foot').toBeGreaterThan(foot - 120)
  await text.focus()
  await page.keyboard.type('Over to @')
  const offer = page.getByRole('listbox', { name: 'Members to mention' })
  await expect(offer.getByRole('option')).toHaveCount(3)
  await expect(offer).toBeInViewport({ ratio: 1 })
  const box = (await offer.boundingBox())!
  expect(box.y + box.height).toBeLessThanOrEqual(foot)
  await expect(text).toBeFocused()
})

test('on a phone a tap on a member writes it, each option 44 pixels tall @phone', async ({ leadPage: page, lead }) => {
  await pat(lead)
  const t = await newTicket(lead.web, 'Refund rows in the October export')
  await page.goto(`/t/${t}`)
  const text = composerText(page)
  await text.click()
  await text.pressSequentially('Thanks @Lee')
  const option = page.getByRole('listbox', { name: 'Members to mention' }).getByRole('option')
  await expect(option).toHaveText(['Pat Lee@pat'])
  const box = (await option.boundingBox())!
  expect(box.height).toBeGreaterThanOrEqual(44)
  await option.tap()
  await expect(text).toHaveValue('Thanks @pat ')
})

type Told = { source: string; entry_type?: string; section?: string; actor?: string; ticket?: string; link?: string; read?: string }
type Caller = { call(method: string, path: string): Promise<{ status: number; body: unknown }> }
// The FYI rows that tell c it was mentioned, as needs.get gives them.
async function mentionsOf(c: Caller): Promise<Told[]> {
  const r = want(await c.call('GET', '/v1/needs?section=fyi'), 200, 'needs.get') as { sections: { checks?: Told[] }[] }
  return r.sections.flatMap((s) => s.checks ?? []).filter((x) => x.source === 'mention')
}

test('a mention typed in the summary’s description is linked and tells pat and an agent, naming who and where; one in the goal shows under lead’s FYI (R376)', async ({ leadPage: page, lead }) => {
  const patWeb = await humanOn(lead.web, 'PA', 'pat', 'member')
  const build = await agentOn(lead.web, 'PA', 'build-agent', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Refund rows in the October export', { goal: 'The export lists refunds as their own rows.' })
  await page.goto(`/t/${t}`)
  await page.getByRole('button', { name: /Edit summary/ }).first().click()
  const box = page.getByTestId('edit-notes')
  await box.click()
  await box.pressSequentially('Ask @pa')
  const offer = page.getByRole('listbox', { name: 'Members to mention' })
  await expect(offer.getByRole('option')).toHaveText([/@pat$/])
  await page.keyboard.press('Enter')
  await box.pressSequentially('and @build')
  await expect(offer.getByRole('option')).toHaveText([/@build-agent$/])
  await page.keyboard.press('Enter')
  await box.pressSequentially('about the rows.')
  await expect(box).toHaveValue('Ask @pat and @build-agent about the rows.')
  await page.getByTestId('summary-save').click()
  await expect(page.getByTestId('summary-notes').getByTestId('mention')).toHaveCount(2)

  // pat hears it in FYI; build-agent in its FYI, with its link, and in its digest.
  const pats = await mentionsOf(patWeb)
  expect(pats.map((r) => [r.entry_type, r.section, r.actor, r.ticket])).toEqual([['summary', 'notes', 'lead', t]])
  const builds = await mentionsOf(build.session)
  expect(builds.map((r) => [r.entry_type, r.section, r.actor, r.ticket, r.read, r.link])).toEqual([['summary', 'notes', 'lead', t, 'summary.get', `/t/${t}`]])
  const digest = want(await build.session.call('GET', '/v1/digest'), 200, 'digest.get') as { mentions: { count: number; rows?: { ticket: string; section?: string }[] } }
  expect(digest.mentions.count).toBe(1)
  expect(digest.mentions.rows?.[0]).toMatchObject({ ticket: t, section: 'notes' })

  // pat's change to the goal that mentions lead shows under lead's FYI, saying where.
  const sum = want(await patWeb.call('GET', `/v1/tickets/${t}/summary`), 200, 'summary.get') as { summary: { version: number } }
  want(await patWeb.call('PATCH', `/v1/tickets/${t}/summary`, { expected_version: sum.summary.version, goal: '@lead, the export lists refunds as their own rows.' }), 200, 'summary.update')
  await page.goto('/')
  const row = page.locator('[data-testid="needs-fyi-row"][data-source="mention"]')
  await expect(row).toHaveCount(1)
  // R465: the ticket's type and state lead the meta.
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^Task ·\s*backlogmentioned you at \d\d:\d\d$/)
  await expect(row.getByTestId('needs-reply-words')).toHaveText('pat in the goal:@lead, the export lists refunds as their own rows.')
  await expect(row.getByTestId('needs-open')).toHaveAttribute('href', `/t/${t}`)
})
