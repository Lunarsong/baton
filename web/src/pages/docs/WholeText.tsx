// The whole text (R344; docs/design/blend/doc-edit-a.html): a document's
// whole text in the house editor, from the head's More, for moving, merging
// or renaming several sections at once; and a new document's whole text, from
// New document's link. The title is the page's heading, since doc.save takes
// no title; beside the editor, from 1000 px, the sections its headings make.
// Save sends doc.save with a note against the version read, and Cancel asks
// first when anything changed. A save refused because someone saved
// meanwhile keeps the text, names the sections they changed, and opens their
// version to write on, with the text not saved kept below to copy. The list
// beside the text marks the section the caret is in; a section clicked there
// takes the caret to its heading.
import { useEffect, useMemo, useRef, useState, type SyntheticEvent } from 'react'
import { flushSync } from 'react-dom'
import { useLocation, useNavigate, useParams } from 'react-router'
import { api, call } from '../../api/client'
import { invalidate, reread, useApi } from '../../api/useApi'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { ProblemNotice } from '../../components/ProblemNotice'
import { RedactedUnder } from '../../components/RedactedUnder'
import { Clock, Comment, Copy, Warning } from '../../icons'
import type { AttachmentInfo } from '../../lib/attachments'
import { cx } from '../../lib/cx'
import { hasMarks, headingStarts, isVersionConflict, mergeWhole, pictureAt, type Base } from '../../lib/docEdit'
import { changedWords, readWhole, type DocRead, type DocSection } from '../../lib/docs'
import { useNow } from '../../lib/hooks'
import { useDraft, useShellAsks } from '../../lib/drafts'
import { overRedacted, redactedUnder, saidRedacted } from '../../lib/redacted'
import { useUploads } from '../../lib/uploads'
import { Button } from '../../ui/Button'
import { ErrorState } from '../../ui/ErrorState'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { Skeleton } from '../../ui/Skeleton'
import { TextArea, TextField } from '../../ui/TextField'
import { Marks } from './SectionEdit'
import de from './SectionEdit.module.css'
import w from './WholeText.module.css'

/** What a version holds (internal/doc/split.go's MaxVersionBytes). */
const VERSION_BYTES = 256 << 10

/** How far down a textarea the line holding offset at starts, measured on a copy laid out as the field is. */
function lineTop(t: HTMLTextAreaElement, at: number): number {
  const cs = getComputedStyle(t)
  const copy = document.createElement('div')
  for (const k of ['paddingTop', 'paddingRight', 'paddingBottom', 'paddingLeft', 'fontFamily', 'fontSize', 'fontWeight', 'lineHeight', 'letterSpacing', 'wordSpacing', 'tabSize'] as const) copy.style[k] = cs[k]
  Object.assign(copy.style, { position: 'absolute', visibility: 'hidden', top: '0', left: '-9999px', boxSizing: 'border-box', width: `${t.clientWidth}px`, whiteSpace: 'pre-wrap', overflowWrap: 'break-word' })
  copy.textContent = t.value.slice(0, at)
  const end = copy.appendChild(document.createElement('span'))
  end.textContent = '​'
  document.body.appendChild(copy)
  const top = end.offsetTop - parseFloat(cs.paddingTop)
  copy.remove()
  return Math.max(0, top)
}

interface Read {
  head: DocRead
  sections: DocSection[]
}

function readDoc(ws: string, doc: string): Promise<Read> {
  return readWhole((section, version) => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc }, query: { ...(section ? { section } : {}), ...(version ? { version } : {}) } } })))
}

const textOf = (r: Read) => r.sections.map((x) => x.text).join('')

const baseOf = (r: Read): Base => ({ version: r.head.version, by: r.head.saved_by ?? undefined, parts: r.sections.map((x) => ({ id: x.outline.id, text: x.text })) })

/** 1, 2 and 3. */
const and = (xs: readonly (string | number)[]) => (xs.length < 2 ? xs.join('') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`)

/** A document's whole text (/w/:ws/docs/:key/edit), or a new one's (/w/:ws/docs/new/whole). */
export function WholeTextPage() {
  const { ws = '', key } = useParams()
  const wsLabel = useWorkspaceLabel(ws)
  // Each visit reads the version as it is now, not a cached one.
  const [visit] = useState(() => Date.now())
  const doc = useApi(ws && key ? `doc.whole:${ws}:${key}:${visit}` : null, () => readDoc(ws, key!))
  const title = key ? (doc.data?.head.title ?? key) : 'New document'
  const head = {
    title,
    titleClassName: w.dTitle,
    docTitle: `${key ? `Edit · ${title}` : 'New document'} · Docs · ${wsLabel}`,
    testid: 'doc-whole-page',
    crumbs: [{ label: wsLabel, to: `/w/${ws}/board` }, { label: 'Docs', to: `/w/${ws}/docs` }, ...(key ? [{ label: title, to: `/w/${ws}/docs/${key}` }, { label: 'Edit' }] : [{ label: 'New document' }])],
  }
  // Refused as it is read again, as after a redaction, the editor stays with what was typed: a save reads it again first.
  if (key && doc.error && !doc.data) return <Page {...head}><ErrorState error={doc.error} what="the document" onRetry={() => void doc.reload()} /></Page>
  if (key && !doc.data) return <Page {...head}><Skeleton what="the document" kind="rows" rows={6} /></Page>
  return (
    <Page {...head}>
      <WholeText ws={ws} doc={key} read={doc.data} />
    </Page>
  )
}

function WholeText({ ws, doc, read }: { ws: string; doc?: string; read?: Read }) {
  const navigate = useNavigate()
  const carried = useLocation().state as { title?: string; text?: string } | null
  const now = useNow(60_000)
  const [base, setBase] = useState(read)
  const start = base ? textOf(base) : (carried?.text ?? '## ')
  const [title, setTitle] = useState(carried?.title ?? '')
  const [titleErr, setTitleErr] = useState<string>()
  const [text, setText] = useState(start)
  const [note, setNote] = useState('')
  // A refused save: the version saved meanwhile, and the text not saved.
  const [refused, setRefused] = useState<Read>()
  const [redacted, setRedacted] = useState(false)
  // A redaction changed the version's own text: an edit not yet begun starts
  // from it. What the person has changed stays as they wrote it.
  useEffect(() => {
    if (refused && read?.head.version === refused.head.version) setRefused(read)
    if (!read || !base || read.head.version !== base.head.version || textOf(read) === start) return
    const r = redactedUnder({ text: start }, { text: textOf(read) }, { text })
    setBase(read)
    setText(r.draft.text)
    if (r.told) setRedacted(true)
    // Only a read that arrives does this, never what is typed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [read])
  const [asking, setAsking] = useState(false)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<unknown>()
  const [mine, setMine] = useState<string>()
  const [copied, setCopied] = useState(false)
  const [unchosen, setUnchosen] = useState(false)
  const keep = useRef<HTMLDivElement>(null)
  // A refused save: Save's button is gone, so the focus goes to what was refused.
  const refusedAt = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (refused) refusedAt.current?.focus()
  }, [refused])
  const pics = useUploads(doc)
  // The document's pictures, for Preview.
  const atts = useApi(doc ? `attachment.list:${doc}` : null, () => call(() => api.GET('/v1/tickets/{key}/attachments', { params: { path: { key: doc! } } })))
  const changed = doc ? text !== start || note.trim() !== '' || mine !== undefined : title.trim() !== '' || text !== start
  // Leaving the page while it has changes asks first (R361).
  useDraft(changed && !busy)
  const found = useMemo(() => headingStarts(text), [text])
  // The section the caret is in, marked in the list beside the text.
  const [caret, setCaret] = useState(0)
  const here = found.findLastIndex((f) => f.at <= caret)
  const follow = (e: SyntheticEvent) => {
    const t = e.target as HTMLTextAreaElement
    if (t.id === 'whole-text') setCaret(t.selectionStart)
  }
  // A section in the list clicked: the caret to its heading, the heading to the field's top.
  const go = (at: number) => {
    const t = document.getElementById('whole-text') as HTMLTextAreaElement | null
    if (!t) return
    t.focus()
    t.setSelectionRange(at, at)
    setCaret(at)
    t.scrollTop = lineTop(t, at)
  }
  const back = doc ? `/w/${ws}/docs/${doc}` : `/w/${ws}/docs`

  useEffect(() => {
    if (asking) keep.current?.querySelector('button')?.focus()
  }, [asking])

  const cancel = () => (changed ? setAsking(true) : navigate(back))
  const keepEditing = () => {
    flushSync(() => setAsking(false))
    // The ask's buttons go: focus goes back to the editor, not to the page.
    document.getElementById('whole-text')?.focus()
  }
  useShellAsks(() => asking && keepEditing())

  const save = async () => {
    if (!doc && !title.trim()) return setTitleErr('Write a title.')
    setTitleErr(undefined)
    // Carry mine over left both texts of a section, marked: the person chooses first.
    if (doc && hasMarks(text)) return setUnchosen(true)
    // Nothing changed: no empty version.
    if (doc && text === start && !note.trim()) return navigate(back)
    setBusy(true)
    setErr(undefined)
    try {
      if (!doc) {
        const r = await call(() => api.POST('/v1/workspaces/{ws}/docs', { params: { path: { ws } }, body: { title: title.trim(), text } }))
        invalidate((k) => k.startsWith('doc.'))
        return navigate(`/w/${ws}/docs/${r.doc}`)
      }
      await call(() => api.PUT('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc } }, body: { text, expected_version: base!.head.version, ...overRedacted(baseOf(base!).parts[0]?.text), ...(note.trim() ? { note: note.trim() } : {}) } }))
      // Saved: the pictures it cites stay; any it no longer cites are withdrawn.
      pics.markSent()
      void pics.keepCited(text)
      invalidate((k) => k.startsWith('doc.') || k === `attachment.list:${doc}`)
      navigate(back)
    } catch (e) {
      // Redacted before the page heard of it: read again, and said beside Save.
      if (saidRedacted(e)) {
        setRedacted(true)
        await reread(`doc.whole:${ws}:${doc}`)
      } else if (doc && isVersionConflict(e)) {
        try {
          setRefused(await readDoc(ws, doc))
        } catch (e2) {
          setErr(e2)
        }
      } else setErr(e)
    } finally {
      setBusy(false)
    }
  }

  // Carry mine over: their version with my changes put in, to check and save;
  // the text not saved stays below until a save.
  const carry = () => {
    if (!refused || !base) return
    setMine(text)
    setBase(refused)
    setText(mergeWhole(baseOf(base), baseOf(refused), text).text)
    setRefused(undefined)
  }

  const copy = async (t: string) => {
    try {
      await navigator.clipboard.writeText(t)
      setCopied(true)
    } catch (e) {
      setErr(e)
    }
  }

  const ask = (
    <div ref={keep} className={de.discard} role="alertdialog" aria-labelledby="whole-discard" data-testid="doc-edit-discard">
      <span id="whole-discard">Discard your text?</span>
      <Button onClick={keepEditing}>Keep editing</Button>
      <Button variant="danger" onClick={() => navigate(back)}>
        Discard
      </Button>
    </div>
  )

  const notSaved = (t: string) => (
    <div className={w.mine}>
      <TextArea id="whole-mine" label="Your text, not saved" value={t} readOnly rows={8} data-testid="doc-whole-mine" />
      <div className={de.row}>
        <Button icon={<Copy size={14} />} onClick={() => void copy(t)}>
          Copy my text
        </Button>
        <span className={de.grow} role="status">
          {copied ? 'Copied.' : ''}
        </span>
      </div>
    </div>
  )

  if (refused && base) {
    const by = refused.head.saved_by ?? 'Someone'
    const was = new Map(base.sections.map((x) => [x.outline.id, x.text]))
    const changedBy = refused.sections.filter((x) => was.get(x.outline.id) !== x.text)
    const theirs = changedBy.map((x) => `section ${x.n}, ${x.outline.heading}`)
    const kept = new Set(refused.sections.map((x) => x.outline.id))
    const gone = base.sections.filter((x) => !kept.has(x.outline.id)).map((x) => x.outline.heading)
    // What Carry mine over will make, said as the section editor says it.
    const m = mergeWhole(baseOf(base), baseOf(refused), text)
    const yours = [m.changed.length > 0 && `changed ${m.changed.length === 1 ? 'section' : 'sections'} ${and(m.changed)}`, m.added > 0 && `put in ${m.added === 1 ? 'a section' : `${m.added} sections`}`, m.moved && 'moved sections'].filter((x): x is string => !!x)
    const body = (t: string) => t.replace(/^[^\n]*\n?/, '').trim()
    return (
      <div className={w.main}>
        <div ref={refusedAt} tabIndex={-1} className={de.refused} data-testid="doc-whole-refused">
          <div className={de.notice} role="alert">
            <Warning size={16} />
            <p>
              <b>{`Not saved: ${by} saved version ${refused.head.version} while you edited version ${base.head.version}.`}</b>{' '}
              {theirs.length > 0 && `${by} changed ${theirs.join('; ')}.`} {gone.length > 0 && `${by} removed ${gone.join('; ')}.`} Your text is kept below.
            </p>
          </div>
          {changedBy.map((x) => (
            <div key={x.outline.id} className={de.dd} data-testid="doc-whole-theirs">
              <div className={de.ddH}>
                <span className={de.n}>{x.n}</span>
                <b>{x.outline.heading}</b>
                <span className={de.ddEnd}>{`${by} · version ${refused.head.version} · ${changedWords(refused.head.saved_at, now)}`}</span>
              </div>
              <div className={de.sbs}>
                <div>
                  <span className={de.colH}>{`Version ${base.head.version}, you read`}</span>
                  <p>
                    <Marks before={body(was.get(x.outline.id) ?? '')} after={body(x.text)} side="before" />
                  </p>
                </div>
                <div>
                  <span className={de.colH}>{`Version ${refused.head.version}, ${by}’s`}</span>
                  <p>
                    <Marks before={body(was.get(x.outline.id) ?? '')} after={body(x.text)} side="after" />
                  </p>
                </div>
              </div>
            </div>
          ))}
          <div className={de.row}>
            <p className={de.grow} data-testid="doc-whole-overlap">
              {`You ${yours.length > 0 ? and(yours) : 'changed nothing'}; ${by} ${changedBy.length > 0 ? `changed ${and(changedBy.map((x) => x.n))}` : 'took sections out'}. `}
              {m.both.length > 0 ? `Both changed ${m.both.join('; ')}: Carry mine over keeps both, marked, for you to choose.` : 'Nothing overlaps.'}
            </p>
            <Button icon={<Copy size={14} />} onClick={() => void copy(text)}>
              Copy my text
            </Button>
            <Button variant="primary" onClick={carry}>
              {`Carry mine over to version ${refused.head.version}`}
            </Button>
          </div>
        </div>
        <TextArea id="whole-mine" label="Your text, not saved" value={text} readOnly rows={12} data-testid="doc-whole-mine" />
        {err !== undefined && <ProblemNotice error={err} title="Not read" />}
      </div>
    )
  }

  const counts = new Map((base?.sections ?? []).map((x) => [x.outline.heading, x.outline.open_comments ?? 0]))
  const refs: AttachmentInfo[] = (atts.data?.attachments ?? []).map((a) => ({ id: a.id, ticket: doc!, state: a.state, filename: a.filename, width: a.width, height: a.height, sha256: a.sha256, media_type: a.media_type, size: a.size, kind: a.kind, title: a.title, files: a.files }))
  return (
    <div className={cx(w.page, !base && w.single)}>
      <div className={w.main} onSelect={follow} onKeyUp={follow} onMouseUp={follow}>
        {base ? (
          <p className={de.ver}>
            <Clock size={14} />
            <span data-testid="doc-whole-version">
              Editing <b>version {base.head.version}</b>, saved by {base.head.saved_by} {changedWords(base.head.saved_at, now)}
            </span>
            <span>Comments stay with their sections</span>
          </p>
        ) : (
          <TextField id="whole-title" label="Title" className={w.titleIn} value={title} error={titleErr} maxLength={200} autoFocus onChange={(e) => setTitle(e.target.value)} />
        )}
        {doc && hasMarks(text) && (
          <div className={de.notice} role={unchosen ? 'alert' : 'status'} data-testid="doc-whole-marks">
            <Warning size={16} />
            <p>
              {unchosen && <b>Not saved. </b>}
              Both changed a section, so both texts are in it: yours after <code>{'<<<<<<< Yours'}</code>, theirs after <code>=======</code>, up to <code>{'>>>>>>>'}</code>. Keep what you want, take the marks out, then Save.
            </p>
          </div>
        )}
        <MarkdownEditor
          id="whole-text"
          label="Text"
          value={text}
          onChange={setText}
          maxBytes={VERSION_BYTES}
          rows={base ? 24 : 10}
          refs={refs}
          uploader={doc ? pics : undefined}
          pictureAt={pictureAt}
          noUploadHint={doc ? undefined : 'Create the document, then put in pictures.'}
          hint={base ? 'Each heading starts a section. A section keeps its comments while its heading or most of its text stays.' : 'Start with a heading, such as ## The problem. Each heading starts a section.'}
          autoFocus={!!base}
          testId="doc-whole-text"
        />
        <RedactedUnder told={redacted} />
        <div className={de.save}>
          {base ? (
            <TextField id="whole-note" label="What changed" className={de.note} value={note} maxLength={500} onChange={(e) => setNote(e.target.value)} />
          ) : (
            <p className={cx(de.ver, w.grow)}>Version 1 when you create it</p>
          )}
          {asking ? (
            ask
          ) : (
            // Keyed, as in SectionEdit: the ask's buttons are new, not Save restyled.
            <div key="acts" className={de.acts}>
              <Button onClick={cancel} disabled={busy}>
                Cancel
              </Button>
              <Button variant="primary" busy={busy} disabled={pics.busy} onClick={() => void save()} data-testid="doc-whole-save">
                {doc ? 'Save' : 'Create document'}
              </Button>
            </div>
          )}
        </div>
        {err !== undefined && <ProblemNotice error={err} title={doc ? 'Not saved' : 'Not created'} />}
        {mine !== undefined && notSaved(mine)}
      </div>
      {base && (
        <aside className={w.aside} aria-label="Sections, from the headings">
          <p className={w.sideH}>Sections, from the headings</p>
          <ol className={w.found}>
            {found.map(({ heading: h, at }, i) => (
              <li key={i}>
                <a
                  href="#whole-text"
                  aria-current={i === here ? 'true' : undefined}
                  onClick={(e) => {
                    e.preventDefault()
                    go(at)
                  }}
                >
                  <span className={w.n}>{i + 1}</span>
                  <span>{h || '(no heading)'}</span>
                  <span className={w.c}>
                    {(counts.get(h) ?? 0) > 0 && (
                      <>
                        <Comment size={12} />
                        <span className={w.srOnly}>Open comments: </span>
                        {counts.get(h)}
                      </>
                    )}
                  </span>
                </a>
              </li>
            ))}
          </ol>
          <p className={w.asideNote}>Comments and Needs updating are on the document’s page.</p>
        </aside>
      )}
    </div>
  )
}
