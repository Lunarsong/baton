// The grouped picker (BAT-226): one control wherever a person, an agent or
// a role is chosen. The field shows the choice as chips (several) or as
// one value; its button opens a search box over Automatic (where the host
// passes it), then Agents, People and Roles, then a row for the words
// typed where the host offers one (a role no one holds yet), and an extra
// row (a filter's "No one") after them. The search box is a combobox over a listbox of
// groups: search spans every group, Enter takes the first match, the arrow
// keys cross groups, and Esc closes the picker alone, never the dialog
// around it. A popover on a wide screen, a full-screen sheet on a phone.
import { useEffect, useId, useRef, useState, type FocusEvent, type KeyboardEvent } from 'react'
import { Check, ChevronDown } from '../../icons'
import { cx } from '../../lib/cx'
import { escapes, focusLeft } from '../../lib/focusLeft'
import { SearchField } from '../SearchField'
import { describedBy, Notes } from '../TextField'
import { filterGroups, matches } from './search'
import { PickerPanel, useNarrow } from './Sheet'
import { AUTOMATIC, type PickerGroup, type PickerGroupKind, type PickerOption, type PickerProps, type PickerValue } from './types'
import s from './Picker.module.css'

const SEARCH = 'Search agents, people and roles'

const ONE: Record<PickerGroupKind, string> = { agents: 'agent', people: 'person', roles: 'role', values: 'choice' }

/** No match, in the words of the groups offered: "No agent or person matches “zz”." */
function noMatch(groups: readonly PickerGroup[], q: string): string {
  const w = groups.map((g) => ONE[g.kind])
  const who = w.length === 0 ? 'one' : w.length === 1 ? w[0] : `${w.slice(0, -1).join(', ')} or ${w[w.length - 1]}`
  return `No ${who} matches “${q}”.`
}

export interface GroupedPickerProps extends PickerProps {
  testid?: string
}

export function GroupedPicker({ label, groups, multi, value, onChange, automatic, extra, offer, you, placeholder, disabled, empty, hint, error, hideLabel, describedby, testid, bar }: GroupedPickerProps) {
  const id = useId()
  const labelId = `${id}-l`
  const valueId = `${id}-v`
  const listId = `${id}-list`
  const [open, setOpen] = useState(false)
  const [q, setQ] = useState('')
  const [active, setActive] = useState(0)
  const narrow = useNarrow()
  const root = useRef<HTMLDivElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const panel = useRef<HTMLDivElement>(null)

  const known = new Map(groups.flatMap((g) => g.options.map((o) => [o.value, o] as const)))
  const autoRow: PickerOption | undefined = automatic && { value: AUTOMATIC, label: 'Automatic', detail: automatic.line }
  const extraRow: PickerOption | undefined = extra && { value: extra.value, label: extra.label }
  const shown = filterGroups(groups, q)
  const autoShown = autoRow && matches({ value: 'automatic', label: 'Automatic' }, q) ? autoRow : undefined
  const extraShown = extraRow && matches(extraRow, q) ? extraRow : undefined
  const offered = q.trim() ? offer?.(q.trim()) : undefined
  const offerShown = offered && !known.has(offered.value) ? offered : undefined
  const rows = [...(autoShown ? [autoShown] : []), ...shown.flatMap((g) => g.options), ...(offerShown ? [offerShown] : []), ...(extraShown ? [extraShown] : [])]
  const choosable = rows.filter((r) => !r.disabledReason)
  const at = Math.min(active, Math.max(choosable.length - 1, 0))
  const activeValue = choosable[at]?.value
  const optionId = (v: PickerValue) => `${id}-o${rows.findIndex((r) => r.value === v)}`

  const nameOf = (v: PickerValue) => {
    if (v === AUTOMATIC) return 'Automatic'
    if (extra && v === extra.value) return extra.label
    const o = known.get(v)
    if (!o) return v
    // A chip names a person by handle, as the board does, and a role as "role coordinator".
    if (groups.some((g) => g.kind === 'values' && g.options.includes(o))) return o.label
    return v.startsWith('role:') ? `role ${o.label}` : v
  }

  function close(focusBack = true) {
    setOpen(false)
    setQ('')
    setActive(0)
    if (focusBack) trigger.current?.focus()
  }
  function openPanel() {
    if (disabled) return
    setActive(0)
    setOpen(true)
  }

  useEffect(() => {
    if (open) panel.current?.querySelector<HTMLInputElement>('input')?.focus()
  }, [open])

  useEffect(() => {
    if (!open || !activeValue) return
    document.getElementById(optionId(activeValue))?.scrollIntoView?.({ block: 'nearest' })
    // Only when the active row moves: a pick's re-render leaves the list where it was scrolled.
  }, [open, activeValue])

  // A press outside the field and its panel closes it, leaving focus where the press put it. A press on the panel's
  // own blank part or its list's bar puts focus on a box around it: Escape is the picker's from there too.
  useEffect(() => {
    if (!open) return
    const down = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) close(false)
    }
    const key = (e: globalThis.KeyboardEvent) => {
      if (e.key !== 'Escape' || root.current?.contains(document.activeElement) || !escapes(root.current)) return
      e.preventDefault()
      e.stopPropagation()
      close()
    }
    document.addEventListener('pointerdown', down, true)
    document.addEventListener('keydown', key, true)
    return () => {
      document.removeEventListener('pointerdown', down, true)
      document.removeEventListener('keydown', key, true)
    }
  })

  function pick(v: PickerValue) {
    if (!multi) {
      onChange([v])
      close()
      return
    }
    if (value.includes(v)) onChange(value.filter((x) => x !== v))
    // Automatic and members are either-or: one takes the other's place.
    else if (v === AUTOMATIC) onChange([AUTOMATIC])
    else onChange([...value.filter((x) => x !== AUTOMATIC), v])
  }

  function onSearchKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setActive(Math.max(0, Math.min(choosable.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1))))
    } else if (e.key === 'Enter') {
      // Never the form's submit: Enter takes the active row, the first match as one types.
      e.preventDefault()
      if (activeValue) pick(activeValue)
    } else if (e.key === 'Tab' && !narrow) {
      // Tab leaves the popover, wherever the browser puts focus next.
      close(false)
    }
  }

  // The sheet holds Tab inside it, as the whole window is its own.
  function onPanelKey(e: KeyboardEvent<HTMLDivElement>) {
    if (!narrow || e.key !== 'Tab') return
    const stops = [...(panel.current?.querySelectorAll<HTMLElement>('input, button:not(:disabled)') ?? [])]
    if (stops.length === 0) return
    const i = stops.indexOf(document.activeElement as HTMLElement)
    e.preventDefault()
    stops[(i + (e.shiftKey ? -1 : 1) + stops.length) % stops.length]?.focus()
  }

  // Esc while open closes the picker alone, wherever focus is in it (the search box, its button,
  // a chip's ×, the sheet's Done), never the dialog around it.
  function onRootKey(e: KeyboardEvent<HTMLDivElement>) {
    if (!open || e.key !== 'Escape') return
    e.preventDefault()
    e.stopPropagation()
    close()
  }

  // Focus leaving the field and its panel closes the panel, so it never covers where focus went.
  function onBlur(e: FocusEvent<HTMLDivElement>) {
    if (open && focusLeft(root.current, e.relatedTarget)) close(false)
  }

  const row = (o: PickerOption, kind?: 'auto' | 'extra') => {
    const chosen = value.includes(o.value)
    return (
      <div
        key={o.value}
        id={optionId(o.value)}
        role="option"
        aria-selected={chosen}
        aria-disabled={o.disabledReason ? true : undefined}
        className={cx(s.row, o.value === activeValue && s.active, kind === 'auto' && s.autoRow, kind === 'extra' && s.extraRow, o.disabledReason && s.off)}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => !o.disabledReason && pick(o.value)}
        data-testid="picker-option"
        data-value={o.value}
        data-state={kind === 'auto' ? automatic?.state : undefined}
      >
        <span className={cx(s.mark, !multi && s.radio, chosen && s.on)} aria-hidden="true">
          {chosen && <Check size={12} />}
        </span>
        <span className={s.words}>
          <span className={s.name}>
            {kind === 'auto' && <span aria-hidden="true">✦ </span>}
            {o.label}
          </span>
          {o.value === you && <span className={s.you}>you</span>}
          {o.detail && <span className={s.detail}>{o.detail}</span>}
          {o.disabledReason && <span className={s.detail}>{o.disabledReason}</span>}
        </span>
      </div>
    )
  }

  const names = value.map(nameOf)
  return (
    <div ref={root} className={cx(s.picker, bar && s.bar, bar && value.length > 0 && s.barOn)} onBlur={onBlur} onKeyDown={onRootKey} data-testid={testid ?? 'picker'}>
      <span id={labelId} className={cx(s.label, (hideLabel || bar) && 'sr-only')}>
        {label}
      </span>
      <div
        ref={box}
        className={cx(s.box, error && s.invalid, open && s.focused, disabled && s.disabled)}
        // A press on the box's blank part opens it, as its button does.
        onMouseDown={(e) => {
          if (e.target !== e.currentTarget) return
          e.preventDefault()
          if (!open) openPanel()
          else trigger.current?.focus()
        }}
      >
        {multi && !bar &&
          value.map((v) => {
            // Not a member only once members are listed: before they load, every chip is plain.
            const gone = groups.length > 0 && v !== AUTOMATIC && !known.has(v) && !(extra && v === extra.value)
            const name = nameOf(v)
            return (
              <span key={v} className={cx(s.chip, v === AUTOMATIC && s.autoChip, gone && s.gone)} data-testid="picker-chip" data-value={v}>
                {v === AUTOMATIC && <span aria-hidden="true">✦</span>}
                {name}
                {gone && <span className={s.goneNote}>not a member</span>}
                {v !== AUTOMATIC && (
                  <button type="button" className={s.chipOff} aria-label={`Remove ${name}`} onClick={() => onChange(value.filter((x) => x !== v))} disabled={disabled}>
                    ×
                  </button>
                )}
              </span>
            )
          })}
        <button
          ref={trigger}
          type="button"
          className={s.trigger}
          aria-haspopup="listbox"
          aria-expanded={open}
          aria-labelledby={`${labelId} ${valueId}`}
          aria-describedby={[describedBy(id, hint, error), describedby].filter(Boolean).join(' ') || undefined}
          aria-invalid={error ? true : undefined}
          onClick={() => (open ? close() : openPanel())}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown' && !open) {
              e.preventDefault()
              openPanel()
            }
          }}
          disabled={disabled}
          data-testid="picker-open"
        >
          {bar ? (
            <span id={valueId} className={s.value}>
              {label}
              {names.length > 0 && <b className={s.barValue}>: {names.length > 2 ? `${names[0]} +${names.length - 1}` : names.join(', ')}</b>}
            </span>
          ) : multi && names.length > 0 ? (
            <span id={valueId} className="sr-only">
              {names.join(', ')}
            </span>
          ) : (
            <span id={valueId} className={cx(s.value, names.length === 0 && s.empty)}>
              {/* One value at Automatic is its chip with the mark, as in a field of chips. */}
              {value[0] === AUTOMATIC ? (
                <span className={cx(s.chip, s.autoChip)} data-testid="picker-auto-chip">
                  <span aria-hidden="true">✦</span>Automatic
                </span>
              ) : (
                (names[0] ?? empty ?? 'None')
              )}
            </span>
          )}
          <ChevronDown size={14} className={s.caret} />
        </button>
        {/* One value with no Automatic to fall back on clears to none. */}
        {!multi && !automatic && value.length > 0 && !disabled && (
          <button
            type="button"
            className={s.chipOff}
            aria-label={`Clear ${label}`}
            onClick={() => {
              onChange([])
              trigger.current?.focus()
            }}
            data-testid="picker-clear"
          >
            ×
          </button>
        )}
      </div>
      <Notes id={id} hint={hint} error={error} />
      {open && (
        <PickerPanel narrow={narrow} title={label} anchor={box} panelRef={panel} onDone={() => close()}>
          <div className={s.inner} onKeyDown={onPanelKey}>
            <SearchField
              label={placeholder ?? SEARCH}
              placeholder={placeholder ?? SEARCH}
              value={q}
              onChange={(v) => {
                setQ(v)
                setActive(0)
              }}
              role="combobox"
              aria-expanded={true}
              aria-controls={listId}
              aria-autocomplete="list"
              aria-activedescendant={activeValue ? optionId(activeValue) : undefined}
              autoCapitalize="none"
              spellCheck={false}
              onKeyDown={onSearchKey}
              testid="picker-search"
            />
            <div id={listId} role="listbox" aria-labelledby={labelId} aria-multiselectable={multi || undefined} className={s.list}>
              {autoShown && row(autoShown, 'auto')}
              {shown.map((g) => (
                <div key={g.title || g.kind} role="group" aria-labelledby={`${id}-g-${g.title || g.kind}`} className={s.group}>
                  {g.title && (
                    <div id={`${id}-g-${g.title || g.kind}`} className={s.heading}>
                      {g.title} · {g.options.length}
                    </div>
                  )}
                  {g.options.map((o) => row(o))}
                </div>
              ))}
              {offerShown && row(offerShown, 'extra')}
              {extraShown && row(extraShown, 'extra')}
            </div>
            {rows.length === 0 && (
              <p className={s.none} data-testid="picker-none">
                {q.trim() ? noMatch(groups, q.trim()) : 'No one to choose here yet.'}
              </p>
            )}
          </div>
        </PickerPanel>
      )}
    </div>
  )
}
