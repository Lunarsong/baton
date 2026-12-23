// @vitest-environment jsdom
// useIdemKey: a key is resent only after a failure that may have stored the
// request, and, given what the request sends, only for the same content. A batch's items are keyed by
// their index (the batch's key, "#" and the index), so a retry whose items
// changed reuses no key: a reused key#i would be refused as
// idempotency_key_reused (BAT-38, review round 1).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, networkProblem } from '../api/client'
import { useIdemKey, useSubmit } from './useSubmit'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount() {
  let idem: ReturnType<typeof useIdemKey> | undefined
  function Probe() {
    idem = useIdemKey()
    return null
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Probe />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return idem!
}

const offline = () => new ApiError(networkProblem(new Error('offline')))

describe('an idempotency key for one request (useIdemKey)', () => {
  it('resends the key after a network failure for the same items, and makes a new one when the items change', () => {
    const idem = mount()
    const first = idem.get('["a","b"]')
    idem.settle(offline())
    expect(idem.get('["a","b"]')).toBe(first)
    idem.settle(offline())
    const shifted = idem.get('["b"]')
    expect(shifted).not.toBe(first)
    idem.settle(offline())
    expect(idem.get('["b"]')).toBe(shifted)
  })
  it('makes a new key after any answer from the server', () => {
    const idem = mount()
    const first = idem.get()
    idem.settle(offline())
    expect(idem.get()).toBe(first)
    idem.settle()
    expect(idem.get()).not.toBe(first)
  })
  it('keeps the key when the answer does not say whether the request was stored (ui_idem_unknown)', () => {
    const refused = (status: number, code: string) => new ApiError({ ...networkProblem(new Error('x')), status, code: code as 'internal' })
    const idem = mount()
    const first = idem.get('a')
    // The server's own outcome_unknown, and a proxy's 502 or 524 with no problem document.
    for (const e of [refused(500, 'outcome_unknown'), refused(502, 'internal'), refused(524, 'internal')]) {
      idem.settle(e)
      expect(idem.get('a')).toBe(first)
    }
    idem.settle(refused(503, 'busy'))
    expect(idem.get('a')).not.toBe(first)
  })
})

describe('a form runs once at a time (ui_submit_once)', () => {
  it('drops a second press while the first runs, and runs again once it is done or for something else', async () => {
    let run: ReturnType<typeof useSubmit<[string?]>>['run'] | undefined
    const ends: (() => void)[] = []
    const fn = vi.fn((_: string | undefined) => new Promise<void>((r) => void ends.push(r)))
    function Probe() {
      run = useSubmit<[string?]>(fn).run
      return null
    }
    const host = document.createElement('div')
    const root = createRoot(host)
    act(() => root.render(<Probe />))
    cleanup.push(() => act(() => root.unmount()))
    await act(async () => {
      void run!('a')
      void run!('a')
    })
    expect(fn).toHaveBeenCalledTimes(1)
    // Another thing asked of the same form is not the same press.
    await act(async () => void run!('b'))
    expect(fn).toHaveBeenCalledTimes(2)
    await act(async () => ends.forEach((e) => e()))
    await act(async () => void run!('a'))
    expect(fn).toHaveBeenCalledTimes(3)
    await act(async () => ends.forEach((e) => e()))
  })
})
