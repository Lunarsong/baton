// @vitest-environment jsdom
// A review entry's card names its type as the others do, "Review", and
// shows its verdict as a status chip: Ready in the success tone, Not ready
// in the danger tone. A review row without a verdict shows no chip. A
// finding filed with a review says which review it is from, and leads there;
// only a correction says that it corrects its entry.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { EntryRow } from '../../api/types'
import { EntryCard, type CardProps } from './Stream'

vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const none = { data: { members: [] }, loading: false }
  return { ...real, useMembers: () => none }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' }, memberships: [] }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => session.me }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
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

const review = (verdict?: string) =>
  ({ id: 'e_rev', seq: 4, author: 'rev-1', author_kind: 'agent', type: 'review', state: 'current', excerpt: 'Ran the suite. Ready.', created_at: Date.UTC(2026, 10, 4, 13, 4), version: 1, verdict }) as unknown as EntryRow

function render(row: EntryRow, more: Partial<CardProps> = {}) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const props: CardProps = { ticket: 'PA-7', row, answers: [], canWrite: false, focused: false, showAll: false, onShowAll: () => {}, onFocus: () => {}, onReply: () => {}, onMenu: () => {}, onGo: () => {}, nameOf: () => undefined, evidenceOf: () => undefined, listRefs: [], ...more }
  act(() =>
    root.render(
      <MemoryRouter>
        <EntryCard {...props} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const q = (host: HTMLElement, id: string) => host.querySelector<HTMLElement>(`[data-testid="${id}"]`)

describe('a review entry', () => {
  it('is labelled Review, like Question and Note', () => {
    expect(q(render(review('READY')), 'entry-type')?.textContent).toBe('Review')
  })

  it.each([
    ['READY', 'Ready', 'success'],
    ['NOT-READY', 'Not ready', 'danger'],
  ])('shows its verdict %s as a chip, %s in the %s tone', (verdict, words, tone) => {
    const chip = q(render(review(verdict)), 'entry-verdict')
    expect(chip?.textContent).toBe(words)
    expect(chip?.className).toContain(tone)
  })

  it('shows no chip without a verdict', () => {
    expect(q(render(review()), 'entry-verdict')).toBeNull()
  })
})

describe('an entry that points at another', () => {
  const pointing = (type: string) => ({ ...review(), id: 'e_f1', type, state: type === 'finding' ? 'open' : 'current', severity: type === 'finding' ? 'minor' : undefined, target: 'e_rev', excerpt: 'The empty list has no words.' }) as unknown as EntryRow
  const nameOf = () => 'the review of 13:04'
  const words = (host: HTMLElement) => q(host, 'entry-refs')?.textContent

  it('a finding says which review it is from, and its link goes there', () => {
    const onGo = vi.fn()
    const host = render(pointing('finding'), { nameOf, onGo })
    expect(words(host)).toBe('from the review of 13:04')
    act(() => q(host, 'entry-refs')!.querySelector('a')!.click())
    expect(onGo).toHaveBeenCalledWith('e_rev')
  })

  it('a finding whose review is not loaded says that it is from a review', () => {
    expect(words(render(pointing('finding')))).toBe('from an earlier review')
  })

  it('a correction says what it corrects', () => {
    expect(words(render(pointing('correction'), { nameOf }))).toBe('corrects the review of 13:04')
    expect(words(render(pointing('correction')))).toBe('corrects an earlier entry')
  })
})
