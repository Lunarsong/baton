// @vitest-environment jsdom
// A text file named on a card opens in the viewer (BAT-312): Markdown drawn
// by the safe renderer, any other file as its characters.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AttachmentInfo } from '../lib/attachments'
import { contextParts } from '../lib/contextParts'
import { ReaderWorkspaces } from '../lib/keyRefs'
import { DecisionEvidence } from '../pages/decide/Evidence'
import { Markdown } from './Markdown'

const get = vi.hoisted(() => vi.fn())
vi.mock('../api/client', async (orig) => ({ ...(await orig<object>()), api: { GET: get }, call: (f: () => unknown) => f() }))
vi.mock('../api/queries', () => ({ useMembers: () => ({}), getDecision: () => new Promise(() => {}) }))

const ID = 'at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y'
const info = (over: Partial<AttachmentInfo> = {}): AttachmentInfo => ({ id: ID, ticket: 'PA-7', state: 'ready', kind: 'text', filename: 'plan.md', size: 2100, sha256: '9f86d081884c', ...over }) as AttachmentInfo
const file = (over: object = {}) => ({ attachment: { id: ID, ticket: 'PA-7', filename: 'plan.md', kind: 'text', state: 'ready', size: 2100, lines: 12, sha256: '9f86d081884c7d65', text: '# Rollout\n\n<img src=x onerror=alert(1)> and [a](javascript:alert(1))', ...over } })

let host: HTMLDivElement
let root: Root
const draw = (node: React.ReactNode) => act(() => root.render(<MemoryRouter>{node}</MemoryRouter>))
const chip = () => host.querySelector<HTMLButtonElement>('button[data-text-file]')
const open = async () => {
  chip()!.focus()
  await act(async () => chip()!.click())
}
const viewer = () => document.querySelector('[data-testid="text-viewer"]')
const sheet = () => document.querySelector('[data-testid="text-sheet"]')!

beforeEach(() => {
  ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
  get.mockReset().mockResolvedValue(file())
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
})

describe('a text file named in a text', () => {
  it('opens in the viewer from its citation, its words and the bare id (ui_text_file_opens)', async () => {
    draw(<Markdown text={`See ![the rollout plan](attachment:${ID}).`} refs={[info()]} pictureChips />)
    expect(chip()?.textContent).toBe('the rollout plan')
    expect(host.querySelector('img, [data-picture]')).toBeNull()
    await open()
    expect(get.mock.calls[0][1].params).toEqual({ path: { key: 'PA-7', id: ID }, query: { max_chars: 65536 } })
    expect(viewer()?.querySelector('h2')?.textContent).toBe('plan.md')
    draw(<Markdown text={`See ${ID}.`} refs={[info()]} />)
    expect(chip()?.textContent).toBe('plan.md')
  })

  it('draws a Markdown file by the safe renderer: raw HTML as text, no javascript: link', async () => {
    draw(<Markdown text={`![plan](attachment:${ID})`} refs={[info()]} />)
    await open()
    expect(sheet().querySelector('h3')?.textContent).toBe('Rollout')
    expect(sheet().querySelector('img, a, script')).toBeNull()
    expect(sheet().textContent).toContain('<img src=x onerror=alert(1)>')
  })

  it('draws any other file as its characters, and says where it was cut', async () => {
    get.mockResolvedValue(file({ filename: 'run.log', text: '# not a heading\n<b>x</b>', text_truncated: true }))
    draw(<Markdown text={`![log](attachment:${ID})`} refs={[info({ filename: 'run.log' })]} />)
    await open()
    expect(sheet().querySelector('pre')?.textContent).toBe('# not a heading\n<b>x</b>')
    expect(document.querySelector('[data-testid="text-cut"]')?.textContent).toBe('Its first 65,536 characters. Download has the whole file.')
  })

  it('closes on Escape with the focus back on its name', async () => {
    draw(<Markdown text={`![plan](attachment:${ID})`} refs={[info()]} />)
    await open()
    await act(async () => void viewer()!.dispatchEvent(new Event('cancel', { cancelable: true })))
    expect(viewer()).toBeNull()
    expect(document.activeElement).toBe(chip())
  })

  it('keeps its keys and clicks from the form it was opened from (ui_text_viewer_keys)', async () => {
    const heard = vi.fn()
    draw(
      <form onKeyDown={heard} onClick={heard}>
        <Markdown text={`![plan](attachment:${ID})`} refs={[info()]} />
      </form>,
    )
    await open()
    heard.mockClear()
    const stage = document.querySelector<HTMLElement>('[data-testid="text-stage"]')!
    for (const key of ['Enter', 'Escape']) act(() => void stage.dispatchEvent(new KeyboardEvent('keydown', { key, ctrlKey: key === 'Enter', bubbles: true })))
    act(() => stage.click())
    expect(heard).not.toHaveBeenCalled()
    expect(viewer()).not.toBeNull()
  })

  it('closes for a key followed here, not for one opened in a new tab; a decision’s answer is drawn over it', async () => {
    get.mockResolvedValue(file({ text: 'PA-12 and PA-D7' }))
    draw(
      <ReaderWorkspaces.Provider value={new Set(['PA'])}>
        <Markdown text={`![plan](attachment:${ID})`} refs={[info()]} />
      </ReaderWorkspaces.Provider>,
    )
    await open()
    act(() => sheet().querySelector<HTMLElement>('[data-decision-key]')!.click())
    expect(viewer()!.querySelector('[data-testid="decision-peek"]')).not.toBeNull()
    act(() => void viewer()!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true })))
    expect(document.querySelector('[data-testid="decision-peek"]')).toBeNull()
    expect(viewer()).not.toBeNull()
    const key = () => sheet().querySelector<HTMLElement>('[data-testid="key-link"]')!
    act(() => void key().dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, metaKey: true })))
    expect(viewer()).not.toBeNull()
    act(() => key().click())
    expect(viewer()).toBeNull()
  })

  it('opens one whose kind a cut card left out, and says so when it is no text', async () => {
    draw(<Markdown text={`![plan](attachment:${ID})`} refs={[info({ kind: undefined, filename: undefined, size: undefined })]} />)
    await open()
    expect(sheet().querySelector('h3')?.textContent).toBe('Rollout')
    get.mockResolvedValue(file({ kind: 'archive', filename: 'run.zip', text: undefined }))
    draw(<Markdown text={`![the run](attachment:${ID})`} refs={[info({ kind: undefined, filename: undefined, size: undefined })]} />)
    await open()
    expect(document.querySelector('[data-testid="text-none"]')?.textContent).toBe('This is not a text file. Download it to open it.')
  })

  it('says so when the file was withdrawn meanwhile', async () => {
    get.mockResolvedValue(file({ state: 'withdrawn', text: undefined }))
    draw(<Markdown text={`![plan](attachment:${ID})`} refs={[info()]} />)
    await open()
    expect(document.querySelector('[data-testid="text-failed"]')?.textContent).toBe('This file is no longer on PA-7: it was withdrawn.')
  })

  it('leaves an archive a download, never a broken picture', () => {
    draw(<Markdown text={`![the run](attachment:${ID})`} refs={[info({ kind: 'archive', filename: 'run.zip' })]} />)
    expect(host.querySelector('a[download]')?.textContent).toBe('the run')
    expect(host.querySelector('img, button')).toBeNull()
  })
})

describe('a decision’s file', () => {
  it('opens from its evidence', () => {
    draw(<DecisionEvidence refs={[{ attachment: ID }]} files={[info()]} />)
    expect(chip()?.textContent).toBe('plan.md')
  })

  it('stays in the context’s text, not among its pictures', () => {
    const src = `Why.\n\n![plan](attachment:${ID})`
    expect(contextParts(src).pictures).toHaveLength(1)
    const c = contextParts(src, (id) => id === ID)
    expect(c.pictures).toEqual([])
    expect(c.parts[0].body).toContain(ID)
  })
})
