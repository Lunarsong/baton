// @vitest-environment jsdom
// A picture whose preview is being made shows itself once it is there
// (lib/previews): what is asked, when, and when no longer, and what each
// answer draws. The server's answers are attachment.get's as it writes them.
import { act, StrictMode, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { AttachmentRef } from '../components/AttachmentRef'
import { Markdown } from '../components/Markdown'
import { ImageViewer } from '../ui/ImageViewer'
import { PictureStrip } from '../ui/PictureStrip'
import { ImageChip, Thumbnail, type Picture } from '../ui/Thumbnail'
import { pictureOf, type AttachmentInfo, type AttachmentState } from './attachments'
import { ASKS, AT_ONCE, FIRST_MS, forgetPreviews, LONGEST_MS, waitAfter } from './previews'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})

const idOf = (n: number) => `at_01JB7K2F${String(n).padStart(18, '0')}`
const ref = (n: number, state: AttachmentState = 'pending'): AttachmentInfo => ({ id: idOf(n), ticket: 'PA-9', state, filename: `shot-${n}.png`, kind: 'image', width: 1280, height: 800, sha256: '0123456789ab' })
const picture = (n: number, state?: AttachmentState): Picture => pictureOf(ref(n, state), `Picture ${n}`)
const thumb = (n: number) => `/v1/tickets/PA-9/attachments/${idOf(n)}/thumbnail?v=0123456789ab`

/** What the server answers for each picture; 'lost' is no answer. */
let now: Record<string, AttachmentState | 'lost' | 'denied'>
let asked: string[]
/** An answer held back until it is let go. */
let held: (() => void)[] | undefined
let hidden = false

beforeEach(() => {
  vi.useFakeTimers()
  now = {}
  asked = []
  held = undefined
  hidden = false
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => (hidden ? 'hidden' : 'visible'))
  vi.spyOn(api, 'GET').mockImplementation((async (path: string, o: { params: { path: { key: string; id: string } } }) => {
    expect(path).toBe('/v1/tickets/{key}/attachments/{id}')
    const { key, id } = o.params.path
    asked.push(id)
    if (held) await new Promise<void>((r) => held!.push(r))
    const state = now[id] ?? 'pending'
    if (state === 'lost') throw new TypeError('Failed to fetch')
    if (state === 'denied') return { error: { type: '', title: 'Not found', status: 404, code: 'not_found', detail: '', fix: '' }, response: new Response(null, { status: 404 }) }
    if (state === 'withdrawn' || state === 'redacted') return { error: { type: '', title: 'Gone', status: 410, code: 'gone', detail: '', fix: '', state }, response: new Response(null, { status: 410 }) }
    return { data: { attachment: { id, ticket: key, state }, as_of_seq: 1 }, response: new Response(null, { status: 200 }) }
  }) as never)
})

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  forgetPreviews()
  vi.restoreAllMocks()
  vi.useRealTimers()
})
function mount(el: React.ReactNode): [HTMLElement, Root] {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return [host, root]
}
const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))
/** The whole time a picture is asked for, and an hour more. */
const forGood = () => pass(ASKS * LONGEST_MS + 3_600_000)

describe('a picture whose preview is being made (ui_preview_asks)', () => {
  it('shows itself once it is made, asked for after a second and then less often, and changes nothing until then', async () => {
    const [host] = mount(<Thumbnail picture={picture(1)} />)
    const tile = host.querySelector('[role="img"]')!
    expect(tile.getAttribute('aria-label')).toBe('Picture 1: On its way, the preview is being made')
    const changes: MutationRecord[] = []
    const watch = new MutationObserver((r) => changes.push(...r))
    watch.observe(host, { subtree: true, childList: true, attributes: true, characterData: true })
    await pass(FIRST_MS - 1)
    expect(asked).toEqual([])
    await pass(1)
    expect(asked).toEqual([idOf(1)])
    await pass(waitAfter(1) - 1)
    expect(asked).toHaveLength(1)
    await pass(1)
    expect(asked).toHaveLength(2)
    // Two asks have said nothing new: a screen reader hears nothing.
    expect(changes).toEqual([])
    expect(waitAfter(2)).toBeGreaterThan(waitAfter(1))
    now[idOf(1)] = 'ready'
    await pass(waitAfter(2))
    watch.disconnect()
    const shown = host.querySelector('button')!
    expect(shown.getAttribute('aria-label')).toBe('Open the picture: Picture 1')
    expect(shown.querySelector('img')!.getAttribute('src')).toBe(thumb(1))
    expect(shown.querySelector('img')!.getAttribute('srcset')).toContain('size=800&v=0123456789ab 2x')
    expect(host.textContent).not.toContain('On its way')
    await forGood()
    expect(asked).toHaveLength(3)
  })

  it('is asked for 12 times in about five minutes, then stays On its way', async () => {
    const [host] = mount(<Thumbnail picture={picture(1)} />)
    await pass(5 * 60_000)
    expect(asked).toHaveLength(ASKS)
    await forGood()
    expect(asked).toHaveLength(ASKS)
    expect(host.textContent).toContain('On its way')
  })

  it.each([
    ['no_preview', 'No preview'],
    ['withdrawn', 'Withdrawn'],
    ['redacted', 'Redacted'],
  ] as const)('that ends %s says so, and is asked for no more', async (state, words) => {
    now[idOf(1)] = state
    const [host] = mount(
      <>
        <Thumbnail picture={picture(1)} />
        <Markdown text={`![The receipt](attachment:${idOf(1)})`} refs={[ref(1)]} />
      </>,
    )
    await forGood()
    expect(asked).toHaveLength(1)
    expect(host.querySelector('[data-picture]')!.textContent).toContain(words)
    expect(host.querySelector('[data-md]')!.textContent).toContain(`The receipt: ${words}`)
    expect(host.querySelector('img')).toBeNull()
  })

  it('is asked for no more once nothing draws it, or once it may not be read; an ask that fails is one of the 12', async () => {
    const [, root] = mount(<Thumbnail picture={picture(1)} />)
    await pass(FIRST_MS)
    act(() => root.render(null))
    await forGood()
    expect(asked).toHaveLength(1)

    now[idOf(2)] = 'denied'
    mount(<Thumbnail picture={picture(2)} />)
    await forGood()
    expect(asked.filter((id) => id === idOf(2))).toHaveLength(1)

    now[idOf(3)] = 'lost'
    const [host] = mount(<Thumbnail picture={picture(3)} />)
    await pass(FIRST_MS)
    now[idOf(3)] = 'ready'
    await pass(waitAfter(1))
    expect(host.querySelector('img')).not.toBeNull()
  })

  it('is not asked for in a hidden tab, and is at once when the tab is looked at again', async () => {
    const see = (v: boolean) =>
      act(async () => {
        hidden = !v
        document.dispatchEvent(new Event('visibilitychange'))
        await vi.advanceTimersByTimeAsync(0)
      })
    const [host] = mount(<Thumbnail picture={picture(1)} />)
    await see(false)
    await forGood()
    expect(asked).toEqual([])
    now[idOf(1)] = 'ready'
    await see(true)
    expect(asked).toHaveLength(1)
    expect(host.querySelector('img')).not.toBeNull()
  })

  it('asks nothing for a picture that is there, held in the browser, or gone', async () => {
    const list = [picture(1, 'ready'), picture(2, 'no_preview'), picture(3, 'redacted'), pictureOf({ ...ref(4, 'ready'), local: 'blob:x' }, 'Held')]
    mount(<PictureStrip pictures={list} label="Pictures" onOpen={() => {}} />)
    await forGood()
    expect(asked).toEqual([])
  })

  it('is asked for once wherever it is drawn, and at most three are asked for at a time', async () => {
    held = []
    const many = [1, 2, 3, 4, 5]
    const [host] = mount(
      <StrictMode>
        <PictureStrip pictures={many.map((n) => picture(n))} label="Pictures" onOpen={() => {}} />
        <ImageChip picture={picture(1)} />
        <Markdown text={`![One](attachment:${idOf(1)})`} refs={many.map((n) => ref(n))} />
        <AttachmentRef id={idOf(1)} info={ref(1)} />
      </StrictMode>,
    )
    for (const n of many) now[idOf(n)] = 'ready'
    await pass(FIRST_MS)
    expect(asked).toHaveLength(AT_ONCE)
    await act(async () => {
      const first = held!.splice(0)
      held = undefined
      for (const go of first) go()
      await vi.advanceTimersByTimeAsync(0)
    })
    expect([...asked].sort()).toEqual(many.map(idOf))
    expect(host.querySelectorAll('img')).toHaveLength(8)
  })
})

describe('what is around a picture that shows itself', () => {
  const text = `![One](attachment:${idOf(1)}) and ![Two](attachment:${idOf(2)}) and ![Three](attachment:${idOf(3)})`

  it('stays as it is in a text: a picture open in place, the focus on another, and a read that says the same', async () => {
    const [host, root] = mount(<Markdown text={text} refs={[ref(1), ref(2, 'ready'), ref(3, 'ready')]} />)
    const button = (n: number) => host.querySelector<HTMLButtonElement>(`button[data-picture="${idOf(n)}"]`)!
    act(() => button(2).click())
    const open = host.querySelector('[data-testid="picture-in-place"]')!
    const third = button(3)
    act(() => third.focus())
    now[idOf(1)] = 'ready'
    await pass(FIRST_MS)
    expect(button(1).querySelector('img')!.getAttribute('src')).toBe(thumb(1))
    const same = () => {
      expect(host.querySelector('[data-testid="picture-in-place"]')).toBe(open)
      expect(button(2).getAttribute('aria-expanded')).toBe('true')
      expect(button(3)).toBe(third)
      expect(document.activeElement).toBe(third)
    }
    same()
    const first = button(1)
    // The page reads again: once before the preview was known, then after.
    act(() => root.render(<Markdown text={text} refs={[ref(1), ref(2, 'ready'), ref(3, 'ready')]} />))
    same()
    expect(button(1)).toBe(first)
    act(() => root.render(<Markdown text={text} refs={[ref(1, 'ready'), ref(2, 'ready'), ref(3, 'ready')]} />))
    same()
    expect(button(1)).toBe(first)
    // What a read says stands: redacted since.
    act(() => root.render(<Markdown text={text} refs={[ref(1, 'redacted'), ref(2, 'ready'), ref(3, 'ready')]} />))
    expect(button(1)).toBeNull()
    expect(host.textContent).toContain('One: Redacted')
  })

  it('keeps the focus on a cited file’s link until it is left, its small picture drawn meanwhile', async () => {
    now[idOf(1)] = 'ready'
    const [host] = mount(<AttachmentRef id={idOf(1)} info={ref(1)} />)
    const link = host.querySelector('a')!
    act(() => link.focus())
    await pass(FIRST_MS)
    expect(host.querySelector('img')).not.toBeNull()
    expect(document.activeElement).toBe(link)
    act(() => link.blur())
    expect(host.querySelector('a')).toBeNull()
    expect(host.querySelector('button')!.textContent).toBe('shot-1.png')
  })

  it('keeps a strip’s arrow keys going from the picture that has the focus', async () => {
    const [host] = mount(<PictureStrip pictures={[picture(1), picture(2, 'ready'), picture(3, 'ready')]} label="Pictures" onOpen={() => {}} />)
    const key = (k: string) => act(() => void document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })))
    const at = () => document.activeElement!.getAttribute('data-picture')
    act(() => host.querySelector<HTMLElement>(`[data-picture="${idOf(2)}"]`)!.focus())
    now[idOf(1)] = 'ready'
    await pass(FIRST_MS)
    expect(at()).toBe(idOf(2))
    key('ArrowRight')
    expect(at()).toBe(idOf(3))
    key('Home')
    expect(at()).toBe(idOf(1))
    expect(host.querySelectorAll('[tabindex="0"]')).toHaveLength(1)
  })

  it('shows it in an open viewer too, which stays at it', async () => {
    function Host() {
      const [list] = useState(() => [picture(1), picture(2, 'ready')])
      return <ImageViewer pictures={list} index={0} setName={(_p, i, n) => `${i + 1} of ${n}`} backLabel="PA-9" onClose={() => {}} />
    }
    const [host] = mount(<Host />)
    expect(host.textContent).toContain('On its way')
    now[idOf(1)] = 'ready'
    await pass(FIRST_MS)
    expect(host.textContent).not.toContain('On its way')
    expect(host.textContent).toContain('1 of 2')
    expect(host.querySelector('img')!.getAttribute('src')).toContain(idOf(1))
  })
})
