// @vitest-environment jsdom
// Review q-04: a Select's hint and error are tied to it for screen readers,
// as a TextField's are, after any description the caller names.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { Select } from './Select'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(el: React.ReactNode) {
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

const described = (host: HTMLElement) =>
  (host.querySelector('select')!.getAttribute('aria-describedby') ?? '')
    .split(' ')
    .filter(Boolean)
    .map((id) => host.ownerDocument.getElementById(id)?.textContent)

describe('Select', () => {
  it('names its hint and its error in aria-describedby, and marks itself invalid', () => {
    const host = mount(<Select label="Addressed to" options={['lead']} hint="Who answers it." error="Choose who answers." />)
    expect(described(host)).toEqual(['Who answers it.', 'Choose who answers.'])
    expect(host.querySelector('select')!.getAttribute('aria-invalid')).toBe('true')
  })

  it('keeps a description the caller names, first', () => {
    const host = mount(
      <>
        <p id="outside">Read this first.</p>
        <Select label="Kind" options={['scope']} hint="Only humans may answer scope." aria-describedby="outside" />
      </>,
    )
    expect(described(host)).toEqual(['Read this first.', 'Only humans may answer scope.'])
  })

  it('describes nothing when it has no hint or error', () => {
    const host = mount(<Select label="Kind" options={['scope']} />)
    expect(host.querySelector('select')!.hasAttribute('aria-describedby')).toBe(false)
  })
})
