import { Fragment, type ReactNode } from 'react'
import { Link } from 'react-router'
import { Chevron } from '../icons'
import s from './Crumbs.module.css'

export interface Crumb {
  label: string
  /** Where it goes; the last crumb, the page itself, has none. */
  to?: string
}

/**
 * A muted breadcrumb above a page's heading (audit F23, critique C-12): a
 * way back in every state, "Decide › Approve › PA-P1". The blend's
 * .crumbs: muted links with no underline until hovered, chevrons between,
 * the page itself muted as the links are and not a link, and 44-pixel
 * targets on a phone.
 */
export function Crumbs({ items, testid, tail }: { items: Crumb[]; testid?: string; /** After the last crumb: an archived workspace's chip (R397). */ tail?: ReactNode }) {
  return (
    <nav className={s.crumbs} aria-label="Breadcrumb" data-testid={testid}>
      {items.map((c, i) => (
        <Fragment key={`${i}:${c.label}`}>
          {i > 0 && (
            <span className={s.sep} aria-hidden="true">
              <Chevron size={12} />
            </span>
          )}
          {c.to ? (
            <Link to={c.to}>{c.label}</Link>
          ) : (
            <span aria-current="page" className={s.current}>
              {c.label}
            </span>
          )}
        </Fragment>
      ))}
      {tail}
    </nav>
  )
}
