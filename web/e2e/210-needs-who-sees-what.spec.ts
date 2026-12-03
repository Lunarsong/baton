// Playwright test 210 (R406 part 1, BAT-184; design decision-audience,
// Option 1): who sees what, for two people. The Dashboard counts a decision only
// for whom it is asked of, and an approval for whoever sent the ticket for
// approval. lead, impl-1's responsible person, counts the decision impl-1
// asked of lead ("for you") and the approval impl-1 sent ("for you, as
// impl-1's person"); sam, a member, counts the one asked of sam. Each gets
// one quiet line, never counted, for what they may still answer or approve
// that is asked of someone else: Decide's Show opens Decisions with those
// decisions; Approve's opens the approvals in place, each "for lead".
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want } from './support/api'
import { heldTicket } from './support/claims'
import { queueItems, raise, TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { moveTo, reviewFirst } from './support/needs'

test.use({ demo: false })

const Q1 = 'Should refunds over $500 need a second person’s approval?'
const Q3 = 'How many times should a failed upload retry?'
const TITLE = 'Round invoice totals per line'

const section = (page: Page, name: string) => page.locator(`[data-testid="needs-section"][data-section="${name}"]`)
const rowFor = (page: Page, name: string, words: string) => section(page, name).locator('li').filter({ hasText: words }).getByTestId('needs-row-for')

test('The Dashboard counts what is asked of each person, and the rest is one quiet line', async ({ lead, leadPage: page, baton, context }, ti) => {
  test.setTimeout(120_000)
  const phone = ti.project.name === 'phone'
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const sam = await humanOn(lead.web, 'PA', 'sam', 'member', ['developer'])
  await raise(impl.session, {
    question: Q1, kind: 'scope', addressee: 'lead', context: 'Support refunded $2,400 twice last month.',
    options: [{ key: 'A', label: 'Yes, a second person approves' }, { key: 'B', label: 'No, one person is enough' }],
  })
  await raise(impl.session, {
    question: Q3, kind: 'technical', addressee: 'sam', context: 'Uploads fail about once in 200 on slow networks.',
    options: [{ key: 'A', label: 'Once, straight away' }, { key: 'B', label: 'Three times, waiting longer each time' }],
  })
  // impl-1 holds a ticket; lead takes it to review and reviews it; impl-1 sends it for approval.
  const t = await heldTicket(lead.web, impl, TITLE)
  await reviewFirst(lead.web, t, 'in-review')
  await moveTo(lead.web, t, 'in-review', TO_APPROVAL[2][1])
  await reviewFirst(lead.web, t, 'awaiting-approval')
  const v = want(await impl.session.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket.version
  want(await impl.session.call('POST', `/v1/tickets/${t}/transition`, { expected_version: v, to: 'awaiting-approval' }), 200, 'impl-1 to awaiting-approval')

  // The counts: each counts only what is asked of them.
  const lc = want(await lead.web.call('GET', '/v1/needs'), 200, 'needs.get lead').counts
  const sc = want(await sam.call('GET', '/v1/needs'), 200, 'needs.get sam').counts
  expect([lc.decide, lc.approve, sc.decide, sc.approve]).toEqual([1, 1, 1, 0])

  // lead: the decision asked of lead and the approval impl-1 sent, each for lead.
  await page.goto('/')
  await expect(section(page, 'decide')).toHaveAttribute('data-count', '1')
  await expect(section(page, 'approve')).toHaveAttribute('data-count', '1')
  if (!phone) await expect(page.getByTestId('needs-count')).toHaveText(String(lc.total))
  await expect(rowFor(page, 'decide', Q1)).toHaveText('for you')
  await expect(rowFor(page, 'approve', TITLE)).toHaveText('for you, as impl-1’s person')
  await expect(section(page, 'decide').getByTestId('needs-quiet')).toHaveText('1 more you may answer, asked of sam.Show')
  await expect(section(page, 'approve').getByTestId('needs-quiet')).toHaveCount(0)
  // On a phone Decide's Show is a 44-pixel target, as Approve's is.
  if (phone) {
    const box = await section(page, 'decide').getByTestId('needs-quiet-show').boundingBox()
    expect(box !== null && box.width >= 44 && box.height >= 44, `Decide's Show is ${box?.width}x${box?.height}`).toBe(true)
  }
  // Decide's Show opens Decisions with the decision asked of sam, not counted.
  await section(page, 'decide').getByTestId('needs-quiet-show').click()
  await expect(page).toHaveURL(/\/\?view=decisions&others=1(&open=[^&]+)?$/)
  await expect(page.getByTestId('filter-others')).toContainText('Asked of someone else, not counted')
  await expect(queueItems(page).filter({ hasText: Q3 })).toHaveCount(1)
  await expect(queueItems(page).filter({ hasText: Q1 })).toHaveCount(0)

  // sam: the decision asked of sam; nothing to approve, one approval waiting on lead.
  await context.clearCookies()
  await context.addCookies([sam.browserCookie(baton.url)])
  await page.goto('/')
  await expect(section(page, 'decide')).toHaveAttribute('data-count', '1')
  await expect(section(page, 'approve')).toHaveAttribute('data-count', '0')
  if (!phone) await expect(page.getByTestId('needs-count')).toHaveText(String(sc.total))
  await expect(rowFor(page, 'decide', Q3)).toHaveText('for you')
  await expect(section(page, 'decide').getByTestId('needs-quiet')).toHaveText('1 more you may answer, asked of lead.Show')
  const approve = section(page, 'approve')
  await expect(approve).toHaveAttribute('data-empty', 'true')
  await expect(approve.getByTestId('needs-quiet')).toHaveText('1 waits on lead.Show')
  await expect(approve.getByTestId('needs-quiet-row')).toHaveCount(0)
  // Approve's Show opens the approval in place, for lead, and the count stays.
  await approve.getByTestId('needs-quiet-show').click()
  await expect(approve.getByTestId('needs-quiet-show')).toHaveAttribute('aria-expanded', 'true')
  const quiet = approve.getByTestId('needs-quiet-row')
  await expect(quiet).toHaveCount(1)
  await expect(quiet).toContainText(TITLE)
  await expect(quiet.getByTestId('needs-row-for')).toHaveText('for lead')
  await expect(approve).toHaveAttribute('data-count', '0')
  if (!phone) await expect(page.getByTestId('needs-count')).toHaveText(String(sc.total))
})
