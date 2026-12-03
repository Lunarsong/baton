// API clients the end-to-end tests drive the server with besides the
// browser: a web client that behaves as a browser does (the session cookie,
// the CSRF token, and public_url as Origin), and a bearer client for an
// agent's session or connection token. Both go to baton itself.
import { randomBytes } from 'node:crypto'
import type { Baton } from './server'

export interface Reply<T = any> {
  status: number
  body: T
}

type Query = Record<string, string | number | boolean | undefined>

function withQuery(path: string, q?: Query): string {
  if (!q) return path
  const p = new URLSearchParams()
  for (const [k, v] of Object.entries(q)) if (v !== undefined) p.set(k, String(v))
  const s = p.toString()
  return s ? `${path}?${s}` : path
}

async function send(base: string, method: string, path: string, headers: Record<string, string>, body?: unknown, q?: Query): Promise<{ r: Response; reply: Reply }> {
  const h: Record<string, string> = { ...headers }
  if (body !== undefined) h['Content-Type'] = 'application/json'
  const r = await fetch(base + withQuery(path, q), { method, headers: h, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await r.text()
  let parsed: unknown = text
  try {
    parsed = text ? JSON.parse(text) : undefined
  } catch {
    // Left as text.
  }
  return { r, reply: { status: r.status, body: parsed } }
}

/** One file for an upload: its bytes, its name and its type. */
export interface UploadFile {
  name: string
  bytes: Uint8Array | Buffer
  type?: string
}

export interface UploadForm {
  entry?: string
  meta?: Record<string, string>
  idempotency_key?: string
  /** page uploads the file, a zip with index.html at its root, as an interactive page (R400). */
  kind?: 'page'
}

/**
 * attachment.upload's multipart body (slice 4 plan, section 2; R156): the
 * parts in the order the server reads them, the file last.
 */
function uploadBody(file: UploadFile, form: UploadForm = {}): FormData {
  const f = new FormData()
  if (form.idempotency_key) f.append('idempotency_key', form.idempotency_key)
  if (form.entry) f.append('entry', form.entry)
  if (form.meta) f.append('meta', JSON.stringify(form.meta))
  if (form.kind) f.append('kind', form.kind)
  f.append('file', new Blob([new Uint8Array(file.bytes)], { type: file.type ?? 'application/octet-stream' }), file.name)
  return f
}

async function sendUpload(base: string, ticket: string, headers: Record<string, string>, file: UploadFile, form?: UploadForm): Promise<Reply> {
  const r = await fetch(`${base}/v1/tickets/${encodeURIComponent(ticket)}/attachments`, { method: 'POST', headers, body: uploadBody(file, form) })
  const text = await r.text()
  let parsed: unknown = text
  try {
    parsed = text ? JSON.parse(text) : undefined
  } catch {
    // Left as text.
  }
  return { status: r.status, body: parsed }
}

/** Fails with the reply when its status is not the one wanted. */
export function want<T>(r: Reply<T>, status: number, what: string): T {
  if (r.status !== status) throw new Error(`${what}: wanted ${status}, got ${r.status}: ${JSON.stringify(r.body).slice(0, 600)}`)
  return r.body
}

/** A human's web session, as a browser holds it. */
export class WebClient {
  constructor(
    readonly baton: Baton,
    readonly cookieName: string,
    readonly cookie: string,
    public csrf: string,
  ) {}

  async call(method: string, path: string, body?: unknown, q?: Query): Promise<Reply> {
    const headers: Record<string, string> = {
      Cookie: `${this.cookieName}=${this.cookie}`,
      Origin: this.baton.apiUrl,
      'Baton-Client': 'web',
    }
    if (method !== 'GET') headers['X-CSRF-Token'] = this.csrf
    return (await send(this.baton.apiUrl, method, path, headers, body, q)).reply
  }

  /** Uploads a file to a ticket as this session (attachment.upload). */
  async upload(ticket: string, file: UploadFile, form?: UploadForm): Promise<Reply> {
    const headers = { Cookie: `${this.cookieName}=${this.cookie}`, Origin: this.baton.apiUrl, 'Baton-Client': 'web', 'X-CSRF-Token': this.csrf }
    return sendUpload(this.baton.apiUrl, ticket, headers, file, form)
  }

  /** The cookie to put in a browser context, so the page is signed in as this session. */
  browserCookie(url: string) {
    return { name: this.cookieName, value: this.cookie, url, httpOnly: true, sameSite: 'Lax' as const }
  }
}

/** A bearer credential: an agent's session token, a connection token, or a link. */
export class BearerClient {
  constructor(
    readonly baton: Baton,
    readonly token: string,
  ) {}

  async call(method: string, path: string, body?: unknown, q?: Query): Promise<Reply> {
    return (await send(this.baton.apiUrl, method, path, { Authorization: `Bearer ${this.token}`, 'Baton-Client': 'cli/0.1.0' }, body, q)).reply
  }

  /** Uploads a file to a ticket under this credential; an agent names an idempotency key. */
  async upload(ticket: string, file: UploadFile, form: UploadForm = {}): Promise<Reply> {
    const headers = { Authorization: `Bearer ${this.token}`, 'Baton-Client': 'cli/0.1.0' }
    return sendUpload(this.baton.apiUrl, ticket, headers, file, { idempotency_key: `${ticket}:attach:${file.name}:${randomBytes(4).toString('hex')}`, ...form })
  }
}

/** Reads the session cookie a sign-in, setup or accepted link set. */
function sessionCookie(r: Response): { name: string; value: string } {
  for (const c of r.headers.getSetCookie()) {
    const m = c.match(/^((?:__Host-)?baton_session)=([^;]*)/)
    if (m && m[2]) return { name: m[1], value: m[2] }
  }
  throw new Error(`no session cookie in the reply (${r.status})`)
}

/**
 * Completes setup through the API: the first operator, signed in. Setup
 * names the first workspace (R364); the tests name it BASIC, Basic, so it
 * has the Basic workflow under the key the suite reads.
 */
export async function setupOperator(baton: Baton, handle = 'lead', password = randomPassword()): Promise<{ web: WebClient; password: string; setupToken: string }> {
  const setupToken = baton.setupToken()
  const body = { handle, display_name: 'Lead', password, workspace_key: 'BASIC', workspace_name: 'Basic' }
  const { r, reply } = await send(baton.apiUrl, 'POST', '/v1/setup', { Authorization: `Bearer ${setupToken}`, Origin: baton.apiUrl }, body)
  want(reply, 201, 'setup.complete')
  const c = sessionCookie(r)
  return { web: new WebClient(baton, c.name, c.value, reply.body.csrf_token), password, setupToken }
}

/** Signs a human in through the API. */
export async function login(baton: Baton, handle: string, password: string): Promise<WebClient> {
  const { r, reply } = await send(baton.apiUrl, 'POST', '/v1/auth/login', { Origin: baton.apiUrl }, { handle, password })
  want(reply, 200, 'auth.login')
  const c = sessionCookie(r)
  return new WebClient(baton, c.name, c.value, reply.body.csrf_token)
}

/** A password that passes the rules: 12 to 256 characters, not the handle. */
export function randomPassword(): string {
  return `pw-${randomBytes(12).toString('hex')}`
}

const crockford = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'

/** A fresh install id: 26 Crockford base32 characters, as baton enroll makes. */
export function installID(): string {
  return Array.from(randomBytes(26), (b) => crockford[b & 31]).join('')
}

export interface AgentSession {
  handle: string
  host: string
  connectionId: string
  sessionId: string
  installId: string
  /** The connection token's client. */
  connection: BearerClient
  session: BearerClient
}

/** The client version the end-to-end tests report: a fresh install sets no minimum. */
export const CLIENT_VERSION = '0.1.0'

/** A connection's own path, under its agent: /v1/agents/impl-1/connections/c_…, then rest ("/revoke"). */
export function connectionPath(agent: string, id: string, rest = ''): string {
  return `/v1/agents/${encodeURIComponent(agent)}/connections/${encodeURIComponent(id)}${rest}`
}

/** The powers a connection's scopes give, which adding it must confirm (R95(a)). */
export function powersOf(scopes: readonly string[]): string[] {
  return scopes.filter((s) => s === 'decide' || s === 'propose' || s === 'provision' || s.startsWith('arcs'))
}

/** Enrols a connection with its code and starts an agent session on it, through the API. */
export async function enrolAndStart(baton: Baton, code: string, host: string, roles: Record<string, string>): Promise<Omit<AgentSession, 'handle'>> {
  const installId = installID()
  const enrol = want(await new BearerClient(baton, code).call('POST', '/v1/enroll', { install_id: installId, host_label: host, client_version: CLIENT_VERSION }), 201, 'connection.enroll')
  const connection = new BearerClient(baton, enrol.connection_token)
  const started = want(
    await connection.call('POST', '/v1/sessions', { acting_roles: roles, install_id: installId, host_label: host, client_version: CLIENT_VERSION }),
    201,
    'session.start',
  )
  return { host, connectionId: enrol.connection.id, sessionId: started.session.id, installId, connection, session: new BearerClient(baton, started.session_token) }
}

/**
 * Makes an agent member of ws with role, adds a connection for it on host
 * with lead as the responsible human, enrols it and starts a session: the
 * cast's "impl-1 on box-a", built through the real operations. Slice 2b: an
 * agent that answers decisions needs the decide scope, which write does not
 * imply; each power the scopes give is confirmed.
 */
export async function agentOn(lead: WebClient, ws: string, handle: string, host: string, role: string, scopes: ('read' | 'write' | 'claim' | 'decide' | 'propose' | 'provision' | 'attach' | 'arcs_propose' | 'arcs' | 'arcs_approve')[] = ['read', 'write']): Promise<AgentSession> {
  const exists = await lead.call('GET', '/v1/agents?limit=200')
  const known = (exists.body?.agents ?? []).some((a: { handle: string }) => a.handle === handle)
  if (!known) want(await lead.call('POST', '/v1/agents', { handle }), 201, 'agent.create')
  const members = want(await lead.call('GET', `/v1/workspaces/${ws}/members?limit=200`), 200, 'member.list')
  if (!(members.members ?? []).some((m: { handle: string }) => m.handle === handle)) {
    want(await lead.call('POST', `/v1/workspaces/${ws}/members`, { handle, access: 'agent', roles: [role] }), 201, 'member.add')
  }
  const added = want(
    await lead.call('POST', `/v1/agents/${handle}/connections`, { host_label: host, workspaces: [ws], scopes, ...(powersOf(scopes).length ? { confirm: powersOf(scopes) } : {}), responsible: 'lead' }),
    201,
    'connection.add',
  )
  return { handle, ...(await enrolAndStart(lead.baton, added.enrolment_code, host, { [ws]: role })) }
}

/** Accepts an invitation or reset link through the API, as its page does: a password, then signed in. */
export async function acceptLink(baton: Baton, link: string): Promise<Reply> {
  // The link carries its token after "#", then "&handle=".
  const token = String(link).split('#')[1].split('&')[0]
  return (await send(baton.apiUrl, 'POST', '/v1/password-links/accept', { Authorization: `Bearer ${token}`, Origin: baton.apiUrl }, { password: randomPassword() })).reply
}

/**
 * Creates a human, accepts its invitation through the API and adds it to ws
 * with access: its web session, as a browser holds it. displayName, when
 * given, is the name people see.
 */
export async function humanOn(lead: WebClient, ws: string, handle: string, access: 'admin' | 'member' | 'viewer', roles: string[] = [], displayName?: string): Promise<WebClient> {
  const created = want(await lead.call('POST', '/v1/people', displayName ? { handle, display_name: displayName } : { handle }), 201, 'person.create')
  // The link carries its token after "#", then "&handle=".
  const token = String(created.invitation_link).split('#')[1].split('&')[0]
  const { r, reply } = await send(lead.baton.apiUrl, 'POST', '/v1/password-links/accept', { Authorization: `Bearer ${token}`, Origin: lead.baton.apiUrl }, { password: randomPassword() })
  want(reply, 200, 'password.link_accept')
  want(await lead.call('POST', `/v1/workspaces/${ws}/members`, { handle, access, roles }), 201, 'member.add')
  const c = sessionCookie(r)
  return new WebClient(lead.baton, c.name, c.value, reply.body.csrf_token)
}
