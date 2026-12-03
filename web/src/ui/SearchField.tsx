import { useId, useRef, type InputHTMLAttributes } from 'react'
import { Close, Search } from '../icons'
import { cx } from '../lib/cx'
import s from './SearchField.module.css'

export interface SearchFieldProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'className' | 'type' | 'onChange'> {
  /** The field's name for screen readers; on screen the magnifier and the placeholder say it. */
  label: string
  value: string
  onChange: (value: string) => void
  /** Clears the field (and whatever its search shows); default: onChange(''). */
  onClear?: () => void
  className?: string
  testid?: string
}

/**
 * The one search field (round 1, R1-23): the blend's magnifier inside, its label
 * for screen readers only, and a clear button once there is something to
 * clear. Decide submits it with Enter (its form's role="search"); Team
 * searches as the person types.
 */
export function SearchField({ label, value, onChange, onClear, className, testid, id, ...rest }: SearchFieldProps) {
  const auto = useId()
  const fid = id ?? auto
  const ref = useRef<HTMLInputElement>(null)
  return (
    <div className={cx(s.search, className)}>
      <label htmlFor={fid} className="sr-only">
        {label}
      </label>
      <Search size={14} className={s.icon} />
      <input
        ref={ref}
        id={fid}
        type="search"
        className={s.input}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        autoComplete="off"
        data-testid={testid}
        {...rest}
      />
      {value && (
        <button
          type="button"
          className={s.clear}
          aria-label={`Clear ${label.toLowerCase()}`}
          onClick={() => {
            if (onClear) onClear()
            else onChange('')
            ref.current?.focus()
          }}
          data-testid={testid ? `${testid}-clear` : undefined}
        >
          <Close size={14} />
        </button>
      )}
    </div>
  )
}
