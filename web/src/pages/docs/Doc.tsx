// A document's page (design-docs plan, section 6; doc.html,
// design-docs-phone.html; BAT-D47): the head with the title, who keeps it,
// its version and counts, the person's choice of where comments sit and
// what the document is about; the outline, one row on a narrow screen;
// then every section under its heading, its text with its pictures, a
// Needs updating mark, and its comments. Comments sit beside each section
// by default on a wide screen, or under it, folded to a row, as the person
// chooses (doc.prefs, read back as comment_layout); below 1,100 pixels they
// are always under it and the choice hides. A thread takes replies and is
// resolved where it is, with Reopen; a section takes a new comment. A link
// to #comment-<id> opens the document at that comment (R329). A viewer
// reads and never writes. doc.read gives the head and outline, then one
// section at a time, so the page reads each section (lib/docs readWhole).
// All comments, from the head, lists every open thread by section: a column
// right of the text in place of the margin's threads, under the text below
// 1,100 pixels, a sheet on a phone; choosing a thread marks its section.
import { Fragment, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { api, call } from '../../api/client'
import { useConfig, useMembers } from '../../api/queries'
import { useApi } from '../../api/useApi'
import { Markdown, type NameChips } from '../../components/Markdown'
import { MentionText } from '../../components/MentionText'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Agent, ArcMark, Check, ChevronDown, Close, Comment, Dots, History, ListBullet, Reply, Warning } from '../../icons'
import { historyHref } from '../../lib/docHistory'
import type { AttachmentInfo } from '../../lib/attachments'
import { cx } from '../../lib/cx'
import { aboutFold, aboutRows, asThread, changedByName, changedWords, changeLine, chipNames, commentFromHash, commentPlace, linkedHere, mayWriteDocs, proposalHref, readWhole, resolvedLabel, resolvedWords, savedLine, savedWords, sectionOnScreen, sinceRead, staleSentence, stateSaid, threadPages, threads, threadWords, type CommentLayout, type DocComment, type DocSection, type DocThread, type Thread } from '../../lib/docs'
import { useNow } from '../../lib/hooks'
import { projectWords } from '../../lib/problem'
import { stateLabel } from '../../lib/workflow'
import { useSession } from '../../session'
import { Button, ButtonLink } from '../../ui/Button'
import { Count } from '../../ui/Count'
import { Dialog } from '../../ui/Dialog'
import { Popover, PopoverItem } from '../../ui/Popover'
import { ErrorState } from '../../ui/ErrorState'
import { Select } from '../../ui/Select'
import { Skeleton } from '../../ui/Skeleton'
import { TextArea } from '../../ui/TextField'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { useMentionable } from '../../lib/useMentionable'
import { noteUnknownMentions } from '../../lib/mentions'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { hasDraft, leaveThen, useDraft } from '../../lib/drafts'
import { useToast } from '../../ui/Toast'
import { AgentTag, Avatar } from '../../ui/Who'
import s from './Doc.module.css'
import { AddSection, EditButton, editingClass, NewSection, SectionEditor, tagClass, type Editing } from './SectionEdit'

const WIDE = '(min-width: 1100px)'
const PHONE = '(max-width: 699px)'

function useMedia(q: string): boolean {
  const [on, setOn] = useState(() => typeof window !== 'undefined' && window.matchMedia(q).matches)
  useEffect(() => {
    const m = window.matchMedia(q)
    const f = () => setOn(m.matches)
    m.addEventListener('change', f)
    return () => m.removeEventListener('change', f)
  }, [q])
  return on
}

/** A section's threads as the page shows them: the open ones doc.read lists, and those resolved in this visit, in the order they started. */
// A section's threads: doc.read's open ones, each in full when a link read
// it past the section's first ten comments (doc.comments' thread), and those
// resolved in this visit, which stay in place with Reopen.
function threadsOf(x: DocSection, talk: Talk): Thread[] {
  const id = x.outline.id
  const mine = Object.values(talk.resolved).filter((r) => r.section === id).map((r) => r.thread)
  const read = Object.values(talk.extra).filter((t) => t.section === id)
  const listed = threads(x.comments).filter((t) => !talk.resolved[t.root.id] && !read.some((r) => r.id === t.root.id))
  return [...listed, ...read.filter((t) => !talk.resolved[t.id]).map(asThread), ...mine].sort((a, b) => a.root.at - b.root.at)
}

/** A refusal's words as the page shows them: an arc is a project, a smaller arc an effort (R457). */
export function wordsOf(e: unknown): string {
  const p = e as { problem?: { detail?: string; title?: string }; message?: string }
  return projectWords(p.problem?.detail || p.problem?.title || p.message) || 'Baton could not do that.'
}

/** What the page's comment parts share. */
interface Talk {
  ws: string
  key: string
  version: number
  now: number
  me: string
  writer: boolean
  agents: Set<string>
  /** The document's agent. */
  agent?: string
  /** A name's state in words (lib/docs stateSaid). */
  say: (kind: string, state: string) => string
  /** Threads a #comment link read past a section's first ten comments, by id. */
  extra: Record<string, DocThread>
  current?: string
  resolved: Record<string, { thread: Thread; section: string }>
  act: (what: string, run: () => Promise<unknown>, after?: () => void) => Promise<boolean>
  onResolved: (t: Thread, section: string) => void
  onReopened: (root: string) => void
}

export function DocPage() {
  const toast = useToast()
  const { ws = '', key = '' } = useParams()
  const wsLabel = useWorkspaceLabel(ws)
  const { membership, me } = useSession()
  const writer = mayWriteDocs(membership(ws)?.access)
  const now = useNow(60_000)
  const wide = useMedia(WIDE)
  const phone = useMedia(PHONE)
  const doc = useApi(ws && key ? `doc.read:${ws}:${key}` : null, () =>
    readWhole((section, version) => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc: key }, query: { ...(section ? { section } : {}), ...(version ? { version } : {}) } } }))),
  )
  const pics = useApi(key ? `attachment.list:${key}` : null, () => call(() => api.GET('/v1/tickets/{key}/attachments', { params: { path: { key } } })))
  const links = useApi(key ? `link.list:${key}` : null, () => call(() => api.GET('/v1/tickets/{key}/links', { params: { path: { key } } })))
  // The resolved threads, every page (doc.comments): All comments' Resolved tab and a section's "1 resolved comment".
  const closed = useApi(ws && key ? `doc.comments:resolved:${ws}:${key}` : null, () =>
    threadPages((cursor) => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}/comments', { params: { path: { ws, doc: key }, query: { state: 'resolved', ...(cursor ? { cursor } : {}) } } }))),
  )
  const [tab, setTab] = useState<'open' | 'resolved'>('open')
  const [extra, setExtra] = useState<Record<string, DocThread>>({})
  // A section a link or the outline opened stays marked until the page scrolls from where it opened.
  const pin = useRef<{ id: string; y: number }>(undefined)
  const lookNow = useRef<() => void>(undefined)
  const pinTo = (id: string) => {
    pin.current = { id, y: window.scrollY }
    lookNow.current?.()
  }
  const members = useMembers(ws)
  // A ticket's state reads by its workflow's label (R31, R355).
  const cfg = useConfig(ws)
  const say = useMemo(() => (kind: string, state: string) => stateSaid(kind, state, (k) => stateLabel(cfg.data?.config, k)), [cfg.data])
  const listed =members.data ? ('members' in members.data ? (members.data.members ?? []) : members.data) : []
  const agents = new Set<string>(listed.filter((m) => m.kind === 'agent').map((m) => m.handle))
  const [chosen, setChosen] = useState<CommentLayout>()
  const [open, setOpen] = useState<Record<string, boolean>>({})
  const [outlineOpen, setOutlineOpen] = useState(false)
  const [aboutOpen, setAboutOpen] = useState(false)
  const [resolved, setResolved] = useState<Talk['resolved']>({})
  const [err, setErr] = useState<string>()
  const [current, setCurrent] = useState<string>()
  const [panel, setPanel] = useState(false)
  const [marked, setMarked] = useState<{ section: string; thread?: string }>()
  // The section being written in place, or a new one after a section (R344): one at a time.
  const [editing, setEditing] = useState<Editing>()
  // What the open editor reports, and another Edit or Add a section waiting on its ask.
  const [draft, setDraft] = useState<{ changed: boolean; heading: string }>()
  const [switchTo, setSwitchTo] = useState<Editing | { kind: 'whole' }>()
  const navigate = useNavigate()

  const loaded = !!doc.data
  // A #comment link's comment, scrolled to once React has drawn it: a frame can come before the render that adds it.
  const [goTo, setGoTo] = useState<string>()
  useEffect(() => {
    const el = goTo ? document.querySelector(`[data-testid="doc-comment"][data-comment="${CSS.escape(goTo)}"]`) : null
    if (!el) return
    el.scrollIntoView({ block: 'center' })
    setGoTo(undefined)
  })
  useEffect(() => {
    if (!loaded) return
    const hash = window.location.hash
    const id = commentFromHash(hash)
    const toComment = () => setGoTo(id)
    if (id) {
      const sec = doc.data?.sections.find((x) => x.comments.some((c) => c.id === id))
      setCurrent(id)
      if (sec) {
        setOpen((o) => ({ ...o, [sec.outline.id]: true }))
        toComment()
      } else {
        // Past a section's first ten comments, or resolved: doc.comments reads the thread the comment is in.
        // A thread gone, or never in this document, or a failed read: the page says so.
        const gone = 'The comment this link points to is not in this document.'
        void call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}/comments', { params: { path: { ws, doc: key }, query: { thread: id } } }))
          .then((r) => {
            const t = r.threads?.[0]
            if (!t) return setErr(gone)
            setExtra((e) => ({ ...e, [t.id]: t }))
            setOpen((o) => ({ ...o, [t.section]: true }))
            toComment()
          })
          .catch((e: unknown) => setErr((e as { problem?: { status?: number } }).problem?.status === 404 ? gone : `Opening the linked comment: ${wordsOf(e)}`))
      }
    } else if (hash.length > 1) {
      const to = decodeURIComponent(hash.slice(1))
      requestAnimationFrame(() => {
        document.getElementById(to)?.scrollIntoView()
        pinTo(to)
      })
    }
    // Once, when the document first loads.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loaded])

  // The section on screen, which the outline marks (doc.html; lib/docs
  // sectionOnScreen): one a link opened until a scroll, the last at the
  // page's end, else the last whose top reached the upper part of the window.
  const [here, setHere] = useState<string>()
  useEffect(() => {
    if (!loaded) return
    let frame = 0
    const look = () => {
      frame = 0
      if (pin.current && Math.abs(window.scrollY - pin.current.y) > 2) pin.current = undefined
      const band = Math.max(140, window.innerHeight * 0.4)
      const tops = [...document.querySelectorAll<HTMLElement>('[data-testid="doc-section"]')].map((el) => ({ id: el.dataset.section ?? '', top: el.getBoundingClientRect().top }))
      const atEnd = window.scrollY > 0 && window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2
      setHere(sectionOnScreen(tops, band, atEnd, pin.current?.id))
    }
    const soon = () => {
      if (!frame) frame = requestAnimationFrame(look)
    }
    lookNow.current = soon
    look()
    window.addEventListener('scroll', soon, { passive: true })
    window.addEventListener('resize', soon)
    return () => {
      window.removeEventListener('scroll', soon)
      window.removeEventListener('resize', soon)
      cancelAnimationFrame(frame)
    }
  }, [loaded])

  const head = { title: doc.data?.head.title ?? 'Document', titleClassName: s.dTitle, docTitle: `${doc.data?.head.title ?? key} · Docs · ${wsLabel}`, testid: 'doc-page', wide: true, crumbs: [{ label: wsLabel, to: `/w/${ws}/board` }, { label: 'Docs', to: `/w/${ws}/docs` }, { label: doc.data?.head.title ?? key }] }
  // Refused as it is read again, it keeps the section being written, its save under way too, and a comment being typed.
  if (doc.error && !(doc.data && (editing || hasDraft()))) return <Page {...head}><ErrorState error={doc.error} what="the document" onRetry={() => void doc.reload()} /></Page>
  if (!doc.data) return <Page {...head}><Skeleton what="the document" kind="rows" rows={6} /></Page>

  const { head: d, sections } = doc.data
  const layout = chosen ?? d.comment_layout
  const place = commentPlace(layout, wide ? 1100 : 0)
  const folded = wide && place === 'under'
  const openCount = sections.reduce((n, x) => n + (x.outline.open_comments ?? 0), 0)
  const at = sections.find((x) => x.outline.id === here) ?? sections[0]
  const linked = linkedHere(d.arcs ?? [], links.data?.links ?? [], d.linked ?? [], { sections: new Map(sections.map((x) => [x.outline.id, x.n])), titles: d.titles ?? undefined })
  const gone = closed.data?.threads ?? []
  // A section's pictures could not be read: said once, in the head, when the text has any.
  const picsFailed = !!pics.error && sections.some((x) => x.body.includes('](attachment:'))
  // attachment.list's rows name no ticket, and a picture's address is built
  // from it (lib/attachments pictureOf): each is the document ticket's.
  const refs: AttachmentInfo[] = (pics.data?.attachments ?? []).map((a) => ({ id: a.id, ticket: key, state: a.state, filename: a.filename, width: a.width, height: a.height, sha256: a.sha256, media_type: a.media_type, size: a.size, kind: a.kind, title: a.title, files: a.files }))

  const act = async (what: string, run: () => Promise<unknown>, after?: () => void) => {
    setErr(undefined)
    try {
      // A comment or reply naming a handle that is no member says so.
      noteUnknownMentions(toast, await run())
      after?.()
      await Promise.all([doc.reload(), closed.reload()])
      return true
    } catch (e) {
      setErr(`${what}: ${wordsOf(e)}`)
      // Another person changed it first (409): show the threads as they are now.
      if ((e as { problem?: { status?: number } }).problem?.status === 409) void Promise.all([doc.reload(), closed.reload()])
      return false
    }
  }
  const choose = (c: CommentLayout) => {
    setChosen(c)
    void call(() => api.POST('/v1/doc-prefs', { body: { comments: c, workspace: ws } })).catch((e: unknown) => setErr(`Saving where comments sit: ${wordsOf(e)}`))
  }
  const talk: Talk = {
    ws,
    key,
    version: d.version,
    now,
    me: me?.person.handle ?? 'you',
    writer,
    agents,
    agent: d.agent,
    say,
    extra,
    current,
    resolved,
    act,
    onResolved: (t, section) => setResolved((r) => ({ ...r, [t.root.id]: { thread: t, section } })),
    onReopened: (root) => {
      setResolved((r) => {
        const { [root]: _gone, ...rest } = r
        return rest
      })
      // A resolved thread a link read is open now.
      setExtra((e) => {
        if (!e[root]) return e
        const { resolved_by: _by, resolved_at: _at, ...open } = e[root]
        return { ...e, [root]: open }
      })
    },
  }
  const about = aboutRows(d, changedByName(sections), say)
  // On a phone About folds to two names and +N, which unfolds the rest in place (design-docs-phone.html).
  const fold = phone && !aboutOpen ? aboutFold(about) : { shown: about, more: 0 }
  const unfold = () => {
    const first = about.find((a) => !fold.shown.includes(a))?.key
    setAboutOpen(true)
    requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-testid="doc-about"] [data-key="${first}"]`)?.focus())
  }
  const showPanel = (on: boolean) => {
    setPanel(on)
    if (!on) setMarked(undefined)
  }
  // Choosing a thread marks its section and scrolls to it; on a phone the
  // sheet closes first, and its focus goes back without scrolling.
  const pick = (section: string, thread?: string) => {
    setMarked({ section, thread })
    if (phone) setPanel(false)
    setTimeout(() => document.getElementById(section)?.scrollIntoView({ block: 'start' }), 0)
  }
  const closeEdit = (saved: boolean) => {
    setEditing(undefined)
    setDraft(undefined)
    setSwitchTo(undefined)
    if (saved) {
      void doc.reload()
      void pics.reload()
    }
  }
  // Another Edit or Add a section while the open editor has changes asks first, in Cancel's words.
  const startEdit = (next: Editing) => {
    if (editing && draft?.changed) return setSwitchTo(next)
    setDraft(undefined)
    setSwitchTo(undefined)
    setEditing(next)
  }
  // Edit the whole text leaves the page, so a section being written with changes asks first too.
  const wholeHref = `/w/${ws}/docs/${key}/edit`
  const toWhole = () => (editing && draft?.changed ? setSwitchTo({ kind: 'whole' }) : leaveThen(() => navigate(wholeHref)))
  const editor = {
    ws,
    doc: key,
    version: d.version,
    sections,
    refs,
    onClose: closeEdit,
    onDraft: setDraft,
    switching: switchTo && { onKeep: () => setSwitchTo(undefined), onDiscard: () => (switchTo.kind === 'whole' ? navigate(wholeHref) : (setDraft(undefined), setSwitchTo(undefined), setEditing(switchTo))) },
  }
  // While a new section is open, the sections after it read one number on (doc-edit-b.html).
  const adding = editing?.kind === 'add' ? sections.find((y) => y.outline.id === editing.after)?.n : undefined
  const shown = <T extends { n: number }>(x: T): T => (adding !== undefined && x.n > adding ? { ...x, n: x.n + 1 } : x)
  const docked = panel && !phone
  const list = <AllComments sections={sections} talk={talk} open={openCount} picked={marked?.thread} onPick={pick} gone={gone} goneFailed={closed.error} goneMore={!!closed.data?.more} onRetry={() => void closed.reload()} tab={tab} onTab={setTab} />
  const allButton = (
    <Button aria-expanded={panel} aria-controls={docked ? 'all-comments' : undefined} aria-label={`All comments, ${openCount} open`} onClick={() => showPanel(!panel)} data-testid="doc-all-comments-button">
      <Comment size={14} />
      <span className={s.allWord}>All comments</span>
      <Count n={openCount} />
    </Button>
  )
  // The head's More (doc-edit-b.html): the whole text, for writers.
  const more = writer && (
    <Popover label="More for this document" text={null} icon={<Dots size={14} />} testid="doc-more">
      {(close) => (
        <PopoverItem onClick={() => (close(), toWhole())} testid="doc-edit-whole">
          Edit the whole text
        </PopoverItem>
      )}
    </Popover>
  )

  return (
    <Page
      {...head}
      actions={
        <>
          {allButton}
          <ButtonLink to={historyHref(ws, key)} icon={<History size={14} />} data-testid="doc-history-button">
            History
          </ButtonLink>
          {more}
        </>
      }
    >
      <div className={s.dHead}>
        <p className={s.dMeta} data-testid="doc-meta">
          {d.agent && !phone && (
            <span className={s.who}>
              <Avatar handle={d.agent} kind="agent" size={20} />
              <span>{d.agent}</span>
              <AgentTag />
            </span>
          )}
          {/* On a phone the line folds to one (design-docs-phone.html); the counts are on All comments and the outline row. */}
          <span data-testid="doc-saved">{phone ? savedLine(d, now) : savedWords(d, now)}</span>
          {!phone && (
            <span>
              {sections.length === 1 ? '1 section' : `${sections.length} sections`} · {openCount === 1 ? '1 open comment' : `${openCount} open comments`}
            </span>
          )}
          <span className={s.cmtMode} data-testid="doc-comment-mode">
            <span aria-hidden="true">Comments</span>
            <span className={s.seg} role="radiogroup" aria-label="Show comments">
              {(['beside', 'under'] as const).map((c) => (
                <label key={c}>
                  <input type="radio" name="doc-comments" checked={(layout ?? 'beside') === c} onChange={() => choose(c)} />
                  {c === 'beside' ? 'Beside' : 'Under, folded'}
                </label>
              ))}
            </span>
          </span>
        </p>
        {about.length > 0 && (
          <p className={s.dAbout} data-testid="doc-about">
            <span className={s.lbl}>About</span>
            {fold.shown.map((a) => (
              <Link key={a.key} className={cx(s.ref, a.changed && s.changed)} to={`/${a.kind === 'decision' ? 'd' : 't'}/${encodeURIComponent(a.key)}`} data-key={a.key} data-changed={a.changed ? 'true' : undefined}>
                {a.kind === 'arc' && <ArcMark size={12} />}
                <span className={s.k}>{a.key}</span>
                {(a.title || a.st) && (
                  <span className={s.st}>
                    {a.title && (
                      <span className={s.aboutTitle} data-testid="doc-about-title">
                        {a.title}
                        {a.st && ' · '}
                      </span>
                    )}
                    {a.st}
                  </span>
                )}
              </Link>
            ))}
            {fold.more > 0 && (
              <button type="button" className={cx(s.ref, s.aboutMore)} aria-expanded={false} aria-label={`+${fold.more} more`} onClick={unfold} data-testid="doc-about-more">
                +{fold.more}
              </button>
            )}
          </p>
        )}
        {picsFailed && (
          <div data-testid="doc-pictures-error">
            <ProblemNotice
              error={pics.error}
              title="This document’s pictures could not be read."
              showDetail={false}
              action={
                <Button size="sm" onClick={() => void pics.reload()}>
                  Try again
                </Button>
              }
            />
          </div>
        )}
        {!writer && (
          <p className={s.readonly} data-testid="doc-readonly">
            You can read this document and its comments. Commenting takes a member’s access.
          </p>
        )}
        {err && (
          <p className={s.err} role="alert" data-testid="doc-error">
            {err}
          </p>
        )}
      </div>
      <div className={cx(s.dBody, docked && s.withPanel)}>
        <aside className={s.side} aria-label="Sections">
          <p className={s.sideH}>Sections</p>
          <button className={s.outlineRow} type="button" aria-expanded={outlineOpen} onClick={() => setOutlineOpen((o) => !o)} data-testid="doc-outline-row">
            <ListBullet size={16} />
            <span className={s.grow}>{adding !== undefined ? `${adding + 1} · New section` : at && `${shown(at).n} · ${at.outline.heading}${editing?.kind === 'edit' && editing.id === at.outline.id ? ' · editing' : ''}`}</span>
            <span className={s.muted}>{sections.length === 1 ? '1 section' : `${sections.length} sections`}</span>
            <ChevronDown size={14} />
          </button>
          <ol className={cx(s.outline, outlineOpen && s.outlineOpen)} aria-label="Sections" data-testid="doc-outline">
            {sections.map((x) => (
              <Fragment key={x.outline.id}>
              <li>
                <a
                  href={`#${x.outline.id}`}
                  aria-current={x === at ? 'true' : undefined}
                  onClick={() => {
                    setOutlineOpen(false)
                    // After the browser has scrolled to the section.
                    requestAnimationFrame(() => pinTo(x.outline.id))
                  }}
                >
                  <span className={s.n}>{shown(x).n}</span>
                  <span>{x.outline.heading}</span>
                  <span className={s.c}>
                    {(x.outline.open_comments ?? 0) > 0 && (
                      <>
                        <Comment size={12} />
                        <span className={s.srOnly}>Open comments: </span>
                        {x.outline.open_comments}
                      </>
                    )}
                  </span>
                  {x.outline.needs_update && <span className={s.staleDot}>Needs updating</span>}
                  {editing?.kind === 'edit' && editing.id === x.outline.id && <span className={tagClass}>Editing</span>}
                </a>
              </li>
              {adding === x.n && (
                <li>
                  <a href="#doc-new-section" onClick={() => setOutlineOpen(false)}>
                    <span className={s.n}>{adding + 1}</span>
                    <span>{draft?.heading.trim() || 'New section'}</span>
                    <span className={s.c} />
                    <span className={tagClass}>New, not saved</span>
                  </a>
                </li>
              )}
              </Fragment>
            ))}
          </ol>
          {/* A failed read of the links never shows as nothing linked: the
              arcs doc.read named stay, and the failure says so with Try again. */}
          {(linked.length > 0 || !!links.error) && (
            <div className={cx(s.linkedWrap, outlineOpen && s.outlineOpen)} data-testid="doc-linked">
              <p className={s.sideH}>Linked here</p>
              {linked.length > 0 && (
                <ul className={s.linked}>
                  {linked.map((l) => (
                    <li key={l.key}>
                      <Link to={l.to}>{l.title ? `${l.key} ${l.title}` : l.key}</Link>
                      <span className={s.why}>{l.why}</span>
                    </li>
                  ))}
                </ul>
              )}
              {!!links.error && (
                <ProblemNotice
                  error={links.error}
                  title="The links to this document could not be read."
                  showDetail={false}
                  action={
                    <Button size="sm" onClick={() => void links.reload()}>
                      Try again
                    </Button>
                  }
                />
              )}
            </div>
          )}
        </aside>
        <div className={s.sections}>
          {sections.map((x) => (
            <Fragment key={x.outline.id}>
              <Sec
                x={shown(x)}
                talk={talk}
                refs={refs}
                place={place}
                foldMode={folded}
                opened={!!open[x.outline.id]}
                onFold={(f) => setOpen((o) => ({ ...o, [x.outline.id]: !f }))}
                inPanel={docked}
                marked={marked?.section === x.outline.id}
                resolvedHere={gone.filter((t) => t.section === x.outline.id && !resolved[t.id] && !extra[t.id]).length}
                edit={
                  writer
                    ? {
                        open: editing?.kind === 'edit' && editing.id === x.outline.id,
                        editor: editing && <SectionEditor {...editor} target={editing} />,
                        onEdit: () => startEdit({ kind: 'edit', id: x.outline.id }),
                        onAdd: () => startEdit({ kind: 'add', after: x.outline.id }),
                      }
                    : undefined
                }
              />
              {writer && editing?.kind === 'add' && editing.after === x.outline.id && <NewSection className={s.dsec} after={x.n} {...editor} target={editing} />}
            </Fragment>
          ))}
        </div>
        {docked && (
          <aside className={s.cPanel} id="all-comments" aria-label="All comments" data-testid="doc-all-comments">
            <div className={s.panelHead}>
              <Comment size={14} />
              <h2>All comments</h2>
              <span className={s.grow} />
              <button
                className={s.close}
                type="button"
                aria-label="Close All comments"
                onClick={() => {
                  showPanel(false)
                  // The button leaves with the panel: focus goes back to the head's All comments, without scrolling.
                  document.querySelector<HTMLElement>('[data-testid="doc-all-comments-button"]')?.focus({ preventScroll: true })
                }}
              >
                <Close size={14} />
              </button>
            </div>
            {list}
          </aside>
        )}
      </div>
      {panel && phone && (
        <Dialog title="All comments" onClose={() => showPanel(false)} testid="doc-all-comments">
          {list}
        </Dialog>
      )}
    </Page>
  )
}

/**
 * All comments' list: Open or Resolved (doc.html), then each section's
 * threads under a line naming the section, which marks it in the text; a
 * thread chosen with the pointer does the same. Resolved lists the closed
 * threads (doc.comments) with who resolved each and when, and Reopen.
 */
function AllComments({ sections, talk, open, picked, onPick, gone, goneFailed, goneMore, onRetry, tab, onTab }: { sections: DocSection[]; talk: Talk; open: number; picked?: string; onPick: (section: string, thread?: string) => void; gone: DocThread[]; goneFailed: unknown; goneMore: boolean; onRetry: () => void; tab: 'open' | 'resolved'; onTab: (t: 'open' | 'resolved') => void }) {
  const groups =
    tab === 'open'
      ? sections.map((x) => ({ x, ts: threadsOf(x, talk) })).filter((g) => g.ts.length > 0)
      : sections.map((x) => ({ x, ts: gone.filter((t) => t.section === x.outline.id).map(asThread) })).filter((g) => g.ts.length > 0)
  return (
    <>
      <div className={s.ctabs} role="tablist" aria-label="Show threads">
        {(['open', 'resolved'] as const).map((t) => (
          <button key={t} className={s.ctab} id={`all-comments-${t}`} role="tab" type="button" aria-selected={tab === t} aria-controls="all-comments-list" onClick={() => onTab(t)} data-testid={`doc-tab-${t}`}>
            {t === 'open' ? `Open ${open}` : resolvedLabel(gone.length, !!goneFailed, goneMore)}
          </button>
        ))}
      </div>
      <div className={s.panelList} id="all-comments-list" role="tabpanel" aria-labelledby={`all-comments-${tab}`}>
        {tab === 'resolved' && !!goneFailed && (
          <ProblemNotice
            error={goneFailed}
            title="The resolved comments could not be read."
            showDetail={false}
            action={
              <Button size="sm" onClick={onRetry}>
                Try again
              </Button>
            }
          />
        )}
        {tab === 'resolved' && goneMore && !goneFailed && <p className={s.faint}>Showing the first {gone.length.toLocaleString('en')} resolved threads.</p>}
        {groups.length === 0 && !(tab === 'resolved' && goneFailed) && <p className={s.faint}>{tab === 'open' ? 'No open comments.' : 'No resolved comments.'}</p>}
        {groups.map(({ x, ts }) => (
          <Fragment key={x.outline.id}>
            <p className={s.onSec}>
              <a
                href={`#${x.outline.id}`}
                data-testid="doc-on-section"
                onClick={(e) => {
                  e.preventDefault()
                  onPick(x.outline.id)
                }}
              >
                On {x.n} · {x.outline.heading}
              </a>
            </p>
            {ts.map((t) => (
              <ThreadView key={t.root.id} t={t} section={x.outline.id} talk={talk} foldable={false} panel current={picked === t.root.id} onPick={() => onPick(x.outline.id, t.root.id)} afterReopen={tab === 'resolved' ? () => document.getElementById('all-comments-resolved')?.focus() : undefined} />
            ))}
          </Fragment>
        ))}
      </div>
    </>
  )
}

/** A writer's section: its Edit and Add a section, and, while it is written, the editor in place of its heading and text (R344). */
interface SecEdit {
  open: boolean
  editor: ReactNode
  onEdit: () => void
  onAdd: () => void
}

function Sec({ x, talk, refs, place, foldMode, opened, onFold, inPanel, marked, resolvedHere, edit }: { x: DocSection; talk: Talk; refs: AttachmentInfo[]; place: CommentLayout; foldMode: boolean; opened: boolean; onFold: (fold: boolean) => void; inPanel: boolean; marked: boolean; resolvedHere: number; edit?: SecEdit }) {
  const id = x.outline.id
  const folded = foldMode && !opened
  // Each ticket and arc the text names, as a chip with its state (doc.html's
  // .ref); one that changed since the section was saved has the changed
  // edge and says what changed.
  const named = useMemo<NameChips | undefined>(() => {
    const byName = new Map(chipNames(x.names).map((n) => [n.name, n]))
    if (byName.size === 0) return undefined
    const changed = changedByName([x])
    return {
      names: [...byName.keys()],
      chip: (name) => {
        const n = byName.get(name)
        const c = changed.get(name)
        return (
          <Link className={cx(s.ref, c && s.changed)} to={`/t/${encodeURIComponent(name)}`} data-testid="doc-name" data-changed={c ? 'true' : undefined}>
            {n?.kind === 'arc' && <ArcMark size={12} />}
            <span className={s.k}>{name}</span>
            {(c ?? n?.state) && <span className={s.st}>{c ?? talk.say(n!.kind, n!.state!)}</span>}
          </Link>
        )
      },
    }
  }, [x, talk.say])
  const all = threadsOf(x, talk)
  const [writing, setWriting] = useState(false)
  const newest = [...x.comments].sort((a, b) => b.at - a.at)[0]
  const talkPart = folded && all.length > 0 && newest ? (
    <button className={s.folded} type="button" aria-expanded="false" onClick={() => onFold(false)} data-testid="doc-folded">
      <Comment size={14} />
      <b>{threadWords(x.comments.filter((c) => !c.reply_to).length)}</b>
      <span className={s.avStack}>
        {[...new Set(x.comments.map((c) => c.by))].slice(0, 3).map((h) => (
          <Avatar key={h} handle={h} kind={talk.agents.has(h) ? 'agent' : 'human'} size={20} />
        ))}
      </span>
      <span className={s.line}>
        {newest.by}: {newest.body.split('\n')[0]}
      </span>
    </button>
  ) : (
    <>
      {all.map((t) => (
        <ThreadView key={t.root.id} t={t} section={id} talk={talk} onFold={() => onFold(true)} foldable={foldMode && opened} />
      ))}
      {resolvedHere > 0 && (
        <p className={s.faint} data-testid="doc-resolved-here">
          {resolvedHere === 1 ? '1 resolved comment' : `${resolvedHere} resolved comments`}
        </p>
      )}
      {talk.writer && (writing ? <NewComment section={id} talk={talk} onDone={() => setWriting(false)} /> : (
        <span>
          <Button variant="ghost" size="sm" onClick={() => setWriting(true)}>
            <Comment size={14} />
            Comment
          </Button>
        </span>
      ))}
    </>
  )
  return (
    <section
      className={cx(s.dsec, place === 'beside' && !inPanel && s.margin, marked && s.marked, edit?.open && editingClass)}
      id={id}
      aria-labelledby={edit?.open ? undefined : `${id}-h`}
      aria-label={edit?.open ? `Section ${x.n}, editing` : undefined}
      data-testid="doc-section"
      data-section={id}
      data-marked={marked ? 'true' : undefined}
      data-editing={edit?.open ? 'true' : undefined}
    >
      {!edit?.open && (
        <h2 className={s.dsecH} id={`${id}-h`}>
          <span className={s.n}>{x.n}</span>
          <span className={s.t}>{x.outline.heading}</span>
          <span className={s.end}>
            {edit && <EditButton n={x.n} onEdit={edit.onEdit} />}
            <a className={s.hash} href={`#${id}`} aria-label={`Link to section ${x.n}`}>
              #
            </a>
          </span>
        </h2>
      )}
      {(x.outline.needs_update || x.needs) && <Stale x={x} talk={talk} />}
      {edit?.open ? (
        edit.editor
      ) : (
        <div className={s.prose} data-testid="doc-prose">
          <Markdown text={x.body} refs={refs} headingBase={3} place={`Section ${x.n}`} mentions={talk.ws} names={named} />
        </div>
      )}
      {edit && !edit.open && <AddSection n={x.n} onAdd={edit.onAdd} />}
      {!inPanel && (
        <div className={place === 'beside' ? s.marginCol : s.under} data-testid="doc-talk">
          {talkPart}
        </div>
      )}
    </section>
  )
}

// A name in the Needs updating sentence: a ticket's, arc's or decision's page.
function nameTo(p: { name: string; kind: string }): string | undefined {
  if (p.kind === 'decision') return `/d/${encodeURIComponent(p.name)}`
  return p.kind === 'ticket' || p.kind === 'arc' ? `/t/${encodeURIComponent(p.name)}` : undefined
}

/**
 * A section's Needs updating mark (doc.html; BAT-D50): what changed, whom
 * Baton asked, and the agent's edit that waits for review, linked to the
 * proposed edit with Review; Ask for an update…, a person's own way to ask
 * when the document has no agent (R355), asks first in its dialog
 * (doc-refs.html). Mark as still right clears the changes the person read,
 * through the read's seq (R356); a change after the read keeps the mark,
 * and the reloaded mark says so. A viewer reads it.
 */
function Stale({ x, talk }: { x: DocSection; talk: Talk }) {
  const [asking, setAsking] = useState(false)
  const [askedNow, setAskedNow] = useState<string>()
  // The through a mark sent when changes after it kept the section marked.
  const [since, setSince] = useState<number>()
  const nu = x.needs ?? { changed: [], through: 0 }
  // The waiting edit's state (proposal.get): once decided, the mark says by whom and when (R355).
  const edit = useApi(nu.proposal ? `proposal.get:${nu.proposal}` : null, () => call(() => api.GET('/v1/proposals/{key}', { params: { path: { key: nu.proposal! } } }))).data?.proposal
  const said = staleSentence(nu, talk.agent, talk.now, edit && { state: edit.state, by: edit.decided?.by.handle, at: edit.decided?.at ?? (edit.state === 'expired' ? edit.expires_at : undefined) })
  const review = said.proposal && !said.decided ? proposalHref(talk.ws, talk.key, said.proposal) : undefined
  const proposalTo = said.proposal ? proposalHref(talk.ws, talk.key, said.proposal) : undefined
  const later = since !== undefined ? sinceRead(nu, since) : ''
  const ask = talk.writer && !talk.agent
  const markStill = async () => {
    const through = nu.through
    let kept = false
    const ok = await talk.act('Marking as still right', async () => {
      const r = await call(() => api.POST('/v1/workspaces/{ws}/docs/{doc}/still-right', { params: { path: { ws: talk.ws, doc: talk.key } }, body: { section: x.outline.id, through, expected_version: talk.version } }))
      kept = (r.warnings ?? []).some((w) => w.code === 'changed_since')
    })
    if (!ok) return
    if (kept) {
      setSince(through)
      return
    }
    // The mark is gone with its buttons: focus stays in the section, on its heading.
    const h = document.getElementById(`${x.outline.id}-h`)
    h?.setAttribute('tabindex', '-1')
    h?.focus()
  }
  return (
    <div className={s.stale} role="status" data-testid="doc-stale">
      <Warning size={16} />
      <div className={s.staleBody}>
        <p>
          <b>Needs updating.</b>{' '}
          {said.names.map((p, i) => {
            if ('text' in p) return <Fragment key={i}>{p.text}</Fragment>
            const to = nameTo(p)
            return to ? (
              <Link key={i} className={s.key} to={to}>
                {p.name}
              </Link>
            ) : (
              <code key={i}>{p.name}</code>
            )
          })}
          {said.asked}
          {said.proposal && proposalTo && (
            <Link className={s.key} to={proposalTo} data-testid="doc-stale-proposal">
              {said.proposal}
            </Link>
          )}
          {said.after}
          {askedNow && <span data-testid="doc-asked-now"> You asked {askedNow} for an update.</span>}
        </p>
        {later && <p data-testid="doc-stale-since">{later}</p>}
        {(review || talk.writer) && (
          <div className={s.acts}>
            {said.proposal && review && (
              <ButtonLink size="sm" to={review} data-testid="doc-stale-review">
                Review {said.proposal}
              </ButtonLink>
            )}
            {ask && (
              <Button variant={review ? 'ghost' : 'secondary'} size="sm" icon={<Agent size={14} />} aria-haspopup="dialog" onClick={() => setAsking(true)}>
                Ask for an update…
              </Button>
            )}
            {talk.writer && (
              <Button variant={review || ask ? 'ghost' : 'secondary'} size="sm" onClick={() => void markStill()}>
                Mark as still right
              </Button>
            )}
          </div>
        )}
      </div>
      {asking && (
        <AskUpdate
          x={x}
          talk={talk}
          onClose={() => setAsking(false)}
          onAsked={(a) => {
            setAsking(false)
            setAskedNow(a)
          }}
        />
      )}
    </div>
  )
}

/** Ask for an update… (doc-refs.html's dialog): the agent, the section and anything to add; nothing is sent until Ask. */
function AskUpdate({ x, talk, onClose, onAsked }: { x: DocSection; talk: Talk; onClose: () => void; onAsked: (agent: string) => void }) {
  const agents = [...talk.agents].sort()
  const first = x.needs?.asked ?? talk.agent
  const [agent, setAgent] = useState(first && agents.includes(first) ? first : (agents[0] ?? ''))
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string>()
  const changed = x.needs?.changed ?? []
  const idem = useIdemKey()
  const send = async () => {
    if (busy) return
    setBusy(true)
    setErr(undefined)
    try {
      await idem.send(talk.key, { agent, sections: [x.outline.id], ...(note.trim() ? { note: note.trim() } : {}) }, (body) => call(() => api.POST('/v1/workspaces/{ws}/docs/{doc}/asks', { params: { path: { ws: talk.ws, doc: talk.key } }, body })))
      onAsked(agent)
    } catch (e) {
      setErr(wordsOf(e))
      setBusy(false)
    }
  }
  return (
    <Dialog
      title="Ask for an update to 1 section"
      onClose={onClose}
      testid="doc-ask"
      dirty={note.trim() !== '' && !busy}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" busy={busy} disabled={!agent} onClick={() => void send()}>
            {agent ? `Ask ${agent}` : 'Ask'}
          </Button>
        </>
      }
    >
      <p className={s.askFrom}>
        {changed.length > 0 ? `${changed.map(changeLine).join(', ')}. This section names ${changed.length === 1 ? 'it' : 'them'}:` : 'Something this section names has changed:'}
      </p>
      <ul className={s.askSec}>
        <li>
          <span className={s.n}>{x.n}</span>
          {x.outline.heading}
        </li>
      </ul>
      {agents.length > 0 ? (
        <Select label="Agent" value={agent} onChange={(e) => setAgent(e.target.value)} options={agents.map((h) => ({ value: h, label: h === talk.agent ? `${h}, the document’s agent` : h }))} />
      ) : (
        <p className={s.faint}>No agent works in this workspace to ask.</p>
      )}
      <TextArea label="Anything to add" rows={2} placeholder="Optional" value={note} onChange={(e) => setNote(e.target.value)} />
      {err && (
        <p className={s.err} role="alert">
          {err}
        </p>
      )}
    </Dialog>
  )
}

// In the Resolved tab a reopened thread leaves the list: afterReopen moves focus to the tab.
function ThreadView({ t, section, talk, onFold, foldable, panel, current, onPick, afterReopen }: { t: Thread; section: string; talk: Talk; onFold?: () => void; foldable: boolean; panel?: boolean; current?: boolean; onPick?: () => void; afterReopen?: () => void }) {
  const [replying, setReplying] = useState(false)
  const [text, setText] = useState('')
  // Resolved in this visit, or resolved before (doc.comments says who and when).
  const gone = !!talk.resolved[t.root.id] || !!t.root.resolved_by
  const path = { ws: talk.ws, doc: talk.key, id: t.root.id }
  const foot = useRef<HTMLDivElement>(null)
  // Resolve and Reopen leave a thread in place with the other button: focus moves to it.
  const keep = (ok: boolean) => ok && foot.current?.querySelector<HTMLElement>('button:last-of-type')?.focus()
  const idem = useIdemKey()
  const { run: send, busy: sending } = useSubmit(async () => {
    await talk.act('Replying', () => idem.send(talk.key, { section, body: text, reply_to: t.root.id }, (body) => call(() => api.POST('/v1/workspaces/{ws}/docs/{doc}/comments', { params: { path: { ws: talk.ws, doc: talk.key } }, body }))), () => {
      setText('')
      setReplying(false)
    })
  })
  useDraft(replying && text.trim() !== '' && !sending)
  return (
    // In All comments a click on the thread, not on its controls, chooses it;
    // its section's line above is the same choice from the keyboard.
    <div
      className={cx(s.thread, gone && s.resolved, onPick && s.pickable, current && s.current)}
      data-testid="doc-thread"
      data-comment={t.root.id}
      data-state={gone ? 'resolved' : 'open'}
      onClick={onPick ? (e) => !(e.target as HTMLElement).closest('button, a, input, textarea') && onPick() : undefined}
    >
      {[t.root, ...t.replies].map((c, i) => (
        <CommentView key={c.id} c={c} reply={i > 0} talk={talk} panel={panel} />
      ))}
      {replying && !gone && (
        <div className={s.replyField}>
          <input className={s.input} type="text" placeholder="Reply" aria-label={`Reply to ${t.root.by}`} value={text} onChange={(e) => setText(e.target.value)} onKeyDown={(e) => e.key === 'Enter' && text.trim() && send()} autoFocus />
          <Button size="sm" disabled={!text.trim()} onClick={() => void send()}>
            Send reply
          </Button>
        </div>
      )}
      <div className={s.threadFoot} ref={foot}>
        {gone ? (
          <>
            <span className={s.faint} data-testid="doc-resolved-by">
              {talk.resolved[t.root.id] ? `Resolved by ${talk.me}, just now` : resolvedWords(t.root, talk.now)}
            </span>
            <span className={s.grow} />
            {talk.writer && (
              <Button variant="ghost" size="sm" onClick={() => void talk.act('Reopening', () => call(() => api.POST('/v1/workspaces/{ws}/docs/{doc}/comments/{id}/reopen', { params: { path }, body: {} })), () => talk.onReopened(t.root.id)).then((ok) => (afterReopen ? ok && afterReopen() : keep(ok)))}>
                Reopen
              </Button>
            )}
          </>
        ) : (
          <>
            {talk.writer && !replying && (
              <Button variant="ghost" size="sm" icon={<Reply size={14} />} onClick={() => setReplying(true)}>
                Reply
              </Button>
            )}
            <span className={s.grow} />
            {foldable && onFold && (
              <Button variant="ghost" size="sm" onClick={onFold}>
                Fold
              </Button>
            )}
            {talk.writer && (
              <Button variant="ghost" size="sm" icon={<Check size={14} />} onClick={() => void talk.act('Resolving', () => call(() => api.POST('/v1/workspaces/{ws}/docs/{doc}/comments/{id}/resolve', { params: { path }, body: {} })), () => talk.onResolved(t, section)).then(keep)}>
                Resolve
              </Button>
            )}
          </>
        )}
      </div>
    </div>
  )
}

// The comment's anchor (#comment-<id>) is its place in the section; a
// copy in All comments has none, so no id is given twice.
function CommentView({ c, reply, talk, panel }: { c: DocComment; reply: boolean; talk: Talk; panel?: boolean }) {
  const agent = talk.agents.has(c.by)
  return (
    <div className={cx(s.cmt, reply && s.reply)} id={panel ? undefined : `comment-${c.id}`} data-testid="doc-comment" data-comment={c.id} data-current={!panel && talk.current === c.id ? 'true' : undefined}>
      <Avatar handle={c.by} kind={agent ? 'agent' : 'human'} size={28} className={s.av} />
      <span className={s.by}>
        <b>{c.by}</b>
        {agent && <AgentTag />}
        {c.on_version < talk.version && <span className={s.on}>on version {c.on_version}</span>}
        <time dateTime={new Date(c.at).toISOString()}>{changedWords(c.at, talk.now)}</time>
      </span>
      {c.quote && <p className={s.quote}>{c.quote}</p>}
      <p className={s.tx}>
        <MentionText text={c.body} ws={talk.ws} />
      </p>
    </div>
  )
}

function NewComment({ section, talk, onDone }: { section: string; talk: Talk; onDone: () => void }) {
  const [text, setText] = useState('')
  // "@" offers the workspace's members, people and agents, as the ticket's composer does (R376).
  const offered = useMentionable(talk.ws)
  const idem = useIdemKey()
  const { run: send, busy: sending } = useSubmit(async () => {
    await talk.act('Commenting', () => idem.send(talk.key, { section, body: text }, (body) => call(() => api.POST('/v1/workspaces/{ws}/docs/{doc}/comments', { params: { path: { ws: talk.ws, doc: talk.key } }, body }))), onDone)
  })
  useDraft(text.trim() !== '' && !sending)
  return (
    <div className={s.thread} data-testid="doc-new-comment">
      <MarkdownEditor
        className={s.field}
        label="Comment"
        hideLabel
        variant="inline"
        actions={[]}
        preview={false}
        rows={2}
        placeholder="Say what should change, or ask"
        value={text}
        onChange={setText}
        members={offered}
        testId="doc-comment-text"
        autoFocus
      />
      <div className={s.threadFoot}>
        <span className={s.faint}>Checked like any text: no local paths, emails or tokens</span>
        <span className={s.grow} />
        <Button variant="ghost" size="sm" onClick={onDone}>
          Cancel
        </Button>
        <Button size="sm" disabled={!text.trim()} onClick={() => void send()}>
          Comment
        </Button>
      </div>
    </div>
  )
}
