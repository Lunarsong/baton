// Playwright test 83 (slice 4 plan, sections 2 and 7; R64, R84c;
// templates.md, A template proposal): coord-1, an agent with propose,
// proposes Bug report version 2 with environment required, and is refused
// writing it itself; the list marks "1 proposed"; lead opens its card, which
// shows the version read-only and its Diff against the active one, and
// approves it there, never from a row; the version is active. An agent's
// allowed text waits on the Lint page and is approved on its card too.
import { agentOn, want } from './support/api'
import { undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'

const BUG = {
  target_kind: 'ticket',
  target: 'bug',
  fields: [
    { name: 'environment', type: 'text', max: 200, required: true, doc: 'Where it happens: the build, the platform, the account kind.' },
    { name: 'checks', type: 'checklist', items: [{ text: 'Reproduce the bug', done_when: 'A failing test or a recorded run shows it' }, { text: 'Fix it and verify the fix', done_when: 'The failing test passes and no other test fails' }] },
  ],
  sections: [{ heading: 'Steps to reproduce', required: true, hint: 'Numbered steps from a clean start.' }, { heading: 'Expected' }, { heading: 'Actual' }],
}

test('a template proposal: the agent is refused writing it, lead approves it on its card @desktop', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-c', 'coordinator', ['read', 'write', 'propose'])
  const refused = await coord.session.call('POST', '/v1/workspaces/PA/templates/bug-report', { ...BUG, idempotency_key: `e2e:tpl:${Date.now()}` })
  expect(refused.status).toBe(403)
  want(await coord.session.call('POST', '/v1/workspaces/PA/templates/bug-report/versions', { ...BUG, activate: true, reason: 'Every bug report needs the environment.', idempotency_key: `e2e:tplp:${Date.now()}` }), 201, 'template.propose')

  await page.goto('/w/PA/templates')
  await expect(page.locator('[data-testid="template-row"][data-key="bug-report"]').getByTestId('template-proposed')).toHaveText('1 proposed')
  await page.getByRole('link', { name: 'Bug report' }).click()
  await page.getByTestId('template-proposal').getByRole('link', { name: 'Review' }).click()
  await expect(page).toHaveURL(/\/p\//)
  const card = page.getByTestId('template-proposal-card')
  await expect(card).toContainText('environment')
  await expect(card.getByTestId('template-proposal-diff')).toContainText('required')
  await page.getByRole('button', { name: /^Approve/ }).last().click()
  await expect(page.locator('#main').getByText(/approved/i).first()).toBeVisible()
  const t = want(await lead.web.call('GET', '/v1/workspaces/PA/templates/bug-report'), 200, 'template.get').template
  expect(t.active_version).toBe(1)
  expect(t.fields.find((f: { name: string }) => f.name === 'environment').required).toBe(true)
})

test('an agent’s allowed text waits on the Lint page and is approved on its card @desktop', async ({ leadPage: page, lead }) => {
  await undoWindow(page, 0)
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'propose'])
  want(await impl.session.call('POST', '/v1/workspaces/PA/proposals', { operation: 'lint_allow.add', params: { ws: 'PA' }, body: { kind: 'literal', pattern: '/srv/app/', rule: 'abs-path', reason: 'The service image’s working directory' }, reason: 'Our build paths are not secrets.', idempotency_key: `e2e:allow:${Date.now()}` }), 201, 'proposal.create')
  await page.goto('/w/PA/admin/lint')
  const waiting = page.getByTestId('lint-allow-proposal')
  await expect(waiting).toContainText('waits for approval')
  await waiting.getByRole('link', { name: 'Review' }).click()
  const card = page.getByTestId('allow-proposal-card')
  await expect(card).toContainText('/srv/app/')
  await expect(card).toContainText('abs-path')
  await page.getByRole('button', { name: /^Approve/ }).last().click()
  await expect(page.locator('#main').getByText(/approved/i).first()).toBeVisible()
  const allow = want(await lead.web.call('GET', '/v1/workspaces/PA/lint/allow'), 200, 'lint_allow.list').allow
  expect(allow.map((a: { pattern: string }) => a.pattern)).toContain('/srv/app/')
})
