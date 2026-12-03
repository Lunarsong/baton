import { Children, Fragment, isValidElement, useEffect, type CSSProperties, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import { useSession } from '../session'
import { Count as KitCount } from '../ui/Count'
import { Skeleton } from '../ui/Skeleton'
import { ArchivedChip, archivedTitle, useArchivedHere } from './Archived'
import { Crumbs, type Crumb } from './Crumbs'
import s from './Page.module.css'
import { setTitle } from '../lib/title'

export interface PageProps {
  /**
   * The page's name, its h1: "Board", "Team", or a detail page's own
   * item ("Which receipt layout?"). The workspace goes in sub, once.
   * Without one, the page draws its own heading in the shared frame.
   */
  title?: ReactNode
  /**
   * The h1's own size where the blend draws a page's title larger than the
   * page title's role: a decision's question (decision.html's .d-head h1),
   * Decide's title on a phone (decision-phone.html's .ptitle h1).
   */
  titleClassName?: string
  docTitle?: string
  /**
   * The page's actions: secondaries first, then at most one primary, last
   * (rulings R92 and R110: one primary per view, on the right, as dialog
   * footers put it). primaryLast checks a list.
   */
  actions?: ReactNode
  children?: ReactNode
  /** Full width, the board's frame (the blend's .page): 20 pixels above and 24 at the sides. */
  wide?: boolean
  /**
   * Team's frame: at most 1,180 pixels, as team.html draws it, so the
   * people and agents table keeps each row on one line (round 3, R3-01).
   */
  roomy?: boolean
  /**
   * The frame's width in pixels, gutters included, where the blend draws a
   * page narrower than its frame's 1,240 (decide.html and decision.html at
   * 1,000, account.html at 960).
   */
  width?: number
  /**
   * The page is loading: its own frame, title and sub with skeleton rows
   * under them in place of its body, so nothing jumps sideways or down when
   * it arrives (round 2, R2-08). The words say what loads, to screen readers.
   */
  loading?: string
  /** One muted line under the title: the workspace ("PA · Project A") or what the page is for. */
  sub?: ReactNode
  /** A detail page's way back, above its title: "PA › Board › PA-7". */
  crumbs?: Crumb[]
  /** A detail page's key and badges, one row under its title. */
  meta?: ReactNode
  testid?: string
  crumbsTestid?: string
  /** data-* attributes on the frame, as { state: 'open' }. */
  data?: Record<string, string | undefined>
  /**
   * An item's own page (a decision, a proposal, a request) or Team: on a
   * phone its actions take a row under the title, sub and meta, so the
   * title, often a sentence, keeps the full width (round 3, R3-05). A
   * title of more than 32 characters does the same by itself.
   */
  item?: boolean
  /** The actions sit level with the sub-line's foot, not the title's top (team.html's head). */
  actionsEnd?: boolean
}

/**
 * How a phone places a page's actions: beside a short page name, or in a
 * row under an item's title (round 3, R3-05). An action whose words run
 * past 32 characters takes the row too, so it never squeezes the name
 * beside it (Decide's "Approve in a batch · 1 request and 1 proposal").
 */
export function actionsPlace(actions: ReactNode, title: ReactNode, item?: boolean): 'row' | 'one' | undefined {
  if (!actions) return undefined
  const long = (typeof title === 'string' && title.length > 32) || wordsLength(actions) > 32
  return item || long || actionCount(actions) > 1 ? 'row' : 'one'
}

/** How many characters of words a node holds: its strings and numbers, its elements' children's. */
export function wordsLength(node: ReactNode): number {
  return Children.toArray(node).reduce<number>((n, c) => {
    if (typeof c === 'string' || typeof c === 'number') return n + String(c).length
    if (isValidElement(c)) return n + wordsLength((c.props as { children?: ReactNode }).children)
    return n
  }, 0)
}

/**
 * Whether a list of actions keeps the kit's order: at most one primary, and
 * it last. A list of elements, as Page's actions holds them; each one's
 * variant prop says what it is.
 */
export function primaryLast(actions: ReactNode): boolean {
  const variants = Children.toArray(actions)
    .filter(isValidElement)
    .map((el) => (el.props as { variant?: string }).variant)
  const primaries = variants.filter((v) => v === 'primary').length
  return primaries === 0 || (primaries === 1 && variants[variants.length - 1] === 'primary')
}

/** How many actions a list holds, a fragment's own counted one by one. */
export function actionCount(actions: ReactNode): number {
  return Children.toArray(actions)
    .filter(isValidElement)
    .reduce<number>((n, el) => n + (el.type === Fragment ? actionCount((el.props as { children?: ReactNode }).children) : 1), 0)
}

/**
 * Every page's frame (audit F12, round 1's one frame), the blend's
 * .page.narrow: at most 1,240 pixels, 24 above and 32 at the sides (16 on a
 * phone), centred; the heading row, its actions and the body. It sets the
 * tab's title.
 */
export function Page({ title, titleClassName, docTitle, actions, children, wide, roomy, width, loading, sub, crumbs, meta, testid, crumbsTestid, data, item, actionsEnd }: PageProps) {
  // In an archived workspace the title carries the Archived chip, after the
  // crumbs where the title is an item's own, and the tab's title says so (R397).
  const archived = useArchivedHere()
  const own = docTitle ?? (typeof title === 'string' ? title : '')
  const text = own && archivedTitle(own, archived)
  // A frame with no title of its own leaves the tab's title to its page.
  const names = title !== undefined || docTitle !== undefined
  useEffect(() => {
    if (names) setTitle(text ? `${text} · Baton` : 'Baton')
  }, [text, names])
  const dataAttrs = Object.fromEntries(Object.entries(data ?? {}).map(([k, v]) => [`data-${k}`, v]))
  const head = title !== undefined && (
    <div className={cx(s.head, actionsEnd && s.headEnd)} data-actions={actionsPlace(actions, title, item)}>
      <div className={s.titles}>
        <h1 className={cx(s.title, titleClassName)}>
          {title}
          {archived && !crumbs && <ArchivedChip />}
        </h1>
        {sub && (
          <div className={s.sub} data-testid="page-sub">
            {sub}
          </div>
        )}
        {meta && <div className={s.meta}>{meta}</div>}
      </div>
      {actions && <div className={s.actions}>{actions}</div>}
    </div>
  )
  return (
    <div className={cx(s.page, wide && s.wide, roomy && s.roomy)} style={width ? ({ '--page-w': `${width}px` } as CSSProperties) : undefined} data-page-frame={wide ? undefined : ''} data-testid={testid} {...dataAttrs}>
      {crumbs && <Crumbs items={crumbs} testid={crumbsTestid} tail={archived && <ArchivedChip />} />}
      {head}
      {loading !== undefined ? <Skeleton kind="rows" what={loading} /> : children}
    </div>
  )
}

/** A quiet count beside a section's title: the kit's Count. */
export function Count({ n, testid }: { n: number | string; testid?: string }) {
  return <KitCount n={n} testid={testid} />
}

/**
 * A titled block within a page; count is a quiet chip after the title. A
 * count of null is not known yet, or could not be read: it is drawn "–",
 * as the kit's tabs and chips draw one, never a 0 that claims there is
 * nothing (audit F01; round 3, R3-37).
 */
export function Section({ title, children, actions, count: given, countTestid, sub }: { title: ReactNode; children: ReactNode; actions?: ReactNode; count?: number | string | null; countTestid?: string; sub?: ReactNode }) {
  const count = given === null ? '–' : given
  return (
    <section className={s.section}>
      <div className={s.sectionHead}>
        <h2 className={s.sectionTitle} aria-label={typeof title === 'string' && count !== undefined ? `${title}, ${count}` : undefined}>
          {/* "Entries, 217" to a screen reader, never "Entries217" (round 2,
              R2-26): a title in words is named with its count after a
              comma; a hidden comma beside the words would be a box of its
              own, heard after a space. */}
          {title}
          {typeof title !== 'string' && count !== undefined && <span className="sr-only">, </span>}
          {count !== undefined && <Count n={count} testid={countTestid} />}
        </h2>
        {actions}
      </div>
      {sub && <p className={s.sectionSub}>{sub}</p>}
      {children}
    </section>
  )
}

/**
 * A workspace as a page's sub-line names it, once: "PA · Project A" (the
 * page's h1 is the page's own name: Board, Config, Team).
 */
export function useWorkspaceLabel(ws: string | undefined): string {
  const { membership } = useSession()
  if (!ws) return ''
  const name = membership(ws)?.name
  return name ? `${ws} · ${name}` : ws
}
