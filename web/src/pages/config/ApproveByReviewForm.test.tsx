// @vitest-environment jsdom
// Config's Approve by review card (BAT-249): its line, its defaults when
// absent, one change for the setting, and a switch turned on writes every
// list, so an empty list never covers urgent tickets unasked.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Config } from '../../api/types'
import { abrSettings, abrSummary } from '../../lib/configCards'
import { changeCount } from '../ConfigCards'
import { ApproveByReviewForm } from './ApproveByReviewForm'

vi.mock('../../components/Archived', () => ({ useReadOnlyWhy: () => 'Only an admin changes it.', useArchivedHere: () => false }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const base = { types: ['task', 'bug', 'story'], priorities: ['urgent', 'high', 'normal', 'low'], labels: ['security'] } as unknown as Config

describe('Approve by review card (BAT-249)', () => {
  it('reads the defaults when absent and says the setting in one line', () => {
    expect(abrSettings(base)).toEqual({ on: false, types: [], priorities: ['normal', 'low'], exclude_labels: ['security'], reviewer_roles: [] })
    expect(abrSummary(base)).toBe('Off: a person approves every ticket')
    expect(abrSummary({ ...base, approve_by_review: { on: true, types: ['task', 'bug'], priorities: ['normal', 'low'], exclude_labels: ['security'] } })).toBe('On: task, bug at normal, low; never with security')
    expect(abrSummary({ ...base, approve_by_review: { on: true } })).toBe('On: every type at every priority')
  })

  it('counts the setting as one change, read against its defaults', () => {
    expect(changeCount('review', base, { ...base, approve_by_review: abrSettings(base) })).toBe(0)
    expect(changeCount('review', base, { ...base, approve_by_review: { ...abrSettings(base), on: true } })).toBe(1)
  })

  it('turned on, writes every list; read-only, it says the setting in words and offers no switch', () => {
    let latest: Config = base
    function Host({ ro }: { ro: boolean }) {
      const [draft, setDraft] = useState<Config>(base)
      latest = draft
      return <ApproveByReviewForm ws="PA" read={base} draft={draft} setDraft={setDraft} ro={ro} violations={[]} floor={null} />
    }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() =>
      root.render(
        <MemoryRouter>
          <Host ro={false} />
        </MemoryRouter>,
      ),
    )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    act(() => host.querySelector<HTMLElement>('[data-testid="cfg-abr-on-switch"]')!.click())
    expect(latest.approve_by_review).toEqual({ on: true, types: [], priorities: ['normal', 'low'], exclude_labels: ['security'], reviewer_roles: [] })
    expect(host.querySelector('[data-testid="cfg-abr-priorities-row"]')?.textContent).toContain('Urgent and high still need a person.')
    act(() => host.querySelector<HTMLElement>('[aria-label="Remove security"]')!.click())
    expect(latest.approve_by_review?.exclude_labels).toEqual([])
    // Add type is words, as the mock draws it, opening a menu of the types left.
    const addType = host.querySelector<HTMLButtonElement>('button[data-testid="cfg-abr-types-add"]')!
    expect(addType.textContent).toBe('Add type')
    expect(host.querySelector('[data-testid="cfg-abr-types"] select, [data-testid="cfg-abr-priorities"] select')).toBeNull()
    act(() => addType.click())
    const bug = [...host.querySelectorAll<HTMLElement>('[data-testid="cfg-abr-types-option"]')].find((b) => b.textContent === 'bug')!
    act(() => bug.click())
    expect(latest.approve_by_review?.types).toEqual(['bug'])
    expect(host.textContent).toContain('under Finished, with Send back')
    act(() =>
      root.render(
        <MemoryRouter>
          <Host ro />
        </MemoryRouter>,
      ),
    )
    expect(host.querySelector('[data-testid="cfg-abr-on-switch"]')).toBeNull()
    expect(host.querySelector('[aria-label="Remove security"]')).toBeNull()
  })
})
