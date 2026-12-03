// Playwright test 40 (slice 2b follow-up plan, sections 6 and 7; ruling
// R52; invariant I13): the one markdown editor, in the entry composer.
// Each toolbar button and each shortcut (Cmd or Ctrl with B, I and K) only
// inserts marks, a second press takes back only its own, and the browser's
// undo takes an action back; Preview renders it, check lists as read-only
// marks; the words the server stores are the words in the box, byte for
// byte; the toolbar is a keyboard toolbar, ending with Image (slice 4),
// and on a phone one row of 44-pixel buttons, its rarer ones under More
// formatting (S4R-24); and axe finds nothing in the composer.
import AxeBuilder from '@axe-core/playwright'
import type { Locator, Page } from '@playwright/test'
import { want } from './support/api'
import { HOSTILE, utf8 } from './support/decision'
import { expect, test } from './support/fixtures'
import { newTicket, openTicket, scrollsSideways } from './support/ticket'

/** The composer at the activity's end, in use: its tools come in on focus (R121b). */
async function composer(page: Page, ticket: string) {
  await openTicket(page, ticket)
  const d = page.getByTestId('composer-inline')
  await expect(d).toBeVisible()
  await d.getByTestId('composer-body').click()
  return { d, area: d.getByTestId('composer-body'), bar: d.getByRole('toolbar', { name: 'Formatting' }) }
}

/** Puts text in the box and selects [a, b) of it. */
async function setText(area: Locator, text: string, a: number, b = a) {
  await area.fill(text)
  await area.evaluate((el: HTMLTextAreaElement, [x, y]) => {
    el.focus()
    el.setSelectionRange(x, y)
  }, [a, b])
}

/** A tool by its action: on the toolbar, or, on a phone, under More formatting. */
async function tool(bar: Locator, action: string): Promise<Locator> {
  const b = bar.locator(`:scope > button[data-action="${action}"]`)
  if (await b.count()) return b
  const more = bar.locator('[data-action="more"]')
  if ((await more.getAttribute('aria-expanded')) !== 'true') await more.click()
  // The menu sits beside the toolbar, in the editor's band.
  const band = bar.locator('xpath=..')
  return band.getByRole('menuitem').and(band.locator(`[data-action="${action}"]`))
}

const value = (area: Locator) => area.evaluate((el: HTMLTextAreaElement) => el.value)
const selected = (area: Locator) => area.evaluate((el: HTMLTextAreaElement) => el.value.slice(el.selectionStart, el.selectionEnd))

test('each button inserts its marks, a second press takes them back, and undo works @webkit', async ({ leadPage: page, lead, browserName }) => {
  const ticket = await newTicket(lead.web, 'Editor buttons', { goal: 'Every button only inserts.' })
  const { area, bar } = await composer(page, ticket)
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  // Ten marks and Image; on a phone, bold, the list, the link, Image and More formatting.
  await expect(bar.locator(':scope > button')).toHaveCount(phone ? 5 : 11)

  const cases: [string, string, number, number, string][] = [
    ['bold', 'make this loud', 5, 9, 'make **this** loud'],
    ['italic', 'a quiet word', 8, 12, 'a quiet _word_'],
    ['code', 'run go test now', 4, 11, 'run `go test` now'],
    ['heading', 'Totals', 6, 6, '### Totals'],
    ['bullet', 'one\ntwo', 0, 7, '- one\n- two'],
    ['number', 'one\ntwo', 0, 7, '1. one\n2. two'],
    ['task', 'check totals\ncheck receipts', 0, 27, '- [ ] check totals\n- [ ] check receipts'],
    ['quote', 'as the terms say', 0, 16, '> as the terms say'],
    ['codeblock', 'go test ./...', 0, 13, '```\ngo test ./...\n```'],
  ]
  for (const [action, text, a, b, want] of cases) {
    await setText(area, text, a, b)
    await (await tool(bar, action)).click()
    expect(await value(area), action).toBe(want)
    // Pressing it again takes back exactly its own marks.
    await (await tool(bar, action)).click()
    expect(await value(area), `${action} again`).toBe(text)
  }

  // A link selects "url" to be typed over.
  await setText(area, 'see the run', 4, 11)
  await bar.locator('[data-action="link"]').click()
  expect(await value(area)).toBe('see [the run](url)')
  expect(await selected(area)).toBe('url')
  await page.keyboard.type('https://ci.example.org/runs/8812')
  expect(await value(area)).toBe('see [the run](https://ci.example.org/runs/8812)')

  // The browser's own undo takes an action back. Playwright's WebKit build
  // undoes a text box to empty in one step even after a plain Backspace
  // (tried on this page: type, select, Backspace, undo gave ""), so the
  // step's size there is the browser's; Chromium shows the editor's.
  await setText(area, 'make this loud', 5, 9)
  await bar.locator('[data-action="bold"]').click()
  expect(await value(area)).toBe('make **this** loud')
  await page.keyboard.press('ControlOrMeta+z')
  if (browserName === 'webkit') expect(await value(area)).not.toContain('**')
  else expect(await value(area)).toBe('make this loud')
})

test('Cmd or Ctrl with B, I and K format the selection, and the toolbar is a keyboard toolbar', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Editor keys', { goal: 'Every key only inserts.' })
  const { area, bar } = await composer(page, ticket)
  await setText(area, 'one two three', 4, 7)
  await page.keyboard.press('ControlOrMeta+b')
  expect(await value(area)).toBe('one **two** three')
  await setText(area, 'one two three', 8, 13)
  await page.keyboard.press('ControlOrMeta+i')
  expect(await value(area)).toBe('one two _three_')
  await setText(area, 'one two three', 0, 3)
  await page.keyboard.press('ControlOrMeta+k')
  expect(await value(area)).toBe('[one](url) two three')

  // Labels and shortcuts are announced; arrows move between buttons; Tab leaves.
  const bold = bar.locator('[data-action="bold"]')
  await expect(bold).toHaveAccessibleName('Bold')
  await expect(bold).toHaveAttribute('aria-keyshortcuts', /^(Meta|Control)\+B$/)
  const phone = (page.viewportSize()?.width ?? 1280) < 700
  await bold.focus()
  await page.keyboard.press('ArrowRight')
  await expect(bar.locator(`[data-action="${phone ? 'bullet' : 'italic'}"]`)).toBeFocused()
  await page.keyboard.press('End')
  await expect(bar.locator(`[data-action="${phone ? 'more' : 'image'}"]`)).toBeFocused()
  await expect(bar.locator('button[tabindex="0"]')).toHaveCount(1)
})

test('Preview renders the marks, check lists as read-only marks, and the server stores the box byte for byte', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Editor bytes', { goal: 'Stored as typed.' })
  const { d, area, bar } = await composer(page, ticket)
  // Hostile words a phone sends, then a check list made with the toolbar.
  const words = HOSTILE + '\n\ncheck totals\ncheck receipts'
  await area.fill(words)
  const start = words.indexOf('check totals')
  await area.evaluate((el: HTMLTextAreaElement, [a, b]) => el.setSelectionRange(a, b), [start, words.length])
  await (await tool(bar, 'task')).click()
  // Bold a word in the hostile line, by its key.
  const at = (await value(area)).indexOf('discount')
  await area.evaluate((el: HTMLTextAreaElement, [a, b]) => el.setSelectionRange(a, b), [at, at + 'discount'.length])
  await page.keyboard.press('ControlOrMeta+b')
  const typed = await value(area)
  expect(typed).toContain('**discount**')
  // Every character typed is still there, in order, the combining mark included.
  expect(typed.replace('**discount**', 'discount').replace(/- \[ \] /g, '')).toBe(words)
  expect(typed).toContain('- [ ] check totals\n- [ ] check receipts')

  await d.getByRole('tab', { name: 'Preview' }).click()
  const preview = d.getByTestId('composer-preview')
  await expect(preview.locator('strong')).toHaveText('discount')
  await expect(preview.locator('[data-task="open"]')).toHaveCount(2)
  await expect(preview.locator('input')).toHaveCount(0)
  await d.getByRole('tab', { name: 'Write' }).click()
  expect(await value(area)).toBe(typed)

  await d.getByTestId('composer-add').click()
  await expect(area).toHaveValue('')
  const list = want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries`, undefined, { limit: 10 }), 200, 'entry.list').entries
  const e = want(await lead.web.call('GET', `/v1/tickets/${ticket}/entries/${list[0].id}`), 200, 'entry.get').entry
  expect(utf8(e.body)).toEqual(utf8(typed))
})

test('on a phone the toolbar is one row of 44-pixel buttons, its rarer ones under More formatting @phone', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Editor phone', { goal: 'One row.' })
  const { bar } = await composer(page, ticket)
  const buttons = await bar.locator(':scope > button').all()
  const boxes = await Promise.all(buttons.map((b) => b.boundingBox()))
  const tops = new Set(boxes.map((b) => Math.round(b!.y)))
  expect(tops.size).toBe(1)
  for (const b of boxes) {
    expect(b!.width).toBeGreaterThanOrEqual(44)
    expect(b!.height).toBeGreaterThanOrEqual(44)
  }
  expect(await bar.evaluate((el) => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await bar.getByRole('button', { name: /^More formatting/ }).click()
  await expect(bar.locator('xpath=..').getByRole('menuitem')).toHaveText(['Italic', 'Heading', 'Numbered list', 'Check list', 'Inline code', 'Code block', 'Quote'])
  expect(await scrollsSideways(page)).toBe(false)
})

test('axe finds nothing in the composer with its editor, in Write and in Preview', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'Editor axe', { goal: 'Accessible.' })
  const { d, area } = await composer(page, ticket)
  await area.fill('**Totals** and a [link](https://ci.example.org/runs/1)\n\n- [x] done\n- [ ] next')
  const check = async (what: string) => {
    const r = await new AxeBuilder({ page }).include('[data-testid="composer-inline"]').analyze()
    expect(r.violations.map((v) => `${what}: ${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])
  }
  await check('write')
  await d.getByRole('tab', { name: 'Preview' }).click()
  await check('preview')
})

test('Esc, × and Cancel ask before discarding typed text; an empty composer closes at once (finding r-19) @desktop', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Editor: keep my draft')
  // A dialog: Ask…, the Ask dialog (R248; the composer at the activity's end has no Esc to lose a draft).
  await openTicket(page, t)
  await page.getByTestId('ask-question').click()
  const d = page.getByTestId('ask-dialog')
  await expect(d).toBeVisible()
  // Empty: Esc closes at once.
  await page.keyboard.press('Escape')
  await expect(d).toBeHidden()
  await page.getByTestId('ask-question').click()
  const again = page.getByTestId('ask-dialog')
  const area = again.getByLabel('Question', { exact: true })
  await area.fill('Three careful paragraphs, typed by hand.')
  for (const close of [() => page.keyboard.press('Escape'), () => again.getByRole('button', { name: 'Close' }).click(), () => again.getByRole('button', { name: 'Cancel' }).click()]) {
    await close()
    await expect(again.getByTestId('dialog-discard')).toBeVisible()
    await expect(again.getByTestId('dialog-keep-editing')).toBeFocused()
    await again.getByTestId('dialog-keep-editing').click()
    await expect(again).toBeVisible()
    await expect(area).toHaveValue('Three careful paragraphs, typed by hand.')
  }
  await page.keyboard.press('Escape')
  await again.getByTestId('dialog-discard-confirm').click()
  await expect(again).toBeHidden()
})
