// The approve bar's buttons (BAT-187): Reject and Approve stand on one row
// at every width, Approve at its right edge, whatever Approve says: beside
// the ticket's name where they fit, else both under it. With nothing ticked
// the bar is one row on a phone.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { claimMove, move, TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { append, key as idemKey, newTicket, summaryVersion } from './support/ticket'

test.use({ demo: false })

const SHOTS = process.env.TODO_SHOTS

/** The bar's boxes: its row, the name, and each button. */
const boxes = (page: Page) =>
  page.evaluate(() => {
    const at = (el: Element) => {
      const { left, right, top, bottom } = el.getBoundingClientRect()
      return { left: Math.round(left), right: Math.round(right), top: Math.round(top), bottom: Math.round(bottom) }
    }
    const name = document.querySelector('[data-testid="review-send-text"]')!
    return { row: at(name.parentElement!), name: at(name), reject: at(document.querySelector('[data-testid="review-reject"]')!), approve: at(document.querySelector('[data-testid="review-approve"]')!) }
  })

test('@webkit Reject and Approve stay together, Approve at the right, at every width', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const impl = (await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim', 'propose'])).session
  const t = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email shows no whole code.' })
  for (const [to, extra] of TO_APPROVAL) {
    if (to === 'in-progress') want(await claimMove(impl, t, to), 200, `${t} to ${to}`)
    else want(await move(impl, t, to, to === 'in-review' ? { ...extra, summary: { expected_version: await summaryVersion(impl, t), status: 'Built; ready for review.' } } : extra), 200, `${t} to ${to}`)
  }
  want(await impl.call('POST', `/v1/tickets/${t}/claim/release`, { idempotency_key: idemKey('release') }), 200, `${t} released`)
  for (const body of ['Hide the code in the plain-text email.', 'Name the sender.', 'Say when the card ends.', 'Link the help page.']) await append(lead.web, t, { type: 'note', body })

  await page.goto(`/t/${t}?review=1`)
  const sheet = page.getByTestId('review-sheet')
  const lines = sheet.getByTestId('to-do-line')
  const approve = sheet.getByTestId('review-approve')
  await expect(lines).toHaveCount(4)
  for (const width of [page.viewportSize()!.width, 320]) {
    await page.setViewportSize({ width, height: page.viewportSize()!.height })
    for (const n of [0, 1, 5]) {
      for (let i = 0; i < 4; i++) await lines.nth(i).setChecked(i < n)
      await sheet.getByTestId('to-do-text').fill(n === 5 ? 'Tell support' : '')
      await expect(approve).toHaveText(n === 0 ? 'Approve' : `Approve, ${n} to do`)
      const b = await boxes(page)
      if (SHOTS) {
        mkdirSync(SHOTS, { recursive: true })
        await page.screenshot({ path: join(SHOTS, `bar-${n}-${width}.png`), animations: 'disabled' })
      }
      const said = `${width} wide, ${n} to do: ${JSON.stringify(b)}`
      expect(b.approve.top, said).toBe(b.reject.top)
      expect(b.approve.right, said).toBe(b.row.right)
      expect(b.reject.left, said).toBeGreaterThanOrEqual(b.row.left)
      expect(b.approve.left - b.reject.right, said).toBe(8)
      if (n === 0 && width > 320) expect(b.name.right, said).toBeLessThanOrEqual(b.reject.left)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
      await expect(approve).toBeInViewport({ ratio: 1 })
    }
  }
})
