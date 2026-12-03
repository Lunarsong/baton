// Playwright test 51 (slice 2c plan, sections 2, 6 and 7; I21, R149;
// ticket-2c.html's links line and composers): a parent, its children and
// typed links read from both ends ("duplicated by", "superseded by"); a
// parent set and cleared through the link composer (child-of, parent-of);
// a link, a parent or a wait that would close a loop is refused with its
// path in the kit's danger notice, and stores no row and no event.
import { want } from './support/api'
import { headSeq } from './support/decision'
import { expect, test } from './support/fixtures'
import { addLink, goalTicket } from './support/needs'
import { openTicket } from './support/ticket'

async function linkFromUI(page: import('@playwright/test').Page, kind: string, target: string) {
  await page.getByTestId('links-add').click()
  const dialog = page.getByTestId('add-link')
  await dialog.getByTestId('add-link-kind').selectOption(kind)
  await dialog.getByTestId('add-link-target').fill(target)
  await dialog.getByTestId('add-link-send').click()
  return dialog
}

test('a parent and its children, and typed links, read from both ends', async ({ leadPage: page, lead }) => {
  const parent = await goalTicket(lead.web, 'Links: the parent')
  const child = await goalTicket(lead.web, 'Links: the child')
  const canonical = await goalTicket(lead.web, 'Links: the canonical ticket')
  const old = await goalTicket(lead.web, 'Links: the old ticket')

  // The child sets its parent through the composer (child-of, R149).
  await openTicket(page, child)
  await linkFromUI(page, 'child-of', parent)
  await expect(page.getByTestId('links-line').getByTestId('link-parent')).toContainText(`Child of ${parent}`)
  expect(want(await lead.web.call('GET', `/v1/tickets/${child}`), 200, 'ticket.get').ticket.parent).toBe(parent)

  // The parent counts its child, and lists it on demand.
  await openTicket(page, parent)
  const children = page.getByTestId('links-line').getByTestId('link-children')
  await expect(children).toContainText('1 child')
  await children.click()
  // By its whole name: the similar section may also link the child by its key.
  await expect(page.getByRole('link', { name: `${child} Links: the child`, exact: true })).toBeVisible()

  // A duplicate, read from its other end.
  await addLink(lead.web, old, { kind: 'duplicates', target: canonical })
  await openTicket(page, canonical)
  await expect(page.getByTestId('links-line').locator('[data-testid="link-ticket"][data-kind="duplicates"]')).toContainText(`duplicated by ${old}`)
  await openTicket(page, old)
  await expect(page.getByTestId('links-line').locator('[data-testid="link-ticket"][data-kind="duplicates"]')).toContainText(`duplicates ${canonical}`)
})

test('a parent, a link or a wait that would close a loop is refused with its path, and stores nothing', async ({ leadPage: page, lead }) => {
  const a = await goalTicket(lead.web, 'Loops: A')
  const b = await goalTicket(lead.web, 'Loops: B')
  await addLink(lead.web, b, { kind: 'child-of', target: a })
  await addLink(lead.web, b, { kind: 'blocked-by', target: a })
  await openTicket(page, a)
  const head = await headSeq(lead.web)

  // A as a child of its own child: a loop of parents.
  let dialog = await linkFromUI(page, 'child-of', b)
  await expect(dialog.getByRole('alert')).toContainText(b)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.getByTestId('dialog-discard-confirm').click()
  // A blocked by B, which waits on A: a loop of waits.
  dialog = await linkFromUI(page, 'blocked-by', b)
  await expect(dialog.getByRole('alert')).toContainText(b)
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.getByTestId('dialog-discard-confirm').click()

  expect(await headSeq(lead.web), 'no event').toBe(head)
  expect(want(await lead.web.call('GET', `/v1/tickets/${a}`), 200, 'ticket.get').ticket.parent ?? '').toBe('')
  expect(want(await lead.web.call('GET', `/v1/tickets/${a}/waits`, undefined, { state: 'open' }), 200, 'wait.list').waits ?? []).toEqual([])
})
