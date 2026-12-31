// Playwright test 302 (BAT-265): Team's dialogs send nothing they have not
// shown. The answer each waits for is held back, and Add is pressed by the
// pointer, by Enter on it and by Enter in a field: nothing is sent, then or
// once the answer comes. An agent that proves to be in the workspace chosen
// is added to the next one only by a press made after that one is shown; a
// read that fails is offered again, what was typed kept; and Cancel sends
// nothing more, and says what was already made. Two quick presses in one place,
// or a key held down, give no power that the first press only asks about.
import type { Locator, Page } from '@playwright/test'
import { agentOn, connectionPath, want } from './support/api'
import { expect, test } from './support/fixtures'
import { openEnrol } from './support/team'

/** Holds the requests that match, from now until release: held says one is waiting. */
async function hold(page: Page, url: RegExp, method = 'GET') {
  let release = () => {}
  let seen = () => {}
  const until = new Promise<void>((r) => (release = r))
  const held = new Promise<void>((r) => (seen = r))
  await page.route(url, async (route) => {
    if (route.request().method() !== method) return route.fallback()
    // A write reaches the server at once: only its answer waits.
    const response = method === 'GET' ? undefined : await route.fetch()
    seen()
    await until
    await (response ? route.fulfill({ response }) : route.fallback())
  })
  return { held, release }
}

/** Every write the page sends from now on, as its method and path. */
function writes(page: Page): string[] {
  const out: string[] = []
  page.on('request', (r) => {
    const path = new URL(r.url()).pathname
    if (r.method() !== 'GET' && path.startsWith('/v1/')) out.push(`${r.method()} ${path}`)
  })
  return out
}

/** Presses a button that is not to be pressed, by the pointer and by Enter: it keeps the focus. */
async function pressAnyway(button: Locator) {
  await expect(button).toHaveAttribute('aria-disabled', 'true')
  await button.click({ force: true })
  await button.focus()
  await button.press('Enter')
  await expect(button).toBeFocused()
}

test('Add agents: an Add pressed before the agent is read sends nothing, and the workspace it is in gives way to one it is added to only when pressed again', async ({ leadPage: page, lead }) => {
  for (const [key, name] of [['ATLAS', 'Atlas'], ['PB', 'Project B']]) want(await lead.web.call('POST', '/v1/workspaces', { key, name, admin: 'lead' }), 201, `workspace.create ${key}`)
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer')
  await page.goto('/team?open=impl-2')
  await expect(page.getByRole('button', { name: 'Add impl-2 to a workspace…' })).toBeVisible()
  // Since the page was read, someone adds impl-2 to ATLAS, the first workspace the dialog offers.
  want(await lead.web.call('POST', '/v1/workspaces/ATLAS/members', { handle: 'impl-2', access: 'agent', roles: ['implementer'] }), 201, 'member.add')
  const atlas = await hold(page, /\/v1\/agents\?.*\bin=ATLAS\b/)
  const basic = await hold(page, /\/v1\/agents\?.*\bin=BASIC\b/)
  const sent = writes(page)
  await page.getByRole('button', { name: 'Add impl-2 to a workspace…' }).click()
  const dialog = page.getByTestId('add-agent')
  const add = dialog.getByTestId('add-agent-add')
  const note = dialog.getByTestId('foot-note')
  await atlas.held
  await expect(add).toHaveText('Add to Atlas')
  await expect(note).toHaveText('Reading what impl-2 has now…')
  await expect(add).toHaveAccessibleDescription('Reading what impl-2 has now…')
  await pressAnyway(add)

  atlas.release()
  await basic.held
  await expect(add).toHaveText('Add to Basic')
  await expect(dialog.getByLabel('Workspace')).toHaveValue('BASIC')
  await pressAnyway(add)
  const waiting = (await add.boundingBox())!

  basic.release()
  await expect(note).toHaveText('impl-2 is in Atlas already, so Add now adds it to Basic.')
  await expect(add).not.toHaveAttribute('aria-disabled')
  await expect(add).toBeFocused()
  const ready = (await add.boundingBox())!
  expect([ready.width, ready.height]).toEqual([waiting.width, waiting.height])
  await expect(dialog.getByLabel('Role in Basic', { exact: true })).toHaveValue('implementer')
  expect(sent).toEqual([])

  await add.click()
  await expect(dialog).toBeHidden()
  expect(sent).toEqual([`POST ${connectionPath('impl-2', impl.connectionId, '/workspaces')}`])
  expect(want(await lead.web.call('GET', connectionPath('impl-2', impl.connectionId)), 200, 'connection.get').connection.workspaces.sort()).toEqual(['BASIC', 'PA'])
})

test('Add agents: a workspace the person chose that the agent is in already leaves none chosen, and Add waits for another', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'PB', name: 'Project B', admin: 'lead' }), 201, 'workspace.create')
  const impl = await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer')
  await page.goto('/team?open=impl-2')
  const sent = writes(page)
  await page.getByRole('button', { name: 'Add impl-2 to a workspace…' }).click()
  const dialog = page.getByTestId('add-agent')
  const add = dialog.getByTestId('add-agent-add')
  await expect(add).not.toHaveAttribute('aria-disabled')
  // Someone else adds impl-2 to the workspace the person chooses, before what it has there is read.
  const chosen = await hold(page, /\/v1\/agents\?.*\bin=PB\b/)
  await dialog.getByLabel('Workspace').selectOption('PB')
  await chosen.held
  want(await lead.web.call('POST', '/v1/workspaces/PB/members', { handle: 'impl-2', access: 'agent', roles: ['implementer'] }), 201, 'member.add')
  chosen.release()
  await expect(dialog.getByTestId('foot-note')).toHaveText('impl-2 is in Project B already. Choose another workspace.')
  await expect(dialog.getByLabel('Workspace').locator('option:checked')).toHaveText('Choose a workspace…')
  await pressAnyway(add)

  // Forced colours draw it as they draw a disabled button, not as one that can be pressed.
  await page.emulateMedia({ forcedColors: 'active' })
  const [drawn, disabled, live] = await add.evaluate((b) => {
    const colour = (e: Element) => getComputedStyle(e).color
    const off = b.cloneNode(true) as HTMLButtonElement
    off.disabled = true
    delete off.dataset.blocked
    b.after(off)
    const out = [colour(b), colour(off), colour(b.previousElementSibling!)]
    off.remove()
    return out
  })
  expect([drawn, drawn === live]).toEqual([disabled, false])
  await page.emulateMedia({ forcedColors: null })

  await dialog.getByLabel('Workspace').selectOption('BASIC')
  await expect(add).not.toHaveAttribute('aria-disabled')
  expect(sent).toEqual([])
  await add.click()
  await expect(dialog).toBeHidden()
  expect(sent).toEqual([`POST ${connectionPath('impl-2', impl.connectionId, '/workspaces')}`])
  expect(want(await lead.web.call('GET', connectionPath('impl-2', impl.connectionId)), 200, 'connection.get').connection.workspaces.sort()).toEqual(['BASIC', 'PA'])
})

test('a read that fails is offered again in the dialog, and nothing is sent until it is read', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create')
  await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer')
  await agentOn(lead.web, 'PA', 'impl-3', 'win-2', 'implementer')
  await page.goto('/team?ws=ATLAS')
  let fails = true
  await page.route(/\/v1\/connections\?.*\bagent=impl-3\b/, (route) => (fails ? route.abort('connectionreset') : route.fallback()))
  const sent = writes(page)
  await page.getByRole('button', { name: 'Add agent', exact: true }).click()
  const dialog = page.getByTestId('add-agent')
  await dialog.locator('[data-agent="impl-2"][role="option"]').click()
  await dialog.locator('[data-agent="impl-3"][role="option"]').click()
  await dialog.getByTestId('add-agent-next').click()
  const add = dialog.getByTestId('add-agent-add')
  const failed = dialog.getByRole('alert')
  await expect(failed).toContainText('impl-3’s connections could not be read.')
  await expect(add).toHaveAccessibleDescription('Nothing can be added until this is read: try again above.')
  const role = dialog.locator('[data-agent="impl-2"]').getByLabel('Role in Atlas', { exact: true })
  await role.fill('reviewer')
  await role.press('Enter')
  await pressAnyway(add)

  fails = false
  await failed.getByRole('button', { name: 'Try again' }).click()
  await expect(dialog.locator('[data-testid="add-agent-join"][data-agent="impl-3"]')).toHaveAttribute('data-way', 'extend')
  await expect(failed).toHaveCount(0)
  await expect(role).toHaveValue('reviewer')
  await expect(add).not.toHaveAttribute('aria-disabled')
  expect(sent).toEqual([])
  await add.click()
  await expect(dialog).toBeHidden()
  expect(sent).toHaveLength(2)
  for (const [agent, does] of [['impl-2', 'reviewer'], ['impl-3', 'implementer']]) expect(want(await lead.web.call('GET', `/v1/workspaces/ATLAS/members/${agent}`), 200, 'member.get').member.roles).toEqual([does])
})

test('Enrol an agent: Cancel while the account is being made sends nothing more, and says the agent that was made', async ({ leadPage: page, lead }) => {
  await page.goto('/team?ws=PA')
  const enrol = await openEnrol(page)
  await enrol.getByLabel('Agent', { exact: true }).selectOption({ label: 'Another agent, not in PA yet…' })
  await enrol.getByLabel("Agent's handle").fill('rev-9')
  await enrol.getByLabel('Role').fill('reviewer')
  await enrol.getByLabel('Host label').fill('box-r')
  const sent = writes(page)
  const account = await hold(page, /\/v1\/agents$/, 'POST')
  await enrol.getByRole('button', { name: 'Make the agent' }).click()
  await account.held
  await enrol.getByRole('button', { name: 'Cancel' }).dblclick()
  // Chrome closes a dialog itself at a second Escape with nothing pressed between: this one stays, to say what was made.
  await page.keyboard.press('Escape')
  await page.keyboard.press('Escape')
  await expect(enrol.getByTestId('foot-note')).toHaveText('Stopping: one request is on its way, and nothing more is sent.')
  account.release()
  const left = enrol.getByTestId('add-connection-left')
  await expect(left).toHaveText('rev-9 is made, and is in PA, with no connection: none was made. Its row on Team adds one.')
  await expect(left).toBeFocused()
  await enrol.getByRole('button', { name: 'Close', exact: true }).last().click()
  await expect(enrol).toBeHidden()
  expect(sent).toEqual(['POST /v1/agents'])
  expect((await lead.web.call('GET', '/v1/agents/rev-9')).status).toBe(200)
  expect((await lead.web.call('GET', '/v1/workspaces/PA/members/rev-9')).status).toBe(200)
})

/** Two quick presses in one place, as a hand makes them: a double click, or on a phone a double tap. */
async function pressTwice(page: Page, button: Locator) {
  await button.scrollIntoViewIfNeeded()
  const b = (await button.boundingBox())!
  const [x, y] = [b.x + b.width / 2, b.y + b.height / 2]
  if (test.info().project.name !== 'phone') return page.mouse.dblclick(x, y)
  await page.touchscreen.tap(x, y)
  await page.touchscreen.tap(x, y)
}

/** Holds a key down on what has the focus, as long as a slow hand does: a press and its repeats. */
async function holdKey(page: Page, key: string) {
  for (let i = 0; i < 6; i++) await page.keyboard.down(key)
  await page.keyboard.up(key)
}

test('two quick presses, or a key held down, on a button that asks before it gives powers give none @webkit', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create')
  await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer', ['read', 'write', 'decide'])
  const sent = writes(page)
  /** The button that asks, pressed each way, and what gives them there; by a single press at the end. */
  const asksOnly = async (dialog: Locator, ask: Locator) => {
    const confirm = dialog.getByTestId('permission-confirm')
    for (const press of [() => pressTwice(page, ask), async () => (await ask.focus(), await holdKey(page, 'Enter')), async () => (await ask.focus(), await holdKey(page, 'Space'))]) {
      await press()
      await expect(confirm).toBeVisible()
      await page.evaluate(() => new Promise((r) => setTimeout(r, 300)))
      expect(sent).toEqual([])
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      await expect(confirm).toHaveCount(0)
    }
  }

  await page.goto('/team?ws=PA&open=impl-2')
  const win = page.locator('[data-testid="connection"][data-host="win-1"]')
  await win.getByRole('button', { name: 'Details', exact: true }).click()
  await win.getByTestId('connection-rescope').click()
  const permissions = page.getByRole('dialog', { name: 'Permissions of win-1' })
  await permissions.getByRole('checkbox', { name: 'propose', exact: true }).check()
  await asksOnly(permissions, permissions.getByTestId('rescope-save'))
  await permissions.getByRole('button', { name: 'Cancel' }).click()

  const enrol = await openEnrol(page)
  await enrol.getByLabel('Agent', { exact: true }).selectOption('impl-2')
  await enrol.getByLabel('Host label').fill('box-r')
  await enrol.getByRole('checkbox', { name: 'decide', exact: true }).check()
  await asksOnly(enrol, enrol.getByRole('button', { name: 'Add connection' }))
  await enrol.getByRole('button', { name: 'Cancel' }).click()

  await page.goto('/team?open=impl-2')
  await page.getByRole('button', { name: 'Add impl-2 to a workspace…' }).click()
  const add = page.getByTestId('add-agent')
  await add.getByLabel('Workspace').selectOption('ATLAS')
  await expect(add.getByTestId('add-agent-add')).not.toHaveAttribute('aria-disabled')
  await asksOnly(add, add.getByTestId('add-agent-add'))

  // One press on each, a moment between them, gives them.
  await add.getByTestId('add-agent-add').click()
  await add.getByTestId('permission-confirm-give').click()
  await expect(add).toBeHidden()
  expect(sent).toHaveLength(1)
})

test('the grid: two quick presses on Review send none of the changes', async ({ leadPage: page, lead }) => {
  await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer')
  await page.goto('/team?view=connections')
  const sent = writes(page)
  await page.locator('[data-scope="decide"] input').first().check()
  await pressTwice(page, page.getByTestId('grid-review'))
  await expect(page.getByTestId('grid-review-dialog').getByTestId('permission-confirm')).toBeVisible()
  // Where Review was may be the page beside the dialog, so the dialog's own button is pressed as the second click too.
  await page.getByTestId('grid-save-now').dispatchEvent('click', { detail: 2 })
  expect(sent).toEqual([])
  await page.getByTestId('grid-save-now').click()
  await expect(page.getByTestId('grid-review-dialog')).toBeHidden()
  expect(sent).toHaveLength(1)
})

test('Add agents: a key held down since before the agent is read adds nothing once it is @desktop', async ({ leadPage: page, lead }) => {
  want(await lead.web.call('POST', '/v1/workspaces', { key: 'ATLAS', name: 'Atlas', admin: 'lead' }), 201, 'workspace.create')
  await agentOn(lead.web, 'PA', 'impl-2', 'win-1', 'implementer')
  await page.goto('/team?open=impl-2')
  const sent = writes(page)
  const dialog = page.getByTestId('add-agent')
  const add = dialog.getByTestId('add-agent-add')
  for (const key of ['Enter', 'Space']) {
    const read = await hold(page, /\/v1\/agents\?.*\bin=ATLAS\b/)
    await page.getByRole('button', { name: 'Add impl-2 to a workspace…' }).click()
    await read.held
    await add.focus()
    await page.keyboard.down(key)
    read.release()
    await expect(add).not.toHaveAttribute('aria-disabled')
    await page.keyboard.down(key)
    await page.keyboard.up(key)
    await page.evaluate(() => new Promise((r) => setTimeout(r, 300)))
    expect(sent).toEqual([])
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await page.unrouteAll({ behavior: 'ignoreErrors' })
  }
})
