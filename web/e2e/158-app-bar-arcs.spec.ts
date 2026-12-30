// Playwright spec 158-app-bar-arcs (arcs plan section 6's app bar row): the
// app bar has Arcs after Decide, a workspace page as Board is, so any
// member of the workspace has it, whatever their arcs level; it is current
// on the Arcs page, Change focus, New arc and an arc's own page, as the arcs
// design pages mark it, and on a plain ticket's page nothing is. On an arc
// in another workspace than the one used last, Arcs is the arc's workspace's. Below 1,100 pixels it is Menu's second item. No item of the bar
// wraps: each word sits on one line, every item fits the bar's 44 pixels,
// and nothing an item draws (its words, the switcher's tile and arrow)
// falls outside its box or over the next item, and the page never scrolls
// sideways, at every width from 1,100 to 1,400 and on a phone, with a
// ten-letter workspace key, a 20-letter handle and a three-digit count, on
// the operator's bar and a member's (R372). The switcher's tile and arrow
// are always whole, and its name always shows, cut short with an ellipsis
// where the bar needs the room, and whole on hover.
import AxeBuilder from '@axe-core/playwright'
import type { BrowserContext, Page } from '@playwright/test'
import { humanOn, want } from './support/api'
import { child, newArc } from './support/arcs'
import { openManage } from './support/bar'
import { expect, test } from './support/fixtures'
import { rewrite } from './support/rewrite'

// From 1,100, where the bar shows the whole nav if it fits, to 1,400: each pixel to 1,110, each 10 after, and either side of 1,200.
const widths = [1100, 1101, 1102, 1105, 1108, 1110, 1199, 1201, ...Array.from({ length: 29 }, (_, i) => 1120 + i * 10)].sort((a, b) => a - b)

/** The switcher as drawn: its tile and arrow whole, and its name, where it shows, readable (whole, or 48 pixels before its ellipsis). Returns the name's width. */
async function switcherWhole(page: Page, at: string): Promise<number> {
  const sw = await page.getByTestId('workspace-switcher').evaluate((b) => {
    const name = b.querySelector<HTMLElement>('[data-testid="workspace-switcher-name"]')!
    return { tile: b.firstElementChild!.getBoundingClientRect().width, arrow: b.querySelector(':scope > svg')!.getBoundingClientRect().width, name: name.getBoundingClientRect().width, whole: name.scrollWidth }
  })
  expect.soft(sw.tile, `${at}: the tile`).toBeGreaterThanOrEqual(24)
  expect.soft(sw.arrow, `${at}: the arrow`).toBe(14)
  if (sw.name > 1) expect.soft(sw.name, `${at}: the name, where it shows`).toBeGreaterThanOrEqual(Math.min(sw.whole, 48) - 1)
  return sw.name
}

/** The Dashboard's count as a three-digit one, and, given one, the account's handle, by rewriting their reads (the bar's widest words). */
async function widest(ctx: BrowserContext, handle?: string) {
  await ctx.route((u) => u.pathname === '/v1/needs' && u.searchParams.get('fields') === 'counts', (route) =>
    rewrite(route, (body) => {
      body.counts.total = 128
    }),
  )
  if (handle)
    await ctx.route('**/v1/auth/session', (route) =>
      rewrite(route, (body) => {
        if (body.person) body.person.handle = handle
      }),
    )
}

/** The bar's Main nav: on a phone, Menu's list, opened. */
async function mainNav(page: Page) {
  const menu = page.getByRole('button', { name: 'Menu' })
  // The bar as drawn, with the one or the other.
  await expect(menu.or(page.getByRole('navigation', { name: 'Main' })).first()).toBeVisible()
  if ((await menu.isVisible()) && (await menu.getAttribute('aria-expanded')) !== 'true') await menu.click()
  return page.getByRole('navigation', { name: 'Main' })
}

/**
 * Every item of the app bar that shows, as drawn: the most lines any of its
 * words takes (a word kept for screen readers aside), its height, how far
 * what it draws (its words, its icons, the switcher's tile) falls outside
 * its box, and whether what it draws or its box overlaps the item after it.
 * A wrapped item takes two lines.
 */
async function wrapped(page: Page) {
  // A frame or two first: the bar measures what fits as it lays out, after a resize.
  await page.evaluate(() => new Promise<void>((r) => requestAnimationFrame(() => requestAnimationFrame(() => r()))))
  const items = await page
    .locator('header')
    .filter({ has: page.getByTestId('phone-needs') })
    .evaluate((bar) =>
      Array.from(bar.querySelectorAll<HTMLElement>('a, button'))
        .filter((el) => el.checkVisibility())
        .map((el) => {
          // What a box inside the item clips (a name cut to fit) is not drawn.
          const shown = (d: DOMRect, inside: Element) => {
            let [left, right] = [d.left, d.right]
            for (let a: Element | null = inside; a && el.contains(a); a = a.parentElement) {
              if (getComputedStyle(a).overflowX === 'visible') continue
              const c = a.getBoundingClientRect()
              ;[left, right] = [Math.max(left, c.left), Math.min(right, c.right)]
            }
            return { left, right, top: d.top }
          }
          const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
          let lines = 0
          const drawn: { left: number; right: number }[] = []
          for (let n = walk.nextNode(); n; n = walk.nextNode()) {
            const p = n.parentElement
            if (!n.textContent?.trim() || !p || p.closest('.sr-only') || p.getBoundingClientRect().width <= 1) continue
            const r = document.createRange()
            r.selectNodeContents(n)
            const rects = Array.from(r.getClientRects())
              .map((b) => shown(b, p))
              .filter((b) => b.right - b.left > 0)
            lines = Math.max(lines, new Set(rects.map((b) => Math.round(b.top))).size)
            drawn.push(...rects)
          }
          for (const m of Array.from(el.querySelectorAll('svg, [data-ws]'))) if (m.checkVisibility() && m.getBoundingClientRect().width > 0) drawn.push(shown(m.getBoundingClientRect(), m.parentElement!))
          const b = el.getBoundingClientRect()
          const left = Math.min(b.left, ...drawn.map((d) => d.left))
          const right = Math.max(b.right, ...drawn.map((d) => d.right))
          return { name: (el.getAttribute('aria-label') ?? el.textContent ?? '').trim(), lines, height: Math.round(b.height), left, right, past: Math.round(Math.max(b.left - left, right - b.right)) }
        }),
    )
  items.sort((a, b) => a.left - b.left)
  // An item names its fault: its lines, its height, how far it draws past its box, or by how much it overlaps the next.
  const bad = items.flatMap((it, i) => {
    const over = i + 1 < items.length ? Math.ceil(it.right - items[i + 1].left) : 0
    return it.lines > 1 || it.height > 44 || it.past > 0 || over > 0 ? [`${it.name}: ${it.lines} lines, ${it.height} high, ${it.past} drawn past its box, ${Math.max(over, 0)} over`] : []
  })
  const wide = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth)
  return { bad, wide }
}

test('The app bar has Arcs after Decide, current on the Arcs page, Change focus and New arc', async ({ leadPage: page }) => {
  const phone = page.viewportSize()!.width < 1100
  await page.goto('/w/PA/board')
  let nav = await mainNav(page)
  await expect(nav.getByRole('link')).toHaveText(
    phone
      ? ['Projects', 'Board', 'Progress', 'Docs', 'Team', 'Templates', 'Config', 'Grants', 'Lint', 'Server admin', /^Your account/, 'Personal tokens']
      : [/^Dashboard/, 'Projects', 'Board', 'Progress', 'Docs'],
  )
  await nav.getByRole('link', { name: 'Projects', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/PA\/arcs$/)
  await expect(page.getByRole('heading', { level: 1, name: /^Projects/ })).toBeVisible()
  nav = await mainNav(page)
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'Board', exact: true })).not.toHaveAttribute('aria-current', 'page')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Change focus and New arc are the Arcs page's own.
  for (const path of ['/w/PA/arcs/focus', '/w/PA/arcs/new']) {
    await page.goto(path)
    nav = await mainNav(page)
    await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
    await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('href', '/w/PA/arcs')
  }

})

test('Arcs is current on an arc’s own page, and nothing is on a plain ticket’s', async ({ leadPage: page, lead }) => {
  const arc = await newArc(lead.web, 'Checkout redesign')
  const task = await child(lead.web, arc, 'Card form')
  await page.goto(`/t/${arc}`)
  await expect(page).toHaveTitle(/Checkout redesign/)
  let nav = await mainNav(page)
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('href', '/w/PA/arcs')
  await expect(nav.getByRole('link', { name: 'Board', exact: true })).not.toHaveAttribute('aria-current', 'page')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // From the arc to its task in the app, as a link there goes: the arc's page unsays it.
  await page.evaluate((path) => {
    history.pushState({}, '', path)
    dispatchEvent(new PopStateEvent('popstate'))
  }, `/t/${task}`)
  await expect(page).toHaveTitle(/Card form/)
  nav = await mainNav(page)
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toBeVisible()
  await expect(nav.locator('[aria-current="page"]')).toHaveCount(0)
  // And opened afresh.
  await page.goto(`/t/${task}`)
  await expect(page).toHaveTitle(/Card form/)
  nav = await mainNav(page)
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toBeVisible()
  await expect(nav.locator('[aria-current="page"]')).toHaveCount(0)
})

test('On an arc in another workspace than the one used last, Arcs is that arc’s workspace’s', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
  const arc = await newArc(lead.web, 'Atlas onboarding', {}, 'ATLAS')
  // PA is the workspace lead used last.
  await page.goto('/w/PA/board')
  await expect.poll(() => page.evaluate(() => localStorage.getItem('baton.workspace:lead'))).toBe('PA')
  await page.goto(`/t/${arc}`)
  await expect(page).toHaveTitle(/Atlas onboarding/)
  let nav = await mainNav(page)
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('href', '/w/ATLAS/arcs')
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('link', { name: 'Board', exact: true })).toHaveAttribute('href', '/w/ATLAS/board')
  await nav.getByRole('link', { name: 'Projects', exact: true }).click()
  await expect(page).toHaveURL(/\/w\/ATLAS\/arcs$/)
  await expect(page.getByRole('heading', { level: 1, name: /^Projects/ })).toBeVisible()
  nav = await mainNav(page)
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('aria-current', 'page')
})

test('No item of the app bar wraps or draws over another, on a phone and at every width where the whole nav shows', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create ATLAS')
  const phone = page.viewportSize()!.width < 1100
  // Each page once its count is read, so the Dashboard is as wide as it gets.
  for (const path of ['/', '/w/PA/board', '/w/PA/arcs', '/team?ws=ATLAS', '/w/ATLAS/arcs']) {
    await page.goto(path)
    await expect(page.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    expect(await wrapped(page), path).toEqual({ bad: [], wide: false })
    if (phone) continue
    for (const width of widths) {
      await page.setViewportSize({ width, height: 800 })
      expect(await wrapped(page), `${path} at ${width}`).toEqual({ bad: [], wide: false })
      await switcherWhole(page, `${path} at ${width}`)
    }
    await page.setViewportSize({ width: 1280, height: 800 })
  }
})

test('A ten-letter key, a 20-letter handle and a three-digit count: nothing in the bar draws over anything and the page never scrolls sideways, on the operator’s bar and a member’s, from 1,100 to 1,400; a member’s bar shows the workspace’s name (R372) @desktop @webkit', async ({ leadPage: page, lead, baton, browser }, info) => {
  test.setTimeout(240_000)
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'QUARTERMAS', name: 'Quartermaster logistics', admin: 'lead' }), 201, 'workspace.create QUARTERMAS')
  const handle = 'alexandra-whitfield2'
  const member = await humanOn(lead.web, 'QUARTERMAS', handle, 'member')
  const sweep = async (p: Page, who: string) => {
    await p.setViewportSize({ width: 1280, height: 800 })
    await p.goto('/w/QUARTERMAS/board')
    await expect(p.getByTestId('phone-needs')).toHaveAttribute('data-known', 'true')
    // Cut short, the name is whole on hover.
    await expect(p.getByTestId('workspace-switcher-name')).toHaveAttribute('title', 'Quartermaster logistics')
    for (const width of widths) {
      await p.setViewportSize({ width, height: 800 })
      expect.soft(await wrapped(p), `${who} at ${width}`).toEqual({ bad: [], wide: false })
      const name = await switcherWhole(p, `${who} at ${width}`)
      // The name shows at every width, cut short where the bar needs the room, never hidden.
      expect.soft(name, `${who} at ${width}: the workspace's name shows`).toBeGreaterThan(1)
    }
  }
  // The operator's bar: the key as it is, then the count and handle at their widest.
  await sweep(page, 'the operator')
  await widest(page.context(), handle)
  await sweep(page, 'the operator, count 128 and a 20-letter handle')
  // A member whose handle is 20 letters, the count at 128.
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([member.browserCookie(baton.url)])
  await widest(ctx)
  await sweep(await ctx.newPage(), 'a member, count 128 and a 20-letter handle')
  await ctx.close()
})

test('A member at no arcs level has Arcs in the bar, as Board, and the page without Change focus', async ({ lead, baton, browser }, info) => {
  const design = await humanOn(lead.web, 'PA', 'design', 'member')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([design.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto('/w/PA/board')
  const nav = await mainNav(page)
  await expect(nav.getByRole('link', { name: 'Projects', exact: true })).toHaveAttribute('href', '/w/PA/arcs')
  // Manage holds what a member may see.
  if (info.project.name === 'phone') await expect(nav.getByRole('link')).toHaveText(['Projects', 'Board', 'Progress', 'Docs', 'Team', 'Templates', /^Your account/, 'Personal tokens'])
  else {
    await expect((await openManage(page)).getByRole('link')).toHaveText(['Team', 'Templates'])
    await page.keyboard.press('Escape')
  }
  await nav.getByRole('link', { name: 'Projects', exact: true }).click()
  await expect(page.getByTestId('arcs-new')).toBeVisible()
  await expect(page.getByTestId('arcs-change-focus')).toHaveCount(0)
  expect(await wrapped(page)).toEqual({ bad: [], wide: false })
  await ctx.close()
})

test('Where the bar is short of room its links tighten before the switcher’s name is cut: at 1280 All workspaces reads whole (BAT-224) @desktop', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'QUARTERMAS', name: 'Quartermaster logistics', admin: 'lead' }), 201, 'workspace.create QUARTERMAS')
  await widest(page.context(), 'margaret-lane')
  // The workspace used last, whose links the bar holds.
  await page.goto('/w/PA/board')
  await expect(page.getByTestId('account-menu')).toContainText('margaret-lane')
  await page.goto('/')
  await expect(page.getByTestId('needs-count')).toHaveText('128')
  await expect(page.getByTestId('nav-arcs')).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  const name = page.getByTestId('workspace-switcher-name')
  await expect(name).toHaveText('All workspaces')
  await expect.poll(() => name.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0)
  // With room to spare the links keep theirs.
  await page.setViewportSize({ width: 1440, height: 800 })
  await expect(page.getByRole('banner')).toHaveAttribute('data-fit', 'full')
  // A name cut at the widest it ever gets is no lack of room.
  await page.setViewportSize({ width: 1560, height: 800 })
  await page.goto('/w/QUARTERMAS/board')
  await expect(name).toHaveText('Quartermaster logistics')
  await expect.poll(() => name.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeGreaterThan(0)
  await expect(page.getByRole('banner')).toHaveAttribute('data-fit', 'full')
  // Short of room, with a 20-letter handle too: the links tighten first, then Search shrinks to its magnifier, and only then does the name give way.
  const widestName = await name.evaluate((el) => el.clientWidth)
  await widest(page.context(), 'alexandra-whitfield2')
  await page.setViewportSize({ width: 1260, height: 800 })
  await page.reload()
  await expect(page.getByTestId('account-menu')).toContainText('alexandra-whitfield2')
  await expect(page.getByRole('banner')).toHaveAttribute('data-fit', 'tight')
  await expect.poll(() => name.evaluate((el) => el.clientWidth), { message: 'at 1260 the name as wide as it gets' }).toBe(widestName)
  await expect(page.getByRole('banner')).toHaveAttribute('data-search', 'icon')
  await page.setViewportSize({ width: 1200, height: 800 })
  await expect.poll(() => name.evaluate((el) => el.clientWidth), { message: 'at 1200 cut short' }).toBeLessThan(widestName)
  await expect(page.getByRole('banner')).toHaveAttribute('data-fit', 'tight')
})
