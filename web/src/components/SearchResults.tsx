// The search's rows (BAT-296): asked of the server after a short pause in
// typing, from two letters. A letter more gives up the request before it,
// which ends on the server too, and the rows shown stay until the new ones
// are there. A key typed whole has its row at once, without the server.
import { useEffect, useLayoutEffect, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { Link } from 'react-router'
import { api, busyDelays, call, isAbort } from '../api/client'
import { useConfig } from '../api/queries'
import type { components } from '../api/schema'
import { forgetOnClear, TRUST_FEED } from '../api/useApi'
import { wsOfTicket } from '../lib/current'
import { cx } from '../lib/cx'
import { keyHref, useReaderWorkspaces } from '../lib/keyRefs'
import { countWords, enough, marked, placeWords, rowHref, wholeKey, type SearchRow } from '../lib/quickSearch'
import { useRedactions } from '../lib/redacted'
import { plainLabel, stateLabel } from '../lib/workflow'
import { useMe } from '../session'
import { Badge } from '../ui/Badge'
import s from './Search.module.css'

/** How long a pause in typing is, and after how long a search says that it is still looking (ms). */
const PAUSE = 160
const SLOW = 1200

type Answer = components['schemas']['SearchQueryOut']
interface Found {
  words: string
  ws: string | undefined
  rows: SearchRow[]
  more: boolean
  filling: boolean
}
interface Refused {
  code?: string
  detail?: string
  retry_after_ms?: number
}

/** The last answer, so that the search opens again with its rows; the words are the dialog's. */
let kept: { who: string; found: Found } | undefined
forgetOnClear(() => (kept = undefined))

export interface SearchResultsProps {
  words: string
  /** The one workspace searched; undefined for all of them. */
  ws: string | undefined
  name: string | undefined
  /** The reader's workspaces, by key. */
  reach: ReadonlyMap<string, string>
  scopes: ReactNode
  /** Searches all workspaces; undefined where there is no other. */
  onAll: (() => void) | undefined
  /** Puts the focus in the field, as the button that had it goes. */
  toField: () => void
  onGo: () => void
  onOption: (id: string | undefined) => void
  keys: RefObject<((e: KeyboardEvent) => void) | undefined>
}

function ask(words: string, ws: string | undefined, signal: AbortSignal): Promise<Answer> {
  return call(() => api.POST('/v1/search', { body: { words, ws, limit: 20 }, signal }))
}

export default function SearchResults({ words: typed, ws, name, reach, scopes, onAll, toField, onGo, onOption, keys }: SearchResultsProps) {
  const me = useMe().person.handle
  const words = typed.trim()
  const able = enough(words)
  const [found, setFound] = useState<Found | undefined>(() => (kept?.who === me ? kept.found : undefined))
  const [refused, setRefused] = useState<{ words: string; ws: string | undefined; why: Refused }>()
  const [slow, setSlow] = useState(false)
  const [again, setAgain] = useState(0)
  const redactions = useRedactions()
  const current = found?.words === words && found.ws === ws
  const trouble = refused && refused.words === words && refused.ws === ws ? refused.why : undefined

  useEffect(() => {
    if (!able) {
      // Emptied, the next words start without the rows of these.
      kept = undefined
      setFound(undefined)
      return
    }
    const stop = new AbortController()
    const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))
    const late = setTimeout(() => setSlow(true), PAUSE + SLOW)
    const run = async () => {
      await wait(PAUSE)
      for (let tries = 0; !stop.signal.aborted; tries++) {
        try {
          const a = await ask(words, ws, stop.signal)
          if (stop.signal.aborted) return
          const f: Found = { words, ws, rows: a.rows ?? [], more: !!a.next_cursor, filling: !!a.filling }
          kept = { who: me, found: f }
          setFound(f)
          setRefused(undefined)
          break
        } catch (e) {
          if (stop.signal.aborted || isAbort(e)) return
          const why = ((e as { problem?: Refused }).problem ?? e) as Refused
          // Busy: once more by itself, then it says so.
          if (why.code === 'busy' && tries === 0) {
            await wait(busyDelays(why.retry_after_ms)[0])
            continue
          }
          setRefused({ words, ws, why })
          break
        }
      }
      clearTimeout(late)
      setSlow(false)
    }
    void run()
    return () => {
      stop.abort()
      clearTimeout(late)
      setSlow(false)
    }
  }, [words, ws, able, again, redactions, me])

  // A key typed whole: its row comes first at once. Where the server looked and has no such ticket, it goes again.
  const key = wholeKey(typed, useReaderWorkspaces())
  const ticketKey = !!key && keyHref(key).startsWith('/t/')
  const looked = current && !found.filling && (!ws || ws === wsOfTicket(key ?? ''))
  const lead = key && !(ticketKey && looked && !found.rows.some((r) => r.key === key)) ? key : undefined
  const rows = able && found && !trouble ? found.rows.filter((r) => r.key !== lead) : []
  const leadRow = lead ? found?.rows.find((r) => r.key === lead) : undefined
  const order = [...(lead ? [lead] : []), ...rows.map((r) => r.key)]

  // The row Enter opens: the first, or the one the arrows or the pointer chose while it is there.
  const [chosen, setChosen] = useState<string>()
  useEffect(() => setChosen(undefined), [words, ws])
  const active = chosen && order.includes(chosen) ? chosen : order[0]
  const optionId = active ? `search-row-${active}` : undefined
  useLayoutEffect(() => onOption(optionId), [optionId, onOption])
  useLayoutEffect(() => () => onOption(undefined), [onOption])

  // Enter before the rows of these words are there waits for them, unless a row was chosen; a letter more takes it back.
  const [waiting, setWaiting] = useState<'here' | 'tab'>()
  useEffect(() => setWaiting(undefined), [words, ws])
  const open = (k: string, tab: boolean) => {
    const a = document.getElementById(`search-row-${k}`)
    if (!(a instanceof HTMLAnchorElement)) return
    // One way for the pointer and Enter: a text on the page is asked about, the router goes there.
    if (tab) window.open(a.href, '_blank', 'noopener')
    else a.click()
  }
  const settled = current || !!trouble || !able
  useEffect(() => {
    if (!waiting || !settled) return
    setWaiting(undefined)
    if (active) open(active, waiting === 'tab')
  }, [waiting, settled, active])

  useLayoutEffect(() => {
    keys.current = (e) => {
      if (e.key === 'Enter') {
        e.preventDefault()
        if (e.repeat) return
        const tab = e.metaKey || e.ctrlKey
        if (active && (lead || chosen || settled)) open(active, tab)
        else if (!settled) setWaiting(tab ? 'tab' : 'here')
      } else if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && !e.altKey && !e.metaKey && !e.ctrlKey && !e.shiftKey) {
        e.preventDefault()
        if (!active) return
        const to = order[(order.indexOf(active) + (e.key === 'ArrowDown' ? 1 : order.length - 1)) % order.length]
        setChosen(to)
        document.getElementById(`search-row-${to}`)?.scrollIntoView({ block: 'nearest' })
      }
    }
    return () => {
      keys.current = undefined
    }
  })

  const where = ws ? ` in ${name ?? ws}` : reach.size > 1 ? ' in any of your workspaces' : ''
  const all = ws && onAll && (
    <button type="button" className={s.all} onClick={() => (toField(), onAll())}>
      Look in all workspaces
    </button>
  )
  const none = able && current && !trouble && order.length === 0
  const row = (k: string, r: SearchRow | undefined) => (
    <Row key={k} k={k} row={r} typed={words} me={me} active={k === active} onPoint={() => k !== active && setChosen(k)} onGo={onGo} />
  )
  return (
    <>
      <div className={s.bar}>
        {scopes}
        <span className={s.count} role="status" data-testid="search-count">
          {slow && !settled ? 'Still looking…' : able && found && !trouble ? countWords(found.rows.length, found.more) : ''}
        </span>
      </div>
      {/* A finger that scrolls the rows puts the phone's keyboard away, which on an iPhone lies over the last of them. */}
      {order.length > 0 && (
        <div className={s.rows} id="search-rows" role="listbox" aria-label="Found" onTouchMove={() => (document.activeElement as HTMLElement | null)?.blur()}>
          {lead && row(lead, leadRow)}
          {rows.map((r) => row(r.key, r))}
        </div>
      )}
      <div role="status" className={s.said} data-testid="search-said">
        {!able && !lead && (
          <div className={s.words}>
            <b>Type a word you remember.</b>
            <span>Baton looks in titles, goals, notes and answers, in closed tickets too. The start of a word is enough: “exp” finds “export”.</span>
          </div>
        )}
        {none && (
          <div className={s.words}>
            <b>
              No ticket{where} has “{words}” in it, open or closed.
            </b>
            <span>Check the spelling, or type only the start of the word. {all}</span>
          </div>
        )}
        {trouble && <Trouble why={trouble} name={name ?? ws} all={all} onAgain={() => (toField(), setRefused(undefined), setAgain((n) => n + 1))} />}
        {able && current && found.filling && !trouble && (
          <div className={cx(s.words, order.length > 0 && s.foot)}>
            <span>Baton is still preparing its texts for searching, so a ticket may be missing here. Search again in some minutes.</span>
          </div>
        )}
      </div>
    </>
  )
}

function Trouble({ why, name, all, onAgain }: { why: Refused; name: string | undefined; all: ReactNode; onAgain: () => void }) {
  if (why.code === 'workspace_archived' || (why.code === 'not_found' && name)) {
    return (
      <div className={s.words}>
        <b>{why.code === 'not_found' ? `${name} is not one of your workspaces any more.` : `${name} is archived, and search does not look in archived workspaces.`}</b>
        <span>{all}</span>
      </div>
    )
  }
  return (
    <div className={s.words}>
      <b>{why.code === 'busy' ? 'Baton is busy just now, so nothing was searched.' : 'The search did not work.'}</b>
      <span>
        {why.code === 'busy' ? '' : why.detail ? `${why.detail} ` : ''}
        <button type="button" className={s.all} onClick={onAgain}>
          Search again
        </button>
      </span>
    </div>
  )
}

function Row({ k, row: r, typed, me, active, onPoint, onGo }: { k: string; row: SearchRow | undefined; typed: string; me: string; active: boolean; onPoint: () => void; onGo: () => void }) {
  const cfg = useConfig(r ? wsOfTicket(k) : undefined, TRUST_FEED).data?.config
  const label = r && stateLabel(cfg, r.state)
  const place = r && placeWords(r, me)
  return (
    <Link
      to={r ? rowHref(r) : keyHref(k)}
      id={`search-row-${k}`}
      role="option"
      aria-selected={active}
      tabIndex={-1}
      className={s.row}
      onPointerMove={onPoint}
      onClick={(e) => {
        // One opened elsewhere (a new tab) leaves the search as it is.
        if (!(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey)) onGo()
      }}
      data-testid="search-row"
      data-key={k}
    >
      <span className={s.head}>
        <span className={s.key}>{r ? k : `Open ${k}`}</span>
        <span className={s.title}>{r && <Marks text={r.title} typed={typed} />}</span>
        {r && <Badge tone={r.closed_as === 'done' ? 'success' : 'neutral'}>{label === r.state ? plainLabel(r.state) : label}</Badge>}
      </span>
      {r?.text ? (
        <span className={s.text}>
          {place && <span className={s.place}>{place}: </span>}
          <Marks text={r.text} typed={typed} />
        </span>
      ) : (
        r?.goal && (
          <span className={s.text}>
            <span className={s.place}>Goal: </span>
            <Marks text={r.goal} typed={typed} />
          </span>
        )
      )}
    </Link>
  )
}

function Marks({ text, typed }: { text: string; typed: string }) {
  return marked(text, typed).map((p, i) => (p.marked ? <mark key={i}>{p.text}</mark> : p.text))
}
