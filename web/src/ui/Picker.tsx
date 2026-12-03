import { useRef, type KeyboardEvent, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './Picker.module.css'

export interface PickerItem {
  id: string
  label: ReactNode
  detail?: ReactNode
  disabled?: boolean
  /** A quiet mark before the words, such as a target state's shape. */
  icon?: ReactNode
}

export interface PickerProps {
  items: PickerItem[]
  onPick: (id: string) => void
  label: string
  current?: string
}

/**
 * A list to pick one item from, drawn as the blend's menu (.menu-item, with
 * a second line as .mi-hint): arrow keys, j and k move, Enter or a click
 * picks. The move picker and an entry's moves use it.
 */
export function Picker({ items, onPick, label, current }: PickerProps) {
  const list = useRef<HTMLUListElement>(null)

  function onKeyDown(e: KeyboardEvent<HTMLUListElement>) {
    const buttons = [...(list.current?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)') ?? [])]
    const i = buttons.indexOf(document.activeElement as HTMLButtonElement)
    let next = -1
    if (e.key === 'ArrowDown' || e.key === 'j') next = Math.min(i + 1, buttons.length - 1)
    else if (e.key === 'ArrowUp' || e.key === 'k') next = Math.max(i - 1, 0)
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = buttons.length - 1
    if (next >= 0) {
      e.preventDefault()
      buttons[next]?.focus()
    }
  }

  return (
    <ul ref={list} className={s.list} aria-label={label} role="list" onKeyDown={onKeyDown}>
      {items.map((it, i) => (
        <li key={it.id}>
          <button
            type="button"
            className={cx(s.item, it.id === current && s.current)}
            disabled={it.disabled}
            aria-current={it.id === current ? 'true' : undefined}
            data-autofocus={i === 0 ? '' : undefined}
            data-item={it.id}
            onClick={() => onPick(it.id)}
          >
            {it.icon && (
              <span className={s.icon} aria-hidden="true">
                {it.icon}
              </span>
            )}
            <span className={s.words}>
              <span className={s.label}>{it.label}</span>
              {it.detail && <span className={s.detail}>{it.detail}</span>}
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}
