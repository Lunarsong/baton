// @vitest-environment jsdom
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { BLOCK_ACTIONS } from '../lib/editor'
import { MarkdownEditor, type MarkdownEditorProps } from './MarkdownEditor'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

/** The editor, holding its own value; seen gets each value handed to onChange. */
function mount(initial: string, props: Partial<MarkdownEditorProps> = {}, seen: string[] = []) {
  function Harness() {
    const [v, setV] = useState(initial)
    return (
      <MarkdownEditor
        label="Notes"
        apiField="summary.update notes"
        testId="notes"
        {...props}
        value={v}
        onChange={(x) => {
          seen.push(x)
          setV(x)
        }}
      />
    )
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Harness />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const area = () => host.querySelector('textarea')!
  return { host, area, seen }
}

function select(el: HTMLTextAreaElement, a: number, b: number) {
  el.focus()
  el.setSelectionRange(a, b)
}

function click(el: Element) {
  act(() => {
    el.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
  })
}

function key(el: Element, k: string, mods: KeyboardEventInit = {}) {
  act(() => {
    el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...mods }))
  })
}

// jsdom's platform is no Mac's: the shortcuts are Ctrl's.
const ctrl = { ctrlKey: true }

describe('MarkdownEditor (ui_editor_reuse)', () => {
  it('renders the shared editor: the bound textarea inside the frame, with the toolbar and Write and Preview', () => {
    const { host, area } = mount('')
    const box = area().closest('[data-markdown-editor]')
    expect(box).not.toBeNull()
    expect(box!.getAttribute('data-variant')).toBe('block')
    expect(area().getAttribute('data-api-field')).toBe('summary.update notes')
    const bar = host.querySelector('[role="toolbar"]')!
    expect(bar.getAttribute('aria-controls')).toBe(area().id)
    expect([...bar.querySelectorAll('button')].map((b) => b.getAttribute('data-action'))).toEqual([...BLOCK_ACTIONS])
    expect([...bar.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'))).toEqual(['Bold', 'Italic', 'Heading', 'Bulleted list', 'Numbered list', 'Check list', 'Link', 'Inline code', 'Code block', 'Quote'])
    expect(bar.querySelector('[data-action="bold"]')!.getAttribute('aria-keyshortcuts')).toBe('Control+B')
    expect([...host.querySelectorAll('[role="tab"]')].map((t) => t.textContent)).toEqual(['Write', 'Preview'])
    // Only one button is in the tab order.
    expect([...bar.querySelectorAll('button')].filter((b) => b.tabIndex === 0)).toHaveLength(1)
  })

  it('gives an inline field bold, italic, code and link only', () => {
    const { host } = mount('', { variant: 'inline', apiField: 'summary.update goal' })
    expect(host.querySelector('[data-markdown-editor]')!.getAttribute('data-variant')).toBe('inline')
    expect([...host.querySelectorAll('[role="toolbar"] button')].map((b) => b.getAttribute('data-action'))).toEqual(['bold', 'italic', 'code', 'link'])
  })
})

describe('MarkdownEditor', () => {
  it('keeps Mod+K for a link; pressed again at once it takes the link back and lets Search have the key (BAT-296)', () => {
    const { area } = mount('see here')
    const kept: boolean[] = []
    const hear = (e: Event) => kept.push(e.defaultPrevented)
    window.addEventListener('keydown', hear)
    select(area(), 4, 8)
    key(area(), 'k', ctrl)
    expect(area().value).toBe('see [here](url)')
    key(area(), 'k', ctrl)
    window.removeEventListener('keydown', hear)
    expect([area().value, kept]).toEqual(['see here', [true, false]])
  })

  it('takes a key held down as one press: Mod+K leaves the link it made', () => {
    const { area } = mount('see here')
    select(area(), 4, 8)
    key(area(), 'k', ctrl)
    for (let i = 0; i < 3; i++) key(area(), 'k', { ...ctrl, repeat: true })
    expect(area().value).toBe('see [here](url)')
  })

  it('hands back what is typed, byte for byte', () => {
    // A textarea holds a line break as LF (the HTML standard), so the text has none as CRLF.
    const typed = 'Keep e\u0301 and \u00e9,\n\u200b\u{1f44d}\u{1f3fd} \u201cquoted\u201d <b>tags</b> **as typed**  \t'
    const { area, seen } = mount('')
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(area(), typed)
      area().dispatchEvent(new Event('input', { bubbles: true }))
    })
    expect(seen.at(-1)).toBe(typed)
  })

  it('a toolbar button inserts its marks around the selection, and again takes them back', () => {
    const { host, area, seen } = mount('make this loud')
    select(area(), 5, 9)
    click(host.querySelector('[data-action="bold"]')!)
    expect(seen.at(-1)).toBe('make **this** loud')
    expect([area().selectionStart, area().selectionEnd]).toEqual([7, 11])
    click(host.querySelector('[data-action="bold"]')!)
    expect(seen.at(-1)).toBe('make this loud')
    expect([area().selectionStart, area().selectionEnd]).toEqual([5, 9])
  })

  it('Ctrl with B, I and K bold, italicise and link; Ctrl+Enter submits', () => {
    const submit = vi.fn()
    const { area, seen } = mount('a word', { onSubmit: submit })
    select(area(), 2, 6)
    key(area(), 'b', ctrl)
    expect(seen.at(-1)).toBe('a **word**')
    select(area(), 4, 8)
    key(area(), 'i', ctrl)
    expect(seen.at(-1)).toBe('a **_word_**')
    select(area(), 0, 1)
    key(area(), 'k', ctrl)
    expect(seen.at(-1)).toBe('[a](url) **_word_**')
    key(area(), 'Enter', ctrl)
    expect(submit).toHaveBeenCalledTimes(1)
    // Without the modifier, nothing.
    key(area(), 'b')
    expect(seen.at(-1)).toBe('[a](url) **_word_**')
  })

  it('an inline field ignores a block action\'s shortcut it does not offer', () => {
    const { area, seen } = mount('x', { variant: 'inline', actions: ['bold'] })
    select(area(), 0, 1)
    key(area(), 'i', ctrl)
    expect(seen).toEqual([])
  })

  it('moves along the toolbar with the arrow keys, Home and End', () => {
    const { host } = mount('')
    const buttons = [...host.querySelectorAll<HTMLButtonElement>('[role="toolbar"] button')]
    act(() => buttons[0].focus())
    key(buttons[0], 'ArrowRight')
    expect(document.activeElement).toBe(buttons[1])
    key(buttons[1], 'End')
    expect(document.activeElement).toBe(buttons.at(-1))
    key(buttons.at(-1)!, 'ArrowRight')
    expect(document.activeElement).toBe(buttons[0])
    key(buttons[0], 'ArrowLeft')
    expect(document.activeElement).toBe(buttons.at(-1))
  })

  it('previews through the renderer, check lists as read-only marks', () => {
    const { host } = mount('- [ ] milk\n- [x] **rent**', { previewTestId: 'notes-preview' })
    click([...host.querySelectorAll('[role="tab"]')].find((t) => t.textContent === 'Preview')!)
    const pv = host.querySelector('[data-testid="notes-preview"]')!
    expect(pv.querySelectorAll('[data-task]')).toHaveLength(2)
    expect(pv.querySelectorAll('input')).toHaveLength(0)
    expect(pv.querySelector('strong')!.textContent).toBe('rent')
    expect(host.querySelector('[role="toolbar"]')).toBeNull()
  })

  it('counts the bytes left, and how far over', () => {
    const { host } = mount('é'.repeat(3), { maxBytes: 8 })
    expect(host.querySelector('[data-role="bytes-left"]')!.textContent).toBe('2 of 8 bytes left.')
    const over = mount('é'.repeat(5), { maxBytes: 8 })
    expect(over.host.querySelector('[data-role="bytes-left"]')!.textContent).toBe('2 bytes over the limit of 8.')
    expect(over.area().getAttribute('aria-invalid')).toBe('true')
  })

  it('a large room counts only once about 80% of it is used (R2-52)', () => {
    expect(mount('', { maxBytes: 16384 }).host.querySelector('[data-role="bytes-left"]')).toBeNull()
    expect(mount('x'.repeat(13200), { maxBytes: 16384 }).host.querySelector('[data-role="bytes-left"]')!.textContent).toBe('3,184 of 16,384 bytes left.')
  })

  it('a quiet box is the text and its footer at rest, and in use has the tabs and the toolbar under the text (R121b)', () => {
    let setQuiet: (q: 'rest' | 'open') => void = () => {}
    function Quiet() {
      const [q, setQ] = useState<'rest' | 'open'>('rest')
      const [v, setV] = useState('**as typed**')
      setQuiet = setQ
      return <MarkdownEditor label="Text" apiField="entry.append body" value={v} onChange={setV} quiet={q} footer={<button type="button">Post</button>} />
    }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<Quiet />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const post = () => [...host.querySelectorAll('button')].find((b) => b.textContent === 'Post')!
    expect(host.querySelector('[data-markdown-editor]')!.getAttribute('data-quiet')).toBe('rest')
    expect(host.querySelector('textarea')).not.toBeNull()
    expect(host.querySelector('[role="toolbar"]')).toBeNull()
    expect(host.querySelectorAll('[role="tab"]')).toHaveLength(0)
    expect(post()).toBeTruthy()

    act(() => setQuiet('open'))
    const bar = host.querySelector('[role="toolbar"]')!
    expect([...bar.querySelectorAll('button')].map((b) => b.getAttribute('data-action'))).toEqual([...BLOCK_ACTIONS])
    expect([...host.querySelectorAll('[role="tab"]')].map((t) => t.textContent)).toEqual(['Write', 'Preview'])
    // Under the text and over the footer, in the order Tab reaches them.
    expect(host.querySelector('textarea')!.compareDocumentPosition(bar) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(bar.compareDocumentPosition(post()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()

    // Back at rest from Preview, the box shows the text again.
    click([...host.querySelectorAll('[role="tab"]')].find((t) => t.textContent === 'Preview')!)
    expect(host.querySelector('textarea')).toBeNull()
    act(() => setQuiet('rest'))
    expect(host.querySelector('textarea')!.value).toBe('**as typed**')
    act(() => setQuiet('open'))
    expect(host.querySelector('textarea')).not.toBeNull()
  })

  it('a read-only field has no toolbar', () => {
    const { host } = mount('x', { readOnly: true })
    expect(host.querySelector('[role="toolbar"]')).toBeNull()
  })

  it('names its toolbar for the field it formats (review q-09)', () => {
    const { host } = mount('x', { label: 'Goal' })
    const bar = host.querySelector('[role="toolbar"]')!
    expect(bar.getAttribute('title')).toBe('Formatting: Goal')
    // Named by its title, not a label: the field's label finds only the field.
    expect(bar.hasAttribute('aria-label')).toBe(false)
    const named = mount('x', { label: <span>Notes</span>, 'aria-label': 'Description' })
    expect(named.host.querySelector('[role="toolbar"]')!.getAttribute('title')).toBe('Formatting: Description')
  })

  it('says when its toolbar holds the Image button alone, as the Ask dialog’s question does (BAT-62)', () => {
    const tools = (props: Partial<MarkdownEditorProps>) => mount('', props).host.querySelector('[data-markdown-editor]')!.getAttribute('data-tools')
    // The Ask dialog's box: no formatting, no tabs, the Image button.
    expect(tools({ actions: [], preview: false, noUploadHint: 'Create the ticket first' })).toBe('image')
    // No Image button: nothing to say.
    expect(tools({ actions: [], preview: false })).toBeNull()
    // The summary editor's notes and its inline fields, and the composer's tabs: a fuller toolbar.
    expect(tools({ preview: false, noUploadHint: 'Create the ticket first' })).toBeNull()
    expect(tools({ variant: 'inline', preview: false })).toBeNull()
    expect(tools({ noUploadHint: 'Create the ticket first' })).toBeNull()
  })
})

// BAT-67: typing "@" in the composer offers the workspace's members.
describe("MarkdownEditor's member offer", () => {
  const members = [
    { handle: 'pat', display_name: 'Pat Lee' },
    { handle: 'patch-bot', display_name: 'Patch bot' },
    { handle: 'lead', display_name: 'Robin Park' },
  ]
  /** Types text as the browser does: the value, the caret at its end, then input. */
  function type(el: HTMLTextAreaElement, text: string) {
    act(() => {
      el.focus()
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(el, text)
      el.setSelectionRange(text.length, text.length)
      el.dispatchEvent(new Event('input', { bubbles: true }))
    })
  }
  const options = (host: HTMLElement) => [...host.querySelectorAll('[role="option"]')].map((o) => o.textContent)
  const list = (host: HTMLElement) => host.querySelector('[role="listbox"]')

  it('offers the members on "@" and writes the one the keys choose', () => {
    const { host, area, seen } = mount('', { members })
    type(area(), 'Ask @pat')
    expect(options(host)).toEqual(['Pat Lee@pat', 'Patch bot@patch-bot'])
    expect(area().getAttribute('aria-autocomplete')).toBe('list')
    expect(area().getAttribute('aria-controls')).toBe(list(host)!.id)
    expect(area().getAttribute('aria-activedescendant')).toBe(host.querySelector('[role="option"]')!.id)
    key(area(), 'ArrowDown')
    expect(list(host)!.querySelector('[aria-selected="true"]')!.textContent).toBe('Patch bot@patch-bot')
    key(area(), 'ArrowDown')
    expect(list(host)!.querySelector('[aria-selected="true"]')!.textContent).toBe('Pat Lee@pat')
    key(area(), 'Enter')
    expect(seen.at(-1)).toBe('Ask @pat ')
    expect(area().selectionStart).toBe(9)
    expect(list(host)).toBeNull()
  })

  // ARIA in HTML allows a textarea no combobox role, and a text box no
  // aria-expanded: the text stays a text box that names the list it controls.
  it('the text stays a text box while the list shows, naming the list and the member chosen until it closes', () => {
    const { host, area } = mount('', { members })
    type(area(), 'Ask @pat')
    expect(list(host)).not.toBeNull()
    expect(area().hasAttribute('role')).toBe(false)
    expect(area().hasAttribute('aria-expanded')).toBe(false)
    expect(area().getAttribute('aria-autocomplete')).toBe('list')
    expect(area().getAttribute('aria-controls')).toBe(list(host)!.id)
    expect(area().getAttribute('aria-activedescendant')).toBe(host.querySelector('[role="option"]')!.id)
    key(area(), 'Escape')
    expect(area().hasAttribute('role')).toBe(false)
    expect(area().hasAttribute('aria-controls')).toBe(false)
    expect(area().hasAttribute('aria-activedescendant')).toBe(false)
  })

  it('a polite live region names how many members are offered and the one the keys are on', () => {
    const { host, area } = mount('', { members })
    const said = () => host.querySelector('[data-testid="mention-offer-status"]')
    expect(said()?.getAttribute('aria-live')).toBe('polite')
    expect(said()?.textContent).toBe('')
    type(area(), 'Ask @pat')
    expect(said()?.textContent).toBe('2 members to mention: Pat Lee, @pat')
    key(area(), 'ArrowDown')
    expect(said()?.textContent).toBe('2 members to mention: Patch bot, @patch-bot')
    type(area(), 'Ask @park')
    expect(said()?.textContent).toBe('1 member to mention: Robin Park, @lead')
    key(area(), 'Escape')
    expect(said()?.textContent).toBe('')
    expect(mount('').host.querySelector('[data-testid="mention-offer-status"]')).toBeNull()
  })

  it('a click writes the member; Escape closes the list until the next "@"', () => {
    const { host, area, seen } = mount('', { members })
    type(area(), '@park')
    expect(options(host)).toEqual(['Robin Park@lead'])
    click(host.querySelector('[role="option"]')!)
    expect(seen.at(-1)).toBe('@lead ')
    type(area(), '@lead and @p')
    key(area(), 'Escape')
    expect(list(host)).toBeNull()
    expect(seen.at(-1)).toBe('@lead and @p')
    type(area(), '@lead and @pa')
    expect(list(host)).toBeNull()
    type(area(), '@lead and @pa @')
    expect(options(host).length).toBe(3)
    // Losing focus closes it.
    act(() => area().blur())
    expect(list(host)).toBeNull()
  })

  it('Ctrl+Enter still submits with the list open; a field given no members offers none', () => {
    const submit = vi.fn()
    const { area } = mount('', { members, onSubmit: submit })
    type(area(), '@p')
    key(area(), 'Enter', ctrl)
    expect(submit).toHaveBeenCalledTimes(1)
    const bare = mount('')
    type(bare.area(), '@p')
    expect(list(bare.host)).toBeNull()
  })
})
