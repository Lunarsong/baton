// The agents that may make workspaces by themselves (BAT-4,
// workspace_grant.list), and the question before one of them is stopped:
// from its row in Server admin, and from Check's row of a workspace it made.
// Ending it is for good; the workspaces it made stay.
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { api, ApiError, call } from '../api/client'
import { keys } from '../api/queries'
import type { CheckRow, WorkspaceGrantRow } from '../api/types'
import { invalidate, useApi } from '../api/useApi'
import { guard } from '../lib/guard'
import { allPages } from '../lib/pages'
import { list } from '../lib/newWorkspace'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useMe } from '../session'
import { Button, ButtonLink } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { useToast } from '../ui/Toast'
import { ProblemNotice } from './ProblemNotice'
import f from '../pages/Forms.module.css'

const endLive = guard('ui_let_agent_end_live', 'Check offers to end what is over already')

/** Every agent that may make workspaces, then those that could until a month ago. Someone who doesn't run the server reads none. */
export function useAllowed() {
  return useApi(keys.workspaceGrants, () => allPages((cursor?: string) => call(() => api.GET('/v1/workspace-grants', { params: { query: { limit: 100, cursor } } })), 'grants'))
}

/** What stays once it is ended: the workspaces made, and whose they are. */
export function staysWords(g: Pick<WorkspaceGrantRow, 'made' | 'giver'>, me: string): string {
  const made = (g.made ?? []).map((m) => m.workspace)
  if (!made.length) return 'It has made no workspace so far.'
  const [stay, each] = made.length === 1 ? ['stays', 'its'] : ['stay', 'their']
  return `${list(made)} ${stay}, and ${g.giver === me ? 'you are' : `${g.giver} is`} ${each} admin.`
}

/** Asks, saying what is left and what stays as they are now: the agent may have made one since the page was read. */
export function EndAllowedDialog({ g: shown, onClose, onEnded }: { g: WorkspaceGrantRow; onClose: () => void; onEnded: () => void }) {
  const me = useMe().person.handle
  const g = useAllowed().data?.grants?.find((x) => x.id === shown.id) ?? shown
  useEffect(() => invalidate(keys.workspaceGrants), [])
  const idem = useIdemKey()
  const toast = useToast()
  const go = useSubmit(async () => {
    let over = false
    try {
      await idem.send(g.id, {}, (body) => call(() => api.POST('/v1/workspace-grants/{id}/end', { params: { path: { id: g.id } }, body })))
    } catch (e) {
      // It ran out, or someone else ended it, while this asked: there is nothing left to end.
      if (!(e instanceof ApiError && e.code === 'request_closed')) throw e
      over = true
    }
    toast(over ? `That was over already: ${g.agent} on ${g.host_label} can make no more.` : `Stopped: ${g.agent} on ${g.host_label} can make no more workspaces.`, over ? 'info' : 'success')
    invalidate(keys.workspaceGrants)
    onEnded()
  })
  const left = g.max_count - g.used_count
  return (
    <Dialog
      title={`Stop ${g.agent} making workspaces?`}
      onClose={onClose}
      testid="end-allowed"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="danger" busy={go.busy} onClick={() => void go.run()}>
            Stop now
          </Button>
        </>
      }
    >
      <ProblemNotice error={go.error} />
      <ul className={f.effects}>
        <li>
          {g.agent} on {g.host_label} can make no more{g.state === 'live' ? `: ${left} of ${g.max_count} ${left === 1 ? 'is' : 'are'} left now.` : ' already.'}
        </li>
        <li>{staysWords(g, me)}</li>
        <li>You can let it make some again later.</li>
      </ul>
    </Dialog>
  )
}

/** Check's row of a workspace an agent made: Open, and the end of what let it, while it can make more. Over, or not the reader's to end, the row is a link as others are (rest). */
export function MadeActions({ r, href, className, rest }: { r: CheckRow; href?: string; className?: string; rest: ReactNode }) {
  const box = useRef<HTMLDivElement>(null)
  const [ending, setEnding] = useState<WorkspaceGrantRow>()
  const g = (useAllowed().data?.grants ?? []).find((x) => x.id === r.object)
  if (!g || (g.state !== 'live' && !ending && !endLive.off())) return rest
  return (
    <div ref={box} className={className}>
      {href && (
        <ButtonLink size="sm" variant="ghost" to={href}>
          Open {r.workspace}
        </ButtonLink>
      )}
      <Button size="sm" aria-haspopup="dialog" onClick={() => setEnding(g)} data-testid="needs-made-end">
        Stop it making more…<span className="sr-only"> {g.agent}</span>
      </Button>
      {ending && (
        <EndAllowedDialog
          g={ending}
          onClose={() => setEnding(undefined)}
          onEnded={() => {
            // The button goes with what it ended: the keyboard goes on from the row, or from the page where the row opens nothing.
            const row = box.current?.closest('li')?.querySelector<HTMLElement>('a')
            setEnding(undefined)
            requestAnimationFrame(() => (row ?? document.getElementById('main'))?.focus())
          }}
        />
      )}
    </div>
  )
}
