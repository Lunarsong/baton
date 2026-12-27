// @vitest-environment jsdom
// The account page's Appearance and Keyboard (look step plan, sections 2.4
// and 7): the Theme and Palette groups, each preview drawn in its own
// palette and theme; a choice applied at once and sent alone; one request
// at a time, with the keyboard's focus kept; a refusal said in the
// person's words, with the account read again so the page shows what is
// stored and the next choice is sent against it; and the single-key
// shortcuts switch. The page runs through the real session and client,
// against a fetch that answers as the server does.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

type Handler = (method: string, path: string, body: unknown) => Promise<Response> | Response

const server = vi.hoisted(() => {
  const state: { handler: Handler | undefined; seen: { method: string; path: string; body: unknown }[] } = { handler: undefined, seen: [] }
  // The client is made when its module loads, with the fetch there then.
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const r = input instanceof Request ? input : new Request(String(input), init)
    const text = r.method === 'GET' ? '' : await r.text()
    const body = text ? JSON.parse(text) : undefined
    const path = new URL(r.url).pathname
    state.seen.push({ method: r.method, path, body })
    return state.handler!(r.method, path, body)
  }) as typeof fetch
  return state
})

import { useSession, SessionProvider } from '../session'
import { setSingleKeys } from '../lib/shortcuts'
import { ToastProvider } from '../ui/Toast'
import { MePage } from './Me'
import { keys } from '../api/queries'
import { clearCache, invalidate } from '../api/useApi'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': status < 400 ? 'application/json' : 'application/problem+json' } })

let person = { handle: 'lead', display_name: 'Lead', operator: true, theme: 'dark', palette: 'slate', shortcuts: true, version: 7 }
/** While holding, the first me.update waits until the test calls held(). */
let holding = false
let held: (() => void) | undefined
/** Who changed the account since the page read it, as the refusal's newest event names them. */
let changedBy: { actor: Record<string, unknown>; yours?: boolean } = { actor: { kind: 'human', handle: 'lead', credential: 'web_session' } }
/** While set, auth.session fails, as a read in a network outage does. */
let sessionDown = false

/** The account changed elsewhere: the page's version is now behind. */
function changeElsewhere(change: Partial<typeof person>) {
  person = { ...person, ...change, version: person.version + 1 }
}

function answer(method: string, path: string, body: unknown): Promise<Response> | Response {
  if (path === '/v1/auth/session') {
    if (sessionDown) return json({ type: 'about:blank', title: 'Unavailable', status: 503, code: 'internal', detail: 'The server is not answering.', fix: 'Try again.', retryable: true }, 503)
    return json({ csrf_token: 'csrf', memberships: [], person, session: { id: 's_1' } })
  }
  if (path === '/v1/connections') return json({ connections: [] })
  if (method === 'PATCH' && path === '/v1/me') {
    // A version behind is refused in the server's words, written for an API client.
    const sent = (body as { expected_version?: number }).expected_version
    if (sent !== person.version)
      return json(
        {
          type: 'about:blank',
          title: 'Conflict',
          status: 409,
          code: 'version_conflict',
          detail: `Person lead is at version ${person.version}; you sent ${sent}.`,
          fix: `Another session of lead (session s_…3XYZ) changed it at seq 12: merge your change into 'current' and resend with expected_version ${person.version}.`,
          retryable: false,
          events_since: [{ seq: 12, type: 'person.updated', at: 1_700_000_000_000, ...changedBy }],
        },
        409,
      )
    const reply = () => {
      const { expected_version: _, ...change } = body as Record<string, unknown>
      person = { ...person, ...change, version: person.version + 1 }
      return json({ person })
    }
    if (holding && !held) return new Promise<Response>((resolve) => (held = () => resolve(reply())))
    return reply()
  }
  return json({ type: 'about:blank', title: 'Not found', status: 404, code: 'not_found', detail: path, fix: '', retryable: false }, 404)
}

function Gate() {
  const { status } = useSession()
  return status === 'in' ? <MePage /> : null
}

let cleanup: (() => void)[] = []

async function mount(at = '/me') {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter initialEntries={[at]}>
        <ToastProvider>
          <SessionProvider>
            <Gate />
          </SessionProvider>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  await settle()
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

/** Lets the stubbed requests answer and React render. */
async function settle() {
  for (let i = 0; i < 5; i++) await act(async () => await new Promise((r) => setTimeout(r, 0)))
}

const html = () => document.documentElement
const radio = (host: HTMLElement, name: string, value: string) => host.querySelector<HTMLInputElement>(`input[name="${name}"][value="${value}"]`)!
const previews = (host: HTMLElement, name: string) =>
  [...host.querySelectorAll<HTMLElement>(`[data-testid="choose-${name}"] [data-testid^="preview-"]`)].map((p) => `${p.dataset.palette}:${p.dataset.theme}`)
const patches = () => server.seen.filter((r) => r.method === 'PATCH').map((r) => r.body)
/** Each toast's words (the newest also counts the others, "+1", on a phone). */
const toasts = (host: HTMLElement) => [...host.ownerDocument.querySelectorAll('[data-testid="toast"] > div')].map((t) => t.textContent)

beforeEach(() => {
  person = { handle: 'lead', display_name: 'Lead', operator: true, theme: 'dark', palette: 'slate', shortcuts: true, version: 7 }
  server.handler = answer
  server.seen = []
  held = undefined
  holding = false
  changedBy = { actor: { kind: 'human', handle: 'lead', credential: 'web_session' } }
  sessionDown = false
  delete html().dataset.theme
  delete html().dataset.palette
})

afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  setSingleKeys(true)
  localStorage.clear()
})

describe('the account page: Appearance', () => {
  it('shows Appearance first, then Keyboard, Display name, Password, Sign-in activity and Connections you answer for, each a region named by its heading', async () => {
    const host = await mount()
    const regions = [...host.querySelectorAll('section[aria-labelledby]')].filter((s) => s.parentElement?.closest('section') === null)
    expect(regions.map((s) => host.ownerDocument.getElementById(s.getAttribute('aria-labelledby')!)?.textContent)).toEqual(['Appearance', 'Keyboard', 'Display name', 'Password', 'Sign-in activity', 'Connections you answer for'])
  })

  it('offers Theme and Palette as radio groups, the account choice checked, each option named by its name and described by its line', async () => {
    const host = await mount()
    expect(radio(host, 'theme', 'dark').checked).toBe(true)
    expect(radio(host, 'palette', 'slate').checked).toBe(true)
    const name = (i: HTMLInputElement) => host.ownerDocument.getElementById(i.getAttribute('aria-labelledby')!)?.textContent
    const line = (i: HTMLInputElement) => host.ownerDocument.getElementById(i.getAttribute('aria-describedby') ?? '')?.textContent
    expect(name(radio(host, 'theme', 'dark'))).toBe('Dark (default)')
    expect(name(radio(host, 'palette', 'graphite'))).toBe('Graphite')
    expect(line(radio(host, 'palette', 'slate'))).toBe('Cool blue-greys and a quiet indigo')
    expect(line(radio(host, 'palette', 'graphite'))).toBe('Neutral greys and teal')
  })

  it("previews each theme in the palette shown, and each palette in the theme shown, each in its own colours", async () => {
    const host = await mount()
    expect(previews(host, 'theme')).toEqual(['slate:dark', 'slate:light'])
    expect(previews(host, 'palette')).toEqual(['slate:dark', 'graphite:dark'])
    await act(async () => radio(host, 'palette', 'graphite').click())
    await settle()
    expect(previews(host, 'theme')).toEqual(['graphite:dark', 'graphite:light'])
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    expect(previews(host, 'palette')).toEqual(['slate:light', 'graphite:light'])
  })

  it('applies a choice at once, sends it alone, reads the session again and says so by its shown name', async () => {
    const host = await mount()
    holding = true
    await act(async () => radio(host, 'palette', 'graphite').click())
    expect(html().dataset.palette).toBe('graphite')
    expect(patches()).toEqual([{ expected_version: 7, palette: 'graphite' }])
    const sessionsBefore = server.seen.filter((r) => r.path === '/v1/auth/session').length
    await act(async () => held!())
    await settle()
    expect(server.seen.filter((r) => r.path === '/v1/auth/session').length).toBe(sessionsBefore + 1)
    expect(radio(host, 'palette', 'graphite').checked).toBe(true)
    expect(toasts(host)).toContain('Palette: Graphite. It follows you to every browser.')
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    expect(patches()[1]).toEqual({ expected_version: 8, theme: 'light' })
    expect(toasts(host)).toContain('Theme: Light. It follows you to every browser.')
  })

  it('takes one request at a time: while one sends, a change is ignored, said with aria-disabled, and focus stays where it was', async () => {
    const host = await mount()
    holding = true
    const graphite = radio(host, 'palette', 'graphite')
    graphite.focus()
    await act(async () => graphite.click())
    expect(host.querySelector('[data-testid="choose-palette"] [role="status"]')?.textContent).toBe('Saving…')
    for (const i of host.querySelectorAll<HTMLInputElement>('input[type="radio"]')) {
      expect(i.disabled).toBe(false)
      expect(i.getAttribute('aria-disabled')).toBe('true')
    }
    expect(host.querySelector('[data-testid="shortcuts-switch"]')!.getAttribute('aria-disabled')).toBe('true')
    await act(async () => radio(host, 'theme', 'light').click())
    await act(async () => host.querySelector<HTMLInputElement>('[data-testid="shortcuts-switch"]')!.click())
    expect(patches()).toEqual([{ expected_version: 7, palette: 'graphite' }])
    expect(html().dataset.theme).not.toBe('light')
    expect(document.activeElement).toBe(graphite)
    await act(async () => held!())
    await settle()
    expect(host.querySelector('[data-testid="choose-palette"] [role="status"]')).toBeNull()
    expect(radio(host, 'theme', 'light').getAttribute('aria-disabled')).toBeNull()
  })

  it('undoes a refused choice: the account look comes back, and the refusal is said at the top of Appearance in the person\'s words', async () => {
    const host = await mount()
    changeElsewhere({ display_name: 'Lead, elsewhere' })
    await act(async () => radio(host, 'palette', 'graphite').click())
    await settle()
    expect(html().dataset.palette).toBe('slate')
    expect(radio(host, 'palette', 'slate').checked).toBe(true)
    const alert = host.querySelector('[data-testid="setting-appearance"] [role="alert"]')?.textContent ?? ''
    expect(alert).toContain('You changed your account in another browser or session since this page read it.')
    expect(alert).toContain('This page now shows what is stored. Choose again.')
    // The server's words for an API client stay out; its code stays under Details.
    expect(alert).not.toContain('expected_version')
    expect(alert).not.toContain('version 8')
    expect(alert).toContain('409 version_conflict')
    expect(host.querySelector('[data-testid="setting-keyboard"] [role="alert"]')).toBeNull()
  })

  it('reads the account again after a refusal (ui_settings_reread): the page shows, applies and remembers what is stored, and the next choice is sent against it', async () => {
    const host = await mount()
    // Another browser chose Graphite: this page read Slate, at version 7.
    changeElsewhere({ palette: 'graphite' })
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    expect(patches()).toEqual([{ expected_version: 7, theme: 'light' }])
    // What the account stores now: Graphite, dark.
    expect(radio(host, 'palette', 'graphite').checked).toBe(true)
    expect(radio(host, 'theme', 'dark').checked).toBe(true)
    expect(html().dataset.palette).toBe('graphite')
    expect(html().dataset.theme).toBe('dark')
    expect(localStorage.getItem('baton.palette')).toBe('graphite')
    expect(localStorage.getItem('baton.theme')).toBe('dark')
    expect(previews(host, 'theme')).toEqual(['graphite:dark', 'graphite:light'])
    expect(host.querySelector('[data-testid="setting-appearance"] [role="alert"]')).not.toBeNull()
    // Choosing again is sent against the account's version now, and holds.
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    expect(patches()[1]).toEqual({ expected_version: 8, theme: 'light' })
    expect(person).toMatchObject({ theme: 'light', palette: 'graphite', version: 9 })
    expect(html().dataset.theme).toBe('light')
    expect(html().dataset.palette).toBe('graphite')
    expect(host.querySelector('[data-testid="setting-appearance"] [role="alert"]')).toBeNull()
    expect(toasts(host)).toContain('Theme: Light. It follows you to every browser.')
  })

  it('names who changed the account: another person, or this session in another tab', async () => {
    const host = await mount()
    changedBy = { actor: { kind: 'human', handle: 'ops', credential: 'web_session' } }
    changeElsewhere({ operator: false })
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    const alert = () => host.querySelector('[data-testid="setting-appearance"] [role="alert"]')?.textContent ?? ''
    expect(alert()).toContain('Your account was changed by ops since this page read it.')
    changedBy = { actor: { kind: 'human', handle: 'lead', credential: 'web_session' }, yours: true }
    changeElsewhere({ display_name: 'Lead, in another tab' })
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    expect(alert()).toContain('You changed your account in another tab or an earlier request since this page read it.')
  })

  it('puts back the account as the page last read it when the account cannot be read again, and says to reload', async () => {
    const host = await mount()
    changeElsewhere({ palette: 'graphite' })
    sessionDown = true
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    expect(html().dataset.theme).toBe('dark')
    expect(html().dataset.palette).toBe('slate')
    expect(radio(host, 'theme', 'dark').checked).toBe(true)
    expect(host.querySelector('[data-testid="setting-appearance"] [role="alert"]')?.textContent).toContain('Reload the page to see what is stored, then choose again.')
  })
})

describe('the account page: Keyboard', () => {
  it('turns single-key shortcuts off and on, applied at once and sent alone, with its toasts', async () => {
    const host = await mount()
    const sw = host.querySelector<HTMLInputElement>('[data-testid="shortcuts-switch"]')!
    expect(sw.getAttribute('role')).toBe('switch')
    expect(sw.checked).toBe(true)
    expect(host.ownerDocument.getElementById(sw.getAttribute('aria-labelledby')!)?.textContent).toBe('Single-key shortcuts')
    await act(async () => sw.click())
    await settle()
    expect(patches()).toEqual([{ expected_version: 7, shortcuts: false }])
    expect(html().dataset.shortcuts).toBe('off')
    expect(sw.checked).toBe(false)
    expect(toasts(host)).toContain('Single-key shortcuts off. They stay off in every browser.')
    await act(async () => sw.click())
    await settle()
    expect(patches()[1]).toEqual({ expected_version: 8, shortcuts: true })
    expect(html().dataset.shortcuts).toBe('on')
    expect(toasts(host)).toContain('Single-key shortcuts on. They stay on in every browser.')
  })

  it('undoes a refused switch, said at the top of Keyboard, and follows the switch stored now', async () => {
    const host = await mount()
    changeElsewhere({ display_name: 'Lead, elsewhere' })
    const sw = () => host.querySelector<HTMLInputElement>('[data-testid="shortcuts-switch"]')!
    await act(async () => sw().click())
    await settle()
    expect(html().dataset.shortcuts).toBe('on')
    expect(host.querySelector('[data-testid="setting-keyboard"] [role="alert"]')).not.toBeNull()
    // Turned off in another browser: a refused change here shows it off.
    changeElsewhere({ shortcuts: false })
    await act(async () => radio(host, 'theme', 'light').click())
    await settle()
    expect(sw().checked).toBe(false)
    expect(html().dataset.shortcuts).toBe('off')
  })
})

describe('the account page: a section its address names', () => {
  // jsdom lays nothing out: which section is brought to the top, and when; 320-account-sections.spec.ts reads where it is.
  const shown: string[] = []
  beforeEach(() => {
    clearCache()
    shown.length = 0
    Element.prototype.scrollIntoView = function (this: Element) {
      shown.push(this.id)
    }
  })
  afterEach(() => {
    delete (Element.prototype as Partial<Element>).scrollIntoView
  })

  it('brings Keyboard to the top', async () => {
    await mount('/me#keyboard')
    expect(shown).toEqual(['keyboard'])
  })

  it('brings Connections there once the sign-ins above it are read as well, and once', async () => {
    let signins: (() => void) | undefined
    server.handler = (method, path, body) => (path === '/v1/me/signins' ? new Promise<Response>((r) => (signins = () => r(json({ signins: [] })))) : answer(method, path, body))
    const host = await mount('/me#connections')
    expect(host.querySelector('#connections')!.textContent).not.toContain('Loading')
    expect(shown).toEqual([])
    signins!()
    await settle()
    expect(shown).toEqual(['connections'])
    // Read again, as after Confirm, it stays where the person has it.
    act(() => invalidate(keys.myConnections))
    await settle()
    expect(shown).toEqual(['connections'])
  })

  it('brings Connections there also when the sign-ins could not be read', async () => {
    await mount('/me#connections')
    expect(shown).toEqual(['connections'])
  })

  it('leaves Connections where the person has it when sign-ins that could not be read are read again', async () => {
    await mount('/me#connections')
    act(() => invalidate('me.signins'))
    await settle()
    expect(shown).toEqual(['connections'])
  })

  it('stays at the top when the address names none', async () => {
    await mount('/me')
    expect(shown).toEqual([])
  })
})
