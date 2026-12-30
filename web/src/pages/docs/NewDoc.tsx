// New document (R344; docs/design/blend/doc-edit-b.html): a short page, the
// title and the first section, its heading and its text. Create document
// makes version 1 through doc.create and opens the document's page, where the
// next sections are added. A link opens the whole text instead
// (doc-edit-a.html), carrying what was typed. Cancel asks first when
// anything was typed.
import { useEffect, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { Link, useNavigate, useParams } from 'react-router'
import { api, call } from '../../api/client'
import { invalidate } from '../../api/useApi'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { ProblemNotice } from '../../components/ProblemNotice'
import { cx } from '../../lib/cx'
import { composeSection } from '../../lib/docEdit'
import { useDraft, useShellAsks } from '../../lib/drafts'
import { Button } from '../../ui/Button'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { TextField } from '../../ui/TextField'
import de from './SectionEdit.module.css'
import w from './WholeText.module.css'

/** What a section holds (internal/doc/split.go's MaxSectionBytes). */
const SECTION_BYTES = 16 << 10

export function NewDocPage() {
  const { ws = '' } = useParams()
  const wsLabel = useWorkspaceLabel(ws)
  const navigate = useNavigate()
  const [title, setTitle] = useState('')
  const [heading, setHeading] = useState('')
  const [body, setBody] = useState('')
  const [errs, setErrs] = useState<{ title?: string; heading?: string }>({})
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<unknown>()
  const keep = useRef<HTMLDivElement>(null)
  const changed = title.trim() !== '' || heading.trim() !== '' || body.trim() !== ''
  // Leaving the page while it has changes asks first (R361); the whole text's link carries the typing.
  useDraft(changed && !busy)
  const back = `/w/${ws}/docs`
  // What the whole text starts with when the link is followed.
  const carried = { title, text: heading.trim() || body.trim() ? composeSection(2, heading, body) : undefined }

  // The ask's buttons go: focus goes back to the editor, not to the page.
  const keepEditing = () => {
    flushSync(() => setAsking(false))
    document.getElementById('new-title')?.focus()
  }
  useShellAsks(() => asking && keepEditing())
  useEffect(() => {
    if (asking) keep.current?.querySelector('button')?.focus()
  }, [asking])

  const create = async () => {
    const e = { title: title.trim() ? undefined : 'Write a title.', heading: heading.trim() ? undefined : 'Write a heading: a section starts with one.' }
    setErrs(e)
    if (e.title || e.heading) return
    setBusy(true)
    setErr(undefined)
    try {
      const r = await call(() => api.POST('/v1/workspaces/{ws}/docs', { params: { path: { ws } }, body: { title: title.trim(), text: composeSection(2, heading, body) } }))
      invalidate((k) => k.startsWith('doc.'))
      navigate(`/w/${ws}/docs/${r.doc}`)
    } catch (e2) {
      setErr(e2)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Page title="New document" titleClassName={w.dTitle} docTitle={`New document · Docs · ${wsLabel}`} testid="doc-new-page" crumbs={[{ label: wsLabel, to: `/w/${ws}/board` }, { label: 'Docs', to: back }, { label: 'New document' }]}>
      <div className={cx(w.main, w.short)}>
        <TextField id="new-title" label="Title" className={w.titleIn} value={title} error={errs.title} maxLength={200} autoFocus onChange={(e) => setTitle(e.target.value)} />
        <TextField id="new-heading" label="First section" className={w.headIn} value={heading} error={errs.heading} maxLength={200} onChange={(e) => setHeading(e.target.value)} />
        <MarkdownEditor id="new-text" label="Its text" value={body} onChange={setBody} maxBytes={SECTION_BYTES} rows={6} noUploadHint="Create the document, then put in pictures." hint="Add the next sections on the document’s page." testId="doc-new-text" />
        <p className={w.instead}>
          <Link to={`/w/${ws}/docs/new/whole`} state={carried} data-keeps-draft>
            Write or paste the whole text instead
          </Link>
        </p>
        <div className={de.save}>
          <p className={cx(de.ver, w.grow)}>Version 1 when you create it</p>
          {asking ? (
            <div ref={keep} className={de.discard} role="alertdialog" aria-labelledby="new-discard" data-testid="doc-edit-discard">
              <span id="new-discard">Discard your text?</span>
              <Button onClick={keepEditing}>Keep editing</Button>
              <Button variant="danger" onClick={() => navigate(back)}>
                Discard
              </Button>
            </div>
          ) : (
            // Keyed, as in SectionEdit: the ask's buttons are new, not Create document restyled.
            <div key="acts" className={de.acts}>
              <Button onClick={() => (changed ? setAsking(true) : navigate(back))} disabled={busy}>
                Cancel
              </Button>
              <Button variant="primary" busy={busy} onClick={() => void create()} data-testid="doc-new-create">
                Create document
              </Button>
            </div>
          )}
        </div>
        {err !== undefined && <ProblemNotice error={err} title="Not created" />}
      </div>
    </Page>
  )
}
