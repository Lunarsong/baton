// @vitest-environment jsdom
// The role picker's list (BAT-180) sits in the dialog's flow. A press on
// Save blurs the field before the press ends; the list stays until then, so
// the dialog does not shrink under the pointer and the click lands on Save.
// Any other blur (the keyboard's, or a tap's, which comes after its press
// ends) closes the list after the current task, once a tap has clicked.
import { act, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { RolePicker } from './RolePicker'

const members = { data: { members: [{ handle: 'scribe-1', roles: ['implementer'] }, { handle: 'rev-1', roles: ['keeper'] }, { handle: 'lead', roles: ['owner'] }] } }
vi.mock('../../api/queries', () => ({ useConfig: () => ({}), useMembers: (ws?: string) => (ws ? members : {}) }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let root: Root | undefined
afterEach(() => {
  act(() => root?.unmount())
  document.body.innerHTML = ''
})

function mount(value = 'implementer, scribe', onChange: (text: string) => void = () => {}) {
  const host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() => root!.render(<RolePicker ws="PA" label="Roles" name="roles" value={value} onChange={onChange} multiple />))
  const field = host.querySelector<HTMLInputElement>('[role="combobox"]')!
  const list = host.querySelector<HTMLElement>('[role="listbox"]')!
  act(() => field.focus())
  expect(list.hidden).toBe(false)
  return { field, list }
}

const fire = (type: string) => document.body.dispatchEvent(new Event(type, { bubbles: true }))

// A dialog that keeps the field's text, as Team's Edit and Add agent do.
function Kept({ start, multiple, onChange }: { start: string; multiple?: boolean; onChange: (text: string) => void }) {
  const [value, setValue] = useState(start)
  return <RolePicker ws="PA" label="Roles" name="roles" value={value} onChange={(t) => (setValue(t), onChange(t))} multiple={multiple} />
}

function open(start: string, multiple: boolean, onChange: (text: string) => void = () => {}) {
  const host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() => root!.render(<Kept start={start} multiple={multiple} onChange={onChange} />))
  const field = host.querySelector<HTMLInputElement>('[role="combobox"]')!
  act(() => field.focus())
  const roles = () => [...host.querySelectorAll('[role="option"]')].map((o) => o.getAttribute('data-role'))
  const type = (text: string) =>
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field, text)
      field.dispatchEvent(new Event('input', { bubbles: true }))
    })
  const key = (k: string) => {
    const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })
    act(() => void field.dispatchEvent(e))
    return e
  }
  return { field, roles, type, key }
}

describe('RolePicker', () => {
  it('keeps the list through a press that blurs the field, and closes it once the press ends', async () => {
    const { field, list } = mount()
    act(() => {
      fire('pointerdown')
      field.blur()
    })
    expect(list.hidden).toBe(false)
    // Still open as the press ends: the close waits one task, so the click lands first.
    act(() => void fire('pointerup'))
    expect(list.hidden).toBe(false)
    await act(async () => {
      await new Promise((r) => setTimeout(r))
    })
    expect(list.hidden).toBe(true)
  })

  it('lists the roles in use less those chosen, and moves and picks by keyboard', () => {
    const picked: string[] = []
    const { field, list } = mount('implementer, ', (t) => void picked.push(t))
    const roles = () => [...list.querySelectorAll('[role="option"]')].map((o) => o.getAttribute('data-role'))
    expect(roles()).toEqual(['keeper', 'owner'])
    const key = (k: string) => act(() => void field.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })))
    key('ArrowDown')
    key('ArrowDown')
    const active = document.getElementById(field.getAttribute('aria-activedescendant')!)!
    expect([active.dataset.role, active.getAttribute('aria-selected')]).toEqual(['owner', 'true'])
    key('Enter')
    expect(picked).toEqual(['implementer, owner, '])
  })

  it('closes the list on a blur with no press held once the task ends, after a tap’s click', async () => {
    const { field, list } = mount()
    act(() => field.blur())
    expect(list.hidden).toBe(false)
    await act(async () => {
      await new Promise((r) => setTimeout(r))
    })
    expect(list.hidden).toBe(true)
  })

  it('keeps the list open when the press ends on the field itself', async () => {
    const { field, list } = mount()
    act(() => {
      fire('pointerdown')
      field.blur()
    })
    await act(async () => {
      fire('pointerup')
      field.focus()
      await new Promise((r) => setTimeout(r))
    })
    expect(list.hidden).toBe(false)
  })

  it('on a card that may not read the workspace lists nothing, not even a new role, and passes the card’s field props on', () => {
    const host = document.createElement('div')
    document.body.append(host)
    root = createRoot(host)
    const props = { ws: 'PA', label: 'Role in PA', hideLabel: true, name: 'role-PA', value: 'kee', onChange: () => {}, testid: 'grant-role-PA', className: 'narrow' }
    act(() => root!.render(<RolePicker {...props} read={false} />))
    const field = host.querySelector<HTMLInputElement>('[data-testid="grant-role-PA"]')!
    expect(field.getAttribute('role')).toBe('combobox')
    act(() => field.focus())
    expect(host.querySelector<HTMLElement>('[role="listbox"]')!.hidden).toBe(true)
    expect(host.querySelector('label')!.className).toContain('sr-only')
    expect(host.querySelector('[data-testid="role-picker"]')!.className).toContain('narrow')
    act(() => root!.render(<RolePicker {...props} disabled />))
    expect(field.disabled).toBe(true)
  })

  it('opens Edit on a member’s roles with every other role, and filters once a new part is typed', () => {
    const { roles, type } = open('implementer', true)
    expect(roles()).toEqual(['keeper', 'owner'])
    type('implementer, ow')
    expect(roles()).toEqual(['owner', null])
  })

  it('still filters by a part left half typed, which is no role in use', () => {
    const { roles } = open('implementer, kee', true)
    expect(roles()).toEqual(['keeper', null])
  })

  it('opens whole again on a refocus after a role typed in full', () => {
    const { field, roles, type } = open('implementer', true)
    type('implementer, owner')
    expect(roles()).toEqual(['owner'])
    act(() => field.blur())
    act(() => field.focus())
    expect(roles()).toEqual(['keeper'])
  })

  it('has no active row on a field of several roles as opened, so Enter adds nothing and saves the dialog; an arrow or typing makes one', () => {
    const picked: string[] = []
    const { field, roles, type, key } = open('implementer', true, (t) => void picked.push(t))
    const active = () => document.getElementById(field.getAttribute('aria-activedescendant') ?? '')?.dataset.role
    expect(roles()).toEqual(['keeper', 'owner'])
    expect([field.getAttribute('aria-activedescendant'), document.querySelectorAll('[aria-selected="true"]').length]).toEqual([null, 0])
    expect(key('Enter').defaultPrevented).toBe(false)
    expect([picked, field.value]).toEqual([[], 'implementer'])
    // An arrow that opens the closed list makes its first row active, and Enter chooses it.
    key('Escape')
    key('ArrowDown')
    expect(active()).toBe('keeper')
    key('Enter')
    expect(picked).toEqual(['implementer, keeper, '])
    // After a pick no row is active again; typing makes the first match active.
    expect(field.getAttribute('aria-activedescendant')).toBeNull()
    type('implementer, keeper, ow')
    expect(active()).toBe('owner')
  })

  it('opens one role’s field on every role, the one it holds active, so Enter keeps it', () => {
    const picked: string[] = []
    const { field, roles, key } = open('keeper', false, (t) => void picked.push(t))
    expect(roles()).toEqual(['implementer', 'keeper', 'owner'])
    expect(document.getElementById(field.getAttribute('aria-activedescendant')!)!.dataset.role).toBe('keeper')
    key('Enter')
    expect(picked).toEqual(['keeper'])
    expect(field.value).toBe('keeper')
  })
})
