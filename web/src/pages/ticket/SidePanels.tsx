// The ticket's side column as ticket.html draws it (the owner's report
// F3), after the Decisions panel (DecisionsBlock): At a glance, the
// findings, questions, evidence, the claims (ticket-3.html, a link to
// Progress) and the last hand-off, one line each with its count, each a
// link into the activity filtered to it; and Details,
// the labels, workspace, who created it and when, the last change, and the
// ticket's fields. Every value is said whole: no sentence is cut. They read
// nothing from the route, so the in-place ticket panel can show them too.
import { useId, useState, type ReactNode } from 'react'
import type { components } from '../../api/schema'
import type { Config, CurrentView, TicketView } from '../../api/types'
import { Chevron, Claim, Flag, Handoff, Question, Shield } from '../../icons'
import { cx } from '../../lib/cx'
import { actorDetail, actorLine, actorShort, ago, agoShort, dateTime, dayClock, fieldLabel, shortDate } from '../../lib/format'
import { stateLabel, tableColumns, valueText } from '../../lib/workflow'
import { Button } from '../../ui/Button'
import { FieldText } from '../../ui/FieldText'
import { Panel } from '../../ui/Panel'
import { FromPlanLink, fromStepOf } from './FromPlan'
import { useClaim } from './HoldLine'
import { progressDrawn } from './ProgressPanel'
import s from './SidePanels.module.css'

type SnapshotClaim = components['schemas']['SnapshotClaim']

export type GlanceWhat = 'finding' | 'question' | 'evidence'

export interface GlanceCounts {
  /** Questions answered, all told; undefined until read. */
  answered?: number
}

/**
 * The Claims row's words (ticket-3.html): how many claims the ticket has
 * had, and since when the live one runs, as dayClock says it: "13:24" today,
 * "Tue 14:24" within the week, else "22 Oct".
 */
export function claimsGlance(claim: SnapshotClaim | undefined, now: number): string {
  const n = claim?.claims_count ?? 0
  if (n === 0) return 'None yet'
  const a = claim?.active
  if (!a) return `${n} · none live`
  return `${n} · this one since ${dayClock(a.taken_at, now)}`
}

/** At a glance with the ticket's claim block read, as the ticket page shows it. */
export function TicketGlance({ ticket, ...p }: Omit<GlanceProps, 'claim'> & { ticket: string }) {
  const claim = useClaim(ticket)
  return <GlancePanel {...p} claim={claim.data} />
}

interface GlanceProps {
  cur: CurrentView | undefined
  counts: GlanceCounts
  /** snapshot.get's claim block: the Claims row (ticket-3.html); none, no row. */
  claim?: SnapshotClaim
  now: number
  onShow: (what: GlanceWhat) => void
  onGoToEntry: (id: string) => void
}

/** At a glance (.glance-row): one line each, its count at the right, each a link into the activity. */
export function GlancePanel({ cur, counts, claim, now, onShow, onGoToEntry }: GlanceProps) {
  const om = cur?.omitted ?? {}
  const findings = (cur?.open_findings ?? []).length + (om.open_findings ?? 0)
  const questions = (cur?.open_questions ?? []).length + (om.open_questions ?? 0)
  const evidence = (cur?.latest_evidence ?? []).length + (om.latest_evidence ?? 0)
  const h = cur?.last_handoff
  const answered = counts.answered ?? 0
  return (
    <Panel label="At a glance" testid="glance" className={s.glance} data={{ block: 'glance' }}>
      <GlanceRow icon={<Flag size={14} />} label="Findings" testid="glance-findings" to="#entries" onClick={() => onShow('finding')} title="Show the open findings in the activity">
        {findings > 0 ? (
          <span className={s.warn} data-tone="warn">
            {findings} open
          </span>
        ) : (
          'None open'
        )}
      </GlanceRow>
      <GlanceRow icon={<Question size={14} />} label="Questions" testid="glance-questions" to="#entries" onClick={() => onShow('question')} title="Show the questions in the activity">
        {[questions > 0 ? `${questions} open` : 'None open', answered > 0 ? `${answered} answered` : ''].filter(Boolean).join(' · ')}
      </GlanceRow>
      <GlanceRow icon={<Shield size={14} />} label="Evidence" testid="glance-evidence" to="#entries" onClick={() => onShow('evidence')} title="Show the current evidence in the activity">
        {evidence > 0 ? `${evidence} current` : 'None yet'}
      </GlanceRow>
      {claim ? (
        <GlanceRow
          icon={<Claim size={14} />}
          label="Claims"
          testid="glance-claims"
          to={progressDrawn(claim) ? '#progress' : undefined}
          onClick={progressDrawn(claim) ? () => document.getElementById('progress')?.scrollIntoView({ block: 'start' }) : undefined}
          title={claim.active ? `The live claim, ${claim.active.actor}’s, since ${dateTime(claim.active.taken_at)}` : undefined}
        >
          {claimsGlance(claim, now)}
        </GlanceRow>
      ) : null}
      <GlanceRow icon={<Handoff size={14} />} label="Hand-off" testid="glance-handoff" to={h ? `#entry-${h.id}` : undefined} onClick={h ? () => onGoToEntry(h.id) : undefined} title={h ? `Show the hand-off of ${dateTime(h.created_at)} in the activity` : undefined}>
        {h ? (
          <span data-testid="handoff-line" title={h.stopped_at}>
            by {h.by?.handle ?? actorShort(h.by)} · {agoShort(h.created_at, now)}
          </span>
        ) : (
          'None yet'
        )}
      </GlanceRow>
    </Panel>
  )
}

function GlanceRow({ icon, label, children, to, onClick, testid, title }: { icon: ReactNode; label: string; children: ReactNode; to?: string; onClick?: () => void; testid: string; title?: string }) {
  const body = (
    <>
      <span className={s.icon} aria-hidden="true">
        {icon}
      </span>
      <span className={s.what}>{label}</span>
      <span className={s.v}>{children}</span>
    </>
  )
  // A link to the place in the page it shows, as ticket.html's rows are;
  // following it also sets the activity's filter.
  return to && onClick ? (
    <a
      className={cx(s.glanceRow, s.link)}
      href={to}
      onClick={(e) => {
        e.preventDefault()
        onClick()
      }}
      data-testid={testid}
      title={title}
    >
      {body}
    </a>
  ) : (
    <div className={s.glanceRow} data-testid={testid}>
      {body}
    </div>
  )
}

/** Details (.detail-row): labels, workspace, created, the last change, then the fields that are set and one line naming the rest. */
export function DetailsPanel({ t, arc, cfg, wsName, now, canWrite, onEdit }: { t: TicketView; /** Its nearest arc, by key. */ arc?: string; cfg: Config | undefined; wsName?: string; now: number; canWrite: boolean; onEdit: () => void }) {
  const ws = t.key.slice(0, t.key.lastIndexOf('-'))
  const id = useId()
  return (
    <Panel
      title="Details"
      id={id}
      testid="details"
      data={{ block: 'details' }}
      action={
        canWrite ? (
          <Button size="sm" variant="ghost" onClick={onEdit} data-testid="edit-ticket" aria-label="Edit details">
            Edit
          </Button>
        ) : undefined
      }
    >
      <dl className={s.details}>
        <div className={s.detail} data-testid="detail-row">
          <dt>Labels</dt>
          <dd data-testid="ticket-labels">
            {(t.labels ?? []).length ? (
              (t.labels ?? []).map((l) => (
                <span key={l} className={s.lab}>
                  {l}
                </span>
              ))
            ) : (
              <span className={s.muted}>None</span>
            )}
          </dd>
        </div>
        <div className={s.detail} data-testid="detail-row">
          <dt>Workspace</dt>
          <dd>{wsName ? `${ws} · ${wsName}` : ws}</dd>
        </div>
        <div className={s.detail} data-testid="detail-row">
          <dt>Created</dt>
          {/* Who, in words; the session id only in the title (round 1, R1-31). */}
          <dd title={`${withSession(t.created_by)} · ${dateTime(t.created_at)}`}>
            by {who(t.created_by)} · <span className={s.whole}>{shortDate(t.created_at, now)}</span>
          </dd>
        </div>
        <div className={s.detail} data-testid="detail-row">
          <dt>Last change</dt>
          <dd title={`${withSession(t.changed.by)} · ${dateTime(t.changed.at)}`} data-testid="last-change">
            by {who(t.changed.by)} · <span className={s.whole}>{ago(t.changed.at, now)}</span>
          </dd>
        </div>
      </dl>
      <Fields t={t} arc={arc} cfg={cfg} canWrite={canWrite} />
    </Panel>
  )
}

/** Who, as Details names them: the handle; the host and session in the title. */
function who(a: TicketView['created_by']): string {
  return a?.handle ?? actorShort(a)
}

/** The tooltip of who: the full identity line, its details, and the session's id (round 1, R1-31). */
function withSession(a: TicketView['created_by']): string {
  return [actorLine(a, false), actorDetail(a), a?.session ? `session ${a.session}` : ''].filter(Boolean).join(' · ')
}

function Fields({ t, arc, cfg, canWrite }: { t: TicketView; arc: string | undefined; cfg: Config | undefined; canWrite: boolean }) {
  const values = (t.fields ?? {}) as Record<string, unknown>
  const from = fromStepOf(t, arc)
  const required = new Set(cfg?.workflow?.states?.find((x) => x.name === t.state)?.required_fields ?? [])
  // An arc's pictures are its Pictures panel's, not a field's row.
  const names = [...new Set([...Object.keys(cfg?.fields ?? {}), ...Object.keys(values)])].filter((n) => n !== 'pictures' || cfg?.fields?.pictures)
  if (names.length === 0) return null
  const isSet = (v: unknown) => v !== undefined && v !== null && v !== '' && !(Array.isArray(v) && v.length === 0)
  const set = names.filter((n) => isSet(values[n]))
  const unset = names.filter((n) => !isSet(values[n]))
  // Only the fields that are set; the rest named once, in one muted line
  // that says how they get set, a required one marked (round 1, R1-16).
  return (
    <div className={s.fields} data-testid="ticket-fields">
      {set.length > 0 && (
        <dl className={s.details}>
          {set.map((n) => (
            <div key={n} className={cx(s.detail, s.field)}>
              {n === 'from_item' ? (
                // The plan step it was made from, in words (BAT-145).
                <>
                  <dt>From the plan</dt>
                  <dd>{from ? <FromPlanLink from={from} /> : 'A step of a project’s plan'}</dd>
                </>
              ) : (
                <>
                  <dt>{fieldLabel(n)}</dt>
                  <dd>
                    <FieldValue v={values[n]} columns={cfg?.fields?.[n]?.columns} />
                  </dd>
                </>
              )}
            </div>
          ))}
        </dl>
      )}
      {unset.length > 0 && (
        <p className={s.unset} data-testid="fields-unset">
          Not yet set:{' '}
          {unset.map((n, i) => (
            <span key={n}>
              {i > 0 ? ', ' : ''}
              {fieldLabel(n).toLowerCase()}
              {required.has(n) && <strong className={s.req}> (required in {stateLabel(cfg, t.state)})</strong>}
            </span>
          ))}
          .{/* The how only for someone who can (round 2, R2-70). */}
          {canWrite && ' A move asks for the ones it needs; Edit sets them now.'}
        </p>
      )}
    </div>
  )
}

function FieldValue({ v, columns }: { v: unknown; columns?: string[] | null }) {
  // A list of words, as a brief's no-gos: one per line (BAT-210).
  if (Array.isArray(v) && v.length > 0 && v.every((x) => typeof x === 'string' || typeof x === 'number')) {
    return (
      <ul className={s.valueList}>
        {v.map((x, i) => (
          <li key={i}>
            <FieldText text={String(x)} />
          </li>
        ))}
      </ul>
    )
  }
  if (Array.isArray(v) && v.every((r) => r && typeof r === 'object')) {
    const cols = tableColumns(columns, v)
    return (
      <div className={s.tableScroll} tabIndex={0} role="region" aria-label="The field's rows">
        <table className={s.valueTable}>
          <thead>
            <tr>
              {cols.map((c) => (
                <th key={c} scope="col">
                  {c}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {v.map((r, i) => (
              <tr key={i}>
                {cols.map((c) => (
                  <td key={c}>
                    <FieldText text={valueText((r as Record<string, unknown>)[c])} />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    )
  }
  return <FieldText text={valueText(v)} />
}

/** A side panel folded into a chip: its name, a fact in a few words, and the panel it opens. */
export interface Folded {
  id: string
  label: string
  fact?: string
  panel: ReactNode
}

/**
 * Side panels folded into one row (R464, d15c B): "More on this project",
 * then a chip for each panel with its fact; a chip opens its panel in place,
 * under the row, and closes it again; one is open at a time.
 */
export function FoldedPanels({ label, items, testid }: { label: string; items: readonly Folded[]; testid?: string }) {
  const [open, setOpen] = useState<string>()
  const base = useId()
  const shown = items.find((x) => x.id === open)
  const headId = `${base}-head`
  return (
    <section className={s.fold} aria-labelledby={headId} data-testid={testid}>
      <div className={s.foldRow}>
        <h2 id={headId} className={s.foldHead}>
          {label}
        </h2>
        {items.map((x) => (
          <button
            key={x.id}
            type="button"
            className={s.foldChip}
            aria-expanded={open === x.id}
            aria-controls={open === x.id ? `${base}-${x.id}` : undefined}
            onClick={() => setOpen(open === x.id ? undefined : x.id)}
            data-testid="fold-chip"
            data-fold={x.id}
          >
            {x.label}
            {x.fact && <span className={s.foldFact}>{x.fact}</span>}
            <Chevron size={12} className={open === x.id ? s.foldDown : undefined} />
          </button>
        ))}
      </div>
      {shown && (
        <div id={`${base}-${shown.id}`} className={s.foldOpen} data-testid="fold-open" data-fold={shown.id}>
          {shown.panel}
        </div>
      )}
    </section>
  )
}
