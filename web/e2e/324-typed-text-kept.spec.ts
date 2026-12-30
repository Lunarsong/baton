// What a person typed is never lost by a link, Back or a reload (BAT-314):
// every field that takes their own words holds a draft (lib/drafts), so the
// shell asks "Discard your text?" first and the browser asks before a
// reload. Nothing is asked of a text sent or as it was at the start, and
// one ask is up at a time.
import type { Locator, Page } from '@playwright/test'
import { boardReady, card, expect, test } from './support/fixtures'
import { newTicket } from './support/ticket'

const FROM = '/workspaces'

/** Another page of the app by its address, as a link in the app goes there: an entry of its own, so Back returns to FROM. */
async function goInApp(page: Page, url: string) {
  await page.evaluate((u) => {
    const idx = ((window.history.state as { idx?: number } | null)?.idx ?? 0) + 1
    window.history.pushState({ usr: null, key: `t${idx}`, idx }, '', u)
    window.dispatchEvent(new PopStateEvent('popstate', { state: window.history.state }))
  }, url)
}

async function open(page: Page, url: string) {
  await page.goto(FROM)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await goInApp(page, url)
}

/** Whether a reload would get the browser's own prompt. */
const prompts = (page: Page) => page.evaluate(() => !window.dispatchEvent(new Event('beforeunload', { cancelable: true })))
const back = (page: Page) => page.evaluate(() => window.history.back())
const shellAsk = (page: Page) => page.getByTestId('leave-discard')
const home = (page: Page) => page.locator('header a[href="/"]').first()
const path = (page: Page) => new URL(page.url()).pathname
const note = (page: Page) => page.getByTestId('composer-inline').locator('textarea[name="body"]')

async function openAsk(page: Page) {
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-ask').click()
  await expect(page.getByTestId('ask-dialog')).toBeVisible()
}

interface Field {
  name: string
  url: (t: string) => string
  box: (page: Page) => Promise<Locator>
  /** In a dialog, which covers the page's own links. */
  dialog?: true
}

const FIELDS: Field[] = [
  { name: 'a note on a ticket', url: (t) => `/t/${t}`, box: async (p) => note(p) },
  {
    name: 'the summary',
    url: (t) => `/t/${t}`,
    box: async (p) => {
      await p.getByTestId('edit-summary').click()
      return p.getByTestId('summary-editor').locator('textarea').first()
    },
  },
  { name: 'a new ticket', url: () => '/w/PA/new', box: async (p) => p.getByLabel('Title', { exact: true }) },
  { name: 'a decision to raise', url: () => '/w/PA/decide/new', box: async (p) => p.getByLabel('Question', { exact: true }) },
  { name: 'the display name', url: () => '/me', box: async (p) => p.locator('input[name="display_name"]') },
  { name: 'a note in the board’s panel', url: (t) => `/w/PA/board?peek=${t}`, box: async (p) => p.getByTestId('ticket-peek').locator('textarea[name="body"]'), dialog: true },
  {
    name: 'a question from the “+”',
    url: (t) => `/t/${t}`,
    box: async (p) => {
      await openAsk(p)
      return p.getByTestId('ask-dialog').locator('textarea').first()
    },
    dialog: true,
  },
]

test('each field’s text is asked for before a link, Back or a reload leaves it, and only while it is changed @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const t = await newTicket(lead.web, 'Gift card balance', { goal: 'Show the balance.' })
  const ask = shellAsk(page)
  for (const f of FIELDS) {
    await test.step(f.name, async () => {
      await open(page, f.url(t))
      const box = await f.box(page)
      await expect(box).toBeVisible()
      const at = page.url()
      const start = await box.inputValue()
      expect(await prompts(page), 'nothing typed').toBe(false)
      const typed = `${start} Typed, not sent.`.trim()
      await box.fill(typed)
      expect(await prompts(page), 'a reload asks').toBe(true)
      if (!f.dialog) {
        await home(page).click()
        await expect(ask).toBeVisible()
        await ask.getByRole('button', { name: 'Keep editing' }).click()
        await expect(ask).toBeHidden()
        expect(page.url()).toBe(at)
        await expect(box).toHaveValue(typed)
      }
      await back(page)
      await expect(ask).toBeVisible()
      await expect(ask.getByRole('button', { name: 'Keep editing' })).toBeFocused()
      await page.keyboard.press('Escape')
      await expect(ask).toBeHidden()
      await expect.poll(() => page.url()).toBe(at)
      await expect(box).toHaveValue(typed)
      // As it was at the start: nothing to lose.
      await box.fill(start)
      expect(await prompts(page), 'typed back').toBe(false)
      await box.fill(typed)
      await back(page)
      await ask.getByRole('button', { name: 'Discard' }).click()
      await expect.poll(() => path(page)).toBe(FROM)
      await expect(ask).toBeHidden()
      await expect(page.getByRole('dialog')).toHaveCount(0)
      expect(await prompts(page), 'after Discard').toBe(false)
    })
  }
})

test('the board’s panel asks once: Back takes the place of its own ask, and its Discard closes it @webkit', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Gift card receipt line')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await goInApp(page, `/w/PA/board?peek=${t}`)
  const peek = page.getByTestId('ticket-peek')
  const box = peek.locator('textarea[name="body"]')
  await box.fill('Half a note')
  await page.keyboard.press('Escape')
  const own = page.getByTestId('dialog-discard')
  await expect(own).toBeVisible()
  await back(page)
  await expect(shellAsk(page)).toBeVisible()
  await expect(own).toHaveCount(0)
  await shellAsk(page).getByRole('button', { name: 'Keep editing' }).click()
  await expect(own).toHaveCount(0)
  await expect(box).toHaveValue('Half a note')
  await expect(box).toBeFocused()
  // The key at its head is a link to the whole ticket.
  await page.getByTestId('peek-key').click()
  await expect(shellAsk(page)).toBeVisible()
  await shellAsk(page).getByRole('button', { name: 'Discard' }).click()
  await expect.poll(() => path(page)).toBe(`/t/${t}`)
  await expect(note(page)).toHaveValue('')
  expect(await prompts(page)).toBe(false)
})

test('a panel opened from its card: Escape and Discard ask once and close it, the board’s place kept', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Gift card refund line')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await card(page, t).locator('[data-card-link]').first().click()
  const peek = page.getByTestId('ticket-peek')
  await peek.locator('textarea[name="body"]').fill('Half a note')
  await page.keyboard.press('Escape')
  await page.getByTestId('dialog-discard-confirm').click()
  await expect(peek).toHaveCount(0)
  await expect(shellAsk(page)).toBeHidden()
  await expect.poll(() => page.url()).toMatch(/\/w\/PA\/board$/)
  expect(await prompts(page)).toBe(false)
})

test('a sent note holds nothing; text in two fields is held until both are gone; a reload can be stopped', async ({ leadPage: page, lead, browserName }) => {
  const t = await newTicket(lead.web, 'Gift card expiry')
  await open(page, `/t/${t}`)
  await note(page).fill('The balance is shown before tax.')
  await page.getByTestId('composer-inline').getByTestId('composer-add').click()
  // At once, while it is sent, and after.
  expect(await prompts(page)).toBe(false)
  await expect(note(page)).toHaveValue('')
  expect(await prompts(page)).toBe(false)
  // Two fields: a note, and a question from the "+" over it.
  await note(page).fill('Half a note')
  await openAsk(page)
  await page.getByTestId('ask-dialog').locator('textarea').first().fill('Half a question')
  await page.keyboard.press('Escape')
  await page.getByTestId('dialog-discard-confirm').click()
  await expect(page.getByTestId('ask-dialog')).toHaveCount(0)
  await expect(shellAsk(page)).toBeHidden()
  expect(await prompts(page), 'the note is still held').toBe(true)
  await home(page).click()
  await expect(shellAsk(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(note(page)).toHaveValue('Half a note')
  if (browserName !== 'chromium') return
  const asked = page.waitForEvent('dialog')
  const reload = page.reload({ timeout: 5000 }).catch(() => undefined)
  const d = await asked
  expect(d.type()).toBe('beforeunload')
  await d.dismiss()
  await reload
  await expect(note(page)).toHaveValue('Half a note')
})

test('signing out asks first; a session that ends takes the ask away with the page @webkit', async ({ leadPage: page, lead, context }) => {
  const t = await newTicket(lead.web, 'Gift card terms')
  await open(page, `/t/${t}`)
  await note(page).fill('Half a note')
  const ask = shellAsk(page)
  const wide = (page.viewportSize()?.width ?? 1280) >= 700
  await page.locator(`[aria-controls="${wide ? 'appbar-account' : 'appbar-nav'}"]`).click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(ask).toBeVisible()
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(note(page)).toHaveValue('Half a note')
  // The ask is up when the session ends: the sign-in page has none.
  await back(page)
  await expect(ask).toBeVisible()
  await context.clearCookies()
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect.poll(() => path(page), { timeout: 40_000 }).toBe('/login')
  await expect(ask).toBeHidden()
  expect(await prompts(page)).toBe(false)
  await page.locator('input[name="password"], input[type="password"]').first().fill('x')
  expect(await prompts(page)).toBe(false)
})
