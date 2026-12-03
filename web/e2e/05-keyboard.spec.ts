// Playwright test 5 (plan section 9): keyboard only: j, k, m, Enter, the
// dialog, Esc; with h and l, ? and g b (C5's keys and the plan's additions).
import type { Page } from '@playwright/test'
import { boardReady, column, expect, test } from './support/fixtures'
import { goalTicket, toApproval } from './support/needs'

const focusedCard = (page: Page) => page.evaluate(() => (document.activeElement as HTMLElement | null)?.dataset?.cardLink ?? null)

test.describe('@desktop', () => {
  test('moves through the board and moves a card with the keyboard alone', async ({ leadPage: page, lead }) => {
    const board = (await lead.web.call('GET', '/v1/workspaces/PA/board')).body
    const keys = (st: string): string[] => board.columns.find((c: { state: string }) => c.state === st).cards.map((c: { key: string }) => c.key)
    const backlog = keys('backlog')
    const ready = keys('ready')
    expect(backlog.length).toBeGreaterThanOrEqual(2)
    expect(ready.length).toBeGreaterThanOrEqual(1)

    await page.goto('/w/PA/board')
    await boardReady(page)
    // The first card has focus once the board is usable.
    await expect.poll(() => focusedCard(page)).toBe(backlog[0])

    // j and k within a column; l and h between columns.
    await page.keyboard.press('j')
    await expect.poll(() => focusedCard(page)).toBe(backlog[1])
    await page.keyboard.press('k')
    await expect.poll(() => focusedCard(page)).toBe(backlog[0])
    await page.keyboard.press('l')
    await expect.poll(() => focusedCard(page)).toBe(ready[0])
    await page.keyboard.press('h')
    await expect.poll(() => focusedCard(page)).toBe(backlog[0])

    // ? opens the help, Esc closes it.
    await page.keyboard.press('?')
    const help = page.getByRole('dialog', { name: 'Keyboard shortcuts' })
    await expect(help).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(help).toBeHidden()

    // m opens the move picker for the focused card; Esc closes it and focus comes back.
    await page.keyboard.press('m')
    const picker = page.getByRole('dialog', { name: `Move ${backlog[0]}` })
    await expect(picker).toBeVisible()
    await expect(picker).toContainText('Now in backlog.')
    await page.keyboard.press('Escape')
    await expect(picker).toBeHidden()
    await expect.poll(() => focusedCard(page)).toBe(backlog[0])

    // m again, then pick with the keys: the first target is ready.
    await page.keyboard.press('m')
    await expect(picker).toBeVisible()
    await expect(picker.getByRole('button', { name: /Move to ready/ })).toBeFocused()
    await page.keyboard.press('j')
    await expect(picker.getByRole('button', { name: /Move to Won't fix/ })).toBeFocused()
    await page.keyboard.press('k')
    await page.keyboard.press('Enter')
    await expect(picker).toBeHidden()
    await expect(column(page, 'ready').locator(`[data-key="${backlog[0]}"]`)).toBeVisible()
    expect((await lead.web.call('GET', `/v1/tickets/${backlog[0]}`)).body.ticket.state).toBe('ready')
    // Focus follows the moved card to its new column, not the page's body.
    await expect.poll(() => focusedCard(page)).toBe(backlog[0])

    // Enter opens the focused card in place (the owner's report F2), its
    // key opens the full page, and g b comes back to the board.
    await page.locator(`[data-card-link="${backlog[1]}"]`).focus()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL(new RegExp(`/w/PA/board\\?peek=${backlog[1]}$`))
    await page.getByTestId('ticket-peek').getByTestId('peek-key').click()
    await expect(page).toHaveURL(new RegExp(`/t/${backlog[1]}$`))
    await expect(page.getByTestId('ticket-page')).toBeVisible()
    await page.keyboard.press('g')
    await page.keyboard.press('b')
    await expect(page).toHaveURL(/\/w\/PA\/board$/)

    // On the ticket page m opens the same picker, with the server's targets.
    await page.goto(`/t/${backlog[1]}`)
    await expect(page.getByTestId('ticket-state')).toContainText('backlog')
    await page.keyboard.press('m')
    await expect(page.getByRole('dialog', { name: `Move ${backlog[1]}` })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog', { name: `Move ${backlog[1]}` })).toBeHidden()

    // Shortcuts are suspended while a text field has focus. Edit details is
    // itself a dialog (round 2, R2-30): the keys open no other.
    await page.getByTestId('edit-ticket').click()
    const title = page.getByTestId('edit-form').getByLabel('Title')
    await title.click()
    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type('Docs: keys j k m c')
    await expect(page.getByRole('dialog')).toHaveCount(1)
    await expect(page.getByRole('dialog', { name: `Edit ${backlog[1]}` })).toBeVisible()
    await expect(page).toHaveURL(new RegExp(`/t/${backlog[1]}$`))
    await expect(title).toHaveValue('Docs: keys j k m c')
  })

  // BAT-23 (R154): under CPU load the board's refresh could be drawn after
  // the frame that checked focus, which then found it on the card's old
  // link and left it there to fall to the page's body. Chromium's CPU
  // throttling reproduces the load: each keyboard move must still end with
  // focus on the moved card, in its new column.
  test('focus follows a card moved with the keyboard to its new column under CPU load', async ({ leadPage: page, lead }) => {
    test.setTimeout(300_000)
    const rates = [12, 20]
    const perRate = 8
    // A board of some 50 cards, as a working one holds: its redraw is what races.
    const keys: string[] = []
    for (let i = 0; i < 40; i++) keys.push(await goalTicket(lead.web, `Focus under load ${i + 1}`))
    await page.goto('/w/PA/board')
    await boardReady(page)
    const cdp = await page.context().newCDPSession(page)
    const lost: { rate: number; key: string; focus: string | null }[] = []
    let k = 0
    try {
      for (const rate of rates) {
        await cdp.send('Emulation.setCPUThrottlingRate', { rate })
        for (let i = 0; i < perRate; i++, k++) {
          const key = keys[k]
          const link = page.locator(`[data-card-link="${key}"]`)
          await link.scrollIntoViewIfNeeded()
          await link.focus()
          await page.keyboard.press('m')
          const picker = page.getByRole('dialog', { name: `Move ${key}` })
          await expect(picker.getByRole('button', { name: /Move to ready/ })).toBeFocused({ timeout: 30_000 })
          await page.keyboard.press('Enter')
          await expect(picker).toBeHidden({ timeout: 30_000 })
          await expect(column(page, 'ready').locator(`[data-key="${key}"]`)).toBeVisible({ timeout: 30_000 })
          const focus = await expect
            .poll(() => focusedCard(page), { timeout: 10_000 })
            .toBe(key)
            .then(() => key)
            .catch(async () => (await focusedCard(page)) ?? (await page.evaluate(() => document.activeElement?.tagName ?? null)))
          if (focus !== key) lost.push({ rate, key, focus })
        }
      }
    } finally {
      await cdp.send('Emulation.setCPUThrottlingRate', { rate: 1 })
    }
    expect(lost, 'moves after which focus was not on the moved card').toEqual([])
  })

  // BAT-23 on the review path (review round 3, S1): an approval goes through
  // the review step, a sheet over the board. Its Approve redraws the card in
  // approved under the sheet, so what opened the sheet (the card's old link,
  // or its For you chip) is gone when Escape closes it: focus must still
  // land on the card, in its new column, whatever the load.
  test('focus follows a card approved through the review step, by m and by its chip, to its new column under CPU load', async ({ leadPage: page, lead }) => {
    test.setTimeout(600_000)
    const rates = [1, 12, 20]
    const ways = ['m', 'chip', 'm', 'chip'] as const
    const keys: string[] = []
    for (let i = 0; i < rates.length * ways.length; i++) {
      const k = await goalTicket(lead.web, `Approve under load ${i + 1}`)
      await toApproval(lead.web, k)
      keys.push(k)
    }
    // Some 50 cards in all, as a working board holds: its redraw is what races.
    for (let i = 0; i < 24; i++) await goalTicket(lead.web, `Beside the approvals ${i + 1}`)
    await page.goto('/w/PA/board')
    await boardReady(page)
    const cdp = await page.context().newCDPSession(page)
    const sheet = page.getByTestId('review-sheet')
    const lost: { rate: number; way: string; key: string; focus: string | null }[] = []
    let k = 0
    try {
      for (const rate of rates) {
        await cdp.send('Emulation.setCPUThrottlingRate', { rate })
        for (const way of ways) {
          const key = keys[k++]
          const link = page.locator(`[data-card-link="${key}"]`)
          await link.scrollIntoViewIfNeeded()
          if (way === 'm') {
            await link.focus()
            await page.keyboard.press('m')
            const picker = page.getByRole('dialog', { name: `Move ${key}` })
            // The picker lists and focuses Approve first; it opens the review step.
            await expect(picker.locator('[data-item="approved"]')).toBeFocused({ timeout: 30_000 })
            await page.keyboard.press('Enter')
          } else {
            await page.locator(`[data-testid="card"][data-key="${key}"]`).getByTestId('for-you').focus()
            await page.keyboard.press('Enter')
          }
          await expect(sheet.getByTestId('review-approve')).toBeVisible({ timeout: 30_000 })
          await sheet.getByTestId('review-approve').focus()
          await page.keyboard.press('Enter')
          await expect(sheet.getByTestId('review-done')).toBeVisible({ timeout: 30_000 })
          await expect(column(page, 'approved').locator(`[data-key="${key}"]`)).toHaveCount(1, { timeout: 30_000 })
          await page.keyboard.press('Escape')
          await expect(sheet).toHaveCount(0, { timeout: 30_000 })
          const focus = await expect
            .poll(() => focusedCard(page), { timeout: 10_000 })
            .toBe(key)
            .then(() => key)
            .catch(async () => (await focusedCard(page)) ?? (await page.evaluate(() => document.activeElement?.tagName ?? null)))
          if (focus !== key) lost.push({ rate, way, key, focus })
        }
      }
    } finally {
      await cdp.send('Emulation.setCPUThrottlingRate', { rate: 1 })
    }
    expect(lost, 'approvals after which focus was not on the approved card').toEqual([])
  })
})
