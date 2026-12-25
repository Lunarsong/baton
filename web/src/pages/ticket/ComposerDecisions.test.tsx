// @vitest-environment jsdom
// The composer's decision lines (R209 item 5, BAT-48) under the
// coordinator's rulings: a line shows only while the composer is in use;
// at most two, then one "and N more decisions wait on you" to Decide's
// queue for the ticket; and once a card is sent with the composer's words,
// the composer empties, so no draft is left behind.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { DecisionBrief } from '../../api/types'
import { InlineComposer, type InlineComposerHandle } from './Composer'

// Reads never answer: the composer draws from its props alone.
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: vi.fn(() => new Promise(() => undefined)), api: { GET: vi.fn(() => new Promise(() => undefined)) } }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => undefined, isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'lead' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const decision = (n: number): DecisionBrief => ({ key: `PA-D${n}`, kind: 'technical', question: `Question ${n}?`, state: 'open' })

function mount(decisions: DecisionBrief[], onAnswerOnCard = vi.fn(), cut = false) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  let handle: InlineComposerHandle | undefined
  act(() =>
    root.render(
      <MemoryRouter>
        <InlineComposer
          ticket="PA-7"
          config={undefined}
          members={[]}
          asker={{ handle: 'lead', roles: [], human: true }}
          onAdded={() => undefined}
          handle={(h) => (handle = h)}
          decisions={decisions}
          decisionsCut={cut}
          onAnswerOnCard={onAnswerOnCard}
        />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const area = () => host.querySelector<HTMLTextAreaElement>('textarea[name="body"]')!
  return {
    host,
    handle: () => handle!,
    area,
    lines: () => [...host.querySelectorAll<HTMLElement>('[data-testid="composer-decision"]')].map((e) => e.dataset.key),
    more: () => host.querySelector<HTMLElement>('[data-testid="composer-decision-more"]'),
    use: () => act(() => area().focus()),
    type: (text: string) =>
      act(() => {
        const set = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!
        set.call(area(), text)
        area().dispatchEvent(new Event('input', { bubbles: true }))
      }),
  }
}

describe('the composer names the decisions waiting on the writer (R209 item 5)', () => {
  it('only while it is in use', () => {
    const m = mount([decision(1)])
    expect(m.lines()).toEqual([])
    m.use()
    expect(m.lines()).toEqual(['PA-D1'])
    expect(m.more()).toBeNull()
  })

  it('at most two, then one line to Decide for the ticket', () => {
    const m = mount([decision(1), decision(2), decision(3)])
    m.use()
    expect(m.lines()).toEqual(['PA-D1', 'PA-D2'])
    expect(m.more()?.textContent).toBe('and 1 more decision waits on you')
    expect(m.more()?.querySelector('a')?.getAttribute('href')).toBe('/?view=decisions&ticket=PA-7')
    const four = mount([decision(1), decision(2), decision(3), decision(4)])
    four.use()
    expect(four.more()?.textContent).toBe('and 2 more decisions wait on you')
  })

  it('past a page of 50 the count reads "50+", never too few', () => {
    const page = Array.from({ length: 50 }, (_, i) => decision(i + 1))
    const m = mount(page, vi.fn(), true)
    m.use()
    expect(m.lines()).toEqual(['PA-D1', 'PA-D2'])
    expect(m.more()?.textContent).toBe('and 50+ more decisions wait on you')
    expect(m.more()?.querySelector('a')?.getAttribute('href')).toBe('/?view=decisions&ticket=PA-7')
  })

  it('carries the words to the card, and empties once they were sent there', () => {
    const onCard = vi.fn()
    const m = mount([decision(1)], onCard)
    m.use()
    m.type('Go')
    act(() => m.host.querySelector<HTMLButtonElement>('[data-testid="composer-decision-answer"]')!.click())
    expect(onCard).toHaveBeenCalledWith('PA-D1', 'Go')
    expect(m.area().value).toBe('Go')
    act(() => m.handle().clear('Go', 'Go'))
    expect(m.area().value).toBe('')
  })

  it('keeps what was typed since the card took its words, and all it holds when it gave none', () => {
    const m = mount([decision(1)])
    m.use()
    // The card was closed while its Send counted, and a new note begun.
    m.type('The export also needs a date')
    act(() => m.handle().clear('Go', 'Go'))
    expect(m.area().value).toBe('The export also needs a date')
    m.type(' ')
    act(() => m.handle().clear('Said on the card alone', ' '))
    expect(m.area().value).toBe(' ')
  })
})
