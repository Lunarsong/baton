// Helpers for the follow-up's approval tests (e2e/42 to 46): a device that
// asks to be let in (enrolment.request, no credential) and polls and picks
// its token up with its request code, as baton enroll --request does;
// proposals sent by an agent's session.
//
// The server believes X-Forwarded-For from loopback, which the tests name as
// a trusted proxy (support/server.ts), so a device can be given an address
// of its own: 198.51.100.0/24
// (TEST-NET-2) is one no connection or sign-in has used, a new address.
import type { Locator } from '@playwright/test'
import { want, installID, BearerClient, type Reply, type WebClient } from './api'
import type { Baton } from './server'
import { key } from './ticket'

/** An address no one has used: the card says "not seen before". */
export const NEW_ADDRESS = '198.51.100.7'

export interface AskInput {
  agent: string
  newAgent?: boolean
  host?: string
  /** A workspace with no role asks for its default role. */
  workspaces?: { workspace: string; role?: string }[]
  scopes?: string[]
  binding?: 'subnet' | 'exact' | 'off'
  note?: string
  /** The device's address, as a trusted proxy reports it; loopback when absent. */
  from?: string
}

export interface Asked {
  id: string
  userCode: string
  requestCode: string
  uri: string
  uriComplete: string
  expiresAt: number
  installId: string
  host: string
  from?: string
}

async function send(baton: Baton, method: string, path: string, headers: Record<string, string>, body?: unknown): Promise<Reply> {
  const r = await fetch(baton.apiUrl + path, { method, headers: { ...headers, ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) }, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await r.text()
  let parsed: unknown = text
  try {
    parsed = text ? JSON.parse(text) : undefined
  } catch {
    // Left as text.
  }
  return { status: r.status, body: parsed }
}

function deviceHeaders(from?: string): Record<string, string> {
  const h: Record<string, string> = { 'Baton-Client': 'cli/0.1.0' }
  if (from) h['X-Forwarded-For'] = from
  return h
}

/** A device asks to be let in; what it shows and keeps. */
export async function askToEnrol(baton: Baton, input: AskInput): Promise<Asked> {
  const installId = installID()
  const host = input.host ?? 'box-k'
  const body = {
    install_id: installId,
    host_label: host,
    client_version: '1.0.3',
    agent: input.agent,
    ...(input.newAgent ? { new_agent: true } : {}),
    workspaces: input.workspaces ?? [{ workspace: 'PA', role: 'coordinator' }],
    scopes: input.scopes ?? ['read', 'write'],
    ...(input.binding ? { address_binding: input.binding } : {}),
    ...(input.note ? { note: input.note } : {}),
  }
  // No credential, as auth.login: it carries the server's own origin.
  const r = want(await send(baton, 'POST', '/v1/enrolment-requests', { ...deviceHeaders(input.from), Origin: baton.apiUrl }, body), 201, 'enrolment.request')
  return { id: r.request.id, userCode: r.user_code, requestCode: r.request_code, uri: r.verification_uri, uriComplete: r.verification_uri_complete, expiresAt: r.expires_at, installId, host, from: input.from }
}

/** The device polls its request. */
export function pollStatus(baton: Baton, a: Asked): Promise<Reply> {
  return send(baton, 'GET', '/v1/enrolment-requests/self', { ...deviceHeaders(a.from), Authorization: `Bearer ${a.requestCode}` })
}

/** The device picks its connection token up with its request code. */
export function pickup(baton: Baton, a: Asked, override: { installId?: string } = {}): Promise<Reply> {
  return send(baton, 'POST', '/v1/enroll', { ...deviceHeaders(a.from), Authorization: `Bearer ${a.requestCode}` }, { install_id: override.installId ?? a.installId, host_label: a.host, client_version: '1.0.3' })
}

/** Starts an agent session with a picked-up connection token. */
export async function startOn(baton: Baton, a: Asked, connectionToken: string, roles: Record<string, string>): Promise<BearerClient> {
  const r = await send(baton, 'POST', '/v1/sessions', { ...deviceHeaders(a.from), Authorization: `Bearer ${connectionToken}` }, { acting_roles: roles, install_id: a.installId, host_label: a.host, client_version: '1.0.3' })
  want(r, 201, 'session.start')
  return new BearerClient(baton, r.body.session_token)
}

/** A request whole, as the approver reads it. */
export async function request(web: WebClient, id: string): Promise<any> {
  return want(await web.call('GET', `/v1/enrolment-requests/${id}`), 200, 'enrolment.get').request
}

/** An agent's session proposes an admin operation; its key. */
export async function propose(session: BearerClient, ws: string, operation: string, body: Record<string, unknown>, params: Record<string, string> = {}, reason = 'Needed for the next step.'): Promise<string> {
  const r = want(await session.call('POST', `/v1/workspaces/${ws}/proposals`, { idempotency_key: key('propose'), operation, params, body, reason }), 201, 'proposal.create')
  return r.proposal.key
}

/** A proposal whole. */
export async function proposal(c: WebClient | BearerClient, k: string): Promise<any> {
  return want(await c.call('GET', `/v1/proposals/${k}`, undefined, { full: true }), 200, 'proposal.get').proposal
}

/** The workspace's config and its version. */
export async function config(c: WebClient, ws = 'PA'): Promise<{ config: any; config_version: number }> {
  return want(await c.call('GET', `/v1/workspaces/${ws}/config`), 200, 'config.get')
}

/**
 * A request's Send bar as a phone draws it (decision-phone.html's Approve
 * screen): the words it shows (one line of them, whatever states the bar
 * holds), how many 20-pixel lines they take, whether any of them is cut
 * across, or down where they clip, and the bar's height.
 */
export async function phoneBarWords(bar: Locator): Promise<{ texts: string[]; lines: number; cut: boolean; height: number }> {
  return bar.evaluate((b) => {
    const shown = Array.from(b.querySelectorAll<HTMLElement>('[data-testid="send-summary"], [data-testid="send-summary-phone"], [data-testid="send-problem"], [data-testid="send-short"]')).filter((e) => e.offsetWidth > 1 && e.offsetHeight > 1)
    const clips = (e: HTMLElement) => getComputedStyle(e).overflowY !== 'visible'
    return {
      texts: shown.map((e) => (e.textContent ?? '').trim()),
      lines: shown.reduce((n, e) => n + Math.round(e.getBoundingClientRect().height / 20), 0),
      cut: shown.some((e) => e.scrollWidth > e.clientWidth + 1 || (clips(e) && e.scrollHeight > e.clientHeight + 1)),
      height: Math.round(b.getBoundingClientRect().height),
    }
  })
}
