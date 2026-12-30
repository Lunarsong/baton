// The approve bar's buttons (BAT-187): Reject and Approve stand on one row
// at every width, Approve at its right edge, whatever Approve says: beside
// the ticket's name where they fit with the most asks, else both under it.
// No tick and no letter moves a line, the field, the name or a button, so a
// quick second tap lands on what the first one did. With nothing of the
// approver's the bar is one row on a phone.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { claimMove, move, TO_APPROVAL } from './support/decision'
import { expect, test } from './support/fixtures'
import { append, key as idemKey, newTicket, summaryVersion } from './support/ticket'

test.use({ demo: false })

const SHOTS = process.env.TODO_SHOTS

/** The bar's boxes: its row, the name, each button, each line and the field. */
const boxes = (page: Page) =>
  page.evaluate(() => {
    const at = (el: Element) => {
      const { left, right, top, bottom } = el.getBoundingClientRect()
      return { left: Math.round(left), right: Math.round(right), top: Math.round(top), bottom: Math.round(bottom) }
    }
    const of = (id: string) => document.querySelector(`[data-testid="${id}"]`)
    const name = of('review-send-text')!
    const field = of('to-do-text')
    return {
      row: at(name.parentElement!),
      name: at(name),
      reject: at(of('review-reject')!),
      approve: at(of('review-approve')!),
      lines: Array.from(document.querySelectorAll('[data-testid="to-do-line"]'), (x) => at(x.closest('li')!)),
      field: field && at(field),
    }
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
  const text = sheet.getByTestId('to-do-text')
  const height = page.viewportSize()!.height
  for (const width of new Set([page.viewportSize()!.width, 390, 320])) {
    await page.setViewportSize({ width, height })
    const first = await boxes(page)
    expect(first.lines).toHaveLength(4)
    for (const n of [0, 1, 2, 3, 4, 5]) {
      if (n > 0 && n < 5) await lines.nth(n - 1).check()
      if (n === 5) await text.pressSequentially('Tell')
      await expect(approve).toHaveText(n === 0 ? 'Approve' : `Approve, ${n} to do`)
      const b = await boxes(page)
      if (SHOTS && [0, 1, 5].includes(n)) {
        mkdirSync(SHOTS, { recursive: true })
        await page.screenshot({ path: join(SHOTS, `bar-${n}-${width}.png`), animations: 'disabled' })
      }
      const said = `${width} wide, ${n} to do: ${JSON.stringify(b)}`
      expect(b, said).toEqual(first)
      expect(b.approve.top, said).toBe(b.reject.top)
      expect(b.approve.right, said).toBe(b.row.right)
      expect(b.reject.left, said).toBeGreaterThanOrEqual(b.row.left)
      expect(b.approve.left - b.reject.right, said).toBe(8)
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
      await expect(approve).toBeInViewport({ ratio: 1 })
    }
    await text.fill('')
    for (let i = 0; i < 4; i++) await lines.nth(i).uncheck()
    // Two quick taps in one place tick a line and take the tick back.
    const at = (await lines.nth(2).boundingBox())!
    for (const on of [true, false]) {
      await page.mouse.click(at.x + at.width / 2, at.y + at.height / 2)
      for (let i = 0; i < 4; i++) await expect(lines.nth(i)).toBeChecked({ checked: on && i === 2 })
    }
  }
})

test('with nothing of theirs the bar is one row on a phone, Approve no wider than its word', async ({ lead, leadPage: page }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const t = await newTicket(lead.web, 'Gift card codes in the order email', { goal: 'The order email shows no whole code.' })
  for (const [to, extra] of TO_APPROVAL) if (to !== 'in-progress') want(await move(lead.web, t, to, extra), 200, `${t} to ${to}`)
  await page.goto(`/t/${t}?review=1`)
  const sheet = page.getByTestId('review-sheet')
  await expect(sheet.getByTestId('to-do-open')).toBeVisible()
  await page.setViewportSize({ width: 390, height: page.viewportSize()!.height })
  const oneRow = async () => {
    const b = await boxes(page)
    return b.name.right <= b.reject.left && b.name.bottom > b.reject.top
  }
  await expect.poll(oneRow).toBe(true)
  const quiet = await boxes(page)
  // The field open, there is room for "Approve, 1 to do" before a letter is typed.
  await sheet.getByTestId('to-do-open').click()
  const opened = await boxes(page)
  expect(opened.approve.right - opened.approve.left).toBeGreaterThan(quiet.approve.right - quiet.approve.left)
  await sheet.getByTestId('to-do-text').pressSequentially('Tell')
  await expect(sheet.getByTestId('review-approve')).toHaveText('Approve, 1 to do')
  expect(await boxes(page)).toEqual(opened)
  await sheet.getByTestId('to-do-text').fill('')
  expect(await boxes(page)).toEqual(opened)
})
