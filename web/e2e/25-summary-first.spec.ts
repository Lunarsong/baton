// Playwright test 25 (slice 2a plan, sections 5 to 7; design 16's S8;
// appendix C4; look step plan, section 6): the summary first. A ticket with
// 200 entries and every top-screen field at its write limit, in Latin and in
// a three-byte script, in both themes, and every block at its cap with the
// approval call above the summary: at 1280x800 each block keeps within its
// C4 cap (title 2 lines, the meta line 1, goal 2, status 3, next step 2, the
// description 6 in the summary panel `ticket.html` draws (the owner's report
// F3), flags 1; At a glance's findings, questions, evidence and hand-off one
// line each, with their counts (the owner's report F3)), and each column's
// bottom is within the 800-pixel viewport. A block's lines are its text's
// height over its own line height, as the page sets it: the blend's 22 for
// body text and 34 for a ticket's title. And a ticket of 2,000 entries is
// usable within 1 s, its current-state view within 16 KB.
import type { Locator, Page } from '@playwright/test'
import { agentOn, want, type AgentSession } from './support/api'
import { claimAndRelease, move } from './support/decision'
import { expect, test, type Lead } from './support/fixtures'
import type { Baton } from './support/server'
import { addItem, addLink, addWait, goalTicket, toApproval } from './support/needs'
import { ageSummarySignal, appendAll, bytesOf, newTicket, setLook, text, type EntryInput } from './support/ticket'

type Script = 'latin' | 'cjk'

/** 200 entries: 20 open blocker findings, 20 open questions, 20 evidence keys, hand-offs, statuses and notes, every field at its limit (each body of bodyBytes). */
function entries(script: Script, n = 200, bodyBytes = 16384, addressee = 'lead'): EntryInput[] {
  const body = (i: number) => bytesOf(bodyBytes, script, `#${i} `)
  const out: EntryInput[] = []
  for (let i = 0; i < n; i++) {
    switch (i % 10) {
      case 0:
        out.push({ type: 'finding', body: body(i), fields: { severity: 'blocker', at: text(200, script, `f${i} `) } })
        break
      case 1:
        out.push({ type: 'question', body: body(i), fields: { addressee } })
        break
      case 2:
        out.push({ type: 'evidence', body: body(i), fields: { evidence_key: `key-${String(i).padStart(3, '0')}-${'k'.repeat(116)}` } })
        break
      case 3:
        out.push({
          type: 'handoff',
          body: body(i),
          fields: { stopped_at: text(400, script, `h${i} `), next: [1, 2, 3, 4].map((j) => text(150, script, `n${j} `)), work: { branch: 'fix/totals', head: '9c41e7a', paths: ['checkout/totals.go'] } },
        })
        break
      case 4:
        out.push({ type: 'status', body: body(i) })
        break
      default:
        out.push({ type: 'note', body: i % 3 === 0 ? body(i) : text(300, script, `note ${i} `) })
    }
  }
  return out
}

/**
 * The ticket at its write limits, with the flags line: the entries arrive
 * after the summary, and the summary's signal is aged past the 30 minutes
 * "summary behind" waits (design 7.1).
 *
 * With atCap, every block also reaches its cap of lines with the approval
 * call above the summary: C4's worst case. The description is a list of
 * short items, one a line, which the view's 400-character cut leaves at more
 * than its 6 lines at any width. Lead moves the ticket to awaiting-approval
 * before its entries arrive (the move refuses open blocker findings). The
 * call reads the moves from the current-state view, which its 16 KB budget
 * cuts first, so this ticket has 20 entries of 200 bytes, and the view keeps
 * its moves. Slice 2c's blocks are at their caps too (R146's DC-G3): six
 * waits (four rows and the count), eight items, four of them with what done
 * means, and the links line with a parent, a child, what it blocks, two
 * related tickets and a pull request.
 */
async function world(baton: Baton, lead: Lead, script: Script, atCap = false): Promise<{ ticket: string; impl: AgentSession }> {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const evidence = Array.from({ length: 10 }, (_, i) => ({ url: `https://ci.example.org/runs/${i}/${'r'.repeat(960)}` }))
  const notes = atCap ? Array.from({ length: 200 }, (_, i) => `- ${text(12, script, `n${i} `)}`).join('\n').slice(0, 2000) : text(2000, script, 'Notes ')
  const ticket = await newTicket(impl.session, text(200, script, 'Title '), {
    goal: text(300, script, 'Goal '),
    status: text(600, script, 'Status '),
    status_confidence: 'verified',
    status_evidence: evidence,
    next_step: text(300, script, 'Next '),
    notes,
  })
  want(await lead.web.call('PATCH', `/v1/tickets/${ticket}`, { expected_version: 1, assignees: ['impl-1', 'lead'] }), 200, 'ticket.update')
  // Having held the claim and handed off, its release moving the ticket
  // back to Ready (BAT-D50 B), impl-1's entries there are work (R386); its
  // questions go to another agent, which holds nothing up, so the ticket
  // is Not moved and its notice shows (R381).
  if (!atCap) {
    await agentOn(lead.web, 'PA', 'plan-1', 'box-d', 'implementer')
    await claimAndRelease(impl.session, ticket)
  }
  if (atCap) await toApproval(lead.web, ticket)
  await appendAll(impl.session, ticket, atCap ? entries(script, 20, 200) : entries(script, 200, 16384, 'plan-1'))
  if (atCap) {
    await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
    for (let i = 0; i < 4; i++) await addWait(lead.web, ticket, { kind: 'ticket', target: await goalTicket(lead.web, text(200, script, `Waited on ${i} `)) })
    await addWait(impl.session, ticket, { kind: 'actor', target: 'lead', reason: text(200, script, 'Reason ') })
    await addWait(lead.web, ticket, { kind: 'role', target: 'reviewer', reason: text(200, script, 'Reason ') })
    for (let i = 0; i < 8; i++) await addItem(lead.web, ticket, { text: text(200, script, `Item ${i} `), owner: 'impl-1', ...(i < 4 ? { done_when: text(200, script, `Done ${i} `) } : {}) })
    await addLink(lead.web, ticket, { kind: 'child-of', target: await goalTicket(lead.web, 'Cap: the parent') })
    await addLink(lead.web, await goalTicket(lead.web, 'Cap: a child'), { kind: 'child-of', target: ticket })
    await addLink(lead.web, await goalTicket(lead.web, 'Cap: a blocked ticket'), { kind: 'blocked-by', target: ticket })
    for (let i = 0; i < 2; i++) await addLink(lead.web, ticket, { kind: 'relates-to', target: await goalTicket(lead.web, `Cap: related ${i}`) })
    await addLink(lead.web, ticket, { kind: 'external', url: 'https://git.example.org/shop/pulls/52', url_kind: 'pull_request' })
  }
  await ageSummarySignal(baton, ticket)
  if (atCap) {
    const view = want(await lead.web.call('GET', `/v1/tickets/${ticket}`, undefined, { view: 'current' }), 200, 'ticket.get')
    expect(view.next_transitions.map((t: { label?: string }) => t.label), 'the current-state view keeps the moves the call reads').toContain('approve')
  }
  return { ticket, impl }
}

/** A box's lines: the height of its text (less its padding and border) over its own computed line height. */
async function lines(l: Locator): Promise<number> {
  return l.evaluate((e) => {
    const s = getComputedStyle(e)
    const lh = parseFloat(s.lineHeight)
    if (!s.lineHeight.endsWith('px') || !(lh > 0)) throw new Error(`a measured block sets no line height in pixels: ${s.lineHeight}`)
    const px = (v: string) => parseFloat(v) || 0
    const inner = e.getBoundingClientRect().height - px(s.paddingTop) - px(s.paddingBottom) - px(s.borderTopWidth) - px(s.borderBottomWidth)
    return inner / lh
  })
}

async function checkTopScreen(page: Page, what: string, approval = false, open = 20) {
  const left = page.getByTestId('top-left')
  const right = page.getByTestId('top-right')
  const lb = (await left.boundingBox())!
  const rb = (await right.boundingBox())!
  const meta = await page.getByTestId('header-meta').boundingBox()
  await expect(page.getByTestId('approval-call'), `${what}: the approval call`).toHaveCount(approval ? 1 : 0)

  // The measured C4 budget (ruling R35; look step plan, section 6), in the
  // run's output before any check, so a failing run still reports it: each
  // block's height, and where the header, the call and the columns start.
  const px = async (id: string) => Math.round((await page.getByTestId(id).boundingBox())?.height ?? 0)
  const top = async (id: string) => Math.round((await page.getByTestId(id).boundingBox())?.y ?? 0)
  const m = {
    headerTop: await top('ticket-title'),
    approvalTop: approval ? await top('approval-call') : 0,
    columnsTop: Math.round(lb.y),
    header: (await px('ticket-title')) + (meta!.height | 0),
    approval: approval ? await px('approval-call') : 0,
    summary: await px('summary'),
    flags: await px('flags'),
    decisions: await px('block-decisions'),
    glance: await px('glance'),
    // The Not moved notice, when the ticket has one (a missing box is not waited for).
    notice: (await page.getByTestId('ticket-not-moved-notice').count()) ? await px('ticket-not-moved-notice') : 0,
    leftBottom: Math.round(lb.y + lb.height),
    rightBottom: Math.round(rb.y + rb.height),
  }
  test.info().annotations.push({ type: 'top screen (px)', description: JSON.stringify(m) })
  console.log(`top screen, ${what} (px): ${JSON.stringify(m)}`)

  expect(rb.x, `${what}: two columns side by side`).toBeGreaterThan(lb.x + lb.width - 1)
  if (approval) {
    // Slice 2c's blocks at their caps (R146's DC-G3, as RL2-G2 reads S8): the
    // summary panel is whole in the first screen, and the links line and
    // Waits start in it; a column may end below it. Items follows the
    // summary in its column, as the activity does.
    const summaryBottom = await page.getByTestId('summary').evaluate((e) => e.getBoundingClientRect().bottom)
    expect(summaryBottom, `${what}: the summary panel is whole in the first screen`).toBeLessThanOrEqual(800)
    for (const id of ['links-line', 'waits-block']) expect(await top(id), `${what}: ${id} starts in the first screen`).toBeLessThan(800)
    expect(await top('items-block'), `${what}: Items follows the summary`).toBeGreaterThan(summaryBottom)
  } else if (m.notice > 0) {
    // A ticket flagged Not moved (R183's FC4): the notice stays under the
    // header; the summary starts in the first screen, first in the left
    // column, its goal and status in view, and its end passes the first
    // screen by at most the notice's height.
    const sb = (await page.getByTestId('summary').boundingBox())!
    expect(sb.y, `${what}: the summary starts in the first screen`).toBeLessThan(800)
    expect(Math.round(sb.y), `${what}: the summary is first in the left column`).toBe(Math.round(lb.y))
    for (const f of ['goal', 'status']) {
      const fb = (await page.locator(`[data-field="${f}"]`).boundingBox())!
      expect(fb.y + fb.height, `${what}: the ${f} is in the first screen`).toBeLessThanOrEqual(800)
    }
    expect(sb.y + sb.height, `${what}: the summary's end passes 800 pixels by at most the notice's ${m.notice}`).toBeLessThanOrEqual(800 + m.notice)
    expect(rb.y + rb.height, `${what}: the right column's bottom is within 800 pixels`).toBeLessThanOrEqual(800)
  } else {
    expect(lb.y + lb.height, `${what}: the left column's bottom is within 800 pixels`).toBeLessThanOrEqual(800)
    expect(rb.y + rb.height, `${what}: the right column's bottom is within 800 pixels`).toBeLessThanOrEqual(800)
  }

  // The header: the title in 2 lines (the owner's report F3), then one line.
  expect(await lines(page.getByTestId('ticket-title')), `${what}: title`).toBeLessThanOrEqual(2.05)
  expect(meta!.height, `${what}: the header's second line is one line`).toBeLessThanOrEqual(30)

  // The summary: goal 2, status 3, next step 2, the description 6 (audit F04,
  // block markdown; ruling R86's arithmetic, redone for the summary panel in
  // the owner's report F3); each cut shows "more".
  for (const [field, cap] of [
    ['goal', 2],
    ['status', 3],
    ['next_step', 2],
  ] as const) {
    const v = page.locator(`[data-field="${field}"]`)
    expect(await lines(v), `${what}: ${field}`).toBeLessThanOrEqual(cap + 0.05)
    await expect(page.getByTestId(`more-${field}`), `${what}: ${field} is cut`).toBeVisible()
  }
  expect(await lines(page.locator('[data-field="notes"]')), `${what}: the description`).toBeLessThanOrEqual(6.05)
  await expect(page.getByTestId('more-notes')).toBeVisible()
  await expect(page.locator('[data-field="notes"]'), `${what}: the cut description fades`).toHaveAttribute('data-cut', 'true')
  // The summary's text keeps C4's 13 lines; the panel adds its hairlines
  // and its foot (the owner's report F3), within the column's 800 pixels.
  let text = 0
  for (const f of ['goal', 'status', 'next_step', 'notes']) text += await lines(page.locator(`[data-field="${f}"]`))
  expect(text, `${what}: the summary's text`).toBeLessThanOrEqual(13.05)
  await expect(page.getByTestId('flag-behind'), `${what}: the flags line shows`).toBeVisible()
  expect(await lines(page.getByTestId('flags')), `${what}: flags`).toBeLessThanOrEqual(1.05)

  // The right column (the owner's report F3): At a glance, one line each,
  // its count at the right; each row one line of text in the blend's
  // 44-pixel row (ticket.html's .glance-row), where two lines would take 66.
  for (const [row, count] of [
    ['findings', `${open} open`],
    ['questions', `${open} open`],
    ['evidence', `${open} current`],
    ['handoff', 'by impl-1'],
  ] as const) {
    const r = page.getByTestId(`glance-${row}`)
    await expect(r, `${what}: ${row}`).toContainText(count)
    expect((await r.boundingBox())!.height, `${what}: the ${row} row is one line`).toBeLessThanOrEqual(48)
  }
}

test.describe('@desktop @webkit', () => {
  test.setTimeout(240_000)
  for (const script of ['latin', 'cjk'] as const) {
    test(`200 entries, every top-screen field at its limit, ${script === 'latin' ? 'Latin' : 'a three-byte script'}, both themes`, async ({ leadPage: page, lead, baton }) => {
      const { ticket } = await world(baton, lead, script)
      await page.goto(`/t/${ticket}`)
      await expect(page.getByTestId('summary')).toBeVisible()
      await expect(page.getByTestId('ticket-not-moved-notice')).toBeVisible()
      for (const theme of ['dark', 'light'] as const) {
        await setLook(lead, theme, { page })
        await expect(page.getByTestId('glance-findings')).toContainText('20 open')
        await expect(page.getByTestId('handoff-line')).toBeVisible()
        await checkTopScreen(page, `${script}, ${theme}`)
      }
      // impl-1 held the claim, handed off (its release moving the ticket
      // back to Ready, BAT-D50 B) and worked there, and its questions wait
      // on no person: the top screen above was measured with the Not moved
      // notice (R183's FC4). Moved on to In progress, it is not flagged,
      // and each column still ends within the first screen.
      await expect(page.getByTestId('ticket-not-moved-notice')).toHaveCount(1)
      want(await move(lead.web, ticket, 'in-progress'), 200, `${ticket} to in-progress`)
      await page.reload()
      await expect(page.getByTestId('summary')).toBeVisible()
      await expect(page.getByTestId('ticket-not-moved-notice')).toHaveCount(0)
      for (const theme of ['dark', 'light'] as const) {
        await setLook(lead, theme, { page })
        await expect(page.getByTestId('glance-findings')).toContainText('20 open')
        await checkTopScreen(page, `${script}, ${theme}, not flagged`)
      }
      // Every field opens in place: the whole status, and the notes read whole.
      await page.getByTestId('more-status').click()
      expect(await lines(page.locator('[data-field="status"]'))).toBeGreaterThan(3)
      await page.getByTestId('more-notes').click()
      await expect(page.getByTestId('summary-notes')).toContainText(text(2000, script, 'Notes ').slice(-40))
    })

    test(`every block at its cap, waiting for the viewer's approval, ${script === 'latin' ? 'Latin' : 'a three-byte script'}, both themes`, async ({ leadPage: page, lead, baton }) => {
      const { ticket } = await world(baton, lead, script, true)
      await page.goto(`/t/${ticket}`)
      await expect(page.getByTestId('summary')).toBeVisible()
      for (const theme of ['dark', 'light'] as const) {
        await setLook(lead, theme, { page })
        await expect(page.getByTestId('glance-findings')).toContainText('2 open')
        await expect(page.getByTestId('handoff-line')).toBeVisible()
        await checkTopScreen(page, `${script}, ${theme}, every block at its cap`, true, 2)
        expect(await lines(page.locator('[data-field="notes"]')), `${script}, ${theme}: the description at its cap`).toBeGreaterThan(5.95)
      }
    })
  }
})

test.describe('@desktop', () => {
  test.setTimeout(300_000)
  test('2,000 entries: the ticket is usable within 1 s, and its view within 16 KB', async ({ leadPage: page, lead }) => {
    const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
    const ticket = await newTicket(impl.session, 'Speed: a ticket of 2,000 entries', { goal: 'Usable within a second.', status: 'Many entries.', next_step: 'Read the top screen.' })
    const many: EntryInput[] = Array.from({ length: 2000 }, (_, i) =>
      i % 50 === 0
        ? { type: 'finding', body: `Finding ${i}.`, fields: { severity: 'major' } }
        : i % 25 === 0
          ? { type: 'evidence', body: `Evidence ${i}.`, fields: { evidence_key: `run-${i % 100}` } }
          : i % 10 === 0
            ? { type: 'status', body: `Status ${i}.` }
            : { type: 'note', body: `Note ${i}: ${text(120, 'latin')}` },
    )
    await appendAll(impl.session, ticket, many, 8)

    const view = await lead.web.call('GET', `/v1/tickets/${ticket}`, undefined, { view: 'current' })
    want(view, 200, 'ticket.get')
    expect(view.body.current.activity.total).toBe(2000)
    expect(JSON.stringify(view.body).length, 'the current-state view in bytes').toBeLessThanOrEqual(16384)

    // Marks when the top screen and the first page of the stream are first shown.
    await page.addInitScript(() => {
      const w = window as unknown as { __shown?: Record<string, number> }
      w.__shown = {}
      new MutationObserver(() => {
        const s = w.__shown!
        if (!s.summary && document.querySelector('[data-testid="summary"]')) s.summary = performance.now()
        if (!s.entries && document.querySelectorAll('[data-testid="entry"], [data-testid="collapsed-entry"], [data-testid="collapsed-run"]').length >= 5) s.entries = performance.now()
      }).observe(document, { childList: true, subtree: true })
    })
    // A warm-up load, as a returning user has the UI cached; then the measured one.
    await page.goto(`/t/${ticket}`)
    await expect(page.getByTestId('summary')).toBeVisible()
    await page.goto(`/t/${ticket}`)
    await expect(page.getByTestId('summary')).toBeVisible()
    await expect(page.locator('[data-testid="entry"], [data-testid="collapsed-entry"], [data-testid="collapsed-run"]').first()).toBeVisible()
    const shown = await page.evaluate(() => (window as unknown as { __shown: Record<string, number> }).__shown)
    expect(shown.summary, 'the top screen, ms after navigation').toBeLessThan(1000)
    expect(shown.entries, 'the first entries, ms after navigation').toBeLessThan(1000)
    // Older entries come a page at a time, behind Load older.
    const items = page.locator('[data-item]')
    const first = await items.count()
    await expect(page.getByTestId('stream-count')).toContainText('of 2000 entries')
    await page.getByTestId('load-older').click()
    await expect.poll(() => items.count()).toBeGreaterThan(first)
    // And it responds: the next entry takes focus, and a puts the cursor in
    // the composer at the activity's end (the owner's report F3).
    await page.keyboard.press('j')
    await expect(page.locator('[data-item]:focus')).toHaveCount(1)
    await page.keyboard.press('a')
    await expect(page.getByTestId('composer-inline').locator('textarea[name="body"]')).toBeFocused()
  })
})
