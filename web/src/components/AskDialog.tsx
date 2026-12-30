// The Ask dialog (D68 B; ask-1.html, ask-choices.html question 3 B): ask a
// person, an agent, a role or any human, never yourself, on the ticket you
// are on, on another ticket found by key or words, or on a new question
// ticket. On a ticket, About starts at that ticket; elsewhere at a new
// question ticket. The question may block a ticket it goes on until it is
// answered. The toast says where the answer will show. The q key opens it
// on every page (Layout). To starts at Automatic (BAT-225): the server
// asks who works the ticket, else the board's pick from similar tickets,
// and the line under To says whom before Ask.

import { useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useNavigate } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { needsKeys, useMembers, useTicket } from '../api/queries'
import { invalidate, useApi } from '../api/useApi'
import { backToAsker, questionGroups } from '../lib/addressees'
import { ASKED_NOBODY, askedWhom, questionLine, questionTo, useSuggest, type SuggestBody } from '../lib/autoAssign'
import { ANY_HUMAN } from '../lib/raiseAddressee'
import { GroupedPicker } from '../ui/picker/Picker'
import { AUTOMATIC } from '../ui/picker/types'
import { askedName, askedToast, askPlan, findTickets, keyTyped, type AskAbout } from '../lib/ask'
import { leaveThen } from '../lib/drafts'
import { mentionable, noteUnknownMentions } from '../lib/mentions'
import { problemText } from '../lib/problem'
import { citedIds, pointHeld, refusalText, useUploads, withoutHeld } from '../lib/uploads'
import { newKey, useIdemKey, useSubmit } from '../lib/useSubmit'
import { useClaim } from '../pages/ticket/HoldLine'
import { useSession } from '../session'
import { Button } from '../ui/Button'
import { Checkbox } from '../ui/Check'
import { Dialog } from '../ui/Dialog'
import { MarkdownEditor } from '../ui/MarkdownEditor'
import { SearchField } from '../ui/SearchField'
import { Select, type Option } from '../ui/Select'
import { useToast } from '../ui/Toast'
import { problemOf, ProblemNotice } from './ProblemNotice'
import { AutoLineWords } from './AutoLineWords'
import s from './AskDialog.module.css'

export interface AskDialogProps {
  /** The workspace asked in: its members answer, and a new question ticket is made there. None: the person chooses (R248). */
  ws?: string
  /** With no ws: the workspaces offered in the Workspace select, and the one it starts at. */
  workspaces?: Option[]
  start?: string
  /** With workspaces: none was chosen (no page's workspace, none used last), so the select takes the first focus (R248); else To does (R284). */
  chooseFirst?: boolean
  /** The ticket the asker is on, if any: About starts there, and To at whom a question there starts addressed to. */
  ticket?: string
  onClose: () => void
}

export function AskDialog({ ws: given, workspaces, start, chooseFirst, ticket, onClose }: AskDialogProps) {
  const { me } = useSession()
  const [ws, setWs] = useState(given ?? start ?? '')
  const mship = me?.memberships.find((m) => m.workspace === ws)
  const asker = useMemo(() => ({ handle: me?.person.handle ?? '', roles: mship?.roles ?? [], human: true }), [me, mship])
  const members = useMembers(ws || undefined)
  const memberList = useMemo(() => members.data?.members ?? [], [members.data])
  // Typing "@" in the question offers the workspace's members, the asker left out (BAT-67).
  const offered = useMemo(() => mentionable(memberList, me?.person.handle), [memberList, me])
  const groups = useMemo(() => questionGroups(memberList, asker), [memberList, asker])
  const here = useTicket(ticket)
  const claim = useClaim(ticket)
  // To starts at Automatic: on a ticket the server asks who works it (the
  // live claim's holder, else the agent that last edited its summary, else
  // its one assignee; R306), else the board's pick.
  const [chosenTo, setTo] = useState<string>()
  const to = chosenTo ?? AUTOMATIC
  // A role the asker holds, or any human, comes back to them (R94).
  const back = to ? backToAsker(to, asker) : ''
  const [text, setText] = useState('')
  // A pasted or dropped picture is held in the browser until Ask (R249).
  const pics = useUploads(undefined, { hold: true, until: 'you ask' })
  const [about, setAbout] = useState<AskAbout>(ticket ? 'this' : 'new')
  const [query, setQuery] = useState('')
  const [other, setOther] = useState('')
  const [block, setBlock] = useState(false)
  const [checked, setChecked] = useState(false)
  // Another ticket…: a key typed reads that ticket exactly; words find
  // among the first 100 rows ticket.list gives, read once.
  const exactKey = about === 'other' ? keyTyped(query, ws) : undefined
  const exact = useTicket(exactKey)
  const list = useApi(about === 'other' ? `ticket.list:ask:${ws}` : null, () =>
    call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { limit: 100 } } })),
  )
  const found = useMemo(() => {
    if (!exactKey) return findTickets(list.data?.tickets ?? [], query, to === AUTOMATIC ? '' : to)
    const t = exact.data?.ticket
    return t ? [{ key: t.key, title: t.title, assignees: t.assignees }] : []
  }, [exactKey, exact.data, list.data, query, to])
  const chosen = other || (exactKey && found.length > 0 ? exactKey : '')
  const target = about === 'this' ? ticket : about === 'other' ? chosen : undefined
  // Automatic's line: whom the server would ask, for the ticket asked on,
  // or from the question's words on a new question ticket.
  const waits = about !== 'new' && block
  const suggestBody: SuggestBody = target ? { for: target } : { text: withoutHeld(text).trim() }
  const suggested = useSuggest(ws, suggestBody, to === AUTOMATIC && !!(suggestBody.for || suggestBody.text))
  const onTicket = about === 'this' && here.data ? { holder: claim.data?.active?.actor, summaryBy: here.data.current?.summary?.edited?.by?.handle, assignees: here.data.ticket.assignees ?? [] } : undefined
  const autoLine = questionLine(suggested, { block: waits, ticket: onTicket })
  const errors = {
    to: to ? undefined : 'Choose whom to ask.',
    text: withoutHeld(text).trim() ? undefined : 'Write the question.',
    other: about === 'other' && !chosen ? 'Find the ticket to ask on, and choose it.' : undefined,
  }
  const toast = useToast()
  const navigate = useNavigate()
  // A question ticket made before a refused append is not made again.
  const made = useRef<string | undefined>(undefined)
  // Pictures stored before a refused append: the ticket they are on, which
  // Ask again asks on, and each held reference's attachment.
  const sentTo = useRef<string | undefined>(undefined)
  const stored = useRef(new Map<string, string>())
  // One key for the ticket and one for the question, each kept while what it
  // sends stays the same (BAT-233): Ask again after a lost reply is the same
  // question, not a second one.
  const ticketKey = useIdemKey()
  const entryKey = useIdemKey()

  const ask = useSubmit(async () => {
    setChecked(true)
    if (errors.to || errors.text || errors.other) return
    const plan = askPlan({ about, ticket: target, addressee: to, text, block, members: memberList })
    let key = sentTo.current ?? made.current ?? plan.ticket
    // With Automatic, a question ticket is made with assign auto, so it is
    // assigned to whom the board picks, and the question then asks its one
    // assignee: the two name the same agent (R250).
    const auto = to === AUTOMATIC
    if (plan.create && !key) {
      const r = await ticketKey.send(ws, { ...plan.create, ...(auto ? { assign: 'auto' as const, assignees: [] } : {}) }, (b) => call(() => api.POST('/v1/workspaces/{ws}/tickets', { params: { path: { ws } }, body: b })))
      made.current = r.ticket.key
      key = made.current
    }
    if (!key) return
    // The held files go to the ticket the question lands on, then the
    // question cites its stored pictures; one refused is named, and its
    // reference taken out. Only what the text still cites goes, as on New
    // ticket: a held picture whose reference was deleted by hand is let go.
    const cited = citedIds(text)
    const held = pics.uploads.filter((u) => u.state === 'held' && (!u.picture || (u.held !== undefined && cited.has(u.held))))
    for (const u of pics.uploads) if (u.state === 'held' && !held.includes(u)) pics.cancel(u.key)
    let refused = ''
    if (held.length) {
      sentTo.current = key
      const out = await pics.sendHeld(key)
      for (const u of out) if (u.state === 'stored' && u.held && u.ack) stored.current.set(u.held, u.ack.id)
      refused = out
        .filter((u) => u.state === 'refused')
        .map((u) => ` ${u.name}: ${refusalText(u.problem)}`)
        .join('')
    }
    const body = pointHeld(text, stored.current).trim()
    const entry = { ...plan.entry, fields: questionTo(to, plan.block) }
    const r = await entryKey.send(key, { ...entry, body }, (b) => call(() => api.POST('/v1/tickets/{key}/entries', { params: { path: { key: key! } }, body: b })))
    pics.markSent()
    if (refused) toast(`Not attached to ${key}:${refused}`, 'error')
    noteUnknownMentions(toast, r)
    if (plan.block) {
      await call(() => api.POST('/v1/tickets/{key}/waits', { params: { path: { key: key! } }, body: { kind: 'question', target: r.entry.id, idempotency_key: newKey() } })).catch((e: unknown) =>
        toast(`The question is asked, but its wait was not added: ${e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail}`, 'error'),
      )
    }
    invalidate(needsKeys.all)
    // Whom it went to is the reply's, never the line's preview.
    const whom = askedWhom(to, r.assigned)
    toast(whom ? askedToast(whom) : ASKED_NOBODY, 'success')
    onClose()
    // The page under it may hold a text of its own.
    if (plan.create) leaveThen(() => navigate(`/t/${key}`))
  })

  function onKeyDown(e: KeyboardEvent<HTMLFormElement>) {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault()
      void ask.run()
    }
  }

  // Once a question ticket was made, or held pictures went to a ticket, a
  // retry asks there: About and the workspace are locked to it, and the
  // dialog says why. No ticket made is left without its question.
  const locked = sentTo.current ?? made.current

  const choice = (value: AskAbout, head: string, sub: string | undefined, line: string, testid: string) => (
    <li className={about === value ? s.on : undefined}>
      <label>
        <input type="radio" name="ask-about" checked={about === value} onChange={() => setAbout(value)} disabled={locked !== undefined} data-testid={testid} />
        <span className={s.pm}>
          <b>{head}</b>
          {sub && <span>{sub}</span>}
        </span>
        <span className={s.pt}>{line}</span>
      </label>
    </li>
  )

  return (
    <Dialog
      title="Ask a question"
      onClose={onClose}
      wide
      dirty={(text.trim() !== '' || pics.uploads.length > 0) && !ask.busy}
      initialFocus={workspaces && chooseFirst ? 'select[name=workspace]' : '[data-testid="ask-to"] [data-testid="picker-open"]'}
      testid="ask-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button type="submit" form="ask-form" variant="primary" busy={ask.busy} data-testid="ask-submit">
            Ask
          </Button>
        </>
      }
    >
      <form id="ask-form" className={s.form} noValidate onKeyDown={onKeyDown} onSubmit={(e) => (e.preventDefault(), void ask.run())}>
        <ProblemNotice error={ask.error} />
        {workspaces && (
          <Select
            label="Workspace"
            name="workspace"
            value={ws}
            disabled={locked !== undefined}
            onChange={(e) => {
              // Another workspace's members and tickets: whom it asks and the ticket found start again.
              setWs(e.target.value)
              setTo(undefined)
              setQuery('')
              setOther('')
            }}
            options={workspaces}
            data-testid="ask-ws"
          />
        )}
        {/* A made question ticket is assigned to whom it asks: To is locked with About, so the two name the same person (R250). */}
        <GroupedPicker
          label="To"
          groups={groups}
          multi={false}
          value={[to]}
          onChange={(v) => setTo(v[0] ?? AUTOMATIC)}
          automatic={autoLine}
          extra={{ value: ANY_HUMAN, label: 'Any human' }}
          you={asker.handle}
          hint={to === AUTOMATIC ? <AutoLineWords line={autoLine} /> : undefined}
          error={checked ? errors.to : undefined}
          disabled={made.current !== undefined}
          testid="ask-to"
        />
        {back && (
          <p className={s.hint} data-testid="ask-back" aria-live="polite">
            {back}
          </p>
        )}
        <MarkdownEditor
          apiField="entry.append body"
          label="Question"
          name="question"
          rows={3}
          value={text}
          onChange={setText}
          error={checked ? errors.text : undefined}
          testId="ask-text"
          members={offered}
          // ask-1.html's plain box: the Image button alone, no formatting and no Write or Preview tabs.
          actions={[]}
          preview={false}
          // A picture is kept in the browser until Ask, then stored on the ticket the question lands on (R249).
          uploader={pics}
        />
        <fieldset className={s.about}>
          <legend className={s.legend}>About</legend>
          {locked && (
            <p className={s.hint} data-testid="ask-locked">
              {sentTo.current ? `The pictures are stored on ${locked}` : `${locked} is made`}, so Ask again asks there.
            </p>
          )}
          <ul className={s.pick}>
            {ticket && choice('this', ticket, 'this ticket', here.data?.ticket.title ?? '', 'ask-about-this')}
            {choice('new', 'A new question ticket', undefined, ticket ? 'For a question no ticket holds yet' : 'Titled with the question; it holds the question and its answer', 'ask-about-new')}
            {choice(
              'other',
              'Another ticket…',
              undefined,
              to && to !== AUTOMATIC ? `Find one by key or words: ${askedName(to)}’s tickets first, then the newest changed` : 'Find one by key or words, the newest changed first',
              'ask-about-other',
            )}
          </ul>
          {about === 'other' && (
            <div className={s.find}>
              <SearchField label="Find a ticket by key or words" placeholder="Key or words" value={query} onChange={(v) => (setQuery(v), setOther(''))} disabled={locked !== undefined} testid="ask-find" aria-describedby="ask-find-hint" />
              <p id="ask-find-hint" className={s.hint}>
                A key finds that ticket. Words match the keys and titles of the workspace’s first 100 tickets; a search of every ticket’s text comes later.
              </p>
              {found.length > 0 && (
                <ul className={s.pick} aria-label="Tickets found">
                  {found.map((r) => (
                    <li key={r.key} className={chosen === r.key ? s.on : undefined}>
                      <label>
                        <input type="radio" name="ask-other" checked={chosen === r.key} onChange={() => setOther(r.key)} disabled={locked !== undefined} data-testid={`ask-other-${r.key}`} />
                        <span className={s.pm}>
                          <b>{r.key}</b>
                          {(r.assignees ?? []).length > 0 && <span>{(r.assignees ?? []).join(', ')}</span>}
                        </span>
                        <span className={s.pt}>{r.title}</span>
                      </label>
                    </li>
                  ))}
                </ul>
              )}
              {(exactKey ? exact.error !== undefined : list.data !== undefined && found.length === 0) && <p className={s.none}>No ticket matches.</p>}
              {checked && errors.other && <p className={s.error}>{errors.other}</p>}
            </div>
          )}
          {about !== 'new' && (
            <Checkbox
              className={s.block}
              label={`Wait for the answer before ${target || 'the ticket'} moves on`}
              checked={block}
              onChange={(e) => setBlock(e.target.checked)}
              data-testid="ask-block"
            />
          )}
        </fieldset>
      </form>
    </Dialog>
  )
}
