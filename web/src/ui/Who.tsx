import type { ReactNode } from 'react'
import { agentTag } from '../lib/claims'
import { cx } from '../lib/cx'
import s from './Who.module.css'

export type WhoKind = 'human' | 'agent' | 'system' | undefined

/** A face's size in pixels, as the blend draws them (look step plan, section 3). */
export type AvatarSize = 20 | 24 | 28 | 32 | 40

/**
 * A handle's mark: its first letter, and the first digit of a number it
 * ends with, so impl-1 and impl-2 differ ("I1", "I2"); "lead" is "L".
 */
export function initials(handle: string): string {
  const h = handle.trim()
  if (!h) return '?'
  const digits = h.match(/(\d+)$/)?.[1]
  return `${h[0].toUpperCase()}${digits ? digits[0] : ''}`
}

/**
 * A member's face (the blend's .av): a person is a circle in --person-bg
 * with their initial; an agent is a squircle, a rounded square at the
 * blend's radius for its size, in the --agent-* tokens with the bot badge
 * at its corner, so who is an agent shows without a word. Shape, badge and
 * tone each say it on their own, and none is the only sign: a name is
 * always beside it (Who), and the agent's tag says it in words. pending
 * draws one not yet joined, a person invited or an agent asking to join: a
 * dashed outline, no fill and no badge. size is 20, 24, 28, 32 or 40
 * pixels.
 */
export function Avatar({ handle, kind, size = 20, pending, className }: { handle: string; kind?: WhoKind; size?: AvatarSize; pending?: boolean; className?: string }) {
  const agent = kind === 'agent'
  return (
    <span className={cx(s.av, agent && s.agent, s[`s${size}`], pending && s.pending, className)} aria-hidden="true" data-pending={pending || undefined} data-size={size}>
      {initials(handle)}
      {agent && !pending && (
        <svg className={s.badge} viewBox="0 0 16 16" focusable="false" data-badge="agent">
          <rect x="3" y="5" width="10" height="8" rx="2" />
          <path d="M8 2.5V5M6 9h.01M10 9h.01" />
        </svg>
      )}
    </span>
  )
}

/**
 * "Agent", in words, beside an agent's name (the blend's .agent-tag). The
 * same quiet tag carries another word where team.html draws one in it, as
 * a person's "operator".
 */
export function AgentTag({ className, children = 'Agent', testid }: { className?: string; children?: ReactNode; testid?: string }) {
  return (
    <span className={cx(s.tag, className)} data-testid={testid}>
      {children}
    </span>
  )
}

/**
 * A member as a line names them (the blend's .who): the face, the handle
 * at 650, and the Agent tag for an agent, which names its responsible
 * humans when runBy gives them ("pat’s agent", R367). quiet draws it muted
 * at 13 (a card's assignees); strong at 14 in the text colour (an entry's
 * author).
 */
export function Who({ handle, kind, tag = true, tone = 'text', size, className, title, runBy }: { handle: string; kind?: WhoKind; tag?: boolean; tone?: 'text' | 'quiet' | 'strong'; size?: AvatarSize; className?: string; title?: string; runBy?: readonly string[] | null }) {
  return (
    <span className={cx(s.who, tone === 'quiet' && s.quiet, tone === 'strong' && s.strong, className)} title={title} data-handle={handle}>
      <Avatar handle={handle} kind={kind} size={size} />
      <span className={s.name}>{handle}</span>
      {tag && kind === 'agent' && <AgentTag>{agentTag(runBy)}</AgentTag>}
      {/* Without the tag, the face alone marks an agent for the eye; a screen reader still hears it. */}
      {!tag && kind === 'agent' && <span className="sr-only"> (agent)</span>}
    </span>
  )
}
