import { useId, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './CheckList.module.css'

export interface CheckItem {
  value: string
  label?: ReactNode
  /**
   * What choosing it does, always shown under its label (ruling R95(a): each
   * permission says what it does). It describes the checkbox to a screen
   * reader without becoming part of its name.
   */
  hint?: ReactNode
}

/**
 * A set of checkboxes in a fieldset: labels, assignees, workspaces, scopes.
 * error, set once the form was submitted, says what to choose, as a
 * TextField's error does, so a form never refuses to submit silently.
 */
export function CheckList({
  legend,
  items,
  value,
  onChange,
  empty,
  hint,
  error,
}: {
  legend: ReactNode
  items: CheckItem[]
  value: string[]
  onChange: (v: string[]) => void
  empty?: ReactNode
  hint?: ReactNode
  error?: string
}) {
  const id = useId()
  const toggle = (v: string, on: boolean) => onChange(on ? [...value.filter((x) => x !== v), v] : value.filter((x) => x !== v))
  const described = [hint ? `${id}-hint` : '', error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined
  return (
    <fieldset className={cx(s.set, error && s.invalid)} aria-invalid={error ? true : undefined} aria-describedby={described}>
      <legend className={s.legend}>{legend}</legend>
      {hint && (
        <div id={`${id}-hint`} className={s.hint}>
          {hint}
        </div>
      )}
      {items.length === 0 ? (
        <div className={s.empty}>{empty ?? 'None to choose from.'}</div>
      ) : items.some((it) => it.hint) ? (
        // With helper text the items stack, each hint under its label.
        <div className={s.stacked}>
          {items.map((it, i) => (
            <div key={it.value} className={s.row}>
              <label className={s.item} htmlFor={`${id}-${i}`}>
                <input
                  id={`${id}-${i}`}
                  type="checkbox"
                  checked={value.includes(it.value)}
                  onChange={(e) => toggle(it.value, e.target.checked)}
                  aria-describedby={it.hint ? `${id}-${i}-hint` : undefined}
                  data-value={it.value}
                />
                <span>{it.label ?? it.value}</span>
              </label>
              {it.hint && (
                <div id={`${id}-${i}-hint`} className={s.itemHint}>
                  {it.hint}
                </div>
              )}
            </div>
          ))}
        </div>
      ) : (
        <div className={s.items}>
          {items.map((it, i) => (
            <label key={it.value} className={s.item} htmlFor={`${id}-${i}`}>
              <input id={`${id}-${i}`} type="checkbox" checked={value.includes(it.value)} onChange={(e) => toggle(it.value, e.target.checked)} data-value={it.value} />
              <span>{it.label ?? it.value}</span>
            </label>
          ))}
        </div>
      )}
      {error && (
        <div id={`${id}-error`} className={s.error} role="alert">
          {error}
        </div>
      )}
    </fieldset>
  )
}
