// A link to an outside address that says where it opens (R127 #6; R128 and
// R129: a decision's card and page, and every evidence link). Its words
// already show the host (an address, or evidence's host and path), so its
// name adds only where it opens and that it opens in a new tab, for screen
// readers; after it, for the eye, "only on the computer that runs it" or
// "only on its local network" when the host is loopback or private. A
// public host shows nothing more, as ticket.html draws ci.example.org's.
import type { ReactNode } from 'react'
import { LINK_REL } from '../lib/markdown'
import { whereName, whereOpens } from '../lib/where'

export interface OutsideLinkProps {
  /** An http or https address. */
  href: string
  className?: string
  /** The class of the words after the link that say where it opens. */
  noteClassName?: string
  testid?: string
  children: ReactNode
}

export function OutsideLink({ href, className, noteClassName, testid, children }: OutsideLinkProps) {
  const w = whereOpens(href)
  return (
    <>
      <a href={href} target="_blank" rel={LINK_REL} title={href} className={className} data-testid={testid}>
        {children}
        <span className="sr-only">{whereName(w, true)}</span>
      </a>
      {w?.note && (
        <span className={noteClassName} aria-hidden="true">
          {w.note}
        </span>
      )}
    </>
  )
}
