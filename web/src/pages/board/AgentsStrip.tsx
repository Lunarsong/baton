import { useState } from 'react'
import { Link } from 'react-router'
import type { BoardAgent } from '../../api/types'
import { Agent as AgentIcon, Chevron } from '../../icons'
import { claimsAgainst } from '../../lib/claims'
import { cx } from '../../lib/cx'
import { ago, plural } from '../../lib/format'
import { Dialog } from '../../ui/Dialog'
import { Avatar } from '../../ui/Who'
import s from './AgentsStrip.module.css'

/** Team's row for an agent (R102). */
export function teamRow(handle: string): string {
  return `/team#member-${encodeURIComponent(handle)}`
}

function full(a: BoardAgent): boolean {
  return claimsAgainst(a.claims, a.limit).full
}

/** One agent: its face, handle, claims against its limit and when it was last seen. */
function Chip({ a, now, wide }: { a: BoardAgent; now: number; wide?: boolean }) {
  const c = claimsAgainst(a.claims, a.limit)
  const seen = a.last_seen_at ? ago(a.last_seen_at, now) : ''
  return (
    <Link
      to={teamRow(a.actor)}
      className={cx(s.chip, wide && s.chipWide)}
      title={`${a.actor}${a.host_label ? ` on ${a.host_label}` : ''}: ${c.text}${seen ? `, last seen ${seen}` : ''}. Opens its row on Team`}
      data-testid="agent-chip"
      data-actor={a.actor}
    >
      <Avatar handle={a.actor} kind="agent" size={20} />
      <b>{a.actor}</b>
      <span className={s.sep} aria-hidden="true">
        ·
      </span>
      <span className={cx(c.full && s.full)} data-testid="agent-claims">
        {c.text.replace(' · at its limit', '')}
      </span>
      {seen && (
        <>
          <span className={s.sep} aria-hidden="true">
            ·
          </span>
          <span className={s.faint}>{seen}</span>
        </>
      )}
    </Link>
  )
}

/**
 * The Agents strip, above the lanes (BAT-D42): a chip per agent holding
 * claims, its claims against its limit and when it was last seen, each
 * opening its row on Team (R102). On a phone, one line, "4 agents · 5
 * claims · 1 at its limit", opening the list as a dialog.
 */
export function AgentsStrip({ agents, count, phone, now }: { agents: BoardAgent[]; count?: number; phone: boolean; now: number }) {
  const [open, setOpen] = useState(false)
  if (agents.length === 0) return null
  const total = Math.max(count ?? 0, agents.length)
  const claims = agents.reduce((n, a) => n + (a.claims === '999+' ? 1000 : Number(a.claims) || 0), 0)
  const atLimit = agents.filter(full).length
  const more = total - agents.length
  if (phone) {
    return (
      <>
        <button type="button" className={s.one} aria-haspopup="dialog" onClick={() => setOpen(true)} data-testid="agents-one">
          <AgentIcon size={14} />
          <span>
            {plural(total, 'agent')} · {claims > 999 ? '999+ claims' : plural(claims, 'claim')}
            {atLimit > 0 && (
              <>
                {' · '}
                <span className={s.full}>{atLimit} at {atLimit === 1 ? 'its' : 'their'} limit</span>
              </>
            )}
          </span>
          <Chevron size={14} className={s.chev} />
        </button>
        {open && (
          <Dialog title="Agents" onClose={() => setOpen(false)} testid="agents-dialog">
            <ul className={s.list}>
              {agents.map((a) => (
                <li key={a.actor}>
                  <Chip a={a} now={now} wide />
                </li>
              ))}
            </ul>
            {more > 0 && <p className={s.more}>{plural(more, 'more agent')} on Team</p>}
          </Dialog>
        )}
      </>
    )
  }
  return (
    <nav className={s.strip} aria-label="Agents" data-testid="agents-strip">
      <span className={s.head}>Agents</span>
      {agents.map((a) => (
        <Chip key={a.actor} a={a} now={now} />
      ))}
      {more > 0 && (
        <Link to="/team" className={s.moreLink}>
          {plural(more, 'more')}
        </Link>
      )}
    </nav>
  )
}
