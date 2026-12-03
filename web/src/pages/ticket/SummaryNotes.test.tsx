// @vitest-environment jsdom
// The summary's description cut short (round 2, R2-69): the current view
// keeps 400 characters of the notes and marks the summary truncated when
// its notes or its evidence were cut. Notes it cut end at their last whole
// word with "…", fade, and Show more reads them whole; shorter notes are
// whole, so a summary that had only its evidence cut shows them as written.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { getSummary } from '../../api/queries'
import { SummaryPanel } from './SummaryPanel'

vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), getSummary: vi.fn(async () => ({ notes: 'The whole description.', refs: [] })) }))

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

async function notesOf(notes: string, truncated: boolean) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const cur = { summary: { version: 3, goal: 'Rows for the export', status: '', next_step: '', notes, status_evidence: [], truncated, edited: { by: 'lead', at: 0 } } } as never
  await act(async () =>
    root.render(
      <MemoryRouter>
        <SummaryPanel ticket="PA-7" cur={cur} now={0} canWrite onEdit={() => {}} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host.querySelector<HTMLElement>('[data-testid="summary-notes"]')!
}

describe('the description of a truncated summary', () => {
  it('shows notes under 400 characters as written, with no fade and no Show more: only the evidence was cut', async () => {
    vi.mocked(getSummary).mockClear()
    const row = await notesOf('Short notes, kept whole by the view.', true)
    expect(row.querySelector('[data-field="notes"]')!.textContent!.trim()).toBe('Short notes, kept whole by the view.')
    expect(row.querySelector('[data-field="notes"]')!.hasAttribute('data-cut')).toBe(false)
    expect(row.querySelector('[data-testid="more-notes"]')).toBeNull()
    expect(getSummary).not.toHaveBeenCalled()
  })

  it('ends notes the view cut at 400 characters at their last whole word with "…", and Show more reads them whole', async () => {
    vi.mocked(getSummary).mockClear()
    const cut = 'Rows for the export, '.repeat(20).slice(0, 400)
    const row = await notesOf(cut, true)
    const shown = row.querySelector('[data-field="notes"]')!
    expect(shown.textContent!.trim()).toBe(`${cut.replace(/\s*\S*$/, '')}…`)
    expect(shown.getAttribute('data-cut')).toBe('true')
    await act(async () => row.querySelector<HTMLButtonElement>('[data-testid="more-notes"]')!.click())
    expect(getSummary).toHaveBeenCalledWith('PA-7')
    expect(row.querySelector('[data-field="notes"]')!.textContent!.trim()).toBe('The whole description.')
  })
})
