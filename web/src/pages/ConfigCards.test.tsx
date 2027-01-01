// @vitest-environment jsdom
// The Config page's cards (R391): a card's Save sends the config as read
// with only its own keys changed, so a key no card shows is kept; a
// problem the server names lands on its row and one in another key is
// passed above the cards; a conflict reads the config again and says so.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import type { Config, Violation, WorkspaceSummary } from '../api/types'
import { ArchivedContext } from '../components/Archived'
import { CARDS, type CardId } from '../lib/configCards'
import { hasDraft } from '../lib/drafts'
import { ToastProvider } from '../ui/Toast'
import { ConfigCards, FloorLine, changeCount } from './ConfigCards'

const put = vi.fn(async (..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { config_version: 8 } }))
// config.validate: no warning unless a test says so.
const post = vi.fn(async (..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { warnings: [] } }))
// The workspace's members, for Goes to and Weighs in (BAT-226): People and the roles a writer holds.
const people = [
  { handle: 'impl-1', kind: 'agent', display_name: 'impl-1', roles: ['implementer'], access: 'agent', version: 1 },
  { handle: 'lead', kind: 'human', display_name: 'Lead', roles: ['owner'], access: 'admin', version: 1 },
  { handle: 'pat', kind: 'human', display_name: 'Pat', roles: [], access: 'member', version: 1 },
  { handle: 'sam', kind: 'human', display_name: 'Sam Rivera', roles: ['designer'], access: 'member', version: 1 },
]
vi.mock('../api/queries', async (orig) => ({ ...((await orig()) as Record<string, unknown>), useMembers: () => ({ data: { members: people } }) }))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { PUT: (...a: unknown[]) => put(...a), POST: (...a: unknown[]) => post(...a) } }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
// jsdom has no modal dialog: the floor's confirm opens as an open dialog.
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  put.mockReset()
  put.mockImplementation(async () => ({ data: { config_version: 8 } }))
  post.mockReset()
  post.mockImplementation(async () => ({ data: { warnings: [] } }))
  vi.useRealTimers()
})

const cfg = {
  workflow: { initial: 'a', states: [{ name: 'a', category: 'backlog' }, { name: 'review', category: 'active', required_fields: ['risk'] }], transitions: [] },
  labels: ['bug', 'chore'],
  types: ['task'],
  priorities: ['high'],
  fields: { notes: { type: 'text', max: 200, later: 1 }, risk: { type: 'enum', values: ['low', 'high'] }, sign: { type: 'text', writable_by: 'human' } },
  human_only_fields: ['priority'],
  grants: { claim_takeover: ['coordinator'] },
  future_setting: { kept: true },
} as unknown as Config

/** The cards with the open card held in state, as the page holds it in its hash. */
function Live(p: Omit<Parameters<typeof ConfigCards>[0], 'open' | 'setOpen'> & { first?: CardId }) {
  const [open, setOpen] = useState<CardId | undefined>(p.first)
  return <ConfigCards {...p} open={open} setOpen={(o) => setOpen(o === 'json' ? undefined : o)} />
}

function mount(admin = true, open: CardId | undefined = 'labels', o: { config?: Config; live?: boolean; archived?: WorkspaceSummary; rulesDefault?: string } = {}) {
  const config = o.config ?? cfg
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  const saved = vi.fn()
  const setOpen = vi.fn()
  const setElsewhere = vi.fn((_v: Violation[]) => undefined)
  const reload = vi.fn(async () => config)
  const props = { ws: 'PA', config, version: 7, admin, reload, onSaved: saved, setElsewhere, nowMax: 3, rulesDefault: o.rulesDefault }
  act(() =>
    root.render(
      <MemoryRouter>
        <ArchivedContext.Provider value={o.archived}>
          <ToastProvider>{o.live ? <Live {...props} first={open} /> : <ConfigCards {...props} open={open} setOpen={setOpen} />}</ToastProvider>
        </ArchivedContext.Provider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  const tid = (id: string) => el.querySelector<HTMLElement>(`[data-testid="${id}"]`)
  const button = (name: string) => Array.from(el.querySelectorAll('button')).find((b) => b.getAttribute('aria-label') === name || b.textContent === name)!
  const add = (text: string) => {
    const input = tid('cfg-labels-new') as HTMLInputElement
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    act(() => button('Add label').click())
  }
  const type = (id: string, text: string) => {
    const input = tid(id) as HTMLInputElement
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, text)
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
  }
  const write = (id: string, text: string) => {
    const area = tid(id) as HTMLTextAreaElement
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(area, text)
      area.dispatchEvent(new Event('input', { bubbles: true }))
    })
  }
  const pick = (id: string, value: string) => {
    const select = tid(id) as HTMLSelectElement
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, 'value')!.set!.call(select, value)
      select.dispatchEvent(new Event('change', { bubbles: true }))
    })
  }
  return { el, tid, button, add, type, write, pick, saved, setOpen, setElsewhere, reload }
}

const flush = async () => {
  await act(async () => {
    for (let i = 0; i < 5; i++) await Promise.resolve()
  })
}

describe('the floor’s words (R459)', () => {
  it('says project where config.validate’s floor_lowered says arc', () => {
    const el = document.createElement('div')
    const root = createRoot(el)
    act(() => root.render(<FloorLine lines={['Agents may now move an arc from Idea to To shape.', 'Only people could before.']} />))
    expect(el.textContent).toBe('Agents may now move a project from Idea to To shape. Only people could before.')
    act(() => root.unmount())
  })
})

describe('a card’s save', () => {
  it('sends the whole config as read, labels changed, a key no card shows kept', async () => {
    const m = mount()
    m.add('security')
    act(() => m.button('Remove chore').click())
    expect(m.tid('cfg-changes')?.textContent).toBe('2 changes')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(put).toHaveBeenCalledTimes(1)
    const body = (put.mock.calls[0][1] as { body: { config: Record<string, unknown>; expected_version: number } }).body
    expect(body.expected_version).toBe(7)
    expect(body.config.labels).toEqual(['bug', 'security'])
    expect(body.config.future_setting).toEqual({ kept: true })
    expect(body.config.types).toEqual(['task'])
    expect(m.saved).toHaveBeenCalledWith(body.config, 8)
    expect(m.setOpen).toHaveBeenCalledWith(undefined)
  })

  it('Capacity: When an arc finishes reads free when absent; move up is one change, sent as arc_finished; back to free is none (R409)', async () => {
    const m = mount(true, 'capacity')
    const pickd = () => (m.tid('cfg-arc-finished') as HTMLSelectElement).value
    expect(pickd()).toBe('free')
    expect(m.tid('cfg-arc-finished-row')?.textContent).toContain('its place in Now stays free')
    m.pick('cfg-arc-finished', 'move_up')
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    expect(m.tid('cfg-arc-finished-row')?.textContent).toContain('was: leave its place free')
    expect(m.tid('cfg-arc-finished-row')?.textContent).toContain('the first project in Next moves up to the end of Now')
    m.pick('cfg-arc-finished', 'free')
    expect(m.tid('cfg-changes')?.textContent ?? '').not.toContain('change')
    m.pick('cfg-arc-finished', 'move_up')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const body = (put.mock.calls[0][1] as { body: { config: Record<string, unknown> } }).body
    expect(body.config.arc_finished).toBe('move_up')
    expect(body.config.future_setting).toEqual({ kept: true })
  })

  it('Capacity: Steps that fold reads finished when absent; all but active is one change, sent as fold_steps; back is none (BAT-D113)', async () => {
    const m = mount(true, 'capacity')
    const pickd = () => (m.tid('cfg-fold-steps') as HTMLSelectElement).value
    expect(pickd()).toBe('finished')
    expect(m.tid('cfg-fold-steps-row')?.textContent).toContain('nothing left to do')
    m.pick('cfg-fold-steps', 'all_but_active')
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    expect(m.tid('cfg-fold-steps-row')?.textContent).toContain('was: finished steps')
    m.pick('cfg-fold-steps', 'finished')
    expect(m.tid('cfg-changes')?.textContent ?? '').not.toContain('change')
    m.pick('cfg-fold-steps', 'all_but_active')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const body = (put.mock.calls[0][1] as { body: { config: Record<string, unknown> } }).body
    expect(body.config.fold_steps).toBe('all_but_active')
  })

  it('shows the server’s problem on the row it names and passes another key’s above the cards', async () => {
    put.mockImplementation(async () => {
      throw new ApiError({ type: 'urn:baton:problem:config_invalid', title: 'invalid', status: 422, code: 'config_invalid', detail: '', fix: '', retryable: false, violations: [
        { code: 'invalid', field: 'labels[2]', detail: 'the label "bad label" holds a space' },
        { code: 'invalid', field: 'workflow.initial', detail: 'no such state' },
      ] })
    })
    const m = mount()
    // A problem the list does not find itself: the row shows the server's words.
    m.add('bad label')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(m.tid('cfg-card-problems')?.textContent).toBe('2 problems; nothing was saved.')
    const rows = Array.from(m.el.querySelectorAll<HTMLElement>('[data-testid="cfg-labels-row"]'))
    expect(rows[2].dataset.bad).toBe('true')
    expect(rows[2].textContent).toContain('The label "bad label" holds a space.')
    expect(rows[0].dataset.bad).toBeUndefined()
    expect(m.setElsewhere).toHaveBeenLastCalledWith([{ code: 'invalid', field: 'workflow.initial', detail: 'no such state' }])
    expect(m.saved).not.toHaveBeenCalled()
  })

  it('reads the config again after a conflict and says so in the card', async () => {
    put.mockImplementation(async () => {
      throw new ApiError({ type: 'urn:baton:problem:version_conflict', title: 'conflict', status: 409, code: 'version_conflict', detail: '', fix: '', retryable: false })
    })
    const m = mount()
    m.add('x')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(m.reload).toHaveBeenCalledTimes(1)
    expect(m.tid('cfg-card-conflict')?.textContent).toContain('The card now shows it as saved; nothing was saved.')
    expect(m.saved).not.toHaveBeenCalled()
  })

  it('holds an open draft while the card has changes (R361), so leaving the page asks first', () => {
    const m = mount()
    expect(hasDraft()).toBe(false)
    m.add('security')
    expect(hasDraft()).toBe(true)
  })

  it('opens a card on its first field; Cancel, Save and Escape give the focus back to its Edit; Escape with changes asks first', async () => {
    const m = mount(true, 'labels', { live: true })
    const edit = () => m.tid('cfg-edit-labels')!
    const open = () => m.tid('cfg-card-labels')?.dataset.open
    const esc = () => act(() => void document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })))
    expect(document.activeElement).toBe(m.tid('cfg-labels-new'))
    act(() => m.button('Cancel').click())
    expect(document.activeElement).toBe(edit())
    // Escape is Cancel: at once with no changes.
    act(() => edit().click())
    esc()
    expect(open()).toBeUndefined()
    expect(document.activeElement).toBe(edit())
    // With changes it asks; Escape again keeps editing, the focus back where it was; Discard closes.
    act(() => edit().click())
    m.add('ops')
    esc()
    expect(m.tid('cfg-discard')?.textContent).toContain('Discard your changes?')
    expect(document.activeElement?.textContent).toBe('Keep editing')
    esc()
    expect(m.tid('cfg-discard')).toBeNull()
    expect(document.activeElement).toBe(m.tid('cfg-labels-new'))
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    esc()
    act(() => m.button('Discard').click())
    expect(open()).toBeUndefined()
    expect(document.activeElement).toBe(edit())
    // Save gives it back too.
    act(() => edit().click())
    m.add('ops')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(put).toHaveBeenCalledTimes(1)
    expect(open()).toBeUndefined()
    expect(document.activeElement).toBe(edit())
  })

  it('names each card, closed or open, by its heading (a region, as option B asks)', () => {
    const m = mount()
    const named = (id: string) => m.el.querySelector(`#${m.tid(`cfg-card-${id}`)!.getAttribute('aria-labelledby')}`)?.textContent
    expect(named('capacity')).toBe('Capacity')
    expect(named('labels')).toBe('Labels')
  })

  it('shows no Edit to a member who is not an admin, and no form', () => {
    const m = mount(false)
    expect(m.tid('cfg-edit-labels')).toBeNull()
    expect(m.tid('cfg-save')).toBeNull()
    expect(m.tid('cfg-sum-labels')?.textContent).toBe('bug, chore')
    expect(m.tid('cfg-open-editor')).not.toBeNull()
  })
})

describe('the Fields and Findings cards', () => {
  it('Fields: edits a limit and who writes, adds and removes a field, ticks an attribute; the save sends only those, a key the form does not show kept', async () => {
    const m = mount(true, 'fields')
    expect(m.el.querySelectorAll('[data-testid="cfg-fields-row"]')).toHaveLength(3)
    expect(m.tid('cfg-edit-fields')).toBeNull()
    m.type('cfg-field-max-notes', '500')
    m.pick('cfg-field-who-risk', 'people')
    m.type('cfg-fields-new', 'owner_ok')
    act(() => m.button('Add field').click())
    act(() => m.button('Remove sign').click())
    expect(m.el.querySelector('[data-testid="cfg-fields-row"][data-name="sign"]')?.textContent).toContain('removed when you save')
    act(() => (m.tid('cfg-attr-title') as HTMLInputElement).click())
    expect(m.tid('cfg-changes')?.textContent).toBe('5 changes')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const body = (put.mock.calls[0][1] as { body: { config: Record<string, unknown> } }).body
    expect(body.config.fields).toEqual({ notes: { type: 'text', max: 500, later: 1 }, risk: { type: 'enum', values: ['low', 'high'], writable_by: 'human' }, owner_ok: { type: 'text' } })
    expect(body.config.human_only_fields).toEqual(['priority', 'title'])
    expect(body.config.future_setting).toEqual({ kept: true })
    expect(body.config.workflow).toEqual(cfg.workflow)
  })

  it('Fields: an attribute unticked and ticked again keeps its place, and is no change', async () => {
    const m = mount(true, 'fields', { config: { ...cfg, human_only_fields: ['priority', 'labels'] } as Config })
    act(() => (m.tid('cfg-attr-priority') as HTMLInputElement).click())
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    act(() => (m.tid('cfg-attr-title') as HTMLInputElement).click())
    act(() => (m.tid('cfg-attr-priority') as HTMLInputElement).click())
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect((put.mock.calls[0][1] as { body: { config: Config } }).body.config.human_only_fields).toEqual(['priority', 'labels', 'title'])
  })

  it('Fields: a removal the server refuses lands on the removed field’s row, naming the state that requires it', async () => {
    put.mockImplementation(async () => {
      throw new ApiError({ type: 'urn:baton:problem:config_invalid', title: 'invalid', status: 422, code: 'config_invalid', detail: '', fix: '', retryable: false, violations: [
        { code: 'invalid', field: 'workflow.states[1].required_fields[0]', detail: 'the required field "risk" is not defined in fields' },
      ] })
    })
    const m = mount(true, 'fields')
    act(() => m.button('Remove risk').click())
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const row = m.el.querySelector<HTMLElement>('[data-testid="cfg-fields-row"][data-name="risk"]')!
    expect(row.dataset.bad).toBe('true')
    expect(row.textContent).toContain('Required in the state “review”. Take it out of its required fields in the workflow editor first.')
    expect(m.setElsewhere).toHaveBeenLastCalledWith([])
    expect(m.saved).not.toHaveBeenCalled()
  })

  it('Findings: reorders the default severities and adds a role that may decline; claim_takeover is kept', async () => {
    const m = mount(true, 'findings')
    const names = () => Array.from(m.el.querySelectorAll<HTMLElement>('[data-testid="cfg-severities-row"]')).map((r) => r.dataset.name)
    expect(names()).toEqual(['blocker', 'major', 'minor', 'nit'])
    act(() => m.button('Move nit up').click())
    const decline = m.tid('cfg-decline')!
    act(() => decline.querySelector<HTMLElement>('[data-testid="picker-open"]')!.click())
    // Roles only: those in use, A to Z, each with what it does and who holds it.
    expect([...decline.querySelectorAll('[role="option"]')].map((o) => o.getAttribute('data-value'))).toEqual(['role:coordinator', 'role:designer', 'role:implementer', 'role:owner'])
    expect(decline.querySelector('[role="option"][data-value="role:coordinator"]')!.textContent).toContain('may take over a stalled claim · no member holds it yet')
    // A role no one holds yet is offered as typed.
    m.type('picker-search', 'lead')
    const use = decline.querySelector<HTMLElement>('[role="option"][data-value="role:lead"]')!
    expect(use.textContent).toContain('Use “lead”')
    act(() => use.click())
    expect([...decline.querySelectorAll('[data-testid="picker-chip"]')].map((c) => c.getAttribute('data-value'))).toEqual(['role:lead'])
    expect(decline.querySelector('[data-testid="picker-chip"]')!.textContent).not.toContain('not a member')
    expect(decline.querySelector('button[aria-label^="Move"]')).toBeNull()
    expect(m.tid('cfg-changes')?.textContent).toBe('2 changes')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const body = (put.mock.calls[0][1] as { body: { config: Record<string, unknown> } }).body
    expect(body.config.severities).toEqual(['blocker', 'major', 'nit', 'minor'])
    expect(body.config.grants).toEqual({ claim_takeover: ['coordinator'], finding_decline: ['lead'] })
  })

  it('Findings: a role no one holds stays a plain chip; removed, it is still listed to tick again; a refused role is the picker’s error, tied to its button', async () => {
    put.mockImplementation(async () => {
      throw new ApiError({ type: 'urn:baton:problem:config_invalid', title: 'invalid', status: 422, code: 'config_invalid', detail: '', fix: '', retryable: false, violations: [
        { code: 'invalid', field: 'grants.finding_decline[1]', detail: 'the role "big boss" holds a space' },
      ] })
    })
    const m = mount(true, 'findings', { config: { ...cfg, grants: { claim_takeover: ['coordinator'], finding_decline: ['auditor'] } } as Config })
    const decline = m.tid('cfg-decline')!
    const chip = decline.querySelector('[data-testid="picker-chip"][data-value="role:auditor"]')!
    expect(chip.textContent).toContain('role auditor')
    expect(chip.textContent).not.toContain('not a member')
    act(() => decline.querySelector<HTMLElement>('button[aria-label="Remove role auditor"]')!.click())
    act(() => decline.querySelector<HTMLElement>('[data-testid="picker-open"]')!.click())
    expect(decline.querySelector('[role="option"][data-value="role:auditor"]')!.textContent).toContain('may decline a finding · no member holds it yet')
    act(() => decline.querySelector<HTMLElement>('[role="option"][data-value="role:auditor"]')!.click())
    m.type('picker-search', 'big boss')
    act(() => decline.querySelector<HTMLElement>('[role="option"][data-value="role:big boss"]')!.click())
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect((put.mock.calls[0][1] as { body: { config: Config } }).body.config.grants?.finding_decline).toEqual(['auditor', 'big boss'])
    const button = decline.querySelector('[data-testid="picker-open"]')!
    expect(button.getAttribute('aria-invalid')).toBe('true')
    const said = (button.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent ?? '')
    expect(said.join(' ')).toContain('“big boss”: The role "big boss" holds a space.')
    expect(m.saved).not.toHaveBeenCalled()
  })
})

describe('the Decisions and Agents and claims cards', () => {
  const sent = () => (put.mock.calls[0][1] as { body: { config: Record<string, unknown> } }).body.config

  it('Decisions: edits a kind’s roles, delegable and deadline, adds a kind, turns others_may_answer off; the seed is written out with only those changed', async () => {
    const m = mount(true, 'decisions')
    const rows = () => Array.from(m.el.querySelectorAll<HTMLElement>('[data-testid="cfg-kinds-row"]')).map((r) => r.dataset.name)
    expect(rows()).toEqual(['reversal', 'product-direction', 'merge', 'scope', 'process', 'technical'])
    m.type('cfg-kind-roles-merge', 'release, lead')
    act(() => (m.tid('cfg-kind-delegable-merge') as HTMLInputElement).click())
    m.type('cfg-kind-deadline-process', '48')
    m.pick('cfg-kind-who-scope', 'agents')
    m.type('cfg-kind-agents-scope', 'coordinator')
    m.type('cfg-kinds-new', 'hotfix')
    act(() => m.button('Add kind').click())
    act(() => (m.tid('others-may-answer-switch') as HTMLInputElement).click())
    expect(m.tid('cfg-changes')?.textContent).toBe('5 changes')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const kinds = sent().decision_kinds as { name: string }[]
    expect(kinds.map((k) => k.name)).toEqual(['reversal', 'product-direction', 'merge', 'scope', 'process', 'technical', 'hotfix'])
    expect(kinds[2]).toMatchObject({ name: 'merge', answerable_by: ['human'], roles: ['release', 'lead'], delegable: true })
    expect(kinds[3]).toMatchObject({ name: 'scope', answerable_by: ['human', 'role:coordinator'] })
    expect(kinds[4]).toMatchObject({ name: 'process', answerable_by: ['human', 'role:coordinator'], ratification: 'required', auto_default: true, min_deadline: 172_800 })
    expect(kinds[6]).toEqual({ name: 'hotfix', answerable_by: ['human'] })
    expect(sent().others_may_answer).toBe(false)
    expect('raise_rules' in sent()).toBe(false)
    expect('answers_need_web' in sent()).toBe(false)
    expect(sent().future_setting).toEqual({ kept: true })
  })

  /** A kind's Goes to or Weighs in picker: what it lists, and a pick from it. */
  const picker = (m: ReturnType<typeof mount>, id: string) => {
    const root = m.tid(id)!
    const open = () => act(() => root.querySelector<HTMLElement>('[data-testid="picker-open"]')!.click())
    const close = () => act(() => root.querySelector<HTMLElement>('[data-testid="picker-open"]')!.click())
    const choose = (...vs: string[]) => {
      open()
      for (const v of vs) act(() => root.querySelector<HTMLElement>(`[role="option"][data-value="${v}"]`)!.click())
      close()
    }
    const listed = () => {
      open()
      const out = [...root.querySelectorAll('[role="option"]')].map((o) => o.getAttribute('data-value'))
      close()
      return out
    }
    const chips = () => [...root.querySelectorAll('[data-testid="picker-chip"]')].map((c) => c.textContent)
    const drop = (v: string) => act(() => root.querySelector<HTMLElement>(`[data-testid="picker-chip"][data-value="${v}"] button`)!.click())
    return { root, choose, listed, chips, drop }
  }

  it('Decisions: Goes to is a picker of People and the roles a writer holds; it sends each pick once, as a handle or role:<label>; emptied, it goes; a refused entry shows on the row (R407, BAT-226)', async () => {
    put.mockImplementationOnce(async () => {
      throw new ApiError({ type: 'urn:baton:problem:config_invalid', title: 'invalid', status: 422, code: 'config_invalid', detail: '', fix: '', retryable: false, violations: [
        { code: 'config_invalid', field: 'decision_kinds[1].goes_to[0]', detail: "goes_to of 'product-direction' names pat: pat may not answer a 'product-direction' decision: in PA only humans with role owner may answer it" },
      ] })
    })
    const m = mount(true, 'decisions')
    const scope = picker(m, 'cfg-kind-goes-scope')
    expect(scope.root.querySelector('[data-testid="picker-open"]')!.textContent).toContain('Only whom it asks')
    expect(scope.root.querySelector('[data-testid="picker-open"]')!.getAttribute('aria-labelledby')!.split(' ').map((id) => document.getElementById(id)?.textContent)[0]).toBe('Goes to, for scope')
    // No agent: Goes to names people and roles; a role only an agent holds is a role.
    expect(scope.listed()).toEqual(['lead', 'pat', 'sam', 'role:designer', 'role:implementer', 'role:owner'])
    scope.choose('lead', 'role:designer')
    picker(m, 'cfg-kind-goes-product-direction').choose('pat')
    expect(scope.chips()).toEqual(['lead×', 'role designer×'])
    expect(m.tid('cfg-changes')?.textContent).toBe('2 changes')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const row = m.el.querySelector<HTMLElement>('[data-testid="cfg-kinds-row"][data-name="product-direction"]')!
    expect(row.dataset.bad).toBe('true')
    expect(row.textContent).toContain('pat may not answer a \'product-direction\' decision: in PA only humans with role owner may answer it.')
    // Both pickers' buttons are tied to the row's error.
    for (const id of ['cfg-kind-goes-product-direction', 'cfg-kind-weighs-product-direction']) {
      const ids = m.tid(id)!.querySelector('[data-testid="picker-open"]')!.getAttribute('aria-describedby')?.split(' ') ?? []
      expect(ids.map((x) => document.getElementById(x)?.textContent).join(' ')).toContain('pat may not answer')
    }
    const kinds = sent().decision_kinds as { name: string; goes_to?: string[] }[]
    expect(kinds[3]).toMatchObject({ name: 'scope', goes_to: ['lead', 'role:designer'] })
    expect(kinds[1]).toMatchObject({ name: 'product-direction', goes_to: ['pat'] })
    picker(m, 'cfg-kind-goes-product-direction').drop('pat')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const again = (put.mock.calls[1][1] as { body: { config: { decision_kinds: { name: string; goes_to?: string[] }[] } } }).body.config.decision_kinds
    expect('goes_to' in again[1]).toBe(false)
    expect(again[3].goes_to).toEqual(['lead', 'role:designer'])
  })

  it('Decisions: Weighs in, after Goes to, is a picker of People and roles; it sends each pick once; emptied, it goes (R407, BAT-226)', async () => {
    const m = mount(true, 'decisions')
    const row = m.el.querySelector<HTMLElement>('[data-testid="cfg-kinds-row"][data-name="scope"]')!
    const fields = [...row.querySelectorAll('[data-testid^="cfg-kind-"]')].map((i) => i.getAttribute('data-testid'))
    expect(fields.indexOf('cfg-kind-weighs-scope')).toBe(fields.indexOf('cfg-kind-goes-scope') + 1)
    const scope = picker(m, 'cfg-kind-weighs-scope')
    expect(scope.root.querySelector('[data-testid="picker-open"]')!.textContent).toContain('No one')
    scope.choose('sam', 'role:designer')
    picker(m, 'cfg-kind-weighs-product-direction').choose('pat')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const kinds = sent().decision_kinds as { name: string; weighs_in?: string[] }[]
    expect(kinds[3]).toMatchObject({ name: 'scope', weighs_in: ['sam', 'role:designer'] })
    expect(kinds[1]).toMatchObject({ name: 'product-direction', weighs_in: ['pat'] })
    scope.drop('sam')
    scope.drop('role:designer')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const again = (put.mock.calls[1][1] as { body: { config: { decision_kinds: { name: string; weighs_in?: string[] }[] } } }).body.config.decision_kinds
    expect('weighs_in' in again[3]).toBe(false)
    expect(again[1].weighs_in).toEqual(['pat'])
  })

  it('Decisions: a Goes to name that no longer names a member shows as a red chip, "not a member", and is kept until taken off (BAT-226)', () => {
    const kinds = [{ name: 'reversal', answerable_by: ['human'] }, { name: 'scope', answerable_by: ['human'], goes_to: ['gone-1', 'lead'] }]
    const m = mount(true, 'decisions', { config: { ...cfg, decision_kinds: kinds } as unknown as Config })
    const scope = picker(m, 'cfg-kind-goes-scope')
    expect(scope.chips()).toEqual(['gone-1not a member×', 'lead×'])
    expect(m.tid('cfg-changes')?.textContent ?? '').not.toMatch(/change/)
  })

  // Each step draws every kind again, so these name one: nothing here waits, and under load a long row of steps alone took the 5 s.
  const oneKind = { ...cfg, decision_kinds: [{ name: 'process', answerable_by: ['human', 'role:coordinator'], ratification: 'required', auto_default: true }] } as Config

  it('Decisions: People only takes the agents’ roles off a kind', async () => {
    const m = mount(true, 'decisions', { config: oneKind })
    m.type('cfg-kind-agents-process', 'coordinator, lead')
    m.pick('cfg-kind-who-process', 'people')
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect((sent().decision_kinds as unknown[])[0]).toMatchObject({ name: 'process', answerable_by: ['human'], ratification: 'required', auto_default: true })
  })

  it('Decisions: from People only back to agents, a kind has the roles as read, not as typed before', () => {
    const m = mount(true, 'decisions', { config: oneKind })
    m.type('cfg-kind-agents-process', 'coordinator, lead')
    m.pick('cfg-kind-who-process', 'people')
    m.pick('cfg-kind-who-process', 'agents')
    expect((m.tid('cfg-kind-agents-process') as HTMLInputElement).value).toBe('coordinator')
    expect(m.tid('cfg-changes')?.textContent).toBe('')
  })

  it('Decisions: reversal, required whenever kinds are named, has no Remove; a list emptied stays marked removed and says the default kinds apply', async () => {
    expect(mount(true, 'decisions').el.querySelector('[aria-label="Remove reversal"]')).toBeNull()
    const old = { ...cfg, decision_kinds: [{ name: 'merge', answerable_by: ['human'] }] } as Config
    const m = mount(true, 'decisions', { config: old })
    act(() => m.button('Remove merge').click())
    const row = m.el.querySelector<HTMLElement>('[data-testid="cfg-kinds-row"][data-name="merge"]')!
    expect(row.textContent).toContain('removed when you save')
    expect(m.tid('cfg-kinds-none')?.textContent).toBe('No kinds named: the default kinds apply.')
  })

  it('Decisions: removing a kind agents may raise takes it out of the raise rules written out; Undo puts it back in its place', async () => {
    const written = { ...cfg, raise_rules: { agent_default_kind: 'scope', agent_kinds: ['technical', 'process'] } } as Config
    const m = mount(true, 'decisions', { config: written })
    act(() => m.button('Remove technical').click())
    expect(m.tid('cfg-raise-technical')).toBeNull()
    expect(m.tid('cfg-changes')?.textContent).toBe('2 changes')
    act(() => m.button('Undo removing technical').click())
    expect((m.tid('cfg-raise-technical') as HTMLInputElement).checked).toBe(true)
    expect(m.tid('cfg-changes')?.textContent).toBe('')
    act(() => m.button('Remove technical').click())
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(sent().raise_rules).toEqual({ agent_default_kind: 'scope', agent_kinds: ['process'] })
    expect((sent().decision_kinds as { name: string }[]).map((k) => k.name)).not.toContain('technical')
  })

  it('Decisions: with the seed raise rules, a box ticked after a removal writes them out without the kind removed', async () => {
    const m = mount(true, 'decisions')
    act(() => m.button('Remove technical').click())
    act(() => (m.tid('cfg-raise-process') as HTMLInputElement).click())
    act(() => m.button('Undo removing technical').click())
    expect((m.tid('cfg-raise-technical') as HTMLInputElement).checked).toBe(true)
    act(() => m.button('Remove technical').click())
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(sent().raise_rules).toEqual({ agent_default_kind: 'scope', agent_kinds: [] })
  })

  it('Decisions: a change the server refuses shows on the kind’s row; raise rules tick the agent kinds', async () => {
    put.mockImplementation(async () => {
      throw new ApiError({ type: 'urn:baton:problem:config_invalid', title: 'invalid', status: 422, code: 'config_invalid', detail: '', fix: '', retryable: false, violations: [
        { code: 'invalid', field: 'decision_kinds[0].roles', detail: 'no human member can answer the human-only kind "reversal": none holds nobody' },
      ] })
    })
    const m = mount(true, 'decisions')
    expect((m.tid('cfg-raise-technical') as HTMLInputElement).checked).toBe(true)
    expect(m.tid('cfg-raise-merge')).toBeNull()
    m.type('cfg-kind-roles-reversal', 'nobody')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const row = m.el.querySelector<HTMLElement>('[data-testid="cfg-kinds-row"][data-name="reversal"]')!
    expect(row.dataset.bad).toBe('true')
    expect(row.textContent).toContain('No human member can answer the human-only kind "reversal": none holds nobody.')
    expect(m.setElsewhere).toHaveBeenLastCalledWith([])
    expect(m.saved).not.toHaveBeenCalled()
  })

  it('Agents and claims: edits the rules and the checks and turns assign on claim off; over 2,000 characters Save waits', async () => {
    const m = mount(true, 'agents')
    m.write('agent-rules-text', 'x'.repeat(2001))
    expect(m.el.textContent).toContain('2,001 characters; at most 2,000.')
    expect((m.tid('cfg-save') as HTMLButtonElement).disabled).toBe(true)
    m.write('agent-rules-text', '- Ask the owner.')
    m.pick('agent-checks', 'refuse')
    expect(m.el.textContent).toContain('a project step whose Done when names a pull request, and a step or ticket that names an issue in another tracker are refused with the same fix')
    act(() => (m.tid('assign-on-claim-switch') as HTMLInputElement).click())
    expect(m.tid('assign-on-claim')?.dataset.on).toBe('false')
    expect(m.tid('cfg-changes')?.textContent).toBe('3 changes')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(sent()).toMatchObject({ agent_rules: '- Ask the owner.', agent_checks: 'refuse', assign_on_claim: false })
    expect(sent().labels).toEqual(cfg.labels)
  })

  it('Agents and claims: Use the default agent rules fills the rules in, to edit before saving; a member has no such button', async () => {
    const seed = '- The rules new workspaces start with.'
    const m = mount(true, 'agents', { rulesDefault: seed })
    expect(m.tid('agent-rules-default')?.nextElementSibling?.textContent).toBe('Fills in the rules new workspaces start with; you can edit them before you save.')
    act(() => m.tid('agent-rules-default')!.click())
    expect((m.tid('agent-rules-text') as HTMLTextAreaElement).value).toBe(seed)
    expect(put).not.toHaveBeenCalled()
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    m.write('agent-rules-text', `${seed}\n- And ours.`)
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(sent()).toMatchObject({ agent_rules: `${seed}\n- And ours.` })
    expect(mount(false, 'agents', { rulesDefault: seed }).tid('agent-rules-default')).toBeNull()
  })

  it('Agents and claims: an admin sets how agents move tickets, and Save writes exactly those keys', async () => {
    const m = mount(true, 'agents')
    expect(m.tid('claim-moves')?.dataset.on).toBe('false')
    expect(m.tid('release-moves-back')?.dataset.on).toBe('false')
    m.pick('flow-checks', 'off')
    expect(m.el.textContent).toContain('Agents get neither warning')
    act(() => (m.tid('claim-moves-switch') as HTMLInputElement).click())
    act(() => (m.tid('release-moves-back-switch') as HTMLInputElement).click())
    m.type('cfg-check-after-not-moved', '48')
    m.type('cfg-check-after-said-done', '2')
    m.type('cfg-done-words', 'released, in production')
    // Each done word added is a change, as each label is.
    expect(m.tid('cfg-changes')?.textContent).toBe('7 changes')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const out = sent()
    expect(out).toMatchObject({ flow_checks: 'off', claim_moves: true, release_moves_back: true, behind_check_after_h: { not_moved: 48, said_done: 2 }, done_words: ['released', 'in production'] })
    expect(Object.keys(out).filter((k) => !(k in cfg)).sort()).toEqual(['behind_check_after_h', 'claim_moves', 'done_words', 'flow_checks', 'release_moves_back'])
  })

  it('Agents and claims: hours outside 1 to 720 hold Save; emptied, Not moved reads 24 and said done reads Off, so 4 there is a change', () => {
    const m = mount(true, 'agents')
    m.type('cfg-check-after-said-done', '0')
    expect(m.el.textContent).toContain('A whole number of hours, from 1 to 720.')
    expect((m.tid('cfg-save') as HTMLButtonElement).disabled).toBe(true)
    m.type('cfg-check-after-said-done', '')
    expect((m.tid('cfg-check-after-said-done') as HTMLInputElement).placeholder).toBe('Off')
    expect((m.tid('cfg-check-after-not-moved') as HTMLInputElement).placeholder).toBe('24')
    expect(m.tid('cfg-changes')?.textContent ?? '').not.toContain('change')
    m.type('cfg-check-after-said-done', '4')
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    expect(m.el.textContent).toContain('was: off')
  })

  // BAT-D121: how long a quiet ticket waits before it goes back to Ready.
  it('Agents and claims: a quiet ticket waits 4 hours unless an admin says otherwise; 0 is saved as 0, 168 is the most, and 4 typed is no change', async () => {
    const m = mount(true, 'agents')
    const box = m.tid('cfg-quiet-hours') as HTMLInputElement
    expect([box.value, box.placeholder]).toEqual(['', '4'])
    for (const t of ['169', '1.5', '-1', 'two']) {
      m.type('cfg-quiet-hours', t)
      expect(m.tid('cfg-quiet-row')?.textContent).toContain('A whole number of hours, from 0 to 168.')
      expect((m.tid('cfg-save') as HTMLButtonElement).disabled).toBe(true)
    }
    m.type('cfg-quiet-hours', '4')
    expect(m.tid('cfg-changes')?.textContent ?? '').not.toContain('change')
    m.type('cfg-quiet-hours', '168')
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    m.type('cfg-quiet-hours', '0')
    expect(m.tid('cfg-quiet-row')?.textContent).toContain('was: 4')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    const out = sent()
    expect(out.timings).toEqual({ ...cfg.timings, quiet_hours: 0 })
    expect(Object.keys(out).filter((k) => !(k in cfg))).toEqual(cfg.timings ? [] : ['timings'])
  })

  it('Agents and claims: where the workflow has no way back to Ready, the row says that a quiet ticket stays, who is asked, and links to the moves (ui_no_way_back)', () => {
    const states = [{ name: 'ready', label: 'Ready', category: 'ready' }, { name: 'in-progress', label: 'In progress', category: 'active' }]
    const of = (transitions: unknown[], admin = true) => mount(admin, 'agents', { config: { ...cfg, workflow: { initial: 'ready', states, transitions } } as unknown as Config })
    expect(of([{ from: ['in-progress'], to: 'ready' }]).tid('cfg-quiet-stays')).toBeNull()
    const m = of([{ from: ['in-progress'], to: 'ready', guards: { requires_reason: true } }])
    expect(m.tid('cfg-quiet-stays')?.textContent).toBe(
      'The workflow has no move from In progress to Ready that an agent may make by itself, with no reason to give. A quiet ticket that cannot go back stays there, and when its hours end the person who answers for its agent is asked to look at it. Add the move',
    )
    expect(m.tid('cfg-quiet-moves')?.getAttribute('href')).toBe('/w/PA/admin/workflow?tab=moves')
    expect(of([{ from: ['in-progress'], to: 'ready', guards: { allowed_roles: ['qa'] } }]).tid('cfg-quiet-stays')?.textContent).toMatch(/^From In progress, only an agent in the role qa may move a ticket to Ready by itself\. A quiet ticket/)
    const ro = of([], false)
    expect([ro.tid('cfg-quiet-moves')?.textContent, (ro.tid('cfg-quiet-hours') as HTMLInputElement).readOnly]).toEqual(['See the workflow’s moves', true])
  })

  it('Agents and claims: a member reads how agents move tickets, with nothing to change', () => {
    const a = mount(false, 'agents')
    expect(a.tid('claim-moves')?.textContent).toContain('Claim moves: off')
    expect(a.tid('release-moves-back')?.textContent).toContain('Release moves back: off')
    expect(a.tid('claim-moves-switch')).toBeNull()
    expect((a.tid('flow-checks') as HTMLSelectElement).disabled).toBe(true)
    expect((a.tid('cfg-check-after-said-done') as HTMLInputElement).readOnly).toBe(true)
    expect((a.tid('cfg-done-words') as HTMLInputElement).readOnly).toBe(true)
    expect(a.el.textContent).toContain('with Baton’s own: installed, merged, fixed in, shipped, deployed.')
  })

  it('a member opens Decisions and Agents and claims with Show and reads them, with nothing to change', () => {
    const closed = mount(false)
    expect(closed.tid('cfg-show-decisions')).not.toBeNull()
    expect(closed.tid('cfg-show-agents')).not.toBeNull()
    expect(closed.tid('cfg-show-labels')).toBeNull()
    const m = mount(false, 'decisions')
    expect(m.tid('cfg-save')).toBeNull()
    expect(m.tid('cfg-kinds-new')).toBeNull()
    expect((m.tid('cfg-kind-roles-reversal') as HTMLInputElement).disabled).toBe(true)
    expect(m.tid('others-may-answer')?.textContent).toContain('Others may answer: on')
    expect(m.tid('others-may-answer-switch')).toBeNull()
    expect(m.el.textContent).toContain('Only an admin of PA may change them.')
    const a = mount(false, 'agents')
    expect((a.tid('agent-rules-text') as HTMLTextAreaElement).readOnly).toBe(true)
    expect((a.tid('agent-checks') as HTMLSelectElement).disabled).toBe(true)
    expect(a.tid('assign-on-claim')?.textContent).toContain('Assign on claim: on')
  })

  it('in an archived workspace, say it is archived, as its banner does, not that only an admin may change them (R397)', () => {
    const archived = { key: 'PA', name: 'Project A', open_tickets: 0, archived_at: new Date(new Date().getFullYear(), 10, 11, 12).getTime() }
    const words = 'PA is archived: read-only since 11 Nov.'
    const m = mount(false, 'decisions', { archived })
    expect(m.el.textContent).toContain(words)
    expect(m.tid('others-may-answer')?.textContent).toContain(words)
    const a = mount(false, 'agents', { archived })
    expect(a.tid('assign-on-claim')?.textContent).toContain(words)
    for (const el of [m.el, a.el]) expect(el.textContent).not.toContain('Only an admin')
  })
})

describe('the floor (R398)', () => {
  const merge = 'Agents with the role coordinator may now answer merge decisions. Only people could before.'
  const sign = 'Agents may now write sign. Only people could before.'
  const warn = (field: string, detail: string) => post.mockImplementation(async () => ({ data: { warnings: [{ code: 'floor_lowered', field, detail }, { code: 'dead_end', field: 'workflow.states.a', detail: 'not the floor' }] } }))
  const settle = async () => {
    await act(async () => {
      vi.advanceTimersByTime(400)
    })
    await flush()
  }

  it('Decisions: the row that opens a kind to agents shows the amber line as the admin edits; Save asks, Cancel keeps the draft, Save anyway saves', async () => {
    vi.useFakeTimers()
    warn('decision_kinds.merge.answerable_by', merge)
    const m = mount(true, 'decisions')
    m.pick('cfg-kind-who-merge', 'any')
    expect(m.tid('cfg-floor-merge')).toBeNull()
    await settle()
    expect((post.mock.calls[0][1] as { body: { config: Config } }).body.config.decision_kinds?.find((k) => k.name === 'merge')?.answerable_by).toContain('any')
    expect(m.tid('cfg-floor-merge')?.textContent).toBe(merge)
    expect(m.el.querySelectorAll('[data-testid^="cfg-floor"]')).toHaveLength(1)
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(put).not.toHaveBeenCalled()
    expect(m.tid('cfg-floor-confirm')?.textContent).toContain('Save decisions?')
    expect(m.tid('cfg-floor-confirm')?.textContent).toContain(merge)
    act(() => m.tid('cfg-floor-cancel')!.click())
    expect(m.tid('cfg-floor-confirm')).toBeNull()
    expect(m.tid('cfg-changes')?.textContent).toBe('1 change')
    expect(put).not.toHaveBeenCalled()
    act(() => m.tid('cfg-save')!.click())
    await flush()
    act(() => m.tid('cfg-floor-save')!.click())
    await flush()
    expect(put).toHaveBeenCalledTimes(1)
    expect(m.saved).toHaveBeenCalled()
  })

  // R457: a row's line reads the server's arc as a project, on the Fields and the Decisions cards.
  it('a row’s line says project where the server says arc', async () => {
    vi.useFakeTimers()
    warn('fields.sign.writable_by', 'Agents may now write sign on an arc. Only people could before.')
    const m = mount(true, 'fields')
    m.pick('cfg-field-who-sign', 'anyone')
    await settle()
    expect(m.tid('cfg-floor-sign')?.textContent).toBe('Agents may now write sign on a project. Only people could before.')
    warn('decision_kinds.merge.answerable_by', 'Agents may now answer merge decisions on an arc. Only people could before.')
    const n = mount(true, 'decisions')
    n.pick('cfg-kind-who-merge', 'any')
    await settle()
    expect(n.tid('cfg-floor-merge')?.textContent).toBe('Agents may now answer merge decisions on a project. Only people could before.')
  })

  it('Fields: a people-only field made Anyone shows the line on its row; Save anyway saves; a save that lowers nothing does not ask', async () => {
    vi.useFakeTimers()
    warn('fields.sign.writable_by', sign)
    const m = mount(true, 'fields')
    m.pick('cfg-field-who-sign', 'anyone')
    await settle()
    expect(m.tid('cfg-floor-sign')?.textContent).toBe(sign)
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(m.tid('cfg-floor-confirm')?.textContent).toContain('Save fields?')
    act(() => m.tid('cfg-floor-save')!.click())
    await flush()
    expect((put.mock.calls[0][1] as { body: { config: Config } }).body.config.fields?.sign).toEqual({ type: 'text' })

    // A save checked before its 400 ms is checked at Save; lowering nothing, it saves.
    post.mockImplementation(async () => ({ data: { warnings: [] } }))
    const n = mount(true, 'fields')
    n.type('cfg-field-max-notes', '300')
    act(() => n.tid('cfg-save')!.click())
    await flush()
    expect(n.tid('cfg-floor-confirm')).toBeNull()
    expect(put).toHaveBeenCalledTimes(2)

    // A save the server refuses does not ask: its problems show as before.
    post.mockImplementation(async () => ({ data: { valid: false, warnings: [{ code: 'floor_lowered', field: 'fields.sign.writable_by', detail: sign }] } }))
    const o = mount(true, 'fields')
    o.pick('cfg-field-who-sign', 'anyone')
    act(() => o.tid('cfg-save')!.click())
    await flush()
    expect(o.tid('cfg-floor-confirm')).toBeNull()
    expect(put).toHaveBeenCalledTimes(3)
  })

  it('Agents: Agents shape projects on where the project workflow has no move from idea to to-shape shows that line under the switch; Save asks about the floor alone', async () => {
    vi.useFakeTimers()
    const opens = 'Agents at the projects permission’s edit level may now move a project from Idea to To shape. Only people could before.'
    post.mockImplementation(async () => ({
      data: {
        warnings: [
          { code: 'floor_lowered', field: 'agents_may_shape', detail: opens },
          { code: 'shape_move_missing', field: 'agents_may_shape', detail: 'agents_may_shape is on, but the arc workflow has no move from "idea" to "to-shape", the one move it opens to agents, so it opens none' },
          { code: 'dead_end', field: 'workflow.states.a', detail: 'not the floor' },
        ],
      },
    }))
    const m = mount(true, 'agents')
    act(() => (m.tid('agents-may-shape-switch') as HTMLInputElement).click())
    expect(m.tid('cfg-shape-missing')).toBeNull()
    await settle()
    expect(m.tid('cfg-shape-missing')?.textContent).toBe('The project workflow has no move from idea to to-shape, the one move this switch opens to agents, so it opens none.')
    expect(m.el.textContent).not.toContain('not the floor')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(put).not.toHaveBeenCalled()
    const asked = m.tid('cfg-floor-confirm')?.textContent ?? ''
    expect(asked).toContain(opens)
    expect(asked).not.toContain('to-shape')
  })

  it('Save checks the draft again when an edit came after the last check', async () => {
    vi.useFakeTimers()
    const m = mount(true, 'fields')
    m.type('cfg-field-max-notes', '300')
    await settle()
    warn('fields.sign.writable_by', sign)
    m.pick('cfg-field-who-sign', 'anyone')
    act(() => m.tid('cfg-save')!.click())
    await flush()
    expect(m.tid('cfg-floor-confirm')?.textContent).toContain(sign)
    expect(put).not.toHaveBeenCalled()
  })

  it('a member reads the cards and nothing is checked', async () => {
    vi.useFakeTimers()
    mount(false, 'decisions')
    await settle()
    expect(post).not.toHaveBeenCalled()
  })
})

describe('changeCount', () => {
  it('counts a list’s names and order, and one for each other key', () => {
    expect(changeCount('labels', cfg, { ...cfg, labels: ['chore', 'bug'] })).toBe(1)
    expect(changeCount('names', cfg, { ...cfg, arc_type: 'epic', design_type: 'spec' })).toBe(2)
    expect(changeCount('capacity', cfg, { ...cfg, limits: { workspace: 4 } })).toBe(1)
    expect(changeCount('capacity', cfg, cfg)).toBe(0)
  })
  it('counts each field added, removed or changed, and a severities list against the default when the config names none', () => {
    const f = cfg.fields as Record<string, unknown>
    expect(changeCount('fields', cfg, { ...cfg, fields: { notes: f.notes, risk: { type: 'enum', values: ['low'] }, extra: { type: 'url' } } } as unknown as Config)).toBe(3)
    expect(changeCount('fields', cfg, { ...cfg, fields: { risk: f.risk, sign: f.sign, notes: { later: 1, max: 200, type: 'text' } } } as unknown as Config)).toBe(0)
    expect(changeCount('findings', cfg, { ...cfg, severities: ['blocker', 'major', 'minor', 'nit'] })).toBe(0)
    expect(changeCount('findings', cfg, { ...cfg, severities: ['major', 'blocker', 'minor', 'nit'] })).toBe(1)
  })
  it('counts decision kinds by name against the seed, and a switch against its default', () => {
    expect(changeCount('decisions', cfg, { ...cfg, others_may_answer: true, answers_need_web: true })).toBe(0)
    expect(changeCount('decisions', cfg, { ...cfg, others_may_answer: false })).toBe(1)
    expect(changeCount('decisions', cfg, { ...cfg, raise_rules: { agent_default_kind: 'scope', agent_kinds: ['technical', 'process'] } })).toBe(0)
    expect(changeCount('agents', cfg, { ...cfg, assign_on_claim: true, agent_checks: 'warn' })).toBe(0)
  })
})

// Review 41d N6: each Config field has one accessible name, read once. A row
// whose visible label names its control gives the control no second label of
// its own, so a screen reader never reads "When an arc finishes When an arc
// finishes". A control's name: aria-labelledby's, else aria-label's, else its
// labels' text, joined, as the accessible-name rules join them.
describe('every Config field is named once', () => {
  const nameOf = (el: HTMLElement): { name: string; sources: number } => {
    const by = el.getAttribute('aria-labelledby')
    if (by) return { name: by.split(/\s+/).map((id) => document.getElementById(id)?.textContent?.trim() ?? '').join(' '), sources: 1 }
    const aria = el.getAttribute('aria-label')
    if (aria) return { name: aria, sources: 1 }
    const labels = Array.from((el as HTMLInputElement).labels ?? [])
    return { name: labels.map((l) => l.textContent?.trim() ?? '').join(' '), sources: labels.length }
  }
  // The Workflow card opens the workflow editor, with no field of its own.
  for (const { id } of CARDS.filter((c) => c.id !== 'workflow')) {
    it(`${id}: each field has one name, read once`, () => {
      const m = mount(true, id)
      const fields = Array.from(m.el.querySelectorAll<HTMLElement>(`[data-testid="cfg-card-${id}"] :is(input, select, textarea, [role="switch"], [role="checkbox"])`)).filter((x) => (x as HTMLInputElement).type !== 'hidden')
      expect(fields.length).toBeGreaterThan(0)
      const twice = fields.map((x) => ({ field: x.dataset.testid ?? x.id, ...nameOf(x) })).filter((x) => x.sources !== 1 || !x.name || /^(.+) \1$/.test(x.name))
      expect(twice).toEqual([])
    })
  }
})
