// A document's history at /w/:ws/docs/:key/history (design-docs plan,
// section 6; doc-history.html, design-docs-phone.html; BAT-D49, BAT-D52):
// every version, newest first, with who made it, the proposal it came from
// and its approver (an agent's with its session), a restore, and an
// approval made with edits (R338). Two versions chosen are compared by
// section and by word from doc.history; Compare is the one primary, and on
// a phone it sits in a bar at the foot. A diff cut at 32 KB says how many
// sections it left out and how to read them. Restore… is a writer's, in
// each earlier row's menu, and asks first.
import { useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { api, call } from '../../api/client'
import { useMembers } from '../../api/queries'
import { invalidate, useApi } from '../../api/useApi'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Dots } from '../../icons'
import { cx } from '../../lib/cx'
import { approvalWords, changeBadge, compareWords, madeWords, markedParts, noteWords, pickPair, restoreWords, sessionWords, togglePick, unchangedWords, withoutHeading, type DocSectionChange, type DocVersionRow, type WordPart } from '../../lib/docHistory'
import { changedWords, docHref, mayWriteDocs } from '../../lib/docs'
import { useNow, usePhone } from '../../lib/hooks'
import { useOnRedaction } from '../../lib/redacted'
import { newKey } from '../../lib/useSubmit'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { ErrorState } from '../../ui/ErrorState'
import { Popover, PopoverItem } from '../../ui/Popover'
import { Skeleton } from '../../ui/Skeleton'
import { StickyActions } from '../../ui/StickyActions'
import { Avatar } from '../../ui/Who'
import s from './DocHistory.module.css'

interface Shown {
  pair: [number, number]
  diff: DocSectionChange[]
  more: number
  fix?: string
  outline: { id: string }[]
}

/** Words taken out struck through, words put in underlined, each with words for a screen reader. */
export function Marked({ parts }: { parts: readonly WordPart[] }) {
  return (
    <>
      {parts.map((p, i) =>
        p.kind === 'del' ? (
          <del key={i}>
            <span className="sr-only">Taken out: </span>
            {p.text}
          </del>
        ) : p.kind === 'ins' ? (
          <ins key={i}>
            <span className="sr-only">Put in: </span>
            {p.text}
          </ins>
        ) : (
          <span key={i}>{p.text}</span>
        ),
      )}
    </>
  )
}

export function DocHistoryPage() {
  const { ws = '', key = '' } = useParams()
  const wsLabel = useWorkspaceLabel(ws)
  const { membership } = useSession()
  const writer = mayWriteDocs(membership(ws)?.access)
  const now = useNow(60_000)
  const phone = usePhone()
  const doc = useApi(ws && key ? `doc.read:${ws}:${key}:head` : null, () => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc: key } } })))
  const hist = useApi(ws && key ? `doc.history:${ws}:${key}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}/versions', { params: { path: { ws, doc: key } } })))
  const members = useMembers(ws)
  const listed = members.data ? ('members' in members.data ? (members.data.members ?? []) : members.data) : []
  const agents = new Set<string>(listed.filter((m) => m.kind === 'agent').map((m) => m.handle))
  const [older, setOlder] = useState<{ rows: DocVersionRow[]; next?: string; err?: unknown }>({ rows: [] })
  const [picked, setPicked] = useState<number[]>()
  const [shown, setShown] = useState<Shown>()
  const [cmp, setCmp] = useState<{ busy?: boolean; err?: unknown }>({})
  const [restoring, setRestoring] = useState<number>()
  const [restored, setRestored] = useState<{ of: number; as: number }>()
  const [rs, setRs] = useState<{ busy?: boolean; err?: unknown }>({})
  const first = useRef(true)

  const versions = [...(hist.data?.versions ?? []), ...older.rows]
  const current = versions[0]?.number ?? doc.data?.version ?? 0
  const chosen = picked ?? versions.slice(0, 2).map((v) => v.number)
  const pair = pickPair(chosen)

  const compare = async (p: [number, number]) => {
    setCmp({ busy: true })
    try {
      const [d, o] = await Promise.all([
        call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}/versions', { params: { path: { ws, doc: key }, query: { from: p[0], to: p[1] } } })),
        call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc: key }, query: { version: p[1] } } })),
      ])
      setShown({ pair: p, diff: d.diff ?? [], more: d.sections_more ?? 0, fix: d.truncated ? d.fix : undefined, outline: o.outline ?? [] })
      setCmp({})
    } catch (e) {
      setShown(undefined)
      setCmp({ err: e })
    }
  }
  useOnRedaction(() => {
    if (shown) void compare(shown.pair)
  })

  // The page opens on the two newest versions compared, as the design draws it.
  useEffect(() => {
    if (!first.current || !pair) return
    first.current = false
    void compare(pair)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pair?.[0], pair?.[1]])

  const loadOlder = async () => {
    const cursor = older.next ?? hist.data?.next
    if (!cursor) return
    try {
      const r = await call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}/versions', { params: { path: { ws, doc: key }, query: { cursor } } }))
      setOlder({ rows: [...older.rows, ...(r.versions ?? [])], next: r.next })
    } catch (e) {
      setOlder({ ...older, err: e })
    }
  }

  const restore = async (of: number) => {
    setRs({ busy: true })
    try {
      const r = await call(() => api.POST('/v1/workspaces/{ws}/docs/{doc}/restore', { params: { path: { ws, doc: key } }, body: { of, expected_version: current, idempotency_key: newKey() } }))
      invalidate((k) => k.startsWith(`doc.read:${ws}:${key}`) || k.startsWith(`doc.history:${ws}:${key}`) || k.startsWith('doc.list:'))
      setOlder({ rows: [] })
      setRestoring(undefined)
      setRestored({ of, as: r.version })
      setRs({})
      setPicked([r.version, of])
      void compare([of, r.version])
    } catch (e) {
      setRs({ err: e })
    }
  }

  const title = doc.data?.title ?? key
  const head = {
    title: 'History',
    docTitle: `History · ${title} · Docs · ${wsLabel}`,
    testid: 'doc-history-page',
    crumbs: [{ label: wsLabel, to: `/w/${ws}/board` }, { label: 'Docs', to: `/w/${ws}/docs` }, { label: title, to: docHref(ws, key) }, { label: 'History' }],
  }
  const err = hist.error ?? doc.error
  if (err) return <Page {...head}><ErrorState error={err} what="the document’s history" onRetry={() => void (hist.reload(), doc.reload())} /></Page>
  if (!hist.data) return <Page {...head}><Skeleton what="the document’s history" kind="rows" rows={6} /></Page>

  const more = older.next ?? (older.rows.length ? undefined : hist.data.next)
  const ask = restoring !== undefined ? restoreWords(restoring, current) : undefined
  const counted = shown ? compareWords(shown.diff, shown.more) : undefined
  const compareRow = (
    <div className={s.vcompare} data-testid="doc-compare">
      <span className={s.pairWords}>
        {pair ? (
          <>
            <b>Version {pair[0]}</b> to <b>version {pair[1]}</b>
          </>
        ) : (
          'Choose two versions to compare'
        )}
      </span>
      {shown && pair && shown.pair[0] === pair[0] && shown.pair[1] === pair[1] && <span className={s.faint} data-testid="doc-compare-count">{counted}</span>}
      <span className={s.grow} />
      <Button variant="primary" disabled={!pair} busy={cmp.busy} onClick={() => pair && void compare(pair)} data-testid="doc-compare-button">
        Compare
      </Button>
    </div>
  )

  return (
    <Page {...head}>
      {restored && (
        <Alert tone="success" testid="doc-restored" className={s.done}>
          Version {restored.as} restores version {restored.of}. The versions between stay in the history.
        </Alert>
      )}
      <div className={s.hist}>
        <div>
          <ol className={s.vlist} aria-label="Versions, newest first" data-testid="doc-versions">
            {versions.map((v, i) => {
              const on = chosen.includes(v.number)
              const approval = approvalWords(v)
              const made = madeWords(v)
              return (
                <li key={v.number} className={cx(s.vrow, on && s.picked)} data-testid="doc-version" data-version={v.number}>
                  <label className={s.pickHit}>
                    <input
                      type="checkbox"
                      className={s.pick}
                      checked={on}
                      onChange={() => setPicked(togglePick(chosen, v.number))}
                      aria-label={`Compare version ${v.number}`}
                      data-testid="doc-version-pick"
                    />
                  </label>
                  <span className={s.vt}>
                    <b>Version {v.number}</b>
                    {i === 0 && <Badge>current</Badge>}
                    {v.restore_of ? <Badge>restore</Badge> : null}
                    {writer && i > 0 && (
                      <Popover label={`More for version ${v.number}`} icon={<Dots size={14} />} variant="ghost" size="sm" className={s.more} fixed testid="doc-version-more">
                        {(close) => (
                          <PopoverItem
                            onClick={() => {
                              close()
                              setRs({})
                              setRestoring(v.number)
                            }}
                            testid="doc-restore-open"
                          >
                            Restore…
                          </PopoverItem>
                        )}
                      </Popover>
                    )}
                  </span>
                  <span className={s.note}>{noteWords(v)}</span>
                  <span className={s.vm}>
                    <span className={s.who}>
                      <Avatar handle={v.by} kind={agents.has(v.by) ? 'agent' : 'human'} />
                      <span className={s.h}>{v.by}</span>
                    </span>
                    <span data-testid="doc-version-made">
                      {[approval, made].filter(Boolean).join(' · ')}
                      {approval || made ? ' · ' : ''}
                      {changedWords(v.at, now)}
                    </span>
                    {v.proposal && (
                      <Link className={s.key} to={`${docHref(ws, key)}?proposal=${v.proposal}`}>
                        {v.proposal}
                      </Link>
                    )}
                    {v.approver_session_id && (
                      <span className={s.sess} data-testid="doc-version-session">
                        In session{' '}
                        <span className={s.idv} title={`Session ${v.approver_session_id}`}>
                          {sessionWords(v.approver_session_id)}
                        </span>
                      </span>
                    )}
                  </span>
                </li>
              )
            })}
          </ol>
          {more && (
            <Button variant="link" className={s.older} onClick={() => void loadOlder()} data-testid="doc-versions-older">
              Older versions
            </Button>
          )}
          {older.err ? <ProblemNotice error={older.err} title="The older versions did not load." /> : null}
        </div>
        <div className={s.diffCol}>
          {phone ? <StickyActions>{compareRow}</StickyActions> : compareRow}
          {cmp.err ? <ProblemNotice error={cmp.err} title="The two versions could not be compared." /> : null}
          {shown && (
            <div data-testid="doc-diff" aria-live="polite">
              {shown.diff.map((d) => {
                const n = shown.outline.findIndex((o) => o.id === d.id)
                const b = changeBadge(d.change)
                const parts = withoutHeading(markedParts(d.words), d.heading)
                return (
                  <section key={d.id} className={s.dd} data-testid="doc-diff-section" data-section={d.id} aria-label={`Section ${d.heading}, ${b.word}`}>
                    <div className={s.ddH}>
                      {n >= 0 && <span className={s.n}>{n + 1}</span>}
                      <b>{d.heading}</b>
                      <Badge tone={b.tone}>{b.word}</Badge>
                    </div>
                    {parts.length > 0 && (
                      <div className={s.ddB}>
                        <p className={s.words}>
                          <Marked parts={parts} />
                        </p>
                      </div>
                    )}
                  </section>
                )
              })}
              {shown.more > 0 && (
                <Alert tone="info" testid="doc-diff-more" className={s.cut}>
                  The diff is cut to fit: {shown.more === 1 ? '1 more section is' : `${shown.more} more sections are`} left out. {shown.fix}
                </Alert>
              )}
              {unchangedWords(shown.outline, shown.diff) && <div className={cx(s.dd, s.same)}>{unchangedWords(shown.outline, shown.diff)}</div>}
            </div>
          )}
        </div>
      </div>
      {ask && restoring !== undefined && (
        <Dialog
          title={ask.title}
          onClose={() => setRestoring(undefined)}
          testid="doc-restore"
          footer={
            <>
              <Button onClick={() => setRestoring(undefined)}>Cancel</Button>
              <Button variant="primary" busy={rs.busy} onClick={() => void restore(restoring)} data-testid="doc-restore-confirm">
                {ask.primary}
              </Button>
            </>
          }
        >
          <p className={s.ask}>{ask.body}</p>
          {rs.err ? <ProblemNotice error={rs.err} title="Nothing was restored." /> : null}
        </Dialog>
      )}
    </Page>
  )
}
