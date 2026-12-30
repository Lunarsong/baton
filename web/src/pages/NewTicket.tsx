import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { keys, useConfig, useMembers } from '../api/queries'
import { invalidate } from '../api/useApi'
import { CheckList } from '../components/CheckList'
import { autoFilesIn, autoStateHint, createAssign, createdWords, newTicketGroups, newTicketLine, readyState, stateName, useSuggestDraft, wouldAsk } from '../lib/autoAssign'
import { GroupedPicker } from '../ui/picker/Picker'
import { AUTOMATIC } from '../ui/picker/types'
import { FieldInput } from '../components/FieldInputs'
import { Page, useWorkspaceLabel } from '../components/Page'
import { ProblemNotice, problemOf } from '../components/ProblemNotice'
import { problemText } from '../lib/problem'
import { charsLeft, SUMMARY_LIMITS } from '../lib/summary'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { leaveThen, useDraft } from '../lib/drafts'
import { checkInput, edge, emptyInput, fieldSpec, holdsWords, inputValue, type FieldInput as Value, allowedTargets, isFinished, pathTo, startNeeds, startStates, stateLabel, type FieldSpec } from '../lib/workflow'
import { Button } from '../ui/Button'
import { ErrorState } from '../ui/ErrorState'
import { Select } from '../ui/Select'
import { MarkdownEditor } from '../ui/MarkdownEditor'
import { useMentionable } from '../lib/useMentionable'
import { Disclosure } from '../ui/Disclosure'
import { LineField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import { noteUnknownMentions } from '../lib/mentions'
import s from './Forms.module.css'
import { limitText, plural } from '../lib/format'
import { cx } from '../lib/cx'
import { citedIds, pointHeld, refusalText, useUploads, withoutHeld, type Upload } from '../lib/uploads'
import { StickyActions } from '../ui/StickyActions'
import { descriptionFrom, startingItems, type TemplateView } from '../lib/templates'
import { templateName, useTemplates } from './Templates'
import { Alert } from '../ui/Alert'
import { workspaceChoice } from '../lib/ask'
import { useSession } from '../session'
import { useMedia } from '../lib/hooks'
import { DRAFT_MIN, draftText } from '../lib/similar'
import { SimilarLine, SimilarPanel, useDraftSimilar } from './NewTicketSimilar'
import sim from './NewTicketSimilar.module.css'
import { AutoLineWords } from '../components/AutoLineWords'

/** The default priority: "normal" when the config has it, else the middle one. */
export function defaultPriority(priorities: string[]): string {
  if (priorities.includes('normal')) return 'normal'
  return priorities[Math.floor((priorities.length - 1) / 2)] ?? ''
}

/**
 * Create a ticket (/w/:ws/new, or c): title, its goal and description (the
 * summary's goal and notes, in the shared editor; ruling R94, audit F05),
 * state, type, priority, labels, assignees and fields. A ticket can so be
 * described when it is made, and moved to ready, which needs a goal,
 * without being opened again. The goal and description are sent as typed.
 *
 * A column's "+" opens it with that state chosen (?state=; R121b). The
 * ticket is made in the first state, then moved there one state at a time,
 * so every move is the server's to allow; the form asks for what each state
 * on the way needs. A refused move leaves the ticket at the last state it
 * reached, and the refusal is shown over its page.
 */
export function NewTicketPage() {
  const { ws = '' } = useParams()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const toast = useToast()
  const config = useConfig(ws)
  const wsLabel = useWorkspaceLabel(ws)
  const members = useMembers(ws)
  // Typing "@" in the goal and the description offers the workspace's members (BAT-67).
  const mentionOffer = useMentionable(ws)
  const cfg = config.data?.config
  const idem = useIdemKey()
  // Pictures pasted, dropped or picked in the description are kept in the
  // browser until Create (BAT-64); the summary edit that points at them has
  // its own key. stage says where Create is while it sends them.
  const pics = useUploads(undefined, { hold: true })
  const sumIdem = useIdemKey()
  const [stage, setStage] = useState('')

  const [title, setTitle] = useState('')
  const [goal, setGoal] = useState('')
  const [notes, setNotes] = useState('')
  // The headings the template last put there, also once it is taken away.
  const [given, setGiven] = useState('')
  const [type, setType] = useState('')
  const [priority, setPriority] = useState('')
  const [labels, setLabels] = useState<string[]>([])
  // Assignees start at Automatic (R476): the board picks, and the ticket files in Ready.
  const [assignees, setAssignees] = useState<string[]>([AUTOMATIC])
  const [values, setValues] = useState<Record<string, Value>>({})
  const [checked, setChecked] = useState(false)
  const [start, setStart] = useState(() => params.get('state') ?? '')
  const [reason, setReason] = useState('')
  const formRef = useRef<HTMLFormElement>(null)
  // A template (slice 4; F7; templates.md, Choosing a template): its fields
  // join the form, its sections go into the description as headings, and its
  // checklist's items, with their done-when, are the ticket's first items.
  const templates = useTemplates(ws)
  const [tpl, setTpl] = useState(() => params.get('template') ?? '')
  const [chosen, setChosen] = useState<TemplateView>()
  const [pendingTpl, setPendingTpl] = useState<string>()
  // Similar tickets (R425, option B): the ticket the report goes to instead
  // of a new one (duplicate_of), and those the new one relates to.
  const [addTo, setAddTo] = useState<string>()
  const [related, setRelated] = useState<string[]>([])
  const wide = useMedia('(min-width: 1000px)')
  const similarOn = !!cfg && cfg.similar?.human_create !== 'off'
  const similarRows = useDraftSimilar(ws, draftText(title, goal, notes), similarOn && [...title.trim()].length >= DRAFT_MIN, cfg?.similar)
  // Add my report to it follows its row (R439), and so does Related (R441):
  // once a row leaves the panel, its choice clears, so the button reads
  // Create ticket again and relates_to no longer names it.
  const shown = (k: string) => similarRows.some((r) => r.key === k)
  if (addTo && !shown(addTo)) setAddTo(undefined)
  if (!related.every(shown)) setRelated(related.filter(shown))
  const similar = {
    rows: similarRows,
    addTo,
    related,
    onAddTo: setAddTo,
    // relates_to takes 5 at most: a sixth is not added.
    onRelate: (k: string) => setRelated((was) => (was.includes(k) ? was.filter((x) => x !== k) : was.length < 5 ? [...was, k] : was)),
  }
  const seeded = useRef('')
  const ticketTemplates = (templates.data?.templates ?? []).filter((r) => r.state === 'active' && r.target_kind === 'ticket')

  // The workspace is a field (R283): among those where the person may file,
  // shown with two or more. Another one keeps the title, the goal, the
  // description and the pictures held for it; what its config may lack
  // (type, priority, labels, assignees, fields, the start state, the
  // template) starts again. Declared before the config's effect, which then
  // gives the new config's first type and priority.
  const { me } = useSession()
  const places = workspaceChoice(me?.memberships ?? []).options
  // Typed for a workspace the person only reads (R286): the select shows
  // with nothing chosen, even with one to file in, and Create waits for one.
  const reads = me?.memberships?.find((m) => m.workspace === ws && m.access === 'viewer')
  const onlyReads = reads ? `You only read ${reads.name ?? ws}.` : undefined
  const wsShown = useRef(ws)
  useEffect(() => {
    if (wsShown.current === ws) return
    wsShown.current = ws
    setType('')
    setPriority('')
    setLabels([])
    setAssignees([AUTOMATIC])
    setValues({})
    setStart('')
    setReason('')
    setTpl('')
    setPendingTpl(undefined)
    setChecked(false)
    seeded.current = ''
  }, [ws])

  useEffect(() => {
    if (!tpl) {
      setChosen(undefined)
      return
    }
    let live = true
    call(() => api.GET('/v1/workspaces/{ws}/templates/{key}', { params: { path: { ws, key: tpl } } })).then(
      (r) => {
        if (!live) return
        const t = r.template
        setChosen(t)
        if (t.target) setType(t.target)
        const text = descriptionFrom(t.sections)
        setNotes((n) => (n.trim() === '' || n === seeded.current ? text : n))
        seeded.current = text
        setGiven(text)
      },
      () => live && setChosen(undefined),
    )
    return () => {
      live = false
    }
  }, [tpl, ws])
  function chooseTemplate(next: string) {
    // Changing it asks first when something was typed (templates.md).
    if (notes.trim() !== '' && notes !== seeded.current) setPendingTpl(next)
    else setTpl(next)
  }

  useEffect(() => {
    if (!cfg) return
    setType((t) => t || cfg.types?.[0] || '')
    setPriority((p) => p || defaultPriority(cfg.priorities ?? []))
  }, [cfg])

  const initial = cfg?.workflow?.initial ?? ''
  const named = (st: string) => stateLabel(cfg, st)
  // The state it is made in: the first, or an open state the first reaches.
  const starts = startStates(cfg)
  // Automatic files the ticket in its ready state (D34 A): State turns to
  // it until the person picks another, where the board picks nobody.
  const auto = assignees.includes(AUTOMATIC)
  const ready = readyState(cfg)
  const target = starts.includes(start) ? start : auto && ready && starts.includes(ready) ? ready : initial
  const autoSends = auto && autoFilesIn(cfg, target)
  // With assign auto the server files it in ready itself when ready's needs
  // are met, else in the first state (auto_not_ready): nothing is moved, and
  // the form asks only what the first state needs.
  const path = autoSends ? [] : (pathTo(cfg, target) ?? [])
  // What every state on the way needs, the first state's own included.
  const needs = startNeeds(cfg, autoSends ? initial : target)
  const required = new Set(needs.fields)
  const whereNeeded = (field: string) => [initial, ...path].find((st) => (cfg?.workflow?.states?.find((x) => x.name === st)?.required_fields ?? []).includes(field)) ?? target
  const goalRequired = needs.summary.includes('goal')
  // Only the fields the first state, or a working state it moves to, needs:
  // a won't-fix reason or a merged revision makes no sense at creation
  // (round 1, R1-16).
  const nextNeeds = allowedTargets(cfg, initial)
    .filter((st) => !isFinished(cfg, st))
    .flatMap((st) => cfg?.workflow?.states?.find((x) => x.name === st)?.required_fields ?? [])
    .filter((f) => !f.startsWith('summary.'))
  const fromTemplate = (chosen?.fields ?? []).filter((f) => f.type !== 'checklist').map((f) => f.name)
  const offered = new Set([...required, ...nextNeeds, ...fromTemplate])
  for (const f of chosen?.fields ?? []) if (f.required && f.type !== 'checklist') required.add(f.name)
  const fieldNames = Object.keys(cfg?.fields ?? {}).filter((n) => offered.has(n))
  // A template's own fields that the config does not declare, typed from the template.
  const tplSpecs: FieldSpec[] = (chosen?.fields ?? [])
    .filter((f) => f.type !== 'checklist' && !fieldNames.includes(f.name))
    .map((f) => ({ path: `fields.${f.name}`, name: f.name, kind: (['text', 'revision', 'table', 'enum', 'url'] as const).find((k) => k === f.type) ?? 'text', max: f.max, columns: f.columns ?? undefined, values: f.values ?? undefined, hint: f.doc, humanOnly: f.writable_by === 'human' }))
  const specs = [...fieldNames.map((n) => fieldSpec(cfg, n)), ...tplSpecs]
  const titleError = title.trim() === '' ? 'Required.' : [...title].length > 200 ? 'At most 200 characters.' : ''
  // The states a goal is needed to enter, as this workspace's config says ("ready" in the seed).
  const needGoal = (cfg?.workflow?.states ?? []).filter((x) => (x.required_fields ?? []).includes('summary.goal')).map((x) => x.name)
  const goalLeft = charsLeft('goal', goal)
  const notesLeft = charsLeft('notes', notes)
  const goalError = goalRequired && goal.trim() === '' ? 'Required.' : goalLeft < 0 ? `At most ${SUMMARY_LIMITS.goal} characters; ${-goalLeft} over.` : ''
  const reasonError = needs.reason && reason.trim() === '' ? 'Required.' : ''
  const notesError = notesLeft < 0 ? `At most ${SUMMARY_LIMITS.notes.toLocaleString('en')} characters; ${(-notesLeft).toLocaleString('en')} over.` : ''
  const fieldErrors = Object.fromEntries(
    specs.map((sp) => {
      const v = values[sp.path]
      const filled = v !== undefined && JSON.stringify(inputValue(sp, v)) !== JSON.stringify(inputValue(sp, emptyInput(sp)))
      return [sp.path, required.has(sp.name) || filled ? checkInput(sp, v ?? emptyInput(sp)) : '']
    }),
  )

  // The preview sends what create ranks by (text, type and labels), so the line names whom create picks.
  const draftFields = filledFields(specs, values)
  // The draft's fields, summary and template go too: files_in says where the create files it, by the server's own check.
  const draftSummary = { ...(goal.trim() ? { goal } : {}), ...(notes.trim() ? { notes: withoutHeld(notes) } : {}) }
  const { view: suggested, current: suggestedNow } = useSuggestDraft(
    ws,
    {
      text: draftText(title, goal, notes),
      ...(type ? { type } : {}),
      ...(labels.length ? { labels } : {}),
      ...(Object.keys(draftFields).length ? { fields: draftFields } : {}),
      ...(Object.keys(draftSummary).length ? { summary: draftSummary } : {}),
      ...(chosen ? { template: chosen.key } : {}),
    },
    autoSends && [...title.trim()].length >= DRAFT_MIN,
  )
  // Where Create would ask the unsure_to role, the line says so, as the server decides it.
  const ask = wouldAsk(suggested, { cfg, members: members.data?.members ?? [], viewer: me?.person?.handle })
  const autoLine = newTicketLine(suggested, { type, state: stateName(cfg, target), ready: ready ? stateName(cfg, ready) : '', filesIn: !auto || autoSends, ask })

  const submit = useSubmit(async () => {
    const fields = filledFields(specs, values)
    // The goal and description go as the box holds them, byte for byte; an
    // empty or blank one is left out. The description goes without its held
    // pictures' references, as nothing is stored yet (BAT-64). Only what it
    // still cites goes to the ticket, as a post keeps only what it cites
    // (keepCited): a held picture whose reference was deleted by hand is let
    // go at Create; a file that is no picture has no reference and goes.
    const cited = citedIds(notes)
    const held = pics.uploads.filter((u) => u.state === 'held' && (!u.picture || (u.held !== undefined && cited.has(u.held))))
    const firstNotes = withoutHeld(notes)
    const summary = { ...(goal.trim() ? { goal } : {}), ...(firstNotes.trim() ? { notes: firstNotes } : {}) }
    if (held.length) setStage(`Creating the ticket, then sending ${plural(held.length, 'file')} to it…`)
    const who = createAssign(assignees, cfg, target)
    try {
      const r = await call(() =>
        api.POST('/v1/workspaces/{ws}/tickets', {
          params: { path: { ws } },
          body: {
            title: title.trim(),
            ...(type ? { type } : {}),
            ...(priority ? { priority } : {}),
            labels,
            ...(addTo ? { assignees: who.assignees } : who),
            ...(Object.keys(fields).length ? { fields } : {}),
            ...(Object.keys(summary).length ? { summary } : {}),
            ...(chosen ? { template: chosen.key } : {}),
            ...(addTo ? { duplicate_of: addTo } : related.length ? { relates_to: related } : {}),
            idempotency_key: idem.get(),
          },
        }),
      )
      idem.settle()
      invalidate(keys.workspaces)
      // The ticket stands whatever follows, so a handle its goal or
      // description names that is no member is told now.
      noteUnknownMentions(toast, r)
      // Added to an open ticket (duplicate_of): no ticket was filed, so the
      // held files go to that one and nothing is pointed or moved.
      const added = r.added_to
      const key = added ?? r.ticket.key
      // The held files go to the ticket, each with its progress on its chip,
      // then one summary edit points the description at the stored pictures
      // and takes out a refused one's reference; the ticket stands either way.
      let refused: Upload[] = []
      for (const u of pics.uploads) if (u.state === 'held' && !held.includes(u)) pics.cancel(u.key)
      if (held.length) {
        setStage(`Sending ${plural(held.length, 'file')} to ${key}…`)
        const out = await pics.sendHeld(key)
        refused = out.filter((u) => u.state === 'refused')
        const stored = new Map(out.filter((u) => u.state === 'stored' && u.held && u.ack).map((u) => [u.held!, u.ack!.id]))
        const pointed = pointHeld(notes, stored)
        if (!added && stored.size > 0 && pointed !== firstNotes) {
          setStage(`Pointing ${key}’s description at its pictures…`)
          try {
            await call(() => api.PATCH('/v1/tickets/{key}/summary', { params: { path: { key } }, body: { expected_version: 1, idempotency_key: sumIdem.get(key), notes: pointed } }))
          } catch (e) {
            const why = e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail
            pics.markSent()
            toast(`${key} was created and its pictures stored, but its description could not point at them: ${why}`, 'error')
            navigate(`/t/${key}`)
            return
          }
        }
      }
      pics.markSent()
      const notAttached = refused.map((u) => ` ${u.name}: ${refusalText(u.problem)}`).join('')
      if (added) {
        toast(`Your report was added to ${added}.${notAttached}`, refused.length ? 'error' : 'success')
        navigate(`/t/${added}`)
        return
      }
      // Automatic: the server filed it and picked; the toast says what it did.
      if (who.assign) {
        const notReady = r.warnings?.find((w) => w.code === 'auto_not_ready')?.detail
        toast(`${createdWords(key, r.assigned, { ready: stateName(cfg, target), type, notReady })}${notAttached}`, refused.length ? 'error' : 'success')
        navigate(`/t/${key}`)
        return
      }
      // Then on to the chosen state, one move at a time; the first refusal
      // stops there and is shown over the ticket's page.
      let version = r.ticket.version
      let at = initial
      for (const to of path) {
        try {
          const moved = await call(() =>
            api.POST('/v1/tickets/{key}/transition', {
              params: { path: { key } },
              body: { expected_version: version, to, ...(edge(cfg, at, to)?.guards?.requires_reason ? { reason: reason.trim() } : {}) },
            }),
          )
          version = moved.ticket.version
          at = to
        } catch (e) {
          const why = e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail
          toast(`${key} was created in ${named(at)}. The move to ${named(to)} was refused: ${why}${notAttached}`, 'error')
          navigate(`/t/${key}`)
          return
        }
      }
      toast(`${path.length ? `${key} created in ${named(target)}.` : `${key} created.`}${notAttached}`, refused.length ? 'error' : 'success')
      navigate(`/t/${key}`)
    } catch (e) {
      idem.settle(e)
      setStage('')
      throw e
    }
  })

  // Words of the person's own, not the headings a template put in the description (BAT-314).
  const own = notes.trim() !== '' && notes !== given
  const typed = own || [title, goal, reason].some((v) => v.trim() !== '') || specs.some((sp) => holdsWords(sp, values[sp.path])) || pics.uploads.length > 0
  useDraft(typed && !submit.busy)

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (onlyReads) return
    setChecked(true)
    if (titleError || goalError || notesError || reasonError || Object.values(fieldErrors).some(Boolean)) return
    void submit.run()
  }

  // Loading or failed, the page keeps its own frame and title (round 3,
  // R3-04); a config that could not be read is the overview's empty state
  // with Try again, never a form that cannot be sent.
  if (config.error && !cfg) return <ErrorState page="New ticket" frame={{ docTitle: `New ticket · ${ws}`, sub: wsLabel }} error={config.error} what={`The ${ws} config`} onRetry={() => config.reload()} />
  if (config.loading && !cfg) return <Page title="New ticket" docTitle={`New ticket · ${ws}`} sub={wsLabel} loading="Loading the workspace's config" />

  return (
    <Page title="New ticket" docTitle={`New ticket · ${ws}`} sub={wsLabel}>
      <ProblemNotice error={config.error ?? submit.error} />
      <div className={sim.cols}>
      <form ref={formRef} onSubmit={onSubmit} noValidate className={s.form} data-testid="new-ticket">
        {(places.length > 1 || (onlyReads && places.length > 0)) && (
          <Select
            label="Workspace"
            name="workspace"
            value={onlyReads ? '' : ws}
            onChange={(e) => navigate(`/w/${e.target.value}/new`, { replace: true })}
            options={onlyReads ? [{ value: '', label: 'Choose a workspace…', disabled: true }, ...places] : places}
            hint={onlyReads && `${onlyReads} Choose a workspace to file in.`}
            data-testid="new-ws"
          />
        )}
        {onlyReads && places.length === 0 && (
          <p className={cx(s.muted, s.small)} data-testid="new-only-reads">
            {onlyReads}
          </p>
        )}
        {/* Above Title: the template, None first, with Manage templates beside it. */}
        <div className={s.tplRow}>
          <Select
            label="Template"
            name="template"
            value={tpl}
            onChange={(e) => chooseTemplate(e.target.value)}
            options={[{ value: '', label: 'None' }, ...ticketTemplates.map((t) => ({ value: t.key, label: `${templateName(t.key)}${t.target ? ` · ${t.target}` : ''}` }))]}
            data-testid="new-template"
          />
          <Link to={`/w/${ws}/templates`} className={s.tplLink}>
            Manage templates
          </Link>
        </div>
        {pendingTpl !== undefined && (
          <Alert
            tone="warning"
            testid="new-template-replace"
            action={
              <>
                <Button
                  size="sm"
                  onClick={() => {
                    setNotes('')
                    seeded.current = ''
                    setTpl(pendingTpl)
                    setPendingTpl(undefined)
                  }}
                >
                  Replace
                </Button>
                <Button size="sm" variant="ghost" onClick={() => setPendingTpl(undefined)}>
                  Keep what I typed
                </Button>
              </>
            }
          >
            Replace what you typed with {pendingTpl ? `${templateName(pendingTpl)}’s sections` : 'no template'}? Title stays.
          </Alert>
        )}
        {/* It grows to show a long title whole, on a phone too (round 3, R3-31). */}
        <LineField
          label="Title"
          name="title"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          maxLength={200}
          hint={limitText(200 - [...title].length, 200)}
          error={checked && titleError ? titleError : undefined}
          autoFocus
          required
        />
        {!wide && similarRows.length > 0 && <SimilarLine {...similar} />}
        <MarkdownEditor
          apiField="ticket.create summary.goal"
          variant="inline"
          label={goalRequired ? 'Goal' : 'Goal (optional)'}
          name="goal"
          value={goal}
          onChange={setGoal}
          rows={2}
          onSubmit={() => formRef.current?.requestSubmit()}
          hint={`What does done look like? ${limitText(goalLeft, SUMMARY_LIMITS.goal)}${goalRequired ? ` Required, as ${needGoal.filter((st) => [initial, ...path].includes(st)).map(named).join(' and ') || named(target)} needs one.` : needGoal.length ? ` Moving to ${needGoal.map(named).join(' or ')} needs one.` : ''}`}
          error={checked && goalError ? goalError : undefined}
          testId="new-goal"
          members={mentionOffer}
        />
        <MarkdownEditor
          apiField="ticket.create summary.notes"
          label="Description (optional)"
          name="notes"
          value={notes}
          onChange={setNotes}
          rows={6}
          onSubmit={() => formRef.current?.requestSubmit()}
          hint={`The background, steps and links: shown first on the ticket, as its description. ${limitText(notesLeft, SUMMARY_LIMITS.notes)}`}
          error={checked && notesError ? notesError : undefined}
          testId="new-notes"
          members={mentionOffer}
          // A file is kept in the browser until the ticket exists (BAT-64).
          uploader={pics}
        />
        <div className={s.row}>
          <Select
            label="State"
            name="state"
            value={target}
            onChange={(e) => setStart(e.target.value)}
            options={starts.map((st) => ({ value: st, label: named(st) }))}
            hint={autoSends && ready && ready !== initial ? autoStateHint(cfg, suggestedNow ? suggested?.files_in : undefined, ready) : path.length ? `Made in ${named(initial)}, then moved to ${path.map(named).join(', then ')}.` : undefined}
            data-testid="new-state"
          />
          <Select label="Type" name="type" value={type} onChange={(e) => setType(e.target.value)} options={cfg?.types ?? []} />
          <Select label="Priority" name="priority" value={priority} onChange={(e) => setPriority(e.target.value)} options={cfg?.priorities ?? []} hint="Only a human may change it after creation." />
        </div>
        <CheckList
          legend="Labels"
          items={(cfg?.labels ?? []).map((l) => ({ value: l, label: <span className={s.lab}>{l}</span> }))}
          value={labels}
          onChange={setLabels}
          empty="This workspace declares no labels; an admin adds them in the config."
        />
        <GroupedPicker
          label="Assignees"
          groups={newTicketGroups(members.data?.members ?? [])}
          multi
          value={assignees}
          onChange={(v) => {
            // Choosing Automatic again turns State back to ready.
            if (v.includes(AUTOMATIC) && !auto) setStart('')
            setAssignees(v)
          }}
          automatic={autoLine}
          placeholder="Search agents and people"
          you={me?.person.handle}
          hint={auto ? <AutoLineWords line={autoLine} /> : undefined}
          empty={members.loading ? 'Loading members…' : 'No one'}
          testid="new-assignees"
        />
        {specs.length > 0 && (
          <Disclosure open={required.size > 0} summary={`Fields${required.size ? '' : ' (optional)'}`} testid="new-ticket-fields">
            {specs.map((sp) => (
              <FieldInput
                key={sp.path}
                spec={required.has(sp.name) ? { ...sp, hint: [sp.hint, `Required in ${named(whereNeeded(sp.name))}.`].filter(Boolean).join(' ') } : sp}
                ws={ws}
                value={values[sp.path] ?? emptyInput(sp)}
                onChange={(v) => setValues((xs) => ({ ...xs, [sp.path]: v }))}
                error={checked ? fieldErrors[sp.path] || undefined : undefined}
              />
            ))}
          </Disclosure>
        )}
        {startingItems(chosen?.fields).length > 0 && (
          <section className={s.tplItems} aria-labelledby="new-items" data-testid="new-template-items">
            <h2 id="new-items" className={s.tplItemsTitle}>
              Items this ticket starts with
            </h2>
            <ul>
              {startingItems(chosen?.fields).map((it, i) => (
                <li key={i}>
                  {it.text}
                  {it.done_when && <span className={s.tplDone}>Done when {it.done_when}</span>}
                </li>
              ))}
            </ul>
          </section>
        )}
        {needs.reason && (
          <LineField
            label={`Reason for the move${path.length > 1 ? 's' : ''}`}
            name="reason"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            maxLength={200}
            error={checked && reasonError ? reasonError : undefined}
            required
          />
        )}
        {/* Pinned on a phone, past the optional parts (round 3, R3-11). */}
        <StickyActions className={s.actions}>
          {stage && (
            <span role="status" className={cx(s.muted, s.small, s.stage)} data-testid="new-stage">
              {stage}
            </span>
          )}
          <Button onClick={() => leaveThen(() => navigate(`/w/${ws}/board`))}>Cancel</Button>
          <Button type="submit" variant="primary" busy={submit.busy} disabled={!!onlyReads}>
            {addTo ? `Add my report to ${addTo}` : 'Create ticket'}
          </Button>
        </StickyActions>
      </form>
      {wide && similarOn && (
        <div className={sim.col} data-testid="similar-column">
          {similarRows.length > 0 && <SimilarPanel {...similar} />}
        </div>
      )}
      </div>
    </Page>
  )
}

/** The fields a create sends: each filled input, as its field takes it. */
function filledFields(specs: readonly FieldSpec[], values: Record<string, Value>): Record<string, unknown> {
  const fields: Record<string, unknown> = {}
  for (const sp of specs) {
    const v = values[sp.path]
    if (v === undefined) continue
    const out = inputValue(sp, v)
    if (out === '' || (Array.isArray(out) && out.length === 0)) continue
    fields[sp.name] = out
  }
  return fields
}
