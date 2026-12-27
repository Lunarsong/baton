import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { Check, UpDown } from '../icons'
import { cx } from '../lib/cx'
import { WorkspaceTile } from '../ui/WorkspaceTile'
import { ArchivedChip } from './Archived'
import s from './WorkspaceSwitcher.module.css'

export interface SwitcherChoice {
  /** A workspace's key, or the caller's value for All workspaces. */
  value: string
  /** The workspace's name ("Project A"), or "All workspaces". */
  name: string
  /** It stands for every workspace: the grid tile, no key. */
  all?: boolean
}

export interface WorkspaceSwitcherProps {
  choices: SwitcherChoice[]
  /** The chosen value; '' for none. */
  value: string
  /** What the closed switcher says when none is chosen ("Workspace"), muted. */
  placeholder: string
  /**
   * The archived workspace the page shows, with none chosen (R397): the
   * closed switcher names it, its tile and its name with the Archived
   * chip; it is never one of the choices, since it left the switcher (R364).
   */
  archived?: { value: string; name: string }
  disabled?: boolean
  onChoose: (value: string) => void
}

/**
 * The app bar's workspace switcher, as the blend draws it (.ws; R121b): the
 * workspace's tile, its name at 14 and 750 and an up-down arrow, unboxed,
 * a neutral step under the pointer and while open; on a phone the tile and
 * the arrow alone. Its list hangs under it on --elev-2: All workspaces,
 * then each workspace's tile and name, the names starting at one x after a
 * column of tiles as wide as the widest key. It is a select-only combobox
 * (the WAI-ARIA pattern): the button keeps focus, Enter, Space or an arrow
 * opens the list of workspaces, the arrows, Home, End and the first letters
 * of a name move through it, Enter or Space chooses, Esc and Tab close it
 * without choosing, since a choice opens another page.
 */
export function WorkspaceSwitcher({ choices, value, placeholder, archived: archivedShown, disabled, onChoose }: WorkspaceSwitcherProps) {
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const id = useId()
  const box = useRef<HTMLDivElement>(null)
  const typed = useRef({ text: '', at: 0 })
  const chosen = choices.find((c) => c.value === value)
  const archived = chosen ? undefined : archivedShown
  const label = chosen ? (chosen.all ? chosen.name : `${chosen.value} · ${chosen.name}`) : archived ? `${archived.value} · ${archived.name}, archived` : placeholder

  // A click elsewhere closes the list.
  useEffect(() => {
    if (!open) return
    const onDown = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false)
    }
    window.addEventListener('pointerdown', onDown)
    return () => window.removeEventListener('pointerdown', onDown)
  }, [open])

  // The active option stays in view as the arrows move through a long list.
  useEffect(() => {
    if (open) document.getElementById(`${id}-opt-${active}`)?.scrollIntoView?.({ block: 'nearest' })
  }, [open, active, id])

  const show = (at?: number) => {
    const i = choices.findIndex((c) => c.value === value)
    setActive(at ?? Math.max(0, i))
    setOpen(true)
  }
  const choose = (i: number) => {
    const c = choices[i]
    setOpen(false)
    if (c && c.value !== value) onChoose(c.value)
  }

  function onKeyDown(e: KeyboardEvent<HTMLButtonElement>) {
    const last = choices.length - 1
    if (!open) {
      if (['Enter', ' ', 'ArrowDown', 'ArrowUp'].includes(e.key)) {
        e.preventDefault()
        show()
      }
      return
    }
    switch (e.key) {
      case 'ArrowDown':
        setActive((a) => Math.min(last, a + 1))
        break
      case 'ArrowUp':
        if (e.altKey) choose(active)
        else setActive((a) => Math.max(0, a - 1))
        break
      case 'Home':
      case 'PageUp':
        setActive(0)
        break
      case 'End':
      case 'PageDown':
        setActive(last)
        break
      case 'Enter':
      case ' ':
        choose(active)
        break
      case 'Escape':
        setOpen(false)
        break
      case 'Tab':
        // Leaving closes the list; nothing is chosen.
        setOpen(false)
        return
      default:
        // The first letters of a name or key move to it.
        if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
          const now = performance.now()
          typed.current = { text: (now - typed.current.at < 700 ? typed.current.text : '') + e.key.toLowerCase(), at: now }
          const t = typed.current.text
          const i = choices.findIndex((c) => c.name.toLowerCase().startsWith(t) || (!c.all && c.value.toLowerCase().startsWith(t)))
          if (i >= 0) setActive(i)
          break
        }
        return
    }
    // The list has the keys while it is open: none reaches the page's shortcuts.
    e.preventDefault()
  }

  return (
    <div ref={box} className={s.box}>
      <button
        type="button"
        role="combobox"
        className={cx(s.button, !chosen && !archived && s.muted)}
        aria-label={`Switch workspace: ${label}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={`${id}-list`}
        aria-activedescendant={open ? `${id}-opt-${active}` : undefined}
        disabled={disabled}
        onClick={() => (open ? setOpen(false) : show())}
        onKeyDown={onKeyDown}
        onBlur={(e) => {
          if (!box.current?.contains(e.relatedTarget as Node | null)) setOpen(false)
        }}
        data-testid="workspace-switcher"
        data-value={value}
      >
        <WorkspaceTile ws={chosen && !chosen.all ? chosen.value : archived?.value} all={chosen ? chosen.all : !archived} className={(chosen ? !chosen.all : archived) ? s.key : undefined} />
        {/* The chip sits in the name, so it gives way with it: a phone's
            switcher shows the tile alone (R397's drawing). Cut short, the
            name is whole on hover and in the button's name. */}
        <span className={s.name} data-testid="workspace-switcher-name" title={chosen ? chosen.name : archived ? archived.name : placeholder}>
          {chosen ? (
            chosen.name
          ) : archived ? (
            <>
              {archived.name}
              <ArchivedChip />
            </>
          ) : (
            placeholder
          )}
        </span>
        <UpDown size={14} className={s.arrow} />
      </button>
      {/* A press anywhere in the list keeps focus on the button, which has the keys. */}
      <ul id={`${id}-list`} role="listbox" aria-label="Workspaces" className={s.list} hidden={!open} onPointerDown={(e) => e.preventDefault()}>
        {choices.map((c, i) => (
          <li
            key={c.value}
            id={`${id}-opt-${i}`}
            role="option"
            aria-selected={c.value === value}
            className={cx(s.option, i === active && s.active)}
            data-value={c.value}
            onClick={() => choose(i)}
            onPointerMove={() => setActive(i)}
          >
            <WorkspaceTile ws={c.all ? undefined : c.value} all={c.all} />
            <span className={s.optionName}>
              {c.name}
              {!c.all && <span className="sr-only"> ({c.value})</span>}
            </span>
            {c.value === value ? <Check size={14} className={s.check} /> : <span aria-hidden="true" />}
          </li>
        ))}
      </ul>
    </div>
  )
}
