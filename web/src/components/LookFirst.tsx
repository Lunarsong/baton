// Links (R467; slice 2c plan, section 6; ruling 33; R127, R133;
// decision-2c.html): what the asker wants seen, below the options, never
// folded, and kept once the decision is answered; a link the context
// already names is not repeated unless it has a picture or says why to look
// at it (the host passes the rest as items). Each
// look is a quiet tile: its kind, its label, why to look at it, and the
// host it opens on, parsed from its address, with where that host opens;
// the whole tile is its link. On a phone each is a compact row, the icon
// telling its kind, its host and "local only" for a host on the computer
// that runs it, so the first option's words stay on the first
// screen. A card the budget cut says how many more there are to look at,
// and links the decision's page. Nothing is answered from a look.
// A look with a picture (slice 4; ruling 38) shows its thumbnail, 96 × 60
// on a desktop, where the kind's icon is: the picture opens the viewer, and
// the label the live page. On a phone, where the picture takes the icon's
// place, the kind in words starts the host's line.
import { Link } from 'react-router'
import type { DecisionLook } from '../api/types'
import { Layout as LayoutIcon, OpenNew, PullRequest } from '../icons'
import { LINK_REL } from '../lib/markdown'
import { LOOK_KIND, lookCounts, lookWhere } from '../lib/looks'
import { Thumbnail, type Picture } from '../ui/Thumbnail'
import s from './LookFirst.module.css'

const ICON: Record<DecisionLook['kind'], typeof LayoutIcon> = { design: LayoutIcon, page: LayoutIcon, pull_request: PullRequest }

export function LookFirst({
  looks,
  omitted = 0,
  decisionKey,
  onPage,
  level = 3,
  pictures,
  onPicture,
  items,
}: {
  looks: readonly DecisionLook[] | null | undefined
  /** The looks to show, each with its index among looks: the ones the context does not name (R467). */
  items?: readonly { look: DecisionLook; i: number }[]
  omitted?: number
  decisionKey: string
  onPage?: boolean
  level?: 2 | 3 | 4
  /** Each look's picture, by its index, from the read's refs. */
  pictures?: readonly (Picture | undefined)[]
  /** Opens the viewer at look i's picture. */
  onPicture?: (i: number) => void
}) {
  const list = items ?? (looks ?? []).map((look, i) => ({ look, i }))
  if (list.length === 0 && omitted === 0) return null
  const id = `look-${decisionKey}`
  const H = `h${level}` as 'h2' | 'h3' | 'h4'
  return (
    <section className={s.look} aria-labelledby={id} data-testid="look-first">
      <H className={s.head} id={id}>
        Links <span className={s.n}>{lookCounts(list.map((x) => x.look))}</span>
      </H>
      <ul className={s.tiles}>
        {list.map(({ look: l, i }) => {
          const w = lookWhere(l)
          const Icon = ICON[l.kind] ?? LayoutIcon
          const kind = LOOK_KIND[l.kind]?.one ?? 'Link'
          return (
            <li key={i} className={s.tile} data-testid="look" data-kind={l.kind}>
              {pictures?.[i] ? (
                <Thumbnail picture={{ ...pictures[i]!, caption: undefined }} size="sm" className={s.pic} label={`Open the picture of ${l.label}`} onOpen={() => onPicture?.(i)} testId="look-picture" />
              ) : (
                <span className={s.icon} aria-hidden="true">
                  <Icon size={20} />
                </span>
              )}
              <span className={s.text}>
                <span className={s.kind}>{kind}</span>
                <a className={s.title} href={l.url} target="_blank" rel={LINK_REL} title={l.url} data-testid="look-link">
                  <span className={s.label}>{l.label}</span>
                  <OpenNew size={14} />
                  <span className="sr-only"> ({kind.toLowerCase()}{w ? ` on ${w.host}${w.note ? `, ${w.note}` : ''}` : ''}; opens in a new tab)</span>
                </a>
                {l.why && (
                  <span className={s.why} data-testid="look-why">
                    {l.why}
                  </span>
                )}
                {w && (
                  <span className={s.where} aria-hidden="true" data-testid="look-host">
                    {pictures?.[i] && <span className={s.whereKind}>{kind}</span>}
                    <span className={s.host}>{w.host}</span>
                    {w.note && <span className={s.long}>{w.note}</span>}
                    {w.kind !== 'public' && <span className={s.short}>{w.kind === 'loopback' ? 'local only' : 'local network only'}</span>}
                  </span>
                )}
              </span>
            </li>
          )
        })}
      </ul>
      {omitted > 0 && (
        <p className={s.more} data-testid="looks-omitted">
          {omitted === 1 ? '1 more to look at' : `${omitted} more to look at`}
          {!onPage && (
            <>
              {' '}
              on <Link to={`/d/${decisionKey}`}>the decision’s page</Link>
            </>
          )}
        </p>
      )}
    </section>
  )
}

/**
 * An option's own look, "See A ↗", under the option and outside what
 * chooses, with the look's label and host (R127): it opens the look and
 * chooses nothing.
 */
export function SeeLook({ optionKey, look, href }: { optionKey: string; look: DecisionLook; href: string }) {
  const w = lookWhere(look)
  return (
    <div className={s.see} data-testid="see-look" data-option={optionKey}>
      <a href={href} target="_blank" rel={LINK_REL} title={href}>
        See {optionKey}
        <OpenNew size={14} />
        <span className="sr-only">
          {' '}
          in {look.label}
          {w ? `, on ${w.host}${w.note ? `, ${w.note}` : ''}` : ''}; opens in a new tab
        </span>
      </a>
      <span className={s.in} aria-hidden="true">
        in {look.label}
      </span>
      {w && (
        <span className={s.host} aria-hidden="true">
          {w.host}
        </span>
      )}
    </div>
  )
}
