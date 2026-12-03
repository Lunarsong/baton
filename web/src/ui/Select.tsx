import { Fragment, useId, type CSSProperties, type ReactNode, type Ref, type SelectHTMLAttributes } from 'react'
import { cx } from '../lib/cx'
import { describedBy, Notes } from './TextField'
import f from './TextField.module.css'
import s from './Select.module.css'

export interface Option {
  value: string
  label?: string
  disabled?: boolean
  /** Options that share a group, next to each other, are shown under its heading (an optgroup). */
  group?: string
}

interface SelectBase extends Omit<SelectHTMLAttributes<HTMLSelectElement>, 'className'> {
  options: (Option | string)[]
  hint?: ReactNode
  error?: string
  hideLabel?: boolean
  className?: string
}

/**
 * A select is named by its own label or, with labelOutside, by a label
 * outside the field that points at its id (a Config row's): it then draws
 * none of its own, so a screen reader reads its name once.
 */
export type SelectProps = SelectBase & ({ label: ReactNode; labelOutside?: never } | { label?: never; labelOutside: true; id: string })

function option(opt: Option) {
  return (
    <option key={opt.value} value={opt.value} disabled={opt.disabled}>
      {opt.label ?? opt.value}
    </option>
  )
}

/** The options in runs: each run of neighbours with one group, or none. */
function runs(options: (Option | string)[]): { group?: string; options: Option[] }[] {
  const out: { group?: string; options: Option[] }[] = []
  for (const o of options) {
    const opt = typeof o === 'string' ? { value: o } : o
    const last = out[out.length - 1]
    if (last && last.group === opt.group) last.options.push(opt)
    else out.push({ group: opt.group, options: [opt] })
  }
  return out
}

/**
 * A labelled native select; options with a group are shown under its
 * heading. Its hint and error are tied to it for screen readers, as a
 * TextField's are (review q-04), after any the caller names.
 */
export function Select({ label, labelOutside, options, hint, error, hideLabel, className, id, 'aria-describedby': callerDescribedBy, ...rest }: SelectProps) {
  const auto = useId()
  const fid = id ?? auto
  const described = [callerDescribedBy, describedBy(fid, hint, error)].filter(Boolean).join(' ') || undefined
  return (
    <div className={cx(f.field, className)}>
      {!labelOutside && (
        <label htmlFor={fid} className={cx(f.label, hideLabel && 'sr-only')}>
          {label}
        </label>
      )}
      <select id={fid} className={cx(f.input, s.select, error && f.invalid)} aria-invalid={error ? true : undefined} aria-describedby={described} {...rest}>
        {runs(options).map((run, i) =>
          run.group ? (
            <optgroup key={`g${i}:${run.group}`} label={run.group}>
              {run.options.map(option)}
            </optgroup>
          ) : (
            <Fragment key={`r${i}`}>{run.options.map(option)}</Fragment>
          ),
        )}
      </select>
      <Notes id={fid} hint={hint} error={error} />
    </div>
  )
}

export interface CompactSelectProps extends Omit<SelectHTMLAttributes<HTMLSelectElement>, 'className'> {
  /** What the closed select shows below 700 pixels: the chosen option's short form ("PA"). */
  short: string
  /** Nothing is chosen: the short form is a muted placeholder. */
  empty?: boolean
  className?: string
  /** data-testid on the short form (default select-short). */
  shortTestId?: string
  /**
   * Below 700 pixels, as wide as the short form and its arrow, at least 44
   * pixels, so the arrow follows the value ("PA ⌄") rather than standing
   * 40 pixels off it (round 3, R3-46).
   */
  fit?: boolean
  ref?: Ref<HTMLSelectElement>
}

/**
 * A bare select (labelled by the caller) that, below 700 pixels, is a fixed
 * 96 pixels wide and shows only the chosen option's short form, while its
 * list keeps the options' full labels (audit F06): the board's Lanes on a
 * phone, "Lanes" closed and "Lanes: assignee" open.
 */
export function CompactSelect({ short, empty, className, shortTestId = 'select-short', fit, children, ...rest }: CompactSelectProps) {
  return (
    <span className={cx(s.compact, fit && s.fit)} style={fit ? ({ '--short-ch': [...short].length } as CSSProperties) : undefined}>
      <select className={cx(s.select, empty && s.empty, className)} {...rest}>
        {children}
      </select>
      <span className={s.short} aria-hidden="true" data-testid={shortTestId} data-empty={empty ? '' : undefined}>
        {short}
      </span>
    </span>
  )
}
