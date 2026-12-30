// Playwright test p39 (BAT-312): a text file an agent names on a decision
// opens in place, from the context's citation, a bare id and the evidence:
// a Markdown file drawn as an entry's text is, a log as its characters.
// Escape, and on a phone Back, close it where the person was, a chosen
// option and a half-written comment as they were. The ticket's attachments
// open it too.
import AxeBuilder from '@axe-core/playwright'
import { agentOn, want, type BearerClient } from './support/api'
import { commentBox, raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { shot } from './support/shots'
import { newTicket, openTicket, scrollsSideways, setLook } from './support/ticket'

const PLAN = '# Rollout plan\n\nThree steps, each a day apart.\n\n1. Turn it on for the shop’s own staff.\n2. Turn it on for one shopper in ten.\n3. Turn it on for everyone.\n\n## What we watch\n\n| Number | Stops the rollout at |\n| --- | --- |\n| Failed payments | 2 in 100 |\n| Slow receipts | 5 in 100 |\n\n<b>Not bold</b> and [no link](javascript:alert(1)).\n'
const LOG = Array.from({ length: 200 }, (_, i) => `10:${String(i % 60).padStart(2, '0')} order ${i + 1} paid`).join('\n')

const upload = async (c: BearerClient, ticket: string, name: string, text: string): Promise<string> =>
  want(await c.upload(ticket, { name, bytes: Buffer.from(text), type: 'text/plain' }), 201, `attachment.upload ${name}`).attachment.id

test('a text file named on a decision opens in place and closes back to a half-written answer @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const phone = test.info().project.name === 'phone'
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const t = await newTicket(lead.web, 'Turn on the new receipt')
  const before = await raise(impl.session, { question: 'Is the receipt one page?', context: 'It was two.', options: [{ key: 'A', label: 'One page' }, { key: 'B', label: 'Two pages' }], about: [t] })
  const plan = await upload(impl.session, t, 'rollout-plan.md', `${PLAN}\n${before.key} says how long it is.\n`)
  const log = await upload(impl.session, t, 'orders.log', LOG)
  const d = await raise(impl.session, {
    question: 'Do we roll the new receipt out in three steps?',
    context: `The plan is ![the rollout plan](attachment:${plan}), and yesterday’s orders are in ${log}.`,
    options: [
      { key: 'A', label: 'Three steps', explanation: 'A day apart.' },
      { key: 'B', label: 'All at once', explanation: 'On Monday.' },
    ],
    about: [t],
  })
  await setLook(lead, 'light', { page, path: `/d/${d.key}` })
  const card = page.getByTestId('decision-card')
  await expect(card.getByTestId('card-context').locator('img')).toHaveCount(0)
  await card.getByTestId('option').filter({ hasText: 'Three steps' }).click()
  const comment = await commentBox(card)
  await comment.fill('Only if the first step')

  const viewer = page.getByTestId('text-viewer')
  const chip = card.getByRole('button', { name: 'the rollout plan', exact: true })
  for (const look of ['light', 'dark'] as const) {
    // The look's own switch, so the half-written answer is not reloaded away.
    await page.evaluate((x) => (document.documentElement.dataset.theme = x), look)
    await chip.click()
    await expect(viewer.getByRole('heading', { name: 'Rollout plan', exact: true })).toBeVisible()
    await expect(viewer.locator('table')).toBeVisible()
    await expect(viewer.getByText('<b>Not bold</b>')).toBeVisible()
    await expect(viewer.getByTestId('text-sheet').locator('a')).toHaveCount(0)
    expect(await scrollsSideways(page)).toBe(false)
    const r = await new AxeBuilder({ page }).include('[data-testid="text-viewer"]').analyze()
    expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])
    await shot(page, `text-${test.info().project.name}-${look}`)
    if (phone) await viewer.getByRole('button', { name: `Back to ${d.key}` }).click()
    else await page.keyboard.press('Escape')
    await expect(viewer).toHaveCount(0)
    await expect(chip).toBeFocused()
    await expect(comment).toHaveValue('Only if the first step')
    await expect(card.getByTestId('option').filter({ hasText: 'Three steps' })).toHaveAttribute('data-chosen', '')
  }

  // A decision's key in the file opens over it, and Escape closes it alone.
  await chip.click()
  const peek = page.getByTestId('decision-peek')
  await viewer.getByRole('button', { name: before.key }).click()
  await expect(peek).toContainText('Is the receipt one page?')
  await peek.getByRole('button', { name: 'Close' }).click()
  await viewer.getByRole('button', { name: before.key }).click()
  await expect(peek).toContainText('Is the receipt one page?')
  await page.keyboard.press('Escape')
  await expect(peek).toHaveCount(0)
  await expect(viewer).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)

  // A log keeps its lines. The keys that send an answer send none from the viewer.
  await card.getByRole('button', { name: 'orders.log' }).click()
  await expect(viewer.locator('pre')).toContainText('10:19 order 200 paid')
  await page.keyboard.press('ControlOrMeta+Enter')
  await page.keyboard.press('Escape')
  await expect(page.getByTestId('undo')).toHaveCount(0)
  await expect(comment).toHaveValue('Only if the first step')
  await expect(viewer).toHaveCount(0)
})

test('a text file opens from a decision’s evidence and from the ticket’s attachments', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const t = await newTicket(lead.web, 'Turn on the new receipt')
  const plan = await upload(impl.session, t, 'rollout-plan.md', PLAN)
  const r = want(
    await impl.session.call('POST', '/v1/workspaces/PA/decisions', {
      question: 'Do we roll the new receipt out in three steps?',
      kind: 'scope',
      addressee: 'lead',
      idempotency_key: `p39-${Date.now()}`,
      options: [{ key: 'A', label: 'Three steps' }, { key: 'B', label: 'All at once' }],
      recommendation: { option: 'A', reason: 'Safer.' },
      fields: { context: 'The plan says when each step starts.', about: [t], evidence: [{ attachment: plan }] },
    }),
    201,
    'decision.raise',
  )
  const viewer = page.getByTestId('text-viewer')
  await page.goto(`/d/${r.decision.key}`)
  await page.getByTestId('evidence').locator('button[data-text-file]').click()
  await expect(viewer.getByRole('heading', { name: 'What we watch' })).toBeVisible()
  await page.keyboard.press('Escape')

  await openTicket(page, t)
  await page.getByRole('button', { name: 'Open rollout-plan.md' }).click()
  await expect(viewer.getByRole('heading', { name: 'What we watch' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
})
