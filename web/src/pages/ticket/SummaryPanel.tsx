// The ticket's summary as ticket.html draws it (the owner's report F3):
// one panel with the goal, the status, the next step (after its arrow) and
// the description, a hairline under each, each clamped to its lines with
// "Show more" at its right when cut (appendix C4: goal 2, status 3, next step 2; the
// description 6 lines of block markdown); then a foot naming who last
// updated it, when, and its revision, with any flag at its end (the
// summary behind, fields its state still needs). It reads nothing from the route, so the
// in-place ticket panel can show it too.
import { useRef, useState, type ReactNode } from 'react'
import { getSummary } from '../../api/queries'
import type { AttachmentInfo } from '../../lib/attachments'
import type { CurrentView, SummaryView } from '../../api/types'
import { Markdown } from '../../components/Markdown'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Agent, ArrowRight, Clock, Info, User, Warning } from '../../icons'
import { wsOfTicket } from '../../lib/current'
import { cx } from '../../lib/cx'
import { actorShort, ago, dateTime, plural } from '../../lib/format'
import { useOverflow } from '../../lib/hooks'
import { behindText, missingFieldText, SUMMARY_LABELS } from '../../lib/summary'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { DisclosureChevron } from '../../ui/Disclosure'
import { Panel } from '../../ui/Panel'
import { Spinner } from '../../ui/Spinner'
import { PlanStepRow, type PlanPlace } from './FromPlan'
import s from './SummaryPanel.module.css'

export interface SummaryPanelProps {
  ticket: string
  cur: CurrentView | undefined
  now: number
  canWrite: boolean
  onEdit: () => void
  /** The summary editor, shown in the panel's place while editing. */
  editor?: ReactNode
  /** The ticket's place in its project's plan: the Plan step row under the Goal (BAT-143, BAT-182). */
  plan?: PlanPlace
}

export function SummaryPanel({ ticket, cur, now, canWrite, onEdit, editor, plan }: SummaryPanelProps) {
  if (editor) return <>{editor}</>
  const summary = cur?.summary
  if (!summary) {
    return (
      <Panel label="Summary" className={s.panel}>
        <div className={s.loading}>
          <Spinner size={14} label="Loading the summary" />
        </div>
      </Panel>
    )
  }
  const empty = !summary.goal && !summary.status && !summary.next_step && !summary.notes
  // What is not yet written is one muted line, not a row each saying so (round 1, R1-16).
  const missing = (['status', 'next_step', 'notes'] as const).filter((f) => !summary[f]).map((f) => SUMMARY_LABELS[f].toLowerCase())
  return (
    <Panel label="Summary" testid="summary" className={s.panel} data={{ block: 'summary' }}>
      {(summary.goal || !empty) && <Row field="goal" lines={2} text={summary.goal} refs={cur?.refs} ticket={ticket} />}
      {plan && <PlanStepRow plan={plan} rowClass={s.row} labelClass={s.label} />}
      {summary.status && <Row field="status" lines={3} text={summary.status} tag={summary.status_confidence} evidence={(summary.status_evidence ?? []).length} refs={cur?.refs} ticket={ticket} />}
      {summary.next_step && <Row field="next_step" lines={2} text={summary.next_step} arrow refs={cur?.refs} ticket={ticket} />}
      {summary.notes && <NotesRow ticket={ticket} summary={summary} refs={cur?.refs} />}
      {empty ? (
        <p className={s.emptyNote} data-testid="summary-empty">
          No summary yet.{' '}
          {canWrite && (
            <>
              <Button variant="link" size="sm" onClick={onEdit}>
                Write it
              </Button>{' '}
              (press e): the goal says what done looks like.
            </>
          )}
        </p>
      ) : (
        missing.length > 0 && (
          <p className={s.emptyNote} data-testid="summary-missing">
            No {listWords(missing)} yet
            {canWrite && (
              <>
                {' · '}
                <Button variant="link" size="sm" onClick={onEdit}>
                  Edit summary
                </Button>
              </>
            )}
          </p>
        )
      )}
      <Foot summary={summary} now={now}>
        <Flags cur={cur} now={now} />
      </Foot>
    </Panel>
  )
}

/**
 * The foot (.summary-foot): who last updated the summary, when, and its
 * revision; then the flags at the line's end, which wrap under it only
 * when the line cannot hold both. ticket.html draws no flag; the flags
 * share the foot's line so the summary column keeps C4's 800 pixels with
 * every block at its cap and the approval call (R136).
 */
function Foot({ summary, now, children }: { summary: SummaryView; now: number; children?: ReactNode }) {
  const e = summary.edited
  return (
    <div className={s.foot} data-testid="summary-foot">
      <span className={s.by} title={e ? `${actorShort(e.by)}, ${dateTime(e.at)}` : undefined}>
        {e ? (
          <>
            {e.by?.kind === 'agent' ? <Agent size={14} /> : <User size={14} />}
            <span>
              Summary by {e.by?.handle ?? actorShort(e.by)} · {ago(e.at, now)} · revision {summary.version}
            </span>
          </>
        ) : (
          <span>Summary not written yet</span>
        )}
      </span>
      {children}
    </div>
  )
}

function Row({ field, lines, text, tag, evidence, arrow, refs, ticket }: { field: 'goal' | 'status' | 'next_step'; lines: 2 | 3; text: string; tag?: string; evidence?: number; arrow?: boolean; refs?: readonly AttachmentInfo[] | null; ticket: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const cut = useOverflow(ref, [text, open])
  return (
    <div className={s.row} data-testid={`summary-${field}`}>
      <span className={s.label}>{SUMMARY_LABELS[field]}</span>
      <div className={s.value} data-open={open || undefined}>
        {text ? (
          <div className={s.valueLine}>
            {arrow && (
              <span className={s.arrow} aria-hidden="true">
                <ArrowRight size={14} />
              </span>
            )}
            <div ref={ref} className={cx(s.clamp, !open && (lines === 2 ? s.clamp2 : s.clamp3))} data-field={field}>
              <Markdown inline text={text} refs={refs} pictureSet={ticket} mentions={wsOfTicket(ticket)} />
            </div>
          </div>
        ) : (
          <span className={s.muted}>Not set.</span>
        )}
        {(tag || cut || open) && (
          <span className={s.after}>
            {tag && (
              <Badge tone={tag === 'verified' ? 'success' : 'neutral'} title={evidence ? plural(evidence, 'piece of evidence', 'pieces of evidence') : undefined}>
                {tag}
              </Badge>
            )}
            {(cut || open) && (
              <button type="button" className={s.more} onClick={() => setOpen(!open)} aria-expanded={open} data-testid={`more-${field}`}>
                <DisclosureChevron open={open} size={12} />
                {open ? 'Show less' : 'Show more'}
              </button>
            )}
          </span>
        )}
      </div>
    </div>
  )
}

/** A list item that starts with a check list's mark, "- [ ]" or "* [x]". */
const TASK_MARKS = /^\s*(?:[-*+]|\d+[.)])\s+\[[ xX]\](?=\s|$)/m

/**
 * The description (summary.notes; audit F04): block markdown in 6 lines,
 * fading only when cut (the F03 rule). "Show more" opens it in place, read
 * whole from summary.get when the view cut it.
 */
function NotesRow({ ticket, summary, refs }: { ticket: string; summary: SummaryView; refs?: readonly AttachmentInfo[] | null }) {
  const ref = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const [whole, setWhole] = useState<string>()
  const [wholeRefs, setWholeRefs] = useState<AttachmentInfo[]>()
  const [error, setError] = useState<unknown>()
  // A preview the server cut ends at its last whole word with "…"; the
  // stored text is untouched and Show more reads it whole (round 2, R2-69).
  // The current view cuts notes to 400 characters; a summary marked
  // truncated with shorter notes had only its evidence cut.
  const notesCut = !!summary.truncated && [...summary.notes].length >= 400
  const notes = open ? (whole ?? summary.notes) : notesCut ? `${summary.notes.replace(/\s*\S*$/, '')}…` : summary.notes
  const cut = useOverflow(ref, [notes, open])
  async function toggle() {
    if (open) return setOpen(false)
    setOpen(true)
    if (notesCut && whole === undefined) {
      try {
        const read = await getSummary(ticket)
        setWhole(read.notes)
        setWholeRefs(read.refs)
      } catch (e) {
        setError(e)
      }
    }
  }
  const faded = !open && (cut || notesCut)
  return (
    <div className={s.row} data-testid="summary-notes">
      <span className={s.label}>{SUMMARY_LABELS.notes}</span>
      <div className={s.value} data-open={open || undefined}>
        <div className={s.notesCol}>
          <div ref={ref} className={cx(s.notes, !open && s.notesClamp)} data-field="notes" data-cut={faded ? 'true' : undefined}>
            {/* Compact while clamped: every block on the 22-pixel grid, so the
                clamp ends on a line, never through one (R1-18). */}
            {/* At rest a picture is a one-line chip whose line grows to hold
                it; Show more shows it at its thumbnail's size. */}
            <Markdown text={notes} compact={!open} place="Description" refs={open && whole !== undefined ? wholeRefs : refs} pictureChips={!open} pictureSet={ticket} mentions={wsOfTicket(ticket)} />
            {open && <ProblemNotice error={error} />}
          </div>
          {/* The description's marks are text, not the ticket's items (R65):
              the line goes under the words, which keep the row's width. */}
          {TASK_MARKS.test(notes) && (
            <p className={s.marksNote} data-testid="marks-note">
              <Info size={14} />
              These marks are part of the text. The ticket’s items, which can be ticked, are under Items.
            </p>
          )}
        </div>
        {(cut || open || notesCut) && (
          <span className={s.after}>
            <button type="button" className={s.more} onClick={() => void toggle()} aria-expanded={open} data-testid="more-notes">
              <DisclosureChevron open={open} size={12} />
              {open ? 'Show less' : 'Show more'}
            </button>
          </span>
        )}
      </div>
    </div>
  )
}

/** The flags: the summary behind, fields missing for the state, at the foot's end; no flag, nothing drawn. */
function Flags({ cur, now }: { cur: CurrentView | undefined; now: number }) {
  const behind = cur?.flags?.summary_behind
  const missing = cur?.flags?.fields_missing ?? []
  if (!behind && missing.length === 0) return <div data-testid="flags" data-block="flags" hidden />
  return (
    <div className={s.flags} data-block="flags" data-testid="flags">
      {behind && (
        <span className={s.flagWarn} data-testid="flag-behind">
          <Clock size={14} />
          {behindText(behind, now)}
        </span>
      )}
      {missing.length > 0 && (
        <span className={s.flagWarn} data-testid="flag-missing">
          <Warning size={14} />
          Fields missing for its state: {missing.map(missingFieldText).join(', ')}
        </span>
      )}
    </div>
  )
}

/** "status, next step and description". */
export function listWords(xs: string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}
