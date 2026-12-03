// New arc, /w/:ws/arcs/new (arcs plan section 6; docs/design/arcs/new-arc.html):
// the brief's sections, kept in this browser as a draft until it is filed.
// Save as idea files the arc in the arc workflow's first state, for anyone
// who may write here; Shape this files it and makes the arc workflow's move
// out of that state that a person makes without a reason (To shape), which
// needs the arcs permission at edit. The form asks the four the planner
// needs before Shape this; the server asks none of them. Where the brief
// goes: B2-G5 and R257 (lib/arcBrief.ts).
import { useEffect, useId, useMemo, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { api, ApiError, call } from '../../api/client'
import { useConfig } from '../../api/queries'
import { invalidate } from '../../api/useApi'
import { CheckList } from '../../components/CheckList'
import { Page, useWorkspaceLabel } from '../../components/Page'
import { ProblemNotice, problemOf } from '../../components/ProblemNotice'
import { ArcMark, Handoff, Info } from '../../icons'
import { shapeMove } from '../../lib/arcActions'
import { briefNotes, missingForShaping, noGosLines, noGosProblem, notesLeft, ROUGH_SIZES } from '../../lib/arcBrief'
import { arcsLevel, arcUp, arcWorkflowOf, capacityPlaces, placeOf, placeWords } from '../../lib/arcs'
import { clock, plural } from '../../lib/format'
import { noteUnknownMentions } from '../../lib/mentions'
import { problemText } from '../../lib/problem'
import { charsLeft } from '../../lib/summary'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Panel } from '../../ui/Panel'
import { Select } from '../../ui/Select'
import { StickyActions } from '../../ui/StickyActions'
import { TextArea, TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import s0 from './Arcs.module.css'
import { arcKeys, useArcs, useFocus } from './data'
import s from './NewArc.module.css'

interface Form {
  title: string
  why: string
  needs: string
  noGos: string
  doneWhen: string
  niceToHaves: string
  ideas: string
  size: string
  parent: string
  labels: string[]
}

const EMPTY: Form = { title: '', why: '', needs: '', noGos: '', doneWhen: '', niceToHaves: '', ideas: '', size: '', parent: '', labels: [] }

const storeKey = (ws: string) => `baton.arc-draft:${ws}`

/** The draft kept in this browser for a workspace, and when it was last kept. */
function keptDraft(ws: string): { at: number; form: Form } | undefined {
  try {
    const raw = localStorage.getItem(storeKey(ws))
    if (!raw) return undefined
    const k = JSON.parse(raw) as { at: number; form: Partial<Form> }
    return { at: k.at, form: { ...EMPTY, ...k.form } }
  } catch {
    return undefined
  }
}

function keep(ws: string, k: { at: number; form: Form } | undefined) {
  try {
    if (k) localStorage.setItem(storeKey(ws), JSON.stringify(k))
    else localStorage.removeItem(storeKey(ws))
  } catch {
    // A browser that keeps nothing keeps the draft only while the page is open.
  }
}

const same = (a: Form, b: Form) => JSON.stringify(a) === JSON.stringify(b)

/** One of the brief's rows: its name and hint on the left, its field on the right. */
function Row({ name, hint, hintId, children, testid }: { name: string; hint: string; hintId: string; children: ReactNode; testid?: string }) {
  return (
    <div className={s.row} data-testid={testid}>
      <div className={s.what}>
        <span className={s.name} aria-hidden="true">
          {name}
        </span>
        <p id={hintId} className={s.hint}>
          {hint}
        </p>
      </div>
      <div className={s.fields}>{children}</div>
    </div>
  )
}

export function NewArcPage() {
  const { ws = '' } = useParams()
  const wsLabel = useWorkspaceLabel(ws)
  const m = useSession().membership(ws)
  const level = arcsLevel(m?.access, m?.arcs)
  const config = useConfig(ws)
  const arcs = useArcs(ws)
  const focus = useFocus(ws)
  const navigate = useNavigate()
  const toast = useToast()
  const idem = useIdemKey()
  const id = useId()
  const [kept] = useState(() => keptDraft(ws))
  // Add a smaller arc's link (?parent=KEY) chooses Part of, over the kept draft's.
  const [linked] = useSearchParams()
  const [start] = useState<Form>(() => {
    const parent = linked.get('parent')
    const base = kept?.form ?? EMPTY
    return parent ? { ...base, parent } : base
  })
  const [form, setForm] = useState<Form>(start)
  const [savedAt, setSavedAt] = useState(kept?.at)
  const [tried, setTried] = useState(false)
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setForm((f) => ({ ...f, [k]: v }))

  // The draft is kept a moment after each change, and forgotten when it is
  // emptied; Part of alone, as a link chooses it, is no draft.
  useEffect(() => {
    if (same(form, start)) return
    const t = setTimeout(() => {
      if (same({ ...form, parent: '' }, EMPTY)) {
        keep(ws, undefined)
        setSavedAt(undefined)
        return
      }
      const at = Date.now()
      keep(ws, { at, form })
      setSavedAt(at)
    }, 400)
    return () => clearTimeout(t)
  }, [form, start, ws])

  const crumbs = [{ label: wsLabel, to: `/w/${ws}/board` }, { label: 'Projects', to: `/w/${ws}/arcs` }, { label: 'New project' }]
  const sub = 'Write the idea in your own words. A planner agent shapes it into a design and a plan, and makes no ticket until you approve the plan.'
  const head = {
    title: (
      <span className={s.title}>
        <ArcMark aria-hidden="true" /> New project
      </span>
    ),
    docTitle: `New project · ${wsLabel}`,
    sub,
    crumbs,
  }

  const cfg = config.data
  const arcType = cfg?.config.arc_type || 'arc'
  const flow = cfg ? arcWorkflowOf(cfg) : undefined
  // Shape this: the move out of the first state a person makes with no reason, to a state still open (found by shape, R233).
  const toShape = useMemo(() => (flow ? shapeMove(flow, flow.initial)?.to : undefined), [flow])
  const openArcs = (arcs.data?.arcs ?? []).filter((a) => a.category !== 'done' && a.category !== 'closed')
  // Part of names an open arc, or none: a link's key for another reads as No other arc and is never sent.
  const parent = openArcs.some((a) => a.key === form.parent) ? form.parent : ''

  const lines = noGosLines(form.noGos)
  const noGosError = noGosProblem(lines)
  const notes = briefNotes({ needs: form.needs, doneWhen: form.doneWhen, niceToHaves: form.niceToHaves, ideas: form.ideas, size: form.size })
  const notesOver = notesLeft(notes) < 0 ? `The brief’s sections are ${-notesLeft(notes)} characters over the 2,000 a summary’s notes hold; shorten one.` : ''
  const whyOver = charsLeft('goal', form.why) < 0 ? `At most 300 characters; ${-charsLeft('goal', form.why)} over.` : ''
  const missing = missingForShaping(form)
  const mayShape = level === 'edit' && toShape !== undefined

  const submit = useSubmit(async (shape: boolean) => {
    const summary = { ...(form.why.trim() ? { goal: form.why } : {}), ...(notes ? { notes } : {}) }
    const r = await call(() =>
      api.POST('/v1/workspaces/{ws}/tickets', {
        params: { path: { ws } },
        body: {
          title: form.title.trim(),
          type: arcType,
          labels: form.labels,
          ...(parent ? { parent } : {}),
          ...(lines.length ? { fields: { no_gos: lines } } : {}),
          ...(Object.keys(summary).length ? { summary } : {}),
          idempotency_key: idem.get(),
        },
      }),
    ).catch((e: unknown) => {
      idem.settle(e)
      throw e
    })
    idem.settle()
    // The arc stands whatever follows, so a handle its why or brief names
    // that is no member is told now.
    noteUnknownMentions(toast, r)
    keep(ws, undefined)
    invalidate((k) => k === arcKeys.arcs(ws) || k === arcKeys.focus(ws))
    const key = r.ticket.key
    if (shape && toShape) {
      try {
        await call(() => api.POST('/v1/tickets/{key}/transition', { params: { path: { key } }, body: { expected_version: r.ticket.version, to: toShape } }))
        invalidate((k) => k === arcKeys.arcs(ws))
        toast(`${key} is filed and waits for a planner.`, 'success')
      } catch (e) {
        const why = e instanceof ApiError ? problemText(e.problem) : problemOf(e).detail
        toast(`${key} is filed as an idea. Shape this was refused: ${why}`, 'error')
      }
    } else toast(`${key} is filed as an idea, in Later.`, 'success')
    void navigate(`/t/${encodeURIComponent(key)}`)
  })

  const blocked = !form.title.trim() || noGosError !== '' || notesOver !== '' || whyOver !== ''
  function onSubmit(e: FormEvent, shape: boolean) {
    e.preventDefault()
    setTried(true)
    if (blocked || (shape && (missing.length > 0 || !mayShape))) return
    void submit.run(shape)
  }

  if (m && m.access === 'viewer')
    return (
      <Page {...head}>
        <Alert tone="warning" testid="na-refused" title="You cannot file a project here">
          You can view {ws}. Viewers can’t file projects or tickets. <Link to={`/w/${ws}/arcs`}>Back to Projects</Link>
        </Alert>
      </Page>
    )

  const parentArc = openArcs.find((a) => a.key === parent)
  const place = parentArc
    ? `Inside ${parentArc.key}: ${placeWords(placeOf(focus.data, parentArc, arcUp(new Map((arcs.data?.arcs ?? []).map((a) => [a.key, a])))))}`
    : 'Later, until you rank it'
  const capacity = focus.data ? capacityPlaces(focus.data).capacity : undefined
  const fid = (k: string) => `${id}-${k}`

  return (
    <Page {...head}>
      <p className={s.saved} data-testid="na-saved" aria-live="polite">
        {savedAt !== undefined ? `Draft saved at ${clock(savedAt)}` : 'Kept in this browser as you write'}
      </p>
      <ProblemNotice error={config.error ?? submit.error} />
      <form className={s0.layout} onSubmit={(e) => onSubmit(e, mayShape)} noValidate data-testid="na-form">
        <div className={s.main}>
          <section className={s.card} aria-labelledby={fid('need')}>
            <header className={s.cardHead}>
              <h2 id={fid('need')}>What the planner needs</h2>
              <span>All four, before it can be shaped</span>
            </header>
            <Row name="Idea" hint="A short name, then why it matters." hintId={fid('idea-hint')} testid="na-idea">
              <TextField
                id={fid('title')}
                label="Idea"
                hideLabel
                className={s.titleField}
                value={form.title}
                onChange={(e) => set('title', e.target.value)}
                maxLength={200}
                aria-describedby={fid('idea-hint')}
                error={tried && !form.title.trim() ? 'Give the idea a short name.' : undefined}
                data-testid="na-title"
              />
              <TextArea
                id={fid('why')}
                label="Why it matters"
                hideLabel
                rows={2}
                value={form.why}
                onChange={(e) => set('why', e.target.value)}
                aria-describedby={[fid('idea-hint'), whyOver ? `${fid('why')}-error` : ''].join(' ').trim()}
                error={whyOver || undefined}
                data-testid="na-why"
              />
            </Row>
            <Row name="Needs" hint="What must be true. One per line." hintId={fid('needs-hint')}>
              <TextArea id={fid('needs')} label="Needs" hideLabel rows={3} value={form.needs} onChange={(e) => set('needs', e.target.value)} aria-describedby={fid('needs-hint')} data-testid="na-needs" />
            </Row>
            <Row name="No-gos" hint="What the plan must not do." hintId={fid('nogos-hint')}>
              <TextArea
                id={fid('nogos')}
                label="No-gos"
                hideLabel
                rows={2}
                value={form.noGos}
                onChange={(e) => set('noGos', e.target.value)}
                aria-describedby={[fid('nogos-hint'), noGosError ? `${fid('nogos')}-error` : ''].join(' ').trim()}
                error={noGosError || undefined}
                data-testid="na-nogos"
              />
            </Row>
            <Row name="Done when" hint="How you will know it is finished. The planner checks it at the end." hintId={fid('done-hint')}>
              <TextArea id={fid('done')} label="Done when" hideLabel rows={2} value={form.doneWhen} onChange={(e) => set('doneWhen', e.target.value)} aria-describedby={fid('done-hint')} data-testid="na-done" />
            </Row>
          </section>

          <section className={s.card} aria-labelledby={fid('opt')}>
            <header className={s.cardHead}>
              <h2 id={fid('opt')}>Optional</h2>
              <span>Helps the planner; it can start without these</span>
            </header>
            <Row name="Nice-to-haves" hint="Start each with ~. The planner may leave them out." hintId={fid('nice-hint')}>
              <TextArea id={fid('nice')} label="Nice-to-haves" hideLabel rows={2} value={form.niceToHaves} onChange={(e) => set('niceToHaves', e.target.value)} aria-describedby={fid('nice-hint')} data-testid="na-nice" />
            </Row>
            <Row name="Ideas to explore" hint="Leads, not needs." hintId={fid('ideas-hint')}>
              <TextArea id={fid('ideas')} label="Ideas to explore" hideLabel rows={1} value={form.ideas} onChange={(e) => set('ideas', e.target.value)} aria-describedby={fid('ideas-hint')} data-testid="na-ideas" />
            </Row>
            <Row name="Rough size" hint="A guess, so the planner knows how deep to go." hintId={fid('size-hint')}>
              <Select
                label="Rough size"
                hideLabel
                className={s.pick}
                value={form.size}
                onChange={(e) => set('size', e.target.value)}
                options={[{ value: '', label: 'Not sure' }, ...ROUGH_SIZES]}
                aria-describedby={fid('size-hint')}
                data-testid="na-size"
              />
            </Row>
            <Row name="Part of" hint="A project may hold efforts." hintId={fid('parent-hint')}>
              <Select
                label="Part of"
                hideLabel
                className={s.pick}
                value={parent}
                onChange={(e) => set('parent', e.target.value)}
                options={[{ value: '', label: 'No other project' }, ...openArcs.map((a) => ({ value: a.key, label: `${a.key} ${a.title}` }))]}
                aria-describedby={fid('parent-hint')}
                data-testid="na-parent"
              />
            </Row>
            <Row name="Labels" hint="Lasting areas, such as checkout, are labels, not projects." hintId={fid('labels-hint')} testid="na-labels">
              <CheckList
                legend={<span className="sr-only">Labels</span>}
                items={(cfg?.config.labels ?? []).map((l) => ({ value: l, label: l }))}
                value={form.labels}
                onChange={(v) => set('labels', v)}
                empty="This workspace declares no labels; an admin adds them in the config."
              />
            </Row>
          </section>
          {notesOver && (
            <Alert tone="danger" testid="na-notes-over">
              {notesOver}
            </Alert>
          )}

          <div className={s.foot} data-testid="na-foot">
            <p>
              {mayShape ? (
                <>
                  <b>Shape this</b> hands it to a planner now. <b>Save as idea</b> keeps it in Later until you send it.
                </>
              ) : (
                <span data-testid="na-level">
                  <b>Save as idea</b> keeps it in Later. Shape this needs the projects permission at edit level; someone at edit sends it from there.
                </span>
              )}
              {mayShape && tried && missing.length > 0 && (
                <span className={s.missing} data-testid="na-missing">
                  {' '}
                  Shape this asks for {missing.length > 1 ? `${missing.slice(0, -1).join(', ')} and ${missing[missing.length - 1]}` : missing[0]} first.
                </span>
              )}
            </p>
            <StickyActions className={s.buttons}>
              {mayShape ? (
                <>
                  <Button type="button" busy={submit.busy} onClick={(e) => onSubmit(e, false)} data-testid="na-save-idea">
                    Save as idea
                  </Button>
                  <Button type="submit" variant="primary" busy={submit.busy} data-testid="na-shape">
                    <Handoff aria-hidden="true" /> Shape this
                  </Button>
                </>
              ) : (
                <Button type="submit" variant="primary" busy={submit.busy} data-testid="na-save-idea">
                  Save as idea
                </Button>
              )}
            </StickyActions>
          </div>
        </div>

        <aside className={s.side} aria-label="What happens next">
          <Panel title="What happens next" icon={<ArcMark />} testid="na-next">
            <ol className={s.steps}>
              {[
                ['A planner shapes it', 'It writes an approach, and a plan in milestones, each with its done when.'],
                ['Real choices come to you', 'As decision cards on the Dashboard, one at a time. None of them answers itself.'],
                ['You approve the plan', 'Another agent reviews it first. The planner makes no ticket until you approve; one made early is flagged.'],
                ['Agents build it; you accept it', 'Two approvals in all: the plan, then the outcome.'],
              ].map(([h, t], i) => (
                <li key={h}>
                  <span aria-hidden="true">{i + 1}</span>
                  <div>
                    <b>{h}</b>
                    <p>{t}</p>
                  </div>
                </li>
              ))}
            </ol>
          </Panel>
          <Panel title="Where it goes" icon={<Handoff />} testid="na-where">
            <dl className={s.where}>
              <dt>Focus</dt>
              <dd data-testid="na-place">
                {place}
                <span>Shaping runs whatever the focus.</span>
              </dd>
              {capacity !== undefined && (
                <>
                  <dt>Capacity</dt>
                  <dd data-testid="na-capacity">
                    1 of the {plural(capacity, 'place')}
                    <span>A planner counts while it shapes.</span>
                  </dd>
                </>
              )}
              <dt>Workspace</dt>
              <dd>{wsLabel}</dd>
            </dl>
          </Panel>
          <p className={s.fits}>
            <Info aria-hidden="true" />
            <span>
              <b>Fits in one ticket?</b> Then it is a ticket, not a project. <Link to={`/w/${ws}/new`}>New ticket</Link>
            </span>
          </p>
        </aside>
      </form>
    </Page>
  )
}
