// @vitest-environment jsdom
// @ in a ticket's summary (BAT-157): typing "@" in Edit summary's fields and
// in New ticket's offers the workspace's members, people and agents, the
// writer left out, as the composer does; the summary shows a mention of a
// member as the member's name, linking to them on Team.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ToastProvider } from '../../ui/Toast'
import { NewTicketPage } from '../NewTicket'
import { SummaryEditor } from './SummaryEditor'
import { SummaryPanel } from './SummaryPanel'

const members = [
  { handle: 'lead', display_name: 'Robin Park', kind: 'human', access: 'admin', roles: [] },
  { handle: 'pat', display_name: 'Pat Lee', kind: 'human', access: 'member', roles: [] },
  { handle: 'build-agent', display_name: 'build-agent', kind: 'agent', access: 'agent', roles: ['implementer'] },
]
const summary = { version: 3, goal: 'Rows for @pat', status: '', next_step: '', notes: 'See @pat and @build-agent about the rows.', status_evidence: [], edited: { by: 'lead', at: 0 } }
const config = { workflow: { initial: 'triage', states: [{ name: 'triage' }], transitions: [] }, types: ['task'], priorities: ['normal'], fields: {} }
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  // One read, the same between renders, as useApi's cache keeps it.
  let read: unknown
  const none = { data: undefined, loading: false }
  return {
    ...real,
    getSummary: async () => summary,
    useMembers: (ws?: string) => (ws === 'PA' ? (read ??= { data: { members }, loading: false }) : none),
    useConfig: () => ({ data: { config }, loading: false }),
  }
})
vi.mock('../Templates', () => ({ useTemplates: () => ({ data: { templates: [] } }), templateName: (k: string) => k }))
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => session.me }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
// jsdom draws no layout: the panel's overflow check observes nothing.
globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
} as unknown as typeof ResizeObserver

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

async function mount(ui: React.ReactNode, at = '/t/PA-7') {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter initialEntries={[at]}>
        <ToastProvider>
          <Routes>
            <Route path="/w/:ws/new" element={ui} />
            <Route path="/t/:key" element={ui} />
          </Routes>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

/** Types text as the browser does: the value, the caret at its end, then input. */
function type(el: HTMLTextAreaElement, text: string) {
  act(() => {
    el.focus()
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(el, text)
    el.setSelectionRange(text.length, text.length)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const options = (host: HTMLElement) => [...host.querySelectorAll('[role="listbox"] [role="option"]')].map((o) => o.textContent)
const field = (host: HTMLElement, id: string) => host.querySelector<HTMLTextAreaElement>(`textarea[data-testid="${id}"]`)!

describe('@ in the summary', () => {
  it('Edit summary’s description and goal offer the members, people and agents, the writer left out', async () => {
    const host = await mount(<SummaryEditor ticket="PA-7" latest={summary as never} onSaved={() => {}} onCancel={() => {}} />)
    type(field(host, 'edit-notes'), 'Ask @')
    expect(options(host)).toEqual(['Pat Lee@pat', 'build-agent@build-agent'])
    type(field(host, 'edit-goal'), 'Rows for @bu')
    expect(options(host)).toEqual(['build-agent@build-agent'])
  })

  it('New ticket’s description and goal offer the members', async () => {
    const host = await mount(<NewTicketPage />, '/w/PA/new')
    type(field(host, 'new-notes'), 'Over to @')
    expect(options(host)).toEqual(['Pat Lee@pat', 'build-agent@build-agent'])
    type(field(host, 'new-goal'), 'For @pa')
    expect(options(host)).toEqual(['Pat Lee@pat'])
  })

  it('the summary shows a mention of a member as the member’s name, linking to them on Team', async () => {
    const cur = { summary, summary_signal: undefined } as never
    const host = await mount(<SummaryPanel ticket="PA-7" cur={cur} now={0} canWrite onEdit={() => {}} />)
    const notes = host.querySelector('[data-testid="summary-notes"]')!
    expect([...notes.querySelectorAll('[data-testid="mention"]')].map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['@Pat Lee', '/team?ws=PA&open=pat'],
      ['@build-agent', '/team?ws=PA&open=build-agent'],
    ])
    expect([...host.querySelectorAll('[data-testid="summary-goal"] [data-testid="mention"]')].map((a) => a.textContent)).toEqual(['@Pat Lee'])
  })
})
