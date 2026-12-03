// @vitest-environment jsdom
// The grouped picker (BAT-226): a field of chips (or one value) that opens
// a search box over Automatic, Agents, People and Roles; search spans every
// group, Enter takes the first match, the arrow keys cross groups, and
// Esc closes the picker alone, never the dialog around it.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { memberGroups } from './groups'
import { GroupedPicker } from './Picker'
import { members } from './fixtures.test-util'
import { AUTOMATIC, type PickerProps } from './types'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const groups = memberGroups(members, { canHold: (x) => x.access !== 'viewer' })
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

type Host = Partial<Omit<PickerProps, 'value' | 'onChange'>> & { start?: string[] }

const ROOM_PROPS = ['hint', 'error', 'empty', 'hideLabel', 'describedby', 'offer', 'placeholder'] as const

function mount(p: Host = {}) {
  const box = document.createElement('div')
  document.body.append(box)
  const root = createRoot(box)
  const seen: { value: string[] } = { value: p.start ?? [] }
  function Page() {
    const [value, setValue] = useState<string[]>(p.start ?? [])
    seen.value = value
    return <GroupedPicker label="Assignees" groups={p.groups ?? groups} multi={p.multi ?? true} value={value} onChange={setValue} automatic={p.automatic} extra={p.extra} you={p.you} {...Object.fromEntries(ROOM_PROPS.filter((k) => k in p).map((k) => [k, p[k]]))} />
  }
  act(() => root.render(<Page />))
  cleanup.push(() => {
    act(() => root.unmount())
    box.remove()
  })
  const q = <T extends Element = HTMLElement>(sel: string) => box.querySelector<T & HTMLElement>(sel)
  const all = (sel: string) => [...box.querySelectorAll<HTMLElement>(sel)]
  const open = () => act(() => q('[data-testid="picker-open"]')!.click())
  const input = () => q<HTMLInputElement>('[role="combobox"]')!
  const type = (text: string) =>
    act(() => {
      const el = input()
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, text)
      el.dispatchEvent(new Event('input', { bubbles: true }))
    })
  const key = (k: string) => {
    const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })
    act(() => {
      input().dispatchEvent(e)
    })
    return e
  }
  const option = (v: string) => q(`[role="option"][data-value="${v}"]`)
  const active = () => {
    const id = input().getAttribute('aria-activedescendant')
    return id ? document.getElementById(id)?.getAttribute('data-value') : undefined
  }
  const values = () => all('[role="option"]').map((o) => o.getAttribute('data-value'))
  return { box, q, all, open, input, type, key, option, active, values, seen }
}

describe('GroupedPicker', () => {
  it('opens a search box over Automatic, then Agents, People and Roles, as a listbox with groups', () => {
    const p = mount({ automatic: { line: 'the board picks; plan-1 when it is not sure', state: 'sure' }, start: [AUTOMATIC] })
    p.open()
    const list = p.q('[role="listbox"]')!
    expect(list.getAttribute('aria-multiselectable')).toBe('true')
    expect(p.input().getAttribute('aria-controls')).toBe(list.id)
    expect(p.input().getAttribute('aria-expanded')).toBe('true')
    expect(p.all('[role="group"]').map((g) => document.getElementById(g.getAttribute('aria-labelledby')!)?.textContent)).toEqual(['Agents · 4', 'People · 3', 'Roles · 5'])
    expect(p.values()).toEqual([AUTOMATIC, 'impl-1', 'impl-2', 'plan-1', 'rev-1', 'lead', 'sam', 'zed', 'role:coordinator', 'role:designer', 'role:implementer', 'role:owner', 'role:reviewer'])
    expect(p.option(AUTOMATIC)!.getAttribute('aria-selected')).toBe('true')
    expect(p.option(AUTOMATIC)!.textContent).toContain('the board picks; plan-1 when it is not sure')
    expect(p.option('sam')!.getAttribute('aria-selected')).toBe('false')
    expect(p.option('impl-2')!.textContent).toContain('implementer')
    expect(p.option('sam')!.textContent).toContain('Sam Rivera')
    expect(p.option('role:implementer')!.textContent).toContain('2 agents')
    expect(document.activeElement).toBe(p.input())
  })

  it('filters every group at once and hides a group with no match; no match says so outside the list', () => {
    const p = mount()
    p.open()
    p.type('impl')
    expect(p.values()).toEqual(['impl-1', 'impl-2', 'role:implementer'])
    expect(p.all('[role="group"]')).toHaveLength(2)
    p.type('nobody')
    expect(p.values()).toEqual([])
    const none = p.q('[data-testid="picker-none"]')!
    expect(none.textContent).toBe('No agent, person or role matches “nobody”.')
    expect(none.closest('[role="listbox"]')).toBeNull()
  })

  it('says no match in the words of the groups it offers', () => {
    const said = (kinds: ('agents' | 'people' | 'roles')[]) => {
      const p = mount({ groups: memberGroups(members, { kinds }) })
      p.open()
      p.type('zzz')
      return p.q('[data-testid="picker-none"]')!.textContent
    }
    expect(said(['agents', 'people'])).toBe('No agent or person matches “zzz”.')
    expect(said(['people', 'roles'])).toBe('No person or role matches “zzz”.')
    expect(said(['roles'])).toBe('No role matches “zzz”.')
  })

  it('takes the first match with Enter, and the arrow keys cross groups, skipping hidden ones', () => {
    const p = mount()
    p.open()
    expect(p.active()).toBe('impl-1')
    for (let i = 0; i < 4; i++) p.key('ArrowDown')
    expect(p.active()).toBe('lead')
    p.key('ArrowUp')
    expect(p.active()).toBe('rev-1')
    // impl-1 and impl-2 (Agents), then implementer (Roles): People is hidden.
    p.type('impl')
    expect(p.active()).toBe('impl-1')
    p.key('ArrowDown')
    p.key('ArrowDown')
    expect(p.active()).toBe('role:implementer')
    p.type('sam')
    expect(p.active()).toBe('sam')
    const e = p.key('Enter')
    expect(e.defaultPrevented).toBe(true)
    expect(p.seen.value).toEqual(['sam'])
    expect(p.q('[data-testid="picker-chip"][data-value="sam"]')).not.toBeNull()
  })

  it('makes Automatic and a member exclusive, both ways', () => {
    const p = mount({ automatic: { line: 'the board picks', state: 'sure' }, start: [AUTOMATIC] })
    p.open()
    act(() => p.option('impl-2')!.click())
    expect(p.seen.value).toEqual(['impl-2'])
    act(() => p.option('lead')!.click())
    expect(p.seen.value).toEqual(['impl-2', 'lead'])
    act(() => p.option(AUTOMATIC)!.click())
    expect(p.seen.value).toEqual([AUTOMATIC])
    expect(p.all('[data-testid="picker-chip"]').map((c) => c.textContent)).toEqual([expect.stringContaining('Automatic')])
  })

  it('in one-value mode picks one, closes, and shows the value with no chips', () => {
    const p = mount({ multi: false, start: [] })
    p.open()
    expect(p.q('[role="listbox"]')!.hasAttribute('aria-multiselectable')).toBe(false)
    act(() => p.option('plan-1')!.click())
    expect(p.seen.value).toEqual(['plan-1'])
    expect(p.q('[role="listbox"]')).toBeNull()
    expect(p.all('[data-testid="picker-chip"]')).toHaveLength(0)
    expect(p.q('[data-testid="picker-open"]')!.textContent).toContain('plan-1')
    expect(document.activeElement).toBe(p.q('[data-testid="picker-open"]'))
  })

  it('draws the extra row after the groups and marks you without moving you', () => {
    const p = mount({ extra: { value: 'none', label: 'No one' }, you: 'sam' })
    p.open()
    expect(p.values().at(-1)).toBe('none')
    expect(p.values().slice(4, 7)).toEqual(['lead', 'sam', 'zed'])
    expect(p.option('sam')!.textContent).toContain('you')
    expect(p.option('lead')!.textContent).not.toContain('you')
  })

  it('shows a value in no group as a removable chip that says it is not a member', () => {
    const p = mount({ start: ['gone', 'impl-1'] })
    const chip = p.q('[data-testid="picker-chip"][data-value="gone"]')!
    expect(chip.textContent).toContain('not a member')
    act(() => chip.querySelector<HTMLButtonElement>('button[aria-label="Remove gone"]')!.click())
    expect(p.seen.value).toEqual(['impl-1'])
  })

  it('keeps the list where it is scrolled when a pick re-renders it, and brings the active row into view as the keys move it', () => {
    let calls = 0
    const was = Element.prototype.scrollIntoView
    Element.prototype.scrollIntoView = function () {
      calls++
    }
    try {
      const p = mount()
      p.open()
      const after = calls
      act(() => p.option('sam')!.click())
      act(() => p.option('lead')!.click())
      expect(calls).toBe(after)
      p.key('ArrowDown')
      expect(calls).toBe(after + 1)
    } finally {
      Element.prototype.scrollIntoView = was
    }
  })

  it('with no groups yet, marks no chip as not a member and says no one is listed', () => {
    const p = mount({ groups: [], start: ['impl-1'] })
    expect(p.q('[data-testid="picker-chip"][data-value="impl-1"]')!.textContent).not.toContain('not a member')
    p.open()
    expect(p.q('[data-testid="picker-none"]')!.textContent).toBe('No one to choose here yet.')
  })

  it('offers a row for the words typed after the groups, where the host gives one, and Enter takes it when nothing else matches', () => {
    const p = mount({ offer: (q) => ({ value: `role:${q}`, label: `Use “${q}”` }) })
    p.open()
    expect(p.option('role:')).toBeNull()
    p.type('auditor')
    expect(p.values()).toEqual(['role:auditor'])
    expect(p.option('role:auditor')!.textContent).toContain('Use “auditor”')
    expect(p.q('[data-testid="picker-none"]')).toBeNull()
    p.key('Enter')
    expect(p.seen.value).toEqual(['role:auditor'])
  })

  it('closes on Esc alone, keeping the key from the dialog around it, and gives focus back to its button', () => {
    const p = mount()
    p.open()
    const e = p.key('Escape')
    expect(e.defaultPrevented).toBe(true)
    expect(p.q('[role="listbox"]')).toBeNull()
    expect(document.activeElement).toBe(p.q('[data-testid="picker-open"]'))
  })
  it('closes on Esc from the sheet’s Done, its button or a chip’s ×, keeping the key from the dialog around it; closed, Esc is the dialog’s', () => {
    const was = window.matchMedia
    window.matchMedia = ((media: string) => ({ matches: true, media, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
    cleanup.push(() => {
      window.matchMedia = was
    })
    const outside: string[] = []
    const hear = (e: KeyboardEvent) => outside.push(e.key)
    document.addEventListener('keydown', hear)
    cleanup.push(() => document.removeEventListener('keydown', hear))
    const p = mount({ start: ['impl-1'] })
    const esc = (el: HTMLElement) => {
      el.focus()
      const e = new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })
      act(() => {
        el.dispatchEvent(e)
      })
      return e
    }
    for (const at of ['[data-testid="picker-done"]', '[data-testid="picker-open"]', 'button[aria-label="Remove impl-1"]']) {
      p.open()
      expect(p.q('[data-testid="picker-panel"]')).not.toBeNull()
      expect(esc(p.q(at)!).defaultPrevented).toBe(true)
      expect(p.q('[data-testid="picker-panel"]')).toBeNull()
    }
    expect(outside).toEqual([])
    expect(esc(p.q('[data-testid="picker-open"]')!).defaultPrevented).toBe(false)
    expect(outside).toEqual(['Escape'])
  })

  it('ties its hint and error to its button, marks it invalid, and says what an empty field wants', () => {
    const p = mount({ multi: false, hint: 'Who answers it.', error: 'Choose who answers.', empty: 'Choose who answers…' })
    const button = p.q('[data-testid="picker-open"]')!
    expect(button.getAttribute('aria-invalid')).toBe('true')
    const said = (button.getAttribute('aria-describedby') ?? '').split(' ').map((id) => document.getElementById(id)?.textContent)
    expect(said).toEqual(['Who answers it.', 'Choose who answers.'])
    expect(button.textContent).toContain('Choose who answers…')
  })

  it('can hide its label from sight and still be named by it', () => {
    const p = mount({ hideLabel: true })
    const label = document.getElementById(p.q('[data-testid="picker-open"]')!.getAttribute('aria-labelledby')!.split(' ')[0]!)!
    expect(label.textContent).toBe('Assignees')
    expect(label.className).toContain('sr-only')
  })

  it('moves its popover with the field when the field grows (chips wrapping)', () => {
    const watched: { cb?: ResizeObserverCallback; el?: Element } = {}
    const was = globalThis.ResizeObserver
    globalThis.ResizeObserver = class {
      constructor(cb: ResizeObserverCallback) {
        watched.cb = cb
      }
      observe(el: Element) {
        watched.el = el
      }
      unobserve() {}
      disconnect() {}
    } as unknown as typeof ResizeObserver
    try {
      const p = mount({ start: ['impl-1'] })
      const field = p.q('[data-testid="picker-open"]')!.parentElement!
      let bottom = 40
      field.getBoundingClientRect = () => ({ top: 10, bottom, left: 20, right: 300, width: 280, height: bottom - 10, x: 20, y: 10, toJSON: () => ({}) })
      p.open()
      const panel = p.q('[data-testid="picker-panel"]')!
      expect(panel.style.top).toBe('44px')
      expect(watched.el).toBe(field)
      bottom = 80
      act(() => watched.cb!([], {} as ResizeObserver))
      expect(panel.style.top).toBe('84px')
    } finally {
      globalThis.ResizeObserver = was
    }
  })
})

describe('GroupedPicker, as the hosts and design C need it', () => {
  it('shows one value at Automatic as the Automatic chip with its mark, as design C draws it', () => {
    const p = mount({ multi: false, start: [AUTOMATIC], automatic: { line: 'Automatic: impl-2', state: 'sure' } })
    const chip = p.q('[data-testid="picker-open"] [data-testid="picker-auto-chip"]')
    expect(chip?.textContent).toBe('✦Automatic')
    expect(chip?.querySelector('[aria-hidden="true"]')?.textContent).toBe('✦')
  })

  it('clears one chosen value where there is no Automatic; never at Automatic, with chips or with nothing chosen', () => {
    const p = mount({ multi: false, start: ['impl-2'] })
    const clear = p.q<HTMLButtonElement>('[data-testid="picker-clear"]')!
    expect(clear.getAttribute('aria-label')).toBe('Clear Assignees')
    act(() => clear.click())
    expect(p.seen.value).toEqual([])
    expect(p.q('[data-testid="picker-clear"]')).toBeNull()
    expect(document.activeElement).toBe(p.q('[data-testid="picker-open"]'))
    expect(mount({ multi: false, start: [AUTOMATIC], automatic: { line: 'x', state: 'sure' } }).q('[data-testid="picker-clear"]')).toBeNull()
    expect(mount({ start: ['impl-2'] }).q('[data-testid="picker-clear"]')).toBeNull()
  })

  it("ties its button to a host's describedby (a row's error) beside its own hint and error", () => {
    const p = mount({ describedby: 'row-err', hint: 'Who answers.', error: 'Choose one.' })
    const ids = p.q('[data-testid="picker-open"]')!.getAttribute('aria-describedby')!.split(' ')
    expect(ids).toHaveLength(3)
    expect(ids).toContain('row-err')
    expect(mount({ describedby: 'row-err' }).q('[data-testid="picker-open"]')!.getAttribute('aria-describedby')).toBe('row-err')
  })
})
