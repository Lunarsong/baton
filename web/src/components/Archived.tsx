// An archived workspace says so (R397, BAT-150), to an operator, its only
// reader (R364): its board carries a slim banner under the bar, naming it
// and since when it is read-only, with Restore; every other page carries a
// muted "Archived" chip beside its title, and the switcher names it with
// the chip. Layout reads which workspace that is and hands it down here.
import { createContext, useContext } from 'react'
import { api, ApiError, call } from '../api/client'
import { keys } from '../api/queries'
import type { WorkspaceSummary } from '../api/types'
import { invalidate } from '../api/useApi'
import { Archive } from '../icons'
import { cx } from '../lib/cx'
import { shortDate } from '../lib/format'
import { useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { useToast } from '../ui/Toast'
import { ProblemNotice } from './ProblemNotice'
import s from './Archived.module.css'

/** The archived workspace the page shows, to an operator (Layout's; R397); none in a live one. */
export const ArchivedContext = createContext<WorkspaceSummary | undefined>(undefined)

/** The archived workspace the page shows, if it is one. */
export function useArchivedHere(): WorkspaceSummary | undefined {
  return useContext(ArchivedContext)
}

/** The muted "Archived" chip beside an archived workspace's name: in the switcher, beside a page's title. */
export function ArchivedChip({ className }: { className?: string }) {
  return (
    <Badge outline className={cx(s.chip, className)} testid="archived-chip">
      Archived
    </Badge>
  )
}

/**
 * Why an archived workspace's page is read-only, in its banner's words:
 * "PA is archived: read-only since 11 Nov." Read-only words say this in
 * place of who may change it, since no one changes it until it is restored.
 */
export function archivedWords(w: WorkspaceSummary, name = w.key): string {
  return `${name} is archived: read-only${w.archived_at ? ` since ${shortDate(w.archived_at)}` : ''}.`
}

/**
 * Why a read-only form of ws is read-only: in an archived workspace, its
 * banner's words (archivedWords); else that only an admin of ws may change
 * it, or them.
 */
export function useReadOnlyWhy(ws: string, what: 'it' | 'them'): string {
  const archived = useArchivedHere()
  return archived ? archivedWords(archived) : `Only an admin of ${ws} may change ${what}.`
}

/** A tab's title in an archived workspace: "PA board (archived)". */
export function archivedTitle(text: string, w: WorkspaceSummary | undefined): string {
  return w ? `${text} (archived)` : text
}

/** The answer to a restore of a workspace that is not archived: another tab, or another operator, restored it. */
function restoredAlready(e: unknown): boolean {
  return e instanceof ApiError && e.code === 'validation_failed' && e.problem.field === 'ws'
}

/**
 * Restore, as Server admin's Archived list does it (R364): the workspace
 * restored, a toast that says so, the workspace lists read again, and the
 * session too, whose memberships name only live workspaces; then done. A
 * workspace restored already (in another tab) is read again the same way,
 * so the page catches up.
 */
export function useRestoreWorkspace(done?: () => void) {
  const toast = useToast()
  const { refresh } = useSession()
  return useSubmit(async (w: WorkspaceSummary) => {
    try {
      await call(() => api.POST('/v1/workspaces/{ws}/restore', { params: { path: { ws: w.key } }, body: {} }))
      toast(`${w.key} is restored.`, 'success')
    } catch (e) {
      if (!restoredAlready(e)) throw e
    }
    invalidate(keys.workspaces)
    invalidate(keys.team)
    await refresh().catch(() => {})
    done?.()
  })
}

/**
 * The board's banner in an archived workspace (R397): "Project B is
 * archived: read-only since 11 Nov.", with Restore. Everyone who reads it
 * is an operator, who may restore it; restored, the board reads itself
 * again (onRestored) and is live.
 */
export function ArchivedBanner({ w, onRestored }: { w: WorkspaceSummary; onRestored: () => void }) {
  const restore = useRestoreWorkspace(onRestored)
  return (
    <div className={s.banner} data-testid="archived-banner">
      <Archive size={16} className={s.icon} />
      <span>
        <b>{w.name || w.key} is archived</b>: read-only{w.archived_at ? ` since ${shortDate(w.archived_at)}` : ''}.
      </span>
      <Button size="sm" busy={restore.busy} onClick={() => void restore.run(w)}>
        Restore
      </Button>
      <ProblemNotice error={restore.error} />
    </div>
  )
}

/** Restore on the workspace's Config (R397's option C): "Restore Project B". */
export function RestoreWorkspace({ w }: { w: WorkspaceSummary }) {
  const restore = useRestoreWorkspace()
  return (
    <>
      <ProblemNotice error={restore.error} />
      <Button busy={restore.busy} onClick={() => void restore.run(w)}>
        Restore {w.name || w.key}
      </Button>
    </>
  )
}
