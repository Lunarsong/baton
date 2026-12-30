// Playwright test p35 (look step plan, sections 4.1 and 7; R121b; B2-G6):
// the app bar's structure as the blend draws it. On a wide screen, the nav
// in words: Dashboard with the one count, Projects, Board, Progress and Docs, then
// Manage, one menu for the places where a workspace and the server are kept
// (R216; BAT-66), with no Menu (slice 2c plan, section 0). Below 1,100
// pixels the nav folds behind Menu, Projects its first page and Manage's
// places under their heading, and the Dashboard's count keeps its own
// control in the bar, filled only on its own page. In the account menu and in Menu, the page you are on takes the
// nav's neutral fill (--surface-2) and a hairline, the blend's
// [aria-current='page'], and every other item none; one filled count,
// The Dashboard's, in the bar. Under All workspaces the nav
// keeps the workspace used last (decide.html), and has no workspace pages
// when none is used yet (team.html). Under forced colours, which drop the
// fill and the hairline, the page you are on keeps the system's highlight
// edge, as the kit's chosen tab and chip do; in the switcher the row the
// arrows are on takes the system's highlight and the chosen row the edge.
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { agentOn, want } from './support/api'
import { openManage } from './support/bar'
import { raise } from './support/decision'
import { boardReady, chooseWorkspace, expect, expectWorkspace, switcher, test } from './support/fixtures'

/** A token's colour, as the browser computes it on a background. */
async function tokenColour(page: Page, token: string): Promise<string> {
  return page.evaluate((t) => {
    const probe = document.createElement('div')
    probe.style.background = `var(${t})`
    document.body.append(probe)
    const c = getComputedStyle(probe).backgroundColor
    probe.remove()
    return c
  }, token)
}

const fill = (l: Locator) => l.evaluate((e) => getComputedStyle(e).backgroundColor)

/** The current item is filled from --surface-2, and every other item of the list is not. */
async function onlyCurrentFilled(page: Page, list: Locator, current: string) {
  const surface2 = await tokenColour(page, '--surface-2')
  const items = list.locator('a, button')
  const n = await items.count()
  expect(n).toBeGreaterThan(2)
  let found = 0
  for (let i = 0; i < n; i++) {
    const item = items.nth(i)
    const isCurrent = (await item.getAttribute('aria-current')) === 'page'
    if (isCurrent) {
      found++
      await expect(item).toContainText(current)
      expect(await fill(item), `${current}: the page you are on is filled`).toBe(surface2)
      expect(await item.evaluate((e) => getComputedStyle(e).boxShadow), 'and edged with a hairline').toMatch(/inset/)
    } else {
      expect(await fill(item), `${(await item.innerText()).split('\n')[0]}: not the page you are on`).not.toBe(surface2)
    }
  }
  expect(found, 'one item is the page you are on').toBe(1)
}

test('on a wide screen the nav is in words, in the blend’s order, with no Menu @desktop @webkit', async ({ leadPage: page, lead }) => {
  // A decision waits on the viewer, so the Dashboard's count shows, filled.
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await raise(impl.session)
  await page.goto('/w/PA/board')
  await boardReady(page)
  const nav = page.getByRole('banner').getByRole('navigation', { name: 'Main' })
  await expect(nav.getByRole('link')).toHaveText([/^Dashboard/, 'Projects', 'Board', 'Progress', 'Docs'])
  await expect(nav.getByRole('link', { name: 'Board', exact: true })).toHaveAttribute('aria-current', 'page')
  await expect(nav.getByRole('button')).toHaveText(['Manage'])
  await expect(page.getByRole('button', { name: 'Menu', exact: true })).toBeHidden()
  await expect(page.getByTestId('phone-needs')).toBeHidden()
  // One filled count on the screen: The Dashboard's (slice 2c plan, section 0).
  await expect(page.locator('[data-tone="filled"]:visible')).toHaveCount(1)
  await expect(page.getByRole('banner').locator('[data-tone="filled"]:visible')).toHaveCount(1)
  // No theme toggle in the bar (R121b).
  await expect(page.getByRole('banner').getByRole('button', { name: /theme|dark|light/i })).toHaveCount(0)

  // The account menu: the page you are on filled, the others not.
  await page.goto('/me')
  await page.getByTestId('account-menu').click()
  const account = page.locator('#appbar-account')
  await expect(account.getByRole('link', { name: /Your account/ })).toHaveAttribute('aria-current', 'page')
  await onlyCurrentFilled(page, account, 'Your account')
  await page.keyboard.press('Escape')
})

test('below 1,100 pixels the nav folds behind Menu, the Dashboard keeps its count in the bar, and Menu fills the page you are on', async ({ leadPage: page }, info) => {
  if (info.project.name !== 'phone') await page.setViewportSize({ width: 1024, height: 768 })
  await page.goto('/w/PA/board')
  await boardReady(page)
  const bar = page.getByRole('banner')
  await expect(bar.getByRole('navigation', { name: 'Main' })).toBeHidden()
  const needs = page.getByTestId('phone-needs')
  await expect(needs).toBeVisible()
  // The Dashboard is filled only on its own page.
  await expect(needs).not.toHaveAttribute('aria-current', 'page')
  const menu = page.getByRole('button', { name: 'Menu', exact: true })
  await expect(menu).toBeVisible()
  await expect(menu).toHaveAttribute('aria-expanded', 'false')

  await menu.click()
  await expect(menu).toHaveAttribute('aria-expanded', 'true')
  const folded = page.locator('#appbar-nav')
  // Projects is Menu's first page: Decisions is a tab of the Dashboard.
  await expect(folded.getByRole('link')).toHaveText(['Projects', 'Board', 'Progress', 'Docs', 'Team', 'Templates', 'Config', 'Grants', 'Lint', 'Server admin', /^Your account/, 'Personal tokens'])
  await expect(folded.getByRole('button', { name: 'Sign out' })).toBeVisible()
  await onlyCurrentFilled(page, folded, 'Board')
  await page.keyboard.press('Escape')

  await needs.click()
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByTestId('phone-needs')).toHaveAttribute('aria-current', 'page')
  expect(await fill(page.getByTestId('phone-needs'))).toBe(await tokenColour(page, '--surface-2'))
})

// The bar of a narrow phone, or of a page zoomed to 400%: the switcher's
// tile and arrow stay whole, and the Dashboard's word gives way to its mark
// and count where there is no room for both, its name still said.
test('on a phone the switcher is whole beside Search and the Dashboard, which shows its mark and count: its word is there from 700', async ({ leadPage: page }) => {
  const bar = page.getByRole('banner')
  const dash = bar.getByRole('link', { name: /^Dashboard, / })
  const word = dash.getByText('Dashboard', { exact: true })
  const button = page.getByTestId('workspace-switcher-name').locator('xpath=ancestor::button')
  // The tile too: its key is cut short before the button runs over.
  const whole = () => button.evaluate((b) => [b, b.firstElementChild!].every((x) => x.scrollWidth <= x.clientWidth))
  const apart = async () => {
    const [a, b] = [await button.boundingBox(), await dash.boundingBox()]
    return !!a && !!b && a.x + a.width <= b.x
  }
  for (const [width, key, worded] of [[320, 'PA', false], [390, 'PA', false], [360, 'SHOPS', false], [390, 'SHOPS', false], [700, 'SHOPS', true]] as const) {
    await page.setViewportSize({ width, height: 700 })
    await page.goto('/w/PA/board')
    await boardReady(page)
    // The key as the tile draws it: a longer one takes more of the bar.
    await button.evaluate((b, k) => {
      const tile = Array.from(b.querySelectorAll('span')).find((x) => x.textContent === 'PA' && !x.children.length)!
      if (k !== 'PA') tile.textContent = k
    }, key)
    await expect(word, `${width}, ${key}`).toBeVisible({ visible: worded })
    expect([await whole(), await apart()], `${width}, ${key}: the switcher whole, and clear of the Dashboard`).toEqual([true, true])
    await expect(dash.getByText(/^(\d+|–)$/)).toBeVisible()
    await expect(bar.getByRole('button', { name: 'Search', exact: true }), `${width}, ${key}: Search in the bar`).toBeVisible()
  }
})

// Manage (R216; BAT-66): one menu for the places where a workspace and the server are kept.
// A key has at most ten characters: ten of the widest beside a count of three
// digits. Search gives way first, into Menu, and at 320 the key takes two lines.
test('On a phone the longest key a workspace has leaves every control of the bar whole, apart and named (BAT-88) @phone @webkit', async ({ leadPage: page, lead }) => {
  const key = 'WWWWWWWWWW'
  want(await lead.web.call('POST', '/v1/workspaces', { key, name: 'Warehouse and wholesale', admin: 'lead' }), 201, 'workspace.create')
  const bar = page.getByRole('banner')
  const dash = bar.getByRole('link', { name: /^Dashboard, / })
  const controls = {
    home: bar.getByRole('link', { name: 'Baton', exact: false }).first(),
    switcher: bar.getByRole('combobox', { name: `Switch workspace: ${key} · Warehouse and wholesale` }),
    dashboard: dash,
    bell: bar.locator('button[aria-haspopup="dialog"]'),
    menu: bar.getByRole('button', { name: 'Menu' }),
  }
  for (const width of [390, 360, 320]) {
    await page.setViewportSize({ width, height: 700 })
    await page.goto(`/w/${key}/board`)
    await expect(controls.switcher).toBeVisible()
    // Once the count is read, so that no draw takes the longer one back.
    await dash.getByText(/^\d+$/).evaluate((c) => (c.textContent = '128'))
    await expect(dash.getByText('128', { exact: true })).toBeVisible()
    let end = 0
    for (const [name, control] of Object.entries(controls)) {
      const box = (await control.boundingBox())!
      await expect(control, `${width}, ${name}: named`).toHaveAccessibleName(/\S/)
      expect(box.height, `${width}, ${name}: its height`).toBeGreaterThanOrEqual(44)
      expect(box.x, `${width}, ${name}: clear of the one before`).toBeGreaterThanOrEqual(end - 0.5)
      expect(box.y >= 0 && box.y + box.height <= 57, `${width}, ${name}: on the bar's one line`).toBe(true)
      expect(box.width, `${width}, ${name}: its width`).toBeGreaterThanOrEqual(44)
      expect(await control.evaluate((x) => [x, ...Array.from(x.querySelectorAll('[data-ws]'))].every((e) => e.scrollWidth <= e.clientWidth && e.scrollHeight <= e.clientHeight)), `${width}, ${name}: nothing of it is cut or runs out`).toBe(true)
      end = box.x + box.width
    }
    await expect(bar.getByRole('button', { name: 'Search', exact: true }), `${width}: no room for Search`).toBeHidden()
    await controls.menu.click()
    const first = bar.getByRole('navigation', { name: 'Main' }).locator('a:visible, button:visible').first()
    await expect(first, `${width}: Menu's first row`).toHaveText('Search')
    expect((await first.boundingBox())!.height, `${width}: its height`).toBeGreaterThanOrEqual(44)
    await controls.menu.click()
    expect(end, `${width}: inside the screen`).toBeLessThanOrEqual(width)
    expect(await page.evaluate(() => document.documentElement.scrollWidth), `${width}: no sideways scroll`).toBeLessThanOrEqual(width)
  }
})

test('Manage opens under its button with every place reachable, and as the window narrows it closes and gives its focus to Menu @desktop @webkit', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  const button = page.getByTestId('nav-manage')
  const list = await openManage(page)
  await expect(list.getByRole('link')).toHaveText(['Team', 'Templates', 'Config', 'Grants', 'Lint', 'Server admin'])
  const [b, l] = [(await button.boundingBox())!, (await list.boundingBox())!]
  expect(l.x, 'from its button’s left').toBeCloseTo(b.x, 0)
  expect(l.y, 'under it').toBeGreaterThanOrEqual(b.y + b.height)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await list.getByRole('link', { name: 'Templates' }).focus()
  await page.setViewportSize({ width: 1024, height: 768 })
  await expect(list).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Menu', exact: true })).toBeFocused()
  // Without its focus it only closes.
  await page.setViewportSize({ width: 1280, height: 800 })
  await openManage(page)
  await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur())
  await page.setViewportSize({ width: 1024, height: 768 })
  await expect(list).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Menu', exact: true })).not.toBeFocused()
  // A place opens, Manage closed behind it.
  await page.setViewportSize({ width: 1280, height: 800 })
  await (await openManage(page)).getByRole('link', { name: 'Templates' }).click()
  await expect(page).toHaveURL(/\/w\/PA\/templates$/)
  await expect(list).toHaveCount(0)
  await expect(button).toHaveAttribute('aria-current', 'true')
})

test('Menu takes the focus Manage has as the nav folds, and never one it had before or another control has @desktop @webkit', async ({ leadPage: page }) => {
  await page.goto('/w/PA/board')
  await boardReady(page)
  const button = page.getByTestId('nav-manage')
  const menu = page.getByRole('button', { name: 'Menu', exact: true })
  // The window may say it is wide before the page is: a press by script does not wait for the button to show.
  const wide = async () => {
    await page.setViewportSize({ width: 1280, height: 800 })
    await expect(button).toBeVisible()
  }
  const narrow = async () => {
    await page.setViewportSize({ width: 1024, height: 768 })
    await expect(button).toBeHidden()
    await expect(page.locator('#appbar-manage')).toHaveCount(0)
  }
  // Manage pressed with no focus of its own, as a voice user's press or Safari's mouse does.
  // Milliseconds after the window widened the bar may still measure itself folded, which closes the list again.
  const press = async () => {
    const list = page.locator('#appbar-manage')
    await expect(async () => {
      if (!(await list.count())) await button.evaluate((el: HTMLElement) => el.click())
      await expect(list).toBeVisible({ timeout: 500 })
    }).toPass({ timeout: 10_000 })
  }
  // Its button had it as the nav folded, the list closed.
  await button.focus()
  await narrow()
  await expect(button).not.toBeFocused()
  await wide()
  await press()
  await narrow()
  await expect(menu).not.toBeFocused()
  // Its link had it, and opened its page.
  await wide()
  await (await openManage(page)).getByRole('link', { name: 'Templates' }).focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/w\/PA\/templates$/)
  await switcher(page).focus()
  await press()
  await narrow()
  await expect(switcher(page)).toBeFocused()
  // The window loses the focus and its link stays the active element: Menu has it when the window is back.
  await wide()
  const link = (await openManage(page)).getByRole('link', { name: 'Templates' })
  await link.focus()
  await link.evaluate((el) => el.dispatchEvent(new FocusEvent('focusout', { bubbles: true })))
  await narrow()
  await expect(menu).toBeFocused()
})

test('On a short phone Menu scrolls inside the screen, its last row reached and covered by nothing (BAT-291) @phone', async ({ leadPage: page }) => {
  for (const [width, height] of [[320, 568], [390, 664]] as const) {
    await page.setViewportSize({ width, height })
    await page.goto('/w/PA/board')
    await boardReady(page)
    await page.getByRole('button', { name: 'Menu', exact: true }).click()
    const list = page.locator('#appbar-nav')
    const box = (await list.boundingBox())!
    expect(box.y + box.height, `${width}: the list ends inside the screen`).toBeLessThanOrEqual(height)
    const out = list.getByRole('button', { name: 'Sign out' })
    await expect(out, `${width}: below the list's first screen`).not.toBeInViewport({ ratio: 1 })
    await out.scrollIntoViewIfNeeded()
    await expect(out).toBeInViewport({ ratio: 1 })
    const covered = await out.evaluate((e) => {
      const r = e.getBoundingClientRect()
      return [r.left + 4, (r.left + r.right) / 2, r.right - 4].filter((x) => !e.contains(document.elementFromPoint(x, (r.top + r.bottom) / 2)))
    })
    expect(covered, `${width}: nothing stands over it`).toEqual([])
    expect(await page.evaluate(() => window.scrollY), 'the page behind has not moved').toBe(0)
  }
})

test('board, then Decisions, then Team: the switcher reads All workspaces on Decisions and Team, and the nav keeps the board used last @desktop @webkit', async ({ leadPage: page }) => {
  const nav = page.getByRole('banner').getByRole('navigation', { name: 'Main' })
  const name = page.getByTestId('workspace-switcher-name')
  // Nothing used yet: Team under All workspaces has no workspace pages, as team.html draws it.
  await page.goto('/team')
  await expectWorkspace(page, '*')
  await expect(nav.getByRole('link')).toHaveText([/^Dashboard/])
  await expect((await openManage(page)).getByRole('link')).toHaveText(['Team', 'Server admin'])
  await page.keyboard.press('Escape')

  await page.goto('/w/PA/board')
  await boardReady(page)
  await expectWorkspace(page, 'PA')

  // Decisions spans every workspace: the switcher reads All workspaces in the
  // text colour, as its own Workspace filter does, and the nav keeps PA's
  // pages (decide.html).
  await nav.getByRole('link', { name: /^Dashboard/ }).click()
  await page.getByRole('tablist', { name: 'Dashboard' }).getByRole('tab', { name: 'Decisions' }).click()
  await expect(page).toHaveURL(/\/\?view=decisions/)
  // The demo's ticket waiting for approval opens Decisions on Approve, which
  // has no filters (R107); the Answer tab has them.
  await page.getByRole('tab', { name: /Answer/ }).click()
  await expectWorkspace(page, '*')
  await expect(name).toHaveText('All workspaces')
  const text = await tokenColour(page, '--text')
  expect(await name.evaluate((e) => getComputedStyle(e).color), 'All workspaces is a choice, not the muted placeholder').toBe(text)
  await expect(page.getByTestId('filter-ws')).toHaveValue('')
  await expect(page.getByTestId('filter-ws').locator('option:checked')).toHaveText('All workspaces')
  await expect(nav.getByRole('link')).toHaveText([/^Dashboard/, 'Projects', 'Board', 'Progress', 'Docs'])
  await expect(nav.getByRole('link', { name: 'Board', exact: true })).toHaveAttribute('href', '/w/PA/board')
  await expect((await openManage(page)).getByRole('link')).toHaveText(['Team', 'Templates', 'Config', 'Grants', 'Lint', 'Server admin'])

  // Team opens on what the switcher reads, All workspaces, and the nav still keeps PA's pages.
  await page.getByTestId('nav-team').click()
  await expect(page).toHaveURL(/\/team$/)
  await expectWorkspace(page, '*')
  await expect(name).toHaveText('All workspaces')
  await expect(nav.getByRole('link')).toHaveText([/^Dashboard/, 'Projects', 'Board', 'Progress', 'Docs'])
  // Its place is inside Manage, which marks it.
  await expect(page.getByTestId('nav-manage')).toHaveAttribute('aria-current', 'true')
  await expect((await openManage(page)).getByRole('link', { name: 'Team' })).toHaveAttribute('aria-current', 'page')
  await page.keyboard.press('Escape')

  // Choosing a workspace on Team scopes it in place; from the board, Team opens on the board's workspace.
  await chooseWorkspace(page, 'PA')
  await expect(page).toHaveURL(/\/team\?ws=PA$/)
  await expectWorkspace(page, 'PA')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await expect(page.getByTestId('nav-manage')).not.toHaveAttribute('aria-current')
  await expect((await openManage(page)).getByRole('link', { name: 'Team' })).toHaveAttribute('href', '/team?ws=PA')
})

test('under forced colours the page you are on keeps an edge in the nav, the account menu and Menu, and the switcher marks its rows @desktop', async ({ leadPage: page }) => {
  await page.emulateMedia({ forcedColors: 'active' })
  /** The edge forced colours keep: the outline's style and width. */
  const edge = (l: Locator) => l.evaluate((e) => `${getComputedStyle(e).outlineStyle} ${getComputedStyle(e).outlineWidth}`)
  await page.goto('/w/PA/board')
  await boardReady(page)
  const nav = page.getByRole('banner').getByRole('navigation', { name: 'Main' })
  expect(await edge(nav.getByRole('link', { name: 'Board', exact: true }))).toBe('solid 2px')
  expect(await edge(page.getByTestId('nav-manage'))).not.toBe('solid 2px')

  // The switcher: the chosen row keeps the edge; the row the arrows are on
  // takes the system's highlight.
  const sw = switcher(page)
  await sw.focus()
  await page.keyboard.press('Enter')
  const list = page.getByRole('listbox', { name: 'Workspaces' })
  await page.keyboard.press('ArrowUp')
  const active = page.locator(`[id="${await sw.getAttribute('aria-activedescendant')}"]`)
  await expect(active).toHaveAttribute('data-value', 'BASIC')
  const highlight = await page.evaluate(() => {
    const probe = document.createElement('div')
    probe.style.background = 'Highlight'
    document.body.append(probe)
    const c = getComputedStyle(probe).backgroundColor
    probe.remove()
    return c
  })
  expect(await fill(active)).toBe(highlight)
  // Its words in the highlight's text colour, without the plate forced
  // colours put behind text, which would draw them on the page's ground.
  expect(await active.evaluate((e) => getComputedStyle(e).forcedColorAdjust)).toBe('none')
  expect(await edge(list.getByRole('option', { selected: true }))).toBe('solid 2px')
  await page.keyboard.press('Escape')

  // The account menu, on the account page.
  await page.goto('/me')
  await page.getByTestId('account-menu').click()
  const account = page.locator('#appbar-account')
  expect(await edge(account.getByRole('link', { name: /Your account/ }))).toBe('solid 2px')
  expect(await edge(account.getByRole('link', { name: /Personal tokens/ }))).not.toBe('solid 2px')
  await page.keyboard.press('Escape')

  // Manage, on a page of its own: the button and the page's row.
  await page.goto('/w/PA/admin/lint')
  expect(await edge(page.getByTestId('nav-manage'))).toBe('solid 2px')
  const kept = await openManage(page)
  expect(await edge(kept.getByRole('link', { name: 'Lint' }))).toBe('solid 2px')
  expect(await edge(kept.getByRole('link', { name: 'Team' }))).not.toBe('solid 2px')
  await page.keyboard.press('Escape')

  // Menu, below 1,100 pixels.
  await page.setViewportSize({ width: 1024, height: 768 })
  await page.goto('/w/PA/board')
  await boardReady(page)
  await page.getByRole('button', { name: 'Menu', exact: true }).click()
  const folded = page.locator('#appbar-nav')
  expect(await edge(folded.getByRole('link', { name: 'Board', exact: true }))).toBe('solid 2px')
  expect(await edge(folded.getByRole('link', { name: 'Team' }))).not.toBe('solid 2px')
  await page.keyboard.press('Escape')
  await page.goto('/')
  expect(await edge(page.getByTestId('phone-needs'))).toBe('solid 2px')
})
