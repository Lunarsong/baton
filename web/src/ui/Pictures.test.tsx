// @vitest-environment jsdom
// Slice 4's kit parts (plan section 6): Thumbnail, PictureStrip, ImageViewer,
// ImageCompare, UploadChip, Reorder and Diff.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { lineChanges } from '../lib/diff'
import { Diff, diffRows } from './Diff'
import { ImageCompare, sliderKey } from './ImageCompare'
import { ImageViewer } from './ImageViewer'
import { PictureStrip, stripLayout } from './PictureStrip'
import { moveText, Reorder } from './Reorder'
import { Thumbnail, type Picture } from './Thumbnail'
import { UploadChip } from './UploadChip'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

// jsdom has no matchMedia: every query reads as a desktop's.
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})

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

function pic(i: number, over: Partial<Picture> = {}): Picture {
  return { key: `at_${i}`, id: `at_${i}`, ticket: 'PA-9', src: `/v1/tickets/PA-9/attachments/at_${i}/thumbnail`, href: `/v1/tickets/PA-9/attachments/at_${i}/content`, alt: `Picture ${i}`, caption: `View ${i}`, state: 'ready', ...over }
}

describe('Thumbnail', () => {
  it('is a button that opens the viewer, its picture from Baton’s origin, and never reaches a label around it', () => {
    const open = vi.fn()
    const chose = vi.fn()
    const host = mount(
      <label onClick={chose}>
        <input type="radio" name="o" />
        <Thumbnail picture={pic(1)} onOpen={open} />
      </label>,
    )
    const b = host.querySelector('button')!
    expect(b.getAttribute('aria-label')).toBe('Open the picture: Picture 1')
    expect(host.querySelector('img')!.getAttribute('src')).toBe('/v1/tickets/PA-9/attachments/at_1/thumbnail')
    act(() => b.click())
    expect(open).toHaveBeenCalledTimes(1)
    expect(chose).not.toHaveBeenCalled()
    expect(host.querySelector('input')!.checked).toBe(false)
  })
  it('keeps the place of a picture that cannot show, in words', () => {
    const host = mount(
      <>
        <Thumbnail picture={pic(1, { state: 'pending', src: undefined })} />
        <Thumbnail picture={pic(2, { state: 'redacted', src: undefined, redacted: 'by lead, 12 Oct' })} />
        <Thumbnail picture={pic(3, { state: 'no_preview', src: undefined })} />
      </>,
    )
    expect(host.textContent).toContain('On its way')
    expect(host.textContent).toContain('Redacted')
    expect(host.textContent).toContain('by lead, 12 Oct')
    // A small picture the server cannot read has none either.
    expect(host.textContent).toContain('No previewtoo large, or it cannot be drawn')
    expect(host.querySelector('a')!.getAttribute('href')).toBe('/v1/tickets/PA-9/attachments/at_3/content')
    expect(host.querySelectorAll('img')).toHaveLength(0)
  })
})

describe('PictureStrip (ui_strip_one_stop)', () => {
  it('shows up to five, and past five four and "+N"', () => {
    expect(stripLayout(5)).toEqual({ draw: 5, more: 0 })
    expect(stripLayout(6)).toEqual({ draw: 4, more: 2 })
    expect(stripLayout(8)).toEqual({ draw: 4, more: 4 })
    expect(stripLayout(1, 7)).toEqual({ draw: 1, more: 7 })
    expect(stripLayout(2, 1)).toEqual({ draw: 2, more: 1 })
  })
  it('is one Tab stop that ← and → move along', () => {
    const open = vi.fn()
    const host = mount(<PictureStrip pictures={[1, 2, 3, 4, 5, 6].map((i) => pic(i))} label="Option C's pictures" onOpen={open} />)
    const stops = [...host.querySelectorAll<HTMLElement>('button')]
    expect(stops).toHaveLength(5)
    expect(stops.filter((b) => b.tabIndex === 0)).toHaveLength(1)
    stops[0].focus()
    act(() => {
      host.querySelector('ul')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    })
    expect(document.activeElement).toBe(stops[1])
    expect(stops.filter((b) => b.tabIndex === 0)).toEqual([stops[1]])
    expect(stops[4].textContent).toBe('+2')
    act(() => stops[4].click())
    expect(open).toHaveBeenLastCalledWith(4)
  })
})

describe('ImageViewer (ui_picture_never_answers)', () => {
  it('steps through the set, holds no answer, and closes on its one close', () => {
    const close = vi.fn()
    const host = mount(<ImageViewer pictures={[pic(1), pic(2), pic(3)]} index={1} setName={(_p, i, n) => `Option C · ${i + 1} of ${n}`} backLabel="PA-D8" onClose={close} instruction="To answer, close this and choose on the card." />)
    const dlg = host.querySelector('dialog')!
    expect(dlg.textContent).toContain('Option C · 2 of 3')
    expect(host.querySelector<HTMLImageElement>('[data-testid="viewer-image"]')!.getAttribute('src')).toBe('/v1/tickets/PA-9/attachments/at_2/content')
    for (const b of dlg.querySelectorAll('button')) expect(b.textContent).not.toMatch(/^(Choose|Send|Move)/)
    expect(dlg.querySelectorAll('input[type=radio]')).toHaveLength(0)
    act(() => {
      dlg.querySelector('div')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    })
    expect(dlg.textContent).toContain('Option C · 3 of 3')
    act(() => host.querySelector<HTMLButtonElement>('[data-testid="viewer-close"]')!.click())
    expect(close).toHaveBeenCalledWith(2)
  })

  it('opens the picture’s file in a new tab, with rel="noopener" (R212 item 6)', () => {
    const host = mount(<ImageViewer pictures={[pic(1), pic(2, { href: undefined })]} index={0} setName={(_p, i, n) => `${i + 1} of ${n}`} backLabel="PA-9" onClose={() => {}} />)
    const link = () => host.querySelector<HTMLAnchorElement>('[data-testid="viewer-new-tab"]')!
    expect(link().textContent).toBe('Open in a new tab')
    expect([link().getAttribute('href'), link().target, link().rel]).toEqual(['/v1/tickets/PA-9/attachments/at_1/content', '_blank', 'noopener'])
    act(() => {
      host.querySelector('dialog div')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
    })
    // A picture with no file of its own opens what the viewer shows.
    expect(link().getAttribute('href')).toBe('/v1/tickets/PA-9/attachments/at_2/thumbnail')
  })
})

describe('ImageCompare', () => {
  it('moves the slider by keys, and lets each side pick its option', () => {
    expect(sliderKey('ArrowLeft', false, 50)).toBe(48)
    expect(sliderKey('ArrowRight', true, 95)).toBe(100)
    expect(sliderKey('Home', false, 40)).toBe(0)
    const host = mount(
      <ImageCompare
        sets={[
          { key: 'A', label: 'A: One page', pictures: [pic(1), pic(2)] },
          { key: 'B', label: 'B: Steps', pictures: [pic(3)] },
        ]}
        left={[0, 0]}
        right={[1, 0]}
        title="Compare two options"
        eyebrow="PA-D8"
        backLabel="PA-D8"
        onClose={() => {}}
      />,
    )
    expect(host.querySelectorAll('select')).toHaveLength(2)
    expect(host.textContent).toContain('Step together')
    for (const b of host.querySelectorAll('button')) expect(b.textContent).not.toMatch(/^(Choose|Send)/)
  })
})

describe('UploadChip', () => {
  it('shows its progress and Cancel while uploading, and the fix when refused', () => {
    const cancel = vi.fn()
    const host = mount(<UploadChip name="Screenshot 10:41.png" size={312_000} state="uploading" progress={0.64} status="Uploading to PA-9 · 64%" onCancel={cancel} picture />)
    expect(host.textContent).toContain('Screenshot 10:41.png')
    expect(host.textContent).toContain('312 KB')
    act(() => host.querySelector<HTMLButtonElement>('button')!.click())
    expect(cancel).toHaveBeenCalled()
    const r = mount(<UploadChip name="a.svg" size={22_000} state="refused" progress={0} status="Not attached: SVG files can’t be attached." fix="Attach a PNG." onDismiss={() => {}} />)
    expect(r.textContent).toContain('Attach a PNG.')
    expect(r.querySelector('button')!.textContent).toBe('Dismiss')
  })
})

describe('Reorder', () => {
  it('disables the ends, moves a row and says where it went', () => {
    const moved = vi.fn()
    const said: string[] = []
    const host = mount(<Reorder index={0} count={3} name="Steps to reproduce" onMove={moved} announce={(t) => said.push(t)} />)
    const [up, down] = host.querySelectorAll('button')
    expect(up.disabled).toBe(true)
    expect(up.getAttribute('aria-label')).toBe('Move Steps to reproduce up')
    act(() => down.click())
    expect(moved).toHaveBeenCalledWith(1)
    expect(said).toEqual(['Steps to reproduce, 2 of 3'])
    expect(moveText('Expected', 3, 4)).toBe('Expected, 4 of 4')
  })
})

describe('Diff', () => {
  it('folds unchanged lines and marks the changes in words', () => {
    const changes = lineChanges(['title', 'steps', 'expected'], ['title', 'steps', 'actual', 'expected'])
    expect(changes).toEqual([
      { before: 'title', after: 'title' },
      { before: 'steps', after: 'steps' },
      { before: undefined, after: 'actual' },
      { before: 'expected', after: 'expected' },
    ])
    expect(diffRows(changes, 20).rows).toEqual([{ fold: 2 }, { change: { before: undefined, after: 'actual' } }, { fold: 1 }])
    const host = mount(<Diff changes={changes} label="What changes" unit={['field', 'fields']} layout="two" />)
    expect(host.textContent).toContain('2 unchanged fields')
    expect(host.textContent).toContain('added: actual')
  })
  it('ends a long diff with "And n more changes"', () => {
    const changes = Array.from({ length: 25 }, (_, i) => ({ before: `a${i}`, after: `b${i}` }))
    const host = mount(<Diff changes={changes} label="Changes" layout="one" />)
    expect(host.textContent).toContain('And 5 more changes')
  })
})
