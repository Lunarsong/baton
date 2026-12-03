// @vitest-environment jsdom
// The board's saved views as board-3.html draws them (BAT-104): the closed
// View select says "View: <name>" while its list keeps the names, and a
// phone shows the view and how many filters it keeps on one line.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { View, ViewPart } from '../../lib/views'
import { PhoneViewLine, ViewSelect } from './SavedViews'
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(el: React.ReactNode): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const stuck: View = { id: 'v_1', owner: 'pat', name: 'Stuck work', filter: { q: 'cart' }, version: 1 }
const parts: ViewPart[] = [
  { key: 'q', words: 'Words: cart' },
  { key: 'flag', words: 'Flag: stale' },
  { key: 'since', words: 'Changed since: yesterday 17:00' },
  { key: 'lanes', words: 'Lanes: holder' },
] as ViewPart[]

describe('the View select', () => {
  it('says "View:" and the view picked, closed, and keeps the bare names in its list', () => {
    const host = mount(<ViewSelect views={[stuck]} picked={stuck} changed me="pat" wsName="Project A" onPick={() => {}} />)
    expect(host.querySelector('[data-testid="board-view-name"]')?.textContent).toBe('View: Stuck work · changed')
    const select = host.querySelector<HTMLSelectElement>('[data-testid="board-view"]')!
    expect(select.selectedOptions[0]?.textContent).toBe('Stuck work · changed')
  })

  it('says "View: Everything" with no view picked, as board-3.html', () => {
    const host = mount(<ViewSelect views={[stuck]} me="pat" changed={false} wsName="Project A" onPick={() => {}} />)
    expect(host.querySelector('[data-testid="board-view-name"]')?.textContent).toBe('View: Everything')
  })
})

describe("a phone's saved view line", () => {
  it('names the view, changed, and counts its filters, not its lanes', () => {
    const host = mount(<PhoneViewLine parts={parts} picked={stuck} changed onOpen={() => {}} />)
    expect(host.querySelector('[data-testid="board-view-line"]')?.textContent).toBe('Stuck work, changed · 3 filters')
  })

  it('draws nothing with no view picked', () => {
    const host = mount(<PhoneViewLine parts={parts} changed={false} onOpen={() => {}} />)
    expect(host.querySelector('[data-testid="board-view-line"]')).toBeNull()
  })
})
