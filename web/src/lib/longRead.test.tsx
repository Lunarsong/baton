// @vitest-environment jsdom
// What a page and its slow read know of each other (lib/longRead.ts): the
// words of a page with nothing to show, and the read of a page that is left.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { clearCache, useApi } from '../api/useApi'
import { Skeleton } from '../ui/Skeleton'
import { askingAgain, leavingSignal, STILL_READING } from './longRead'
import { allPages } from './pages'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let host: HTMLElement
let root: Root
beforeEach(() => {
  vi.useFakeTimers()
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  clearCache()
  vi.useRealTimers()
})
const show = (ui: React.ReactNode) => act(async () => root.render(ui))
const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))
const text = () => host.textContent ?? ''

describe('a page with nothing to show while a busy server is asked again (ui_still_reading)', () => {
  it('says once that it is still reading, from the busy answer to the read’s end', async () => {
    await show(
      <>
        <Skeleton kind="rows" what="Loading what waits on you" />
        <Skeleton kind="rows" what="Loading the board" />
      </>,
    )
    await pass(5_000)
    expect(text()).not.toContain(STILL_READING)
    let ended = () => {}
    act(() => (ended = askingAgain()))
    expect(text().split(STILL_READING)).toHaveLength(2)
    expect(host.querySelector('[role=status]')?.textContent).toContain(STILL_READING)
    act(() => ended())
    expect(text()).not.toContain(STILL_READING)
  })
  it('not on a page that only began to load while another read is slow', async () => {
    let ended = () => {}
    act(() => (ended = askingAgain()))
    await show(<Skeleton kind="rows" what="Loading the board" />)
    await pass(3_999)
    expect(text()).not.toContain(STILL_READING)
    await pass(1)
    expect(text()).toContain(STILL_READING)
    act(() => ended())
  })
})

/** Reads as call() does one it has asked for again: it goes on for ms, unless its page is left. */
function slow(ms: number, answer: string, log: string[]) {
  return () => {
    const left = leavingSignal()
    return new Promise<string>((resolve, reject) => {
      log.push('read')
      const t = setTimeout(() => {
        log.push('read whole')
        resolve(answer)
      }, ms)
      left?.addEventListener('abort', () => {
        clearTimeout(t)
        log.push('stopped')
        reject(new DOMException('The read was stopped.', 'AbortError'))
      })
    })
  }
}
function Shows({ k, read }: { k: string; read: () => Promise<string> }) {
  const r = useApi(k, read)
  return <i>{r.error ? 'error' : (r.data ?? 'loading')}</i>
}

describe('a read whose page is left (ui_leave_stops_read)', () => {
  it('is stopped once no component shows it', async () => {
    const log: string[] = []
    await show(<Shows k="a" read={slow(10_000, 'A', log)} />)
    await pass(2_000)
    await show(<p />)
    await pass(1)
    expect(log).toEqual(['read', 'stopped'])
  })
  it('shows no error where it was stopped: the page that shows it next reads it again', async () => {
    const log: string[] = []
    await show(<Shows k="a" read={slow(10_000, 'A', log)} />)
    await pass(2_000)
    await show(<p />)
    await pass(1)
    await show(<Shows k="a" read={slow(10_000, 'A', log)} />)
    expect(text()).toBe('loading')
    await pass(10_000)
    expect(text()).toBe('A')
    expect(log).toEqual(['read', 'stopped', 'read', 'read whole'])
  })
  it('keeps what it had read before, and shows it while it is read again', async () => {
    const log: string[] = []
    await show(<Shows k="a" read={slow(0, 'A', log)} />)
    await pass(1)
    await show(<p />)
    await show(<Shows k="a" read={slow(10_000, 'A2', log)} />)
    await pass(1_000)
    await show(<p />)
    await pass(1)
    expect(log.at(-1)).toBe('stopped')
    await show(<Shows k="a" read={slow(10_000, 'A2', log)} />)
    expect(text()).toBe('A')
    await pass(10_000)
    expect(text()).toBe('A2')
  })
  it('goes on where the next page shows the same read, or another component still does', async () => {
    const log: string[] = []
    const read = slow(10_000, 'A', log)
    await show(<Shows key="1" k="a" read={read} />)
    await pass(2_000)
    await show(<Shows key="2" k="a" read={read} />)
    await pass(8_000)
    expect(text()).toBe('A')
    expect(log).toEqual(['read', 'read whole'])
  })
  it('is read again when its page is shown again before it has stopped', async () => {
    const log: string[] = []
    // A first try runs on when its page is left, then ends as stopped.
    const read = () => {
      const left = leavingSignal()
      log.push('read')
      return new Promise<string>((resolve, reject) => setTimeout(() => (left?.aborted ? reject(new DOMException('The read was stopped.', 'AbortError')) : resolve('A')), 5_000))
    }
    await show(<Shows k="a" read={read} />)
    await pass(1_000)
    await show(<p />)
    await pass(1)
    await show(<Shows k="a" read={read} />)
    await pass(4_000)
    expect(text()).toBe('loading')
    await pass(5_000)
    expect(text()).toBe('A')
    expect(log).toEqual(['read', 'read'])
  })
  it('stops a list between its pages: each page after the first knows the page it is for', async () => {
    const had: boolean[] = []
    function List() {
      const r = useApi('list', () =>
        allPages(async (cursor?: string) => {
          had.push(!!leavingSignal())
          await new Promise((ok) => setTimeout(ok, 10))
          return { rows: [cursor ?? 'first'], next_cursor: cursor ? undefined : 'second' }
        }, 'rows'),
      )
      return <i>{(r.data?.rows ?? []).join(' ')}</i>
    }
    await show(<List />)
    await pass(50)
    expect(text()).toBe('first second')
    expect(had).toEqual([true, true])
  })
})
