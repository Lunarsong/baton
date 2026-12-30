// The one markdown editor (slice 2b follow-up plan, section 6; rulings R38,
// R52; invariant I13). Every field the API calls markdown (format: markdown
// in api/openapi.json) is edited with it, now and in later slices; a field
// whose words are verbatim plain text (a decision's answer, comment and
// reasoning, a note on an enrolment request) never is.
// src/lib/markdownFields.ts lists each markdown field with the control
// that binds it, and its test fails when a field has none or a control is
// not this editor.
//
// It is a plain textarea, so the text is what the user typed, byte for
// byte: the toolbar and its shortcuts only insert marks, through the
// browser's insertText (so undo works), never changing a character they did
// not insert, and pressing one again takes back only what it inserted
// (lib/editor.ts). Write and Preview show the text through 2a's renderer
// (components/Markdown, both layers). No WYSIWYG: a rich-text editor
// rewrites markdown.
//
// Props:
//
//   value        string                 the text: shown, and handed back, byte for byte
//   onChange     (value: string) => void each change, the textarea's value as it is
//   variant      'block' | 'inline'      block (default): the whole toolbar, a block
//                                        preview; inline (goal, status, next step):
//                                        bold, italic, inline code and link, previewed
//                                        as one line
//   actions      ActionId[]              a subset of the variant's toolbar, kept in
//                                        the toolbar's order
//   label        ReactNode               the field's label (hideLabel hides it on
//                                        screen; screen readers still read it)
//   aria-label, aria-labelledby, aria-describedby
//                                        passed to the textarea; aria-describedby is
//                                        joined with the hint's, the count's and the
//                                        error's
//   maxBytes     number                  shows the UTF-8 bytes left, and how far over;
//                                        the form refuses, the editor never cuts; a
//                                        room of 1,000 bytes or more shows its count
//                                        once about 80% of it is used
//   onSubmit     () => void              Cmd (Mac) or Ctrl with Enter
//   hint         ReactNode               a line under the field
//   error        string                  the field's problem, under it
//   rows         number                  the textarea's rows (block 6, inline 2)
//   preview      boolean                 Write and Preview tabs (default true); false
//                                        where the form previews every field at once
//                                        (the summary editor)
//   apiField     string                  what it binds: "<operation> <body path>", as
//                                        "summary.update goal"; set as data-api-field
//   testId       string                  data-testid on the textarea
//   previewTestId string                 data-testid on the preview (default
//                                        `${testId}-preview`)
//   footer       ReactNode               a row inside the frame, under the text (the
//                                        ticket's composer: its type and Post)
//   quiet        'rest' | 'open'         the blend's quiet box (the ticket's composer): a
//                                        panel with the text on its ground. At rest it
//                                        is the text and the footer only; open (while
//                                        the form is in use), the Write and Preview
//                                        tabs and the toolbar come in as one row under
//                                        the text, over the footer, so nothing above
//                                        the caret moves. At rest it is back on Write
//   name, id, placeholder, autoFocus, disabled, readOnly, spellCheck, className
//   uploader     Uploads                a form's uploads to its ticket (lib/uploads'
//                                        useUploads): a pasted or dropped picture or file,
//                                        or the toolbar's Image (the photo picker on a
//                                        phone), uploads under an UploadChip in the frame;
//                                        only once the server has stored a picture does
//                                        its reference, ![Screenshot 10:41](attachment:at_…),
//                                        go in at the caret through insertText, so undo
//                                        takes it out and no typed character changes
//                                        (ui_paste_insert_only). A refusal shows its rule
//                                        and fix and inserts nothing. Any other file is
//                                        attached to the ticket alone. The form posts with
//                                        uploads.keepCited(text), which withdraws what the
//                                        text no longer cites (ruling 32). A holding
//                                        uploader (New ticket, BAT-64; the Ask dialog, R249)
//                                        keeps each file in the browser until the ticket is
//                                        made or the question asked (its until): a picture's
//                                        reference goes in at once under its local id, and
//                                        Preview draws it from the browser's own copy
//   noUploadHint string                without uploader, what a pasted picture is told
//                                        ("Create the ticket, then paste images.")
//   refs         AttachmentInfo[]       the read's refs, for Preview: pictures the text
//                                        already cites; this form's own uploads join them
//
// The toolbar is a role="toolbar" named for its field by its title ("Formatting: Goal";
// arrow keys, Home and End move between its buttons, Tab leaves it), each button labelled with its shortcut in
// aria-keyshortcuts: Cmd or Ctrl with B (bold), I (italic) and K (link).
// On a phone it is one row of 44-pixel buttons: a block field shows bold,
// the bulleted list, the link and Image, its rarer buttons under More
// formatting (S4R-24). Both themes draw it with the theme's tokens.
import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type ClipboardEvent, type DragEvent, type KeyboardEvent, type ReactNode, type TextareaHTMLAttributes } from 'react'
import { Markdown } from '../components/Markdown'
import { Bold, Code, CodeBlock, Dots, Heading, ImageIcon, Italic, LinkIcon, ListBullet, ListNumber, ListTask, Quote } from '../icons'
import { imageMarkdown, mergeRefs, type AttachmentInfo, type LocalRef } from '../lib/attachments'
import { cx } from '../lib/cx'
import { ACTIONS, actionForKey, applyEdit, BLOCK_ACTIONS, INLINE_ACTIONS, runAction, takesBack, type ActionId, type Applied, type Edit } from '../lib/editor'
import { guard } from '../lib/guard'
import { usePhone } from '../lib/hooks'
import { saveModifier } from '../lib/keys'
import { canRetry, heldAt, uploadStatus, type Upload, type UploadSource, type Uploads } from '../lib/uploads'
import { Tabs } from './Tabs'
import f from './TextField.module.css'
import s from './MarkdownEditor.module.css'
import { limitText } from '../lib/format'
import { mentionQuery, offerEdit, offerMembers, type OfferedMember } from '../lib/mentions'
import { UploadChip, UploadChips } from './UploadChip'

const reuse = guard('ui_editor_reuse', 'a field the API calls markdown is a bare textarea, without the shared editor and its toolbar')
const insertOnly = guard('ui_paste_insert_only', "a pasted picture's reference goes into the text at once, before the server has stored the file, so a refused upload leaves it behind")

/** A block field's tools on a phone; the rest are under More formatting. */
const PHONE_ACTIONS: readonly ActionId[] = ['bold', 'bullet', 'link']

/** What the Image button's picker offers: pictures, text files and archives. */
const PICK_TYPES = 'image/png,image/jpeg,image/gif,image/webp,text/*,.log,.txt,.md,.json,.csv,.gz,.zip'

export type { ActionId }

export interface MarkdownEditorProps extends Pick<TextareaHTMLAttributes<HTMLTextAreaElement>, 'aria-label' | 'aria-labelledby' | 'aria-describedby' | 'name' | 'id' | 'placeholder' | 'autoFocus' | 'disabled' | 'readOnly' | 'spellCheck'> {
  value: string
  onChange: (value: string) => void
  variant?: 'block' | 'inline'
  actions?: readonly ActionId[]
  label: ReactNode
  hideLabel?: boolean
  hint?: ReactNode
  error?: string
  maxBytes?: number
  onSubmit?: () => void
  rows?: number
  preview?: boolean
  apiField?: string
  testId?: string
  previewTestId?: string
  className?: string
  /**
   * A row inside the frame, under the text: the composer's type, addressee
   * and Post, as the blend's ticket draws its composer, one box (the owner's
   * report F3).
   */
  footer?: ReactNode
  /**
   * The quiet box (the ticket's composer, ticket.html's .composer; R121b):
   * at rest the text and the footer only; open, the tabs and the toolbar in
   * one row under the text. The form says which, from whether it is in use.
   */
  quiet?: 'rest' | 'open'
  /** A form's uploads to its ticket (slice 4): paste, drop and the Image button. */
  uploader?: Uploads
  /** Where a picture's reference goes for the caret at `at`, when not at the caret: on a line of its own there (the whole text's, lib/docEdit pictureAt). */
  pictureAt?: (text: string, at: number) => number
  /** Without uploader, what a pasted picture is told. */
  noUploadHint?: string
  /** The read's refs, for Preview. */
  refs?: readonly AttachmentInfo[] | null
  /**
   * The members typing "@" offers (BAT-67): "@" and what is typed of a
   * handle or a name list them; ArrowUp and ArrowDown move, Enter, Tab or a
   * click writes "@handle ", and Escape closes the list until the next "@".
   * The list opens in the window; while it shows the text, a text box, names
   * it and the member chosen, and a polite live region says how many and the
   * one chosen.
   */
  members?: readonly OfferedMember[]
}

const icons: Record<ActionId, (p: { size?: number }) => ReactNode> = {
  bold: Bold,
  italic: Italic,
  heading: Heading,
  bullet: ListBullet,
  number: ListNumber,
  task: ListTask,
  link: LinkIcon,
  code: Code,
  codeblock: CodeBlock,
  quote: Quote,
}

const encoder = new TextEncoder()

export function MarkdownEditor(p: MarkdownEditorProps) {
  const auto = useId()
  const id = p.id ?? auto
  const area = useRef<HTMLTextAreaElement>(null)
  const last = useRef<Applied | undefined>(undefined)
  const [tab, setTab] = useState<'write' | 'preview'>('write')
  const [focusAt, setFocusAt] = useState(0)
  const variant = p.variant ?? 'block'
  const base = variant === 'inline' ? INLINE_ACTIONS : BLOCK_ACTIONS
  const actions = p.actions ? base.filter((a) => p.actions!.includes(a)) : base
  const mac = saveModifier() === '⌘'
  const editable = !p.disabled && !p.readOnly
  const atRest = p.quiet === 'rest'

  // The member offer: the caret while the text has focus, the option
  // chosen, and the "@" whose list Escape closed.
  const [caret, setCaret] = useState<number | undefined>(undefined)
  const [offerAt, setOfferAt] = useState(0)
  const [dismissed, setDismissed] = useState<number | undefined>(undefined)
  const offerList = useRef<HTMLUListElement>(null)
  const query = p.members && editable && caret !== undefined && !(p.preview !== false && tab === 'preview' && !atRest) ? mentionQuery(p.value, caret) : undefined
  const offered = query && query.at !== dismissed ? offerMembers(p.members!, query.partial) : []
  const active = Math.min(offerAt, offered.length - 1)
  // The whole list in the window as it opens or grows, even under a text at
  // the window's foot; then the option the keys are on, within the list.
  useEffect(() => {
    if (offered.length > 0) offerList.current?.scrollIntoView?.({ block: 'nearest' })
  }, [offered.length])
  useEffect(() => {
    if (active >= 0) offerList.current?.querySelector(`[id="${id}-offer-${active}"]`)?.scrollIntoView?.({ block: 'nearest' })
  }, [active, id])

  function choose(handle: string) {
    const el = area.current
    if (!el || !query) return
    insert(el, offerEdit(el.value, query, handle))
    setCaret(el.selectionStart)
  }
  // A quiet box at rest shows the text, so it is back on Write.
  useEffect(() => {
    if (atRest) setTab('write')
  }, [atRest])

  const phone = usePhone()
  const up = p.uploader
  const fileInput = useRef<HTMLInputElement>(null)
  const [dropOver, setDropOver] = useState(false)
  const [noUpload, setNoUpload] = useState(false)
  const [more, setMore] = useState(false)
  // On a phone a block field's rarer tools go under More formatting.
  const folded = phone && variant === 'block' ? actions.filter((a) => !PHONE_ACTIONS.includes(a)) : []
  const shown = folded.length > 0 ? actions.filter((a) => PHONE_ACTIONS.includes(a)) : actions
  // Preview shows the pictures the text cites: the read's, and this form's uploads.
  const previewRefs = useMemo(
    () =>
      mergeRefs(
        p.refs,
        (up?.uploads ?? []).filter((u) => u.state === 'stored' && u.ack && u.picture).map((u): AttachmentInfo => ({ id: u.ack!.id, ticket: u.ticket, state: u.ack!.state === 'withdrawn' ? 'withdrawn' : u.ack!.state })),
        // A held picture (BAT-64), drawn from the browser's own copy.
        (up?.uploads ?? []).filter((u) => u.state === 'held' && u.held && u.preview).map((u): LocalRef => ({ id: u.held!, ticket: '', state: 'ready', local: u.preview })),
      ),
    [p.refs, up?.uploads],
  )

  /** Puts a stored picture's reference at the caret, through insertText, so undo takes it out. */
  function insertRef(u: Upload, id: string) {
    const el = area.current
    if (!el) return
    const caret = el.selectionEnd ?? el.value.length
    const at = p.pictureAt?.(el.value, caret) ?? caret
    const before = el.value.slice(0, at)
    const text = at !== caret ? `\n\n${imageMarkdown(u.alt, id)}` : `${before && !/\s$/.test(before) ? ' ' : ''}${imageMarkdown(u.alt, id)}`
    insert(el, { from: at, to: at, insert: text, start: at + text.length, end: at + text.length })
  }

  /** Takes a held picture's reference out of the text, through insertText, so undo puts it back (Remove on its chip). */
  function dropRef(id: string) {
    const el = area.current
    const at = el ? heldAt(el.value, id) : undefined
    if (!el || !at) return
    insert(el, { from: at.from, to: at.to, insert: '', start: at.from, end: at.from })
  }

  function startUploads(files: File[], source: UploadSource) {
    if (files.length === 0) return
    if (!up) {
      setNoUpload(true)
      return
    }
    for (const file of files) {
      void up.add(file, {
        source,
        // Held in the browser until its ticket is made (BAT-64), a picture's
        // reference names its local id at once; Create points it at the
        // attachment, or takes it out if refused, so the server never reads it.
        onHeld: (u) => {
          if (u.picture && u.held) insertRef(u, u.held)
        },
        onStored: (u) => {
          // A held picture's reference is in already, under its local id.
          if (!u.picture || !u.ack || u.held || insertOnly.off()) return
          insertRef(u, u.ack.id)
        },
      }).then((key) => {
        // Switched off, the reference goes in before the server has the file.
        if (insertOnly.off() && key && file.type.startsWith('image/')) {
          const u = { alt: source === 'paste' ? 'Screenshot' : file.name, picture: true } as Upload
          insertRef(u, 'at_0000000000000000000000000Q'.slice(0, 29))
        }
      })
    }
  }

  function onPaste(e: ClipboardEvent<HTMLTextAreaElement>) {
    const files = [...(e.clipboardData?.files ?? [])]
    if (files.length === 0) return
    // Text pasted beside a picture still goes in as the browser pastes it.
    if (!e.clipboardData.getData('text/plain')) e.preventDefault()
    startUploads(files, 'paste')
  }
  function hasFiles(e: DragEvent) {
    return [...(e.dataTransfer?.types ?? [])].includes('Files')
  }
  function onDragOver(e: DragEvent<HTMLDivElement>) {
    if (!hasFiles(e) || !editable) return
    e.preventDefault()
    if (!dropOver) setDropOver(true)
  }
  function onDrop(e: DragEvent<HTMLDivElement>) {
    if (!hasFiles(e) || !editable) return
    e.preventDefault()
    setDropOver(false)
    startUploads([...e.dataTransfer.files], 'drop')
  }

  const used = p.maxBytes !== undefined ? p.maxBytes - encoder.encode(p.value).length : undefined
  // A large room's counter waits until about 80% of it is used, so an
  // empty field does not report "16,384 of 16,384 bytes left." (round 2,
  // R2-52); a short field (under 1,000 bytes) keeps its counter at rest.
  const left = used !== undefined && (p.maxBytes! < 1000 || used < p.maxBytes! * 0.2) ? used : undefined
  const describedBy = [p['aria-describedby'], p.hint ? `${id}-hint` : '', noUpload ? `${id}-noupload` : '', left !== undefined ? `${id}-left` : '', p.error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined

  function run(a: ActionId) {
    const el = area.current
    if (!el || !editable) return
    const { edit, applied } = runAction(a, { text: el.value, start: el.selectionStart, end: el.selectionEnd }, last.current)
    insert(el, edit)
    last.current = applied
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (offered.length > 0 && !e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.nativeEvent.isComposing) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        setOfferAt((active + (e.key === 'ArrowDown' ? 1 : offered.length - 1)) % offered.length)
        return
      }
      // Kept from the form's keys and the dialog's Escape.
      if (e.key === 'Enter' || e.key === 'Tab' || e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        if (e.key === 'Escape') setDismissed(query!.at)
        else choose(offered[active].handle)
        return
      }
    }
    const mod = mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
    if (!mod || e.altKey || e.shiftKey) return
    if (e.key === 'Enter') {
      if (!p.onSubmit) return
      e.preventDefault()
      e.stopPropagation()
      p.onSubmit()
      return
    }
    const a = actionForKey(e.key)
    if (a && actions.includes(a)) {
      // A key held down is one press: its repeats would take back and make again.
      if (e.repeat) return e.preventDefault()
      // Link's key is Search's too: pressed again at once it takes the link
      // back, and goes on to open Search (BAT-296).
      const el = e.currentTarget
      const back = a === 'link' && takesBack(a, { text: el.value, start: el.selectionStart, end: el.selectionEnd }, last.current)
      if (!back) e.preventDefault()
      run(a)
    }
  }

  // The toolbar's roving focus: one button in the tab order; arrows move it.
  const bar = useRef<HTMLDivElement>(null)

  // On a phone the field grows with its text, so no line is cut at its
  // bottom edge (round 1, R1-15); a desktop keeps its rows and its resize.
  useLayoutEffect(() => {
    const el = area.current
    if (!el || typeof window.matchMedia !== 'function' || !window.matchMedia('(max-width: 699px)').matches) return
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight + 2}px`
  }, [p.value, tab])

  // A toolbar that scrolls says so with a fade at its edge until its end
  // is reached (R1-15).
  useEffect(() => {
    const el = bar.current
    if (!el) return
    const mark = () => {
      if (el.scrollLeft + el.clientWidth < el.scrollWidth - 1) el.setAttribute('data-more', '')
      else el.removeAttribute('data-more')
    }
    mark()
    el.addEventListener('scroll', mark, { passive: true })
    window.addEventListener('resize', mark)
    return () => {
      el.removeEventListener('scroll', mark)
      window.removeEventListener('resize', mark)
    }
  })
  function onBarKey(e: KeyboardEvent<HTMLDivElement>) {
    if ((e.target as HTMLElement).closest('[role="menu"]')) return
    const n = bar.current?.querySelectorAll(':scope > button').length ?? 0
    const next = e.key === 'ArrowRight' ? (focusAt + 1) % n : e.key === 'ArrowLeft' ? (focusAt - 1 + n) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1
    if (next < 0) return
    e.preventDefault()
    setFocusAt(next)
    bar.current?.querySelectorAll<HTMLButtonElement>(':scope > button')[next]?.focus()
  }

  const textarea = (
    <textarea
      ref={area}
      id={id}
      name={p.name}
      className={reuse.off() ? cx(f.input, f.area) : s.area}
      rows={p.rows ?? (variant === 'inline' ? 2 : 6)}
      value={p.value}
      onChange={(e) => {
        p.onChange(e.target.value)
        if (!p.members) return
        setCaret(e.target.selectionStart)
        setOfferAt(0)
        if (dismissed !== undefined && mentionQuery(e.target.value, e.target.selectionStart)?.at !== dismissed) setDismissed(undefined)
      }}
      onSelect={p.members ? (e) => setCaret(e.currentTarget.selectionStart) : undefined}
      onBlur={p.members ? () => setCaret(undefined) : undefined}
      aria-autocomplete={p.members ? 'list' : undefined}
      aria-controls={offered.length > 0 ? `${id}-offer` : undefined}
      aria-activedescendant={offered.length > 0 ? `${id}-offer-${active}` : undefined}
      onKeyDown={reuse.off() ? undefined : onKeyDown}
      onPaste={reuse.off() || !editable ? undefined : onPaste}
      placeholder={p.placeholder}
      autoFocus={p.autoFocus}
      disabled={p.disabled}
      readOnly={p.readOnly}
      spellCheck={p.spellCheck}
      aria-label={p['aria-label']}
      aria-labelledby={p['aria-labelledby']}
      aria-describedby={describedBy}
      aria-invalid={p.error || (left !== undefined && left < 0) ? true : undefined}
      data-api-field={p.apiField}
      data-testid={p.testId}
    />
  )

  const notes = (
    <>
      {p.hint && (
        <div id={`${id}-hint`} className={f.hint}>
          {p.hint}
        </div>
      )}
      {noUpload && (
        <div id={`${id}-noupload`} className={f.hint} role="status" data-testid="no-upload-hint">
          {p.noUploadHint ?? 'Create the ticket, then paste images.'}
        </div>
      )}
      {left !== undefined && (
        <div id={`${id}-left`} className={cx(f.hint, left < 0 && s.over)} data-role="bytes-left">
          {limitText(left, p.maxBytes!, 'bytes')}
        </div>
      )}
      {p.error && (
        <div id={`${id}-error`} className={f.error}>
          {p.error}
        </div>
      )}
    </>
  )

  if (reuse.off()) {
    return (
      <div className={cx(f.field, p.className)}>
        <label htmlFor={id} className={cx(f.label, p.hideLabel && 'sr-only')}>
          {p.label}
        </label>
        {textarea}
        {notes}
      </div>
    )
  }

  const showPreview = p.preview !== false && tab === 'preview' && !atRest
  // The toolbar's Image button: a block editor's, with an uploader or a word on why it has none.
  const image = variant === 'block' && (up || p.noUploadHint !== undefined)
  // A toolbar of the Image button alone (the Ask dialog's question, BAT-62): a desktop keeps it inside the box at the top right.
  const imageOnly = !atRest && !showPreview && editable && image && shown.length === 0 && folded.length === 0
  const band = atRest ? null : (
    <div className={s.bar}>
      {p.preview !== false && (
        <Tabs
          className={s.tabs}
          label="Write or preview"
          value={tab}
          onChange={(v) => setTab(v as 'write' | 'preview')}
          tabs={[
            { id: 'write', label: 'Write' },
            { id: 'preview', label: 'Preview' },
          ]}
        />
      )}
      {!showPreview && editable && (
        <div ref={bar} role="toolbar" title={toolbarName(p)} aria-controls={id} className={s.tools} onKeyDown={onBarKey} data-testid="md-toolbar">
          {(() => {
            const count = shown.length + (image ? 1 : 0) + (folded.length > 0 ? 1 : 0)
            const tab = (i: number) => (i === Math.min(focusAt, count - 1) ? 0 : -1)
            const tools = shown.map((a, i) => {
              const k = ACTIONS[a].key
              const Icon = icons[a]
              return (
                <button
                  key={a}
                  type="button"
                  className={s.tool}
                  tabIndex={tab(i)}
                  aria-label={ACTIONS[a].label}
                  aria-keyshortcuts={k ? `${mac ? 'Meta' : 'Control'}+${k.toUpperCase()}` : undefined}
                  title={k ? `${ACTIONS[a].label} (${mac ? '⌘' : 'Ctrl+'}${k.toUpperCase()})` : ACTIONS[a].label}
                  data-action={a}
                  // The textarea keeps its focus and selection under a click.
                  onMouseDown={(e) => e.preventDefault()}
                  onFocus={() => setFocusAt(i)}
                  onClick={() => run(a)}
                >
                  <Icon size={16} />
                </button>
              )
            })
            if (image) {
              const i = shown.length
              tools.push(
                <button
                  key="image"
                  type="button"
                  className={s.tool}
                  tabIndex={tab(i)}
                  aria-label={up ? (up.ticket ? `Image: attach a picture or a file to ${up.ticket}` : `Image: attach a picture or a file, sent when ${up.until}`) : 'Image: create the ticket first'}
                  title={up ? 'Attach a picture or a file' : (p.noUploadHint ?? 'Create the ticket first')}
                  aria-disabled={up ? undefined : true}
                  data-action="image"
                  onMouseDown={(e) => e.preventDefault()}
                  onFocus={() => setFocusAt(i)}
                  onClick={() => (up ? fileInput.current?.click() : setNoUpload(true))}
                >
                  <ImageIcon size={16} />
                </button>,
              )
            }
            if (folded.length > 0) {
              const i = count - 1
              tools.push(
                <button
                  key="more"
                  type="button"
                  className={s.tool}
                  tabIndex={tab(i)}
                  aria-label={`More formatting: ${folded.map((a) => ACTIONS[a].label.toLowerCase()).join(', ')}`}
                  aria-haspopup="menu"
                  aria-expanded={more}
                  data-action="more"
                  onMouseDown={(e) => e.preventDefault()}
                  onFocus={() => setFocusAt(i)}
                  onClick={() => setMore((m) => !m)}
                >
                  <Dots size={16} />
                </button>,
              )
            }
            return tools
          })()}
        </div>
      )}
      {more && folded.length > 0 && (
        <div
          role="menu"
          aria-label="More formatting"
          className={s.moreMenu}
          ref={(el) => {
            // The menu opens on its first item.
            if (el && !el.contains(document.activeElement)) el.querySelector<HTMLButtonElement>('[role="menuitem"]')?.focus()
          }}
          onKeyDown={(e) => {
            if (e.key === 'Escape') {
              e.preventDefault()
              setMore(false)
              bar.current?.querySelector<HTMLButtonElement>('[data-action="more"]')?.focus()
              return
            }
            const items = [...e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')]
            const i = items.indexOf(document.activeElement as HTMLButtonElement)
            const next = e.key === 'ArrowDown' ? (i + 1) % items.length : e.key === 'ArrowUp' ? (i - 1 + items.length) % items.length : e.key === 'Home' ? 0 : e.key === 'End' ? items.length - 1 : -1
            if (next < 0) return
            e.preventDefault()
            items[next]?.focus()
          }}
        >
          {folded.map((a) => {
            const Icon = icons[a]
            return (
              <button
                key={a}
                type="button"
                role="menuitem"
                className={s.moreItem}
                data-action={a}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  setMore(false)
                  run(a)
                }}
              >
                <Icon size={16} />
                {ACTIONS[a].label}
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
  const chips = up && up.uploads.length > 0 && (
    <UploadChips refused={up.uploads.some((u) => u.state === 'refused')}>
      {up.uploads
        .filter((u) => u.state !== 'stored' || !u.picture)
        .map((u) => (
          <UploadChip
            key={u.key}
            name={u.name}
            size={u.size}
            preview={u.preview}
            picture={u.picture}
            state={u.state}
            progress={u.progress}
            status={uploadStatus(u, up.until)}
            banned={u.problem?.status === 415 || u.problem?.status === 413}
            fix={u.state === 'refused' ? refusalFix(u) : undefined}
            onCancel={() => {
              if (u.state === 'held' && u.held) dropRef(u.held)
              up.cancel(u.key)
            }}
            onRetry={u.state === 'refused' && canRetry(u.problem) ? () => up.retry(u.key) : undefined}
            onDismiss={() => up.dismiss(u.key)}
          />
        ))}
    </UploadChips>
  )
  return (
    <div className={cx(f.field, s.editor, p.className)} data-markdown-editor="" data-variant={variant} data-tabs={p.preview === false ? 'none' : undefined} data-tools={imageOnly ? 'image' : undefined} data-quiet={p.quiet}>
      <label htmlFor={id} className={cx(f.label, p.hideLabel && 'sr-only')}>
        {p.label}
      </label>
      <div
        className={cx(s.frame, (p.error || (left !== undefined && left < 0)) && s.invalid, !editable && s.inert, dropOver && s.dropOver)}
        data-drop={up?.ticket ? `Drop to attach to ${up.ticket}` : up ? 'Drop to add it; it goes up with the ticket' : (p.noUploadHint ?? 'Create the ticket, then drop files')}
        onDragOver={editable ? onDragOver : undefined}
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDropOver(false)
        }}
        onDrop={editable ? onDrop : undefined}
      >
        {/* The tabs and the toolbar over the text; in a quiet box, under it. */}
        {!p.quiet && band}
        {showPreview ? (
          <div className={cx(s.preview, variant === 'inline' && s.previewInline)} data-testid={p.previewTestId ?? (p.testId ? `${p.testId}-preview` : undefined)} aria-label="Preview" role="region">
            {p.value.trim() ? <Markdown text={p.value} inline={variant === 'inline'} refs={previewRefs} pictureSet={up?.ticket} /> : <p className={s.empty}>Nothing to preview.</p>}
          </div>
        ) : (
          textarea
        )}
        {offered.length > 0 && (
          <ul ref={offerList} id={`${id}-offer`} role="listbox" aria-label="Members to mention" className={s.offer} data-testid="mention-offer">
            {offered.map((m, i) => (
              <li
                key={m.handle}
                id={`${id}-offer-${i}`}
                role="option"
                aria-selected={i === active}
                className={cx(s.offerRow, i === active && s.offerOn)}
                // The text keeps its focus and its caret.
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => choose(m.handle)}
              >
                <span className={s.offerName}>{m.display_name}</span>
                <span className={s.offerHandle}>@{m.handle}</span>
              </li>
            ))}
          </ul>
        )}
        {/* Said as the list opens and as the keys move: how many, and the one chosen. */}
        {p.members && (
          <div className="sr-only" aria-live="polite" data-testid="mention-offer-status">
            {offered.length > 0 ? `${offered.length} ${offered.length === 1 ? 'member' : 'members'} to mention: ${offered[active].display_name}, @${offered[active].handle}` : ''}
          </div>
        )}
        {chips}
        {up && (
          <input
            ref={fileInput}
            type="file"
            hidden
            multiple
            accept={PICK_TYPES}
            data-testid={p.testId ? `${p.testId}-file` : 'editor-file'}
            onChange={(e) => {
              startUploads([...(e.target.files ?? [])], 'pick')
              e.target.value = ''
            }}
          />
        )}
        {p.quiet && band}
        {p.footer && <div className={s.footer}>{p.footer}</div>}
      </div>
      {notes}
    </div>
  )
}

/** A refused upload's rule and fix, in the server's words, and that the text is unchanged. */
function refusalFix(u: Upload): ReactNode {
  const p = u.problem
  const rule = (p?.matches as { rule?: string }[] | undefined)?.[0]?.rule ?? (p?.rule as string | undefined)
  return (
    <>
      {rule && (
        <>
          Rule <code>{rule}</code>.{' '}
        </>
      )}
      {p?.fix ? `${p.fix} ` : ''}
      {u.picture ? 'Nothing was added to your text.' : ''}
    </>
  )
}

/**
 * The toolbar's name, with the field it formats ("Formatting: Goal"), so a
 * form with several editors has no two toolbars of one name (review q-09).
 * It is given as the toolbar's title, which names it for assistive
 * technology as aria-label would, but is not a label: a lookup of the field
 * by its label ("Goal") still finds only the field, for a voice command as
 * for a test.
 */
export function toolbarName(p: Pick<MarkdownEditorProps, 'label' | 'aria-label'>): string {
  const field = typeof p.label === 'string' || typeof p.label === 'number' ? String(p.label) : (p['aria-label'] ?? '')
  return field.trim() ? `Formatting: ${field.trim()}` : 'Formatting'
}

/**
 * Applies an edit through the browser's insertText, so it joins the undo
 * history; where insertText is missing or does something else (jsdom, an
 * old browser), the range is set directly and React told of the input.
 */
function insert(el: HTMLTextAreaElement, e: Edit) {
  const want = applyEdit(el.value, e)
  el.focus()
  el.setSelectionRange(e.from, e.to)
  let ok = false
  try {
    ok = typeof document.execCommand === 'function' && document.execCommand('insertText', false, e.insert)
  } catch {
    ok = false
  }
  let told = ok
  if (!ok) el.setRangeText(e.insert, e.from, e.to, 'end')
  if (el.value !== want) {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')?.set?.call(el, want)
    told = false
  }
  if (!told) el.dispatchEvent(new Event('input', { bubbles: true }))
  el.setSelectionRange(e.start, e.end)
}
