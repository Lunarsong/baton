// Editing the summary in place (slice 2a plan, section 6): e or Edit gives
// the four fields with Write and Preview tabs and the characters left
// (appendix C1), and the status's confidence tag and evidence. Each field
// is the shared markdown editor (ruling R52): goal, status and next step
// inline, notes a block; Preview shows the four together, as the ticket
// will. Cmd or
// Ctrl+Enter saves; Esc cancels, asking first when something changed. A
// save names only what changed from the version edited. Conflicts work as
// the ticket's edit form does (e2e/19-conflict.spec.ts): a live notice when
// the summary changes underneath, a refused save naming who changed it, and
// Reload, which takes the newest summary and keeps the draft of every field
// the user changed.
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { flushSync } from 'react-dom'
import { api, ApiError, call } from '../../api/client'
import { useDraft, useShellAsks } from '../../lib/drafts'
import { getSummary } from '../../api/queries'
import type { SummaryView } from '../../api/types'
import { Markdown } from '../../components/Markdown'
import { ProblemNotice } from '../../components/ProblemNotice'
import { actorShort, limitText } from '../../lib/format'
import { conflictText } from '../../lib/problem'
import { changedFields, charsLeft, checkDraft, draftOf, EVIDENCE_HINT, EVIDENCE_PLACEHOLDER, rebase, SUMMARY_FIELDS, SUMMARY_LABELS, SUMMARY_LIMITS, summaryPatch, type SummaryDraft, type SummaryField } from '../../lib/summary'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { Shortcut } from '../../ui/Shortcut'
import { Select } from '../../ui/Select'
import { Loading } from '../../ui/Spinner'
import { Tabs } from '../../ui/Tabs'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { wsOfTicket } from '../../lib/current'
import { useMentionable } from '../../lib/useMentionable'
import { mergeRefs, type AttachmentInfo } from '../../lib/attachments'
import { useUploads } from '../../lib/uploads'
import { CiteAttachment } from './CiteAttachment'
import { TextArea } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { noteUnknownMentions } from '../../lib/mentions'
import s from './SummaryEditor.module.css'
import { StickyActions } from '../../ui/StickyActions'
import { RedactedUnder } from '../../components/RedactedUnder'
import { overRedacted, redactedUnder, saidRedacted, useOnRedaction } from '../../lib/redacted'

export interface SummaryEditorProps {
  ticket: string
  /** The summary as the page last read it: its version shows a change made while editing. */
  latest: SummaryView | undefined
  onSaved: () => void
  onCancel: () => void
  /** Told whether the draft differs from the summary edited: the board's in-place panel asks before closing over it (the owner's report F2). */
  onDirty?: (dirty: boolean) => void
}

const rows: Record<SummaryField, number> = { goal: 2, status: 3, next_step: 2, notes: 6 }

export function SummaryEditor({ ticket, latest, onSaved, onCancel, onDirty }: SummaryEditorProps) {
  const [base, setBase] = useState<SummaryView & { refs?: AttachmentInfo[] }>()
  const [loadError, setLoadError] = useState<unknown>()
  useEffect(() => {
    let live = true
    getSummary(ticket).then(
      (v) => live && setBase(v),
      (e) => live && setLoadError(e),
    )
    return () => {
      live = false
    }
  }, [ticket])
  if (loadError) return <ProblemNotice error={loadError} title="The summary could not be read." />
  if (!base) return <Loading what="Reading the summary" />
  return <Editor ticket={ticket} first={base} latest={latest} onSaved={onSaved} onCancel={onCancel} onDirty={onDirty} />
}

function Editor({ ticket, first, latest, onSaved, onCancel, onDirty }: SummaryEditorProps & { first: SummaryView & { refs?: AttachmentInfo[] } }) {
  const [base, setBase] = useState(first)
  // Typing "@" in any field offers the workspace's members, as the composer does (BAT-67).
  const offered = useMentionable(wsOfTicket(ticket))
  const [baseDraft, setBaseDraft] = useState(() => draftOf(first))
  const [draft, setDraft] = useState<SummaryDraft>(() => draftOf(first))
  const [tab, setTab] = useState<'write' | 'preview'>('write')
  const [checked, setChecked] = useState(false)
  // Read again after a redaction, which leaves its version as it was.
  const [read, setRead] = useState(first)
  const [redacted, setRedacted] = useState(false)
  const readAgain = () => getSummary(ticket).then(setRead, () => undefined)
  useOnRedaction(() => void readAgain())
  useEffect(() => {
    if (read === base || read.version !== base.version) return
    const now = draftOf(read)
    const r = redactedUnder(baseDraft, now, draft)
    setBase(read)
    setBaseDraft(now)
    setDraft(r.draft)
    if (r.told) setRedacted(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a read that arrives does this, never what is typed
  }, [read])
  const [asking, setAsking] = useState(false)
  const idem = useIdemKey()
  const toast = useToast()
  const form = useRef<HTMLFormElement>(null)
  // A picture pasted into the description uploads to the ticket; saving
  // keeps what the description cites, and leaving unsaved withdraws it.
  const uploads = useUploads(ticket)
  const errors = checkDraft(draft)
  const previewRefs = useMemo(
    () => mergeRefs(first.refs, uploads.uploads.filter((u) => u.ack && u.picture).map((u): AttachmentInfo => ({ id: u.ack!.id, ticket, state: u.ack!.state === 'withdrawn' ? 'withdrawn' : u.ack!.state }))),
    [first.refs, uploads.uploads, ticket],
  )
  const changed = changedFields(baseDraft, draft)
  const changedUnder = latest && latest.version > base.version
  const dirty = changed.length > 0
  useLayoutEffect(() => {
    onDirty?.(dirty)
  }, [dirty, onDirty])
  useLayoutEffect(() => () => onDirty?.(false), [onDirty])

  // The goal takes focus, the caret after its text, to add to it.
  useEffect(() => {
    const ta = form.current?.querySelector<HTMLTextAreaElement>('textarea')
    ta?.focus()
    ta?.setSelectionRange(ta.value.length, ta.value.length)
  }, [])

  const save = useSubmit(async () => {
    setChecked(true)
    if (Object.keys(errors).length) return
    const patch = summaryPatch(baseDraft, draft)
    if (Object.keys(patch).length === 0) {
      onCancel()
      return
    }
    try {
      const r = await call(() =>
        api.PATCH('/v1/tickets/{key}/summary', { params: { path: { key: ticket } }, body: { expected_version: base.version, idempotency_key: idem.get(), ...patch, ...overRedacted(...Object.keys(patch).map((k) => (base as Record<string, unknown>)[k])) } }),
      )
      idem.settle()
      await uploads.keepCited(draft.notes)
      toast(r.unchanged ? 'Nothing changed in the summary.' : `Summary saved (version ${r.summary.version}).`, 'success')
      noteUnknownMentions(toast, r)
      onSaved()
    } catch (e) {
      idem.settle(e)
      if (!saidRedacted(e)) throw e
      setRedacted(true)
      await readAgain()
    }
  })

  useDraft(dirty && !save.busy)
  useShellAsks(() => flushSync(() => setAsking(false)))

  const conflict = save.error instanceof ApiError && save.error.code === 'version_conflict'
  // A refusal shows at the top of the form, which a long edit has scrolled away: it is brought into view.
  const notice = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (save.error) notice.current?.scrollIntoView({ block: 'nearest' })
  }, [save.error])

  async function reload() {
    const newest = await getSummary(ticket)
    const next = draftOf(newest)
    setDraft(rebase(baseDraft, draft, next))
    setBaseDraft(next)
    setBase(newest)
    save.setError(undefined)
  }

  function cancel() {
    if (changed.length > 0 && !asking) {
      setAsking(true)
      return
    }
    onCancel()
  }

  // Esc cancels while focus is outside the form too (on the page), but
  // never under an open dialog, which Esc closes first.
  const cancelRef = useRef<() => void>(() => {})
  cancelRef.current = () => (asking ? setAsking(false) : cancel())
  useEffect(() => {
    const onDoc = (e: globalThis.KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || document.querySelector('dialog[open]')) return
      if (form.current?.contains(e.target as Node)) return
      e.preventDefault()
      cancelRef.current()
    }
    document.addEventListener('keydown', onDoc)
    return () => document.removeEventListener('keydown', onDoc)
  }, [])

  function onKeyDown(e: KeyboardEvent<HTMLFormElement>) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault()
      void save.run()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      if (asking) setAsking(false)
      else cancel()
    }
  }

  const set = (k: keyof SummaryDraft, v: string) => setDraft((d) => ({ ...d, [k]: v }))

  return (
    <form
      ref={form}
      className={s.editor}
      data-block="summary"
      data-testid="summary-editor"
      aria-label="Edit the summary"
      noValidate
      onKeyDown={onKeyDown}
      onSubmit={(e) => {
        e.preventDefault()
        void save.run()
      }}
    >
      <div className={s.head}>
        <h2 className={s.title}>Edit the summary</h2>
        <span className={s.version}>version {base.version}</span>
      </div>
      <div ref={notice} className={s.notice}>
        {conflict ? (
          <div role="alert" className={s.conflict} data-testid="summary-conflict">
            <p>{conflictText('The summary', (save.error as ApiError).problem)}</p>
            <Button onClick={() => void reload()} data-testid="summary-reload">
              Reload, keeping my changes
            </Button>
          </div>
        ) : (
          <ProblemNotice error={save.error} />
        )}
      </div>
      {changedUnder && !conflict && (
        <p role="status" className={s.changedUnder} data-testid="summary-changed-under">
          The summary changed while you were editing (now version {latest!.version}
          {latest!.edited ? `, by ${actorShort(latest!.edited.by)}` : ''}). Saving will be refused; Reload keeps your changes.{' '}
          <button type="button" className={s.inlineButton} onClick={() => void reload()}>
            Reload now
          </button>
        </p>
      )}
      <Tabs
        label="Summary editor"
        value={tab}
        onChange={(v) => setTab(v as 'write' | 'preview')}
        tabs={[
          { id: 'write', label: 'Write' },
          { id: 'preview', label: 'Preview' },
        ]}
      />
      {tab === 'write' ? (
        <div className={s.fields}>
          {SUMMARY_FIELDS.map((f) => (
            <div key={f}>
              <MarkdownEditor
                apiField={`summary.update ${f}`}
                variant={f === 'notes' ? 'block' : 'inline'}
                preview={false}
                label={SUMMARY_LABELS[f]}
                name={f}
                rows={rows[f]}
                className={s.field}
                value={draft[f]}
                onChange={(v) => set(f, v)}
                hint={<Left field={f} text={draft[f]} />}
                error={checked ? errors[f] : undefined}
                testId={`edit-${f}`}
                members={offered}
                uploader={f === 'notes' ? uploads : undefined}
                refs={f === 'notes' ? first.refs : undefined}
              />
              {f === 'status' && (
                <div className={s.statusMeta}>
                  <Select
                    label="Status confidence"
                    name="status_confidence"
                    value={draft.status_confidence}
                    onChange={(e) => set('status_confidence', e.target.value)}
                    options={[{ value: '', label: 'No confidence given' }, 'verified', 'inferred', 'assumed']}
                    hint="Verified needs evidence."
                  />
                  <div className={s.evidence}>
                    <TextArea
                      label="Status evidence"
                      name="status_evidence"
                      rows={2}
                      value={draft.status_evidence}
                      onChange={(e) => set('status_evidence', e.target.value)}
                      placeholder={EVIDENCE_PLACEHOLDER}
                      hint={EVIDENCE_HINT}
                      error={checked || draft.status_confidence === 'verified' ? errors.status_evidence : undefined}
                    />
                    <CiteAttachment
                      ticket={ticket}
                      cited={draft.status_evidence.split('\n').map((l) => l.trim())}
                      onCite={(id) => set('status_evidence', draft.status_evidence.trim() ? `${draft.status_evidence.replace(/\s+$/, '')}\n${id}` : id)}
                    />
                  </div>
                </div>
              )}
            </div>
          ))}
        </div>
      ) : (
        <dl className={s.preview} data-testid="summary-preview">
          {SUMMARY_FIELDS.map((f) => (
            <div key={f}>
              <dt>{SUMMARY_LABELS[f]}</dt>
              <dd>{draft[f] ? <Markdown text={draft[f]} inline={f !== 'notes'} refs={previewRefs} pictureSet={ticket} mentions={wsOfTicket(ticket)} /> : <span className={s.muted}>Not set.</span>}</dd>
            </div>
          ))}
        </dl>
      )}
      <RedactedUnder told={redacted} />
      {asking ? (
        <div className={s.ask} role="alertdialog" aria-label="Discard your changes?" data-testid="summary-discard">
          <p>Discard your changes to {changed.map((k) => (k in SUMMARY_LABELS ? SUMMARY_LABELS[k as SummaryField] : 'the status tag or evidence').toLowerCase()).join(', ')}?</p>
          <div className={s.actions}>
            <Button onClick={() => setAsking(false)} data-autofocus="">
              Keep editing
            </Button>
            <Button variant="danger" onClick={onCancel}>
              Discard
            </Button>
          </div>
        </div>
      ) : (
        // Pinned on a phone, so Save is in reach from the Goal (round 3, R3-11).
        <StickyActions className={s.actions}>
          <span className={s.keys}>
            <Shortcut keys={['Mod+Enter']} /> saves · <Shortcut keys={['Esc']} /> cancels
          </span>
          <Button onClick={cancel}>Cancel</Button>
          <Button type="submit" variant="primary" busy={save.busy} data-testid="summary-save">
            Save summary
          </Button>
        </StickyActions>
      )}
    </form>
  )
}

function Left({ field, text }: { field: SummaryField; text: string }) {
  const left = charsLeft(field, text)
  return (
    <span data-testid={`left-${field}`} className={left < 0 ? s.over : undefined}>
      {limitText(left, SUMMARY_LIMITS[field])} Markdown.
    </span>
  )
}
