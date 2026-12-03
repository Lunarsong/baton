// Playwright spec 205-step-mentions (BAT-162, R390): a person's mention in
// a plan step's detail tells the person and the agent it names, naming who
// and the step, and shows as a link in the opened detail; a document
// comment's @handle links to the member while the comment's text stays
// plain. SHOTS_31B names a folder for the pictures (lead's view).
import { join } from 'node:path'
import type { Locator } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { arcsWorld, newArc } from './support/arcs'
import { claimMove, move } from './support/decision'
import { expect, test } from './support/fixtures'
import { key, setLook } from './support/ticket'

const shots = process.env.SHOTS_31B

async function shoot(name: string, target: Locator) {
  if (!shots || test.info().project.name !== 'desktop') return
  await target.scrollIntoViewIfNeeded()
  await target.screenshot({ path: join(shots, `${name}.png`) })
}

type Told = { source: string; entry_type?: string; object?: string; actor?: string; ticket?: string; step?: string; link?: string; read?: string; what?: string }
type Caller = { call(method: string, path: string): Promise<{ status: number; body: unknown }> }
// The FYI rows that tell c it was mentioned, as needs.get gives them.
async function mentionsOf(c: Caller): Promise<Told[]> {
  const r = want(await c.call('GET', '/v1/needs?section=fyi'), 200, 'needs.get') as { sections: { checks?: Told[] }[] }
  return r.sections.flatMap((s) => s.checks ?? []).filter((x) => x.source === 'mention')
}

test('a person’s mention in a step’s detail tells the person and the agent it names, and shows as a link in the detail; one of lead shows under lead’s FYI (R390)', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  if (shots) await setLook(lead, { palette: 'graphite', theme: 'dark' })
  const w = await arcsWorld(lead.web)
  const patWeb = await humanOn(lead.web, 'PA', 'pat', 'member')
  const build = await agentOn(lead.web, 'PA', 'build-agent', 'box-a', 'implementer')
  const arc = await newArc(lead.web, 'Receipts by email')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const added = want(
    await lead.web.call('POST', `/v1/tickets/${arc}/items`, {
      text: 'The receipt reads well',
      done_when: 'Support reads it aloud without a pause',
      detail: 'Wording first.\n\n@pat, the wording is yours. @build-agent, send it once it is approved.',
      idempotency_key: key('item'),
    }),
    201,
    'item.add',
  ) as { item: { id: string; version: number }; warnings?: unknown[] }
  expect(added.warnings ?? []).toEqual([])
  const step = added.item.id

  // pat hears it in FYI; build-agent in its FYI, with its link to the step's
  // detail, and in its digest, each naming the step by its words (R393).
  const pats = await mentionsOf(patWeb)
  expect(pats.map((r) => [r.entry_type, r.object, r.actor, r.ticket, r.step, r.read])).toEqual([['step', step, 'lead', arc, 'The receipt reads well', 'item.get']])
  // build-agent's row carries its link and keeps the step's words; past the
  // row's 420 bytes it leaves out the ticket's title, and its line may be cut.
  const builds = await mentionsOf(build.session)
  expect(builds.map((r) => [r.entry_type, r.object, r.actor, r.ticket, r.step, r.link])).toEqual([['step', step, 'lead', arc, 'The receipt reads well', `/t/${arc}#step-${step}`]])
  expect(builds[0].what).toMatch(/^@pat, the wording is yours\. @build-agent, send it/)
  const digest = want(await build.session.call('GET', '/v1/digest'), 200, 'digest.get') as { mentions: { count: number; rows?: { ticket: string; item?: string; read?: string; text?: string }[] } }
  expect(digest.mentions.count).toBe(1)
  // The digest's line names the step first; the digest's row fit may cut the rest.
  expect(digest.mentions.rows?.[0]).toMatchObject({ ticket: arc, item: step, read: 'item.get' })
  expect(digest.mentions.rows?.[0].text).toMatch(/^lead in “The receipt reads well”: @pat, the wording is yours\./)

  // The opened detail shows both handles as links to the members on Team.
  await page.goto(`/t/${arc}`)
  const plan = page.getByTestId('arc-plan')
  await plan.getByTestId('arc-item').nth(0).getByTestId('step-details').click()
  const detail = plan.getByTestId('step-detail')
  const links = detail.getByTestId('mention')
  await expect(links).toHaveCount(2)
  await expect(links.nth(0)).toHaveAttribute('href', '/team?ws=PA&open=pat')
  await expect(links.nth(1)).toHaveAttribute('href', '/team?ws=PA&open=build-agent')
  await shoot('step-detail-mention', plan.getByTestId('arc-item').nth(0))

  // pat's change that adds @lead tells lead alone, under FYI, naming the step
  // by its words; Open lands on the arc with that step's detail open (R393).
  want(
    await patWeb.call('PATCH', `/v1/tickets/${arc}/items/${step}`, {
      expected_version: added.item.version,
      fields: { detail: 'Wording first.\n\n@pat, the wording is yours. @build-agent, send it once it is approved.\n\n@lead, the footer is yours.' },
    }),
    200,
    'item.update',
  )
  expect(await mentionsOf(build.session)).toHaveLength(1)
  await page.goto('/')
  const row = page.locator('[data-testid="needs-fyi-row"][data-source="mention"]')
  await expect(row).toHaveCount(1)
  await expect(row.getByTestId('needs-row-meta')).toHaveText(/^mentioned you at \d\d:\d\d$/)
  await expect(row.getByTestId('needs-reply-words')).toHaveText('pat in “The receipt reads well”:@lead, the footer is yours.')
  await expect(row.getByTestId('needs-open')).toHaveAttribute('href', `/t/${arc}#step-${step}`)
  await shoot('fyi-step-mention', row)
  await row.getByTestId('needs-open').click()
  await expect(page).toHaveURL(new RegExp(`/t/${arc}#step-${step}$`))
  const linked = page.getByTestId('arc-plan').getByTestId('arc-item').nth(0)
  await expect(linked.getByTestId('step-details')).toHaveAttribute('aria-expanded', 'true')
  await expect(linked.getByTestId('step-detail')).toBeInViewport()
})

test('a member’s long name in a mention stays on a phone’s screen, in a step’s detail and in a long comment (R393) @phone', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const name = 'Wilhelmina Featherstonehaugh-Montmorency of Receipts and Refunds'
  const w = await arcsWorld(lead.web)
  await humanOn(lead.web, 'PA', 'wil', 'member', [], name)
  const arc = await newArc(lead.web, 'Receipts by email')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const added = want(
    await lead.web.call('POST', `/v1/tickets/${arc}/items`, {
      text: 'The receipt reads well',
      done_when: 'Support reads it aloud without a pause',
      detail: 'Wording first. @wil, the wording is yours, and the footer too.',
      idempotency_key: key('item'),
    }),
    201,
    'item.add',
  ) as { item: { id: string } }
  const fits = async (link: Locator) => {
    await expect(link).toContainText(name)
    const box = await link.evaluate((e) => ({ right: e.getBoundingClientRect().right, width: innerWidth, scroll: document.documentElement.scrollWidth, client: document.documentElement.clientWidth }))
    expect(box.right).toBeLessThanOrEqual(box.width)
    expect(box.scroll).toBeLessThanOrEqual(box.client)
  }
  await page.goto(`/t/${arc}#step-${added.item.id}`)
  await fits(page.getByTestId('arc-plan').getByTestId('step-detail').getByTestId('mention'))

  const made = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Receipts: the wording', text: '# Receipts\n\nA receipt by email.\n' }), 201, 'doc.create') as { doc: string }
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${made.doc}`), 200, 'doc.read') as { outline: { id: string }[] }
  const body = 'The receipt reads well when support can read it aloud without a pause, so the footer names whom to write to and nothing more. @wil, the wording is yours once the footer is settled.'
  const c = want(await lead.web.call('POST', `/v1/workspaces/PA/docs/${made.doc}/comments`, { section: read.outline[0].id, body }), 201, 'doc.comment') as { id: string }
  await page.goto(`/w/PA/docs/${made.doc}`)
  await fits(page.locator(`[data-testid="doc-comment"][data-comment="${c.id}"]`).first().getByTestId('mention'))
})

test('a document comment’s @handle links to the member, while its text stays plain: no Markdown, and @nobody stays as typed (R390)', async ({ leadPage: page, lead }) => {
  if (shots) await setLook(lead, { palette: 'graphite', theme: 'dark' })
  await humanOn(lead.web, 'PA', 'pat', 'member')
  const made = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Receipts: the wording', text: '# Receipts\n\nA receipt by email.\n\n## The footer\n\nWho to write to.\n' }), 201, 'doc.create') as { doc: string }
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${made.doc}`), 200, 'doc.read') as { outline: { id: string; heading: string }[] }
  const footer = read.outline.find((o) => o.heading === 'The footer')!.id
  const c = want(await lead.web.call('POST', `/v1/workspaces/PA/docs/${made.doc}/comments`, { section: footer, body: 'Ask @pat about the *footer*, not @nobody.' }), 201, 'doc.comment') as { id: string }
  await page.goto(`/w/PA/docs/${made.doc}`)
  const shown = page.locator(`[data-testid="doc-comment"][data-comment="${c.id}"]`).first()
  const link = shown.getByTestId('mention')
  await expect(link).toHaveCount(1)
  await expect(link).toHaveAttribute('href', '/team?ws=PA&open=pat')
  await expect(shown).toContainText('about the *footer*, not @nobody.')
  await expect(shown.locator('em')).toHaveCount(0)
  await shoot('comment-mention', shown)
})
