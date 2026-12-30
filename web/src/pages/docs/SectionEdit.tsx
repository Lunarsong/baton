// Writing a section in place (R344; docs/design/blend/doc-edit-b.html): a
// section's Edit turns it into the house editor where it sits, its heading
// and its text, with a note and Save section; its Needs updating mark and
// its comments stay beside it, drawn by the page. Add a section opens a new
// one the same way after the section it sits under. Cancel asks first when
// anything changed. doc.save takes the whole text, so the section goes into
// the text of the version read (lib/docEdit); when someone saved meanwhile
// and only other sections changed, it is sent again onto their version;
// when the same section changed, theirs shows beside yours and nothing is
// saved until the person chooses.
import { useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { api, call } from '../../api/client'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { RedactedUnder } from '../../components/RedactedUnder'
import { Pencil, Plus, Warning } from '../../icons'
import type { AttachmentInfo } from '../../lib/attachments'
import { cx } from '../../lib/cx'
import { bothChanged, carryOver, composeSection, partOf, saveChange, sentenceWords, wordMarks, type Base, type Change, type Part } from '../../lib/docEdit'
import { readWhole, sectionBody, type DocSection } from '../../lib/docs'
import { useDraft, useShellAsks } from '../../lib/drafts'
import { redactedUnder } from '../../lib/redacted'
import { useUploads } from '../../lib/uploads'
import { Button } from '../../ui/Button'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { TextField } from '../../ui/TextField'
import de from './SectionEdit.module.css'

/** What is being written: a section, or a new one after a section. */
export type Editing = { kind: 'edit'; id: string } | { kind: 'add'; after: string }

/** A section's limit (16 KB, design-docs plan section 3). */
const SECTION_BYTES = 16 << 10

/** The editing section's marks: an inset accent line, as doc-edit-b.html draws it. */
export const editingClass = de.editing

/** A section's Edit, in its heading's end (doc-edit-b.html). */
export function EditButton({ n, onEdit }: { n: number; onEdit: () => void }) {
  return (
    <Button variant="ghost" size="sm" icon={<Pencil size={14} />} aria-label={`Edit section ${n}`} onClick={onEdit} data-testid="doc-section-edit">
      Edit
    </Button>
  )
}

/** Add a section, under a section's text (doc-edit-b.html). */
export function AddSection({ n, onAdd }: { n: number; onAdd: () => void }) {
  return (
    <button className={de.add} type="button" aria-label={`Add a section after section ${n}`} onClick={onAdd} data-testid="doc-add-section">
      <Plus size={14} />
      Add a section
    </button>
  )
}

interface Props {
  ws: string
  doc: string
  version: number
  sections: readonly DocSection[]
  target: Editing
  refs?: readonly AttachmentInfo[]
  /** Closes the editor; saved says the document changed and the page reads it again. */
  onClose: (saved: boolean) => void
  /** Tells the page whether anything changed, and the heading as written (the outline's New row). */
  onDraft?: (d: { changed: boolean; heading: string }) => void
  /** Another Edit or Add a section waits on this editor's ask: Keep editing stays, Discard switches. */
  switching?: { onKeep: () => void; onDiscard: () => void }
}

/** The outline's tag on the section being written: "Editing" or "New, not saved" (doc-edit-b.html). */
export const tagClass = de.tag

/** A new section, in place after the section it was asked after. */
export function NewSection(p: Props & { className?: string; after: number }) {
  return (
    <section id="doc-new-section" className={cx(p.className, de.editing)} aria-label={`A new section after section ${p.after}`} data-testid="doc-section-new" data-editing="true">
      <SectionEditor {...p} />
    </section>
  )
}

function baseOf(version: number, by: string | undefined, sections: readonly DocSection[]): Base {
  return { version, by, parts: sections.map((x) => partOf(x.outline, x.text)) }
}

/**
 * Whether a redaction took out the text of the version an edit began from,
 * while it is still the document's newest: its first section then reads
 * otherwise. Asked before each save, which sends every section as it was
 * read: the page may not have heard of the redaction yet.
 */
export async function redactedSince(ws: string, doc: string, version: number, first: Part | undefined): Promise<boolean> {
  const read = (query: { section?: string; version?: number }) => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc }, query } }))
  if (!first || (await read({})).version !== version) return false
  return ((await read({ section: first.id, version })).text ?? '') !== first.text
}

export function SectionEditor({ ws, doc, version, sections, target, refs, onClose, onDraft, switching }: Props) {
  const x = target.kind === 'edit' ? sections.find((y) => y.outline.id === target.id) : undefined
  const anchor = target.kind === 'add' ? sections.find((y) => y.outline.id === target.after) : undefined
  const n = x?.n ?? (anchor ? anchor.n + 1 : sections.length + 1)
  const [level] = useState(() => (x ?? anchor)?.outline.level ?? 2)
  const read = { heading: x?.outline.heading ?? '', body: x?.body.trimEnd() ?? '' }
  const [was, setWas] = useState(read)
  const [base, setBase] = useState<Base>(() => baseOf(version, undefined, sections))
  // A section removed meanwhile and carried over comes back after this section (null: first).
  const [carried, setCarried] = useState<string | null>()
  const [heading, setHeading] = useState(was.heading)
  const [body, setBody] = useState(was.body)
  const [note, setNote] = useState('')
  const [headingErr, setHeadingErr] = useState<string>()
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<unknown>()
  const [refused, setRefused] = useState<{ next: Base; theirs?: Part }>()
  const [redacted, setRedacted] = useState(false)
  // The version read again with another text was redacted: a save puts the
  // section into that text, never into the words it had.
  useEffect(() => {
    const next = baseOf(version, base.by, sections)
    if (version !== base.version || next.parts.every((p, i) => p.text === base.parts[i]?.text)) return
    const r = redactedUnder(was, read, { heading, body: body.trimEnd() === was.body ? was.body : body })
    setBase(next)
    setWas(read)
    setHeading(r.draft.heading)
    setBody(r.draft.body)
    if (r.told) setRedacted(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a read that arrives does this, never what is typed
  }, [version, sections])
  const keep = useRef<HTMLDivElement>(null)
  const changed = heading !== was.heading || body.trimEnd() !== was.body || note.trim() !== ''
  const id = target.kind === 'edit' ? target.id : `new-${target.after}`
  const textLabel = target.kind === 'add' ? 'The new section’s text' : `Section ${n}’s text`
  // A picture pasted, dropped or picked goes to the document's ticket, as a ticket form's does;
  // leaving without saving withdraws it.
  const pics = useUploads(doc)
  // Leaving the page while it has changes asks first (R361).
  useDraft(changed && !busy)
  const askOpen = asking || !!switching
  // A refused save: Save section's button is gone, so the focus goes to what was refused.
  const refusedAt = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (refused) refusedAt.current?.focus()
  }, [refused])

  useEffect(() => {
    if (askOpen) keep.current?.querySelector('button')?.focus()
  }, [askOpen])

  useEffect(() => {
    onDraft?.({ changed, heading })
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the page's setter; it reports on change only
  }, [changed, heading])

  const close = (saved: boolean) => {
    onClose(saved)
    // Focus goes back to the button that opened the editor.
    const back = target.kind === 'edit' ? `[data-section="${target.id}"] [data-testid="doc-section-edit"]` : `[data-section="${target.after}"] [data-testid="doc-add-section"]`
    setTimeout(() => document.querySelector<HTMLElement>(back)?.focus(), 0)
  }

  const cancel = () => (changed ? setAsking(true) : close(false))
  const keepEditing = () => {
    flushSync(() => {
      setAsking(false)
      switching?.onKeep()
    })
    // The ask's buttons go: focus goes back to the editor, not to the page.
    document.getElementById(`${id}-text`)?.focus()
  }
  useShellAsks(() => askOpen && keepEditing())

  const save = async () => {
    if (!heading.trim()) {
      setHeadingErr('Write a heading: a section starts with one.')
      return
    }
    setHeadingErr(undefined)
    const text = composeSection(level, heading, body)
    const c: Change = target.kind === 'add' ? { kind: 'add', after: target.after, text } : carried !== undefined ? { kind: 'add', after: carried, text } : { kind: 'edit', id: target.id, text }
    const part = c.kind === 'edit' ? base.parts.find((p) => p.id === c.id) : undefined
    const before = part?.headed ?? part?.text
    // Nothing changed: no empty version.
    if (before !== undefined && before.trimEnd() === text.trimEnd() && !note.trim()) return close(false)
    const sent = note.trim() || (c.kind === 'add' ? `Added: ${heading.trim()}` : undefined)
    setBusy(true)
    setErr(undefined)
    try {
      if (await redactedSince(ws, doc, base.version, base.parts[0])) {
        setRedacted(true)
        return invalidate(`doc.read:${ws}:${doc}`)
      }
      const r = await saveChange(
        {
          save: (t, expected) => call(() => api.PUT('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc } }, body: { text: t, expected_version: expected, ...(sent ? { note: sent } : {}) } })),
          read: async () => {
            const w = await readWhole((section, v) => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc }, query: { ...(section ? { section } : {}), ...(v ? { version: v } : {}) } } })))
            return baseOf(w.head.version, w.head.saved_by, w.sections)
          },
        },
        base,
        c,
      )
      if ('saved' in r) {
        // Saved: the pictures it cites stay; any it no longer cites are withdrawn.
        pics.markSent()
        void pics.keepCited(text)
        close(true)
      } else setRefused({ next: r.refused, theirs: r.theirs })
    } catch (e) {
      setErr(e)
    } finally {
      setBusy(false)
    }
  }

  const carry = () => {
    if (!refused || target.kind !== 'edit') return
    const c = carryOver(base, refused.next, { kind: 'edit', id: target.id, text: '' })
    if (c.kind === 'add') setCarried(c.after)
    setBase(refused.next)
    setRefused(undefined)
  }

  // Cancel's ask, and another Edit's or Add a section's while this one has changes.
  const ask = (
    <div ref={keep} className={de.discard} role="alertdialog" aria-labelledby={`${id}-discard`} data-testid="doc-edit-discard">
      <span id={`${id}-discard`}>Discard your text?</span>
      <Button onClick={keepEditing}>Keep editing</Button>
      <Button variant="danger" onClick={() => (switching ? switching.onDiscard() : close(false))}>
        Discard
      </Button>
    </div>
  )

  if (refused && target.kind === 'edit') {
    const mineWas = sectionBody(base.parts.find((p) => p.id === target.id)?.text)
    const theirs = refused.theirs ? sectionBody(refused.theirs.text) : undefined
    const by = refused.next.by ?? 'Someone'
    const both = theirs === undefined ? undefined : bothChanged(mineWas, theirs, body)
    return (
      <div className={de.main}>
        <div ref={refusedAt} tabIndex={-1} className={de.refused} data-testid="doc-edit-refused">
          <div className={de.notice} role="alert">
            <Warning size={16} />
            <p>
              <b>{theirs === undefined ? `Not saved: section ${n} was removed while you wrote.` : `Not saved: section ${n} changed while you wrote.`}</b>{' '}
              {theirs === undefined ? `${by} saved version ${refused.next.version} without it.` : `${by} saved version ${refused.next.version}, which changes this section.`} Yours is kept.
            </p>
          </div>
          <div className={de.dd}>
            <div className={de.ddH}>
              <span className={de.n}>{n}</span>
              <b>{heading || was.heading}</b>
              <span className={de.ddEnd}>against version {base.version}</span>
            </div>
            <div className={de.sbs}>
              <div data-testid="doc-edit-theirs">
                <span className={de.colH}>{`Version ${refused.next.version}, ${by}’s`}</span>
                <p>{theirs === undefined ? 'Removed.' : <Marks before={mineWas} after={theirs} />}</p>
              </div>
              <div data-testid="doc-edit-yours">
                <span className={de.colH}>Yours</span>
                <p>
                  <Marks before={mineWas} after={body} />
                </p>
              </div>
            </div>
          </div>
          <div className={de.row}>
            <p className={de.grow}>{theirs === undefined ? `Carry mine over puts it back as section ${n}.` : both !== undefined ? `Both changed ${sentenceWords(both)}.` : 'Both changed this section.'}</p>
            {switching ? (
              ask
            ) : (
              <>
                <Button onClick={() => close(true)}>Keep theirs</Button>
                <Button variant="primary" onClick={carry}>
                  Carry mine over
                </Button>
              </>
            )}
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className={de.main}>
      <p className={de.ver}>
        {target.kind === 'add' ? (
          <span>
            <b>New section</b> after section {n - 1}
          </span>
        ) : (
          <span>
            <b>Section {n}</b> of version {base.version}
          </span>
        )}
      </p>
      <TextField
        id={`${id}-heading`}
        label="Heading"
        hideLabel
        className={de.headIn}
        value={heading}
        error={headingErr}
        autoFocus
        maxLength={200}
        onChange={(e) => setHeading(e.target.value)}
        data-testid="doc-edit-heading"
      />
      <MarkdownEditor
        id={`${id}-text`}
        label={textLabel}
        hideLabel
        value={body}
        onChange={setBody}
        maxBytes={SECTION_BYTES}
        rows={6}
        refs={refs}
        uploader={pics}
        testId="doc-edit-text"
      />
      <RedactedUnder told={redacted} />
      <div className={de.save}>
        <TextField id={`${id}-note`} label="What changed" className={de.note} value={note} maxLength={500} placeholder={target.kind === 'add' && heading.trim() ? `Added: ${heading.trim()}` : undefined} onChange={(e) => setNote(e.target.value)} />
        {askOpen ? (
          ask
        ) : (
          // Keyed, so the ask's buttons are new ones, not Save restyled: Save's
          // blue would fade out under Keep editing's words for 120 ms.
          <div key="acts" className={de.acts}>
            <Button onClick={cancel} disabled={busy}>
              Cancel
            </Button>
            <Button variant="primary" busy={busy} disabled={pics.busy} onClick={() => void save()} data-testid="doc-edit-save">
              {target.kind === 'add' ? 'Add section' : 'Save section'}
            </Button>
          </div>
        )}
      </div>
      {err !== undefined && <ProblemNotice error={err} title="Not saved" />}
    </div>
  )
}

/** after's words against before's, marked; side keeps one side's: what before had (taken out) or what after has (put in). */
export function Marks({ before, after, side }: { before: string; after: string; side?: 'before' | 'after' }) {
  return (
    <>
      {wordMarks(before, after).map((m, i) =>
        (side === 'before' && m.mark === 'ins') || (side === 'after' && m.mark === 'del') ? null : m.mark === 'ins' ? (
          <ins key={i}>
            <span className={de.sr}>Put in: </span>
            {m.text}
          </ins>
        ) : m.mark === 'del' ? (
          <del key={i}>
            <span className={de.sr}>Taken out: </span>
            {m.text}
          </del>
        ) : (
          <span key={i}>{m.text}</span>
        ),
      )}
    </>
  )
}
