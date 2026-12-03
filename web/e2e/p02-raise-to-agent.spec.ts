// Playwright test p02 (the polish batch, round 0; ruling R94): the raise
// form makes its addressee an explicit choice. It has no default; it warns
// when the request would come back to the asker; and for an agent it
// offers only the kinds that agent may answer, says whether its connection
// holds decide, and names each kind it may not answer and why. A decision
// raised to an agent this way is one the agent can answer.
import { agentOn, want } from './support/api'
import { answer, decision, undoWindow } from './support/decision'
import { expect, test } from './support/fixtures'
import { pickIn } from './support/picker'
import { newTicket } from './support/ticket'

test('raise a decision to an agent: only its kinds, its decide scope, then its answer @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  await undoWindow(page, 0)
  const coord = await agentOn(lead.web, 'PA', 'coord-1', 'box-k', 'coordinator', ['read', 'write', 'decide'])
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const t = await newTicket(lead.web, 'Raise: the receipts template', { goal: 'Receipts use one template.' })

  await page.goto(`/w/PA/decide/new?blocks=${t}`)
  const form = page.getByTestId('raise-form')
  await expect(page.getByTestId('raise-question-or-decision')).toContainText('A decision chooses between options')
  const to = form.getByTestId('raise-addressee')
  const kindValues = () => form.getByTestId('raise-kind').locator('option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value))
  await expect(to.getByTestId('picker-open')).toHaveText('Choose who answers…')

  // No default: Ask is refused in the form until someone is chosen.
  await form.getByTestId('raise-question').fill('Which receipts template: the shop one, or a new one?')
  await form.getByTestId('raise-label-0').fill('The shop template')
  await form.getByTestId('raise-label-1').fill('A new template')
  let raised = 0
  page.on('request', (r) => {
    if (r.method() === 'POST' && r.url().endsWith('/v1/workspaces/PA/decisions')) raised++
  })
  await form.getByTestId('raise-submit').click()
  await expect(form.getByText('Choose who answers.')).toBeVisible()
  expect(raised).toBe(0)

  // Role owner, which lead holds, comes back to lead: the form says so.
  await pickIn(to, 'role:owner')
  await expect(form.getByTestId('raise-back')).toHaveText('This goes to you, as role owner: you could answer it yourself.')
  await expect.poll(kindValues).toContain('scope')

  // An agent without decide: only technical is offered, and the form says it cannot answer yet.
  await pickIn(to, 'impl-1')
  await expect(form.getByTestId('raise-back')).toHaveCount(0)
  await expect.poll(kindValues).toEqual(['technical'])
  await expect(form.getByTestId('raise-agent')).toContainText('impl-1 may answer technical; only those are offered.')
  await expect(form.getByTestId('raise-agent-not')).toContainText('scope is humans only')
  await expect(form.getByTestId('raise-agent-not')).toContainText('process needs an agent with role coordinator')
  await expect(form.getByTestId('raise-agent-decide')).toContainText('None of its connections here has decide')

  // The coordinator, whose connection holds decide: process and technical.
  await pickIn(to, 'coord-1')
  await expect.poll(kindValues).toEqual(['process', 'technical'])
  await expect(form.getByTestId('raise-agent-decide')).toHaveText('Its connection box-k has the decide permission, which answering needs.')
  await form.getByTestId('raise-kind').selectOption('technical')
  await form.getByTestId('raise-submit').click()
  await expect(page.getByTestId('decision-page')).toBeVisible()
  const k = (await page.getByTestId('decision-page').getAttribute('data-key'))!
  expect(await decision(lead.web, k)).toMatchObject({ addressee: 'coord-1', kind: 'technical', state: 'open', blocks: [t] })

  // And the agent can answer it.
  want(await answer(coord.session, k, { kind: 'option', option: 'A' }), 201, 'decision.answer by the agent')
  expect((await decision(lead.web, k)).state).toBe('answered')
})
