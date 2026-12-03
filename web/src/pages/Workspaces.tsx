import { Link } from 'react-router'
import { useWorkspaces, wholeWorkspace } from '../api/queries'
import type { WorkspaceSummary } from '../api/types'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { ShowWhole, useWholeRows } from '../components/Whole'
import { plural } from '../lib/format'
import { moreThanShown } from '../lib/pages'
import { useMe } from '../session'
import { EmptyState } from '../ui/EmptyState'
import { ErrorState } from '../ui/ErrorState'
import { Skeleton } from '../ui/Skeleton'
import s from './Workspaces.module.css'
import { Key } from '../ui/Key'
import { MetaLine } from '../ui/MetaLine'
import { Panel } from '../ui/Panel'
import { WorkspaceTile } from '../ui/WorkspaceTile'

/** "Signed in as Dev One (dev-1)": the handle is what the sign-in page asks for. */
export function signedInAs(handle: string, display?: string | null): string {
  return display && display !== handle ? `Signed in as ${display} (${handle})` : `Signed in as ${handle}`
}

const workspaceKey = (w: WorkspaceSummary) => w.key

/**
 * The member's workspace list, at /workspaces (slice 2c plan, section 6):
 * each workspace with its board and open tickets. Sign-in lands on Needs
 * me, at /; this is the list the switcher's All workspaces opens from a
 * page of one workspace, and every "Your workspaces" link.
 */
export function WorkspacesPage() {
  const me = useMe()
  const ws = useWorkspaces()
  // A card the list cut (appendix C2) says how many role labels it left
  // out, and is fetched whole on request.
  const whole = useWholeRows<WorkspaceSummary>(workspaceKey, wholeWorkspace)
  const list = whole.show(ws.data?.workspaces ?? [])
  return (
    <Page title="Workspaces" sub={signedInAs(me.person.handle, me.person.display_name)}>
      <ProblemNotice error={ws.data ? (ws.error ?? whole.error) : whole.error} />
      {ws.error && !ws.data ? (
        // A list that could not be read never says there is nothing in it.
        <ErrorState inline error={ws.error} what="Your workspaces" onRetry={() => ws.reload()} />
      ) : ws.loading && !ws.data ? (
        <Skeleton kind="rows" what="Loading workspaces" />
      ) : list.length === 0 ? (
        <EmptyState title="No workspaces yet.">
          {me.person.operator ? (
            <>
              Create one under <Link to="/admin#workspaces">Server admin</Link>.
            </>
          ) : (
            // What to do next, and the handle to give the admin (R1-70).
            `Ask an admin to add you to a workspace. Your handle is ${me.person.handle}.`
          )}
        </EmptyState>
      ) : (
        // Team's panel and rows (team.html's Waiting for you, .panel with
        // .wait-row): a row per workspace, its tile, then its name and key
        // over its meta line; the row is the link to its board.
        <Panel testid="workspace-list">
          <ul className={s.rows} aria-label="Your workspaces">
            {list.map((w) => (
              <li key={w.key} className={s.row} data-testid="workspace-row" data-ws={w.key}>
                <WorkspaceTile ws={w.key} />
                <div className={s.text}>
                  <Link to={`/w/${w.key}/board`} className={s.link}>
                    <span className={s.name}>{w.name}</span> <Key>{w.key}</Key>
                  </Link>
                  {/* Access and roles as words, so the two never look alike
                      (round 1, R1-56): "admin · roles: owner, reviewer"; each
                      fact whole, no line ending in a dot (round 3, R3-40). */}
                  <MetaLine className={s.meta}>
                    <span data-testid="open-count">{plural(w.open_tickets, 'open ticket')}</span>
                    {w.access && <span data-testid="workspace-access">{w.access}</span>}
                    {(w.roles ?? []).length > 0 && <span>roles: {(w.roles ?? []).join(', ')}</span>}
                    {w.truncated && (
                      <ShowWhole
                        more={moreThanShown((w.roles ?? []).length, w.roles_count)}
                        what={`of your roles in ${w.key} and its name`}
                        busy={whole.busyKey === w.key}
                        onClick={() => void whole.fetchWhole(w)}
                      />
                    )}
                  </MetaLine>
                </div>
              </li>
            ))}
          </ul>
        </Panel>
      )}
    </Page>
  )
}
