// Inline SVG icons (no icon font, nothing fetched). Each is decorative: the
// text beside it says the same thing, so it is hidden from screen readers.
import type { ReactNode } from 'react'

interface IconProps {
  size?: number
  className?: string
}

function Svg({ size = 16, className, children }: IconProps & { children: ReactNode }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      className={className}
    >
      {children}
    </svg>
  )
}

/** Baton's mark: a baton, as the blend's brand square draws it. */
export const Logo = (p: IconProps) => (
  <Svg {...p}>
    <path d="M5 11l6.5-6.5" strokeWidth="2.2" />
    <circle cx="4.6" cy="11.4" r="1.5" fill="currentColor" stroke="none" />
  </Svg>
)

export const Star = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 2.2l1.8 3.6 4 .6-2.9 2.8.7 4L8 11.3l-3.6 1.9.7-4L2.2 6.4l4-.6z" />
  </Svg>
)

/** Import: an arrow up out of a tray (docs.html's i-upload). */
export const Upload = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 10.5V3M5 6l3-3 3 3" />
    <path d="M3 10.5v2h10v-2" />
  </Svg>
)
export const Plus = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 3v10M3 8h10" />
  </Svg>
)

export const Close = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4 4l8 8M12 4l-8 8" />
  </Svg>
)

export const Copy = (p: IconProps) => (
  <Svg {...p}>
    <rect x="5" y="5" width="8" height="9" rx="1.5" />
    <path d="M3 11V3.5A1.5 1.5 0 0 1 4.5 2H10" />
  </Svg>
)

export const Check = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3 8.5l3 3 7-7" />
  </Svg>
)

export const Warning = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 2l6.5 11.5h-13z" />
    <path d="M8 6.5v3M8 11.5v.01" />
  </Svg>
)

export const Info = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="8" cy="8" r="6" />
    <path d="M8 7.5v3.5M8 5v.01" />
  </Svg>
)

export const Board = (p: IconProps) => (
  <Svg {...p}>
    <rect x="2" y="2.5" width="3.5" height="11" rx="1" />
    <rect x="6.5" y="2.5" width="3.5" height="7" rx="1" />
    <rect x="11" y="2.5" width="3" height="9" rx="1" />
  </Svg>
)

export const Help = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="8" cy="8" r="6" />
    <path d="M6.3 6.2a1.8 1.8 0 1 1 2.4 1.7c-.5.2-.7.6-.7 1.1v.3M8 11.5v.01" />
  </Svg>
)

export const User = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="8" cy="5.5" r="2.5" />
    <path d="M3 13.5c.8-2.5 2.7-3.5 5-3.5s4.2 1 5 3.5" />
  </Svg>
)

export const Agent = (p: IconProps) => (
  <Svg {...p}>
    <rect x="3" y="5" width="10" height="8" rx="2" />
    <path d="M8 2.5V5M6 9h.01M10 9h.01" />
  </Svg>
)

export const Host = (p: IconProps) => (
  <Svg {...p}>
    <rect x="2" y="3" width="12" height="8" rx="1.2" />
    <path d="M5.5 14h5M8 11v3" />
  </Svg>
)

export const Key = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="5" cy="10" r="2.8" />
    <path d="M7 8l6-6M11 4l1.5 1.5M9.5 5.5L11 7" />
  </Svg>
)

export const Lanes = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2 4.5h12M2 8h12M2 11.5h12" />
  </Svg>
)

export const Grip = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6 4h.01M10 4h.01M6 8h.01M10 8h.01M6 12h.01M10 12h.01" strokeWidth="2.2" />
  </Svg>
)

export const ArrowRight = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3 8h10M9 4l4 4-4 4" />
  </Svg>
)

/** Opening something whole, on its own page: an arrow out of its box (the in-place ticket's key; report F2). */
export const OpenFull = (p: IconProps) => (
  <Svg {...p}>
    <path d="M9.5 2.5h4v4M13.5 2.5L8 8M12 9.5v3a1 1 0 0 1-1 1H3.5a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h3" />
  </Svg>
)

/** A link that opens in a new tab: an arrow out of its box (the blend's ↗, i-open), beside the link's words. */
export const OpenNew = (p: IconProps) => (
  <Svg {...p}>
    <path d="M9 2.5h4.5V7M13.5 2.5L7.5 8.5" />
    <path d="M11.5 9.5v3a1 1 0 0 1-1 1h-7a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1h3" />
  </Svg>
)

/** Moving between columns: arrows both ways (a card's Move, never "open"). */
export const ArrowLeftRight = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 5.5h11M10.5 2.5l3 3-3 3M13.5 10.5h-11M5.5 7.5l-3 3 3 3" />
  </Svg>
)

/** A search field's magnifier. */
export const Search = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="7" cy="7" r="4.5" />
    <path d="M10.5 10.5l3 3" />
  </Svg>
)

/** A disclosure's chevron: pointing right, turned down when open (ui/Disclosure). */
export const Chevron = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6 3.5l4.5 4.5L6 12.5" />
  </Svg>
)

/** A chevron pointing down: a button that opens a menu or a list (Move, the account menu). */
export const ChevronDown = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4 6l4 4 4-4" />
  </Svg>
)

/** A question entry: a speech bubble with a question mark (the blend's ticket). */
export const Question = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 4A1.5 1.5 0 0 1 4 2.5h8A1.5 1.5 0 0 1 13.5 4v6a1.5 1.5 0 0 1-1.5 1.5H7L4 14v-2.5A1.5 1.5 0 0 1 2.5 10z" />
    <path d="M6.7 5.6a1.4 1.4 0 0 1 2.7.5c0 .9-1.4 1-1.4 1.9M8 9.4v.01" />
  </Svg>
)

/** A note entry: a page. */
export const Note = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4 2.5h5.5L12 5v8.5H4z" />
    <path d="M6 8h4M6 10.5h2.5" />
  </Svg>
)

/** A finding: a flag. */
export const Flag = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3.5 14V2.5M3.5 3h8l-1.5 3 1.5 3h-8" />
  </Svg>
)

/** An answer or a reply: an arrow turning back. */
export const Reply = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6.5 4L2.5 8l4 4" />
    <path d="M2.5 8h7a4 4 0 0 1 4 4v1" />
  </Svg>
)

/** Evidence: a shield with a tick. */
export const Shield = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 2l5 2v4c0 3-2.2 5-5 6-2.8-1-5-3-5-6V4z" />
    <path d="M5.8 8.2l1.6 1.6 3-3.2" />
  </Svg>
)

/** A hand-off: an arrow up to a bar. */
export const Handoff = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 8h8.5M8 5l3 3-3 3M13.5 3v10" />
  </Svg>
)

/** A holder's progress note: a line rising to an arrow (ticket-3.html's i-progress). */
export const Progress = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 12.5l3.5-4 3 2.5 4.5-6" />
    <path d="M10.5 5h3v3" />
  </Svg>
)

/** A status entry: a pulse line. */
export const Pulse = (p: IconProps) => (
  <Svg {...p}>
    <path d="M1.5 8.5h3l1.5-4 3 7 1.5-3h4" />
  </Svg>
)

export const Clock = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="8" cy="8" r="6" />
    <path d="M8 4.5V8l2.5 1.5" />
  </Svg>
)

/** A decision: a path that forks. */
export const Fork = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 14V9L4 4.5M8 9l4-4.5M4 4.5h2.5M4 4.5V7M12 4.5H9.5M12 4.5V7" />
  </Svg>
)

/** Not moved (R106): an arrow that has not left its dot, as ticket-2d.html draws it. */
export const Behind = (p: IconProps) => (
  <Svg {...p}>
    <path d="M9.5 4.5L13 8l-3.5 3.5M13 8H7" />
    <circle cx="3.5" cy="8" r="1.5" />
  </Svg>
)

/** Waiting: two bars, as a paused thing is drawn. */
export const Pause = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6 4v8M10 4v8" />
  </Svg>
)

/** A comment: a speech bubble with two lines (design-docs pages' i-comment). */
export const Comment = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 4A1.5 1.5 0 0 1 4 2.5h8A1.5 1.5 0 0 1 13.5 4v6a1.5 1.5 0 0 1-1.5 1.5H7L4 14v-2.5A1.5 1.5 0 0 1 2.5 10z" />
    <path d="M5.5 6h5M5.5 8.5h3" />
  </Svg>
)

/** A document: a page with its corner folded and two lines (design-docs pages' i-doc). */
export const DocMark = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4 2.5h5.5l3 3v8H4z" />
    <path d="M9.5 2.5v3h3M6 8.5h4.5M6 11h3" />
  </Svg>
)

/** An arc: a start, a dotted way and a flag at its end (docs/design/arcs's i-arc). */
export const ArcMark = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="3" cy="13" r="1.6" />
    <path d="M6 13h1M8.75 13h1" />
    <path d="M11.5 14.2V1.8" />
    <path d="M11.5 2.2l3.6 2.4-3.6 2.4z" fill="currentColor" />
  </Svg>
)

/** Uphill: the ball before the top (docs/design/arcs's i-uphill). */
export const Uphill = (p: IconProps) => (
  <Svg {...p}>
    <path d="M1.5 14C4 14 5.2 7.5 8 7.5S12 14 14.5 14" />
    <circle cx="4.3" cy="8.6" r="1.9" fill="currentColor" stroke="none" />
  </Svg>
)

/** Downhill: the ball past the top (docs/design/arcs's i-downhill). */
export const Downhill = (p: IconProps) => (
  <Svg {...p}>
    <path d="M1.5 14C4 14 5.2 7.5 8 7.5S12 14 14.5 14" />
    <circle cx="11.7" cy="8.6" r="1.9" fill="currentColor" stroke="none" />
  </Svg>
)

/** A date: a calendar page (docs/design/arcs's i-calendar). */
export const Calendar = (p: IconProps) => (
  <Svg {...p}>
    <rect x="2.5" y="3.5" width="11" height="10" rx="1.5" />
    <path d="M2.5 6.5h11M5.5 2v3M10.5 2v3" />
  </Svg>
)

/** An idle holder: an hourglass (board-3.html's i-idle). */
export const Idle = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4.5 2.5h7M4.5 13.5h7M5 2.5c0 3 6 3.5 6 5.5s-6 2.5-6 5.5M11 2.5c0 3-6 3.5-6 5.5s6 2.5 6 5.5" />
  </Svg>
)

/** Stranded work: a ring with a mark of note (board-3.html's i-strand). */
export const Strand = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="8" cy="8" r="5.5" />
    <path d="M8 5v3.5M8 11v.01" />
  </Svg>
)

/** A claim: a bookmark (ticket-3.html's i-claim), on the claim line and its Claim. */
export const Claim = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4.5 2.5h7v11L8 10.8l-3.5 2.7z" />
  </Svg>
)

/** Unheld work: a bookmark struck through (board-3.html's i-unclaim). */
export const Unclaim = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4.5 5v8.5L8 10.8l3.5 2.7V2.5H7" />
    <path d="M2.5 2.5l11 11" />
  </Svg>
)

/** The bell: notifications (bell-3.html's i-bell). */
export const Bell = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4 11V7.5a4 4 0 0 1 8 0V11l1.5 1.5h-11z" />
    <path d="M6.5 14h3" />
  </Svg>
)

/** Undo: an arrow that turns back, as the blend's Send bar draws it. */
export const Undo = (p: IconProps) => (
  <Svg {...p}>
    <path d="M5.5 3.5l-3 3 3 3" />
    <path d="M2.5 6.5h7a3.5 3.5 0 0 1 0 7H7" />
  </Svg>
)

/** History: a clock with an arrow turning back, as the blend's document head draws it. */
export const History = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.6 8a5.4 5.4 0 1 0 1.6-3.8" />
    <path d="M2.5 2.4v2.9h2.9" />
    <path d="M8 5.2v3l2 1.4" />
  </Svg>
)

export const Pencil = (p: IconProps) => (
  <Svg {...p}>
    <path d="M10.5 2.5l3 3L6 13H3v-3z" />
  </Svg>
)

export const Dots = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3.5 8h.01M8 8h.01M12.5 8h.01" strokeWidth="2.4" />
  </Svg>
)

/** Up and down: a choice that opens a list (the workspace switcher). */
export const UpDown = (p: IconProps) => (
  <Svg {...p}>
    <path d="M5 6l3-3 3 3M5 10l3 3 3-3" />
  </Svg>
)

/** Four squares: every workspace at once. */
export const Grid = (p: IconProps) => (
  <Svg {...p}>
    <rect x="2.5" y="2.5" width="4.5" height="4.5" rx="1" />
    <rect x="9" y="2.5" width="4.5" height="4.5" rx="1" />
    <rect x="2.5" y="9" width="4.5" height="4.5" rx="1" />
    <rect x="9" y="9" width="4.5" height="4.5" rx="1" />
  </Svg>
)

export const Filter = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 3.5h11L9.5 8.5v4l-3 1v-5z" />
  </Svg>
)

/** A padlock: what only some may do, and where (Team's foot note). */
export const Lock = (p: IconProps) => (
  <Svg {...p}>
    <rect x="3" y="7" width="10" height="7" rx="1.5" />
    <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
  </Svg>
)

/** The shape of each state category, so a column's kind never rests on colour. */
export function CategoryShape({ category, size = 12 }: { category: string; size?: number }) {
  const common = { width: size, height: size, viewBox: '0 0 12 12', 'aria-hidden': true, focusable: false } as const
  switch (category) {
    case 'backlog':
      return (
        <svg {...common}>
          <circle cx="6" cy="6" r="4.5" fill="none" stroke="var(--cat-backlog)" strokeWidth="1.6" strokeDasharray="2 1.6" />
        </svg>
      )
    case 'ready':
      return (
        <svg {...common}>
          <circle cx="6" cy="6" r="4.5" fill="none" stroke="var(--cat-ready)" strokeWidth="1.6" />
        </svg>
      )
    case 'active':
      return (
        <svg {...common}>
          <circle cx="6" cy="6" r="4.5" fill="none" stroke="var(--cat-active)" strokeWidth="1.6" />
          <path d="M6 1.5A4.5 4.5 0 0 1 6 10.5z" fill="var(--cat-active)" />
        </svg>
      )
    case 'review':
      return (
        <svg {...common}>
          <path d="M6 1.2l4.8 4.8L6 10.8 1.2 6z" fill="none" stroke="var(--cat-review)" strokeWidth="1.6" />
          <path d="M6 3.8L8.2 6 6 8.2 3.8 6z" fill="var(--cat-review)" />
        </svg>
      )
    case 'done':
      return (
        <svg {...common}>
          <circle cx="6" cy="6" r="5" fill="var(--cat-done)" />
          <path d="M3.6 6.2l1.6 1.6 3.2-3.4" fill="none" stroke="var(--surface)" strokeWidth="1.6" strokeLinecap="round" />
        </svg>
      )
    default:
      return (
        <svg {...common}>
          <circle cx="6" cy="6" r="4.5" fill="none" stroke="var(--cat-closed)" strokeWidth="1.6" />
          <path d="M3 9L9 3" stroke="var(--cat-closed)" strokeWidth="1.6" />
        </svg>
      )
  }
}

/** The shape of a priority: bars that fill with urgency. */
export function PriorityShape({ priority, size = 12 }: { priority: string; size?: number }) {
  const level = { urgent: 4, high: 3, normal: 2, low: 1 }[priority] ?? 0
  return (
    <svg width={size} height={size} viewBox="0 0 12 12" aria-hidden="true" focusable="false">
      {[0, 1, 2, 3].map((i) => (
        <rect
          key={i}
          x={1 + i * 2.7}
          y={9 - i * 2.4}
          width="2"
          height={2 + i * 2.4}
          rx="0.5"
          fill={i < level ? (level === 4 ? 'var(--danger)' : 'currentColor') : 'var(--border-strong)'}
        />
      ))}
    </svg>
  )
}

// The markdown editor's toolbar (slice 2b follow-up, section 6).

export const Bold = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4.5 2.5h4.25a2.75 2.75 0 0 1 0 5.5H4.5zM4.5 8h5a2.75 2.75 0 0 1 0 5.5h-5z" strokeWidth="1.9" />
  </Svg>
)

export const Italic = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6.5 2.5h6M3.5 13.5h6M9.75 2.5l-3.5 11" />
  </Svg>
)

export const Heading = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3 2.5v11M11 2.5v11M3 8h8" />
  </Svg>
)

export const ListBullet = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6.5 4h7M6.5 8h7M6.5 12h7" />
    <path d="M2.75 4h.01M2.75 8h.01M2.75 12h.01" strokeWidth="2.4" />
  </Svg>
)

export const ListNumber = (p: IconProps) => (
  <Svg {...p}>
    <path d="M7 4h6.5M7 8h6.5M7 12h6.5" />
    <path d="M2.2 2.8l1.1-.6v3.6M2.1 9.2c.3-.6 2-.8 2 .3 0 .8-1.9 1.6-2 2.6h2.1" strokeWidth="1.2" />
  </Svg>
)

export const ListTask = (p: IconProps) => (
  <Svg {...p}>
    <rect x="1.75" y="2.25" width="4" height="4" rx="0.8" strokeWidth="1.3" />
    <path d="M2.4 11.6l1.1 1.1 2.1-2.4" strokeWidth="1.3" />
    <path d="M8 4.25h5.5M8 11.75h5.5" />
  </Svg>
)

export const LinkIcon = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6.75 9.25a2.75 2.75 0 0 0 3.9.1l2.1-2.1a2.75 2.75 0 0 0-3.9-3.9l-.9.9" />
    <path d="M9.25 6.75a2.75 2.75 0 0 0-3.9-.1l-2.1 2.1a2.75 2.75 0 0 0 3.9 3.9l.9-.9" />
  </Svg>
)

export const Code = (p: IconProps) => (
  <Svg {...p}>
    <path d="M5.5 4.5L2 8l3.5 3.5M10.5 4.5L14 8l-3.5 3.5" />
  </Svg>
)

export const CodeBlock = (p: IconProps) => (
  <Svg {...p}>
    <rect x="1.75" y="2.25" width="12.5" height="11.5" rx="1.5" />
    <path d="M6 6.25L4.25 8 6 9.75M10 6.25L11.75 8 10 9.75" strokeWidth="1.3" />
  </Svg>
)

export const Quote = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3 3v10" strokeWidth="2" />
    <path d="M6.5 5h7M6.5 8h7M6.5 11h4.5" />
  </Svg>
)

// Slice 2c's marks, as the blend's sprite draws them.

/** The Dashboard: an inbox tray, the count's own control below 1,100 pixels. */
export const Inbox = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 9.5L4.2 3.5h7.6l1.7 6v3a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1z" />
    <path d="M2.5 9.5h3l1 1.5h3l1-1.5h3" />
  </Svg>
)

/** Check: what to look over. */
export const Eye = (p: IconProps) => (
  <Svg {...p}>
    <path d="M1.8 8S4 3.8 8 3.8 14.2 8 14.2 8 12 12.2 8 12.2 1.8 8 1.8 8z" />
    <circle cx="8" cy="8" r="2" />
  </Svg>
)

/** Unblock: an open lock. */
export const Unlock = (p: IconProps) => (
  <Svg {...p}>
    <rect x="3" y="7" width="10" height="7" rx="1.5" />
    <path d="M5.5 7V5a2.5 2.5 0 0 1 4.8-1" />
  </Svg>
)

/** A mock-up to look at: a page's frame. */
export const Layout = (p: IconProps) => (
  <Svg {...p}>
    <rect x="2" y="2.5" width="12" height="11" rx="1.5" />
    <path d="M2 5.5h12M6.5 5.5v8" />
  </Svg>
)

/** A pull request. */
export const PullRequest = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="4.5" cy="3.5" r="1.5" />
    <circle cx="4.5" cy="12.5" r="1.5" />
    <circle cx="11.5" cy="12.5" r="1.5" />
    <path d="M4.5 5v6M11.5 11V6.5a2 2 0 0 0-2-2H7.5M9 3l-1.5 1.5L9 6" />
  </Svg>
)

/** A ticket's parent. */
export const Parent = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4 2.5v6.5a2 2 0 0 0 2 2h7.5" />
    <path d="M10.5 8.5l3 2.5-3 2.5" />
  </Svg>
)

/** Items: a list with its boxes. */
export const Items = (p: IconProps) => (
  <Svg {...p}>
    <path d="M6.5 4.5h7M6.5 8h7M6.5 11.5h7" />
    <path d="M2.5 4.2l.9.9 1.6-1.7M2.5 7.7l.9.9 1.6-1.7" />
    <rect x="2.6" y="10.6" width="2.2" height="2.2" rx=".5" />
  </Svg>
)

/** Swapping two things: a move between. */
export const Swap = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 5.5h10M10 3l2.5 2.5L10 8M13.5 10.5h-10M6 8l-2.5 2.5L6 13" />
  </Svg>
)

/** Up: "2 new" above the list. */
export const ChevronUp = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3.5 10l4.5-4.5 4.5 4.5" />
  </Svg>
)

/** A picture: the editor's Image button, a picture's tile. */
export const ImageIcon = (p: IconProps) => (
  <Svg {...p}>
    <rect x="2.5" y="3" width="11" height="10" rx="1.5" />
    <circle cx="6" cy="6.5" r="1.2" />
    <path d="M3 12l3.5-3.5 2.5 2.5 1.5-1.5 2.5 2.5" />
  </Svg>
)

/** A file: a text file's or other file's tile. */
export const FileIcon = (p: IconProps) => (
  <Svg {...p}>
    <path d="M4 2.5h5.5l3 3v8H4z" />
    <path d="M9.5 2.5v3h3" />
  </Svg>
)

/** Attachments: the gallery's heading. */
export const Clip = (p: IconProps) => (
  <Svg {...p}>
    <path d="M11.5 6.5l-4.6 4.6a1.6 1.6 0 0 1-2.3-2.3l5.1-5.1a2.9 2.9 0 0 1 4.1 4.1l-5.3 5.3a4.2 4.2 0 0 1-5.9-5.9L7 2.8" />
  </Svg>
)

/** An archive: a zip's or gzip's tile. */
export const Archive = (p: IconProps) => (
  <Svg {...p}>
    <rect x="2.5" y="3" width="11" height="3" rx="1" />
    <path d="M3.5 6v6.5a1 1 0 0 0 1 1h7a1 1 0 0 0 1-1V6M6.5 8.5h3" />
  </Svg>
)

/** Refused: a file of a type or size that cannot be attached. */
export const Ban = (p: IconProps) => (
  <Svg {...p}>
    <circle cx="8" cy="8" r="5.5" />
    <path d="M4.2 11.8l7.6-7.6" />
  </Svg>
)

/** Back, and the previous picture. */
export const ChevronLeft = (p: IconProps) => (
  <Svg {...p}>
    <path d="M10 3.5L5.5 8l4.5 4.5" />
  </Svg>
)

/** Remove. */
export const Trash = (p: IconProps) => (
  <Svg {...p}>
    <path d="M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.6 8.2a1 1 0 0 0 1 .8h3.8a1 1 0 0 0 1-.8l.6-8.2" />
  </Svg>
)

/** Scan: the lint over what is stored. */
export const Scan = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2.5 5.5v-2h2M11.5 3.5h2v2M13.5 10.5v2h-2M4.5 12.5h-2v-2M4.5 8h7" />
  </Svg>
)

/** Redact: a redaction's marker. */
export const Eraser = (p: IconProps) => (
  <Svg {...p}>
    <path d="M9.5 3l4 4-6 6H4l-1.5-1.5a1 1 0 0 1 0-1.4z" />
    <path d="M6.5 6l4 4M7.5 13h6" />
  </Svg>
)

/** Actual size. */
export const Expand = (p: IconProps) => (
  <Svg {...p}>
    <path d="M9.5 2.5h4v4M13.5 2.5L9.2 6.8M6.5 13.5h-4v-4M2.5 13.5l4.3-4.3" />
  </Svg>
)

/** The workflow: one state leading on to the next (the board's way to the editor on a phone, R183). */
export const Workflow = (p: IconProps) => (
  <Svg {...p}>
    <rect x="1.75" y="1.75" width="5.5" height="5.5" rx="1.25" />
    <rect x="8.75" y="8.75" width="5.5" height="5.5" rx="1.25" />
    <path d="M4.5 7.25v2.5a1.5 1.5 0 0 0 1.5 1.5h2.75" />
  </Svg>
)

/** An interactive page (R400): a window with a play mark. */
export const PageIcon = (p: IconProps) => (
  <Svg {...p}>
    <rect x="1.5" y="2.5" width="13" height="11" rx="2" />
    <path d="M1.5 5.5h13" />
    <path d="M6.5 8l3 1.8-3 1.8z" fill="currentColor" />
  </Svg>
)

/** Open full screen: four corners. */
export const FullScreen = (p: IconProps) => (
  <Svg {...p}>
    <path d="M2 6V2h4M14 6V2h-4M2 10v4h4M14 10v4h-4" />
  </Svg>
)

/** Download: an arrow down to a line. */
export const Download = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 2v8M4.5 7L8 10.5 11.5 7M2.5 13.5h11" />
  </Svg>
)

/** A sandbox: a plain shield. */
export const Sandbox = (p: IconProps) => (
  <Svg {...p}>
    <path d="M8 1.5l5.5 2v4.2c0 3.3-2.3 5.6-5.5 6.8-3.2-1.2-5.5-3.5-5.5-6.8V3.5z" />
  </Svg>
)
