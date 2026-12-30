// @vitest-environment jsdom
// Decide's row (R466, R469, R472; d16b A): the question with its urgency;
// one line of what it is about, in words; who asked and when, with its
// pictures; and, small at the bottom right, the deadline and the tickets
// that wait on it. No kind, no workspace, no options.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { DecisionRow } from '../../api/types'
import { ReaderWorkspaces } from '../../lib/keyRefs'
import { QueueRow } from './QueueRow'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const NOW = Date.UTC(2026, 10, 19, 12, 0)
const DAY = 86_400_000

const base: DecisionRow = {
  key: 'PA-D1',
  question: 'Should a discount code come off before or after the gift card?',
  kind: 'technical',
  urgency: 'high',
  state: 'open',
  raised_by: 'impl-1',
  raised_at: NOW,
  addressee: 'lead',
  workspace: 'PA',
  version: 1,
  blocks: ['PA-7'],
  blocks_count: 1,
  deadline: NOW + 2 * DAY,
  on_deadline: 'escalate',
  pictures: 4,
  ticket: 'PA-7',
  waiting_for: 'answer',
}

type Props = Parameters<typeof QueueRow>[0]

function draw(over: Partial<DecisionRow> = {}, props: Partial<Props> = {}): HTMLElement {
  const host = document.createElement('ul')
  document.body.append(host)
  const root = createRoot(host)
  const r = { ...base, ...over }
  const all = { r, now: NOW, index: 0, focused: false, search: false, viewer: 'lead', roles: [], onFocus: () => {}, about: { title: 'Apply the discount code before the gift card', where: 'in the Gift cards effort' }, ...props } as unknown as Props
  act(() =>
    root.render(
      <MemoryRouter>
        <ReaderWorkspaces.Provider value={new Set(['PA'])}>
          <QueueRow {...all} />
        </ReaderWorkspaces.Provider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const part = (el: HTMLElement, id: string) => el.querySelector<HTMLElement>(`[data-testid="${id}"]`)
/** A part's words as read on a desktop: the phone's facts left out. */
const words = (el: HTMLElement | null) => {
  if (!el) return null
  const c = el.cloneNode(true) as HTMLElement
  for (const p of Array.from(c.querySelectorAll('[data-phone-only]'))) p.remove()
  // MetaLine leads each fact after the first with its dot, which the line's edge clips.
  return (c.textContent ?? '').replace(/\s+/g, ' ').trim().replace(/^· /, '')
}

describe('QueueRow (d16b A)', () => {
  it('is one link: a key in a found answer’s words stays text (BAT-309)', () => {
    const host = draw({ state: 'answered', answer: { text: 'After PA-12.' } } as Partial<DecisionRow>, { search: true })
    expect(part(host, 'search-answer')!.textContent).toContain('After PA-12.')
    expect(host.querySelectorAll('a')).toHaveLength(1)
  })

  it('says what the decision is about, in words: the ticket, then its project or effort, muted', () => {
    const el = draw()
    const about = part(el, 'row-about')
    expect(words(about)).toBe('Apply the discount code before the gift card · in the Gift cards effort')
    expect(part(el, 'row-about-where')?.textContent).toBe(' · in the Gift cards effort')
  })

  it('leaves the about line out when the decision names no ticket', () => {
    expect(part(draw({ ticket: undefined }, { about: undefined }), 'row-about')).toBeNull()
  })

  it('says who asked and when, the asker in bold, with its pictures; on a phone the urgency leads it', () => {
    const el = draw()
    const asked = part(el, 'row-asked')!
    expect(words(asked)).toBe('impl-1 asked you · just now · 4 pictures')
    expect(asked.querySelector('b')?.textContent).toBe('impl-1')
    expect(asked.querySelector('[data-phone-only] [data-level]')?.getAttribute('data-level')).toBe('high')
  })

  it('says You on a decision the viewer raised', () => {
    expect(words(part(draw({ raised_by: 'lead', addressee: 'impl-2' }), 'row-asked'))).toBe('You asked impl-2 · just now · 4 pictures')
  })

  it('puts the deadline and the tickets that wait on it at the bottom right, the key in bold', () => {
    const el = draw()
    const delay = part(el, 'row-delay')!
    expect(words(delay)).toMatch(/^escalates .+ · PA-7 waits on it$/)
    expect(delay.querySelector('b')?.textContent).toBe('PA-7')
    expect(words(part(draw({ blocks: ['PA-2', 'PA-3'], blocks_count: 2, deadline: undefined }), 'row-delay'))).toBe('PA-2 and PA-3 wait on it')
    expect(words(part(draw({ blocks: ['PA-2', 'PA-3'], blocks_count: 4, deadline: undefined }), 'row-delay'))).toBe('PA-2, PA-3 and 2 more wait on it')
    expect(words(part(draw({ blocks: [], blocks_count: 3, deadline: undefined }), 'row-delay'))).toBe('3 tickets wait on it')
  })

  it('has no delay part when nothing waits and nothing comes due, nor on a closed decision in a search', () => {
    expect(part(draw({ blocks: null, blocks_count: 0, deadline: undefined }), 'row-delay')).toBeNull()
    expect(part(draw({ state: 'answered' }, { search: true }), 'row-delay')).toBeNull()
  })

  it('names neither the kind nor the workspace, and lists no options', () => {
    const el = draw()
    const text = words(el.querySelector('li'))!
    expect(text).not.toContain('technical')
    expect(text).not.toMatch(/(^| · )PA( · |$)/)
    expect(text).not.toContain('asked by')
  })
})
