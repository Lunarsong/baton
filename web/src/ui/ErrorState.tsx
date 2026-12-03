import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { Page, type PageProps } from '../components/Page'
import { problemOf, ProblemNotice } from '../components/ProblemNotice'
import { Button } from './Button'
import { EmptyState } from './EmptyState'
import s from './EmptyState.module.css'
import { decisionsHref } from '../lib/dashboard'

export interface ErrorStateProps {
  error: unknown
  /** What could not be read, as a person names it: "PA-999", "The PA board". */
  what: string
  /**
   * Reads it again: a failure that is not "not here" offers Try again,
   * busy until the promise it returns settles.
   */
  onRetry?: () => unknown
  /** The title for a failure that is not "not here". */
  title?: string
  /** Links to offer under "not here" (default: Your workspaces and Decisions). */
  links?: ReactNode
  /** Why it may not be here, when the page knows better than the default. */
  notHereText?: ReactNode
  /**
   * It replaces a whole page: the page's own title, drawn as the page's h1
   * in the shared page frame, so a failed page keeps the heading, left edge
   * and top margin of the page it stands in for.
   */
  page?: ReactNode
  /** The replaced page's own frame: its width (wide, ticket), sub and crumbs. */
  frame?: Omit<PageProps, 'children' | 'title' | 'actions' | 'loading'>
  /**
   * It stands in for a list or a block inside a page (a table, Decide's
   * queue), so it takes the container's width; a whole page's failure
   * keeps the narrow frame (round 2, R2-56).
   */
  inline?: boolean
}

/** Whether a failure means the thing is not there for this person: 404, or 403. */
export function isNotHere(error: unknown): boolean {
  const p = problemOf(error)
  return p.status === 404 || p.status === 403
}

/** Where to go from a page that is not there: the kit's default pair of links. */
export function NotHereLinks() {
  return (
    <span className={s.links}>
      <Link to="/workspaces">Your workspaces</Link>
      <Link to={decisionsHref()}>Decisions</Link>
    </span>
  )
}

/**
 * The "not here" (audit F12): the empty-state look, what is missing,
 * why it may be, and where to go next. One width everywhere (the state's
 * frame), whatever page it stands in.
 */
export function NotHere({ title, children, links, inline }: { title: ReactNode; children?: ReactNode; links?: ReactNode; inline?: boolean }) {
  return (
    <div className={inline ? undefined : s.frame}>
      <EmptyState testid="not-here" title={title} action={links ?? <NotHereLinks />}>
        {children ?? 'It may have been removed, or be in a workspace you are not a member of.'}
      </EmptyState>
    </div>
  )
}

/**
 * A page or block that could not be read (audit F01, F12). Not found, or
 * not visible to this person, is not an alarm: it reads as an empty state,
 * "PA-999 isn't here, or you can't see it", with where to go next. Any
 * other failure is the danger notice with what happened, the fix and, when
 * a read can be tried again, Try again inside it. Both sit in one narrow
 * frame on every page, never a full-width slab.
 */
export function ErrorState({ error, what, onRetry, title, links, notHereText, page, frame, inline }: ErrorStateProps) {
  if (!error) return null
  const body = isNotHere(error) ? (
    <NotHere title={`${what} isn’t here, or you can’t see it.`} links={links} inline={inline}>
      {notHereText}
    </NotHere>
  ) : (
    <Failure error={error} title={title ?? `${what} could not be read.`} onRetry={onRetry} inline={inline} />
  )
  return page !== undefined ? (
    <Page title={page} {...frame}>
      {body}
    </Page>
  ) : (
    body
  )
}

function Failure({ error, title, onRetry, inline }: { error: unknown; title: string; onRetry?: () => unknown; inline?: boolean }) {
  const [busy, setBusy] = useState(false)
  const p = problemOf(error)
  const retry = async () => {
    if (!onRetry) return
    setBusy(true)
    try {
      await onRetry()
    } catch {
      // The read's own error state shows what went wrong.
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className={inline ? undefined : s.frame} data-testid="error-state" data-code={p.code}>
      <ProblemNotice
        error={error}
        title={title}
        action={
          // An archived workspace stays refused until an operator restores
          // it (R364): its fix says so, and reading again changes nothing.
          onRetry && p.code !== 'workspace_archived' ? (
            <Button size="sm" onClick={() => void retry()} busy={busy} data-testid="try-again">
              Try again
            </Button>
          ) : undefined
        }
      />
    </div>
  )
}
