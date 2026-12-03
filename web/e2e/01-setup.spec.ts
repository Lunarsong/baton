// Playwright test 1 (plan section 9): the setup link creates the operator and
// the first workspace, which the operator names (R364), and lands on its
// dark board.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import AxeBuilder from '@axe-core/playwright'
import { expect, expectWorkspace, test } from './support/fixtures'

test.use({ demo: false })

test('the setup link creates the operator and the workspace they name, and lands on its dark board @webkit', async ({ page, baton, isMobile }) => {
  const token = baton.setupToken()
  await page.goto(`/setup#${token}`)
  await expect(page.getByRole('heading', { name: 'Set up Baton' })).toBeVisible()

  // The form checks before sending: a short password, a mismatch, a missing
  // workspace name and a key under two characters are caught.
  await page.getByLabel('Handle').fill('lead')
  await page.getByLabel('Display name').fill('Lead')
  await page.getByLabel('Password', { exact: true }).fill('short')
  await page.getByLabel('Password again').fill('different')
  const key = page.getByLabel('Workspace key')
  // The key's rules show as the person types: upper case as typed, and the
  // ticket keys it makes.
  await key.fill('s')
  await expect(key).toHaveValue('S')
  await expect(page.getByTestId('workspace-key-hint')).toHaveText('2 to 10 capital letters or digits, starting with a letter. Its tickets read S-1, S-2.')
  await page.getByRole('button', { name: 'Create operator' }).click()
  await expect(page).toHaveURL(/\/setup#/)
  await expect(page.getByText('A workspace needs a name.')).toBeVisible()
  await expect(key).toHaveAccessibleDescription(/2 to 10 capital letters or digits, starting with a letter\./)
  await expect(key).toHaveAttribute('aria-invalid', 'true')
  // A character the rule never takes is named at once, before sending.
  await key.fill('S-1')
  await expect(key).toHaveAccessibleDescription(/Letters and digits only, starting with a letter\.$/)

  const r = await new AxeBuilder({ page }).analyze()
  expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])

  const password = 'a long enough password'
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByLabel('Password again').fill(password)
  await page.getByLabel('Workspace name').fill('Studio')
  await key.fill('stu')
  await expect(page.getByTestId('workspace-key-hint')).toContainText('Its tickets read STU-1, STU-2.')
  await page.getByRole('button', { name: 'Create operator' }).click()

  await expect(page).toHaveURL(/\/w\/STU\/board$/)
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  // The board's heading is its name; the switcher names the workspace (R121b).
  await expect(page.getByRole('heading', { name: 'Board', exact: true })).toBeVisible()
  await expectWorkspace(page, 'STU')
  // The Basic workflow's states, in config order, each with its count: as
  // columns, or on a phone as tabs above the one column shown.
  const heads = page.getByTestId('column-head')
  await expect(heads.first()).toHaveAttribute('data-state', 'backlog')
  if (isMobile) await expect(page.getByRole('tablist', { name: 'States' }).getByRole('tab')).toHaveCount(9)
  else await expect(heads).toHaveCount(9)
  await expect(page.getByTestId('live-mark')).toHaveAttribute('data-state', 'live')
  // It is the server's only workspace: no Basic was made beside it.
  const list = await page.evaluate(async () => (await (await fetch('/v1/workspaces')).json()).workspaces.map((w: { key: string; name: string }) => `${w.key} ${w.name}`))
  expect(list).toEqual(['STU Studio'])

  // The session survives a reload: the cookie signs the page in again.
  await page.reload()
  await expect(page).toHaveURL(/\/w\/STU\/board$/)
  await expect(page.getByTestId('board')).toBeVisible()

  // The setup link, opened again by the signed-in operator, shows no form.
  await page.goto(`/setup#${token}`)
  await expect(page.getByTestId('setup-done')).toContainText('Setup is done: you are signed in as lead.')
  await expect(page.getByRole('button', { name: 'Create operator' })).toHaveCount(0)
})

test('a spent setup link is refused, and the page says to sign in', async ({ page, lead }) => {
  await page.goto(`/setup#${lead.setupToken}`)
  await page.getByLabel('Handle').fill('other')
  await page.getByLabel('Password', { exact: true }).fill('another long password')
  await page.getByLabel('Password again').fill('another long password')
  await page.getByLabel('Workspace name').fill('Other')
  await page.getByLabel('Workspace key').fill('OTHER')
  await page.getByRole('button', { name: 'Create operator' }).click()
  // A spent link is refused as a credential (401), or setup is done (404):
  // nothing is created, the form is gone and the page offers sign-in.
  const done = page.getByTestId('setup-done')
  await expect(done).toContainText('This setup link was already used or has expired. If setup is done, sign in.')
  await expect(done.getByRole('link', { name: 'sign in' })).toHaveAttribute('href', '/login')
  await expect(page.getByRole('button', { name: 'Create operator' })).toHaveCount(0)
  await expect(page).toHaveURL(/\/setup#/)
  const people = (await lead.web.call('GET', '/v1/people')).body.people.map((p: { handle: string }) => p.handle)
  expect(people).toEqual(['lead'])
  expect((await lead.web.call('GET', '/v1/agents')).body.total).toBe(0)
  const keys = (await lead.web.call('GET', '/v1/workspaces')).body.workspaces.map((w: { key: string }) => w.key)
  expect(keys).toEqual(['BASIC'])
})

// The pictures (BATON_SCREENS): the operator's view of the setup page,
// Slate light and Graphite dark, as the browser keeps a look before sign-in.
const out = process.env.BATON_SCREENS
for (const [palette, theme] of [['slate', 'light'], ['graphite', 'dark']] as const) {
  test(`setup page screens, ${palette}-${theme}`, async ({ page, baton }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    const dir = join(out!, info.project.name, `${palette}-${theme}`)
    mkdirSync(dir, { recursive: true })
    await page.addInitScript(([p, t]) => (localStorage.setItem('baton.palette', p), localStorage.setItem('baton.theme', t)), [palette, theme])
    await page.goto(`/setup#${baton.setupToken()}`)
    await page.getByLabel('Handle').fill('lead')
    await page.getByLabel('Display name').fill('Lead')
    if ((await page.getByLabel('Workspace key').count()) > 0) {
      await page.getByLabel('Workspace name').fill('Studio')
      await page.getByLabel('Workspace key').fill('stu')
    }
    await page.waitForTimeout(300)
    await page.screenshot({ path: join(dir, '01-operator-setup-page.png') })
  })
}

test.describe('with the demo', () => {
  test.use({ demo: true })

  test("a key that is taken is refused in the house style, with the fix, and the operator chooses another", async ({ page, baton }) => {
    await page.goto(`/setup#${baton.setupToken()}`)
    await page.getByLabel('Handle').fill('lead')
    await page.getByLabel('Password', { exact: true }).fill('a long enough password')
    await page.getByLabel('Password again').fill('a long enough password')
    await page.getByLabel('Workspace name').fill('Studio')
    await page.getByLabel('Workspace key').fill('PA')
    await page.getByRole('button', { name: 'Create operator' }).click()
    // The demo's Project A holds PA: the server names the field, and the fix.
    const refusal = page.getByRole('alert').filter({ hasText: 'already used' })
    await expect(refusal).toHaveAttribute('data-code', 'validation_failed')
    await expect(refusal).toContainText('The workspace key PA is already used.')
    await expect(refusal).toContainText("Choose another key: each workspace's key is unique, and prefixes its ticket keys.")
    await expect(page).toHaveURL(/\/setup#/)
    const r = await new AxeBuilder({ page }).analyze()
    expect(r.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(' ')).join('; ')}`)).toEqual([])

    await page.getByLabel('Workspace key').fill('STU')
    await page.getByRole('button', { name: 'Create operator' }).click()
    // It lands on the workspace it named, not the demo's.
    await expect(page).toHaveURL(/\/w\/STU\/board$/)
    await expectWorkspace(page, 'STU')
  })
})
