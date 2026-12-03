// A document's history (design-docs plan, section 6; doc-history.html,
// design-docs-phone.html; BAT-D49, BAT-D52, R338): the head's History
// button opens every version, newest first, with who made it, an agent's
// approval with its session, a person's approval with edits and a restore.
// Two versions chosen are compared by section and by word, the list beside
// the diff on a wide screen and above it on a phone; a diff past 32 KB says
// what it left out and how to read it. Restore… asks first, then saves a new
// version and keeps the ones between. A viewer reads and never restores.
import AxeBuilder from '@axe-core/playwright'
import type { Page } from '@playwright/test'
import { agentOn, humanOn, want, type WebClient } from './support/api'
import { expect, test } from './support/fixtures'

const TEXT = '## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## What a guest sees\n\nThe payment step offers Continue as a guest beside sign-in.\n\n## What we leave out\n\n- A hidden account per email.\n'

interface Doc {
  key: string
  sections: { id: string; heading: string }[]
}

async function newDoc(web: WebClient, text = TEXT): Promise<Doc> {
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const key = (r.body as { doc: string }).doc
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { outline: { id: string; heading: string }[] }
  return { key, sections: read.outline }
}

async function save(web: WebClient, key: string, version: number, text: string, note: string) {
  want(await web.call('PUT', `/v1/workspaces/PA/docs/${key}`, { expected_version: version, text, note }), 200, 'doc.save')
}

function row(page: Page, n: number) {
  return page.locator(`[data-testid="doc-version"][data-version="${n}"]`)
}

async function box(sel: ReturnType<Page['locator']>) {
  const b = await sel.boundingBox()
  expect(b, 'on screen').not.toBeNull()
  return b!
}

test('History lists every version with who made it and its approver, and compares two by section and by word', async ({ leadPage: page, lead }) => {
  const doc = await newDoc(lead.web)
  const guest = doc.sections.find((s) => s.heading === 'What a guest sees')!
  const v2 = TEXT.replace('offers Continue as a guest beside sign-in', 'puts the email field first, then Continue as a guest')
  await save(lead.web, doc.key, 1, v2, 'The email field first')
  // plan-1 proposes; review-1, an agent at Edit and approve, approves from its session.
  const plan = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write'])
  const review = await agentOn(lead.web, 'PA', 'review-1', 'box-r', 'coordinator', ['read', 'write', 'arcs_approve'])
  const v3 = v2.replace('- A hidden account per email.', '- A hidden account per email.\n- Saved cards for guests.')
  const leave = doc.sections.find((s) => s.heading === 'What we leave out')!
  const p1 = want(await plan.session.call('POST', `/v1/workspaces/PA/docs/${doc.key}/proposals`, { read: 2, text: v3, sections: [leave.id], reason: 'Saved cards stay out too.', idempotency_key: `p1-${doc.key}` }), 201, 'doc.propose') as { proposal: string }
  want(await review.session.call('PUT', `/v1/workspaces/PA/docs/${doc.key}`, { expected_version: 2, text: v3, proposal: p1.proposal, idempotency_key: `a1-${doc.key}` }), 200, 'doc.save approving')
  // plan-1 proposes again; lead approves it with edits of their own.
  const v4p = v3.replace('A shopper without an account', 'A first-time shopper')
  const problem = doc.sections.find((s) => s.heading === 'The problem')!
  const p2 = want(await plan.session.call('POST', `/v1/workspaces/PA/docs/${doc.key}/proposals`, { read: 3, text: v4p, sections: [problem.id], reason: 'Who stops.', idempotency_key: `p2-${doc.key}` }), 201, 'doc.propose') as { proposal: string }
  const v4 = v3.replace('A shopper without an account', 'A first-time shopper with no account')
  want(await lead.web.call('PUT', `/v1/workspaces/PA/docs/${doc.key}`, { expected_version: 3, text: v4, proposal: p2.proposal, edited: true }), 200, 'doc.save edited')
  want(await lead.web.call('POST', `/v1/workspaces/PA/docs/${doc.key}/restore`, { of: 1, expected_version: 4 }), 200, 'doc.restore')

  await page.goto(`/w/PA/docs/${doc.key}`)
  await page.getByTestId('doc-history-button').click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/docs/${doc.key}/history$`))
  await expect(page.getByRole('heading', { level: 1, name: 'History' })).toBeVisible()
  // The house page's width, as doc-history.html draws it, not the board's wide frame.
  await expect(page.getByTestId('doc-history-page'), 'History at the house width').toHaveAttribute('data-page-frame', '')
  await expect(page.getByTestId('doc-version')).toHaveCount(5)
  await expect(row(page, 5)).toContainText('current')
  await expect(row(page, 5)).toContainText('restore')
  await expect(row(page, 5)).toContainText('restored version 1')
  await expect(row(page, 4)).toContainText('approved with edits by lead')
  await expect(row(page, 4)).toContainText(p2.proposal)
  await expect(row(page, 3)).toContainText('plan-1')
  await expect(row(page, 3)).toContainText('approved by review-1, an agent')
  await expect(row(page, 3).getByTestId('doc-version-session')).toContainText(/In session .*…/)
  await expect(row(page, 2)).toContainText('The email field first')
  await expect(row(page, 2)).not.toContainText('approved')

  // The two newest open compared; versions 1 and 2 are chosen instead.
  await expect(page.getByTestId('doc-compare')).toContainText('Version 4 to version 5')
  await row(page, 5).getByTestId('doc-version-pick').click()
  await row(page, 4).getByTestId('doc-version-pick').click()
  await row(page, 1).getByTestId('doc-version-pick').click()
  await row(page, 2).getByTestId('doc-version-pick').click()
  await expect(page.getByTestId('doc-compare')).toContainText('Version 1 to version 2')
  await page.getByTestId('doc-compare-button').click()
  await expect(page.getByTestId('doc-compare-count')).toHaveText('1 section changed')
  const changed = page.locator(`[data-testid="doc-diff-section"][data-section="${guest.id}"]`)
  await expect(changed).toContainText('What a guest sees')
  await expect(changed).toContainText('changed')
  // Each run of words taken out or put in is marked, with words for a screen reader.
  await expect(changed.locator('del').first()).toContainText('Taken out:')
  await expect(changed.locator('del', { hasText: 'offers' })).toHaveCount(1)
  await expect(changed.locator('ins').first()).toContainText('Put in:')
  await expect(changed.locator('ins', { hasText: 'puts the email field first' })).toHaveCount(1)
  // The card draws the heading; the words start after it.
  await expect(changed.locator('p')).not.toContainText('##')
  await expect(page.getByTestId('doc-diff')).toContainText('Sections 1 and 3 are unchanged.')

  const list = await box(page.getByTestId('doc-versions'))
  const diff = await box(page.getByTestId('doc-diff'))
  if ((page.viewportSize()?.width ?? 1280) >= 1000) {
    expect(list.x + list.width, 'the list sits left of the diff').toBeLessThanOrEqual(diff.x)
    expect(list.width).toBeCloseTo(360, -1)
  } else {
    expect(list.y + list.height, 'the list sits above the diff').toBeLessThanOrEqual(diff.y)
    // On a phone Compare sits in a bar under the list (design-docs-phone.html, 5), kept on screen as the page scrolls.
    const bar = await box(page.getByTestId('doc-compare-button'))
    expect(bar.y, 'Compare under the list').toBeGreaterThanOrEqual(list.y + list.height)
    expect(bar.y + bar.height, 'Compare on screen').toBeLessThanOrEqual(page.viewportSize()?.height ?? 844)
    expect(await page.getByTestId('doc-compare').evaluate((e) => getComputedStyle(e.parentElement!).position)).toBe('sticky')
  }
  const axe = await new AxeBuilder({ page }).include('main').analyze()
  expect(axe.violations).toEqual([])
})

test('Restore… asks first, then saves a new version and keeps the ones between', async ({ leadPage: page, lead }) => {
  const doc = await newDoc(lead.web)
  await save(lead.web, doc.key, 1, TEXT.replace('sign-up step', 'sign-up wall'), 'Wall')
  await save(lead.web, doc.key, 2, TEXT.replace('sign-up step', 'account step'), 'Account step')

  await page.goto(`/w/PA/docs/${doc.key}/history`)
  await expect(page.getByTestId('doc-version')).toHaveCount(3)
  await expect(row(page, 3).getByTestId('doc-version-more'), 'the current version has nothing to restore').toHaveCount(0)
  await row(page, 1).getByRole('button', { name: 'More for version 1' }).click()
  await page.getByTestId('doc-restore-open').click()
  const dialog = page.getByTestId('doc-restore')
  await expect(dialog.getByRole('heading', { name: 'Restore version 1?' })).toBeVisible()
  await expect(dialog).toContainText('This saves version 4 with version 1’s text and pictures. Versions 2 to 3 stay in the history, and comments stay on their sections.')
  const axe = await new AxeBuilder({ page }).include('[data-testid="doc-restore"]').analyze()
  expect(axe.violations).toEqual([])
  // Cancel restores nothing.
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(dialog).toHaveCount(0)
  // Focus goes back to the row's More button, whose menu opened the question (R348).
  await expect(row(page, 1).getByRole('button', { name: 'More for version 1' })).toBeFocused()
  await expect(page.getByTestId('doc-version')).toHaveCount(3)

  await row(page, 1).getByRole('button', { name: 'More for version 1' }).click()
  await page.getByTestId('doc-restore-open').click()
  await page.getByTestId('doc-restore-confirm').click()
  await expect(page.getByTestId('doc-restore')).toHaveCount(0)
  await expect(page.getByTestId('doc-restored')).toContainText('Version 4 restores version 1')
  await expect(page.getByTestId('doc-version')).toHaveCount(4)
  await expect(row(page, 4)).toContainText('current')
  await expect(row(page, 4)).toContainText('restored version 1')
  await expect(row(page, 2)).toBeVisible()
  await expect(row(page, 3)).toBeVisible()
  const read = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc.key}?section=${doc.sections[0]!.id}`), 200, 'doc.read') as { version: number; text: string }
  expect(read.version).toBe(4)
  expect(read.text).toContain('sign-up step')
})

test('Older versions reads the next page of the history under the first', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const doc = await newDoc(lead.web)
  // Saves until doc.history has a next page, wherever its page ends.
  let first = 0
  for (let v = 1; v < 200; v++) {
    await save(lead.web, doc.key, v, TEXT.replace('sign-up step', `sign-up step ${v}`), `Save ${v}`)
    const h = want(await lead.web.call('GET', `/v1/workspaces/PA/docs/${doc.key}/versions`), 200, 'doc.history') as { versions: unknown[]; next?: string }
    if (h.next) {
      first = h.versions.length
      break
    }
  }
  expect(first, 'the history pages').toBeGreaterThan(0)
  await page.goto(`/w/PA/docs/${doc.key}/history`)
  await expect(page.getByTestId('doc-version')).toHaveCount(first)
  await page.getByTestId('doc-versions-older').click()
  await expect(row(page, 1)).toBeVisible()
  expect(await page.getByTestId('doc-version').count()).toBeGreaterThan(first)
})

test('A diff past 32 KB says how many sections it left out and how to read them; a viewer never restores', async ({ lead, baton, browser }, info) => {
  const words = (w: string) => Array.from({ length: 1400 }, (_, i) => `${w}${i}`).join(' ')
  const big = (w: string) => ['## One', '## Two', '## Three', '## Four'].map((h) => `${h}\n\n${words(w)}\n`).join('\n')
  const doc = await newDoc(lead.web, big('alpha'))
  await save(lead.web, doc.key, 1, big('beta'), 'Every section rewritten')
  const viewer = await humanOn(lead.web, 'PA', 'pat', 'viewer')
  const ctx = await browser.newContext({ ...info.project.use, baseURL: baton.url })
  await ctx.addCookies([viewer.browserCookie(baton.url)])
  const page = await ctx.newPage()
  await page.goto(`/w/PA/docs/${doc.key}/history`)
  await expect(page.getByTestId('doc-version')).toHaveCount(2)
  await expect(page.getByTestId('doc-version-more')).toHaveCount(0)
  await expect(page.getByTestId('doc-diff-section').first()).toBeVisible()
  const shown = await page.getByTestId('doc-diff-section').count()
  expect(shown).toBeLessThan(4)
  await expect(page.getByTestId('doc-diff-more')).toContainText(`${4 - shown} more section`)
  await expect(page.getByTestId('doc-compare-count')).toContainText(`${4 - shown} more`)
  await ctx.close()
})
