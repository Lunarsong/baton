// @vitest-environment jsdom
// The Share panel (pair-2-share, BAT-226): the grouped picker over People
// and Roles (an agent is asked through a role it holds), each A to Z;
// search spans both, Enter adds the first match as a chip ("role
// designer"), a chip's × takes it off, and Share sends the chips' parties
// with the level.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { SharePanel } from './SharePanel'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let root: Root | undefined
afterEach(() => {
  act(() => root?.unmount())
  document.body.innerHTML = ''
})

const choices = [
  { kind: 'people' as const, title: 'People', options: [{ value: 'ines', label: 'Ines', detail: 'ines' }, { value: 'omar', label: 'omar' }] },
  { kind: 'roles' as const, title: 'Roles', options: [{ value: 'role:designer', label: 'designer', detail: '4 people' }] },
]
const levels = [
  { value: 'weigh_in', name: 'Weigh in', words: 'each leans on an option with a line; you decide' },
  { value: 'decide', name: 'Decide', words: 'any of them may answer it' },
]

function mount(onShare = vi.fn(async (..._a: unknown[]) => {})) {
  const host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() => root!.render(<SharePanel title="Share PA-D2" choices={choices} levels={levels} confirmLevel="decide" onShare={onShare} onCancel={() => {}} />))
  const open = () => act(() => host.querySelector<HTMLElement>('[data-testid="share-to"] [data-testid="picker-open"]')!.click())
  const field = () => host.querySelector<HTMLInputElement>('[role="combobox"]')!
  const options = () => [...host.querySelectorAll('[role="option"]')].map((o) => o.getAttribute('data-value'))
  const chips = () => [...host.querySelectorAll('[data-testid="picker-chip"]')].map((c) => c.textContent)
  const type = (text: string) =>
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(field(), text)
      field().dispatchEvent(new Event('input', { bubbles: true }))
    })
  const key = (k: string) => act(() => void field().dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true })))
  return { host, open, field, options, chips, type, key, onShare }
}

describe('SharePanel', () => {
  it('is the grouped picker over People and Roles: search, Enter adds a chip, Share sends the parties', async () => {
    const { host, open, field, options, chips, type, key, onShare } = mount()
    expect(host.querySelector('select')).toBeNull()
    expect(host.querySelector('[data-testid="share-to"]')!.textContent).toContain('With people or roles')
    open()
    expect(field().placeholder).toBe('Search people and roles')
    expect([...host.querySelectorAll('[role="group"]')].map((g) => g.firstElementChild?.textContent)).toEqual(['People · 2', 'Roles · 1'])
    expect(options()).toEqual(['ines', 'omar', 'role:designer'])
    type('des')
    expect(options()).toEqual(['role:designer'])
    key('Enter')
    expect(chips()).toEqual(['role designer×'])
    type('')
    act(() => (host.querySelector('[data-value="omar"][role="option"]') as HTMLElement).click())
    expect(chips()).toEqual(['role designer×', 'omar×'])
    act(() => (host.querySelector('[aria-label="Remove omar"]') as HTMLButtonElement).click())
    await act(async () => (host.querySelector('[data-testid="share-send"]') as HTMLButtonElement).click())
    expect(onShare).toHaveBeenCalledWith(['role:designer'], 'weigh_in', false)
  })

  it('shows a refusal in the panel, which stays open: I confirm on a share that asks no one new (review 38d, F5)', async () => {
    const detail = 'Everyone named is asked PA-D2 already, so the share adds no one, and confirm needs someone new: you confirm the answer of someone the share asks.'
    const refused = vi.fn(async (..._a: unknown[]) => {
      throw new ApiError({ type: 'about:blank', title: 'Unprocessable Entity', status: 422, code: 'confirm_adds_no_one', detail, fix: 'Name someone PA-D2 does not ask yet, or share without confirm.', retryable: false, field: 'confirm' })
    })
    const { host, open, type, key } = mount(refused)
    open()
    type('ines')
    key('Enter')
    act(() => (host.querySelector('[data-testid="share-level-decide"]') as HTMLInputElement).click())
    act(() => (host.querySelector('input[data-testid="share-confirm"], [data-testid="share-confirm"] input') as HTMLInputElement).click())
    await act(async () => (host.querySelector('[data-testid="share-send"]') as HTMLButtonElement).click())
    expect(refused).toHaveBeenCalledWith(['ines'], 'decide', true)
    expect(host.textContent).toContain(detail)
    expect(host.querySelector('[data-testid="share-send"]')).not.toBeNull()
  })

  it('takes a chip off with its ×', () => {
    const { host, open, chips, type, key } = mount()
    open()
    type('ines')
    key('Enter')
    expect(chips()).toEqual(['ines×'])
    act(() => (host.querySelector('[aria-label="Remove ines"]') as HTMLButtonElement).click())
    expect(chips()).toEqual([])
  })
})
