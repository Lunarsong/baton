import { useEffect, useId, useLayoutEffect, useRef, type InputHTMLAttributes, type ReactNode, type TextareaHTMLAttributes } from 'react'
import { cx } from '../lib/cx'
import s from './TextField.module.css'

/**
 * What a field takes, for a phone's keyboard (round 1, R1-65): a handle or
 * an id (no capitals or corrections, which would make it a different
 * one), ticket keys (capitals), or web addresses.
 */
export type FieldKind = 'handle' | 'keys' | 'urls'

interface Common {
  label: ReactNode
  hint?: ReactNode
  error?: string
  /** Hides the label on screen; screen readers still read it. */
  hideLabel?: boolean
  className?: string
  kind?: FieldKind
}

/** The keyboard hints for a field's kind. */
export function kindProps(kind: FieldKind | undefined) {
  if (!kind) return {}
  return {
    autoCapitalize: kind === 'keys' ? 'characters' : 'none',
    autoCorrect: 'off',
    spellCheck: false,
    ...(kind === 'urls' ? { inputMode: 'url' as const } : {}),
  }
}

export type TextFieldProps = Common & Omit<InputHTMLAttributes<HTMLInputElement>, 'className'>

/**
 * A labelled input with its hint and error, each tied to it for screen
 * readers. A read-only field (a handle the page already chose) is drawn as
 * its value with no field box, so it is not taken for one to change; it
 * stays an input for a password manager (round 1, R1-69).
 */
export function TextField({ label, hint, error, hideLabel, className, id, kind, ...input }: TextFieldProps) {
  const auto = useId()
  const fid = id ?? auto
  return (
    <div className={cx(s.field, className)}>
      <label htmlFor={fid} className={cx(s.label, hideLabel && 'sr-only')}>
        {label}
      </label>
      <input
        id={fid}
        {...kindProps(kind)}
        className={cx(s.input, error && s.invalid, input.readOnly && s.readOnly)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(fid, hint, error, true)}
        {...input}
      />
      <Notes id={fid} hint={hint} error={error} replace />
    </div>
  )
}

export type TextAreaProps = Common & Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, 'className'>

export function TextArea({ label, hint, error, hideLabel, className, id, kind, ...area }: TextAreaProps) {
  const auto = useId()
  const fid = id ?? auto
  return (
    <div className={cx(s.field, className)}>
      <label htmlFor={fid} className={cx(s.label, hideLabel && 'sr-only')}>
        {label}
      </label>
      <textarea
        id={fid}
        {...kindProps(kind)}
        className={cx(s.input, s.area, error && s.invalid)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(fid, hint, error, true)}
        {...area}
      />
      <Notes id={fid} hint={hint} error={error} replace />
    </div>
  )
}

/**
 * A one-line field that grows to show the whole of a long value (round 3,
 * R3-31): a ticket's title, up to 200 characters, which a phone's input
 * would show scrolled to its end with its start hidden. It is a textarea
 * of one row that takes no new line: Enter submits its form as an input's
 * does, and a pasted line break becomes a space. It grows with
 * field-sizing, or by its scroll height where that is not supported.
 */
export function LineField({ label, hint, error, hideLabel, className, id, kind, onChange, onKeyDown, ...area }: TextAreaProps) {
  const auto = useId()
  const fid = id ?? auto
  const ref = useRef<HTMLTextAreaElement>(null)
  const fit = () => {
    const el = ref.current
    if (!el || (typeof CSS !== 'undefined' && CSS.supports?.('field-sizing', 'content'))) return
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight + el.offsetHeight - el.clientHeight}px`
  }
  useLayoutEffect(fit, [area.value])
  useEffect(() => {
    window.addEventListener('resize', fit)
    return () => window.removeEventListener('resize', fit)
  }, [])
  return (
    <div className={cx(s.field, className)}>
      <label htmlFor={fid} className={cx(s.label, hideLabel && 'sr-only')}>
        {label}
      </label>
      <textarea
        ref={ref}
        id={fid}
        rows={1}
        {...kindProps(kind)}
        className={cx(s.input, s.line, error && s.invalid)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(fid, hint, error, true)}
        {...area}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.nativeEvent.isComposing) {
            e.preventDefault()
            e.currentTarget.form?.requestSubmit()
          }
          onKeyDown?.(e)
        }}
        onChange={(e) => {
          if (/[\r\n]/.test(e.target.value)) e.target.value = e.target.value.replace(/\r\n|\r|\n/g, ' ')
          onChange?.(e)
        }}
      />
      <Notes id={fid} hint={hint} error={error} replace />
    </div>
  )
}

/** The ids of a field's hint and error, for its aria-describedby; with replace, the error stands in for the hint. */
export function describedBy(id: string, hint?: ReactNode, error?: string, replace = false): string | undefined {
  const ids = [hint && !(replace && error) ? `${id}-hint` : '', error ? `${id}-error` : ''].filter(Boolean)
  return ids.length ? ids.join(' ') : undefined
}

/**
 * A field's hint and error, each with the id describedBy names. In a text
 * field (replace), the error stands in for the hint while there is one,
 * since the two would often say the same ("12 to 256 characters." over
 * "At least 12 characters."; round 1, R1-69); a select's hint says who or
 * what a choice means, so it stays.
 */
export function Notes({ id, hint, error, replace = false }: { id: string; hint?: ReactNode; error?: string; replace?: boolean }) {
  return (
    <>
      {hint && !(replace && error) && (
        <div id={`${id}-hint`} className={s.hint}>
          {hint}
        </div>
      )}
      {error && (
        <div id={`${id}-error`} className={s.error}>
          {error}
        </div>
      )}
    </>
  )
}
