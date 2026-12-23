// @vitest-environment jsdom
// The Dashboard's unread section (R225): a busy server left Check unread. Its
// line is the kit's warning notice, the warning icon in a solid frame, its
// words in the page's own weight, and Retry a button, not a link; so beside
// an empty section's dashed, muted line it never reads as empty.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { NeedsSection } from '../../api/types'
import { leavingSignal } from '../../lib/longRead'
import { AUTO_READS, type CheckPartSection, UnreadSection, useAutoRead, useCheckPartReads } from './Unread'

let host: HTMLDivElement | undefined
afterEach(() => {
  host?.remove()
  host = undefined
})

function render(onRetry: () => void) {
  host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<UnreadSection nameId="needs-check-name" name="Check" mark={<i />} busy={false} onRetry={onRetry} />))
  return host
}

describe('an unread section (ui_needs_unread_warning; R225)', () => {
  it('reads as a warning with Retry a button, not as an empty section', () => {
    const onRetry = vi.fn()
    const el = render(onRetry)
    const notice = el.querySelector('[data-testid="needs-unread"]')
    expect(notice?.getAttribute('data-tone')).toBe('warning')
    expect(notice?.querySelector('svg')).not.toBeNull()
    expect(notice?.textContent).toBe('Check Not read in time: the server is busy.Retry')
    expect(el.querySelector('#needs-check-name')?.textContent).toBe('Check')
    const retry = el.querySelector<HTMLButtonElement>('[data-testid="needs-retry"]')
    expect(retry?.getAttribute('data-variant')).not.toBe('link')
    act(() => retry?.click())
    expect(onRetry).toHaveBeenCalledOnce()
  })
})

// The automatic reads (R225): a section a busy server left out shows as
// loading and is read again alone, after 2 s, 5 s and 15 s; only once those
// reads failed too does it show the warning with Retry.
function Probe({ unread, read }: { unread: boolean; read: () => Promise<boolean> }) {
  return <i data-testid="state">{useAutoRead(unread, read)}</i>
}

describe('automatic reads of an unread section (ui_needs_unread_auto_read; R225)', () => {
  afterEach(() => vi.useRealTimers())
  function mount(unread: boolean, read: () => Promise<boolean>) {
    vi.useFakeTimers()
    host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<Probe unread={unread} read={read} />))
    const state = () => host?.querySelector('[data-testid="state"]')?.textContent
    return { root, state }
  }
  const pass = async (ms: number) => {
    await act(async () => {
      await vi.advanceTimersByTimeAsync(ms)
    })
  }

  it('reads the section again after 2 s, 5 s and 15 s, loading meanwhile, and shows the warning only once all three failed', async () => {
    expect(AUTO_READS).toEqual([2_000, 5_000, 15_000])
    const read = vi.fn(async () => false)
    const { state } = mount(true, read)
    expect(state()).toBe('reading')
    await pass(1_999)
    expect(read).not.toHaveBeenCalled()
    await pass(1)
    expect(read).toHaveBeenCalledTimes(1)
    await pass(4_999)
    expect(read).toHaveBeenCalledTimes(1)
    await pass(1)
    expect(read).toHaveBeenCalledTimes(2)
    expect(state()).toBe('reading')
    await pass(15_000)
    expect(read).toHaveBeenCalledTimes(3)
    expect(state()).toBe('failed')
    await pass(60_000)
    expect(read).toHaveBeenCalledTimes(3)
  })

  it('counts a read that throws as failed, and stops once one reads the section', async () => {
    const read = vi.fn<() => Promise<boolean>>().mockRejectedValueOnce(new Error('busy')).mockResolvedValue(true)
    const { state } = mount(true, read)
    await pass(7_000)
    expect(read).toHaveBeenCalledTimes(2)
    await pass(60_000)
    expect(read).toHaveBeenCalledTimes(2)
    expect(state()).toBe('reading')
  })

  it('a page read that reads the section ends the reads, and one that leaves it out again starts them afresh', async () => {
    const read = vi.fn(async () => false)
    const { root, state } = mount(true, read)
    await pass(2_000)
    expect(read).toHaveBeenCalledTimes(1)
    act(() => root.render(<Probe unread={false} read={read} />))
    await pass(60_000)
    expect(read).toHaveBeenCalledTimes(1)
    act(() => root.render(<Probe unread read={read} />))
    expect(state()).toBe('reading')
    await pass(2_000)
    expect(read).toHaveBeenCalledTimes(2)
  })

  it('a page read that still leaves the section out goes on with the reads as they stand', async () => {
    const read = vi.fn(async () => false)
    const later = vi.fn(async () => false)
    const { root } = mount(true, read)
    await pass(2_000)
    act(() => root.render(<Probe unread read={later} />))
    // Not afresh (a read 2 s on), but the second read, 5 s after the first.
    await pass(4_999)
    expect(later).not.toHaveBeenCalled()
    await pass(1)
    expect(read).toHaveBeenCalledTimes(1)
    expect(later).toHaveBeenCalledTimes(1)
  })

  it('ends the reads 75 s after the section was left unread, a read still running, and shows the warning: a read of 30 s that waited as long for its turn arrives first', async () => {
    // A busy server's read that runs on (call()'s own retries, a slow answer).
    const read = vi.fn(() => new Promise<boolean>(() => {}))
    const { state } = mount(true, read)
    await pass(74_999)
    expect(state()).toBe('reading')
    await pass(1)
    expect(state()).toBe('failed')
    expect(read).toHaveBeenCalledTimes(1)
  })

  it('reads no more once the reads ended, though a read still running fails after', async () => {
    let refuse: (e: Error) => void = () => {}
    const read = vi.fn(() => new Promise<boolean>((_, r) => (refuse = r)))
    const { state } = mount(true, read)
    await pass(75_000)
    await act(async () => refuse(new Error('busy')))
    await pass(60_000)
    expect(read).toHaveBeenCalledTimes(1)
    expect(state()).toBe('failed')
  })

  // Check and FYI are one part on the server: one chain reads them, Check
  // first, FYI only once Check's read came back.
  function PartProbe({ unread, read }: { unread: string[]; read: (s: CheckPartSection) => Promise<NeedsSection | undefined> }) {
    const { state, again } = useCheckPartReads(new Set(unread), read)
    return <i data-testid="state">{`${state} ${Object.keys(again).sort().join(',')}`}</i>
  }
  function mountPart(unread: string[], read: (s: CheckPartSection) => Promise<NeedsSection | undefined>) {
    vi.useFakeTimers()
    host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<PartProbe unread={unread} read={read} />))
    return { root, state: () => host?.querySelector('[data-testid="state"]')?.textContent }
  }
  const secOf = (section: CheckPartSection): NeedsSection => ({ section, count: 1, more: 0, checks: [] })

  it('reads Check and FYI by one chain: a busy server is read once a round, Check alone, never FYI', async () => {
    const read = vi.fn(async (_: CheckPartSection): Promise<NeedsSection | undefined> => {
      throw new Error('busy')
    })
    const { state } = mountPart(['check', 'fyi'], read)
    expect(state()).toBe('reading ')
    await pass(22_000)
    expect(read.mock.calls.map((c) => c[0])).toEqual(['check', 'check', 'check'])
    expect(state()).toBe('failed ')
  })

  it('keeps a section a round read, and reads only what is still unread the next round', async () => {
    const read = vi
      .fn(async (s: CheckPartSection) => secOf(s))
      .mockImplementationOnce(async (s) => secOf(s))
      .mockImplementationOnce(async () => {
        throw new Error('busy')
      })
    const { state } = mountPart(['check', 'fyi'], read)
    await pass(2_000)
    expect(read.mock.calls.map((c) => c[0])).toEqual(['check', 'fyi'])
    expect(state()).toBe('reading check')
    await pass(5_000)
    expect(read.mock.calls.map((c) => c[0])).toEqual(['check', 'fyi', 'fyi'])
    expect(state()).toBe('reading check,fyi')
    await pass(60_000)
    expect(read).toHaveBeenCalledTimes(3)
  })

  it('drops what a read brings back after a page read read the part, so the next busy spell shows as loading, not those rows', async () => {
    let answer: (s: NeedsSection | undefined) => void = () => {}
    const read = vi.fn((_: CheckPartSection) => new Promise<NeedsSection | undefined>((r) => (answer = r)))
    const { root, state } = mountPart(['check', 'fyi'], read)
    await pass(2_000)
    act(() => root.render(<PartProbe unread={[]} read={read} />))
    await act(async () => answer(secOf('check')))
    act(() => root.render(<PartProbe unread={['check', 'fyi']} read={read} />))
    expect(state()).toBe('reading ')
    expect(read.mock.calls.map((c) => c[0])).toEqual(['check'])
    await pass(2_000)
    expect(read.mock.calls.map((c) => c[0])).toEqual(['check', 'check'])
  })

  // Each may hold the server, and its reader's one turn at a long read, for half a minute.
  it('stops a read still running once its page is left, Check’s and FYI’s after it, and lets one run on past the warning: its rows show late', async () => {
    const signals: (AbortSignal | undefined)[] = []
    let answer: (s: NeedsSection | undefined) => void = () => {}
    const read = (_: CheckPartSection) => {
      signals.push(leavingSignal())
      return new Promise<NeedsSection | undefined>((r) => (answer = r))
    }
    const { root } = mountPart(['check', 'fyi'], read)
    await pass(2_000)
    await act(async () => answer(secOf('check')))
    expect(signals.map((x) => x?.aborted)).toEqual([false, false])
    act(() => root.unmount())
    expect(signals.map((x) => x?.aborted)).toEqual([true, true])
    host?.remove()
    signals.length = 0
    const { state } = mountPart(['check'], read)
    await pass(75_000)
    expect(state()).toBe('failed ')
    expect(signals.map((x) => x?.aborted)).toEqual([false])
    await act(async () => answer(secOf('check')))
    expect(state()).toBe('reading check') // read: no warning
  })
})
