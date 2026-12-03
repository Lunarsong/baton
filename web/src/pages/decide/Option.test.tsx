// @vitest-environment jsdom
// Slice 4 (plan sections 4 and 6; R53, R64, R133): an option's pictures sit
// under its words, outside the label that chooses; a picture opens the
// viewer and never chooses (ui_picture_never_answers).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Picture } from '../../ui/Thumbnail'
import { OptionCard } from './Option'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const pic = (i: number): Picture => ({ key: `option-B-${i}`, id: `at_${i}`, ticket: 'PA-21', src: `/v1/tickets/PA-21/attachments/at_${i}/thumbnail`, alt: `B ${i}`, caption: ['On a desktop', 'On a phone'][i], state: 'ready' })

describe('OptionCard (ui_picture_never_answers)', () => {
  it('opens the viewer from a picture and never chooses the option', () => {
    const pick = vi.fn()
    const open = vi.fn()
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<OptionCard o={{ key: 'B', label: 'In the order summary' }} n={2} name="o" chosen={false} recommended={false} onPick={pick} pictures={[pic(0), pic(1)]} onOpen={open} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const label = host.querySelector('label')!
    // The pictures are outside the label that chooses.
    expect(label.querySelector('[data-strip]')).toBeNull()
    const shots = host.querySelectorAll<HTMLButtonElement>('[data-strip] button')
    expect(shots).toHaveLength(2)
    act(() => shots[1].click())
    expect(open).toHaveBeenCalledWith(1)
    expect(pick).not.toHaveBeenCalled()
    expect(host.querySelector<HTMLInputElement>('input[type=radio]')!.checked).toBe(false)
    // The words choose.
    act(() => label.click())
    expect(pick).toHaveBeenCalledTimes(1)
  })
  it('draws no line under an option with no pictures and no look', () => {
    const host = document.createElement('div')
    const root = createRoot(host)
    act(() => root.render(<OptionCard o={{ key: 'A', label: 'One page' }} n={1} name="o" chosen={false} recommended={false} onPick={() => {}} pictures={[]} onOpen={() => {}} />))
    expect(host.querySelector('[data-testid="option-card"]')).toBeNull()
    act(() => root.unmount())
  })
})
