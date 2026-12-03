// The role picker (BAT-180): the Roles field of Team's member dialogs, Add
// agent, a connection's enrol and the approval card of an agent's request
// to enrol, with the roles the workspace already uses listed under it,
// each with what the config lets it do and who holds it. The field keeps
// its text (a comma list, or one role), so a new role is typed as before;
// the list completes the part being typed. The arrow keys move, Enter
// chooses, Esc closes the list (not the dialog), as the house combobox
// does; a screen reader hears the active option.
import { useEffect, useId, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useConfig, useMembers } from '../../api/queries'
import { cx } from '../../lib/cx'
import { lastPart, roleLine, rolesInUse } from '../../lib/roles'
import { TextField } from '../../ui/TextField'
import s from './RolePicker.module.css'

export interface RolePickerProps {
  /** The workspace whose roles are listed. */
  ws: string
  label: string
  name: string
  value: string
  onChange: (text: string) => void
  /** Several roles, as a comma list; else one. */
  multiple?: boolean
  placeholder?: string
  hint?: ReactNode
  error?: string
  /** The label for a screen reader only, where the row around says what the field is. */
  hideLabel?: boolean
  /** On the picker's box, so a width bounds the list too. */
  className?: string
  disabled?: boolean
  /** The field's data-testid. */
  testid?: string
  /** Whether the viewer may read the workspace's config and members; if not, the field lists nothing. */
  read?: boolean
}

export function RolePicker({ ws, label, name, value, onChange, multiple, placeholder, hint, error, hideLabel, className, disabled, testid, read = true }: RolePickerProps) {
  const id = useId()
  const cfg = useConfig(read && ws ? ws : undefined)
  const members = useMembers(read && ws ? ws : undefined)
  const [open, setOpen] = useState(false)
  // The row the arrows moved to; -1 until they move (see `at`).
  const [active, setActive] = useState(-1)
  // Typed since the field took focus. Until then the list is whole: Edit
  // opens on a member's roles with every other role, not just those its
  // last role's name matches. A part left half typed (no role in use) still
  // filters, so a refocus never takes it for a role already chosen.
  const [typed, setTyped] = useState(false)
  const all = rolesInUse(cfg.data?.config, members.data?.members ?? [])
  const known = (role: string) => all.some((r) => r.role === role)
  const typing = multiple ? lastPart(value) : { before: '', part: value.trim() }
  const whole = !typed && (!multiple || !typing.part || known(typing.part))
  const { before, part } = whole && multiple && typing.part ? { before: `${value.trimEnd()},`, part: '' } : typing
  const chosen = new Set(before.split(',').map((r) => r.trim()))
  const q = whole ? '' : part.toLowerCase()
  const rows = all.filter((r) => !chosen.has(r.role) && (!q || r.role.toLowerCase().includes(q)))
  // A new role only where the field could read what is in use: else nothing is known to be new.
  const isNew = read && !!part && !/[\s,]/.test(part) && !known(part)
  const count = rows.length + (isNew ? 1 : 0)
  // One role's whole list starts on the role the field holds, so Enter keeps it; else on the first row.
  // A field of several roles has no active row until an arrow or typing makes one, so Enter on it
  // as opened adds no role and saves the dialog, as the field did before it had a list.
  const held = !multiple && whole ? (isNew ? rows.length : rows.findIndex((r) => r.role === part)) : -1
  const at = active < 0 && multiple && !typed ? -1 : Math.min(active < 0 ? Math.max(held, 0) : active, Math.max(count - 1, 0))
  const shown = open && count > 0 && !disabled
  const optionId = (i: number) => `${id}-o${i}`

  // The list sits in the dialog's flow. A press on Save blurs the field
  // before the press ends; closing the list then would shrink the dialog
  // under the pointer and the click would miss Save. So a blur during a
  // press closes the list once the press ends, after its click, unless the
  // field has focus again. Any other blur closes it after the current task:
  // a tap's blur comes after its press ends, in the task that clicks.
  const pressed = useRef(false)
  const focused = useRef(false)
  useEffect(() => {
    if (!shown) return
    const down = () => void (pressed.current = true)
    const up = () => void (pressed.current = false)
    document.addEventListener('pointerdown', down, true)
    document.addEventListener('pointerup', up, true)
    document.addEventListener('pointercancel', up, true)
    return () => {
      document.removeEventListener('pointerdown', down, true)
      document.removeEventListener('pointerup', up, true)
      document.removeEventListener('pointercancel', up, true)
      pressed.current = false
    }
  }, [shown])
  const onBlur = () => {
    focused.current = false
    const close = () => void setTimeout(() => focused.current || setOpen(false))
    if (!pressed.current) return close()
    const end = () => {
      document.removeEventListener('pointerup', end, true)
      document.removeEventListener('pointercancel', end, true)
      close()
    }
    document.addEventListener('pointerup', end, true)
    document.addEventListener('pointercancel', end, true)
  }

  const pick = (role: string) => {
    onChange(multiple ? `${before ? `${before.trimEnd()} ` : ''}${role}, ` : role)
    setActive(-1)
    setTyped(false)
    if (!multiple) setOpen(false)
  }
  const choose = (i: number) => pick(i < rows.length ? rows[i]!.role : part)

  function onKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      // From no active row an arrow goes to the first, also as it opens the list.
      if (!shown) {
        setOpen(true)
        if (at < 0) setActive(0)
        return
      }
      setActive(Math.max(0, Math.min(count - 1, at + (e.key === 'ArrowDown' ? 1 : -1))))
    } else if (e.key === 'Enter' && shown && at >= 0) {
      e.preventDefault()
      choose(at)
    } else if (e.key === 'Escape' && shown) {
      e.preventDefault()
      e.stopPropagation()
      setOpen(false)
    }
  }

  return (
    <div className={cx(s.picker, className)} data-testid="role-picker">
      <TextField
        label={label}
        hideLabel={hideLabel}
        name={name}
        value={value}
        disabled={disabled}
        data-testid={testid}
        onChange={(e) => (onChange(e.target.value), setOpen(true), setActive(-1), setTyped(true))}
        placeholder={placeholder}
        hint={hint ?? (multiple ? 'Choose from the roles in use, or type a new one; commas separate roles.' : 'Choose from the roles in use, or type a new one.')}
        error={error}
        role="combobox"
        aria-expanded={shown}
        aria-controls={`${id}-list`}
        aria-autocomplete="list"
        aria-activedescendant={shown && at >= 0 ? optionId(at) : undefined}
        autoComplete="off"
        autoCapitalize="none"
        spellCheck={false}
        onFocus={() => ((focused.current = true), setOpen(true), setActive(-1), setTyped(false))}
        onBlur={onBlur}
        onClick={() => setOpen(true)}
        onKeyDown={onKey}
      />
      <ul id={`${id}-list`} role="listbox" aria-label={`Labels in use in ${ws}`} className={s.list} hidden={!shown} data-testid="role-picker-list">
        {shown &&
          rows.map((r, i) => (
            <li
              key={r.role}
              id={optionId(i)}
              role="option"
              aria-selected={i === at}
              className={cx(s.row, i === at && s.active)}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => choose(i)}
              data-testid="role-picker-row"
              data-role={r.role}
            >
              <b className={s.name}>{r.role}</b>
              <span className={s.line}>{roleLine(r)}</span>
            </li>
          ))}
        {shown && isNew && (
          <li
            id={optionId(rows.length)}
            role="option"
            aria-selected={at === rows.length}
            className={cx(s.row, at === rows.length && s.active)}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => choose(rows.length)}
            data-testid="role-picker-row"
            data-new=""
          >
            <b className={s.name}>A new role “{part}”</b>
            <span className={s.line}>no member holds it yet and the config names it nowhere</span>
          </li>
        )}
      </ul>
    </div>
  )
}
