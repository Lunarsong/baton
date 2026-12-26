// @vitest-environment jsdom
// A project's brief, first and folded (R468, bat7 C): the goal, the no-gos
// one per line and done when, the rest behind Show the whole brief, opened in
// place; notes the current view cut are read whole, and until they are the
// brief says where it was cut (BAT-210). The summary under it in Shaping and
// Plan review leaves out its Goal: the brief's Idea says it.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { getSummary } from '../../api/queries'
import { briefNotes } from '../../lib/arcBrief'
import { ArcBrief, ArcSummary } from './ArcPage'

vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), getSummary: vi.fn() }))
// The arc's design documents, as doc.list reads them; none unless a test adds some.
const design = vi.hoisted(() => ({ docs: [] as { key: string }[] }))
vi.mock('./ArcDesignRow', async () => {
  const { createElement } = await import('react')
  return {
    useArcDocs: () => ({ data: { docs: design.docs }, loading: false }),
    ArcDesignRow: () => (design.docs.length ? createElement('div', { 'data-testid': 'arc-design-row' }, createElement('dt', null, 'Design'), createElement('dd', null, design.docs[0].key)) : null),
  }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const notes = briefNotes({
  needs: 'A card for 10.00 to 200.00, sent by email.',
  doneWhen: 'A shopper pays part of an order with a card.',
  niceToHaves: 'A card design picker.',
  size: 'A week or two',
})
const ticket = (key: string, noGos: unknown = ['No cards that never expire', 'No cash for a card’s balance']) => ({ key, created_by: { kind: 'person', handle: 'lead' }, fields: { no_gos: noGos } }) as never
const summary = (over: Record<string, unknown> = {}) => ({ goal: 'Shoppers can buy a gift card.', status: '', next_step: '', notes, version: 3, status_evidence: [], ...over }) as never

async function draw(ui: ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  await act(async () => createRoot(host).render(<MemoryRouter>{ui}</MemoryRouter>))
  return host
}
const heads = (host: HTMLElement) => [...host.querySelectorAll('dt')].map((d) => d.textContent)
const button = (host: HTMLElement, name: RegExp) => [...host.querySelectorAll('button')].find((b) => name.test(b.textContent ?? ''))

describe('the folded brief', () => {
  it('from Building on links to what was built, before the Design row', async () => {
    design.docs = [{ key: 'PA-DOC-1' }]
    try {
      const host = await draw(<ArcBrief t={ticket('PA-1')} summary={summary()} design="PA" />)
      expect(heads(host).slice(-2)).toEqual(['Built', 'Design'])
      expect(heads(await draw(<ArcBrief t={ticket('PA-1')} summary={summary()} design="PA" built={false} />))).not.toContain('Built')
      expect(host.querySelector('[data-testid="arc-built-row"] a')?.getAttribute('href')).toBe('/w/PA/progress?arc=PA-1')
      expect(heads(await draw(<ArcBrief t={ticket('PA-1')} summary={summary()} />))).not.toContain('Built')
    } finally {
      design.docs = []
    }
  })
  it('shows the goal first, the no-gos one per line and done when; Show the whole brief opens the rest in place', async () => {
    const host = await draw(<ArcBrief t={ticket('PA-1')} summary={summary()} />)
    expect(heads(host)).toEqual(['Idea', 'No-gos', 'Done when'])
    expect([...host.querySelectorAll('li')].map((l) => l.textContent)).toEqual(['No cards that never expire', 'No cash for a card’s balance'])
    expect(host.textContent).not.toContain('A card for 10.00')
    const more = button(host, /Show the whole brief/)!
    expect(more.getAttribute('aria-expanded')).toBe('false')
    expect(host.querySelector('[data-testid="arc-brief-fold"]')?.textContent).toContain('Needs, nice-to-haves and rough size')
    await act(async () => more.click())
    expect(heads(host)).toEqual(['Idea', 'No-gos', 'Done when', 'Needs', 'Nice-to-haves', 'Rough size'])
    expect(button(host, /Fold the brief/)?.getAttribute('aria-expanded')).toBe('true')
    expect(getSummary).not.toHaveBeenCalled()
  })

  it('reads no-gos stored as lines, and has no fold when nothing is folded away', async () => {
    const host = await draw(<ArcBrief t={ticket('PA-2', 'No cards that never expire\nNo cash')} summary={summary({ notes: briefNotes({ doneWhen: 'Paid.' }) })} />)
    expect(host.querySelectorAll('li')).toHaveLength(2)
    expect(button(host, /Show the whole brief/)).toBeUndefined()
  })

  it('reads cut notes whole, and says cut here · Read it whole until it has', async () => {
    // Cut as the current view cuts: 400 characters, here inside Done when.
    const cut = notes.slice(0, notes.indexOf('with a card.')).padEnd(400, '.')
    vi.mocked(getSummary).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ ...(summary() as object), refs: [] } as never)
    const host = await draw(<ArcBrief t={ticket('PA-3')} summary={summary({ notes: cut, truncated: true })} />)
    await vi.waitFor(() => expect(getSummary).toHaveBeenCalledWith('PA-3'))
    const doneWhen = () => [...host.querySelectorAll('dl > div')].find((d) => d.querySelector('dt')?.textContent === 'Done when')
    await vi.waitFor(() => expect(doneWhen()?.textContent).toContain('cut here · Read it whole'))
    await act(async () => button(host, /Read it whole/)!.click())
    await vi.waitFor(() => expect(host.textContent).toContain('A week or two'))
    expect(host.textContent).not.toContain('cut here')
    expect(doneWhen()?.textContent).toBe('Done whenA shopper pays part of an order with a card.')
    expect(getSummary).toHaveBeenCalledTimes(2)
  })

  it('says nothing was cut, and reads nothing more, when only the evidence was cut', async () => {
    vi.mocked(getSummary).mockClear()
    const host = await draw(<ArcBrief t={ticket('PA-4')} summary={summary({ truncated: true })} />)
    expect(host.querySelector('[data-testid="arc-brief-cut"]')).toBeNull()
    expect(getSummary).not.toHaveBeenCalled()
  })
})

describe('the summary under the brief', () => {
  it('leaves out its Goal row', async () => {
    const host = await draw(<ArcSummary ws="PA" arc="PA-8" summary={summary({ status: 'Plan submitted.' })} now={0} />)
    expect(heads(host)).toEqual(['Status'])
  })

  it('in Plan review is one quiet line while nothing is written and the project has no design documents; with one, its panel keeps the Design row; in Shaping it keeps its panel', async () => {
    const host = await draw(<ArcSummary ws="PA" arc="PA-8" summary={summary()} now={0} phase="plan-review" />)
    const line = host.querySelector('[data-testid="arc-summary"]')!
    expect([line.tagName, line.textContent]).toEqual(['P', 'No summary written yet.'])
    expect(host.querySelectorAll('h2, h3, dl')).toHaveLength(0)
    const shaping = (await draw(<ArcSummary ws="PA" arc="PA-8" summary={summary()} now={0} phase="shaping" />)).querySelector('[data-testid="arc-summary"]')!
    expect([shaping.tagName, shaping.textContent]).toEqual(['SECTION', 'No summary written yet.'])
    design.docs = [{ key: 'PA-DOC-1' }]
    try {
      const withDoc = await draw(<ArcSummary ws="PA" arc="PA-8" summary={summary()} now={0} phase="plan-review" />)
      expect(heads(withDoc)).toEqual(['Design'])
      expect(withDoc.querySelector('[data-testid="arc-summary"]')!.textContent).toContain('No summary written yet.')
    } finally {
      design.docs = []
    }
  })
})
