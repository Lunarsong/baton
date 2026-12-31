// Check's row of an agent that a workspace's admin made (BAT-322): the
// person who runs the server reads who made it and for which workspace, and
// Undo… asks before it disables the agent's account.
import { useRef, useState } from 'react'
import { api, call } from '../api/client'
import { keys, useWorkspaces } from '../api/queries'
import type { CheckRow } from '../api/types'
import { invalidate } from '../api/useApi'
import { madeAgentWords } from '../lib/newAgent'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { Button } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { useToast } from '../ui/Toast'
import { ProblemNotice } from './ProblemNotice'
import f from '../pages/Forms.module.css'

/** Who made which agent, for which workspace, by its name where the reader sees it. */
export function MadeAgentWords({ r }: { r: CheckRow }) {
  const ws = useWorkspaces().data?.workspaces?.find((w) => w.key === r.workspace)
  return madeAgentWords(r, ws?.name)
}

export function MadeAgentUndo({ r, className, onChanged }: { r: CheckRow; className?: string; onChanged?: (said?: string) => void }) {
  const [asking, setAsking] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  return (
    <div ref={box} className={className}>
      <Button size="sm" aria-haspopup="dialog" onClick={() => setAsking(true)} data-testid="needs-made-agent-undo">
        Undo…<span className="sr-only"> {r.object}</span>
      </Button>
      {asking && (
        <DisableAgentDialog
          r={r}
          onClose={() => setAsking(false)}
          onDone={() => {
            // The row goes with what it told of: the keyboard goes on from the page.
            setAsking(false)
            onChanged?.()
            requestAnimationFrame(() => document.getElementById('main')?.focus())
          }}
        />
      )}
    </div>
  )
}

function DisableAgentDialog({ r, onClose, onDone }: { r: CheckRow; onClose: () => void; onDone: () => void }) {
  const agent = r.object ?? ''
  const idem = useIdemKey()
  const toast = useToast()
  const go = useSubmit(async () => {
    const path = { handle: agent }
    // As it is now: another operator may have disabled it since the row was read.
    const { agent: now } = await call(() => api.GET('/v1/agents/{handle}', { params: { path } }))
    if (!now.disabled) await idem.send(agent, { expected_version: now.version, disabled: true }, (body) => call(() => api.PATCH('/v1/agents/{handle}', { params: { path }, body })))
    toast(now.disabled ? `${agent} was disabled already.` : `${agent} is disabled.`, now.disabled ? 'info' : 'success')
    invalidate(keys.agents)
    onDone()
  })
  return (
    <Dialog
      title={`Disable ${agent}?`}
      onClose={onClose}
      testid="disable-agent"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="danger" busy={go.busy} onClick={() => void go.run()}>
            Disable {agent}
          </Button>
        </>
      }
    >
      <ProblemNotice error={go.error} />
      <p>
        {r.by} made {agent}{r.workspace ? ` for ${r.workspace}` : ''} and answers for it. Disabling it ends its sessions and its connections at once.
      </p>
      <p className={f.muted}>Its tickets stay where they are, assigned to it. What it wrote stays, and its name is not free again. You can enable it later on Server admin, and its connections then need a new code.</p>
    </Dialog>
  )
}
