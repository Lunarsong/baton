// Playwright test 55 (R161; ticket-2c.html's row menus): undoing a wait, a
// link and an item from the web, on a desktop and on a phone. A wait's
// row menu holds Cancel… on a wait someone else added and Withdraw… on one
// the viewer added by hand, each asking why before it sends (wait.cancel,
// wait.withdraw); an approval wait has no menu, so it offers no Cancel. The
// links line's menu lists Remove… for the parent and each link
// (link.remove); an item's menu holds Drop…, which asks why (item.update's
// dropped). Each checks what the server holds afterwards, not only the page.
import { agentOn, want } from './support/api'
import { expect, test } from './support/fixtures'
import { addItem, addLink, addWait, goalTicket } from './support/needs'
import { key as idemKey, openTicket } from './support/ticket'

type Lead = { web: { call: (m: string, p: string, b?: unknown, q?: Record<string, string | number>) => Promise<{ status: number; body: any }> } }

const wait = async (lead: Lead, t: string, id: string) => want(await lead.web.call('GET', `/v1/tickets/${t}/waits/${id}`), 200, 'wait.get').wait

test('Cancel… on a wait someone else added asks why, sends nothing until it has words, and cancels it as the person on the web', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Undo: a ticket that waits on another')
  const other = await goalTicket(lead.web, 'Undo: the ticket it waits on')
  const w = await addWait(impl.session, t, { kind: 'ticket', target: other, reason: 'the tax rule lands first' })

  await openTicket(page, t)
  const row = page.getByTestId('waits-block').locator(`[data-testid="wait-row"][data-id="${w.id}"]`)
  await row.getByTestId('wait-menu').click()
  // impl-1 added it, so the menu offers Cancel…, not Withdraw….
  await expect(row.getByTestId('wait-cancel')).toContainText('Cancel…')
  await expect(row.getByTestId('wait-withdraw')).toHaveCount(0)
  await row.getByTestId('wait-cancel').click()

  const dialog = page.getByTestId('wait-undo')
  await expect(dialog.getByRole('heading')).toHaveText(`Cancel the wait on ${other}?`)
  await expect(dialog.getByTestId('wait-undo-subject')).toHaveText(`${t} waits on ${other} · the tax rule lands first`)
  await expect(dialog).toContainText(`Added by impl-1`)
  // The reason is required: Cancel the wait stays off until it has words.
  const send = page.getByTestId('wait-undo-send')
  await expect(send).toHaveText('Cancel the wait')
  await expect(send).toBeDisabled()
  // Keep the wait sends nothing.
  await page.getByTestId('wait-undo-keep').click()
  await expect(dialog).toHaveCount(0)
  expect((await wait(lead, t, w.id)).state).toBe('open')

  await row.getByTestId('wait-menu').click()
  await row.getByTestId('wait-cancel').click()
  await expect(send).toBeDisabled()
  await dialog.getByTestId('wait-undo-reason').fill('   ')
  await expect(send).toBeDisabled()
  await dialog.getByTestId('wait-undo-reason').fill('Settled in the review instead.')
  await expect(send).toBeEnabled()
  await send.click()
  await expect(dialog).toHaveCount(0)
  await expect(row).toHaveCount(0)
  const after = await wait(lead, t, w.id)
  expect(after.state).toBe('cancelled')
  expect(after.cancel_reason).toBe('Settled in the review instead.')
  expect(after.closed.by).toMatchObject({ handle: 'lead', credential: 'web_session' })
})

test('Withdraw… on a wait the viewer added takes it back, with its reason and an idempotency key', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const t = await goalTicket(lead.web, 'Undo: a ticket with a wait lead added')
  const w = await addWait(lead.web, t, { kind: 'role', target: 'reviewer', reason: 'name the cap in the terms page' })

  await openTicket(page, t)
  const row = page.getByTestId('waits-block').locator(`[data-testid="wait-row"][data-id="${w.id}"]`)
  await row.getByTestId('wait-menu').click()
  // lead added it by hand: Withdraw…, and no Cancel… beside it.
  await expect(row.getByTestId('wait-withdraw')).toContainText('Withdraw…')
  await expect(row.getByTestId('wait-cancel')).toHaveCount(0)
  await row.getByTestId('wait-withdraw').click()

  const dialog = page.getByTestId('wait-undo')
  await expect(dialog.getByRole('heading')).toHaveText('Withdraw your wait on role reviewer?')
  await expect(dialog.getByTestId('wait-undo-subject')).toHaveText('reviewer: name the cap in the terms page')
  const send = page.getByTestId('wait-undo-send')
  await expect(send).toHaveText('Withdraw the wait')
  await expect(send).toBeDisabled()
  await dialog.getByTestId('wait-undo-reason').fill('Added on the wrong ticket.')
  const sent = page.waitForRequest((r) => r.method() === 'POST' && r.url().endsWith(`/v1/tickets/${t}/waits/${w.id}/withdraw`))
  await send.click()
  const body = (await sent).postDataJSON()
  expect(body).toMatchObject({ reason: 'Added on the wrong ticket.' })
  expect(body.idempotency_key).toMatch(/^web:[0-9A-Z]{26}$/)
  await expect(dialog).toHaveCount(0)
  await expect(row).toHaveCount(0)
  const after = await wait(lead, t, w.id)
  expect(after.state).toBe('cancelled')
  expect(after.cancel_reason).toBe('Added on the wrong ticket.')
})

test('an approval wait has no row menu, so it offers no Cancel; the other waits on its ticket do', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const t = board.columns.find((c: { state: string }) => c.state === 'awaiting-approval')?.cards?.[0]?.key
  expect(t, 'the demo has a ticket in awaiting-approval').toBeTruthy()
  await addWait(impl.session, t, { kind: 'actor', target: 'lead', reason: 'confirm the email wording' })

  await openTicket(page, t)
  const waits = page.getByTestId('waits-block')
  const approval = waits.locator('[data-testid="wait-row"][data-kind="approval"]')
  await expect(approval).toBeVisible()
  await expect(approval).toContainText('to leave Awaiting approval')
  await expect(approval.getByTestId('wait-menu')).toHaveCount(0)
  await expect(page.getByTestId('wait-cancel')).toHaveCount(0)
  // The actor wait beside it has its menu, and it offers Cancel….
  const actor = waits.locator('[data-testid="wait-row"][data-kind="actor"]')
  await actor.getByTestId('wait-menu').click()
  await expect(actor.getByTestId('wait-cancel')).toBeVisible()
  await expect(approval.getByTestId('wait-cancel')).toHaveCount(0)
})

test('Remove on the links line takes off a link, then the parent, each asking first; what it blocks is left to that ticket’s Waits', async ({ leadPage: page, lead }) => {
  const t = await goalTicket(lead.web, 'Undo: a ticket with links')
  const parent = await goalTicket(lead.web, 'Undo: its parent')
  const related = await goalTicket(lead.web, 'Undo: a related ticket')
  const blocked = await goalTicket(lead.web, 'Undo: a ticket that waits on it')
  await addLink(lead.web, t, { kind: 'child-of', target: parent })
  await addLink(lead.web, t, { kind: 'relates-to', target: related })
  await addLink(lead.web, blocked, { kind: 'blocked-by', target: t })

  await openTicket(page, t)
  const line = page.getByTestId('links-line')
  await expect(line.locator('[data-testid="link-ticket"][data-kind="relates-to"]')).toContainText(related)
  await line.getByTestId('links-menu').click()
  const menu = line.getByTestId('links-menu-panel')
  await expect(menu.getByTestId('link-remove-open')).toHaveText([`The parent, ${parent}…`, `Relates to ${related}…`])
  await expect(menu).toContainText(`${blocked} waits on this ticket: cancel that wait under ${blocked}’s Waits.`)
  await menu.getByTestId('link-remove-open').filter({ hasText: related }).click()

  const dialog = page.getByTestId('link-remove')
  await expect(dialog.getByRole('heading')).toHaveText(`Remove the link to ${related}?`)
  await expect(dialog.getByTestId('link-remove-subject')).toHaveText(`${t} relates to ${related}`)
  // Remove asks no reason.
  await expect(dialog.getByTestId('link-remove-reason')).toHaveCount(0)
  await page.getByTestId('link-remove-send').click()
  await expect(dialog).toHaveCount(0)
  await expect(line.locator('[data-testid="link-ticket"]')).toHaveCount(0)
  const links = want(await lead.web.call('GET', `/v1/tickets/${t}/links`), 200, 'link.list')
  expect(links.links ?? []).toEqual([])
  expect(want(await lead.web.call('GET', `/v1/tickets/${related}/links`), 200, 'link.list').links ?? []).toEqual([])

  // The parent, at the ticket's version.
  await expect(line.getByTestId('link-parent')).toContainText(`Child of ${parent}`)
  await line.getByTestId('links-menu').click()
  await line.getByTestId('links-menu-panel').getByTestId('link-remove-open').filter({ hasText: parent }).click()
  await expect(dialog.getByRole('heading')).toHaveText(`Remove the parent, ${parent}?`)
  await expect(page.getByTestId('link-remove-send')).toHaveText('Remove the parent')
  await page.getByTestId('link-remove-send').click()
  await expect(dialog).toHaveCount(0)
  await expect(line.getByTestId('link-parent')).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}/links`), 200, 'link.list').parent).toBeUndefined()
  // What it blocks is untouched: that wait is on the other ticket.
  await expect(line.getByTestId('link-blocks')).toContainText(`blocks ${blocked}`)
})

test('Drop… on an item asks why, sends nothing until it has words, then drops it with the reason', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const t = await goalTicket(lead.web, 'Undo: a ticket with items')
  const it = await addItem(lead.web, t, { text: 'Check the cap’s tests', owner: 'role:reviewer' })
  await addItem(lead.web, t, { text: 'Show both on the receipt', owner: 'lead' })

  await openTicket(page, t)
  const items = page.getByTestId('items-block')
  await expect(items.getByTestId('items-count')).toHaveText('0/2')
  const row = items.locator(`[data-testid="item"][data-id="${it.id}"]`)
  await row.getByTestId('item-menu').click()
  await row.getByTestId('item-drop-open').click()

  const dialog = page.getByTestId('item-drop')
  await expect(dialog.getByRole('heading')).toHaveText('Drop this item?')
  await expect(dialog.getByTestId('item-drop-subject')).toHaveText('Check the cap’s tests')
  await expect(dialog).toContainText('Owned by role reviewer. A dropped item leaves Items and is not counted.')
  const send = page.getByTestId('item-drop-send')
  await expect(send).toHaveText('Drop the item')
  await expect(send).toBeDisabled()
  await dialog.getByTestId('item-drop-reason').fill('The cap’s tests are part of the tax ticket.')
  await send.click()
  await expect(dialog).toHaveCount(0)
  await expect(row).toHaveCount(0)
  await expect(items.getByTestId('items-count')).toHaveText('0/1')
  const after = want(await lead.web.call('GET', `/v1/tickets/${t}/items/${it.id}`), 200, 'item.get').item
  expect(after.state).toBe('dropped')
  expect(after.drop_reason).toBe('The cap’s tests are part of the tax ticket.')
})

// Review round 3, S4 (WCAG 2.4.3): each control, opened from its row's "…"
// and sent with the keyboard, leaves focus on the next row's "…", else the
// previous row's, else the block's Add (Link on the links line); in the
// ticket panel, whose blocks have no Add, on the next row's "…" too.
test('after Drop…, Remove, Withdraw… and Cancel… are sent with the keyboard, focus is on the next row’s “…”, else the block’s way in @desktop', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'rev-1', 'box-c', 'reviewer')
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Undo focus: a ticket with one of each')
  const related = await goalTicket(lead.web, 'Undo focus: a related ticket')
  const other = await goalTicket(lead.web, 'Undo focus: the ticket it waits on')
  const first = await addItem(lead.web, t, { text: 'Drop me first', owner: 'role:reviewer' })
  const second = await addItem(lead.web, t, { text: 'Keep me', owner: 'lead' })
  await addLink(lead.web, t, { kind: 'relates-to', target: related })
  const mine = await addWait(lead.web, t, { kind: 'role', target: 'reviewer', reason: 'name the cap' })
  const theirs = await addWait(impl.session, t, { kind: 'ticket', target: other, reason: 'lands first' })
  const focused = () => page.evaluate(() => {
    const a = document.activeElement as HTMLElement | null
    return { testid: a?.dataset.testid ?? a?.tagName ?? null, row: (a?.closest('[data-id]') as HTMLElement | null)?.dataset.id ?? null }
  })
  /** Opens a row's menu, picks its item, types the reason and sends, all with the keyboard. */
  const sendByKeys = async (menu: ReturnType<typeof page.getByTestId>, item: ReturnType<typeof page.getByTestId>, reason: string | null, send: string) => {
    await menu.focus()
    await page.keyboard.press('Enter')
    await item.focus()
    await page.keyboard.press('Enter')
    if (reason) {
      await page.getByTestId(reason).focus()
      await page.keyboard.type('Not needed here.')
    }
    await page.getByTestId(send).focus()
    await page.keyboard.press('Enter')
    await expect(page.getByTestId(send)).toHaveCount(0)
  }

  await openTicket(page, t)
  // Drop… the first of two items: the second's "…".
  const items = page.getByTestId('items-block')
  const firstRow = items.locator(`[data-testid="item"][data-id="${first.id}"]`)
  await sendByKeys(firstRow.getByTestId('item-menu'), firstRow.getByTestId('item-drop-open'), 'item-drop-reason', 'item-drop-send')
  await expect(firstRow).toHaveCount(0)
  await expect.poll(focused).toEqual({ testid: 'item-menu', row: second.id })

  // Remove the line's only link: the "…" goes with it, so Link.
  const line = page.getByTestId('links-line')
  await sendByKeys(line.getByTestId('links-menu'), line.getByTestId('links-menu-panel').getByTestId('link-remove-open').first(), null, 'link-remove-send')
  await expect(line.getByTestId('link-ticket')).toHaveCount(0)
  await expect.poll(focused).toEqual({ testid: 'links-add', row: null })

  // Withdraw… the first wait: the next wait's "…"; then Cancel… the last: the block's Add.
  const waits = page.getByTestId('waits-block')
  const rows = waits.locator('[data-testid="wait-row"]')
  await expect(rows).toHaveCount(2)
  const order = await rows.evaluateAll((els) => els.map((e) => (e as HTMLElement).dataset.id))
  expect(order).toEqual([mine.id, theirs.id])
  const mineRow = waits.locator(`[data-testid="wait-row"][data-id="${mine.id}"]`)
  await sendByKeys(mineRow.getByTestId('wait-menu'), mineRow.getByTestId('wait-withdraw'), 'wait-undo-reason', 'wait-undo-send')
  await expect(mineRow).toHaveCount(0)
  await expect.poll(focused).toEqual({ testid: 'wait-menu', row: theirs.id })
  const theirsRow = waits.locator(`[data-testid="wait-row"][data-id="${theirs.id}"]`)
  await sendByKeys(theirsRow.getByTestId('wait-menu'), theirsRow.getByTestId('wait-cancel'), 'wait-undo-reason', 'wait-undo-send')
  await expect(theirsRow).toHaveCount(0)
  await expect.poll(focused).toEqual({ testid: 'waits-add', row: null })

  // The ticket panel: its Items have no Add; Drop… one of two leaves focus on the other's "…".
  const again = await addItem(lead.web, t, { text: 'Drop me in the panel', owner: 'lead' })
  await page.goto(`/w/PA/board?peek=${t}`)
  const peek = page.getByTestId('ticket-peek')
  const againRow = peek.locator(`[data-testid="item"][data-id="${again.id}"]`)
  await expect(againRow).toBeVisible()
  await sendByKeys(againRow.getByTestId('item-menu'), againRow.getByTestId('item-drop-open'), 'item-drop-reason', 'item-drop-send')
  await expect(againRow).toHaveCount(0)
  await expect.poll(focused).toEqual({ testid: 'item-menu', row: second.id })
  await expect(peek).toBeVisible()
})

// Review round 3, S3 (the plan's section 7: S8 with items and links at
// their caps): items and links near their write limits fill more than one
// page of item.list and link.list. The Items block counts every item, and
// the last can be ticked and dropped; the links line's menu lists every
// link, and the last can be removed.
test('items and links past one page: the Items block counts every item and the links menu lists every link; the last of each is ticked, dropped and removed @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(300_000)
  const t = await goalTicket(lead.web, 'Pages: a ticket with many items and links')
  const long = (what: string, i: number) => `${what} ${i + 1}: ${'the words run on to fill the field near its limit, '.repeat(5)}`.slice(0, 196)
  const items: { id: string; version: number }[] = []
  for (let i = 0; i < 40; i++) items.push(await addItem(lead.web, t, { text: long('Item', i), done_when: long('Done when', i), owner: 'lead' }))
  want(await lead.web.call('PATCH', `/v1/tickets/${t}/items/${items[0].id}`, { expected_version: items[0].version, state: 'done', idempotency_key: idemKey('done') }), 200, 'item.update done')
  for (let i = 0; i < 42; i++) await addLink(lead.web, t, { kind: 'external', url: `https://git.example.org/shop/pulls/${i + 1}/${'x'.repeat(700)}`, url_kind: 'pull_request' })
  // Each list fills more than one page.
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}/items`, undefined, { state: 'all', limit: 50 }), 200, 'item.list').next_cursor).toBeTruthy()
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}/links`, undefined, { limit: 50 }), 200, 'link.list').next_cursor).toBeTruthy()

  await openTicket(page, t)
  const block = page.getByTestId('items-block')
  await expect(block.getByTestId('items-count')).toHaveText('1/40')
  await block.getByTestId('items-more').click()
  await expect(block.getByTestId('item')).toHaveCount(40)
  const last = block.locator(`[data-testid="item"][data-id="${items[39].id}"]`)
  await last.getByTestId('item-box').check()
  await expect(block.getByTestId('items-count')).toHaveText('2/40')
  await expect.poll(async () => want(await lead.web.call('GET', `/v1/tickets/${t}/items/${items[39].id}`), 200, 'item.get').item.state).toBe('done')
  await last.getByTestId('item-menu').click()
  await last.getByTestId('item-drop-open').click()
  await page.getByTestId('item-drop-reason').fill('Folded into the first item.')
  await page.getByTestId('item-drop-send').click()
  await expect(last).toHaveCount(0)
  await expect(block.getByTestId('items-count')).toHaveText('1/39')
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}/items/${items[39].id}`), 200, 'item.get').item.state).toBe('dropped')

  const line = page.getByTestId('links-line')
  await line.getByTestId('links-menu').click()
  const menu = line.getByTestId('links-menu-panel')
  await expect(menu.getByTestId('link-remove-open')).toHaveCount(42)
  await menu.getByTestId('link-remove-open').last().click()
  const subject = await page.getByTestId('link-remove-subject').innerText()
  const n = /pulls\/(\d+)\//.exec(subject)?.[1]
  expect(n, 'the dialog names the link').toBeTruthy()
  await page.getByTestId('link-remove-send').click()
  await expect(page.getByTestId('link-remove')).toHaveCount(0)
  // Read every page: the link it named is gone, and 41 are left.
  const live: string[] = []
  let cursor: string | undefined
  do {
    const p = want(await lead.web.call('GET', `/v1/tickets/${t}/links`, undefined, { limit: 50, ...(cursor ? { cursor } : {}) }), 200, 'link.list')
    live.push(...(p.links ?? []).filter((l: { removed?: unknown }) => !l.removed).map((l: { url: string }) => l.url))
    cursor = p.next_cursor
  } while (cursor)
  expect(live).toHaveLength(41)
  expect(live.some((u) => u.includes(`/pulls/${n}/`))).toBe(false)
})

// Review round 3, N1: a send refused because the row changed while its
// dialog was open reads the row again and says what happened, in words a
// person acts on: with nothing left to undo, Close is the only button;
// else the action sends at the version read.
test('a Cancel… sent after the wait was withdrawn meanwhile says so and offers only Close; a Drop… after the item changed drops it as it is now', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Meanwhile: a wait and an item that change under their dialogs')
  const other = await goalTicket(lead.web, 'Meanwhile: the ticket it waits on')
  const w = await addWait(impl.session, t, { kind: 'ticket', target: other, reason: 'the tax rule lands first' })
  const it = await addItem(lead.web, t, { text: 'Check the receipt', owner: 'impl-1' })

  await openTicket(page, t)
  const row = page.getByTestId('waits-block').locator(`[data-testid="wait-row"][data-id="${w.id}"]`)
  await row.getByTestId('wait-menu').click()
  await row.getByTestId('wait-cancel').click()
  const dialog = page.getByTestId('wait-undo')
  await dialog.getByTestId('wait-undo-reason').fill('Settled in the review instead.')
  want(await impl.session.call('POST', `/v1/tickets/${t}/waits/${w.id}/withdraw`, { reason: 'mine, on the wrong ticket', idempotency_key: idemKey('withdraw') }), 200, 'wait.withdraw by impl-1')
  await page.getByTestId('wait-undo-send').click()
  await expect(dialog.getByTestId('wait-undo-meanwhile')).toHaveText('impl-1 withdrew this wait meanwhile, so there is nothing to cancel.')
  await expect(page.getByTestId('wait-undo-send')).toHaveCount(0)
  await expect(dialog.getByTestId('wait-undo-reason')).toHaveCount(0)
  await expect(page.getByTestId('wait-undo-close')).toBeFocused()
  await expect(dialog).not.toContainText('expected_version')
  await expect(row).toHaveCount(0)
  await page.getByTestId('wait-undo-close').click()
  await expect(dialog).toHaveCount(0)
  expect((await wait(lead, t, w.id)).cancel_reason).toBe('mine, on the wrong ticket')

  const irow = page.getByTestId('items-block').locator(`[data-testid="item"][data-id="${it.id}"]`)
  await irow.getByTestId('item-menu').click()
  await irow.getByTestId('item-drop-open').click()
  await page.getByTestId('item-drop-reason').fill('Part of the tax ticket.')
  want(await impl.session.call('PATCH', `/v1/tickets/${t}/items/${it.id}`, { expected_version: it.version, fields: { text: 'Check the receipt and the email' }, idempotency_key: idemKey('edit') }), 200, 'item.update text by impl-1')
  await page.getByTestId('item-drop-send').click()
  await expect(page.getByTestId('item-drop-meanwhile')).toContainText('The item changed since you loaded it: impl-1')
  await expect(page.getByTestId('item-drop-meanwhile')).toContainText('Drop the item drops it as it is now.')
  await page.getByTestId('item-drop-send').click()
  await expect(page.getByTestId('item-drop')).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${t}/items/${it.id}`), 200, 'item.get').item.state).toBe('dropped')
})

// Review round 3 (found beside S4): with the rest of the waits opened in
// place, a wait cancelled from the first rows brings the next one up into
// them, and it is drawn once.
test('a wait cancelled from the first rows, with the rest opened in place, leaves every other wait drawn once @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await goalTicket(lead.web, 'Many waits: a ticket that waits on six')
  const ws: { id: string }[] = []
  for (let i = 0; i < 6; i++) ws.push(await addWait(impl.session, t, { kind: 'ticket', target: await goalTicket(lead.web, `Many waits: number ${i + 1}`), reason: `lands first, ${i + 1}` }))
  await openTicket(page, t)
  const block = page.getByTestId('waits-block')
  // Its count line, once it names what it leaves out, stands 40 tall on one
  // line, as the blend's .wmore draws it.
  const more = block.getByTestId('waits-more')
  await expect(more).toContainText(':')
  expect(await more.evaluate((el) => el.closest('p')!.getBoundingClientRect().height)).toBe(40)
  await more.click()
  const rows = block.locator('[data-testid="wait-row"]')
  await expect(rows).toHaveCount(6)
  const first = await rows.first().getAttribute('data-id')
  const row = block.locator(`[data-testid="wait-row"][data-id="${first}"]`)
  await row.getByTestId('wait-menu').click()
  await row.getByTestId('wait-cancel').click()
  await page.getByTestId('wait-undo-reason').fill('Settled elsewhere.')
  await page.getByTestId('wait-undo-send').click()
  await expect(row).toHaveCount(0)
  await expect.poll(async () => (await rows.evaluateAll((els) => els.map((e) => (e as HTMLElement).dataset.id))).sort()).toEqual(ws.map((w) => w.id).filter((id) => id !== first).sort())
})
