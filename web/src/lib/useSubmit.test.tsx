// @vitest-environment jsdom
// useIdemKey: a key is resent only after a network failure, and, given what
// the request sends, only for the same content. A batch's items are keyed by
// their index (the batch's key, "#" and the index), so a retry whose items
// changed reuses no key: a reused key#i would be refused as
// idempotency_key_reused (BAT-38, review round 1).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { ApiError, networkProblem } from '../api/client'
import { useIdemKey } from './useSubmit'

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
})
