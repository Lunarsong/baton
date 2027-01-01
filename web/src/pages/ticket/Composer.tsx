// Adding an entry (slice 2a plan, section 6): a note, status, question,
// evidence, finding or hand-off, each with its own fields; Reply on a
// question writes an answer, Correct on any entry a correction. One set of
// fields, shown two ways:
//
// - inline, the last item of the ticket's activity, as ticket.html draws
//   it (.composer; R121b): one quiet box, the text, then one bar with the
//   type, a question's addressee, "⌘ Enter to post" and Post, the editor's
//   tools and the confidence and evidence coming in while it is in use; a
//   or Add focuses it;
// - in the kit's dialog, for Reply, Correct and the hand-off a move asks
//   for; on a phone the dialog fills the screen. The ticket header's Ask…
//   opens the Ask dialog (components/AskDialog.tsx, R248).
//
// A question's addressee is chosen from people, agents (marked as such),
// roles and any human, never the asker, who is told who answers and how.
// It starts addressed to the ticket's one assignee, else the agent that
// last updated its summary (the owner's report 2), and is changed in
// the same select. The body is markdown, in the shared editor (ruling
// R52): its toolbar, Write and Preview, and the bytes left of 16,384. A
// verified tag without evidence shows the fix before anything is sent.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import { openQuestions } from '../../api/queries'
import type { Config, DecisionBrief, EntryAppendBody, EntryRow, HandoffWriteBody, MemberView } from '../../api/types'
import { Fork, Reply } from '../../icons'
import { questionName } from './Stream'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { HostMarkStep } from './HostMarkStep'
import { backToAsker, memberOf, questionGroups, type Asker } from '../../lib/addressees'
import { questionLine, useSuggest, type OnTicket } from '../../lib/autoAssign'
import { ANY_HUMAN } from '../../lib/raiseAddressee'
import { afterRedaction, saidRedacted } from '../../lib/redacted'
import { GroupedPicker } from '../../ui/picker/Picker'
import { AUTOMATIC } from '../../ui/picker/types'
import { appendBody, checkEntry, COMPOSER_TYPES, emptyDraft, ENTRY_BODY_MAX, entryTitle, questionsToMe, TYPE_LABELS, type ComposerType, type EntryDraft, type Viewer, wordsNow } from '../../lib/entries'
import { plainText } from '../../lib/markdown'
import { mentionable, noteUnknownMentions } from '../../lib/mentions'
import { useUploads } from '../../lib/uploads'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { Shortcut } from '../../ui/Shortcut'
import { Dialog } from '../../ui/Dialog'
import { Disclosure } from '../../ui/Disclosure'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { Select } from '../../ui/Select'
import { TextArea, TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { AgentTag } from '../../ui/Who'
import s from './Composer.module.css'
import { atDayClock, dayClock, limitText } from '../../lib/format'
import { EVIDENCE_HINT, EVIDENCE_PLACEHOLDER, NEXT_STEPS_HINT, PATHS_HINT } from '../../lib/summary'
import { CiteAttachment } from './CiteAttachment'
import { DECISIONS_WAITING_PAGE } from './DecisionsBlock'
import { descriptionFrom } from '../../lib/templates'
import { templateName, useTemplates } from '../Templates'
import { Popover, PopoverItem } from '../../ui/Popover'
import { handoffBody, planTyped } from '../../lib/handoff'
import { heldWords, readId, useAnswerWords } from '../../lib/answerWords'
import { useDraft } from '../../lib/drafts'
import { focusLeft } from '../../lib/focusLeft'
import { stateLabel } from '../../lib/workflow'
import { handoffButton, HandoffExtras, HandoffRefused, oneCommand, useHandoff } from './Handoff'
import { claimKey } from './HoldLine'
import hs from './Handoff.module.css'
import { AutoLineWords } from '../../components/AutoLineWords'
import { decisionsHref } from '../../lib/dashboard'

export interface ComposerStart {
  type: ComposerType
  /** The entry an answer answers, a correction corrects, or a note replies to. */
  target?: Pick<EntryRow, 'id' | 'type' | 'number' | 'severity' | 'addressee' | 'evidence_key' | 'excerpt' | 'truncated' | 'author' | 'correction'>
  /** For a hand-off a move asked for: the move, ticked under Also move to…. */
  moveTo?: string
  /** The text it opens holding, the cursor after it: a reply to one whose entry is not known, "@<handle> " (R268). */
  body?: string
  /** Whom a reply answers, named in the dialog's title: "Reply to impl-2 on PA-7". */
  replyTo?: string
}

export interface ComposerProps {
  ticket: string
  start: ComposerStart
  config: Config | undefined
  members: MemberView[]
  /** Who is writing: a question is never addressed to them. */
  asker: Asker
  /** Who works the ticket by the rule the server applies first for Automatic (lib/addressees defaultAddressee): named under To until the server's answer comes. */
  defaultTo?: string
  /** The ticket's claim holder, summary writer and assignees: why the server's rule takes whom it takes, in the line's words. */
  onTicket?: OnTicket
  onAdded: (entryId: string, eventSeq: number) => void
  onClose: () => void
}

const defaultSeverities = ['blocker', 'major', 'minor', 'nit']

/** The draft's typed text, which closing the composer would lose. */
const TEXT_FIELDS = ['body', 'evidence', 'evidence_key', 'at', 'stopped_at', 'next', 'branch', 'head', 'paths'] as const

/** The composers open now, each told of a question closed on the page. */
const closedListeners = new Set<(ticket: string, question: string, seq: number) => void>()

/**
 * A question closed on the page, by an answer a composer posted or by Mark
 * answered, This answers…, Withdraw or Supersede in an entry's menu, at the
 * event `seq` the server answered with: every composer on that ticket drops
 * it at once, so none aims at it before the page reads the open questions
 * again (BAT-93, R285, R287).
 */
export function questionClosed(ticket: string, question: string, seq: number) {
  for (const drop of closedListeners) drop(ticket, question, seq)
}

/** A draft, its checks and its send: the state both ways of composing share. */
function useEntryDraft(ticket: string, start: ComposerStart, onAdded: (id: string, seq: number) => void, clearOnAdd = false) {
  // The pictures pasted into the text upload to the ticket; posting keeps
  // what the text cites and withdraws the rest, and leaving the draft unsent
  // withdraws them all (ruling 32).
  const uploads = useUploads(ticket)
  // An entry template (slice 4; templates.md, Choosing a template): its
  // sections go into the text as headings, and the entry is appended from it.
  const [template, setTemplate] = useState<string>()
  // A question starts at Automatic (BAT-225): the server asks who works the
  // ticket, else the board's pick, until the asker chooses.
  const fresh = (type: ComposerType) => ({ ...(start.type === 'note' ? emptyDraft(type, '', start.target?.id) : emptyDraft(type, start.target?.id)), addressee: type === 'question' ? AUTOMATIC : '' })
  const [draft, setDraft] = useState<EntryDraft>(() => ({ ...fresh(start.type), body: start.body ?? '' }))
  const chose = useRef(false)
  const [checked, setChecked] = useState(false)
  // A hand-off is one handoff.write: its items, summary edit and move with it.
  const ho = useHandoff(ticket, draft.type === 'handoff', start.moveTo)
  const idem = useIdemKey()
  const tried = useRef<HandoffWriteBody | undefined>(undefined)
  // Its writer was told that the summary was redacted: each send after it says so, one again after a lost reply too, until it is handed off.
  const told = useRef(false)
  const toast = useToast()
  const errors = checkEntry(draft)
  const set = (k: keyof EntryDraft, v: string) => {
    if (k === 'addressee') chose.current = true
    setDraft((d) => ({ ...d, [k]: v }))
  }
  const setType = (type: ComposerType) =>
    setDraft((d) => ({ ...d, type, addressee: type === 'question' && !d.addressee && !chose.current ? AUTOMATIC : d.addressee }))
  // An answer to a question open to the writer (R209 item 1): aimed at
  // its question, or, with none, a note. Whether the writer chose the type
  // themselves, which an arriving question then leaves alone; and the
  // questions closed on the page, by this composer, another or an entry's
  // menu, which leave its list at once.
  const aim = (target: string | undefined) => setDraft((d) => (target ? { ...d, type: 'answer', target } : { ...d, type: 'note' }))
  const switched = useRef(false)
  const [answered, setAnswered] = useState<{ id: string; seq: number }[]>([])
  useEffect(() => {
    const drop = (t: string, question: string, seq: number) => {
      if (t !== ticket) return
      setAnswered((a) => {
        const was = a.find((d) => d.id === question)
        return was && was.seq >= seq ? a : [...a.filter((d) => d.id !== question), { id: question, seq }]
      })
    }
    closedListeners.add(drop)
    return () => {
      closedListeners.delete(drop)
    }
  }, [ticket])
  // A question dropped is forgotten on a read at or past the event that
  // closed it (`at`, the read's as_of_seq), which lists it only if it was
  // reopened since: one reopened is offered again, whichever lands first,
  // the post or the read (R287, R289 N1). Only a read forgets, never the
  // drop. The list stays the same array when nothing is forgotten.
  const forget = useCallback((at: number | undefined) => setAnswered((a) => (at !== undefined && a.some((d) => d.seq <= at) ? a.filter((d) => d.seq > at) : a)), [])
  // The question an answer goes to as its box shows it, whose words the answer names, and what becomes of a refusal since others hold (BAT-326).
  const shown = useRef<{ q?: Pick<EntryRow, 'id' | 'correction'>; refused: (q: Pick<EntryRow, 'id' | 'correction'>, e: unknown) => void }>(undefined)
  // Typed text, beyond what the composer opened holding.
  const dirty = TEXT_FIELDS.some((k) => draft[k].trim() !== (k === 'body' ? (start.body ?? '').trim() : ''))
  // What there is to lose: words of the writer's own, not the ones a reply
  // or a template began the text with (BAT-314).
  const [given, setGiven] = useState(start.body ?? '')
  const typed = TEXT_FIELDS.some((k) => !!draft[k].trim() && !(k === 'body' && draft[k].trim() === given.trim())) || uploads.uploads.length > 0 || (draft.type === 'handoff' && planTyped(ho.plan))
  const add = useSubmit(async () => {
    setChecked(true)
    if (Object.keys(errors).length) return
    if (draft.type === 'handoff') {
      if (Object.keys(ho.errors).length) return
      const f = (appendBody(draft).fields ?? {}) as { stopped_at?: string; next?: string[]; work?: HandoffWriteBody['work'] }
      // Handed off again for the same words after a lost reply, it is the same
      // request, its versions too: the first may have moved them.
      // Handed off again once told that the summary was redacted, it says so, as another request.
      const over = told.current
      const key = idem.get(JSON.stringify([ticket, draft, ho.plan, ho.after, over]))
      const hb: HandoffWriteBody = tried.current?.idempotency_key === key ? tried.current : { ...handoffBody({ stopped_at: f.stopped_at ?? draft.stopped_at, next: f.next ?? [], work: f.work, body: draft.body }, ho.mine, ho.plan, ho.versions, ho.fields, ho.after), idempotency_key: key }
      if (over && hb.summary) hb.summary.over_redacted = true
      tried.current = hb
      try {
        const r = await call(() => api.POST('/v1/tickets/{key}/handoff', { params: { path: { key: ticket } }, body: hb }))
        idem.settle()
        told.current = false
        await uploads.keepCited(draft.body)
        const parts = [
          r.settled ? `${r.settled} item${r.settled === 1 ? '' : 's'} settled` : '',
          r.summary ? 'the summary edited' : '',
          hb.transition ? `moved to ${stateLabel(ho.cfg, hb.transition.to)}` : '',
          hb.park ? 'parked' : hb.release ? 'released' : '',
        ].filter(Boolean)
        toast(`Handed off ${ticket}${parts.length ? `: ${parts.join(', ')}` : ''}.`, 'success')
        noteUnknownMentions(toast, r)
        ho.reset()
        void ho.reload()
        // Released or parked, the claim line reads the claim again.
        if (hb.release || hb.park) invalidate(claimKey(ticket))
        // The composer starts again after a hand-off: its default type, empty (R183, B2-G15).
        if (clearOnAdd) reset(start.type)
        onAdded(r.handoff, r.event_seq)
      } catch (e) {
        idem.settle(e)
        if (saidRedacted(e)) told.current = true
        // A version that moved meanwhile is read again, so the form, kept, sends with it.
        void ho.reload()
        throw e
      }
      return
    }
    const q = draft.type === 'answer' && shown.current?.q?.id === draft.target ? shown.current.q : undefined
    const r = await idem.send(ticket, { ...appendBody(draft, q && readId(q)), ...(template ? { template } : {}) } as EntryAppendBody, (body) => call(() => api.POST('/v1/tickets/{key}/entries', { params: { path: { key: ticket } }, body }))).catch((e: unknown) => {
      if (q) shown.current?.refused(q, e)
      throw e
    })
    // Told as soon as the post settles, before the cited pictures are kept (R289 N2).
    if (draft.type === 'answer' && draft.target) questionClosed(ticket, draft.target, r.event_seq)
    await uploads.keepCited(draft.body)
    const what = r.entry.number ? `${r.entry.number}` : `the ${TYPE_LABELS[draft.type].toLowerCase()}`
    const answered = r.entry.question_state ? ` The question is ${r.entry.question_state}.` : ''
    toast(`Added ${what}.${answered}`, 'success')
    noteUnknownMentions(toast, r)
    if (clearOnAdd) reset()
    onAdded(r.entry.id, r.event_seq)
  })
  const showErr = (k: keyof EntryDraft) => (checked || (k === 'evidence' && draft.confidence === 'verified') ? errors[k] : undefined)
  function reset(type?: ComposerType) {
    setTemplate(undefined)
    setGiven('')
    chose.current = false
    switched.current = false
    setChecked(false)
    setDraft((d) => fresh(type ?? d.type))
  }
  const applyTemplate = (key: string, text: string) => {
    setTemplate(key)
    const after = (body: string) => (body.trim() ? `${body.replace(/\s+$/, '')}\n\n${text}` : text)
    if (!typed) setGiven(after(draft.body))
    setDraft((d) => ({ ...d, body: after(d.body) }))
  }
  return { draft, set, setType, aim, switched, answered, forget, dirty: dirty || uploads.uploads.length > 0, typed: typed && !add.busy, add, showErr, uploads, ticket, template, applyTemplate, ho, checked, reset, shown }
}

/** The decisions the composer names at most; the rest are one line to Decide's queue for the ticket (R209 item 5's ruling). */
export const COMPOSER_DECISIONS_MAX = 2

type Draft = ReturnType<typeof useEntryDraft>

/** The fields each type adds, above the text (the question's addressee is placed by each way). */
function TypeFields({ c, config }: { c: Draft; config: Config | undefined }) {
  const { draft, set, showErr } = c
  return (
    <>
      {draft.type === 'evidence' && (
        <TextField
          label="Evidence key"
          kind="handle"
          name="evidence_key"
          value={draft.evidence_key}
          onChange={(e) => set('evidence_key', e.target.value)}
          placeholder="e.g. checkout-runs"
          maxLength={128}
          spellCheck={false}
          autoCapitalize="none"
          hint="Newer evidence of the same key supersedes the older."
          error={showErr('evidence_key')}
        />
      )}
      {draft.type === 'finding' && (
        <div className={s.pair}>
          <Select
            label="Severity"
            name="severity"
            value={draft.severity}
            onChange={(e) => set('severity', e.target.value)}
            options={[{ value: '', label: 'Choose…' }, ...(config?.severities?.length ? config.severities : defaultSeverities).map((v) => ({ value: v }))]}
            error={showErr('severity')}
          />
          <TextField label="Where" name="at" value={draft.at} onChange={(e) => set('at', e.target.value)} placeholder="e.g. checkout/totals.go:88" maxLength={200} hint="A file in the repository and its line, or a place in the product." error={showErr('at')} />
        </div>
      )}
      {draft.type === 'handoff' && (
        <>
          {/* Only Stopped at is required: it says what it wants, the rest is
              marked optional, and where the work is folds with its one
              shared limit (round 3, R3-34). */}
          <TextArea label="Stopped at" name="stopped_at" rows={2} value={draft.stopped_at} onChange={(e) => set('stopped_at', e.target.value)} maxLength={400} hint={`What is done and where it stopped. ${limitText(400 - [...draft.stopped_at].length, 400)}`} error={showErr('stopped_at')} />
          <TextArea label="Next steps (optional)" name="next" rows={3} value={draft.next} onChange={(e) => set('next', e.target.value)} hint={NEXT_STEPS_HINT} error={showErr('next')} />
          <Disclosure summary="Where the work is (optional)" open={!!draft.branch || !!draft.head || !!draft.paths || !!showErr('paths') || undefined} testid="composer-where">
            <p className={s.whereHint}>The branch, the head revision and the paths together take at most 300 bytes.</p>
            <div className={s.pair}>
              <TextField label="Branch" name="branch" value={draft.branch} onChange={(e) => set('branch', e.target.value)} spellCheck={false} autoCapitalize="none" />
              <TextField label="Head revision" name="head" value={draft.head} onChange={(e) => set('head', e.target.value)} spellCheck={false} autoCapitalize="none" />
            </div>
            <TextArea label="Paths" name="paths" rows={2} value={draft.paths} onChange={(e) => set('paths', e.target.value)} hint={PATHS_HINT} error={showErr('paths')} />
          </Disclosure>
        </>
      )}
    </>
  )
}

/** Confidence and evidence: folded where they rarely apply (a note, a question, a hand-off), open where they do. */
function Proof({ c, quiet, folded, className }: { c: Draft; quiet?: boolean; folded?: boolean; className?: string }) {
  const { draft, set, showErr } = c
  const proof = (
    <div className={s.pair}>
      <Select
        label="Confidence"
        name="confidence"
        value={draft.confidence}
        onChange={(e) => set('confidence', e.target.value)}
        options={[{ value: '', label: 'No confidence given' }, 'verified', 'inferred', 'assumed']}
        hint="Verified needs evidence."
      />
      <div className={s.evidence}>
        <TextArea
          label="Evidence"
          kind="urls"
          name="evidence"
          rows={2}
          value={draft.evidence}
          onChange={(e) => set('evidence', e.target.value)}
          placeholder={EVIDENCE_PLACEHOLDER}
          hint={EVIDENCE_HINT}
          error={showErr('evidence')}
        />
        <CiteAttachment ticket={c.ticket} cited={draft.evidence.split('\n').map((l) => l.trim())} onCite={(id) => set('evidence', draft.evidence.trim() ? `${draft.evidence.replace(/\s+$/, '')}\n${id}` : id)} />
      </div>
    </div>
  )
  const fold = folded || draft.type === 'note' || draft.type === 'question' || draft.type === 'handoff'
  return fold ? (
    <Disclosure summary="Confidence and evidence (optional)" plain={quiet} className={className} open={!!draft.confidence || !!draft.evidence || !!showErr('evidence') || undefined} testid="composer-proof">
      {proof}
    </Disclosure>
  ) : (
    proof
  )
}

function Body({ c, label, rows, hideLabel, placeholder, testId, footer, quiet, members, self }: { c: Draft; label: string; rows: number; hideLabel?: boolean; placeholder?: string; testId: string; footer?: ReactNode; quiet?: 'rest' | 'open'; members: MemberView[]; self: string }) {
  // Typing "@" offers the workspace's members, the writer left out (BAT-67).
  const offered = useMemo(() => mentionable(members, self), [members, self])
  return (
    <MarkdownEditor
      apiField="entry.append body"
      members={offered}
      quiet={quiet}
      label={c.draft.type === 'handoff' ? 'Details (optional)' : label}
      hideLabel={hideLabel}
      name="body"
      rows={rows}
      value={c.draft.body}
      onChange={(v) => c.set('body', v)}
      maxBytes={ENTRY_BODY_MAX}
      error={c.showErr('body')}
      placeholder={placeholder}
      testId={testId}
      previewTestId="composer-preview"
      footer={footer}
      uploader={c.uploads}
    />
  )
}

/**
 * The addressee's grouped picker, at Automatic until the asker chooses
 * (BAT-225): the line under it says whom the server asks on this ticket.
 * worksOn: who works the ticket by the rule the server applies first.
 */
function Addressee({ c, members, asker, ticket, worksOn, onTicket, compact }: { c: Draft; members: MemberView[]; asker: Asker; ticket: string; worksOn?: string; onTicket?: OnTicket; compact?: boolean }) {
  const groups = useMemo(() => questionGroups(members, asker), [members, asker])
  const auto = c.draft.addressee === AUTOMATIC
  const suggested = useSuggest(ticket.slice(0, ticket.lastIndexOf('-')), { for: ticket }, auto)
  const line = questionLine(suggested, { block: false, worksOn, ticket: onTicket })
  return (
    <GroupedPicker
      label="Addressed to"
      hideLabel={compact}
      groups={groups}
      multi={false}
      value={c.draft.addressee ? [c.draft.addressee] : []}
      onChange={(v) => c.set('addressee', v[0] ?? AUTOMATIC)}
      automatic={line}
      extra={{ value: ANY_HUMAN, label: 'Any human' }}
      you={asker.handle}
      empty="Choose who answers"
      hint={auto ? <AutoLineWords line={line} /> : compact ? undefined : 'A person, an agent, a role, or any human. A question asks for information; to choose between options, ask for a decision.'}
      error={c.showErr('addressee')}
      testid="composer-addressee"
    />
  )
}

/** The composer in the kit's dialog: Reply, Correct, and the hand-off a move asks for. Ask… is the Ask dialog (R248). */
export function Composer({ ticket, start, config, members, asker, defaultTo, onTicket, onAdded, onClose }: ComposerProps) {
  const c = useEntryDraft(ticket, start, onAdded)
  const { draft, add } = c
  const fixed = start.type === 'answer' || start.type === 'correction'
  // A reply is a note: another type says nothing of what it answers.
  const replies = draft.type === 'note'
  // An answer's question, in the words that hold once one was refused for others.
  const asked = useMemo(() => (start.type === 'answer' && start.target ? [start.target as EntryRow] : []), [start])
  const words = useAnswerWords(asked)
  const target = words.rows[0] ?? start.target
  const changed = words.changed(words.rows[0])
  const held = start.target && heldWords(add.error, start.target.id)
  useLayoutEffect(() => void (c.shown.current = { q: words.rows[0], refused: words.refused }))
  // Opened holding text (the asker's reply, R268): the focus on it, the
  // cursor after it, past the mention's space so no member list opens.
  // The dialog, a child, has focused the text by then.
  useEffect(() => {
    if (!start.body) return
    const t = document.querySelector<HTMLTextAreaElement>('form#composer textarea[name=body]')
    t?.setSelectionRange(t.value.length, t.value.length)
  }, [start.body])

  function onKeyDown(e: KeyboardEvent<HTMLFormElement>) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault()
      void add.run()
    }
  }

  const title = start.replyTo && replies ? `Reply to ${start.replyTo} on ${ticket}` : start.type === 'answer' ? 'Reply to the question' : start.type === 'correction' ? 'Correct an entry' : `Add an entry to ${ticket}`

  return (
    <Dialog
      title={title}
      onClose={onClose}
      wide
      dirty={c.typed}
      // Back to what opened it (round 3, R3-12).
      returnFocus={() => document.querySelector<HTMLElement>('[data-testid="composer-body"]')}
      initialFocus={fixed || start.replyTo ? 'textarea' : 'select'}
      footer={
        <>
          <span className={s.keys}>
            <Shortcut keys={['Mod+Enter']} /> adds it
          </span>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="composer" variant="primary" busy={add.busy} data-testid="composer-add">
            {draft.type === 'handoff' ? handoffButton(c.ho.after) : `Add ${TYPE_LABELS[draft.type].toLowerCase()}`}
          </Button>
        </>
      }
    >
      <form id="composer" className={s.form} noValidate onKeyDown={onKeyDown} onSubmit={(e) => (e.preventDefault(), void add.run())} data-testid="composer">
        {draft.type === 'handoff' ? <HandoffRefused error={add.error} ticket={ticket} /> : <ProblemNotice error={held ? undefined : add.error} />}
        {start.target && target && (fixed || replies) && (
          <blockquote className={s.target} data-testid="composer-target">
            <span className={s.muted}>
              {start.type === 'answer' ? 'Answering' : start.type === 'correction' ? 'Correcting' : 'Replying to'} {entryTitle(start.target)} by {start.target.author}:
            </span>{' '}
            {start.type === 'correction' ? plainText(start.target.excerpt, { cut: start.target.truncated }) : wordsNow(target)}
          </blockquote>
        )}
        {start.type === 'answer' && (
          <div role="status">
            {changed && (
              <p className={s.questionChanged} data-testid="composer-question-changed">
                {changed}
                {held && NOT_SENT}
              </p>
            )}
          </div>
        )}
        {start.target && !fixed && !replies && (
          <p className={s.muted} data-testid="composer-not-reply">
            Only a note replies to an entry: this won’t say what it answers, and {start.target.author} isn’t told of it.
          </p>
        )}
        {!(fixed && start.target) && (
          <Select
            label="Type"
            name="type"
            value={draft.type}
            onChange={(e) => c.setType(e.target.value as ComposerType)}
            options={COMPOSER_TYPES.map((t) => ({ value: t, label: TYPE_LABELS[t] }))}
            hint={typeHint[draft.type]}
          />
        )}
        {draft.type === 'question' && (
          <>
            <Addressee c={c} members={members} asker={asker} ticket={ticket} worksOn={defaultTo} onTicket={onTicket} />
            <AddresseeNote addressee={draft.addressee} members={members} asker={asker} />
          </>
        )}
        <TypeFields c={c} config={config} />
        {draft.type === 'handoff' && <HandoffExtras h={c.ho} checked={c.checked} error={add.error} />}
        <Body c={c} label="Text" rows={6} testId="composer-body" members={members} self={asker.handle} />
        <Proof c={c} />
      </form>
    </Dialog>
  )
}

/** After what changed: the answer typed was not taken. */
const NOT_SENT = ' Your answer is not sent yet: post it again to send it.'

export interface InlineComposerHandle {
  focus: () => void
  /**
   * Empties the composer once its words went elsewhere (a decision's card
   * sent with them as its comment): the text, its type's fields and the
   * pictures the sent words do not cite, so no draft is left behind. It
   * holds on to all it has when that is no longer the words carried there
   * (typed since, the card closed while its Send counted), or none were.
   */
  clear: (sent: string, carried: string) => void
}

/**
 * The composer, the activity's last item, as ticket.html draws it
 * (.composer; R121b): one quiet box, the text, then one bar with the type,
 * a question's addressee, "⌘ Enter to post" and Post. In use, the shared
 * editor's tabs and toolbar (R52) come in under the text, and the
 * confidence and evidence disclosure and a question's note on who answers
 * under the box. It is in use from a focus or the end of a press inside it
 * until one lands outside it, and while it holds text, a confidence or a
 * problem.
 * Post is quiet: the view's one primary action is Move, or Approve (R92).
 * After a post the text clears and the type stays; after a hand-off the
 * composer starts again as a note (R183).
 */
export function InlineComposer({
  ticket,
  config,
  members,
  asker,
  defaultTo,
  onTicket,
  onAdded,
  handle,
  onDirty,
  decisions = [],
  decisionsCut = false,
  onAnswerOnCard,
  questions: toMe = NO_QUESTIONS,
  questionsAt,
}: Omit<ComposerProps, 'start' | 'onClose'> & {
  /** The open questions to the writer, oldest first (useQuestionsToMe): the composer starts as an answer to the first (R209 item 1). */
  questions?: EntryRow[]
  /** The as_of_seq of the read that listed `questions`: a question closed on the page stays dropped until a read at or past its close (R289 N1). */
  questionsAt?: number
  handle?: (h: InlineComposerHandle) => void
  onDirty?: (dirty: boolean) => void
  /** The ticket's open decisions that wait on the writer: in use, each is named with Answer on its card (R209, BAT-48). */
  decisions?: Pick<DecisionBrief, 'key' | 'question'>[]
  /** The queue holds more than the page read, so its count reads "50+". */
  decisionsCut?: boolean
  /** Opens a decision's card over the ticket with the composer's words in its comment. */
  onAnswerOnCard?: (key: string, words: string) => void
}) {
  const c = useEntryDraft(ticket, { type: 'note' }, onAdded, true)
  const { draft, add } = c
  useDraft(c.typed)
  const words = useAnswerWords(toMe, questionsAt)
  const questions = words.rows
  // The composer starts as an answer when a question to the writer is open
  // (R209 item 1): an untouched note is aimed at the oldest; an answer
  // whose question closed moves to the next, else to a note. The type, the
  // line over the bar and Post all read from the draft's type and target,
  // so Post as a note instead switches the three at once.
  const asked = useMemo(() => questions.filter((q) => !c.answered.some((d) => d.id === q.id)), [questions, c.answered])
  const aimed = draft.type === 'answer' ? asked.find((q) => q.id === draft.target) : undefined
  const { aim, switched, dirty, forget } = c
  useEffect(() => forget(questionsAt), [questions, questionsAt, forget])
  useEffect(() => {
    if (draft.type === 'answer' && !aimed) aim(asked[0]?.id)
    else if (draft.type === 'note' && asked.length && !switched.current && !dirty) aim(asked[0].id)
  }, [asked, aimed, draft.type, dirty, aim, switched])
  const named = aimed ?? asked.find((q) => q.id === draft.target) ?? asked[0]
  // Each question's correction as this box first had it: another one since,
  // or none, is said beside what is typed, which stays (BAT-325).
  const changed = words.changed(named)
  // An answer names the words the box shows at the press; refused since others hold, the box has those (BAT-326).
  useLayoutEffect(() => void (c.shown.current = { q: aimed, refused: words.refused }))
  const held = named && heldWords(add.error, named.id)
  const chooseType = (type: ComposerType) => {
    switched.current = true
    if (type === 'answer') aim(named?.id)
    else c.setType(type)
  }
  // Whether text is typed, for a panel that asks before closing over it
  // (the board's in-place ticket, the owner's report F2): said in the same
  // commit as the keystroke, so an Esc pressed at once already asks.
  useLayoutEffect(() => {
    onDirty?.(c.typed)
  }, [c.typed, onDirty])
  useLayoutEffect(() => () => onDirty?.(false), [onDirty])
  const ref = useRef<HTMLElement>(null)
  // In use: from a focus or a press inside the box until one lands outside
  // it. A press is counted too, since a browser that gives a pressed button
  // no focus (Safari) would otherwise fold the box under the press. A press
  // counts as it ends (pointerup or pointercancel), and a focus it gives
  // waits for that end too: the tools coming in over the bar would move a
  // pressed button from under the press, and the press would be lost
  // (review-46a F1). A focus from the keyboard counts at once.
  const [inUse, setInUse] = useState(false)
  const pressing = useRef<() => void>(undefined)
  useEffect(() => () => pressing.current?.(), [])
  const press = () => {
    if (pressing.current) return
    const end = () => {
      stop()
      setInUse(true)
    }
    const stop = () => {
      pressing.current = undefined
      document.removeEventListener('pointerup', end, true)
      document.removeEventListener('pointercancel', end, true)
    }
    pressing.current = stop
    document.addEventListener('pointerup', end, true)
    document.addEventListener('pointercancel', end, true)
  }
  const use = { onFocus: () => void (pressing.current || setInUse(true)), onPointerDown: press }
  // The paths the host mark step below offers: the refusal then points at it.
  const [marking, setMarking] = useState(0)
  useEffect(() => {
    if (!inUse) return
    const away = (e: Event) => {
      if (e.target instanceof Node && !ref.current?.contains(e.target)) setInUse(false)
    }
    const focused = (e: Event) => {
      if (focusLeft(ref.current, e.target)) setInUse(false)
    }
    document.addEventListener('pointerdown', away, true)
    document.addEventListener('focusin', focused, true)
    return () => {
      document.removeEventListener('pointerdown', away, true)
      document.removeEventListener('focusin', focused, true)
    }
  }, [inUse])
  // A confidence chosen keeps its disclosure in view, as typed text keeps the tools.
  const open = inUse || c.dirty || !!draft.confidence || !!add.error
  const latest = useRef(c)
  latest.current = c
  useEffect(() => {
    handle?.({
      focus: () => {
        const area = ref.current?.querySelector<HTMLTextAreaElement>('textarea[name="body"]')
        area?.scrollIntoView({ block: 'center' })
        area?.focus({ preventScroll: true })
      },
      clear: (sent, carried) => {
        if (!carried.trim() || latest.current.draft.body !== carried) return
        void latest.current.uploads.keepCited(sent)
        latest.current.reset('note')
      },
    })
  }, [handle])
  // An answer sent while the line that says the question changed is out of
  // sight, by the keyboard in a long text, waits: the line comes into view
  // and says so, and the next press sends it (BAT-325).
  const changeLine = useRef<HTMLParagraphElement>(null)
  const [unsent, setUnsent] = useState<string>()
  const change = changed && `${named?.id} ${named?.correction?.id ?? ''}`
  useEffect(() => {
    if (held && outOfSight(changeLine.current)) changeLine.current?.scrollIntoView({ block: 'center' })
    // Once for each refusal.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [add.error])
  const post = () => {
    if (!aimed || !change || change === unsent || !outOfSight(changeLine.current)) return add.run()
    setUnsent(change)
    changeLine.current?.scrollIntoView({ block: 'center' })
  }
  function onKeyDown(e: KeyboardEvent<HTMLFormElement>) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault()
      void post()
    }
  }
  // A hand-off is its own card (ticket-2d.html, "handing off"): its
  // fields, the writer's items, the Also lines and one command's bar.
  if (draft.type === 'handoff')
    return (
      <section ref={ref} className={hs.card} role="group" aria-labelledby="ho-h" data-testid="composer-inline" {...use}>
        <form id="composer-inline-form" className={s.form} noValidate onKeyDown={onKeyDown} onSubmit={(e) => (e.preventDefault(), void post())} data-testid="composer">
          <p className={hs.title} id="ho-h">
            Hand off {ticket}
          </p>
          <HandoffRefused error={add.error} ticket={ticket} />
          <TypeFields c={c} config={config} />
          <HandoffExtras h={c.ho} checked={c.checked} error={add.error} />
          <div className={hs.bar} data-testid="composer-bar">
            <p className={hs.oneCmd}>{oneCommand(c.ho.after)}</p>
            <Button onClick={() => c.setType('note')} data-testid="handoff-cancel">
              Cancel
            </Button>
            <Button type="submit" variant="primary" busy={add.busy} data-testid="composer-add">
              {handoffButton(c.ho.after)}
            </Button>
          </div>
        </form>
      </section>
    )
  return (
    <section
      ref={ref}
      className={s.inline}
      aria-label={`Add an entry to ${ticket}`}
      data-testid="composer-inline"
      {...use}
    >
      <form id="composer-inline-form" className={s.form} noValidate onKeyDown={onKeyDown} onSubmit={(e) => (e.preventDefault(), void post())} data-testid="composer">
        <ProblemNotice error={held ? undefined : add.error} brief={marking > 0 ? `${marking === 1 ? 'A path needs' : `${marking} paths need`} a host: mark ${marking === 1 ? 'it' : 'them'} below, or edit the text.` : undefined} />
        <TypeFields c={c} config={config} />
        {/* One box, as ticket.html's composer is: the text, then the bar
            inside its frame, with the type, a question's addressee, "⌘
            Enter to post" and Post; in use, the editor's tabs and toolbar
            between them. */}
        <Body
          c={c}
          label="New entry"
          hideLabel
          rows={2}
          members={members}
          self={asker.handle}
          quiet={open ? 'open' : 'rest'}
          placeholder={
            draft.type === 'question' ? 'Ask a question. Markdown works.' : aimed ? `Answer ${questionName(aimed)}. Markdown works.` : `Write a ${TYPE_LABELS[draft.type].toLowerCase()}. Markdown works.`
          }
          testId="composer-body"
          footer={
            <>
            {/* The question the entry answers, or, posted as something
                else, the question still open to the writer, with the one
                switch between them (replies-compose.html view 2). */}
            <div role="status">
              {open && changed && (
                <p ref={changeLine} className={s.questionChanged} data-testid="composer-question-changed">
                  {changed}
                  {(change === unsent || held) && NOT_SENT}
                </p>
              )}
            </div>
            {open && named && (
              <div className={s.decisionLine} data-testid="composer-question" data-id={named.id}>
                <Reply size={14} />
                <span className={s.decisionQ}>
                  <b>
                    {aimed ? `Answers ${questionName(aimed)}` : `${named.author} asked you ${atDayClock(named.created_at, Date.now())}`}
                    {named.correction ? `, corrected ${dayClock(named.correction.created_at, Date.now())}` : ''}:
                  </b>{' '}
                  <span className={named.correction ? undefined : s.decisionText}>{wordsNow(named)}</span>
                  {/* Corrected (BAT-325): the words it was asked in, once read, below those that hold. */}
                  {named.correction && named.excerpt && (
                    <span className={s.questionWas}>
                      Asked as: <del>{plainText(named.excerpt, { cut: named.truncated })}</del>
                    </span>
                  )}
                </span>
                <Button type="button" variant="link" size="sm" onClick={() => chooseType(aimed ? 'note' : 'answer')} data-testid="composer-question-switch">
                  {aimed ? 'Post as a note instead' : 'Post as its answer instead'}
                </Button>
              </div>
            )}
            {/* A decision waiting on the writer is answered on its card,
                never by an entry: the line leads there with the words
                typed (R209, BAT-48). */}
            {open &&
              onAnswerOnCard &&
              decisions.slice(0, COMPOSER_DECISIONS_MAX).map((d) => (
                <div key={d.key} className={s.decisionLine} data-testid="composer-decision" data-key={d.key}>
                  <Fork size={14} />
                  <span className={s.decisionQ}>
                    <b>{d.key} waits on your answer:</b> <span className={s.decisionText}>{d.question}</span>
                  </span>
                  <Button type="button" size="sm" onClick={() => onAnswerOnCard(d.key, draft.body)} data-testid="composer-decision-answer">
                    Answer on its card
                  </Button>
                </div>
              ))}
            {open && onAnswerOnCard && (decisionsCut || decisions.length > COMPOSER_DECISIONS_MAX) && (
              <p className={s.decisionMore} data-testid="composer-decision-more">
                <Link to={decisionsHref(`?ticket=${encodeURIComponent(ticket)}`)}>
                  {decisionsCut
                    ? `and ${DECISIONS_WAITING_PAGE}+ more decisions wait on you`
                    : `and ${decisions.length - COMPOSER_DECISIONS_MAX} more decision${decisions.length - COMPOSER_DECISIONS_MAX === 1 ? ' waits' : 's wait'} on you`}
                </Link>
              </p>
            )}
            <div className={s.bar} data-testid="composer-bar">
              <Select
                label="Entry type"
                hideLabel
                name="type"
                value={draft.type}
                onChange={(e) => chooseType(e.target.value as ComposerType)}
                options={[...(asked.length ? (['answer'] as const) : []), ...COMPOSER_TYPES].map((t) => ({ value: t, label: TYPE_LABELS[t] }))}
                className={s.barSelect}
                data-testid="composer-type"
              />
              {aimed && (
                <span className={s.to}>
                  <span aria-hidden="true">to</span>
                  <Select
                    label="The question it answers"
                    hideLabel
                    name="target"
                    value={aimed.id}
                    onChange={(e) => c.set('target', e.target.value)}
                    options={asked.map((q) => ({ value: q.id, label: questionName(q) }))}
                    className={s.barSelect}
                    data-testid="composer-answer-to"
                  />
                </span>
              )}
              {draft.type === 'question' && (
                <span className={s.to}>
                  <span aria-hidden="true" data-testid="composer-to-word">
                    to
                  </span>
                  <Addressee c={c} members={members} asker={asker} ticket={ticket} worksOn={defaultTo} onTicket={onTicket} compact />
                </span>
              )}
              <EntryTemplates ws={c.ticket.slice(0, c.ticket.lastIndexOf('-'))} type={draft.type} chosen={c.template} onChoose={c.applyTemplate} />
              <span className={s.hint} data-testid="composer-hint">
                <Shortcut keys={['Mod+Enter']} /> to post
              </span>
              <Button type="submit" size="sm" busy={add.busy} data-testid="composer-add">
                {draft.type === 'question' ? 'Ask' : aimed ? 'Answer' : asked.length ? `Post ${TYPE_LABELS[draft.type].toLowerCase()}` : 'Post'}
              </Button>
            </div>
            </>
          }
        />
        <HostMarkStep error={add.error} body={draft.body} onBody={(b) => c.set('body', b)} onPost={post} busy={add.busy} onShown={setMarking} />
        {draft.type !== 'note' && draft.type !== 'question' && draft.type !== 'answer' && <Proof c={c} />}
        {open && draft.type === 'question' && <AddresseeNote addressee={draft.addressee} members={members} asker={asker} />}
        {open && (draft.type === 'note' || draft.type === 'question' || draft.type === 'answer') && <Proof c={c} quiet folded className={s.proof} />}
      </form>
    </section>
  )
}

/** One list for a composer with no question, so that it stays the same. */
const NO_QUESTIONS: EntryRow[] = []

function outOfSight(e: Element | null): boolean {
  const at = e?.getBoundingClientRect()
  return !!at && (at.top < 0 || at.bottom > window.innerHeight)
}

/**
 * Whether a live event may ask, answer, reopen or withdraw a question: an
 * entry's move, a question, an answer or a correction appended, an entry
 * superseded, a redaction (BAT-160).
 */
export function changesQuestions(e: { type: string; data?: unknown }): boolean {
  if (e.type === 'entry.state_set' || e.type === 'redaction.applied') return true
  if (e.type !== 'entry.appended') return false
  const d = (e.data ?? {}) as { type?: string; supersedes?: string }
  return !d.type || d.type === 'question' || d.type === 'answer' || d.type === 'correction' || !!d.supersedes
}

/** How long after a read of the open questions was lost it is made again: twice as long after each more in a row, up to 48 seconds, and from the start for each new event. */
const QUESTIONS_RETRY_MS = 3000

/**
 * The ticket's open questions to the writer, oldest first, read again
 * whenever the ticket is read at a later event (`as_of_seq`): a question
 * asked, answered, reopened or withdrawn since is seen, though marking one
 * moves neither the ticket's entries, state nor version. A page whose feed
 * hears the ticket's events passes heard, the newest event that changesQuestions
 * says may change them, and they are read again only when it moves.
 * None until read, which `read` tells; `open` is each open question, whoever it is to. `at` is the as_of_seq or event the rows were read at or
 * past (InlineComposer's questionsAt).
 */
export function useQuestionsToMe(read: { ticket: { key: string }; as_of_seq?: number } | undefined, viewer: Pick<Viewer, 'handle' | 'roles'>, heard?: number): { rows: EntryRow[]; open?: EntryRow[]; at?: number; read?: boolean } {
  const [rows, setRows] = useState<{ rows: EntryRow[]; open?: EntryRow[]; at?: number; read?: boolean }>({ rows: [] })
  const ticket = read?.ticket.key
  const seq = read?.as_of_seq
  const seqRef = useRef(seq)
  seqRef.current = seq
  const when = heard ?? seq
  const [again, setAgain] = useState(0)
  const lost = useRef(0)
  const { handle } = viewer
  const roles = viewer.roles.join(',')
  // Whatever has them read anew starts the pauses again at the shortest: an event heard says that the server is there.
  useEffect(() => {
    lost.current = 0
  }, [ticket, handle, roles, when])
  useEffect(() => {
    if (!ticket || !handle) return
    let live = true
    let retry: ReturnType<typeof setTimeout> | undefined
    const at = Math.max(seqRef.current ?? 0, when ?? 0) || undefined
    // A redaction is one of what it is read again for, with the rest of the page.
    afterRedaction(() => openQuestions(ticket)).then(
      (qs) => live && setRows({ rows: questionsToMe(qs, { handle, roles: roles ? roles.split(',') : [] }), open: qs, at, read: true }),
      // An event is heard once: a read that the network or a busy server lost is made again, or the box would keep a corrected question's old words (BAT-325).
      (e) => {
        if (live && !(e instanceof ApiError && !e.problem.retryable)) retry = setTimeout(() => setAgain((n) => n + 1), QUESTIONS_RETRY_MS * 2 ** Math.min(lost.current++, 4))
      },
    )
    return () => {
      live = false
      clearTimeout(retry)
    }
  }, [ticket, handle, roles, when, again])
  return rows
}

/** Who answers the question, and how; a warning when it would come back to the asker. */
function AddresseeNote({ addressee, members, asker }: { addressee: string; members: MemberView[]; asker: Asker }) {
  // Automatic's line under To says who answers.
  if (!addressee || addressee === AUTOMATIC) return null
  const back = backToAsker(addressee, asker)
  const m = memberOf(addressee, members)
  const role = addressee.startsWith('role:') ? addressee.slice(5) : ''
  const holders = role ? members.filter((x) => x.access !== 'viewer' && (x.roles ?? []).includes(role) && x.handle !== asker.handle) : []
  return (
    <p className={s.who} data-testid="composer-who" aria-live="polite">
      {m?.kind === 'agent' ? (
        <>
          <AgentTag /> {m.handle} answers with an answer entry on this ticket; it shows in the activity, and your question links to it.
        </>
      ) : m ? (
        // A person is not told: the question waits on this ticket. Said
        // plainly, with the way that does reach them (round 3, R3-27).
        <>{m.handle} is not notified: it waits on this ticket until they open it. To put it in their Decide queue, ask for a decision instead.</>
      ) : addressee === 'any_human' ? (
        <>Any human member may answer; an agent may not. Nobody is notified: it waits on this ticket until someone opens it.</>
      ) : role ? (
        <>
          Anyone acting as {role} answers{holders.length ? `: ${holders.map((x) => (x.kind === 'agent' ? `${x.handle} (agent)` : x.handle)).join(', ')}` : ''}. Its people are not notified: it waits on this ticket until they open it.
        </>
      ) : null}
      {back && (
        <span className={s.back} data-testid="composer-back">
          {' '}
          {back}
        </span>
      )}
    </p>
  )
}

const typeHint: Record<string, string> = {
  note: 'Anything worth keeping; older notes collapse after the next hand-off or 14 days.',
  status: 'Where the work stands; it supersedes the previous status.',
  question: 'Asks someone; open until its addressee answers.',
  evidence: 'Proof of something, under a key; it supersedes older evidence of the key.',
  finding: 'A problem found, numbered F1, F2 and so on; open until resolved or declined.',
  handoff: 'Where the work stopped and what comes next; it supersedes the previous hand-off.',
}

/**
 * "Use a template…" (templates.md, Choosing a template): the active entry
 * templates for the composer's type; choosing one puts its sections into the
 * text as headings. Without templates for the type, it is absent.
 */
function EntryTemplates({ ws, type, chosen, onChoose }: { ws: string; type: string; chosen?: string; onChoose: (key: string, text: string) => void }) {
  const list = useTemplates(ws)
  const fits = (list.data?.templates ?? []).filter((t) => t.state === 'active' && t.target_kind === 'entry' && (!t.target || t.target === type))
  if (fits.length === 0) return null
  return (
    <Popover label="Use a template…" text={chosen ? templateName(chosen) : 'Use a template…'} variant="ghost" size="sm" align="start" fixed testid="composer-template">
      {(close) =>
        fits.map((t) => (
          <PopoverItem
            key={t.key}
            testid="composer-template-item"
            onClick={() => {
              void call(() => api.GET('/v1/workspaces/{ws}/templates/{key}', { params: { path: { ws, key: t.key } } })).then((r) => onChoose(t.key, descriptionFrom(r.template.sections)))
              close()
            }}
          >
            {templateName(t.key)}
          </PopoverItem>
        ))
      }
    </Popover>
  )
}
