// @vitest-environment jsdom
// The stream's hold on news (R175, review 40a F3): it is asked once for each
// rise in the count. When the count falls without reaching 0 (the page's
// reload already holds some of the news), the hold falls with it, so a later
// rise back to the old count is asked again and the news loads when nothing
// would move under the reader.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { Stream, type StreamProps } from './Stream'

const reads = vi.fn()
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: async () => {
      reads()
      return { entries: [], refs: [], total: 0 }
    },
  }
})
// Whether nothing would move under the reader: the test says.
const still = { now: false }
vi.mock('../../lib/atOnce', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useAtOnce: () => () => still.now }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let host: HTMLDivElement | undefined
afterEach(() => {
  host?.remove()
  host = undefined
  reads.mockReset()
  still.now = false
})

const flush = async () => {
  await act(async () => {
    for (let i = 0; i < 5; i++) await Promise.resolve()
  })
}

/** The ticket page's part: the count it passes, which showing the news sets to 0. */
const page: { set?: (n: number) => void } = {}
function Page(p: Omit<StreamProps, 'newCount'>) {
  const [n, setN] = useState(0)
  page.set = setN
  return (
    <Stream
      {...p}
      newCount={n}
      onShownNew={() => {
        p.onShownNew()
        setN(0)
      }}
    />
  )
}

it('a count that falls but not to 0 lowers the hold, so a rise back to it loads the news', async () => {
  host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const onShownNew = vi.fn()
  const noop = () => {}
  act(() =>
    root.render(
      <MemoryRouter>
        <Page ticket="PA-1" canWrite={false} phone={false} changed={[]} onShownNew={onShownNew} onReply={noop} onCorrect={noop} onMenu={noop} />
      </MemoryRouter>,
    ),
  )
  await flush()
  const count = async (n: number) => {
    act(() => page.set!(n))
    await flush()
  }
  expect(reads).toHaveBeenCalledTimes(1)
  // Two arrive while the reader is moving: held.
  await count(2)
  expect(onShownNew).not.toHaveBeenCalled()
  // The page's reload held one of them: the count falls to 1, not 0. A fall
  // brings no news, so the one held stays held though the reader is still.
  still.now = true
  await count(1)
  expect(onShownNew).not.toHaveBeenCalled()
  // The count rises back to 2: asked again, and the news loads.
  await count(2)
  expect(onShownNew).toHaveBeenCalledTimes(1)
  expect(reads).toHaveBeenCalledTimes(2)
  act(() => root.unmount())
})
