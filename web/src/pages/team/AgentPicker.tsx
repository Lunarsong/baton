// The agent picker (R214, add-agent-team.html's view 02 and
// add-agent-enrol.html): the agents the viewer may see, from agent.list
// with its q (a handle or a host label), each with the workspaces the
// viewer sees it in and the hosts it runs on. Typing filters on the
// server; the arrow keys move, Space ticks (or Enter chooses, picking
// one), and a tap does either on a phone. An agent already in the
// workspace is listed, not choosable. A new agent… is last: enrolling one.
import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { api, call } from '../../api/client'
import { keys } from '../../api/queries'
import type { AgentView } from '../../api/types'
import { useApi } from '../../api/useApi'
import { Plus, Search } from '../../icons'
import { agentLine, isIn } from '../../lib/addAgent'
import { cx } from '../../lib/cx'
import { plural } from '../../lib/format'
import { Avatar } from '../../ui/Who'
import s from './AgentPicker.module.css'

const NEW = '*new'

export interface AgentPickerProps {
  /** The workspace they join: an agent already in it is shown, not chosen. */
  ws: string
  /** Several may be ticked (Space), else one is chosen (Enter). */
  multiple?: boolean
  value: string[]
  onChange: (handles: string[]) => void
  /** Enter on a row, picking one: the row is chosen and the flow goes on. */
  onChoose?: (handle: string) => void
  /** A new agent…, last, with the text typed. */
  onNew?: (typed: string) => void
  /** Wait this long after typing before asking the server (ms). */
  debounce?: number
}

export function AgentPicker({ ws, multiple, value, onChange, onChoose, onNew, debounce = 250 }: AgentPickerProps) {
  const id = useId()
  const [text, setText] = useState('')
  const [q, setQ] = useState('')
  const [active, setActive] = useState(0)
  const listRef = useRef<HTMLUListElement>(null)
  useEffect(() => {
    const t = setTimeout(() => setQ(text.trim()), debounce)
    return () => clearTimeout(t)
  }, [text, debounce])
  // in asks the server whether each agent is in ws, whatever its row keeps of its workspaces.
  const read = useApi(`${keys.agents}:in=${ws}:q=${q}`, () => call(() => api.GET('/v1/agents', { params: { query: { limit: 200, ...(ws ? { in: ws } : {}), ...(q ? { q } : {}) } } })))
  const agents: AgentView[] = read.data?.agents ?? []
  const rows: { key: string; agent?: AgentView }[] = [...agents.map((a) => ({ key: a.handle, agent: a })), ...(onNew ? [{ key: NEW }] : [])]
  const at = Math.min(active, Math.max(rows.length - 1, 0))
  const optionId = (i: number) => `${id}-o${i}`

  useEffect(() => {
    listRef.current?.querySelector(`[id="${optionId(at)}"]`)?.scrollIntoView?.({ block: 'nearest' })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [at])

  const pick = (i: number) => {
    const r = rows[i]
    if (!r) return
    if (r.key === NEW) return onNew?.(text.trim())
    if (isIn(r.agent!)) return
    if (multiple) onChange(value.includes(r.key) ? value.filter((h) => h !== r.key) : [...value, r.key])
    else {
      onChange([r.key])
      onChoose?.(r.key)
    }
  }

  function onKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      setActive(Math.max(0, Math.min(rows.length - 1, at + (e.key === 'ArrowDown' ? 1 : -1))))
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault()
      setActive(e.key === 'Home' ? 0 : rows.length - 1)
    } else if ((e.key === ' ' && multiple) || (e.key === 'Enter' && (!multiple || rows[at]?.key === NEW))) {
      // Handles and host labels hold no spaces, so Space ticks the row.
      if (!rows.length) return
      e.preventDefault()
      pick(at)
    }
  }

  const ticked = value.length
  const count = !read.data
    ? read.error
      ? 'The agents could not be read: close this and try again.'
      : 'Loading the agents…'
    : `${q ? `${plural(agents.length, 'agent')} ${agents.length === 1 ? 'matches' : 'match'} “${q}”` : plural(agents.length, 'agent')}${read.data.next_cursor ? ', the first shown: type to narrow' : ''}${multiple ? `, ${ticked} ticked` : ''}`

  return (
    <div className={s.picker} data-testid="agent-picker">
      <label className={s.search}>
        <Search size={15} />
        <span className="sr-only">Search agents by handle or host</span>
        <input
          type="search"
          role="combobox"
          aria-expanded="true"
          aria-controls={`${id}-list`}
          aria-autocomplete="list"
          aria-activedescendant={rows.length ? optionId(at) : undefined}
          placeholder="Search by handle or host"
          value={text}
          onChange={(e) => (setText(e.target.value), setActive(0))}
          onKeyDown={onKey}
          autoCapitalize="none"
          autoComplete="off"
          spellCheck={false}
          data-testid="agent-picker-search"
        />
      </label>
      <ul ref={listRef} id={`${id}-list`} role="listbox" aria-label="Agents" aria-multiselectable={multiple || undefined} className={s.list}>
        {rows.map((r, i) => {
          const isNew = r.key === NEW
          const inWs = !isNew && isIn(r.agent!)
          const on = !isNew && value.includes(r.key)
          return (
            <li
              key={r.key}
              id={optionId(i)}
              role="option"
              aria-selected={on}
              aria-disabled={inWs || undefined}
              className={cx(s.row, on && s.on, i === at && s.active, inWs && s.off)}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => (setActive(i), pick(i))}
              data-testid="agent-picker-row"
              data-agent={isNew ? undefined : r.key}
              data-new={isNew || undefined}
            >
              <span className={cx(s.mark, multiple ? s.box : s.radio)} aria-hidden="true" />
              {isNew ? (
                <span className={s.plus} aria-hidden="true">
                  <Plus size={14} />
                </span>
              ) : (
                <Avatar handle={r.key} kind="agent" size={28} />
              )}
              <span className={s.text}>
                <b className={s.handle}>{isNew ? (text.trim() ? `A new agent named “${text.trim()}”…` : 'A new agent…') : r.key}</b>
                <span className={s.line}>{isNew ? 'enrol one: it joins with a code its host uses' : inWs ? `already in ${ws} · ${agentLine(r.agent!)}` : agentLine(r.agent!)}</span>
              </span>
            </li>
          )
        })}
      </ul>
      <div className={s.foot}>
        <span role="status" data-testid="agent-picker-count">
          {count}
        </span>
        <span className={s.keys} aria-hidden="true">
          <kbd>↑</kbd>
          <kbd>↓</kbd> move · <kbd>{multiple ? 'Space' : 'Enter'}</kbd> {multiple ? 'ticks' : 'chooses'}
        </span>
      </div>
    </div>
  )
}
