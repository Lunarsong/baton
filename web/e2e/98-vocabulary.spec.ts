// Playwright test 98 (RC2-06): every page, as an operator and then as PA's
// admin, on a desktop and on a phone, with the signed-out pages first. It
// records every request's path, every JSON body sent and received, and
// every page's visible text, one JSON record per line ({"page", "kind",
// "value"}), in the file BATON_RECORDED_PAGES names (this run's own output
// file when it is unset), and checks that it recorded each page.
// tools/namescan's TestRecordedPages then scans that file for the
// vocabulary the product no longer uses, by fingerprint, so this spec names
// no word. The world is seeded only from tracked source: the demo, the
// agents, a waiting connection and request, a proposal, a decision and an
// unused invitation.
import { appendFileSync } from 'node:fs'
import type { Page } from '@playwright/test'
import { agentOn, connectionPath, humanOn, want } from './support/api'
import { askToEnrol, propose } from './support/approve'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'

interface Recorded {
  page: string
  kind: 'request' | 'body' | 'text'
  value: unknown
}

/** Records what one page sends and receives on the server's own origin, under the path it is on. */
function recorder(page: Page, origin: string, out: Recorded[]) {
  let current = ''
  const pending: Promise<void>[] = []
  page.on('request', (r) => {
    const u = new URL(r.url())
    if (u.origin !== origin) return
    out.push({ page: current, kind: 'request', value: `${r.method()} ${u.pathname}${u.search}` })
    const body = r.postData()
    if (body) out.push({ page: current, kind: 'body', value: jsonOr(body) })
  })
  page.on('response', (resp) => {
    const u = new URL(resp.url())
    if (u.origin !== origin || !/json/.test(resp.headers()['content-type'] ?? '')) return
    const at = current
    pending.push(
      resp.text().then(
        (t) => void out.push({ page: at, kind: 'body', value: jsonOr(t) }),
        () => undefined,
      ),
    )
  })
  return {
    /** Opens a path, waits for its heading and its reads (no loading shapes left), and records its visible text. */
    async visit(path: string) {
      current = path
      await page.goto(path)
      await page.locator('h1').first().waitFor({ timeout: 15_000 })
      await expect(page.getByTestId('skeleton'), path).toHaveCount(0, { timeout: 15_000 })
      await page.waitForTimeout(600)
      out.push({ page: path, kind: 'text', value: `${await page.title()}\n${await page.locator('body').innerText()}` })
    },
    /** Waits for the bodies still being read, at most 10 seconds (a held long-poll may never answer). */
    async settle() {
      await Promise.race([Promise.all(pending), new Promise((done) => setTimeout(done, 10_000))])
    },
  }
}

function jsonOr(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch {
    return text
  }
}

test('every page, as an operator and as PA’s admin, records what it sent and showed for the vocabulary scan', async ({ page, context, browser, lead, baton }, info) => {
  test.setTimeout(240_000)
  const origin = new URL(baton.url).origin

  // The world: each kind of thing a page shows.
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'propose'])
  want(await lead.web.call('POST', '/v1/agents/impl-1/connections', { host_label: 'box-b', workspaces: ['PA'], scopes: ['read'], responsible: 'lead' }), 201, 'connection.add')
  const ask = await askToEnrol(baton, { agent: 'coord-2', newAgent: true, host: 'box-n' })
  const conn = want(await lead.web.call('GET', connectionPath('impl-1', impl.connectionId)), 200, 'connection.get').connection
  const proposalKey = await propose(coord.session, 'PA', 'connection.update', { expected_version: conn.version, scopes: ['read', 'write', 'decide'] }, { handle: 'impl-1', id: impl.connectionId }, 'impl-1 answers technical decisions on box-a.')
  const d = await raise(impl.session)
  want(await lead.web.call('POST', '/v1/people', { handle: 'new-1' }), 201, 'person.create')
  want(await lead.web.call('POST', '/v1/workspaces/PA/members', { handle: 'new-1', access: 'member', roles: [] }), 201, 'member.add')
  const adm = await humanOn(lead.web, 'PA', 'adm-1', 'admin')

  const signedIn = [
    '/',
    '/w/PA/board',
    '/w/PA/new',
    '/w/PA/decide/new',
    '/decide',
    '/decide?tab=approve',
    `/d/${d.key}`,
    '/approve',
    `/approve/${ask.id}`,
    `/p/${proposalKey}`,
    '/w/PA/admin/config',
    '/w/PA/admin/grants',
    '/team',
    '/team?ws=PA&open=all',
    '/t/PA-1',
    '/me',
    '/me/tokens',
    '/admin',
    '/no/such/page',
  ]
  const signedOut = ['/login', '/setup', '/invite', '/reset']
  const records: Recorded[] = []
  const walked: string[] = []

  // Signed out.
  const out = await browser.newContext({ baseURL: baton.url, viewport: page.viewportSize() ?? undefined })
  const outPage = await out.newPage()
  const outRec = recorder(outPage, origin, records)
  for (const path of signedOut) {
    await outRec.visit(path)
    walked.push(path)
  }
  await outRec.settle()
  await out.close()

  // The operator, then PA's admin.
  const rec = recorder(page, origin, records)
  for (const who of [lead.web, adm]) {
    await context.clearCookies()
    await context.addCookies([who.browserCookie(baton.url)])
    for (const path of signedIn) await rec.visit(path)
    walked.push(...signedIn)
  }
  await rec.settle()

  // Each page was recorded, with its words.
  for (const path of new Set(walked)) {
    const text = records.filter((r) => r.page === path && r.kind === 'text').map((r) => String(r.value).trim())
    expect(text.length, path).toBeGreaterThan(0)
    expect(text.every((t) => t.length > 0), path).toBe(true)
  }
  expect(records.some((r) => r.kind === 'request' && String(r.value).startsWith('GET /v1/'))).toBe(true)
  expect(records.some((r) => r.kind === 'body')).toBe(true)

  // One write, so that the desktop's and the phone's runs never interleave.
  const file = process.env.BATON_RECORDED_PAGES || info.outputPath('recorded-pages.jsonl')
  appendFileSync(file, records.map((r) => JSON.stringify({ ...r, project: info.project.name })).join('\n') + '\n')
})
