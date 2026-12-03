// @vitest-environment jsdom
// BAT-163 (the owner's choice C): the board's one Not moved line, only when
// there are any; its hover text and name say what it is; Show opens the
// list and each row opens its ticket in place.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { NotMovedRow } from '../../lib/notMoved'
import { NotMovedLine } from './NotMovedLine'

let host: HTMLDivElement

beforeAll(() => {
  ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

afterEach(() => host?.remove())

const rows: NotMovedRow[] = [
  { key: 'PA-9', title: 'Plan the refund flow', why: "plan-1 worked on this but hasn't moved it out of ready", move: 'Move it to in-progress' },
  { key: 'PA-13', title: 'Check the gift-card balance', why: 'impl-2 handed it off a day ago and nobody picked it up', move: 'Pick it up, or ask a person who should' },
]

function draw(r: NotMovedRow[], phone = false, onOpen: (key: string) => void = () => {}): HTMLElement {
  host = document.createElement('div')
  document.body.append(host)
  act(() => {
    createRoot(host).render(
      <MemoryRouter>
        <NotMovedLine rows={r} phone={phone} onOpen={onOpen} />
      </MemoryRouter>,
    )
  })
  return host
}

const show = (h: HTMLElement) => h.querySelector<HTMLButtonElement>('[data-testid="board-not-moved-show"]')!

/** The button's name as the accessibility tree has it: its words, leaving out what is hidden from it. */
function nameOf(b: HTMLElement): string {
  return Array.from(b.querySelectorAll('span'))
    .filter((el) => el.getAttribute('aria-hidden') !== 'true' && el.className.includes('sr-only'))
    .map((el) => el.textContent)
    .join(' ')
}

describe('the board says Not moved in one line (BAT-163)', () => {
  it('draws nothing when no ticket is Not moved', () => {
    expect(draw([]).querySelector('[data-testid="board-not-moved"]')).toBeNull()
  })

  it('counts the tickets, says what it is in its hover text, and names Show by what it shows', () => {
    const h = draw(rows)
    const line = h.querySelector('[data-testid="board-not-moved"]')!
    expect(line.querySelector('[data-testid="board-not-moved-words"]')?.textContent).toBe("2 tickets haven't moved")
    expect(line.getAttribute('title')).toBe('Not moved: 2 tickets an agent worked on, held or handed off, that nobody has moved since. Show lists each with the move it needs.')
    expect(nameOf(show(h))).toContain("Show the 2 tickets that haven't moved")
    expect(show(h).getAttribute('aria-expanded')).toBe('false')
  })

  it('says it shorter on a phone', () => {
    expect(draw(rows, true).querySelector('[data-testid="board-not-moved-words"]')?.textContent).toBe("2 haven't moved")
  })

  it('opens the list: each row its key and title, why, naming the agent, and the move; a row opens its ticket in place', () => {
    const opened = vi.fn()
    const h = draw(rows, false, opened)
    act(() => show(h).click())
    expect(show(h).getAttribute('aria-expanded')).toBe('true')
    const panel = h.querySelector('[data-testid="board-not-moved-show-panel"]')!
    expect(panel.getAttribute('aria-label')).toBe("2 tickets haven't moved")
    const list = Array.from(panel.querySelectorAll<HTMLAnchorElement>('[data-testid="board-not-moved-row"]'))
    expect(list.map((a) => a.getAttribute('href'))).toEqual(['/t/PA-9', '/t/PA-13'])
    expect(list[0].textContent).toBe("PA-9 Plan the refund flowplan-1 worked on this but hasn't moved it out of readyMove it to in-progress →")
    expect(list[1].textContent).toContain('impl-2 handed it off a day ago and nobody picked it up')
    act(() => list[1].click())
    expect(opened).toHaveBeenCalledWith('PA-13')
    expect(show(h).getAttribute('aria-expanded')).toBe('false')
  })
})
