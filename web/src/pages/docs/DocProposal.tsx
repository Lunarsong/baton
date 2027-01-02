// A proposed edit to a document, at /w/:ws/docs/:key?proposal=KEY (design-
// docs plan, section 6; doc-proposal.html, design-docs-phone.html; BAT-D48,
// BAT-D52; R348, R350, R354, R357): what approving saves, as the server
// reads it (doc.approval: the current version with the proposal's sections
// applied, and the sections that changes), compared with the current version
// by section and by word (lib/docProposal), side by side from 700
// pixels and in the text below unless the person chose, the choice kept in
// this browser; over it who made the change, why it waits and what
// approving saves, and beside it the names it adds, when it adds some. Approve is the
// send bar's one primary and counts down with Undo and Send now, as every
// send does: nothing is sent until it ends. Deny… asks why. The versions
// saved since are named with who saved them and approved them; when the
// server would refuse approving, the page says why in its words and Approve
// is off; a proposal decided a moment ago says so. A refusal on sending
// answers in the house's words: doc_changed and a version saved since with
// their fix, own_proposal, and the rest as every proposal's are; the fix is the
// server's. Edit before approving (R330, R338) opens the house editor where
// the diff was, on what approving would save as the document stands, or,
// when the edit no longer applies, the proposal carried onto it with both
// texts marked where both changed. Approve then sends the person's text with
// edited, through the same countdown, and History says "approved with
// edits"; a save meanwhile keeps doc_changed or version_conflict (R354),
// shown with the server's fix and Carry my edits over. The phone's design
// draws no Edit before approving (design-docs-phone.html).
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import { Link, useParams, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import type { components } from '../../api/schema'
import type { ProposalView } from '../../api/types'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { History, LinkIcon } from '../../icons'
import { historyHref, unchangedWords, changeBadge } from '../../lib/docHistory'
import { andNumbers, approvalDiff, sectionsTouched, blockedWords, changesWords, editView, keepEditView, namesAdded, proposedDiff, sinceWords, storedEditView, type EditView, type ProposedChange, type ProposedDiff } from '../../lib/docProposal'
import { hasMarks, mergeWhole, type Base } from '../../lib/docEdit'
import { docHref, readWhole, type DocWhole } from '../../lib/docs'
import { projectWords } from '../../lib/problem'
import { useDraft, useShellAsks } from '../../lib/drafts'
import { redactedStop } from '../../lib/approvals'
import { ago } from '../../lib/format'
import { useNow, usePhone } from '../../lib/hooks'
import { useSubmit } from '../../lib/useSubmit'
import { Alert } from '../../ui/Alert'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { ErrorState } from '../../ui/ErrorState'
import { Skeleton } from '../../ui/Skeleton'
import { TextArea } from '../../ui/TextField'
import { Who } from '../../ui/Who'
import { firstProposalDraft, keptProposal, ProposalFlow, ProposalOutcome, useProposalSend } from '../approve/Flow'
import { ApproveNext } from '../approve/Next'
import { newProposalDraft, type ProposalDraft } from '../approve/ProposalCard'
import { DenyChoice, DENY_MAX } from '../approve/RequestCard'
import { getProposal } from '../approve/requests'
import { SendBar } from '../decide/SendBar'
import { DocPage } from './Doc'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { cx } from '../../lib/cx'
import { diffCount, docDiff, hasWideTable, type Block } from '../../lib/docDiff'
import { ApprovalWhy } from '../approve/ApprovalWhy'
import { saidRedacted, useOnRedaction } from '../../lib/redacted'
import { DocDiff, type DiffSide } from './DocDiff'
import s from './DocProposal.module.css'
import { KeyText } from '../../components/KeyText'

/** The document's page, or one of its proposed edits when ?proposal= names one. */
export function DocOrProposal() {
  const [q] = useSearchParams()
  const proposal = q.get('proposal')
  return proposal ? <DocProposalPage key={proposal} /> : <DocPage />
}

/** The proposal's body as doc.propose stores it: doc.save's, the version it was read from and the text proposed. */
interface ProposedSave {
  expected_version?: number
  text?: string
}

export function DocProposalPage() {
  const { ws = '', key = '' } = useParams()
  const [q] = useSearchParams()
  const pkey = q.get('proposal') ?? ''
  const wsLabel = useWorkspaceLabel(ws)
  const [p, setP] = useState<ProposalView>()
  const [whole, setWhole] = useState<DocWhole>()
  const [since, setSince] = useState<Since>()
  const [draft, setDraft] = useState<ProposalDraft>(newProposalDraft)
  const now = useNow(30_000)
  const load = useSubmit(async () => {
    const at = (version?: number) => readWhole((section) => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc: key }, query: { ...(section ? { section } : {}), ...(version ? { version } : {}) } } })))
    const reading = at()
    reading.catch(() => undefined)
    let got = await getProposal(pkey, true)
    // The proposal stands alone when the document cannot be read: its card says what it changes and why.
    setP(got.proposal)
    setDraft((dr) => (dr.choice === '' ? firstProposalDraft(got.proposal) : dr))
    const w = await reading
    // What approving saves, as the server reads it (R354), while the proposal waits. One decided a moment ago answers request_closed: read it again.
    let approval: DocApproval | undefined
    let closed: string | undefined
    if (got.proposal.state === 'pending') {
      try {
        approval = await call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}/proposals/{proposal}', { params: { path: { ws, doc: key, proposal: pkey } } }))
      } catch (e) {
        if (!(e instanceof ApiError) || e.problem.code !== 'request_closed') throw e
        closed = refusedWords(e.problem).detail || `${pkey} was decided.`
        got = await getProposal(pkey, true)
      }
    }
    // The proposal's own version, when one was saved since: sections named by their number there, and a refused or decided edit against it.
    const read = approval?.read ?? ((got.proposal.body ?? {}) as ProposedSave).expected_version
    const base = read !== undefined && read < w.head.version ? await at(read) : w
    setSince({ base, approval, closed })
    setP(got.proposal)
    setWhole(w)
  })
  useEffect(() => {
    void load.run()
    // Once per document and proposal.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ws, key, pkey])
  // A redaction takes words out of the version compared with: read again under what is open.
  useOnRedaction(() => void load.run())

  const title = whole?.head.title ?? key
  const head = {
    docTitle: `${pkey} · ${title} · Docs · ${wsLabel}`,
    testid: 'doc-proposal-page',
    crumbs: [{ label: wsLabel, to: `/w/${ws}/board` }, { label: 'Docs', to: `/w/${ws}/docs` }, { label: title, to: docHref(ws, key) }, { label: pkey }],
  }
  if (load.error && !(p && whole && since))
    return (
      <Page {...head} title={p?.what ?? pkey}>
        {p ? <ErrorState error={load.error} what={key} title="The document could not be read, so its changes cannot be shown beside it." onRetry={() => load.run()} /> : <ErrorState error={load.error} what={pkey} title="The proposed edit could not be read." onRetry={() => load.run()} />}
        {p && <ProposalFlow p={p} setP={setP} draft={draft} setDraft={setDraft} onActed={() => undefined} now={now} />}
      </Page>
    )
  if (!p || !whole || !since)
    return (
      <Page {...head} title={pkey}>
        <Skeleton what="the proposed edit" kind="rows" rows={6} />
      </Page>
    )
  return <Review ws={ws} docKey={key} p={p} setP={setP} whole={whole} since={since} draft={draft} setDraft={setDraft} head={head} again={load} />
}

type DocApproval = components['schemas']['DocApprovalOut']

/** The proposal's own version (the current one when none was saved since), what approving saves as the server reads it while the proposal waits, and the server's words when it was decided a moment ago. */
interface Since {
  base: DocWhole
  approval?: DocApproval
  closed?: string
}

const NO_DIFF: ProposedDiff = { changes: [], outline: [] }

/** A version's limit, as doc.save's. */
const VERSION_BYTES = 256 << 10

/** The document's current version, whole: each section read at the version the head names, so the text is one version's. */
const readAt = (ws: string, doc: string) =>
  readWhole((section, version) => call(() => api.GET('/v1/workspaces/{ws}/docs/{doc}', { params: { path: { ws, doc }, query: { ...(section ? { section } : {}), ...(version ? { version } : {}) } } })))

/** A version as docEdit's merge reads it. */
const baseOf = (w: DocWhole): Base => ({ version: w.head.version, by: w.head.saved_by ?? undefined, parts: w.sections.map((x) => ({ id: x.outline.id, text: x.text })) })

/** Edit before approving: the text it opened on, the person's text, the version it is on, and whether the marks hold the proposal's or the person's. */
interface Editing {
  start: string
  text: string
  on: DocWhole
  mine: 'proposal' | 'yours'
}

const asSections = (w: DocWhole) => w.sections.map((x) => ({ id: x.outline.id, heading: x.outline.heading, body: x.body }))

interface ReviewProps {
  ws: string
  docKey: string
  p: ProposalView
  setP: (p: ProposalView | undefined) => void
  whole: DocWhole
  since: Since
  draft: ProposalDraft
  setDraft: (d: ProposalDraft) => void
  /** Reads the document and what approving saves again. */
  again: { run: () => Promise<unknown>; busy: boolean }
  head: { docTitle: string; testid: string; crumbs: { label: string; to?: string }[] }
}

function Review({ ws, docKey, p, setP, whole, since, draft, setDraft, head, again }: ReviewProps) {
  const now = useNow(5_000)
  const phone = usePhone()
  const [chosen, setChosen] = useState<EditView | undefined>(() => storedEditView())
  // usePhone is the 700-pixel line the default turns on (BAT-D48).
  const view = editView(chosen, phone ? 699 : 700)
  const [acted, setActed] = useState(false)
  // Edit before approving (R330, R338): the person's text, on the version they read.
  const [edit, setEdit] = useState<Editing | undefined>(() => keptProposal(p.key)?.kept.page as Editing | undefined)
  const [asking, setAsking] = useState(false)
  const [reading, setReading] = useState(false)
  // Deny… moves focus to its reason; the button it pressed becomes Cancel.
  const reasonId = useId()
  const toReason = useRef(false)
  const send = useProposalSend({ p, setP: (v) => setP(typeof v === 'function' ? v(p) : v), draft, onActed: () => setActed(true), now, edit: edit && { text: edit.text, version: edit.on.head.version }, page: edit, setDraft: edit ? undefined : setDraft })

  const body = (p.body ?? {}) as ProposedSave
  const current = whole.head.version
  const sections = useMemo(() => asSections(whole), [whole])
  const base = useMemo(() => asSections(since.base), [since.base])
  const a = since.approval
  // What approving saves, against the current version, as the server reads it (R354): another person's save never shows as the proposal's change. Refused, the edit against its own version, as the server names its sections; decided, the proposal against its version.
  const saves = a?.text
  const diff = useMemo(
    () => (saves !== undefined ? approvalDiff(sections, saves, a?.sections ?? []) : a ? (a.sections?.length ? approvalDiff(base, body.text ?? '', a.sections) : NO_DIFF) : proposedDiff(base, body.text ?? '')),
    [a, saves, sections, base, body.text],
  )
  const names = useMemo(() => (saves !== undefined ? namesAdded(sections, saves) : namesAdded(base, body.text ?? '')), [saves, sections, base, body.text])
  const proposer = p.proposed.by?.handle ?? 'The proposer'
  const read = a?.read ?? body.expected_version
  const moved = read !== undefined && read < current
  const against = saves !== undefined ? current : (read ?? current)
  // A section by its number now, or in the proposal's version when a save since removed it.
  const number = (id: string) => {
    const i = sections.findIndex((x) => x.id === id)
    const j = base.findIndex((x) => x.id === id)
    return i >= 0 ? i + 1 : j >= 0 ? j + 1 : undefined
  }
  const stops = a?.refused && refusedWords(a.refused)
  const blocked = a?.blocked ?? []
  const blockedNs = blocked.map((b) => number(b.id) ?? `“${b.heading}”`)
  const saved = moved && a ? sinceWords(a.since ?? [], number, !stops, a.since_more ?? 0) : ''
  const sectionsWord = (ns: readonly (number | string)[]) => `${ns.length === 1 ? 'Section' : 'Sections'} ${andNumbers(ns)}`
  const pending = send.state === 'pending'
  const deny = pending && draft.choice === 'deny'
  const same = unchangedWords(diff.outline, diff.changes)
  const editing = pending && edit !== undefined
  useEffect(() => {
    if (!deny || !toReason.current) return
    toReason.current = false
    document.getElementById(reasonId)?.focus()
  }, [deny, reasonId])
  const refused = refusal(send.error, p.key, proposer, editing)
  // Refused for a redaction: the change is compared with what the document reads now before Approve goes again.
  const readAgain = again.run
  useEffect(() => {
    if (saidRedacted(send.error)) void readAgain()
  }, [send.error, readAgain])
  const waits = saidRedacted(send.error) && again.busy
  // Leaving the page with edits asks first (R361); those of a Send that counts go with it.
  useDraft(editing && edit.text !== edit.start && !send.undo.waiting && !send.busy)
  const keepEditing = () => {
    flushSync(() => setAsking(false))
    // The ask's buttons go: focus goes back to the editor, not to the page.
    document.getElementById('doc-proposal-text')?.focus()
  }
  useShellAsks(() => asking && keepEditing())
  const marks = editing && hasMarks(edit.text)
  const own = send.error instanceof ApiError && send.error.problem.code === 'own_proposal'
  const locked = send.undo.waiting || send.busy
  const canEdit = a !== undefined && !send.cannotApprove && since.closed === undefined && !own && !locked && !reading
  const savesN = (editing ? edit.on.head.version : current) + 1
  // Opens on the document as it stands now: what approving would save, or, when the edit no longer applies there, the proposal carried onto it.
  const openEdit = async () => {
    setReading(true)
    try {
      const cur = await readAt(ws, docKey)
      const start = saves !== undefined && cur.head.version === current ? saves : mergeWhole(baseOf(since.base), baseOf(cur), body.text ?? '').text
      send.clearError()
      setEdit({ start, text: start, on: cur, mine: 'proposal' })
    } finally {
      setReading(false)
    }
  }
  const stopEdit = () => {
    setAsking(false)
    setEdit(undefined)
    send.clearError()
  }
  // Refused because the document was saved meanwhile: the person's text carried onto the version saved, both marked where both changed.
  const carry = async () => {
    if (!edit) return
    setReading(true)
    try {
      const cur = await readAt(ws, docKey)
      send.clearError()
      setEdit({ ...edit, text: mergeWhole(baseOf(edit.on), baseOf(cur), edit.text).text, on: cur, mine: 'yours' })
    } finally {
      setReading(false)
    }
  }
  const choose = (v: EditView) => {
    setChosen(v)
    keepEditView(v)
  }

  return (
    <Page
      {...head}
      title={<span className={s.title}>Change to the document “{whole.head.title}”</span>}
      meta={
        <span className={s.meta} data-testid="doc-proposal-meta">
          {p.proposed.by?.handle && (
            <span className={s.who}>
              <Who handle={p.proposed.by.handle} kind={p.proposed.by.kind} />
            </span>
          )}
          <span>{ago(p.proposed.at, now)}</span>
          <span>
            <span className={s.key}>{docKey}</span>
            {pending && `, now version ${current}`}
          </span>
          {moved && <span>written from version {read}</span>}
          <span>{sectionsTouched(diff.changes)}</span>
        </span>
      }
    >
      {pending && !send.cannotApprove && <ApprovalWhy p={p} saves={savesN} testid="doc-proposal-why" />}
      {pending && redactedStop(p) && (
        <Alert tone="neutral" role="none" testid="proposal-redacted" className={s.notice}>
          {redactedStop(p)}
        </Alert>
      )}
      {p.reason && (
        <p className={s.why}>
          <b>{proposer}’s reason:</b> <KeyText text={p.reason} />
        </p>
      )}
      {since.closed !== undefined && (
        <Alert tone="warning" testid="doc-proposal-closed" className={s.notice}>
          <b>{p.key} was decided a moment ago.</b> {since.closed}
        </Alert>
      )}
      {moved && pending && a && !stops && (
        <Alert tone="warning" testid="doc-proposal-moved" className={s.notice}>
          <b>The document changed after this was proposed:</b> {saved}. The changes below are against version {current}.
        </Alert>
      )}
      {pending && stops && !redactedStop(p) && (
        // Approving would be refused: who changed which section since, then the server's fix, word for word.
        <Alert tone="danger" testid="doc-proposal-stale" className={s.notice}>
          {blocked.length > 0 ? (
            <>
              <b>{sectionsWord(blockedNs)} changed after this was proposed.</b> {blockedWords(blocked, number)}, so this edit no longer applies. {stops.fix}
            </>
          ) : (
            <>
              <b>{p.key} can’t be approved as it stands.</b> {stops.detail} {stops.fix}
            </>
          )}
        </Alert>
      )}
      {/* What approving does stands beside the change only with more to say than the line over it: the names it adds. */}
      <div className={cx(s.rv, names.length === 0 && s.whole)}>
        <div className={s.main}>
          {editing ? (
            // The house editor where the diff was (doc-edit-a.html's editor).
            <div data-testid="doc-proposal-editing">
              {marks && (
                <Alert tone="warning" testid="doc-proposal-marks" className={s.notice}>
                  Both changed a section, so both texts are in it: {edit.mine === 'proposal' ? `${p.key}’s` : 'yours'} after <code>{'<<<<<<< Yours'}</code>, version {edit.on.head.version}’s after <code>=======</code>, up to <code>{'>>>>>>>'}</code>. Keep what you want and take the marks out, then Approve.
                </Alert>
              )}
              <MarkdownEditor
                id="doc-proposal-text"
                label="Text"
                value={edit.text}
                onChange={(t) => setEdit({ ...edit, text: t })}
                maxBytes={VERSION_BYTES}
                rows={24}
                readOnly={locked}
                autoFocus
                hint={`Approving saves your text as version ${savesN}, from ${p.key}, approved with your edits. Each heading starts a section.`}
                testId="doc-proposal-text"
              />
            </div>
          ) : (
            <>
          <div className={s.mode}>
            <span aria-hidden="true">Show the edit</span>
            <fieldset className={s.seg} data-testid="doc-proposal-mode" data-view={view}>
              <legend className="sr-only">Show the edit</legend>
              <label>
                <input type="radio" name="doc-proposal-view" checked={view === 'sbs'} onChange={() => choose('sbs')} />
                Side by side
              </label>
              <label>
                <input type="radio" name="doc-proposal-view" checked={view === 'inline'} onChange={() => choose('inline')} />
                In the text
              </label>
            </fieldset>
          </div>
          <div data-testid="doc-proposal-diff">
            {diff.changes.map((c) => (
              <Change key={`${c.id}-${c.change}`} c={c} view={view} version={against} current={pending && against === current} proposer={proposer} />
            ))}
            {same && (
              <div className={s.dd} data-testid="doc-proposal-unchanged">
                <div className={s.same}>{same}</div>
              </div>
            )}
          </div>
          <p className={s.key2}>
            <span>
              <del>struck</del> or − taken out
            </span>
            <span>
              <ins>underlined</ins> or + put in
            </span>
          </p>
            </>
          )}
        </div>
        {names.length > 0 && <div className={s.side}>
          <section aria-labelledby="doc-proposal-fx">
            <h2 id="doc-proposal-fx" className={s.sideH}>
              What approving does
            </h2>
            <ul className={s.fx} data-testid="doc-proposal-effects">
              <li>
                <History size={16} />
                <span>
                  Saves version {savesN}, from {p.key}, with {proposer} as its author and you as its approver{editing ? ', approved with your edits' : ''}.
                </span>
              </li>
            </ul>
          </section>
            <section aria-labelledby="doc-proposal-names">
              <h2 id="doc-proposal-names" className={s.sideH}>
                Names it adds
              </h2>
              <ul className={s.fx} data-testid="doc-proposal-names">
                {names.map((x) => (
                  <li key={x.name}>
                    <LinkIcon size={16} />
                    <span>
                      <span className={s.key}>{x.name}</span>, in section {x.n}. A change to it will mark the section.
                    </span>
                  </li>
                ))}
              </ul>
            </section>
        </div>}
      </div>
      {refused ? (
        <Alert tone="danger" testid="doc-proposal-refused" title={refused.title} className={s.reason}>
          {refused.body}
          {editing && refused.stops && !own && (
            <span className={s.carry}>
              <Button busy={reading} onClick={() => void carry()} data-testid="doc-proposal-carry">
                Carry my edits over
              </Button>
            </span>
          )}
        </Alert>
      ) : (
        <ProposalOutcome p={p} now={now} error={send.error} edited={editing} />
      )}
      {acted && !pending && (
        <p className={s.after} data-testid="doc-proposal-after">
          <Link to={docHref(ws, docKey)}>Open the document</Link> · <Link to={historyHref(ws, docKey)}>History</Link>
        </p>
      )}
      {acted && !pending && <ApproveNext current={p.key} now={now} />}
      {pending && (
        // Deny… opens the design's card: why, over the bar as its foot (doc-proposal.html). One frame either way, so the bar stays mounted.
        // Otherwise the frame draws no box, so the bar docks at the screen's foot while Edit before approving is open.
        <div className={deny ? s.denyCard : s.flow} data-testid={deny ? 'deny-card' : undefined}>
      {deny && (
        <TextArea
          id={reasonId}
          className={s.reason}
          label={`Why deny ${p.key}?`}
          rows={2}
          maxLength={DENY_MAX}
          placeholder={`${proposer} reads this with the denial`}
          value={draft.reason}
          disabled={send.undo.waiting || send.busy}
          onChange={(e) => setDraft({ ...draft, reason: e.target.value })}
          hint={`${[...draft.reason].length} of ${DENY_MAX} characters. Plain text.`}
          data-testid="deny-reason"
        />
      )}
        <SendBar
          testid="proposal-send-bar"
          docked={!deny}
          // The editor fills the first screen: the bar docks at its foot, as the decide page's does, so Approve stays in view.
          sticky={editing}
          secondary={
            <>
              {editing ? (
                asking ? (
                  // Cancel with edits asks first, as the house editors do.
                  <>
                    <span className={s.askQ}>Discard your edits?</span>
                    <Button onClick={keepEditing} autoFocus>
                      Keep editing
                    </Button>
                    <Button variant="danger" onClick={stopEdit}>
                      Discard
                    </Button>
                  </>
                ) : (
                  <Button disabled={locked} onClick={() => (edit.text !== edit.start ? setAsking(true) : stopEdit())} data-testid="doc-proposal-edit-cancel">
                    Cancel
                  </Button>
                )
              ) : (
                !phone &&
                !deny && (
                  // On a phone the design draws none (design-docs-phone.html).
                  <Button disabled={!canEdit} busy={reading} onClick={() => void openEdit()} data-testid="doc-proposal-edit">
                    Edit before approving
                  </Button>
                )
              )}
              {!editing && (
                <DenyChoice
                  choice={draft.choice}
                  canApprove={!send.cannotApprove}
                  locked={locked}
                  cancel="Cancel"
                  onChoice={(choice) => {
                    toReason.current = choice === 'deny'
                    setDraft({ ...draft, choice })
                  }}
                />
              )}
            </>
          }
          under={phone}
          summary={editing ? `Approve ${p.key} with your edits: saves version ${savesN} of ${whole.head.title}` : deny ? `Deny ${p.key}` : stops ? `${p.key} no longer applies` : `Approve ${p.key}: saves version ${current + 1} of ${whole.head.title}`}
          // While it counts down, the second line names what it sends (doc-proposal.html).
          sending={deny ? `${p.key} · ${proposer}’s edit of ${whole.head.title}` : `${p.key} · version ${savesN} of ${whole.head.title}${editing ? ', with your edits' : ''}`}
          problem={
            editing
              ? marks
                ? 'Take out the marks first'
                : refused?.stops
                  ? refused.title
                  : send.problem
              : draft.choice === 'approve' && refused?.stops
              ? refused.title
              : draft.choice === 'approve' && stops
                ? blocked.length > 0
                  ? `${sectionsWord(blockedNs)} ${blocked.length === 1 ? 'is' : 'are'} now version ${current}’s`
                  : stops.detail
                : send.problem
          }
          canSend={
            editing
              ? !send.problem && !send.busy && !waits && !marks && !refused?.stops && edit.text.trim() !== ''
              : !send.problem && !send.busy && !waits && !(draft.choice === 'approve' && (refused?.stops || stops !== undefined || since.closed !== undefined))
          }
          waiting={send.undo.waiting}
          msLeft={send.undo.msLeft}
          busy={send.busy || waits}
          label={deny ? 'Deny' : 'Approve'}
          // Deny is the primary too, as doc-proposal.html draws it.
          tone="primary"
          onSend={send.send}
          onUndo={send.undo.undo}
          onSendNow={send.undo.sendNow}
        />
        </div>
      )}
    </Page>
  )
}

/** One section the proposal changes: its number, heading, change and count, then its words side by side or in the text. */
function Change({ c, view, version, current, proposer }: { c: ProposedChange; view: EditView; version: number; current: boolean; proposer: string }) {
  const b = changeBadge(c.change)
  const blocks = useMemo(() => docDiff(c.texts.before, c.texts.after), [c.texts.before, c.texts.after])
  const count = c.change === 'added' || c.change === 'removed' ? 0 : diffCount(blocks)
  return (
    <section className={s.dd} data-testid="doc-proposal-section" data-section={c.id} data-change={c.change} aria-label={`Section ${c.heading}, ${b.word}`}>
      <div className={s.ddH}>
        {c.n !== undefined && <span className={s.n}>{c.n}</span>}
        <b>{c.heading}</b>
        <Badge tone={b.tone}>{b.word}</Badge>
        {count > 0 && <span className={s.end}>{changesWords(count)}</span>}
      </div>
      {c.change === 'changed' && count === 0 && (
        // A heading's level, a code block's language: nothing a reader's words show.
        <p className={s.same} data-testid="doc-proposal-unseen">
          Its words stay as they are; what changes is how they are set out.
        </p>
      )}
      {view === 'sbs' ? (
        <div className={cx(s.sbs, hasWideTable(blocks) && s.stack)} data-testid="doc-proposal-sbs">
          <div data-testid="doc-proposal-before">
            <span className={s.colH}>
              Version {version}
              {current && ', current'}
            </span>
            <Side blocks={blocks} side="before" none={c.change === 'added' ? 'Not in this version.' : undefined} />
          </div>
          <div data-testid="doc-proposal-after">
            <span className={s.colH}>Proposed by {proposer}</span>
            <Side blocks={blocks} side="after" none={c.change === 'removed' ? 'Taken out.' : undefined} />
          </div>
        </div>
      ) : (
        <div className={s.ddB} data-testid="doc-proposal-inline">
          <div className={s.prose}>
            <Side blocks={blocks} side="both" />
          </div>
        </div>
      )}
    </section>
  )
}

function Side({ blocks, side, none }: { blocks: readonly Block[]; side: DiffSide; none?: string }) {
  if (none) return <p className={s.none}>{none}</p>
  return <DocDiff blocks={blocks} side={side} />
}

/** A refusal's detail and fix as people read them: an arc is a project, a smaller arc an effort (R457). */
export function refusedWords<P extends { detail?: string; fix?: string }>(p: P): P {
  return { ...p, detail: projectWords(p.detail), fix: projectWords(p.fix) }
}

/** A refusal, titled in the page's words: the edit no longer applies, the document moved, or the proposer's own. The fix is the server's, word for word, as the notice before sending has it. */
export function refusal(error: unknown, pkey: string, proposer: string, editing = false): { title: string; body: string; stops: boolean } | undefined {
  if (!(error instanceof ApiError)) return undefined
  const said = refusedWords(error.problem)
  const detail = said.detail ? `${said.detail} ` : ''
  const fix = said.fix || `Deny it and ask ${proposer} to propose it again, or edit it before approving.`
  switch (error.problem.code) {
    case 'doc_changed':
    case 'version_conflict':
      // An edited approval on a document saved since keeps the refusal (R354).
      if (editing) return { title: 'The document was saved while you edited.', body: `${detail}${fix}`, stops: true }
      return { title: error.problem.code === 'doc_changed' ? `${pkey} no longer applies.` : 'The document changed after this was proposed.', body: `${detail}${fix}`, stops: true }
    case 'own_proposal':
      return { title: `${proposer} proposed ${pkey}, so another approver approves it.`, body: 'A person who may write, or an agent at Edit and approve.', stops: true }
    default:
      return undefined
  }
}
