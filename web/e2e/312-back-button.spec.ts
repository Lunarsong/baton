// Playwright test 312 (BAT-284): a page a person comes back to is live again.
// The browser keeps a page that is left for another, whole, and the Back
// button brings that page back rather than loading it anew: it reads on from
// where it was, with its words and what it sent as they were. And a page
// whose server went back to an older backup reads the state it has now, also
// when its place was passed again meanwhile (BAT-285).
//
// Of Playwright's browsers only the whole Chromium keeps a page, and only
// without the switch Playwright starts it with: its WebKit and its headless
// shell load every page anew.
import type { Page, Request } from '@playwright/test'
import { cpSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { agentOn, want } from './support/api'
import { decision, raise } from './support/decision'
import { card, expect, test } from './support/fixtures'
import { goalTicket, version } from './support/needs'
import { key } from './support/ticket'

test.use({ channel: 'chromium', launchOptions: { ignoreDefaultArgs: ['--disable-back-forward-cache'] } })

const mark = (page: Page) => page.getByTestId(/^(live-mark|ticket-live|arc-live)$/).first()

/** Leaves the page for Baton's Docs by its address, does what happens meanwhile, and presses Back; the browser must have kept the page. */
async function awayAndBack(page: Page, meanwhile: () => Promise<void>) {
  await page.evaluate(() => {
    addEventListener('pageshow', (e) => ((window as unknown as { kept: boolean }).kept = e.persisted))
    const said = ((window as unknown as { said: string[] }).said = [] as string[])
    new MutationObserver(() => {
      const s = document.querySelector('[data-testid="live-mark"], [data-testid="ticket-live"]')?.getAttribute('data-state')
      if (s && said.at(-1) !== s) said.push(s)
    }).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ['data-state'] })
  })
  await page.goto('/w/PA/docs')
  await meanwhile()
  await page.evaluate(() => history.back()).catch(() => {})
  await page.waitForFunction(() => (window as unknown as { kept?: boolean }).kept === true)
}
const said = (page: Page) => page.evaluate(() => (window as unknown as { said: string[] }).said)

test('@desktop the Back button brings a page back live, with the words half written in it, and an answer held for its undo sent once', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const ticket = await goalTicket(lead.web, 'Round the cap down')
  const rename = async (title: string) => want(await impl.session.call('PATCH', `/v1/tickets/${ticket}`, { expected_version: await version(lead.web, ticket), title }), 200, 'ticket.update')

  await page.goto(`/t/${ticket}`)
  await expect(mark(page)).toHaveAttribute('data-state', 'live')
  const words = page.getByTestId('composer-inline').getByRole('textbox').first()
  await words.fill('Half a sentence about the cap')
  for (const title of ['Round the cap up', 'Leave the cap alone']) {
    await awayAndBack(page, async () => void (await rename(title)))
    await expect(page.getByTestId('ticket-title')).toContainText(title, { timeout: 8_000 })
    await expect(mark(page)).toHaveAttribute('data-state', 'live')
    await expect(words).toHaveText('Half a sentence about the cap')
    expect((await said(page)).filter((s) => s !== 'live'), 'the mark never said it was not live').toEqual([])
  }

  const d = await raise(impl.session, { question: 'Which export is sent first?' })
  await page.goto(`/d/${d.key}`)
  await page.getByTestId('decision-card').getByTestId('option').first().click()
  await page.getByTestId('send').click()
  await expect(page.getByTestId('undo')).toBeVisible()
  await awayAndBack(page, () => expect.poll(async () => (await decision(lead.web, d.key)).answers?.length).toBe(1))
  await expect(page.getByTestId('card-result')).toHaveAttribute('data-outcome', 'sent')
  await expect(page.getByTestId('undo')).toBeHidden()
  expect((await decision(lead.web, d.key)).answers).toHaveLength(1)
})

test('@desktop a board whose server was restored to an older backup shows what that holds, and says Live', async ({ leadPage: page, context, lead }) => {
  const ticket = await goalTicket(lead.web, 'Round the cap down')
  await page.goto('/w/PA/board')
  await expect(card(page, ticket)).toContainText('Round the cap down')
  await expect(mark(page)).toHaveAttribute('data-state', 'live')

  // The server as it stood at event 3. The unit tests have one whose epoch is the same, as a backup put back by hand leaves it.
  await context.setOffline(true)
  const problem = { type: 'about:blank', title: 'Validation failed', status: 400, code: 'validation_failed', detail: 'after names PA:99, beyond the latest sequence number, 3.', fix: '', retryable: false, field: 'after' }
  await page.route(/\/v1\/events(\/stream)?\?/, async (route) => {
    const after = new URL(route.request().url()).searchParams.get('after') ?? ''
    if (Number(after.split(':')[1] ?? 0) > 3) return route.fulfill({ status: 400, contentType: 'application/problem+json', body: JSON.stringify(problem) })
    // A quiet stream: nothing comes.
    if (route.request().url().includes('/stream')) return
    return route.fulfill({ json: { epoch: 'as before', events: [], next_after: 'PA:3', has_more: false } })
  })
  await page.route('**/v1/workspaces/PA/board', async (route) => {
    const r = await route.fetch()
    const text = (await r.text()).replaceAll('Round the cap down', 'Round the cap')
    await route.fulfill({ response: r, json: { ...JSON.parse(text), as_of_seq: 3 } })
  })
  await context.setOffline(false)
  await expect(card(page, ticket)).not.toContainText('down', { timeout: 10_000 })
  await expect(card(page, ticket)).toContainText('Round the cap')
  await expect(mark(page)).toHaveAttribute('data-state', 'live')
})

test('@desktop an open ticket and an open board whose server went back to a backup, and on past their place with other changes, show by themselves, once, what it holds now', async ({ leadPage: page, context, lead, baton }) => {
  test.skip(baton.engine !== 'sqlite', 'the backup is a copy of the data directory')
  test.setTimeout(120_000)
  const ticket = await goalTicket(lead.web, 'Round the cap down')
  const rename = async (title: string) => want(await lead.web.call('PATCH', `/v1/tickets/${ticket}`, { expected_version: await version(lead.web, ticket), title }), 200, 'ticket.update')
  const note = async (body: string) => want(await lead.web.call('POST', `/v1/tickets/${ticket}/entries`, { type: 'note', body, idempotency_key: key('note') }), 201, 'entry.append')
  const backup = mkdtempSync(join(tmpdir(), 'baton-e2e-backup-'))
  try {
    await baton.restart(() => cpSync(baton.dataDir, backup, { recursive: true }))
    await rename('Round the cap up')
    await note('Lost with the backup.')

    // Each page has read to the head, and holds a place there.
    const board = await context.newPage()
    const placed = (p: Page, place: RegExp) => p.waitForRequest((r) => place.test(decodeURIComponent(r.url())), { timeout: 45_000 })
    const places = [placed(page, /\/PA\/events\?.*mark=/), placed(board, /\/v1\/events.*after=.*PA:\d+-/)]
    await page.goto(`/t/${ticket}`)
    await board.goto('/w/PA/board')
    await Promise.all(places)
    await expect(page.getByTestId('ticket-title')).toContainText('Round the cap up')
    await expect(page.getByTestId('stream')).toContainText('Lost with the backup.')
    await expect(card(board, ticket)).toContainText('Round the cap up')

    // The pages cannot reach the server until it is past their place again.
    await context.setOffline(true)
    await baton.restart(() => {
      rmSync(baton.dataDir, { recursive: true, force: true })
      cpSync(backup, baton.dataDir, { recursive: true })
    })
    for (const title of ['Round the cap', 'Leave the cap', 'Leave the cap alone']) await rename(title)
    await note('Written since.')
    const reads: string[] = []
    const count = (name: string, of: (url: string) => boolean) => (r: Request) => void (of(decodeURIComponent(r.url())) && reads.push(name))
    page.on('request', count('history', (u) => u.includes('types=ticket.*,summary.*')))
    board.on('request', count('board', (u) => u.endsWith('/v1/workspaces/PA/board')))
    await context.setOffline(false)

    await expect(page.getByTestId('ticket-title')).toContainText('Leave the cap alone', { timeout: 20_000 })
    await expect(card(board, ticket)).toContainText('Leave the cap alone', { timeout: 20_000 })
    for (const p of [page, board]) await expect(mark(p)).toHaveAttribute('data-state', 'live')

    // Line for line what a page opened now shows.
    const lines = async (p: Page) => ({
      history: await p.getByTestId('activity').locator('li > div:first-child').allTextContents(),
      stream: await p.getByTestId('entry-body').allTextContents(),
    })
    const anew = await context.newPage()
    await anew.goto(`/t/${ticket}`)
    for (const p of [page, anew]) await p.getByTestId('history').locator('summary').click()
    await expect(anew.getByTestId('activity').locator('li')).toHaveCount(4)
    await expect(anew.getByTestId('entry-body')).toHaveText(['Written since.'])
    await expect.poll(() => lines(page)).toEqual(await lines(anew))
    // And then follows on.
    await rename('Leave the cap as it is')
    await expect(page.getByTestId('ticket-title')).toContainText('as it is')
    await expect(page.getByTestId('activity').locator('li')).toHaveCount(5)
    await expect(card(board, ticket)).toContainText('as it is')
    expect(reads.filter((r) => r === 'history'), 'the history was read once').toHaveLength(1)
    expect(reads.filter((r) => r === 'board'), 'the board once for the backup, once for the change after').toHaveLength(2)
  } finally {
    rmSync(backup, { recursive: true, force: true })
  }
})
