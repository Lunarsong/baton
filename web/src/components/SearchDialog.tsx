// Search (BAT-296, D136 A): one box over the page you are on. The bar's box,
// "/" and Cmd or Ctrl+K open it (Layout); closing it leaves the page as it
// was, and the words typed last are there when it opens again. This file is
// the dialog and its field, which must be there at the press: a phone shows
// its keyboard only then, and no letter typed at once is lost. The rows and
// all that finds them load when it first opens (SearchResults).
import { Component, lazy, Suspense, useCallback, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useWorkspaces } from '../api/queries'
import { forgetOnClear } from '../api/useApi'
import { cx } from '../lib/cx'
import { hasDraft, useDraft } from '../lib/drafts'
import { searchChord } from '../lib/keys'
import { SearchField } from '../ui/SearchField'
import s from './Search.module.css'

const SearchResults = lazy(() => import('./SearchResults'))

/** What the search was left with, on this page only: the words are never stored (the server keeps none either). */
const left = { words: '', all: false }
forgetOnClear(() => {
  left.words = ''
  left.all = false
}, true)

export interface SearchDialogProps {
  /** The page's workspace, searched first; undefined on a page of none or of an archived one. */
  ws: string | undefined
  onClose: () => void
  /** A row opened its page here: what lay under the search closes too. */
  onLeft: () => void
  /** Where the focus goes back to when it was on the page itself. */
  opener: () => HTMLElement | null | undefined
}

export function SearchDialog({ ws, onClose, onLeft, opener }: SearchDialogProps) {
  const ref = useRef<HTMLDialogElement>(null)
  const [words, setWords] = useState(left.words)
  const [all, setAll] = useState(left.all)
  // The row Enter opens, which the field names (aria-activedescendant).
  const [option, setOption] = useState<string>()
  // The rows' own keys, once they have loaded.
  const keys = useRef<(e: KeyboardEvent) => void>(undefined)
  const list = useWorkspaces().data?.workspaces
  // An operator's list has every workspace; a search looks only in those they are a member of.
  const names = useMemo(() => new Map((list ?? []).filter((w) => w.access).map((w) => [w.key, w.name || w.key] as const)), [list])
  const here = ws && names.has(ws) ? ws : undefined
  const scope = all ? undefined : here

  // A dialog or a composer under this one may hold text that no draft tells of: a row that leads away then asks first.
  const [overText] = useState(() => !!document.querySelector('[data-dirty]'))
  useDraft(overText)

  const leaving = useRef(false)
  const openerRef = useRef(opener)
  useLayoutEffect(() => {
    const d = ref.current
    if (!d) return
    const was = document.activeElement
    const back = was instanceof HTMLElement && was !== document.body && was.id !== 'main' ? was : openerRef.current()
    if (!d.open) d.showModal()
    const field = d.querySelector('input')
    field?.focus()
    // The words of last time are chosen, so new ones take their place.
    field?.select()
    return () => {
      if (d.open) d.close()
      const main = document.getElementById('main')
      const to = !leaving.current && back?.isConnected ? back : main
      to?.focus({ preventScroll: true })
      if (document.activeElement === document.body) main?.focus({ preventScroll: true })
    }
  }, [])

  const type = (w: string) => {
    left.words = w
    setWords(w)
  }
  const look = (everywhere: boolean) => {
    left.all = everywhere
    setAll(everywhere)
  }
  const toField = useCallback(() => ref.current?.querySelector('input')?.focus(), [])
  const go = useCallback(() => {
    // A row of this same page leaves a text that is open: the focus goes back to it.
    leaving.current = !hasDraft()
    onLeft()
  }, [onLeft])

  const down = useRef(false)
  // A press on a scope keeps the focus where it is: in the field, the letters go on.
  const scopes = here && names.size > 1 && (
    <div className={s.scopes} role="group" aria-label="Where to look" onMouseDown={(e) => e.preventDefault()}>
      <button type="button" aria-pressed={!all} onClick={() => look(false)}>
        {names.get(here)}
      </button>
      <button type="button" aria-pressed={all} onClick={() => look(true)}>
        All workspaces
      </button>
    </div>
  )
  return (
    <dialog
      ref={ref}
      className={s.dialog}
      aria-label="Search"
      data-testid="search"
      // Its keys are its own: a page under it hears none (Mod+Enter there sends an answer). Mod+K goes on to the shell, which closes it.
      onKeyDown={(e) => !searchChord(e) && e.stopPropagation()}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      onPointerDown={(e) => (down.current = e.target === ref.current)}
      onClick={(e) => e.target === ref.current && down.current && onClose()}
    >
      <div className={s.inner}>
        <div className={s.top}>
          <SearchField
            label="Search"
            placeholder="Search"
            value={words}
            onChange={type}
            className={s.field}
            testid="search-field"
            role="combobox"
            aria-expanded={!!option}
            aria-controls="search-rows"
            aria-activedescendant={option}
            aria-autocomplete="list"
            autoCapitalize="off"
            spellCheck={false}
            maxLength={200}
            onKeyDown={(e) => {
              // An input method's own keys; WebKit sends the Enter that ends it after it ended, as key 229.
              if (e.nativeEvent.isComposing || e.keyCode === 229) return
              if (e.key === 'Escape') {
                // Else the browser empties the field first.
                e.preventDefault()
                onClose()
              } else keys.current?.(e)
            }}
          />
          <button type="button" className={s.close} onClick={onClose}>
            Close
          </button>
        </div>
        <Failed>
          <Suspense fallback={<div className={s.bar}>{scopes}</div>}>
            <SearchResults words={words} ws={scope} name={scope && names.get(scope)} reach={names} scopes={scopes} onAll={here && names.size > 1 ? () => look(true) : undefined} toField={toField} onGo={go} onOption={setOption} keys={keys} />
          </Suspense>
        </Failed>
      </div>
    </dialog>
  )
}

/** The rows' code did not load, as when the server was upgraded since the page opened. */
class Failed extends Component<{ children: ReactNode }, { failed: boolean }> {
  override state = { failed: false }
  static getDerivedStateFromError() {
    return { failed: true }
  }
  override render() {
    if (!this.state.failed) return this.props.children
    return (
      <div className={cx(s.words, s.first)} role="alert">
        <b>Search could not be loaded.</b>
        <span>Reload the page, then search again.</span>
      </div>
    )
  }
}
