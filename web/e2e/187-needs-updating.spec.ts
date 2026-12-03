// A section's Needs updating mark (doc.html; BAT-D50; R349): what changed
// since the section was saved, that Baton asked the document's agent, and
// the agent's edit that waits for review, linked to the proposed edit
// (/w/:ws/docs/:key?proposal=KEY); the chips' changed edge; and Ask for an
// update…, a person's own way to ask, which asks first in its dialog
// (doc-refs.html) and then reaches the agent's doc.stale.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type AgentSession, type WebClient } from './support/api'
import { move } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

const TEXT = (named: string) => `## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## Finding an order later\n\nA guest finds an order with its number. ${named} sends the receipt with both.\n\n## What we leave out\n\n- A hidden account per email.\n`

async function world(lead: WebClient, by: WebClient | AgentSession['session'], also?: string): Promise<{ key: string; ticket: string; text: string; sec: string; version: number }> {
  const ticket = await newTicket(lead, 'Send the receipt with the order number')
  const text = TEXT(also ? `${ticket} with ${also}` : ticket)
  const r = await by.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const key = (r.body as { doc: string }).doc
  const read = want(await lead.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { version: number; outline: { id: string; heading: string }[] }
  // The ticket closes after the section was saved: "closed".
  want(await move(lead, ticket, 'wont-fix', { fields: { wont_fix_reason: 'The order email carries the link instead.' } }), 200, 'ticket.transition to wont-fix')
  return { key, ticket, text, sec: read.outline.find((o) => o.heading === 'Finding an order later')!.id, version: read.version }
}

function section(page: Page, id: string) {
  return page.locator(`[data-testid="doc-section"][data-section="${id}"]`)
}

/** plan-1's edit of the section that needs updating, waiting for review; its key. */
async function propose(plan: AgentSession, w: Awaited<ReturnType<typeof world>>): Promise<string> {
  const proposed = await plan.session.call('POST', `/v1/workspaces/PA/docs/${w.key}/proposals`, {
    idempotency_key: `p-${w.key}`,
    read: w.version,
    sections: [w.sec],
    text: w.text.replace('sends the receipt with both.', 'sends the receipt with a link to the order.'),
    reason: 'The receipt carries a link now.',
  })
  expect(proposed.status, `doc.propose: ${JSON.stringify(proposed.body)}`).toBe(201)
  return (proposed.body as { proposal: string }).proposal
}

test('A section that needs updating says what changed, that Baton asked the document’s agent, and links its edit waiting for review', async ({ leadPage: page, lead }) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
  const w = await world(lead.web, plan.session)
  const proposal = await propose(plan, w)

  await page.goto(`/w/PA/docs/${w.key}`)
  const mark = section(page, w.sec).getByTestId('doc-stale')
  // Who changed it, and when (R351).
  await expect(mark).toContainText(new RegExp(`Needs updating\\. This section names ${w.ticket}, which lead closed (just now|\\d+ min ago)\\.`))
  await expect(mark).toContainText(`Baton asked plan-1, the document’s agent, and its edit ${proposal} waits for review.`)
  const href = `/w/PA/docs/${w.key}?proposal=${proposal}`
  await expect(mark.getByTestId('doc-stale-proposal')).toHaveAttribute('href', href)
  await expect(mark.getByRole('link', { name: `Review ${proposal}` })).toHaveAttribute('href', href)
  // Baton has asked the document's agent: the mark offers Review and Mark as still right, not Ask for an update… (R355).
  await expect(mark.getByRole('button', { name: 'Mark as still right' })).toBeVisible()
  await expect(mark.getByRole('button', { name: 'Ask for an update…' })).toHaveCount(0)
  // The other sections are not marked.
  await expect(page.getByTestId('doc-stale')).toHaveCount(1)

  // The chip of the name that changed has the changed edge and says what changed.
  const chip = section(page, w.sec).getByTestId('doc-name').filter({ hasText: w.ticket })
  await expect(chip).toHaveAttribute('data-changed', 'true')
  await expect(chip).toContainText('closed')
  expect(await chip.evaluate((e) => getComputedStyle(e).boxShadow)).not.toBe('none')

  // As doc.html draws it: under the heading, above the text, within the text's width.
  const head = (await section(page, w.sec).getByRole('heading', { level: 2 }).boundingBox())!
  const box = (await mark.boundingBox())!
  const prose = (await section(page, w.sec).getByTestId('doc-prose').boundingBox())!
  expect(box.y, 'the mark sits under the heading').toBeGreaterThanOrEqual(head.y + head.height - 1)
  expect(prose.y, 'the text sits under the mark').toBeGreaterThanOrEqual(box.y + box.height - 1)
  expect(box.width, 'the mark keeps to the text’s 680 pixels').toBeLessThanOrEqual(681)
  expect(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)).toBe(false)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})

test('A viewer reads the mark and the edit waiting for review, and is offered no Ask for an update…', async ({ lead, baton, browser }, info) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
  const w = await world(lead.web, plan.session)
  const proposal = await propose(plan, w)
  const viewer = await humanOn(lead.web, 'PA', 'pat', 'viewer')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([viewer.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto(`/w/PA/docs/${w.key}`)
  await expect(page.getByTestId('doc-readonly')).toBeVisible()
  const mark = section(page, w.sec).getByTestId('doc-stale')
  await expect(mark).toContainText(`Needs updating. This section names ${w.ticket}, which lead closed`)
  await expect(mark.getByRole('link', { name: `Review ${proposal}` })).toHaveAttribute('href', `/w/PA/docs/${w.key}?proposal=${proposal}`)
  await expect(mark.getByRole('button')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Ask for an update…' })).toHaveCount(0)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await ctx.close()
})

test('Ask for an update… asks first in its dialog, and then the agent is asked', async ({ leadPage: page, lead }) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
  await agentOn(lead.web, 'PA', 'impl-1', 'box-i', 'implementer')
  await humanOn(lead.web, 'PA', 'dev-2', 'member')
  const w = await world(lead.web, lead.web)
  const asked = async () => ((want(await plan.session.call('GET', '/v1/workspaces/PA/docs/stale'), 200, 'doc.stale') as { sections?: { doc: string; section: string }[] | null }).sections ?? []).filter((x) => x.doc === w.key).map((x) => x.section)

  await page.goto(`/w/PA/docs/${w.key}`)
  const mark = section(page, w.sec).getByTestId('doc-stale')
  await expect(mark).toContainText('This document has no agent to ask.')
  await expect(mark.getByRole('link', { name: /^Review/ })).toHaveCount(0)
  await mark.getByRole('button', { name: 'Ask for an update…' }).click()
  const dialog = page.getByRole('dialog', { name: 'Ask for an update to 1 section' })
  await expect(dialog).toContainText(`${w.ticket} was closed. This section names it:`)
  await expect(dialog).toContainText('Finding an order later')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  // The list is the workspace's agent members, whom doc.ask accepts; it names no person, whom doc.ask refuses.
  const members = (want(await lead.web.call('GET', '/v1/workspaces/PA/members?limit=200'), 200, 'member.list') as { members: { handle: string; kind: string }[] }).members
  const agents = members.filter((m) => m.kind === 'agent').map((m) => m.handle).sort()
  expect(agents).toEqual(expect.arrayContaining(['impl-1', 'plan-1']))
  expect(await dialog.getByRole('combobox', { name: 'Agent' }).locator('option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value))).toEqual(agents)
  for (const person of members.filter((m) => m.kind === 'human').map((m) => m.handle)) {
    const refused = await lead.web.call('POST', `/v1/workspaces/PA/docs/${w.key}/asks`, { agent: person, sections: [w.sec] })
    expect([refused.status, (refused.body as { code?: string }).code], `doc.ask of ${person}`).toEqual([403, 'not_an_agent'])
  }

  // Cancel sends nothing.
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toBeHidden()
  expect(await asked()).toEqual([])

  await mark.getByRole('button', { name: 'Ask for an update…' }).click()
  // With no document's agent and no ask of Baton's, the first agent is chosen.
  await expect(dialog.getByRole('combobox', { name: 'Agent' })).toHaveValue(agents[0]!)
  await dialog.getByRole('combobox', { name: 'Agent' }).selectOption('plan-1')
  await dialog.getByRole('textbox', { name: 'Anything to add' }).fill('The receipt carries a link now.')
  await dialog.getByRole('button', { name: 'Ask plan-1' }).click()
  await expect(dialog).toBeHidden()
  await expect(mark.getByTestId('doc-asked-now')).toHaveText(' You asked plan-1 for an update.')
  await expect.poll(asked).toEqual([w.sec])
})

test('Mark as still right clears what lead read; a change after the read keeps the section marked and says so (R351, R356)', async ({ leadPage: page, lead }) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
  const later = await newTicket(lead.web, 'Send the order link')
  const w = await world(lead.web, plan.session, later)
  await page.goto(`/w/PA/docs/${w.key}`)
  const mark = section(page, w.sec).getByTestId('doc-stale')
  await expect(mark).toContainText(`This section names ${w.ticket}, which lead closed`)
  // Closed after the page read the section: the mark sends the read's through, so this change stays.
  want(await move(lead.web, later, 'wont-fix', { fields: { wont_fix_reason: 'The link waits for later.' } }), 200, 'ticket.transition to wont-fix')
  const sent = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith(`/docs/${w.key}/still-right`))
  await mark.getByRole('button', { name: 'Mark as still right' }).click()
  const body = (await sent).postDataJSON() as { section: string; through?: number; expected_version?: number }
  expect([body.section, typeof body.through, body.expected_version]).toEqual([w.sec, 'number', w.version])
  await expect(mark.getByTestId('doc-stale-since')).toHaveText(`Since you read it, ${later} was closed by lead, so this section still needs updating.`)
  await expect(mark).toContainText(`This section names ${later}, which lead closed`)
  await expect(mark).not.toContainText(`${w.ticket},`)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Marked again, it clears; focus stays in the section, on its heading.
  await mark.getByRole('button', { name: 'Mark as still right' }).click()
  await expect(section(page, w.sec).getByTestId('doc-stale')).toHaveCount(0)
  await expect(section(page, w.sec).getByRole('heading', { level: 2 })).toBeFocused()
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${w.key}?section=${w.sec}`), 200, 'doc.read') as { needs_updating?: unknown }
  expect(read.needs_updating).toBeUndefined()
})

test('Mark as still right on a version saved meanwhile is refused (409), says so, and the page reads the document again', async ({ leadPage: page, lead }) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
  const w = await world(lead.web, plan.session)
  await page.goto(`/w/PA/docs/${w.key}`)
  const mark = section(page, w.sec).getByTestId('doc-stale')
  await expect(mark).toContainText(`This section names ${w.ticket}, which lead closed`)
  // Another section saved meanwhile: the page's version is no longer the document's.
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${w.key}`, { expected_version: w.version, text: w.text.replace('stops at the sign-up step', 'stops at the sign-up step and leaves') }), 200, 'doc.save')
  const answer = page.waitForResponse((r) => r.request().method() === 'POST' && r.url().endsWith(`/docs/${w.key}/still-right`))
  await mark.getByRole('button', { name: 'Mark as still right' }).click()
  expect((await answer).status()).toBe(409)
  await expect(page.getByTestId('doc-error')).toContainText('Marking as still right:')
  // Read again, the page shows the save, and the mark stays until it is marked on the version now.
  await expect(page.getByText('stops at the sign-up step and leaves')).toBeVisible()
  await expect(mark).toBeVisible()
  await mark.getByRole('button', { name: 'Mark as still right' }).click()
  await expect(section(page, w.sec).getByTestId('doc-stale')).toHaveCount(0)
})

test('The waiting edit, once decided, says who decided it and when, from proposal.get, and offers no Review (R355)', async ({ leadPage: page, lead }) => {
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator')
  const w = await world(lead.web, plan.session)
  const proposal = await propose(plan, w)
  // The page's read from before the decision: a document read a moment before lead denied the edit.
  const before = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${w.key}`), 200, 'doc.read')
  const sectionBefore = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${w.key}?section=${w.sec}`), 200, 'doc.read section')
  want(await lead.web.call('POST', `/v1/proposals/${proposal}/deny`, { reason: 'The receipt keeps the number.' }), 200, 'proposal.deny')
  const stale = (u: URL) => u.pathname === `/v1/workspaces/PA/docs/${w.key}` && [null, w.sec].includes(u.searchParams.get('section'))
  await page.route(stale, (r) => r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(new URL(r.request().url()).searchParams.has('section') ? sectionBefore : before) }))
  await page.goto(`/w/PA/docs/${w.key}`)
  const mark = section(page, w.sec).getByTestId('doc-stale')
  await expect(mark).toContainText(new RegExp(`Baton asked plan-1, the document’s agent, and its edit ${proposal} was denied by lead (just now|\\d+ min ago)\\.`))
  await expect(mark.getByTestId('doc-stale-proposal')).toHaveAttribute('href', `/w/PA/docs/${w.key}?proposal=${proposal}`)
  await expect(mark.getByRole('link', { name: `Review ${proposal}` })).toHaveCount(0)
  await expect(mark.getByRole('button', { name: 'Mark as still right' })).toBeVisible()
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
})
