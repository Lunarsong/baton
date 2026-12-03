// @vitest-environment jsdom
// The context's row of thumbnails (R466): a picture in no part, before the
// summary, stays in the row once no part is folded, and shows in a context
// short enough to draw whole in its parts.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { ContextParts } from './ContextParts'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
;(globalThis as Record<string, unknown>).ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}

const pic = `![The field today](attachment:at_${'1'.padStart(26, '0')})`
const long = 'Shoppers with a card from the holiday sale write in to ask where to type its code. '.repeat(9).trim()

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function draw(body: string): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<ContextParts body={body} title="Why this is asked" H="h3" refs={[]} pictureSet="PA-D1" pictures={[]} openContext={() => {}} phone={false} />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const rowThumbs = (h: HTMLElement) => h.querySelectorAll('[data-testid="context-pictures"] [data-testid="context-thumb"]').length

describe('the context’s row of thumbnails (R466)', () => {
  it('keeps a picture that is in no part: a long context with no parts, and a short one drawn in its parts', () => {
    expect(rowThumbs(draw(`${pic}\n\n${long}`))).toBe(1)
    expect(rowThumbs(draw(`${pic}\n\n**Why now.** PA-4 waits on it.`))).toBe(1)
  })
})
