// The end-to-end tests' fixtures: a fresh baton serve per test (with
// --demo's Project A unless a file says test.use({ demo: false }), and
// public_url on 127.0.0.1 unless it says test.use({ publicHost }), and A13's
// limits at the maximum unless it says test.use({ defaultRates: true })), the
// browser pointed at it, and lead, the first operator, signed in through the
// real setup link in both the API client and the browser.
//
// Every page is also watched: a content-security-policy violation, a
// request to another origin, or an uncaught page error fails the test
// (Playwright test 14's checks, on every path the suite walks).
import { test as base, expect, type Browser, type Page } from '@playwright/test'
import { setupOperator, type WebClient } from './api'
import { startBaton, type Baton } from './server'

export interface Lead {
  web: WebClient
  password: string
  /** The setup link's token that setup spent. */
  setupToken: string
}

/** Every context the browser makes keeps a timer going in its pages. */
function awake(browser: Browser): Browser {
  const make = browser.newContext.bind(browser)
  browser.newContext = async (options) => {
    const context = await make(options)
    await context.addInitScript(() => void setInterval(() => {}, 250))
    return context
  }
  return browser
}

interface Fixtures {
  demo: boolean
  publicHost: '127.0.0.1' | 'localhost'
  defaultRates: boolean
  /** A directory of CLI builds the server serves at /cli/ (BATON_CLI_DIR); none by default. */
  cliDir: string
  baton: Baton
  lead: Lead
  /** The page, signed in as lead. */
  leadPage: Page
  pageWatch: void
}

export const test = base.extend<Fixtures>({
  // Playwright's cut-down Chromium can stop running a page right after a fill
  // or a press, with nothing left to do, until the page's next timer: 8 times
  // in some 2,900 rounds, for up to a minute. With a timer it did not in 1,800
  // rounds, nor did the whole browser without one in 3,800 (BAT-272).
  browser: [async ({ browser, browserName }, use) => use(browserName === 'chromium' ? awake(browser) : browser), { scope: 'worker' }],

  demo: [true, { option: true }],
  publicHost: ['127.0.0.1', { option: true }],
  defaultRates: [false, { option: true }],
  cliDir: ['', { option: true }],

  // Its own time to start and stop: on a busy computer a start can take most of a test's minute.
  baton: [
    async ({ demo, publicHost, defaultRates, cliDir }, use, testInfo) => {
      const b = await startBaton({ demo, publicHost, defaultRates, cliDir })
      await use(b)
      if (testInfo.status !== testInfo.expectedStatus) await testInfo.attach('baton serve log', { body: b.log(), contentType: 'text/plain' })
      await b.stop()
    },
    { timeout: 120_000 },
  ],

  baseURL: async ({ baton }, use) => {
    await use(baton.url)
  },

  lead: async ({ baton }, use) => {
    await use(await setupOperator(baton))
  },

  leadPage: async ({ page, context, lead, baton }, use) => {
    await context.addCookies([lead.web.browserCookie(baton.url)])
    await use(page)
  },

  pageWatch: [
    async ({ page, baton, browserName }, use) => {
      const origin = new URL(baton.url).origin
      const problems: string[] = []
      page.on('console', (m) => {
        const t = m.text()
        if (t.startsWith(violationTag)) {
          const v = JSON.parse(t.slice(violationTag.length)) as Violation
          if (!browserNoise(browserName, v)) problems.push(`CSP violation: ${JSON.stringify(v)}`)
          return
        }
        // WebKit's own console line carries no detail; its events are read above.
        if (m.type() === 'error' && /Content Security Policy/i.test(t) && browserName !== 'webkit') problems.push(`CSP: ${t}`)
      })
      const host = new URL(baton.url).host
      page.on('pageerror', (e) => {
        if (cancelledByNavigation(browserName, host, e.message)) return
        problems.push(`page error: ${e.message}`)
      })
      page.on('request', (r) => {
        const u = r.url()
        if (u.startsWith('data:') || u.startsWith('blob:') || u.startsWith('about:')) return
        if (new URL(u).origin !== origin) problems.push(`request off the origin: ${u}`)
      })
      await page.addInitScript((tag) => {
        document.addEventListener('securitypolicyviolation', (e) => {
          const t = e.target as Element | null
          console.log(
            tag +
              JSON.stringify({
                directive: e.violatedDirective,
                blocked: e.blockedURI,
                source: e.sourceFile,
                line: e.lineNumber,
                column: e.columnNumber,
                target: t && 'tagName' in t ? t.tagName : '',
              }),
          )
        })
      }, violationTag)
      await use()
      expect(problems, 'no CSP violation, request off the origin or page error').toEqual([])
    },
    { auto: true },
  ],
})

export { expect }

const violationTag = 'baton-e2e:csp '

interface Violation {
  directive: string
  blocked: string
  source: string
  line: number
  column: number
  target: string
}

/**
 * Reports a browser makes of its own doing, not the page's. Playwright's
 * WebKit build reports style-src-attr whenever a script creates a <select>
 * (document.createElement("select") alone, on an empty page), and
 * style-src-elem for a style sheet it injects itself, with no source file.
 * Both were reproduced on a bare page under the same policy. When React
 * creates the select, it is not yet in the document, so the report's
 * target is the document (no tag name): slice 2b's e2e/35 on WebKit got
 * six such reports, each at React's createElement("select") in the bundle.
 * Chromium runs every check with nothing skipped.
 */
function browserNoise(browser: string, v: Violation): boolean {
  if (browser !== 'webkit') return false
  if (v.directive === 'style-src-attr' && v.blocked === 'inline' && (v.target === 'SELECT' || v.target === '')) return true
  if (v.directive === 'style-src-elem' && v.source === '' && v.blocked === 'inline') return true
  return false
}

/** The board's card for a key. */
export function card(page: Page, key: string) {
  return page.locator(`[data-testid="card"][data-key="${key}"]`)
}

/** A board column's drop area (in the first lane). */
export function column(page: Page, state: string) {
  return page.locator(`[data-testid="column"][data-state="${state}"]`).first()
}

/**
 * Drags a card onto a column with the mouse, as a person does. The board
 * scrolls sideways; a browser scrolls it during a drag, but Playwright's
 * emulated drag does not, so both ends are brought into view first.
 */
export async function dragCard(page: Page, key: string, state: string) {
  const src = card(page, key)
  const dst = column(page, state)
  await src.scrollIntoViewIfNeeded()
  await dst.scrollIntoViewIfNeeded()
  const a = await src.boundingBox()
  const b = await dst.boundingBox()
  const width = page.viewportSize()?.width ?? 0
  const inView = (x: number) => x > 0 && x < width
  if (!a || !b || !inView(a.x + a.width / 2) || !inView(b.x + b.width / 2)) throw new Error(`${key} and the ${state} column are not both in view`)
  await page.mouse.move(a.x + a.width / 2, a.y + Math.min(20, a.height / 2))
  await page.mouse.down()
  await page.mouse.move(b.x + b.width / 2, b.y + 40, { steps: 12 })
  await page.mouse.up()
}

/**
 * Shows a state's column, named by its key: on a phone, which shows one
 * column at a time, by picking its tab.
 */
export async function showColumn(page: Page, state: string) {
  const tabs = page.getByRole('tablist', { name: 'States' })
  if (await tabs.isVisible()) await tabs.locator(`[role="tab"][data-value="${state}"]`).click()
}

/** The app bar's workspace switcher. */
export function switcher(page: Page) {
  return page.getByTestId('workspace-switcher')
}

/** Expects the switcher to show a workspace: its key, '*' for All workspaces, or '' for none. */
export async function expectWorkspace(page: Page, key: string) {
  await expect(switcher(page)).toHaveAttribute('data-value', key)
}

/** Chooses a workspace in the switcher's list, by its key or '*' for All workspaces, with the mouse. */
export async function chooseWorkspace(page: Page, key: string) {
  await switcher(page).click()
  await page.getByRole('listbox', { name: 'Workspaces' }).locator(`[role="option"][data-value="${key}"]`).click()
}

/** Waits until the board is shown and its live feed is connected. */
export async function boardReady(page: Page) {
  await expect(page.getByTestId('board')).toBeVisible()
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
}

/**
 * WebKit reports a same-origin fetch that a navigation cancels as a page
 * error, "<url> due to access control checks.": a test that leaves a page
 * while its reads are in flight. A loop of 40 navigations from a ticket
 * page to the board gave 23 such reports, each for one of this server's
 * own /v1/ reads, 20 to 34 ms after the navigation began. Only that report,
 * on WebKit, for this server's API, is skipped; a request to any other
 * origin still fails the test.
 */
function cancelledByNavigation(browser: string, host: string, message: string): boolean {
  return browser === 'webkit' && message.endsWith(' due to access control checks.') && message.includes(`${host}/v1/`)
}
