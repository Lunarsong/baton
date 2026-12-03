// Done takes a merge or a result (R208): a state's required_one_of sets in
// the workflow editor's Required fields tab, "or" between them, one control
// beside the picker adding a set; and the move's dialog asking for one set
// and sending only what is filled. With BATON_SCREENS set, the tab and the
// dialog are captured in Slate light and Graphite dark.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { want, type WebClient } from './support/api'
import { config } from './support/approve'
import { expect, test } from './support/fixtures'
import { LOOKS, lookName, newTicket, openTicket, pickMove, setLook } from './support/ticket'

/** Opens the workflow editor's Required fields tab: a tab on a desktop, Show on a phone. */
async function openFields(page: Page) {
  await page.goto('/w/PA/admin/workflow')
  await expect(page.getByTestId('wf-lane').locator('button[data-key]').first()).toBeVisible()
  const show = page.getByRole('combobox', { name: 'Show' })
  if (await show.isVisible()) await show.selectOption('fields')
  else await page.getByRole('tab', { name: 'Required fields' }).click()
  await expect(page.getByTestId('wf-fields')).toBeVisible()
}

/** Adds a move from backlog straight to done, so a new ticket can be moved there. */
async function backlogToDone(web: WebClient) {
  const got = await config(web)
  const cfg = structuredClone(got.config)
  cfg.workflow.transitions.push({ from: ['backlog'], to: 'done' })
  want(await web.call('PUT', '/v1/workspaces/PA/config', { config: cfg, expected_version: got.config_version }), 200, 'config.change')
}

test('done’s field sets show with “or” between them; a set is added beside the picker, one removed with its last field, and the save keeps both', async ({ leadPage: page, lead }) => {
  await openFields(page)
  const sets = page.getByRole('group', { name: 'Field sets done requires: every field of one set' })
  // Each set's fields: the chips, not the Add beside them.
  await expect(sets.getByRole('group').locator(':scope > span')).toHaveText(['merged_revision', 'result_ref'])
  await expect(sets.getByText('or', { exact: true })).toHaveCount(1)
  // One control beside the required-fields picker adds a set.
  await page.getByRole('group', { name: 'Fields done requires' }).getByLabel('Add a field set to done: a move needs every field of one set').selectOption('head_revision')
  await expect(sets.getByText('or', { exact: true })).toHaveCount(2)
  await page.getByLabel('Add a field to done’s set 3').selectOption('verification')
  await expect(sets.getByRole('group', { name: 'done’s set 3' }).locator(':scope > span')).toHaveText(['head_revision', 'verification'])
  // A set's last field removed removes the set.
  await page.getByRole('button', { name: 'Remove result_ref from done’s set 2' }).click()
  await expect(sets.getByRole('group')).toHaveCount(2)
  await page.getByTestId('wf-review-open').click()
  await expect(page.getByTestId('wf-review')).toContainText('field sets')
  await page.getByTestId('wf-save').click()
  await page.getByTestId('wf-confirm-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  const done = (await config(lead.web)).config.workflow.states.find((s: { name: string }) => s.name === 'done')
  expect(done.required_one_of).toEqual([['merged_revision'], ['head_revision', 'verification']])
})

test('an admin adopts the rule in a workspace made before it, as the README’s Upgrading says', async ({ leadPage: page, lead }) => {
  // The workspace as an earlier build made it: done requires merged_revision, and there is no result_ref.
  const got = await config(lead.web)
  const old = structuredClone(got.config)
  const st = old.workflow.states.find((s: { name: string }) => s.name === 'done')
  delete st.required_one_of
  st.required_fields = ['merged_revision']
  delete old.fields.result_ref
  want(await lead.web.call('PUT', '/v1/workspaces/PA/config', { config: old, expected_version: got.config_version }), 200, 'config.change')
  // 1. The config page: the field.
  await page.goto('/w/PA/admin/config#json')
  const area = page.getByLabel('Config (JSON)')
  const cfg = JSON.parse(await area.inputValue())
  cfg.fields.result_ref = { type: 'reference' }
  await area.fill(JSON.stringify(cfg, null, 2))
  await page.getByRole('button', { name: 'Save config' }).click()
  await expect(page.getByText(/^Config saved: version \d+\.$/)).toBeVisible()
  // 2. Required fields: done selected in the columns, two sets for it, then
  // merged_revision off its fields (a phone folds away a state left
  // requiring none). Add a set… shows on a state with sets or the selected
  // one only, so done, without sets yet, has none until it is selected.
  await openFields(page)
  const add = page.getByLabel('Add a field set to done: a move needs every field of one set')
  await expect(add).toHaveCount(0)
  await page.getByTestId('wf-lane').locator('button[data-key="done"]').click()
  await add.selectOption('merged_revision')
  await add.selectOption('result_ref')
  await page.getByRole('button', { name: 'Stop requiring merged_revision in done' }).click()
  await expect(page.getByRole('group', { name: 'Field sets done requires: every field of one set' }).getByText('or', { exact: true })).toHaveCount(1)
  // 3. Review and save.
  await page.getByTestId('wf-review-open').click()
  await expect(page.getByTestId('wf-review')).toContainText('done: field sets none → merged_revision, or result_ref')
  await page.getByTestId('wf-save').click()
  await page.getByTestId('wf-confirm-save').click()
  await expect(page.getByTestId('wf-bar')).toHaveCount(0)
  const done = (await config(lead.web)).config.workflow.states.find((s: { name: string }) => s.name === 'done')
  expect(done.required_one_of).toEqual([['merged_revision'], ['result_ref']])
  expect(done.required_fields ?? []).toEqual([])
})

test('a move to done asks for a merge or a result, and sends only the one filled', async ({ leadPage: page, lead }) => {
  await backlogToDone(lead.web)
  const t = await newTicket(lead.web, 'Measure the cold start')
  await openTicket(page, t)
  await pickMove(page, t, 'done')
  const form = page.getByTestId('missing-fields')
  await expect(form).toContainText('This move needs Merged revision, or Result ref.')
  await expect(form.getByRole('group', { name: 'One set is enough: Merged revision, or Result ref' }).getByText('or', { exact: true })).toBeVisible()
  // Neither filled: each says one set is enough, and nothing is sent.
  await page.getByRole('button', { name: 'Move to done' }).click()
  await expect(form.getByText('One set is enough: Merged revision, or Result ref.')).toHaveCount(2)
  // A bad reference is refused here, as the server would.
  const ref = form.getByLabel('Result ref', { exact: true })
  await ref.fill('two words')
  await page.getByRole('button', { name: 'Move to done' }).click()
  await expect(form.getByText(/^A revision, an http or https address/)).toBeVisible()
  await ref.fill('v1.4.0')
  await page.getByRole('button', { name: 'Move to done' }).click()
  await expect(form).toHaveCount(0)
  const got = want(await lead.web.call('GET', `/v1/tickets/${t}`), 200, 'ticket.get').ticket
  expect(got.state).toBe('done')
  expect(got.fields).toMatchObject({ result_ref: 'v1.4.0' })
  expect(got.fields?.merged_revision).toBeUndefined()
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`required field sets screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    // The tab as a whole page; the dialog as the screen shows it.
    const shot = async (file: string, fullPage = true) => {
      await page.waitForTimeout(200)
      await page.screenshot({ path: join(dir, `${file}.png`), fullPage })
    }
    await backlogToDone(lead.web)
    await setLook(lead, look, { page, path: '/w/PA/admin/workflow' })
    await openFields(page)
    await shot('20-fields')
    const t = await newTicket(lead.web, 'Publish the release notes')
    await openTicket(page, t)
    await pickMove(page, t, 'done')
    await expect(page.getByTestId('missing-fields')).toBeVisible()
    await shot('21-move-to-done', false)
  })
}
