// An approval that asks ines only for her view (R406 part 4): a ticket at
// awaiting-approval that owners alone approve or send back, shared by lead
// to ines to weigh in.
import type { Page } from '@playwright/test'
import { humanOn, want, type WebClient } from './api'
import { config } from './approve'
import { goalTicket, toApproval } from './needs'
import { key } from './ticket'

export const CODES = 'Gift card codes at checkout'

export async function approvalWeighIn(lead: WebClient): Promise<{ ticket: string; ines: WebClient }> {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create PA')
  const ines = await humanOn(lead, 'PA', 'ines', 'member', ['designer'])
  const c = await config(lead)
  const cfg = structuredClone(c.config)
  for (const e of cfg.workflow.transitions) if (e.label === 'approve' || e.label === 'reject') e.guards = { ...(e.guards ?? {}), allowed_roles: ['owner'] }
  want(await lead.call('PUT', '/v1/workspaces/PA/config', { idempotency_key: key('cfg'), expected_version: c.config_version, config: cfg }), 200, 'config.change')
  const ticket = await goalTicket(lead, CODES)
  await toApproval(lead, ticket)
  want(await lead.call('POST', `/v1/tickets/${ticket}/approval/share`, { idempotency_key: key('share'), to: ['ines'], level: 'weigh_in' }), 200, 'approval.share')
  return { ticket, ines }
}

/** The leanings an approval holds now. */
export async function leaningsOn(c: WebClient, t: string): Promise<{ by: string; lean: string; line?: string; at: number }[]> {
  return want(await c.call('GET', `/v1/tickets/${t}`, undefined, { full: true, view: 'current' }), 200, 'ticket.get').current.approval?.leanings ?? []
}

/** The person's own look, Graphite in a theme, as Settings saves it. */
export async function graphite(c: WebClient, theme: 'dark' | 'light') {
  const me = want(await c.call('GET', '/v1/auth/session'), 200, 'auth.session').person
  if (me.theme !== theme || me.palette !== 'graphite') want(await c.call('PATCH', '/v1/me', { expected_version: me.version, theme, palette: 'graphite' }), 200, 'me.update')
}

/** A picture for the record, when BATON_SHOTS names a folder. */
export async function shot(page: Page, name: string) {
  const dir = process.env.BATON_SHOTS
  if (dir) await page.screenshot({ path: `${dir}/${name}-${page.viewportSize()!.width}.png`, animations: 'disabled' })
}
