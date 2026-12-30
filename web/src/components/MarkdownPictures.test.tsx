// @vitest-environment jsdom
// Slice 4 (plan section 6; R38; ruling 34): a picture in text is drawn from
// the read's refs, its address Baton's own thumbnail path built from the
// ref's ticket and id, at most 400 pixels wide, opening the viewer; the one-
// line chip takes its place in a clamped text.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { Markdown } from './Markdown'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})

const A = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const B = 'at_01JB7K2FBBBBBBBBBBBBBBBBBB'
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

describe('Markdown with refs', () => {
  it('draws a listed picture from Baton’s thumbnail path, and opens it', () => {
    const open = vi.fn()
    const host = mount(<Markdown text={`See ![The order email](attachment:${A})`} refs={[{ id: A, ticket: 'PA-9', state: 'ready', width: 1280, height: 800 }]} onPicture={open} />)
    const img = host.querySelector('img')!
    expect(img.getAttribute('src')).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail`)
    expect(img.getAttribute('srcset')).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail 1x, /v1/tickets/PA-9/attachments/${A}/thumbnail?size=800 2x`)
    const b = host.querySelector<HTMLButtonElement>('button[data-picture]')!
    expect(b.getAttribute('aria-label')).toBe('Open the picture: The order email')
    // It opens in place (R473); its Full screen opens the host's viewer.
    act(() => b.click())
    expect(open).not.toHaveBeenCalled()
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="picture-full-screen"]')!.click())
    expect(open).toHaveBeenCalledWith(A)
  })
  it('keeps the place of a redacted picture, with who and when, and loads nothing', () => {
    const host = mount(<Markdown text={`![shot](attachment:${A})`} refs={[{ id: A, ticket: 'PA-9', state: 'redacted', redacted: { at: Date.UTC(2026, 9, 12), seq: 3, by: { kind: 'person', handle: 'lead' } as never } }]} />)
    expect(host.querySelector('img')).toBeNull()
    expect(host.textContent).toContain('Redacted')
  })
  it('draws a one-line chip in a clamped text', () => {
    const host = mount(<Markdown text={`Today: ![The order email today](attachment:${A})`} refs={[{ id: A, ticket: 'PA-9', state: 'ready', kind: 'image' }]} pictureChips compact />)
    const chip = host.querySelector<HTMLButtonElement>('button[data-picture]')!
    expect(chip.textContent).toBe('The order email today')
    expect(chip.querySelector('img')!.getAttribute('srcset')).toBeNull()
  })
  it('gives a chip its whole caption as hover text, a picture that cannot show included', () => {
    const host = mount(<Markdown text={`![The order email after the change](attachment:${A}) ![The receipt after the change](attachment:${B})`} refs={[{ id: A, ticket: 'PA-9', state: 'ready', kind: 'image' }, { id: B, ticket: 'PA-9', state: 'pending' }]} pictureChips />)
    expect(host.querySelector('button[data-picture]')!.getAttribute('title')).toBe('The order email after the change')
    const off = host.querySelector<HTMLElement>('span[role="img"]')!
    expect(off.title).toBe('The receipt after the change: On its way')
    expect(off.querySelector('span')!.textContent).toBe('The receipt after the change: On its way')
  })
  it('loads nothing for an image its read does not list', () => {
    const host = mount(<Markdown text={`![x](attachment:${B}) ![y](https://cdn.example.org/y.png)`} refs={[{ id: A, ticket: 'PA-9', state: 'ready' }]} />)
    expect(host.querySelectorAll('img')).toHaveLength(0)
    expect(host.textContent).toContain(`![x](attachment:${B})`)
  })
})
