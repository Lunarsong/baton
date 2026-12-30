// Raising a decision (/w/:ws/decide/new, or "Ask for a decision" on a
// ticket; slice 2b plan, section 6; design 8; appendix A6): the question,
// 2 to 6 options with their explanations and trade-offs, the
// recommendation, a default with its deadline (the earliest the kind
// allows shown) and what happens then, the addressee and kind with who can
// answer, the urgency, evidence, the tickets it blocks, ratification, and
// supersedes when a ticket already carries a human's decision. What the
// server stores differently from what was sent (a kind, an action) is said
// after the raise.
//
// The addressee is an explicit choice, with no default (ruling R94): the
// form says when the request would come back to the asker, and for an
// agent offers only the kinds that agent may answer, says whether its
// connection holds decide, and names the kinds it may not answer and why.
import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { getDecision, getMember, useConfig, useConnections, useMembers } from '../api/queries'
import type { DecisionOption, DecisionRaiseBody, DecisionRaiseOut, MemberView } from '../api/types'
import { invalidate } from '../api/useApi'
import { Page, useWorkspaceLabel } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { TicketPicker } from '../components/TicketPicker'
import { Plus } from '../icons'
import { backToAsker, decideScope, kindsForAgent, memberOf, roleAgentsMayAnswer, whyAgentMayNot } from '../lib/addressees'
import {
  allInForceNote,
  BLOCKS_MAX,
  deadlineProblem,
  earliestDeadline,
  fromLocalInput,
  gatherInForce,
  humanAddressee,
  kindsOf,
  leavesAllInForce,
  parseRefs,
  parseTicketKeys,
  raiseRulesOf,
  strictOrder,
  TEXT_MAX_BYTES,
  toLocalInput,
  unrelatedFields,
  URGENCIES,
  utf8Bytes,
  whenText,
  whoAnswersText,
  humanOnlyKind,
} from '../lib/decisions'
import { cx } from '../lib/cx'
import { raiseAddressees } from '../lib/raiseAddressee'
import { limitText, plural } from '../lib/format'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { leaveThen, useDraft } from '../lib/drafts'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { ErrorState } from '../ui/ErrorState'
import { GroupedPicker } from '../ui/picker/Picker'
import { Select } from '../ui/Select'
import { MarkdownEditor } from '../ui/MarkdownEditor'
import { TextArea, TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import f from './Forms.module.css'
import s from './decide/Decide.module.css'
import { StickyActions } from '../ui/StickyActions'
import { EVIDENCE_HINT } from '../lib/summary'
import { Disclosure } from '../ui/Disclosure'
import { setTitle } from '../lib/title'
import { useUploads } from '../lib/uploads'
import { attachmentRef } from '../lib/attachments'
import { OptionPictures } from './decide/RaisePictures'
import { Alert } from '../ui/Alert'
import { decisionsHref } from '../lib/dashboard'

const KEYS = ['A', 'B', 'C', 'D', 'E', 'F']

interface OptionDraft {
  key: string
  label: string
  explanation: string
  trade_off: string
}

const blank = (key: string): OptionDraft => ({ key, label: '', explanation: '', trade_off: '' })

export function RaiseDecisionPage() {
  const { ws = '' } = useParams()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const toast = useToast()
  const config = useConfig(ws)
  const wsLabel = useWorkspaceLabel(ws)
  const members = useMembers(ws)
  const { me, membership, isAdmin } = useSession()
  const cfg = config.data?.config
  const kinds = useMemo(() => strictOrder(kindsOf(cfg)), [cfg])
  const rules = raiseRulesOf(cfg)
  const idem = useIdemKey()
  const supersedesParam = params.get('supersedes') ?? ''
  const blockKeysParam = parseTicketKeys(params.get('blocks') ?? '')[0] ?? ''

  const [question, setQuestion] = useState('')
  // What the superseded decision put in the form, which is no text of the asker's.
  const [given, setGiven] = useState<(string | undefined)[]>([])
  const [context, setContext] = useState('')
  const [options, setOptions] = useState<OptionDraft[]>([blank('A'), blank('B')])
  // The options whose key is shown to change (round 1, R1-73).
  const [keyOpen, setKeyOpen] = useState<number[]>([])
  const [rec, setRec] = useState('A')
  const [reason, setReason] = useState('')
  // Correct my answer names who answers it and the kind (reversal).
  const [addressee, setAddressee] = useState(params.get('to') ?? '')
  const [kind, setKind] = useState(params.get('kind') ?? '')
  const [urgency, setUrgency] = useState<(typeof URGENCIES)[number]>('normal')
  // Off until chosen (audit F10): a newcomer never ships a default they did not pick.
  const [withDefault, setWithDefault] = useState(false)
  const [defOption, setDefOption] = useState('A')
  // The default follows the recommendation until the raiser chooses another.
  const [defChosen, setDefChosen] = useState(false)
  const [deadline, setDeadline] = useState('')
  const [onDeadline, setOnDeadline] = useState<'apply_default' | 'escalate' | 'keep_waiting'>('escalate')
  const [blocks, setBlocks] = useState<string[]>(() => parseTicketKeys(params.get('blocks') ?? ''))
  // The tickets it concerns, with no wait: the answer is written on each (R105).
  const [about, setAbout] = useState<string[]>(() => parseTicketKeys(params.get('about') ?? ''))
  const [evidence, setEvidence] = useState('')
  const [ratify, setRatify] = useState(false)
  const [supersedes, setSupersedes] = useState(supersedesParam)
  const [unrelated, setUnrelated] = useState('')
  // The decisions in force the refusals named (in_force), for the tickets
  // they were refused for, gathered across refusals (R198; R202 F3).
  const [inForce, setInForce] = useState<{ blocks: string; keys: string[] }>({ blocks: '', keys: [] })
  const [showChain, setShowChain] = useState(!!supersedesParam)
  const [checked, setChecked] = useState(false)
  // Each refused Ask moves the cursor to the first field that needs attention (audit F10).
  const [refused, setRefused] = useState(0)

  useEffect(() => {
    setTitle(`Ask for a decision · ${ws} · Baton`)
  }, [ws])

  // The first kind once the config is read: the agent default kind, as the server would choose.
  useEffect(() => {
    if ((!kind || (kinds.length && !kinds.some((x) => x.name === kind))) && kinds.length) setKind(rules.agent_default_kind && kinds.some((k) => k.name === rules.agent_default_kind) ? rules.agent_default_kind : kinds[0].name)
  }, [kinds, kind, rules.agent_default_kind])

  // A later decision starts from the one it supersedes: its question and options.
  useEffect(() => {
    if (!supersedesParam) return
    void getDecision(supersedesParam)
      .then((r) => {
        const d = r.decision
        setGiven([d.question, ...(d.options ?? []).flatMap((o) => [o.label, o.trade_off, o.explanation])])
        setQuestion((q) => q || d.question)
        setOptions((os) => (os.every((o) => !o.label) ? (d.options ?? []).map((o) => ({ key: o.key, label: o.label, explanation: o.explanation ?? '', trade_off: o.trade_off ?? '' })) : os))
        setBlocks((b) => (b.length ? b : (d.blocks ?? [])))
      })
      .catch(() => {})
  }, [supersedesParam])

  // An agent addressee: its roles whole (a cut member row lists only the
  // first), the kinds it may answer, and its connections' decide scope.
  const asker = useMemo(() => ({ handle: me?.person.handle ?? '', roles: membership(ws)?.roles ?? [], human: true }), [me, membership, ws])
  const chosen = memberOf(addressee, members.data?.members ?? [])
  const agent = chosen?.kind === 'agent' ? chosen : undefined
  // The whole row is used only for the agent it was read for: right after
  // a switch, the previous agent's roles never judge the new one (review q-11).
  const [whole, setWhole] = useState<{ handle: string; member: MemberView }>()
  const agentHandle = agent?.handle
  const agentCut = !!agent && !!agent.roles_count && agent.roles_count > (agent.roles ?? []).length
  useEffect(() => {
    if (!agentHandle || !agentCut) return
    let live = true
    void getMember(ws, agentHandle).then(
      (m) => live && setWhole({ handle: agentHandle, member: m }),
      () => undefined,
    )
    return () => {
      live = false
    }
  }, [agentHandle, agentCut, ws])
  const agentKinds = agent ? kindsForAgent(kinds, whole?.handle === agent.handle ? whole.member : agent) : undefined
  const connections = useConnections(agent ? ws : undefined)
  const decide = agent && connections.data ? decideScope(connections.data.connections ?? [], agent.handle, ws, isAdmin(ws) || !!me?.person.operator) : undefined
  // An agent is offered only the kinds it may answer: the kind follows, and
  // the form says so; the kind the user chose comes back when the addressee
  // is no longer an agent (review q-11).
  const [userKind, setUserKind] = useState('')
  const [kindChanged, setKindChanged] = useState<{ from: string; to: string }>()
  useEffect(() => {
    if (agentKinds && agentKinds.may.length && !agentKinds.may.some((x) => x.name === kind)) {
      setKindChanged({ from: kind, to: agentKinds.may[0].name })
      setKind(agentKinds.may[0].name)
    } else if (!agentKinds && kindChanged) {
      const back = userKind || kindChanged.from
      if (back && kinds.some((x) => x.name === back)) setKind(back)
      setKindChanged(undefined)
    }
  }, [agentKinds, kind, kindChanged, userKind, kinds])
  const back = backToAsker(addressee, asker)

  const k = kinds.find((x) => x.name === kind)
  // A role held only by agents, none of which may answer the kind: nobody
  // could answer it as addressed (review q-06), the owner's trap through a role.
  const role = addressee.startsWith('role:') ? addressee.slice(5) : ''
  const roleHolders = role ? (members.data?.members ?? []).filter((m) => (m.roles ?? []).includes(role)) : []
  const roleNobody = !!k && roleHolders.length > 0 && roleHolders.every((m) => m.kind === 'agent') && !roleAgentsMayAnswer(k, role, members.data?.members ?? [])
  const humans = useMemo(() => new Set((members.data?.members ?? []).filter((m) => m.kind === 'human').map((m) => m.handle)), [members.data])
  const byAddressee = humanAddressee(addressee, humans)
  const now = Date.now()
  const earliest = earliestDeadline(k, now)
  // A deadline starts a day out, or at the kind's earliest if later, on the hour.
  useEffect(() => {
    if (deadline || !k) return
    const start = Math.max(now + 86_400_000, earliest + 3_600_000)
    setDeadline(toLocalInput(Math.ceil(start / 3_600_000) * 3_600_000))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [k])

  // Agents, People (the asker marked "you") and Roles, then Any human; no default.
  const addressees = useMemo(() => raiseAddressees(members.data?.members ?? []), [members.data])
  const kindOptions = (agentKinds && agentKinds.may.length ? agentKinds.may : kinds).map((x) => ({ value: x.name, label: `${x.name}${humanOnlyKind(x) ? ' (humans only)' : ''}` }))

  const keysOk = options.map((o) => o.key)
  // Each option's pictures and the context's, uploaded to the ticket the
  // form names in Blocks or About tickets (rulings 18 and 32); Cancel and
  // leaving unsent withdraw them.
  const picTicket = blocks[0] ?? about[0]
  const optionUploads = useUploads(picTicket)
  const contextUploads = useUploads(picTicket)
  const [owner, setOwner] = useState<Record<string, number>>({})
  const [captions, setCaptions] = useState<Record<string, string>>({})
  const named = new Set([...blocks, ...about])
  const picturesOf = (i: number) => optionUploads.uploads.filter((u) => owner[u.key] === i)
  const strayPicture = optionUploads.uploads.find((u) => u.state === 'stored' && !named.has(u.ticket))
  const problems: Record<string, string> = {}
  if (optionUploads.busy || contextUploads.busy) problems.pictures = 'Waits for the upload to finish.'
  if (strayPicture) problems.pictures = `A picture is on ${strayPicture.ticket}, which this decision no longer names: name it in Blocks or About tickets again, or remove the picture.`
  if (!addressee) problems.addressee = 'Choose who answers.'
  else if (agentKinds && agentKinds.may.length === 0) problems.addressee = `${agent!.handle} may answer no kind of decision in ${ws}. Address a person, or a role, instead.`
  if (!question.trim()) problems.question = 'Ask the question.'
  else if ([...question].length > 300) problems.question = 'At most 300 characters.'
  options.forEach((o, i) => {
    if (!/^[A-Za-z0-9]{1,8}$/.test(o.key)) problems[`key${i}`] = 'At most 8 letters or digits.'
    else if (keysOk.indexOf(o.key) !== i) problems[`key${i}`] = 'Each key once.'
    if (!o.label.trim()) problems[`label${i}`] = 'Name the option.'
    else if ([...o.label].length > 80) problems[`label${i}`] = 'At most 80 characters.'
    if ([...o.trade_off].length > 200) problems[`trade${i}`] = 'At most 200 characters.'
    if ([...o.explanation].length > 300) problems[`expl${i}`] = 'At most 300 characters.'
  })
  if (!keysOk.includes(rec)) problems.rec = 'Recommend one of the options.'
  if ([...reason].length > 300) problems.reason = 'At most 300 characters.'
  if (utf8Bytes(context) > TEXT_MAX_BYTES) problems.context = `At most 4,096 bytes; ${utf8Bytes(context) - TEXT_MAX_BYTES} over.`
  const blockKeys = blocks
  if (blockKeys.length > BLOCKS_MAX) problems.blocks = `At most ${BLOCKS_MAX} tickets.`
  if (about.length > BLOCKS_MAX) problems.about = `At most ${BLOCKS_MAX} tickets.`
  if (withDefault) {
    if (!keysOk.includes(defOption)) problems.defOption = 'Choose the default option.'
    const dp = deadlineProblem(fromLocalInput(deadline), k, Date.now())
    if (dp) problems.deadline = dp
  }
  if (parseRefs(evidence).length > 10) problems.evidence = 'At most 10 references.'
  const valid = Object.keys(problems).length === 0

  // More answered decisions in force than Leaves in force lists, none
  // superseded: the raise leaves them all in force (R198).
  const known = inForce.blocks === blockKeys.join() ? inForce.keys : []
  const leaveAll = leavesAllInForce(known, supersedes)

  const submit = useSubmit(async () => {
    const fields: NonNullable<DecisionRaiseBody['fields']> = { urgency }
    if (blockKeys.length) fields.blocks = blockKeys
    if (about.length) fields.about = about
    if (context) fields.context = context
    if (withDefault) fields.default = { option: defOption, deadline: fromLocalInput(deadline)!, on_deadline: onDeadline }
    const ev = parseRefs(evidence)
    if (ev.length) fields.evidence = ev
    if (ratify) fields.requires_ratification = true
    if (supersedes.trim()) fields.supersedes = supersedes.trim().toUpperCase()
    Object.assign(fields, unrelatedFields(parseTicketKeys(unrelated), leaveAll))
    const body: DecisionRaiseBody = {
      question,
      options: options.map((o, i): DecisionOption => {
        const images = picturesOf(i)
          .filter((u) => u.state === 'stored' && u.ack)
          .map((u) => ({ image: attachmentRef(u.ack!.id), ...(captions[u.key]?.trim() ? { caption: captions[u.key].trim() } : {}) }))
        return { key: o.key, label: o.label, ...(o.explanation ? { explanation: o.explanation } : {}), ...(o.trade_off ? { trade_off: o.trade_off } : {}), ...(images.length ? { images } : {}) }
      }),
      recommendation: { option: rec, ...(reason ? { reason } : {}) },
      addressee,
      kind,
      fields,
      idempotency_key: idem.get(),
    }
    let r: DecisionRaiseOut
    try {
      r = await call(() => api.POST('/v1/workspaces/{ws}/decisions', { params: { path: { ws } }, body }))
      idem.settle()
      // Raised: the pictures are the decision's now; the context keeps what it cites.
      optionUploads.markSent()
      await contextUploads.keepCited(context)
    } catch (e) {
      idem.settle(e)
      if (e instanceof ApiError && e.problem.code === 'supersedes_or_unrelated_required') {
        setShowChain(true)
        const named = Array.isArray(e.problem.in_force) ? (e.problem.in_force as string[]) : []
        setInForce((known) => gatherInForce(known, blockKeys.join(), named))
      }
      if (e instanceof ApiError && e.problem.code === 'deadline_too_soon' && typeof e.problem.earliest === 'number') setDeadline(toLocalInput(Math.ceil((e.problem.earliest as number) / 60_000) * 60_000 + 60_000))
      throw e
    }
    const changed = (r.changed ?? []).map((c) => `its ${c.field.replace('_', ' ')} is ${c.stored}, not ${c.sent} (${c.why === 'reversal' ? 'it supersedes a human’s decision' : c.why === 'human_only' ? 'only humans may answer it, so a default cannot apply' : 'the raise rules'})`)
    toast(`${r.decision.key} raised${r.waits_created_count ? `, blocking ${plural(r.waits_created_count, 'ticket')}` : ''}${changed.length ? `; ${changed.join('; ')}` : ''}.`, 'success')
    invalidate((x) => x.startsWith('decision.list:'))
    for (const w of r.waits_created ?? []) invalidate(`ticket.get:${w.ticket}`)
    navigate(`/d/${r.decision.key}`)
  })

  // The asker's own words; what the address filled in (whom, the kind, the tickets, a superseded decision's words) is no draft (BAT-314).
  const words = [question, context, reason, evidence, ...options.flatMap((o) => [o.label, o.trade_off, o.explanation]), ...Object.values(captions)]
  useDraft((words.some((w) => !!w?.trim() && !given.includes(w)) || optionUploads.uploads.length + contextUploads.uploads.length > 0) && !submit.busy)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (valid) void submit.run()
    else setRefused((n) => n + 1)
  }

  useEffect(() => {
    if (!refused) return
    const first = document.querySelector<HTMLElement>('[data-testid="raise-form"] [aria-invalid="true"]')
    if (!first) return
    first.scrollIntoView({ block: 'center' })
    first.focus({ preventScroll: true })
  }, [refused])

  // Loading or failed, the page keeps its own frame and title (round 3,
  // R3-04); rules that could not be read are the overview's empty state
  // with Try again, never a form that cannot be sent.
  if (config.error && !cfg) return <ErrorState page="Ask for a decision" frame={{ sub: `${wsLabel}. It blocks the tickets you name until it is answered.` }} error={config.error} what={`The ${ws} authority rules`} onRetry={() => config.reload()} />
  if (config.loading && !cfg) return <Page title="Ask for a decision" sub={`${wsLabel}. It blocks the tickets you name until it is answered.`} loading="Loading the workspace's authority rules" />
  const err = (k: string) => (checked ? problems[k] : undefined)
  const setOpt = (i: number, patch: Partial<OptionDraft>) => setOptions((os) => os.map((o, j) => (j === i ? { ...o, ...patch } : o)))
  // In words a newcomer follows (round 1, R1-73).
  const ratifyHint = k?.ratification === 'required' ? 'This kind always needs it.' : 'A human confirms the answer before it counts (by default, the human who answers for you).'

  return (
    <Page title="Ask for a decision" sub={`${wsLabel}. It blocks the tickets you name until it is answered.`}>
      <ul className={s.raiseKinds} data-testid="raise-question-or-decision">
        <li>
          <strong>A decision</strong> chooses between options: the answerer picks one, and the tickets it blocks wait for it.
        </li>
        <li>
          <strong>A question</strong> asks for information, answered in words:{' '}
          {blockKeysParam ? (
            <Link to={`/t/${blockKeysParam}?ask`} data-testid="raise-ask-instead">
              ask a question on {blockKeysParam}
            </Link>
          ) : (
            'use Ask… on the ticket'
          )}{' '}
          instead.
        </li>
      </ul>
      <form className={s.form} onSubmit={onSubmit} noValidate data-testid="raise-form">
        <ProblemNotice error={submit.error} />
        <TextArea label="Question" value={question} onChange={(e) => setQuestion(e.target.value)} rows={2} error={err('question')} hint={limitText(300 - [...question].length, 300)} data-testid="raise-question" />

        {/* One level of boxes: each option is a card, with no frame around them all (F10). */}
        <fieldset className={s.raiseGroup} aria-label="Options">
          <legend className={s.raiseLegend}>Options: 2 to 6</legend>
          {options.map((o, i) => (
            <div key={i} className={s.optionEditor} data-testid="raise-option" role="group" aria-label={`Option ${o.key || i + 1}`}>
              {/* The option is named by its key, drawn as the card's key
                  mark; changing the key is there for whoever needs it
                  (round 1, R1-73). */}
              <div className={s.optionEditorHead}>
                <span className={s.optionMark} data-wide={String(o.key || i + 1).length > 1 || undefined} aria-hidden="true">
                  {o.key || i + 1}
                </span>
                {!keyOpen.includes(i) && !err(`key${i}`) && (
                  // An action in place, quiet like Remove beside it (round 3, R3-39).
                  <Button size="sm" variant="ghost" onClick={() => setKeyOpen((k) => [...k, i])}>
                    Change key<span className="sr-only"> of option {o.key}</span>
                  </Button>
                )}
                {options.length > 2 && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      // Its pictures go with it, withdrawn.
                      for (const u of picturesOf(i)) optionUploads.cancel(u.key)
                      setOwner((m) => Object.fromEntries(Object.entries(m).filter(([, j]) => j !== i).map(([k, j]) => [k, j > i ? j - 1 : j])))
                      setOptions((os) => os.filter((_, j) => j !== i))
                    }}
                    aria-label={`Remove option ${o.key}`}
                  >
                    Remove
                  </Button>
                )}
              </div>
              {/* The Label is the option's one required field and the words
                  the answerer picks: full width, unless the Key shows beside it (R2-22). */}
              <div className={cx(s.keyRow, (keyOpen.includes(i) || !!err(`key${i}`)) && s.keyRowOpen)}>
                {(keyOpen.includes(i) || !!err(`key${i}`)) && <TextField label="Key" kind="keys" value={o.key} onChange={(e) => setOpt(i, { key: e.target.value })} error={err(`key${i}`)} maxLength={8} />}
                <TextField label="Label" value={o.label} onChange={(e) => setOpt(i, { label: e.target.value })} error={err(`label${i}`)} data-testid={`raise-label-${i}`} />
              </div>
              <TextField label="Trade-off (optional)" value={o.trade_off} onChange={(e) => setOpt(i, { trade_off: e.target.value })} error={err(`trade${i}`)} hint="What it costs, in a line." data-testid={`raise-trade-${i}`} />
              <TextArea label="Explanation (optional)" value={o.explanation} onChange={(e) => setOpt(i, { explanation: e.target.value })} rows={2} error={err(`expl${i}`)} />
              <OptionPictures
                optionKey={o.key || String(i + 1)}
                uploads={optionUploads}
                mine={picturesOf(i)}
                captions={captions}
                named={named}
                onCaption={(k, v) => setCaptions((c) => ({ ...c, [k]: v }))}
                onAdd={(files) => {
                  for (const f of files) void optionUploads.add(f, { source: 'pick' }).then((k) => k && setOwner((m) => ({ ...m, [k]: i })))
                }}
              />
            </div>
          ))}
          {options.length < 6 && (
            <Button icon={<Plus size={14} />} onClick={() => setOptions((os) => [...os, blank(KEYS.find((x) => !os.some((o) => o.key === x)) ?? String(os.length + 1))])} data-testid="raise-add-option">
              Add an option
            </Button>
          )}
        </fieldset>

        <div className={s.row2}>
          <Select
            label="Recommendation"
            value={rec}
            onChange={(e) => {
              setRec(e.target.value)
              if (!defChosen) setDefOption(e.target.value)
            }}
            options={options.map((o) => ({ value: o.key, label: o.label ? `${o.key}: ${o.label}` : `${o.key} (not named yet)` }))}
            error={err('rec')}
            hint={options.some((o) => o.label.trim()) ? 'Marked on the card, never chosen for the answerer.' : 'Pick after naming the options. It is marked on the card, never chosen for the answerer.'}
            data-testid="raise-rec"
          />
          <TextField label="Why (optional)" value={reason} onChange={(e) => setReason(e.target.value)} error={err('reason')} />
        </div>

        <h2 className={s.raiseHeading}>Who answers</h2>
        <GroupedPicker
          label="Addressed to"
          groups={addressees.groups}
          extra={addressees.extra}
          you={asker.handle}
          multi={false}
          value={addressee ? [addressee] : []}
          onChange={(vs) => setAddressee(vs[0] ?? '')}
          empty="Choose who answers…"
          error={err('addressee')}
          hint="Who answers it: a person, an agent, a role or any human."
          testid="raise-addressee"
        />
        {/* Urgency beside Kind, so neither takes a row alone (F10). */}
        <div className={s.row2}>
          <Select
            label="Kind"
            value={kind}
            onChange={(e) => {
              setKind(e.target.value)
              setUserKind(e.target.value)
              setKindChanged(undefined)
            }}
            options={kindOptions}
            // Where the kinds are explained (round 3, R3-48).
            hint={<Link to={`/w/${ws}/admin/workflow?tab=authority`}>What each kind allows</Link>}
            data-testid="raise-kind"
          />
          <Select label="Urgency" value={urgency} onChange={(e) => setUrgency(e.target.value as typeof urgency)} options={URGENCIES} data-testid="raise-urgency" />
        </div>
        {back && (
          <p className={s.raiseWarn} role="status" data-testid="raise-back">
            {back}
          </p>
        )}
        {roleNobody && k && (
          <p className={s.raiseWarn} role="status" data-testid="raise-role-agents">
            Only agents hold role {role}, and none of them may answer {k.name}
            {humanOnlyKind(k) ? ', which is humans only' : ''}: address a person, or another role.
          </p>
        )}
        {agent && agentKinds && (
          <div className={s.raiseAgent} data-testid="raise-agent">
            <p>
              <Badge outline>agent</Badge>{' '}
              {agentKinds.may.length ? (
                <>
                  {agent.handle} may answer {agentKinds.may.map((x) => x.name).join(', ')}
                  {agentKinds.may.length < kinds.length ? '; only those are offered.' : '.'}
                </>
              ) : (
                <>{agent.handle} may answer no kind of decision here.</>
              )}
            </p>
            {kindChanged && kindChanged.from && (
              <p className={s.raiseWarnText} role="status" data-testid="raise-kind-changed">
                Kind changed to {kindChanged.to}: {agent.handle} may not answer {kindChanged.from}.
              </p>
            )}
            {agentKinds.not.length > 0 && (
              <p className={s.muted} data-testid="raise-agent-not">
                Not offered: {agentKinds.not.map(whyAgentMayNot).join('; ')}. Address a person for those.
              </p>
            )}
            <p data-testid="raise-agent-decide">
              {!decide ? (
                connections.error ? 'Whether one of its connections has decide could not be read.' : 'Reading its connections…'
              ) : decide.holds ? (
                // What it was given, not whether it runs now (review q-07).
                <>
                  {decide.connections.length === 1 ? 'Its connection' : 'Its connections'} {decide.connections.join(' and ')} {decide.connections.length === 1 ? 'has' : 'have'} the decide permission, which answering needs
                  {decide.maybe ? `, and may be in ${ws} (the list of its workspaces was cut)` : ''}.
                </>
              ) : decide.sure ? (
                <span className={s.raiseWarnText}>None of its connections here has decide, so it cannot answer until an admin gives one that permission.</span>
              ) : (
                <>You see only the connections you answer for; an admin can tell whether one of its connections has decide, which it needs to answer.</>
              )}
            </p>
          </div>
        )}
        <p className={s.who} data-testid="raise-who">
          Who can answer: {whoAnswersText(k, byAddressee ? addressee : false)}.
        </p>

        <h2 className={s.raiseHeading}>If nobody answers</h2>
        <label className={f.check}>
          <input type="checkbox" checked={withDefault} onChange={(e) => setWithDefault(e.target.checked)} data-testid="raise-with-default" />
          <span>Set a default and a deadline: what happens if nobody answers in time. Without one, it waits for an answer.</span>
        </label>
        {withDefault && (
          <div className={s.row2}>
            <Select
              label="Default option"
              value={defOption}
              onChange={(e) => {
                setDefChosen(true)
                setDefOption(e.target.value)
              }} options={options.map((o) => ({ value: o.key, label: `${o.key}: ${o.label || '…'}` }))} error={err('defOption')} />
            <TextField
              label="Deadline"
              type="datetime-local"
              value={deadline}
              min={toLocalInput(earliest)}
              onChange={(e) => setDeadline(e.target.value)}
              error={err('deadline') ?? (fromLocalInput(deadline) !== undefined ? deadlineProblem(fromLocalInput(deadline), k, now) || undefined : undefined)}
              hint={`Earliest allowed: ${whenText(earliest, now)}.`}
              data-testid="raise-deadline"
            />
            <Select
              label="Then"
              value={onDeadline}
              onChange={(e) => setOnDeadline(e.target.value as typeof onDeadline)}
              options={[
                { value: 'escalate', label: 'escalate' },
                { value: 'apply_default', label: 'apply the default' },
                { value: 'keep_waiting', label: 'keep waiting' },
              ]}
              hint={
                onDeadline === 'apply_default' && (humanOnlyKind(k) || byAddressee)
                  ? 'Only humans may answer it, so the default cannot apply: it is stored as escalate.'
                  : onDeadline === 'escalate'
                    ? 'It goes to the role’s humans and the admins.'
                    : onDeadline === 'apply_default'
                      ? 'The default option is answered, by the system.'
                      : 'Nothing happens; it waits.'
              }
              data-testid="raise-on-deadline"
            />
          </div>
        )}

        <h2 className={s.raiseHeading}>Context and links</h2>
        {/* Blocks beside About tickets (decision-2c.html, R105): a blocked
            ticket waits for the answer; one it is about does not, and gets
            the answer written on it all the same. */}
        <div className={s.pickRow}>
          <TicketPicker label="Blocks" addLabel="Add a ticket it blocks" value={blocks} onChange={setBlocks} error={err('blocks')} hint="Each waits for the answer. Up to 20." testid="raise-blocks" />
          <TicketPicker label="About tickets" addLabel="Add a ticket it is about" value={about} onChange={setAbout} error={err('about')} hint="Nothing waits; the answer is written on each. Up to 20." testid="raise-about" />
        </div>
        <MarkdownEditor
          apiField="decision.raise fields.context"
          label="Context (optional)"
          value={context}
          onChange={setContext}
          rows={4}
          maxBytes={TEXT_MAX_BYTES}
          error={err('context')}
          hint="Shown open on the card, under “Why this is asked”, or under its own first heading if it starts with one."
          testId="raise-context"
          uploader={picTicket ? contextUploads : undefined}
          noUploadHint="Name a ticket in Blocks or About tickets, then paste images."
        />
        {checked && problems.pictures && (
          <Alert tone="danger" testid="raise-pictures-problem">
            {problems.pictures}
          </Alert>
        )}
        <TextArea label="Evidence (optional)" kind="urls" value={evidence} onChange={(e) => setEvidence(e.target.value)} rows={2} error={err('evidence')} hint={EVIDENCE_HINT} />
        <label className={f.check}>
          <input type="checkbox" checked={ratify || k?.ratification === 'required'} disabled={k?.ratification === 'required'} onChange={(e) => setRatify(e.target.checked)} />
          <span>Needs ratification. {ratifyHint}</span>
        </label>

        {/* An optional part of the form opens with the kit's Disclosure, as
            Ask's evidence does (round 3, R3-39). */}
        <Disclosure summary="Replaces an earlier decision (optional)" open={showChain || undefined} onToggle={setShowChain} testid="raise-chain-open">
          <div className={s.row2}>
            <TextField label="Supersedes" value={supersedes} onChange={(e) => setSupersedes(e.target.value)} hint="The decision this one replaces. A human's decision is replaced only by a reversal." data-testid="raise-supersedes" />
            <TextField label="Leaves in force" value={unrelated} onChange={(e) => setUnrelated(e.target.value)} hint="Decisions on these tickets this one does not replace, separated by commas." data-testid="raise-unrelated" />
          </div>
          {leaveAll && <Alert testid="raise-unrelated-all">{allInForceNote(known)}</Alert>}
        </Disclosure>

        {/* Pinned on a phone: everything after Addressed to is optional or has
            its default, so Ask stays in reach (round 3, R3-11). */}
        <StickyActions className={f.actions}>
          {/* Beside Ask, what a refused Ask left to fix, as the page has scrolled to it (audit F10). */}
          {checked && !valid && (
            <span className={s.raiseSummary} role="alert" data-testid="raise-summary">
              {Object.keys(problems).length === 1 ? '1 field needs attention' : `${Object.keys(problems).length} fields need attention`}
            </span>
          )}
          <Button onClick={() => leaveThen(() => navigate(blockKeys[0] ? `/t/${blockKeys[0]}` : decisionsHref()))}>Cancel</Button>
          <Button type="submit" variant="primary" busy={submit.busy} data-testid="raise-submit">
            Ask
          </Button>
        </StickyActions>
      </form>
    </Page>
  )
}
