// What a person typed is never lost by a link, Back or a reload (BAT-314):
// every field that takes their own words holds a draft (lib/drafts), so the
// shell asks "Discard your text?" first and the browser asks before a
// reload. Nothing is asked of a text sent or as it was at the start, and
// one ask is up at a time.
import type { Locator, Page } from '@playwright/test'
import { want } from './support/api'
import { commentBox, raise } from './support/decision'
import { boardReady, card, expect, test } from './support/fixtures'
import { append, key, newTicket } from './support/ticket'

const FROM = '/workspaces'

/** Another page of the app by its address, as a link in the app goes there: an entry of its own, so Back returns to FROM. */
async function goInApp(page: Page, url: string) {
  await page.evaluate((u) => {
    const idx = ((window.history.state as { idx?: number } | null)?.idx ?? 0) + 1
    window.history.pushState({ usr: null, key: `t${idx}`, idx }, '', u)
    window.dispatchEvent(new PopStateEvent('popstate', { state: window.history.state }))
  }, url)
}

async function open(page: Page, url: string) {
  await page.goto(FROM)
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await goInApp(page, url)
}

/** Whether a reload would get the browser's own prompt. */
const prompts = (page: Page) => page.evaluate(() => !window.dispatchEvent(new Event('beforeunload', { cancelable: true })))
const back = (page: Page) => page.evaluate(() => window.history.back())
const shellAsk = (page: Page) => page.getByTestId('leave-discard')
const home = (page: Page) => page.locator('header a[href="/"]').first()
const path = (page: Page) => new URL(page.url()).pathname
const note = (page: Page) => page.getByTestId('composer-inline').locator('textarea[name="body"]')

async function openAsk(page: Page) {
  await page.getByTestId('quick-actions').click()
  await page.getByTestId('quick-ask').click()
  await expect(page.getByTestId('ask-dialog')).toBeVisible()
}

interface Field {
  name: string
  url: (t: string) => string
  box: (page: Page) => Promise<Locator>
  /** In a dialog, which covers the page's own links. */
  dialog?: true
}

const FIELDS: Field[] = [
  { name: 'a note on a ticket', url: (t) => `/t/${t}`, box: async (p) => note(p) },
  {
    name: 'the summary',
    url: (t) => `/t/${t}`,
    box: async (p) => {
      await p.getByTestId('edit-summary').click()
      return p.getByTestId('summary-editor').locator('textarea').first()
    },
  },
  { name: 'a new ticket', url: () => '/w/PA/new', box: async (p) => p.getByLabel('Title', { exact: true }) },
  { name: 'a decision to raise', url: () => '/w/PA/decide/new', box: async (p) => p.getByLabel('Question', { exact: true }) },
  { name: 'the display name', url: () => '/me', box: async (p) => p.locator('input[name="display_name"]') },
  { name: 'a note in the board’s panel', url: (t) => `/w/PA/board?peek=${t}`, box: async (p) => p.getByTestId('ticket-peek').locator('textarea[name="body"]'), dialog: true },
  {
    name: 'a question from the “+”',
    url: (t) => `/t/${t}`,
    box: async (p) => {
      await openAsk(p)
      return p.getByTestId('ask-dialog').locator('textarea').first()
    },
    dialog: true,
  },
]

test('each field’s text is asked for before a link, Back or a reload leaves it, and only while it is changed @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const t = await newTicket(lead.web, 'Gift card balance', { goal: 'Show the balance.' })
  const ask = shellAsk(page)
  for (const f of FIELDS) {
    await test.step(f.name, async () => {
      await open(page, f.url(t))
      const box = await f.box(page)
      await expect(box).toBeVisible()
      const at = page.url()
      const start = await box.inputValue()
      expect(await prompts(page), 'nothing typed').toBe(false)
      const typed = `${start} Typed, not sent.`.trim()
      await box.fill(typed)
      expect(await prompts(page), 'a reload asks').toBe(true)
      if (!f.dialog) {
        await home(page).click()
        await expect(ask).toBeVisible()
        await ask.getByRole('button', { name: 'Keep editing' }).click()
        await expect(ask).toBeHidden()
        expect(page.url()).toBe(at)
        await expect(box).toHaveValue(typed)
      }
      await back(page)
      await expect(ask).toBeVisible()
      await expect(ask.getByRole('button', { name: 'Keep editing' })).toBeFocused()
      await page.keyboard.press('Escape')
      await expect(ask).toBeHidden()
      await expect.poll(() => page.url()).toBe(at)
      await expect(box).toHaveValue(typed)
      // As it was at the start: nothing to lose.
      await box.fill(start)
      expect(await prompts(page), 'typed back').toBe(false)
      await box.fill(typed)
      await back(page)
      await ask.getByRole('button', { name: 'Discard' }).click()
      await expect.poll(() => path(page)).toBe(FROM)
      await expect(ask).toBeHidden()
      await expect(page.getByRole('dialog')).toHaveCount(0)
      expect(await prompts(page), 'after Discard').toBe(false)
    })
  }
})

test('the board’s panel asks once: Back takes the place of its own ask, and its Discard closes it @webkit', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Gift card receipt line')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await goInApp(page, `/w/PA/board?peek=${t}`)
  const peek = page.getByTestId('ticket-peek')
  const box = peek.locator('textarea[name="body"]')
  await box.fill('Half a note')
  await page.keyboard.press('Escape')
  const own = page.getByTestId('dialog-discard')
  await expect(own).toBeVisible()
  await back(page)
  await expect(shellAsk(page)).toBeVisible()
  await expect(own).toHaveCount(0)
  await shellAsk(page).getByRole('button', { name: 'Keep editing' }).click()
  await expect(own).toHaveCount(0)
  await expect(box).toHaveValue('Half a note')
  await expect(box).toBeFocused()
  // The key at its head is a link to the whole ticket.
  await page.getByTestId('peek-key').click()
  await expect(shellAsk(page)).toBeVisible()
  await shellAsk(page).getByRole('button', { name: 'Discard' }).click()
  await expect.poll(() => path(page)).toBe(`/t/${t}`)
  await expect(note(page)).toHaveValue('')
  expect(await prompts(page)).toBe(false)
})

test('a panel opened from its card: Escape and Discard ask once and close it, the board’s place kept', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Gift card refund line')
  await page.goto('/w/PA/board')
  await boardReady(page)
  await card(page, t).locator('[data-card-link]').first().click()
  const peek = page.getByTestId('ticket-peek')
  await peek.locator('textarea[name="body"]').fill('Half a note')
  await page.keyboard.press('Escape')
  await page.getByTestId('dialog-discard-confirm').click()
  await expect(peek).toHaveCount(0)
  await expect(shellAsk(page)).toBeHidden()
  await expect.poll(() => page.url()).toMatch(/\/w\/PA\/board$/)
  expect(await prompts(page)).toBe(false)
})

test('a sent note holds nothing; text in two fields is held until both are gone; a reload can be stopped', async ({ leadPage: page, lead, browserName }) => {
  const t = await newTicket(lead.web, 'Gift card expiry')
  await open(page, `/t/${t}`)
  await note(page).fill('The balance is shown before tax.')
  await page.getByTestId('composer-inline').getByTestId('composer-add').click()
  // At once, while it is sent, and after.
  expect(await prompts(page)).toBe(false)
  await expect(note(page)).toHaveValue('')
  expect(await prompts(page)).toBe(false)
  // Two fields: a note, and a question from the "+" over it.
  await note(page).fill('Half a note')
  await openAsk(page)
  await page.getByTestId('ask-dialog').locator('textarea').first().fill('Half a question')
  await page.keyboard.press('Escape')
  await page.getByTestId('dialog-discard-confirm').click()
  await expect(page.getByTestId('ask-dialog')).toHaveCount(0)
  await expect(shellAsk(page)).toBeHidden()
  expect(await prompts(page), 'the note is still held').toBe(true)
  await home(page).click()
  await expect(shellAsk(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(note(page)).toHaveValue('Half a note')
  if (browserName !== 'chromium') return
  const asked = page.waitForEvent('dialog')
  const reload = page.reload({ timeout: 5000 }).catch(() => undefined)
  const d = await asked
  expect(d.type()).toBe('beforeunload')
  await d.dismiss()
  await reload
  await expect(note(page)).toHaveValue('Half a note')
})

test('signing out asks first; a session that ends takes the ask away with the page @webkit', async ({ leadPage: page, lead, context }) => {
  const t = await newTicket(lead.web, 'Gift card terms')
  await open(page, `/t/${t}`)
  await note(page).fill('Half a note')
  const ask = shellAsk(page)
  const wide = (page.viewportSize()?.width ?? 1280) >= 700
  await page.locator(`[aria-controls="${wide ? 'appbar-account' : 'appbar-nav'}"]`).click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(ask).toBeVisible()
  await ask.getByRole('button', { name: 'Keep editing' }).click()
  await expect(note(page)).toHaveValue('Half a note')
  // The ask is up when the session ends: the sign-in page has none.
  await back(page)
  await expect(ask).toBeVisible()
  await context.clearCookies()
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect.poll(() => path(page), { timeout: 40_000 }).toBe('/login')
  await expect(ask).toBeHidden()
  expect(await prompts(page)).toBe(false)
  await page.locator('input[name="password"], input[type="password"]').first().fill('x')
  expect(await prompts(page)).toBe(false)
})

test('words the page put there itself ask nothing: a superseded decision’s, a template’s, two templates’ in a note @webkit', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Gift card wording')
  const template = (name: string, heading: string) =>
    lead.web.call('POST', `/v1/workspaces/PA/templates/${name}`, { target_kind: 'entry', target: 'note', fields: [], sections: [{ heading }], activate: true, idempotency_key: key('tpl') }).then((r) => want(r, 200, 'template.create'))
  await template('kept-first', 'What was seen')
  await template('kept-second', 'What to do')
  const d = await raise(lead.web)

  await test.step('a decision that supersedes another starts with its question and options', async () => {
    await open(page, `/w/PA/decide/new?supersedes=${d.key}`)
    const question = page.getByLabel('Question', { exact: true })
    await expect(question).not.toHaveValue('')
    expect(await prompts(page), 'as it opened').toBe(false)
    await question.press('End')
    await question.pressSequentially(' Asked again.')
    expect(await prompts(page), 'its question changed').toBe(true)
    await home(page).click()
    await shellAsk(page).getByRole('button', { name: 'Discard' }).click()
    await expect.poll(() => path(page)).toBe('/')
  })

  await test.step('a ticket template’s headings, also once the template is taken away', async () => {
    await open(page, '/w/PA/new?template=bug-report')
    const notes = page.locator('textarea[name="notes"]')
    await expect(notes).toHaveValue(/## Steps to reproduce/)
    expect(await prompts(page), 'the headings').toBe(false)
    await page.locator('select[name="template"]').selectOption('')
    await expect(notes).toHaveValue(/## Steps to reproduce/)
    expect(await prompts(page), 'the headings, without the template').toBe(false)
    await notes.press('End')
    await notes.pressSequentially(' Open the till.')
    expect(await prompts(page)).toBe(true)
  })

  await test.step('two templates in one note', async () => {
    await page.goto('about:blank')
    await open(page, `/t/${t}`)
    await note(page).focus()
    for (const heading of ['What was seen', 'What to do']) {
      await page.getByTestId('composer-template').click()
      await page.getByTestId('composer-template-item').filter({ hasText: heading === 'What was seen' ? /first/i : /second/i }).click()
      await expect(note(page)).toHaveValue(new RegExp(`## ${heading}`))
      expect(await prompts(page), heading).toBe(false)
    }
    await note(page).press('End')
    await note(page).pressSequentially('The card was empty.')
    expect(await prompts(page)).toBe(true)
  })
})

test('nothing is asked while a slow server has the text: a note, a document’s section, a new document', async ({ leadPage: page, lead }) => {
  const t = await newTicket(lead.web, 'Gift card limits')
  const doc = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Gift cards: the limits', text: '## Limits\n\nTen a day.\n' }), 201, 'doc.create') as { doc: string }
  let release: () => void = () => {}
  const slow = async (url: RegExp) => {
    const held = new Promise<void>((r) => (release = r))
    await page.route(url, async (route) => {
      if (route.request().method() === 'GET') return route.continue()
      await held
      await route.continue()
    })
  }
  await slow(/\/v1\/tickets\/[^/]+\/entries/)
  await open(page, `/t/${t}`)
  await note(page).fill('Ten a day.')
  await page.getByTestId('composer-inline').getByTestId('composer-add').click()
  expect(await prompts(page), 'a note being sent').toBe(false)
  release()
  await expect(note(page)).toHaveValue('')

  await slow(/\/v1\/workspaces\/PA\/docs/)
  await open(page, `/w/PA/docs/${doc.doc}`)
  await page.getByTestId('doc-section-edit').first().click()
  const text = page.getByRole('textbox', { name: 'Section 1’s text' })
  await text.fill('Twelve a day.')
  expect(await prompts(page), 'a section typed').toBe(true)
  await page.getByTestId('doc-edit-save').click()
  await expect.poll(() => prompts(page), { message: 'a section being saved' }).toBe(false)
  release()
  await expect(text).toHaveCount(0)

  await page.unrouteAll({ behavior: 'wait' })
  await slow(/\/v1\/workspaces\/PA\/docs$/)
  await open(page, '/w/PA/docs/new')
  await page.getByLabel('Title', { exact: true }).fill('Gift cards: the wording')
  await page.locator('textarea').first().fill('Plain words.')
  await page.getByLabel('First section', { exact: true }).fill('Words')
  expect(await prompts(page), 'a document typed').toBe(true)
  await page.getByTestId('doc-new-create').click()
  await expect.poll(() => prompts(page), { message: 'a document being made' }).toBe(false)
  release()
  await expect.poll(() => path(page)).toMatch(/^\/w\/PA\/docs\/PA-/)
})

test('an editor’s own ask gives way to the shell’s: one at a time, the text and its focus kept', async ({ leadPage: page, lead }) => {
  const doc = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Gift cards: one ask', text: '## Limits\n\nTen a day.\n' }), 201, 'doc.create') as { doc: string }
  const own = page.getByTestId('doc-edit-discard')
  const cancel = (within: Locator | Page) => within.getByRole('button', { name: 'Cancel', exact: true }).click()
  const once = async (text: Locator, typed: string) => {
    await expect(own).toBeVisible()
    await back(page)
    await expect(shellAsk(page)).toBeVisible()
    await expect(own).toHaveCount(0)
    await shellAsk(page).getByRole('button', { name: 'Keep editing' }).click()
    await expect(own).toHaveCount(0)
    await expect(text).toHaveValue(typed)
    await expect(text).toBeFocused()
  }
  await test.step('a section', async () => {
    await open(page, `/w/PA/docs/${doc.doc}`)
    await page.getByTestId('doc-section-edit').first().click()
    const text = page.getByRole('textbox', { name: 'Section 1’s text' })
    await text.fill('Twelve a day.')
    await cancel(page.locator('[data-section][data-editing="true"]'))
    await once(text, 'Twelve a day.')
  })
  await test.step('the whole text', async () => {
    await page.goto('about:blank')
    await open(page, `/w/PA/docs/${doc.doc}/edit`)
    const text = page.locator('#whole-text')
    await text.fill('## Limits\n\nTwelve a day.')
    await cancel(page)
    await once(text, '## Limits\n\nTwelve a day.')
  })
  await test.step('a new document', async () => {
    await page.goto('about:blank')
    await open(page, '/w/PA/docs/new')
    const title = page.getByLabel('Title', { exact: true })
    await title.fill('Gift cards: the wording')
    await cancel(page)
    await once(title, 'Gift cards: the wording')
  })
  await test.step('a card of the settings', async () => {
    await page.goto('about:blank')
    await open(page, '/w/PA/admin/config')
    await page.getByTestId('cfg-edit-labels').click()
    const labels = page.getByTestId('cfg-card-labels')
    const box = labels.getByLabel('A new label')
    await box.fill('kept-first')
    await labels.getByRole('button', { name: 'Add label' }).click()
    await box.fill('kept-label')
    await box.press('Escape')
    await expect(page.getByTestId('cfg-discard')).toBeVisible()
    await back(page)
    await expect(shellAsk(page)).toBeVisible()
    await expect(page.getByTestId('cfg-discard')).toHaveCount(0)
    await page.keyboard.press('Escape')
    await expect(shellAsk(page)).toBeHidden()
    await expect(box).toHaveValue('kept-label')
    await expect(box).toBeFocused()
  })
})

test('a page changed by a control, not a link, asks too: the Dashboard’s tabs, a document’s Edit the whole text', async ({ leadPage: page, lead }) => {
  const doc = want(await lead.web.call('POST', '/v1/workspaces/PA/docs', { title: 'Gift cards: by a control', text: '## Limits\n\nTen a day.\n' }), 201, 'doc.create') as { doc: string }
  const keepThenGo = async (go: () => Promise<void>, to: RegExp, still: Locator, typed: string) => {
    const at = page.url()
    await go()
    await expect(shellAsk(page)).toBeVisible()
    await shellAsk(page).getByRole('button', { name: 'Keep editing' }).click()
    expect(page.url()).toBe(at)
    await expect(still).toHaveValue(typed)
    await go()
    await shellAsk(page).getByRole('button', { name: 'Discard' }).click()
    await expect(page).toHaveURL(to)
    await expect(shellAsk(page)).toBeHidden()
    expect(await prompts(page)).toBe(false)
  }
  await test.step('a comment half written, then Edit the whole text', async () => {
    await open(page, `/w/PA/docs/${doc.doc}`)
    await page.locator('[data-section]').first().getByRole('button', { name: 'Comment' }).click()
    const box = page.getByTestId('doc-new-comment').getByRole('textbox', { name: 'Comment' })
    await box.fill('Why ten?')
    await keepThenGo(
      async () => {
        await page.getByTestId('doc-more').click()
        await page.getByTestId('doc-edit-whole').click()
      },
      /\/edit$/,
      box,
      'Why ten?',
    )
  })
  await test.step('an answer half written on the Dashboard, then another of its tabs', async () => {
    await raise(lead.web)
    await open(page, '/')
    await page.getByTestId('needs-row-link').first().click()
    const box = await commentBox(page.getByTestId('needs-open-item').getByTestId('decision-card'))
    await box.fill('Because it is on the terms page.')
    await keepThenGo(() => page.getByTestId('dash-tabs').getByRole('tab', { name: /tickets/i }).click(), /\/tickets|view=tickets|\/dashboard/, box, 'Because it is on the terms page.')
  })
})

test('the note of one ticket is not held on the next, and a slow sign-out goes on', async ({ leadPage: page, lead }) => {
  const a = await newTicket(lead.web, 'Gift card colours')
  const b = await newTicket(lead.web, 'Gift card envelope')
  await append(lead.web, a, { type: 'note', body: `The envelope is ${b}.` })
  await open(page, `/t/${a}`)
  await note(page).fill('Half a note')
  await page.locator(`main a[href="/t/${b}"]`).first().click()
  await shellAsk(page).getByRole('button', { name: 'Discard' }).click()
  await expect.poll(() => path(page)).toBe(`/t/${b}`)
  await expect(note(page)).toHaveValue('')
  expect(await prompts(page), 'the next ticket').toBe(false)
  // Longer than a leave is given (lib/drafts).
  await page.route(/\/v1\/auth\/logout/, async (route) => {
    await new Promise((r) => setTimeout(r, 4500))
    await route.continue()
  })
  await note(page).fill('Another half')
  const wide = (page.viewportSize()?.width ?? 1280) >= 700
  await page.locator(`[aria-controls="${wide ? 'appbar-account' : 'appbar-nav'}"]`).click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await shellAsk(page).getByRole('button', { name: 'Discard' }).click()
  await expect.poll(() => path(page), { timeout: 15_000 }).toBe('/login')
  await expect(shellAsk(page)).toBeHidden()
  expect(await prompts(page)).toBe(false)
})
