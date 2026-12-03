// A field of tickets (decision-2c.html's raise form, R105): the tickets
// chosen as tokens, each its key and title with a remove button, then a box
// to add more. Keys typed or pasted are added on Enter, a comma, a space or
// leaving the box; Backspace in an empty box removes the last. The raise
// form's Blocks and About tickets each use one, side by side; the hand-off's
// Move it to (ticket-2d.html) takes one ticket, so at its limit the box is
// gone and the token's remove button changes it.
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { api, call } from '../api/client'
import { Close } from '../icons'
import { cx } from '../lib/cx'
import { parseTicketKeys } from '../lib/decisions'
import { describedBy, kindProps, Notes } from '../ui/TextField'
import s from './TicketPicker.module.css'

export interface TicketPickerProps {
  label: string
  /** What the box adds, for its name: "Add a ticket it blocks". */
  addLabel: string
  value: readonly string[]
  onChange: (keys: string[]) => void
  hint?: string
  error?: string
  testid?: string
  /** At most this many tickets: at the limit the box to add more is not shown. */
  max?: number
  /** Marked invalid by a message outside the field, which describedBy names. */
  invalid?: boolean
  describedBy?: string
}

export function TicketPicker({ label, addLabel, value, onChange, hint, error, testid, max, invalid, describedBy: outside }: TicketPickerProps) {
  const id = useId()
  const [text, setText] = useState('')
  const titles = useTitles(value)
  const box = useRef<HTMLInputElement>(null)

  function add(raw: string) {
    const fresh = parseTicketKeys(raw).filter((k) => !value.includes(k))
    const keys = max === undefined ? fresh : fresh.slice(0, Math.max(0, max - value.length))
    if (keys.length) onChange([...value, ...keys])
    setText('')
  }

  function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if ((e.key === 'Enter' || e.key === ',') && !e.nativeEvent.isComposing) {
      if (!text.trim()) return
      e.preventDefault()
      add(text)
    } else if (e.key === 'Backspace' && !text && value.length) {
      e.preventDefault()
      onChange(value.slice(0, -1))
    }
  }

  return (
    <div className={s.field} data-testid={testid}>
      <span className={s.label} id={`${id}-label`}>
        {label}
      </span>
      <div
        className={cx(s.picker, (error || invalid) && s.invalid)}
        role="group"
        aria-labelledby={`${id}-label`}
        aria-invalid={invalid || undefined}
        aria-describedby={outside}
        onClick={(e) => e.target === e.currentTarget && box.current?.focus()}
      >
        {value.map((k) => (
          <span key={k} className={s.tok} data-testid="picked" data-key={k}>
            <span className={s.key}>{k}</span>
            {titles[k] && <span className={cx(s.title, titles[k] === MISSING && s.missing)}>{titles[k] === MISSING ? 'not found' : titles[k]}</span>}
            <button type="button" className={s.remove} aria-label={`Remove ${k}`} onClick={() => onChange(value.filter((x) => x !== k))}>
              <Close size={12} />
            </button>
          </span>
        ))}
        {(max === undefined || value.length < max) && (
        <input
          ref={box}
          id={id}
          className={s.input}
          type="text"
          {...kindProps('keys')}
          value={text}
          placeholder="Add a ticket"
          aria-label={addLabel}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy(id, hint, error, true)}
          onChange={(e) => {
            const v = e.target.value
            // A space or a comma ends a key; a pasted list adds each.
            if (/[\s,]$/.test(v) && v.trim()) add(v)
            else setText(v)
          }}
          onKeyDown={onKeyDown}
          onBlur={() => text.trim() && add(text)}
          data-testid={testid ? `${testid}-input` : undefined}
        />
        )}
      </div>
      <Notes id={id} hint={hint} error={error} replace />
    </div>
  )
}

const MISSING = '\u0000'

/** Each chosen ticket's title, read once; a key with no ticket is marked. */
function useTitles(keys: readonly string[]): Record<string, string> {
  const [titles, setTitles] = useState<Record<string, string>>({})
  const asked = useRef(new Set<string>())
  useEffect(() => {
    for (const k of keys) {
      if (asked.current.has(k)) continue
      asked.current.add(k)
      void call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: k } } })).then(
        (r) => setTitles((t) => ({ ...t, [k]: r.ticket.title })),
        (e: unknown) => {
          if ((e as { status?: number })?.status === 404) setTitles((t) => ({ ...t, [k]: MISSING }))
        },
      )
    }
  }, [keys])
  return titles
}
