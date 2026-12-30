// Search on every page (BAT-296, D136 A): a box in the top bar, a magnifier
// where the bar is narrow. It, / and Cmd or Ctrl+K open the search over the
// page you are on; closing it leaves the page, its text and its focus as they
// were, with the last words there when it opens again. Nothing of it loads or
// is asked of the server before it is opened.
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page, Request } from '@playwright/test'
import { append, newTicket, openTicket, setLook } from './support/ticket'
import { want, type WebClient } from './support/api'
import { raise } from './support/decision'
import { boardReady, expect, test } from './support/fixtures'
import { rewrite } from './support/rewrite'

const box = (page: Page) => page.getByTestId('search')
const field = (page: Page) => page.getByTestId('search-field')
const rows = (page: Page) => page.getByTestId('search-row')
const row = (page: Page, key: string) => page.locator(`[data-testid="search-row"][data-key="${key}"]`)
const button = (page: Page) => page.getByTestId('bar-search')

/** Three tickets with one word: in a title, in a goal, and in a note. */
async function world(c: WebClient) {
  const title = await newTicket(c, 'Periwinkle labels print twice', { goal: 'Each parcel gets one label.' })
  const goal = await newTicket(c, 'Old price list is still online', { goal: 'Take the list down, or colour it periwinkle again each night.' })
  const note = await newTicket(c, 'Nightly stock count is one day behind', { goal: 'The count shows the day that has just ended.' })
  await append(c, note, { type: 'note', body: 'The periwinkle run starts before the stock count ends, so the last day is missing.' })
  return { title, goal, note }
}

/** What the page asks for that belongs to the search: its requests, and its rows' code. */
function asked(page: Page) {
  const seen: string[] = []
  page.on('request', (r: Request) => {
    const p = new URL(r.url()).pathname
    if (p === '/v1/search' || /SearchResults/.test(p)) seen.push(p)
  })
  return seen
}

/** Opens the search from a text field with Mod+K: where the field makes a link of it, the second press takes the link back and opens it. */
async function searchFrom(page: Page, text: Locator, linked: boolean) {
  const was = await text.inputValue()
  await page.keyboard.press('ControlOrMeta+k')
  if (linked) {
    await expect(text).not.toHaveValue(was)
    await expect(box(page)).toHaveCount(0)
    await page.keyboard.press('ControlOrMeta+k')
  }
  await expect(field(page)).toBeFocused()
  await expect(text).toHaveValue(was)
}

/** WebKit runs its one project at 1,280: its phone is the same page made narrow. */
const widths = (project: string) => (project === 'webkit' ? [1280, 390] : [undefined])

test('opens by its box, / and Mod+K over the page, keeps the words, and gives the focus back; nothing of it loads before @webkit', async ({ leadPage: page, lead }, info) => {
  const w = await world(lead.web)
  const seen = asked(page)
  for (const width of widths(info.project.name)) {
    if (width) await page.setViewportSize({ width, height: 800 })
    seen.length = 0
    await page.goto('/w/PA/board')
    await boardReady(page)
    await expect(button(page)).toBeVisible()
    await expect(box(page)).toHaveCount(0)
    expect(seen, 'nothing of the search before it is opened').toEqual([])

    await button(page).click()
    await expect(field(page)).toBeFocused()
    await expect(field(page)).toHaveAccessibleName('Search')
    await expect(box(page)).toContainText('Type a word you remember.')
    await page.keyboard.type('periw')
    await expect(rows(page)).toHaveCount(3)
    // A match in the title comes first, and is the row Enter opens.
    await expect(rows(page).first()).toHaveAttribute('data-key', w.title)
    await expect(rows(page).first()).toHaveAttribute('aria-selected', 'true')
    await expect(rows(page).first().locator('mark')).toHaveText('Periw')
    await expect(row(page, w.note)).toContainText('Your note, ')
    await expect(row(page, w.goal)).toContainText('Goal: ')
    // Its title has the word, so its line says what it is for.
    await expect(row(page, w.title)).toContainText('Goal: Each parcel gets one label.')
    await expect(page.getByTestId('search-count')).toHaveText('3 tickets, a match in the title first, then the newest')
    const url = page.url()

    // Escape closes it at once, its words still in the field, and the page is where it was.
    await page.keyboard.press('Escape')
    await expect(box(page)).toHaveCount(0)
    await expect(button(page)).toBeFocused()
    expect(page.url()).toBe(url)

    // The words are there again, chosen, so new ones take their place.
    await page.keyboard.press('/')
    await expect(field(page)).toHaveValue('periw')
    await expect(rows(page)).toHaveCount(3)
    expect(await field(page).evaluate((f: HTMLInputElement) => [f.selectionStart, f.selectionEnd])).toEqual([0, 5])
    // / is a letter of the words here.
    await page.keyboard.type('a/b')
    await expect(field(page)).toHaveValue('a/b')
    await page.keyboard.press('Escape')
    await expect(box(page)).toHaveCount(0)

    // Mod+K opens it, and pressed again closes it.
    await page.keyboard.press('ControlOrMeta+k')
    await expect(field(page)).toBeFocused()
    await page.keyboard.press('ControlOrMeta+k')
    await expect(box(page)).toHaveCount(0)
    await expect(button(page)).toBeFocused()
  }
})

test('by keyboard alone: arrows choose, Enter opens the ticket, Mod+Enter a new tab, and a key typed whole its page, a decision’s too @webkit', async ({ leadPage: page, lead, context }) => {
  const w = await world(lead.web)
  const d = (await raise(lead.web)).key
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.keyboard.press('/')
  await page.keyboard.type('periwinkle')
  await expect(rows(page)).toHaveCount(3)
  const chosen = async (i: number) => {
    await expect(rows(page).nth(i)).toHaveAttribute('aria-selected', 'true')
    await expect(field(page)).toHaveAttribute('aria-activedescendant', (await rows(page).nth(i).getAttribute('id'))!)
    await expect(box(page).locator('[aria-selected="true"]')).toHaveCount(1)
    await expect(field(page)).toBeFocused()
  }
  await chosen(0)
  await page.keyboard.press('ArrowDown')
  await chosen(1)
  await page.keyboard.press('ArrowUp')
  await page.keyboard.press('ArrowUp')
  await chosen(2)
  const key = (await rows(page).nth(2).getAttribute('data-key'))!

  // In a new tab, the search stays as it is.
  const [tab] = await Promise.all([context.waitForEvent('page'), page.keyboard.press('ControlOrMeta+Enter')])
  await expect(tab).toHaveURL(new RegExp(`/t/${key}(#entry-.+)?$`))
  await tab.close()
  await expect(rows(page)).toHaveCount(3)
  await expect(page).toHaveURL(/\/w\/PA\/board$/)

  // Here, it closes, and the focus is on the new page.
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/t/${key}(#entry-.+)?$`))
  await expect(box(page)).toHaveCount(0)
  await expect(page.getByTestId('top-screen')).toBeVisible()

  // A decision's key, in small letters: its row is there at once, without the server.
  await page.keyboard.press('/')
  await page.keyboard.type(d.toLowerCase())
  await expect(rows(page).first()).toHaveText(`Open ${d}`)
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/d/${d}$`))
  await expect(box(page)).toHaveCount(0)
  // A ticket's, with its title.
  await page.keyboard.press('/')
  await page.keyboard.type(w.goal)
  await expect(rows(page).first()).toContainText('Old price list is still online')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(new RegExp(`/t/${w.goal}$`))
})

test('from a text field and over the board’s peek: the text stays, and a row that leads away asks first @webkit', async ({ leadPage: page, lead }, info) => {
  const w = await world(lead.web)
  for (const width of widths(info.project.name)) {
    if (width) await page.setViewportSize({ width, height: 800 })
    await openTicket(page, w.note)
    const note = page.getByTestId('composer-inline').locator('textarea[name="body"]')
    await note.click()
    await page.keyboard.type('Half a note/')
    // A single key is a letter there; Mod+K opens the search over it.
    await expect(box(page)).toHaveCount(0)
    await searchFrom(page, note, true)
    await page.keyboard.press('Escape')
    await expect(note).toBeFocused()
    await expect(note).toHaveValue('Half a note/')

    // A row leads away: the page asks, and Keep editing keeps the text and the words.
    await searchFrom(page, note, true)
    await field(page).fill('periwinkle')
    await expect(rows(page)).toHaveCount(3)
    await page.keyboard.press('Enter')
    const leave = page.getByTestId('leave-discard')
    await expect(leave.getByRole('button', { name: 'Keep editing' })).toBeFocused()
    // The combination does nothing while it asks.
    await page.keyboard.press('ControlOrMeta+k')
    await leave.getByRole('button', { name: 'Keep editing' }).click()
    await expect(leave).toBeHidden()
    await expect(field(page)).toBeFocused()
    await expect(field(page)).toHaveValue('periwinkle')
    await page.keyboard.press('Escape')
    await expect(note).toHaveValue('Half a note/')
    await expect(note).toBeFocused()
    await expect(page).toHaveURL(new RegExp(`/t/${w.note}$`))

    // Discard goes to the row's page.
    await searchFrom(page, note, true)
    await expect(rows(page)).toHaveCount(3)
    await row(page, w.title).click()
    await leave.getByRole('button', { name: 'Discard' }).click()
    await expect(page).toHaveURL(new RegExp(`/t/${w.title}$`))
    await expect(box(page)).toHaveCount(0)
    await expect(leave).toBeHidden()

    // The ticket's summary being edited is a text too.
    await expect(page.getByTestId('summary')).toBeVisible()
    await page.keyboard.press('e')
    const goal = page.getByTestId('summary-editor').getByLabel('Goal')
    await goal.fill('Each parcel gets one label, printed once.')
    await searchFrom(page, goal, true)
    await expect(rows(page)).toHaveCount(3)
    await row(page, w.goal).click()
    await leave.getByRole('button', { name: 'Keep editing' }).click()
    await page.keyboard.press('Escape')
    await expect(goal).toHaveValue('Each parcel gets one label, printed once.')
    await searchFrom(page, goal, true)
    await row(page, w.goal).click()
    await leave.getByRole('button', { name: 'Discard' }).click()
    await expect(page).toHaveURL(new RegExp(`/t/${w.goal}$`))

    // Over the board's peek: Escape closes the search alone, a row opens its ticket's page.
    await page.goto(`/w/PA/board?peek=${w.goal}`)
    const peek = page.getByTestId('ticket-peek')
    await expect(peek.getByTestId('peek-title')).toBeVisible()
    await page.keyboard.press('ControlOrMeta+k')
    await expect(field(page)).toBeFocused()
    await field(page).fill('periwinkle')
    await expect(rows(page)).toHaveCount(3)
    await page.keyboard.press('Escape')
    await expect(box(page)).toHaveCount(0)
    await expect(peek).toBeVisible()
    expect(await peek.evaluate((p) => p.contains(document.activeElement)), 'the focus is in the peek again').toBe(true)
    await page.keyboard.press('ControlOrMeta+k')
    await row(page, w.title).click()
    await expect(page).toHaveURL(new RegExp(`/t/${w.title}$`))
    await expect(peek).toHaveCount(0)
  }
})

test('over a dialog that holds a text, a row asks before it leads away, and both stay @webkit', async ({ leadPage: page, lead }) => {
  const w = await world(lead.web)
  await openTicket(page, w.note)
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-ask').click()
  const ask = page.getByTestId('ask-dialog')
  const question = ask.getByLabel('Question', { exact: true })
  await question.fill('Which colour do the labels take?')
  await searchFrom(page, question, false)
  await field(page).fill('periwinkle')
  await expect(rows(page)).toHaveCount(3)
  await row(page, w.title).click()
  await page.getByTestId('leave-discard').getByRole('button', { name: 'Keep editing' }).click()
  await page.keyboard.press('Escape')
  await expect(box(page)).toHaveCount(0)
  await expect(question).toHaveValue('Which colour do the labels take?')
  await expect(question).toBeFocused()
  // The row of the page it lies over leaves nothing: the question stays.
  await searchFrom(page, question, false)
  await row(page, w.note).click()
  await expect(box(page)).toHaveCount(0)
  await expect(question).toHaveValue('Which colour do the labels take?')
  await expect(question).toBeFocused()
  await searchFrom(page, question, false)
  await row(page, w.title).click()
  await page.getByTestId('leave-discard').getByRole('button', { name: 'Discard' }).click()
  await expect(page).toHaveURL(new RegExp(`/t/${w.title}$`))
  await expect(ask).toHaveCount(0)
})

test('over a decision’s peek, Escape closes the search alone', async ({ leadPage: page, lead }) => {
  const d = (await raise(lead.web)).key
  await openTicket(page, await newTicket(lead.web, 'Labels', { goal: `One label a parcel, as ${d} says.` }))
  await page.getByTestId('summary').locator(`[data-decision-key="${d}"]`).first().click()
  const peek = page.getByTestId('decision-peek')
  await expect(peek).toBeVisible()
  await page.keyboard.press('ControlOrMeta+k')
  await expect(field(page)).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(box(page)).toHaveCount(0)
  await expect(peek).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(peek).toHaveCount(0)
})

test('the rows stay until the new ones are there, a request made stale is given up, and what finds nothing or fails says so @webkit', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
  const w = await world(lead.web)
  const far = await newTicket(lead.web, 'Marzipan tariff', { goal: 'One tariff for every parcel.' }, 'ATLAS')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.keyboard.press('/')
  await page.keyboard.type('peri')
  await expect(rows(page)).toHaveCount(3)

  // The next answer is held: the rows stay, and after a while the search says that it is still looking.
  let release = () => {}
  let failed = 0
  page.on('requestfailed', (r) => void (new URL(r.url()).pathname === '/v1/search' && failed++))
  await page.route('**/v1/search', async (route) => {
    await new Promise<void>((r) => (release = r))
    await route.continue().catch(() => {})
  })
  await page.keyboard.type('w')
  await expect(page.getByTestId('search-count')).toHaveText('Still looking…')
  await expect(rows(page)).toHaveCount(3)
  // A letter more gives that request up.
  await page.keyboard.type('i')
  await expect.poll(() => failed).toBe(1)
  await page.unroute('**/v1/search')
  release()
  await page.keyboard.type('nkle labels')
  await expect(rows(page)).toHaveCount(1)
  await expect(rows(page).first()).toHaveAttribute('data-key', w.title)

  // Nothing here, but in another workspace.
  await field(page).fill('marzipan')
  await expect(page.getByTestId('search-said')).toContainText('No ticket in Project A has “marzipan” in it, open or closed.')
  await page.getByRole('button', { name: 'Look in all workspaces' }).press('Enter')
  await expect(field(page)).toBeFocused()
  await expect(row(page, far)).toContainText('Marzipan tariff')
  await expect(box(page).getByRole('button', { name: 'All workspaces', exact: true })).toHaveAttribute('aria-pressed', 'true')
  // Another place chosen with the pointer, the letters still go to the field.
  await box(page).getByRole('button', { name: 'Project A', exact: true }).click()
  await expect(field(page)).toBeFocused()
  await box(page).getByRole('button', { name: 'All workspaces', exact: true }).click()

  // Busy: asked once more by itself, then it says so, and Search again searches.
  let busy = 0
  await page.route('**/v1/search', (route) => {
    busy++
    return route.fulfill({ status: 503, contentType: 'application/problem+json', headers: { 'Retry-After': '1' }, body: JSON.stringify({ type: 'about:blank', title: 'Busy', status: 503, code: 'busy', detail: 'Baton is busy.', retry_after_ms: 50 }) })
  })
  await field(page).fill('tariff')
  await expect(page.getByTestId('search-said')).toContainText('Baton is busy just now, so nothing was searched.')
  expect(busy).toBe(2)
  await page.unroute('**/v1/search')
  await page.getByRole('button', { name: 'Search again' }).click()
  await expect(row(page, far)).toBeVisible()
})

test('on a phone it fills the screen, every target is 44 pixels and nothing is cut, and from Menu it gives the focus back to Menu @phone @webkit', async ({ leadPage: page, lead }) => {
  const key = 'WWWWWWWWWW'
  want(await lead.web.call('POST', '/v1/workspaces', { key, name: 'Warehouse and wholesale of the northern region', admin: 'lead' }), 201, 'workspace.create')
  await newTicket(lead.web, 'Periwinkle labels print twice on every parcel that leaves the northern warehouse', { goal: 'Each parcel gets one label.' }, key)
  for (const width of [390, 320]) {
    await page.setViewportSize({ width, height: 700 })
    await page.goto(`/w/${key}/board`)
    const menu = page.getByRole('banner').getByRole('button', { name: 'Menu' })
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    const inMenu = !(await button(page).isVisible())
    if (inMenu) await menu.click()
    await (inMenu ? page.getByTestId('menu-search') : button(page)).click()
    await expect(field(page)).toBeFocused()
    await page.keyboard.type('periwinkle')
    await expect(rows(page)).toHaveCount(1)
    expect(await box(page).boundingBox(), `${width}: it fills the screen`).toEqual({ x: 0, y: 0, width, height: 700 })
    for (const b of await box(page).locator('button:visible, a:visible, input').all()) {
      const r = (await b.boundingBox())!
      const name = await b.evaluate((e) => e.getAttribute('aria-label') ?? e.textContent)
      expect(Math.min(r.width, r.height), `${width}: ${name} is 44 pixels`).toBeGreaterThanOrEqual(44)
      expect(r.x >= 0 && r.x + r.width <= width, `${width}: ${name} is inside the screen`).toBe(true)
    }
    expect(await box(page).evaluate((d) => d.scrollWidth <= d.clientWidth), `${width}: no sideways scroll`).toBe(true)
    await box(page).getByRole('button', { name: 'Close' }).click()
    await expect(box(page)).toHaveCount(0)
    await expect(inMenu ? menu : button(page)).toBeFocused()
  }
})

test('at 320 a four-letter key and a count of 12 leave the magnifier in the bar @phone @webkit', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'SHOP', name: 'Shop floor', admin: 'lead' }), 201, 'workspace.create SHOP')
  await page.route((u) => u.pathname === '/v1/needs' && u.searchParams.get('fields') === 'counts', (route) => rewrite(route, (body) => void (body.counts.total = 12)))
  await page.setViewportSize({ width: 320, height: 700 })
  await page.goto('/w/SHOP/board')
  await expect(page.getByTestId('phone-needs')).toContainText('12')
  await page.evaluate(() => document.fonts.ready)
  await expect(button(page)).toBeVisible()
  expect(await button(page).boundingBox()).toMatchObject({ width: 44, height: 44 })
})

for (const look of ['light', 'dark'] as const)
  test(`axe finds nothing on the bar and the search, with rows, none and at rest, ${look} @webkit`, async ({ leadPage: page, lead }, info) => {
    await world(lead.web)
    await setLook(lead, look, { page, path: '/w/PA/board' })
    await boardReady(page)
    for (const width of widths(info.project.name)) {
      if (width) await page.setViewportSize({ width, height: 800 })
      const clean = async (what: string) => expect((await new AxeBuilder({ page }).analyze()).violations, `${width ?? ''} ${what}`).toEqual([])
      await button(page).click()
      await field(page).fill('')
      await expect(box(page)).toContainText('Type a word you remember.')
      await clean('nothing typed')
      await field(page).fill('periwinkle')
      await expect(rows(page)).toHaveCount(3)
      await clean('rows')
      await field(page).fill('perwinkle')
      await expect(page.getByTestId('search-said')).toContainText('No ticket in Project A has')
      await clean('none')
      await page.keyboard.press('Escape')
    }
  })

test('the box shrinks to its magnifier before the nav folds, never the other way round, and shows whole at 1,280 @desktop @webkit', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'QUARTERMAS', name: 'Quartermaster logistics', admin: 'lead' }), 201, 'workspace.create QUARTERMAS')
  const bar = page.locator('header[data-fit]')
  // The widest bar (spec 158): a ten-letter key, the Dashboard's count at 128 and a 20-letter handle.
  const widest = async () => {
    await page.route((u) => u.pathname === '/v1/needs' && u.searchParams.get('fields') === 'counts', (route) => rewrite(route, (body) => void (body.counts.total = 128)))
    await page.route('**/v1/auth/session', (route) => rewrite(route, (body) => void (body.person && (body.person.handle = 'alexandra-whitfield2'))))
  }
  const at = async (width: number) => {
    await page.setViewportSize({ width, height: 800 })
    await page.evaluate(() => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))))
    const b = await button(page).boundingBox()
    return { fit: await bar.getAttribute('data-fit'), search: await bar.getAttribute('data-search'), width: b!.width, height: b!.height }
  }
  for (const [ws, folds] of [['PA', false], ['QUARTERMAS', true]] as const) {
    if (folds) await widest()
    await page.setViewportSize({ width: 1540, height: 800 })
    await page.goto(`/w/${ws}/board`)
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    await page.evaluate(() => document.fonts.ready)
    const seen = []
    for (let width = 1540; width >= 1100; width -= 20) seen.push(await at(width))
    // The box, 216 by 36, then the magnifier, then the fold; no step is taken back.
    const step = seen.map((x) => (x.fit === 'fold' ? 2 : x.search === 'icon' ? 1 : 0))
    expect(step, `${ws}: in this order`).toEqual([...step].sort())
    expect(step.includes(1), `${ws}: the magnifier has its turn`).toBe(true)
    expect(step.includes(2), `${ws}: the nav folds`).toBe(folds)
    for (const [i, x] of seen.entries()) expect([x.width, x.height], `${ws} at ${1540 - i * 20}`).toEqual(step[i] === 0 ? [216, 36] : [36, 36])
    if (!folds) expect(step[(1540 - 1280) / 20], 'at 1,280 the box').toBe(0)
  }
})
