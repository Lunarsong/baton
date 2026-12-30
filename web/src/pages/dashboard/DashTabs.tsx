// The Dashboard's tabs and the read behind Your tickets' count (BAT-244,
// D115 A), apart from the page so Waiting on you and Decisions draw them
// too.
import { useLocation, useNavigate } from 'react-router'
import { api, call } from '../../api/client'
import type { components } from '../../api/schema'
import { useNeedsCounts } from '../../api/queries'
import { useApi } from '../../api/useApi'
import { dashHref, type DashView } from '../../lib/dashboard'
import { usePhone } from '../../lib/hooks'
import { allPages } from '../../lib/pages'
import { mergeYours, type ListedTicket, type WorkspaceLists } from '../../lib/yourTickets'
import { useSession } from '../../session'
import { leaveThen } from '../../lib/drafts'
import { Tabs } from '../../ui/Tabs'
import s from '../Dashboard.module.css'

/** The workspaces the Dashboard reads: the switcher's one, or every membership. */
function useScope(): { ws: string; name: string }[] {
  const { me } = useSession()
  const scoped = new URLSearchParams(useLocation().search).get('ws')
  const all = (me?.memberships ?? []).map((m) => ({ ws: m.workspace, name: m.name || m.workspace }))
  return scoped ? all.filter((m) => m.ws === scoped) : all
}

type Rel = 'created_by' | 'assignee'

async function listed(ws: string, rel: Rel, status: 'open' | 'done'): Promise<ListedTicket[]> {
  const out = await allPages(
    (cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { [rel]: 'me', status: [status], limit: 200, ...(cursor ? { cursor } : {}) } } })),
    'tickets',
  )
  return out.tickets ?? []
}

/**
 * The viewer's tickets in scope: each workspace in turn, what they filed
 * and what they are assigned, not done, and with done also done or
 * closed; merged by key.
 */
export function useYourTickets(on: boolean, done: boolean) {
  const scope = useScope()
  const key = on ? `yours:${done ? 'any' : 'open'}:${scope.map((m) => m.ws).join(',')}` : null
  return useApi(key, async () => {
    const lists: WorkspaceLists[] = []
    for (const m of scope) {
      const st: ('open' | 'done')[] = done ? ['open', 'done'] : ['open']
      const [filed, assigned] = await Promise.all(
        (['created_by', 'assignee'] as const).map(async (rel) => (await Promise.all(st.map((x) => listed(m.ws, rel, x)))).flat()),
      )
      lists.push({ ws: m.ws, name: m.name, filed, assigned })
    }
    return mergeYours(lists)
  })
}

/** Each workspace's config, whose state names Your tickets and Finished show; one that could not be read is absent. */
export function useDashConfigs(ws: readonly string[]) {
  return useApi(ws.length ? `dash.config:${ws.join(',')}` : null, async () => {
    const out = new Map<string, components['schemas']['ConfigGetOut']>()
    await Promise.all(
      ws.map(async (k) => {
        const c = await call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws: k } } })).catch(() => undefined)
        if (c) out.set(k, c)
      }),
    )
    return out
  })
}

/**
 * The Dashboard's tabs. Waiting on you carries the nav's one count, or
 * waiting while a row of it is held (R471), in the waiting tone; Your tickets counts the not-done ones, quiet; Decisions has
 * no count, since what waits there is in Waiting on you's. On a phone the
 * words are short, so the row fits.
 */
export function DashTabs({ current, ticketsOpen, waiting }: { current: DashView; ticketsOpen?: number; waiting?: number }) {
  const navigate = useNavigate()
  const phone = usePhone()
  const ws = new URLSearchParams(useLocation().search).get('ws')
  const counts = useNeedsCounts().data as { total?: number; finished?: number } | undefined
  const total = waiting ?? counts?.total
  const own = useYourTickets(ticketsOpen === undefined, false).data
  const open = ticketsOpen ?? own?.length
  return (
    <div className={s.dashTabs} data-testid="dash-tabs">
      <Tabs
        label="Dashboard"
        value={current}
        onChange={(v) => leaveThen(() => navigate(dashHref(v as DashView, ws)))}
        tabs={[
          { id: 'waiting', label: phone ? 'Waiting' : 'Waiting on you', count: total ?? '–', attention: true },
          { id: 'tickets', label: phone ? 'Tickets' : 'Your tickets', count: open ?? '–' },
          { id: 'decisions', label: 'Decisions' },
          // Finished (BAT-249): its rows not dismissed, quiet; never in the nav's count.
          { id: 'finished', label: 'Finished', count: counts?.finished ?? '–' },
        ]}
      />
    </div>
  )
}
