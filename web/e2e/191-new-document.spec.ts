// New document (R344; docs/design/blend/doc-edit-b.html): Docs' New document,
// in its head and its empty state, opens a short page: the title and the
// first section, its heading and its text. Create document makes version 1
// through doc.create and opens the document's page. A link opens the whole
// text instead (doc-edit-a.html), carrying what was typed. Cancel asks first
// when anything was typed. Desktop and phone, axe on each page.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'
import { arriveWithHistory, crumbs, leavingAsks } from './support/leaving'
import { savedAs } from './support/saved'
import { settled } from './support/settled'

interface Read {
  version: number
  title: string
  outline: { id: string; heading: string }[]
}

async function whole(web: WebClient, key: string): Promise<{ version: number; title: string; headings: string[]; text: string }> {
  const head = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as Read
  const parts = await Promise.all(head.outline.map(async (o) => (want(await web.call('GET', `/v1/workspaces/PA/docs/${key}?section=${o.id}&version=${head.version}`), 200, 'doc.read section') as { text: string }).text))
  return { version: head.version, title: head.title, headings: head.outline.map((o) => o.heading), text: parts.join('') }
}

async function sideways(page: Page): Promise<boolean> {
  return page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
}

function keyOf(page: Page): string {
  return /\/w\/PA\/docs\/([A-Z][A-Z0-9]*-\d+)$/.exec(new URL(page.url()).pathname)?.[1] ?? ''
}

test('New document from the empty Docs opens a short page, and Create document makes version 1 and opens it', async ({ leadPage: page, lead }) => {
  await page.goto('/w/PA/docs')
  await page.getByTestId('docs-empty').getByRole('link', { name: 'New document' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/new$/)
  await expect(page.getByRole('heading', { level: 1, name: 'New document' })).toBeVisible()
  await expect(page.getByText('Version 1 when you create it')).toBeVisible()
  await expect(page.getByText('Add the next sections on the document’s page.')).toBeVisible()
  await page.getByRole('textbox', { name: 'Title' }).fill('Saved carts: the design')
  await page.getByRole('textbox', { name: 'First section' }).fill('The problem')
  await page.getByRole('textbox', { name: 'Its text' }).fill('A shopper who leaves checkout loses the cart.')
  await settled(page)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await sideways(page)).toBe(false)
  await page.getByRole('button', { name: 'Create document' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/[A-Z][A-Z0-9]*-\d+$/)
  await expect(page.getByRole('heading', { level: 1, name: 'Saved carts: the design' })).toBeVisible()
  await expect(page.getByTestId('doc-saved')).toHaveText(savedAs(page, 1))
  const made = await whole(lead.web, keyOf(page))
  expect(made).toMatchObject({ version: 1, title: 'Saved carts: the design', headings: ['The problem'] })
  expect(made.text).toBe('## The problem\n\nA shopper who leaves checkout loses the cart.\n')
})

test('Cancel asks first when anything was typed, and the whole text instead carries it over', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: '## The problem\n\nA guest has no account.\n' }), 201, 'doc.create')
  await page.goto('/w/PA/docs')
  await page.getByTestId('docs-page').getByRole('link', { name: 'New document' }).first().click()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/new$/)
  // Nothing typed: Cancel goes back at once.
  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)

  await page.goto('/w/PA/docs/new')
  await page.getByRole('textbox', { name: 'Title' }).fill('Saved carts: the design')
  await page.getByRole('textbox', { name: 'First section' }).fill('The problem')
  // The ask draws buttons of its own, not Create document restyled, whose
  // blue would fade out under Keep editing's words for 120 ms.
  const create = await page.getByTestId('doc-new-create').elementHandle()
  await page.getByRole('button', { name: 'Cancel' }).click()
  const ask = page.getByRole('alertdialog', { name: 'Discard your text?' })
  await expect(ask.getByRole('button', { name: 'Keep editing' })).toBeFocused()
  expect(await create!.evaluate((n) => n.isConnected)).toBe(false)
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue('Saved carts: the design')

  // The link is a 32-pixel target with a mouse and 44 on a phone, as the house's link buttons.
  const instead = page.getByRole('link', { name: 'Write or paste the whole text instead' })
  expect((await instead.boundingBox())!.height).toBeGreaterThanOrEqual((page.viewportSize()?.width ?? 0) < 700 ? 44 : 32)
  await instead.click()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/new\/whole$/)
  await expect(page.getByRole('heading', { level: 1, name: 'New document' })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue('Saved carts: the design')
  const text = page.getByRole('textbox', { name: 'Text' })
  await expect(text).toHaveValue('## The problem\n')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  expect(await sideways(page)).toBe(false)
  await text.fill('## The problem\n\nA shopper loses the cart.\n\n## Building it\n\nPA-51 keeps the cart.\n')
  await page.getByRole('button', { name: 'Create document' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/[A-Z][A-Z0-9]*-\d+$/)
  const made = await whole(lead.web, keyOf(page))
  expect(made).toMatchObject({ version: 1, title: 'Saved carts: the design', headings: ['The problem', 'Building it'] })
})

// Back has moved the address, and the page puts it back while it asks: Discard pressed before that is done leaves all the same.
test('Discard pressed the moment it is asked leaves New document @webkit', async ({ leadPage: page }) => {
  await arriveWithHistory(page, () => page.getByTestId('docs-page').getByRole('link', { name: 'New document' }).first().click(), /\/w\/PA\/docs\/new$/)
  await page.getByRole('textbox', { name: 'Title' }).fill('Typed, not created')
  await page.getByTestId('leave-discard').evaluate((d: HTMLDialogElement) => {
    new MutationObserver(() => d.open && Array.from(d.querySelectorAll('button')).find((b) => b.textContent === 'Discard')!.click()).observe(d, { attributes: true })
    setTimeout(() => history.back(), 0)
  })
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)
  await expect(page.getByTestId('docs-page')).toBeVisible()
  await expect(page.getByTestId('leave-discard')).toBeHidden()
})

// A second Back before the page has put its address back: it asks on the page typed in, and Discard goes one page back.
test('Back pressed twice at once asks on New document, and Discard leaves it for the page before @desktop @webkit', async ({ leadPage: page }) => {
  const nav = page.getByRole('navigation', { name: 'Main' })
  const reach = async () => {
    await nav.getByRole('link', { name: 'Board', exact: true }).click()
    await nav.getByRole('link', { name: 'Docs', exact: true }).click()
    await page.getByTestId('docs-page').getByRole('link', { name: 'New document' }).first().click()
  }
  await arriveWithHistory(page, reach, /\/w\/PA\/docs\/new$/)
  await page.getByRole('textbox', { name: 'Title' }).fill('Typed, not created')
  const ask = page.getByTestId('leave-discard')
  // Both at once, then the second as it asks: Chromium and WebKit each drop another of the moves.
  await page.evaluate(() => void setTimeout(() => (history.back(), history.back()), 0))
  await expect(ask).toBeVisible()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/new$/)
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(ask).toBeHidden()
  await ask.evaluate((d: HTMLDialogElement) => {
    const asked = new MutationObserver(() => {
      asked.disconnect()
      history.back()
    })
    asked.observe(d, { attributes: true })
    setTimeout(() => history.back(), 0)
  })
  await expect(ask).toBeVisible()
  await expect(page).toHaveURL(/\/w\/PA\/docs\/new$/)
  await ask.getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)
  await expect(page.getByTestId('docs-page')).toBeVisible()
})

// The browser tells of a close a frame later: a link pressed before that asks anew, and its Discard follows it.
test('a link pressed the moment Keep editing closes the ask is followed on Discard @webkit', async ({ leadPage: page }) => {
  await arriveWithHistory(page, () => page.getByTestId('docs-page').getByRole('link', { name: 'New document' }).first().click(), /\/w\/PA\/docs\/new$/)
  await page.getByRole('textbox', { name: 'Title' }).fill('Typed, not created')
  const link = crumbs(page).getByRole('link', { name: 'Docs', exact: true })
  const ask = page.getByTestId('leave-discard')
  await link.click()
  await expect(ask).toBeVisible()
  await link.evaluate(async (a: HTMLElement) => {
    const d = document.querySelector('[data-testid="leave-discard"]')!
    const told = new Promise((r) => d.addEventListener('close', r, { once: true }))
    Array.from(d.querySelectorAll('button')).find((b) => b.textContent === 'Keep editing')!.click()
    a.click()
    await told
  })
  await expect(ask).toBeVisible()
  await ask.getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/docs$/)
  await expect(page.getByTestId('docs-page')).toBeVisible()
})

test('leaving New document after typing asks first, by a link, Back, Forward, a reload or closing the tab', async ({ leadPage: page }) => {
  await arriveWithHistory(page, () => page.getByTestId('docs-page').getByRole('link', { name: 'New document' }).first().click(), /\/w\/PA\/docs\/new$/)
  const title = page.getByRole('textbox', { name: 'Title' })
  await title.fill('Typed, not created')
  await leavingAsks(page, title, 'Typed, not created', /\/w\/PA\/docs$/)
})
