// Slice 3's ticket page (plan section 6; ticket-3.html): Break claim ends
// another holder's claim with a reason, and may add a wait so the work
// stops too; a claim that changed while the dialog was open is read again
// and shown, with the reason kept, before anything is sent again.
import { agentOn, want } from './support/api'
import { heldTicket } from './support/claims'
import { expect, test } from './support/fixtures'
import { waits } from './support/needs'
import { openTicket } from './support/ticket'

test('@desktop breaking a claim with a wait ends the claim and adds the wait', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = await heldTicket(lead.web, impl, 'Stop charging twice on a retried payment')
  await openTicket(page, t)
  const line = page.getByTestId('hold-line')
  await expect(line.getByTestId('hold-holder')).toContainText('impl-1 lead’s agent · box-b')
  // Quiet, as ticket-3.html draws Break claim (BAT-104): no edge or fill, its words in the danger tone.
  const look = await line.getByTestId('hold-break').evaluate((b) => {
    const cs = getComputedStyle(b)
    const probe = document.createElement('span')
    probe.style.color = 'var(--danger)'
    b.parentElement!.append(probe)
    const danger = getComputedStyle(probe).color
    probe.remove()
    return { edge: cs.borderTopColor, fill: cs.backgroundColor, dangerWords: cs.color === danger }
  })
  expect(look).toEqual({ edge: 'rgba(0, 0, 0, 0)', fill: 'rgba(0, 0, 0, 0)', dangerWords: true })
  await line.getByTestId('hold-break').click()
  const d = page.getByTestId('claim-dialog-break')
  await d.getByLabel('Reason').fill('The retry design changes first.')
  await d.getByTestId('break-wait-on').check()
  await d.getByLabel('It waits for').fill('lead')
  await d.getByTestId('break-wait-why').fill('lead redraws the retry first.')
  await d.getByTestId('claim-dialog-go').click()
  await expect(d).toBeHidden()
  await expect(line.getByTestId('hold-holder')).toHaveText('Nobody holds it')
  const open = await waits(lead.web, t)
  expect(open.map((w) => [w.kind, w.target])).toEqual([['actor', 'lead']])
})

test('@desktop a claim that changed while the dialog was open is shown, and the reason kept', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-b', 'implementer')
  const t = await heldTicket(lead.web, impl, 'Show the card’s last four digits on the receipt')
  await openTicket(page, t)
  const line = page.getByTestId('hold-line')
  await line.getByTestId('hold-break').click()
  const d = page.getByTestId('claim-dialog-break')
  await d.getByLabel('Reason').fill('The receipt waits on the design.')
  // The agent hands off and releases meanwhile, so the claim the dialog read has ended.
  want(await impl.session.call('POST', `/v1/tickets/${t}/handoff`, { idempotency_key: `${t}:handoff:release`, stopped_at: 'The receipt line is drawn.', release: true }), 201, 'handoff.write with release')
  // The ticket's feed shows the release: the dialog says so before anything is sent.
  await expect(d.getByTestId('claim-changed')).toContainText(`Nobody holds ${t} now, so there is nothing to break.`)
  await d.getByTestId('claim-dialog-go').click()
  await expect(d).toBeVisible()
  await expect(d.getByRole('alert').filter({ hasText: 'does not match' })).toHaveCount(0)
  await expect(d.getByLabel('Reason')).toHaveValue('The receipt waits on the design.')
  // The release moved it back to Ready (BAT-D50 B): the line is gone, and the dialog stays with the reason.
  await expect(line).toHaveCount(0)
})
