// A proposed workspace (BAT-4) on its card: its key, name and admin as
// approving makes it, and the workspace it could be taken for. Once
// approved, a line says whether its proposer is in it and offers to add it
// through Add agent's dialog: approving a workspace adds no agent.
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { keys, useMembers } from '../../api/queries'
import type { ProposalView } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { looksLike, newWorkspace, workspaceStop } from '../../lib/newWorkspace'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import { AddAgentDialog, type AddAgentResult } from '../team/AddAgent'
import { CodeDialog } from '../team/Connections'
import s from './Approve.module.css'

/** What approving makes; the notes beside it while it waits. */
export function WorkspaceProposal({ p, open, Title }: { p: ProposalView; open: boolean; Title: 'h2' | 'h3' }) {
  const w = newWorkspace(p)
  if (!w) return null
  const like = looksLike(p)
  const notes = open && !workspaceStop(p)
  return (
    <>
      <Title className={s.partTitle}>The workspace</Title>
      <dl className={s.factsDl} data-testid="proposal-workspace">
        <div>
          <dt>Key</dt>
          <dd className={s.factNoted}>
            <span>{w.key}</span>
            {notes && <span className={s.factNote}>Its tickets will be {w.key}-1, {w.key}-2 …</span>}
          </dd>
        </div>
        <div>
          <dt>Name</dt>
          <dd>{w.name}</dd>
        </div>
        <div>
          <dt>Admin</dt>
          <dd className={s.factNoted}>
            {/* may_approve is the server's word that the reader is the one it names. */}
            <span>
              {w.admin}
              {open && p.may_approve && ' (you)'}
            </span>
            {notes && <span className={s.factNote}>{p.proposed.by?.handle ?? 'Its proposer'} is not a member of it</span>}
          </dd>
        </div>
      </dl>
      {notes && <p className={s.sub}>Starts with the Basic workflow, and nothing else.</p>}
      {open && like && (
        <Alert tone="warning" role="none" testid="proposal-looks-like" title={like}>
          Approve this one only if you want both.
        </Alert>
      )}
    </>
  )
}

/** An approved workspace's next step, for its admin: whether its proposer is in it, and Add … when it isn't. */
export function WorkspaceMade({ p }: { p: ProposalView }): ReactNode {
  const { me, membership, refresh } = useSession()
  const toast = useToast()
  const w = newWorkspace(p)
  const agent = p.proposed.by?.handle ?? ''
  const mine = !!w && me?.person.handle === w.admin
  const joined = mine && !!membership(w.key)
  // The session read before the approval doesn't hold the new workspace.
  const asked = useRef(false)
  useEffect(() => {
    if (!mine || joined || asked.current) return
    asked.current = true
    invalidate(keys.workspaces)
    invalidate(keys.team)
    void refresh().catch(() => {})
  }, [mine, joined, refresh])
  const members = useMembers(joined ? w.key : undefined).data?.members
  const [adding, setAdding] = useState(false)
  const [codes, setCodes] = useState<AddAgentResult['codes']>([])
  if (!mine || !w || !members) return null
  const inIt = members.some((m) => m.handle === agent)
  return (
    <>
      <Alert
        tone="info"
        testid="workspace-made"
        action={
          !inIt && (
            <Button onClick={() => setAdding(true)} data-testid="workspace-add-agent">
              Add {agent} to {w.key}…
            </Button>
          )
        }
      >
        {w.key} is made. {inIt ? `${agent} is in it.` : `${agent} isn’t in it.`}
      </Alert>
      {adding && (
        <AddAgentDialog
          ws={w.key}
          choices={[{ key: w.key, name: w.name }]}
          agent={agent}
          onClose={() => setAdding(false)}
          onDone={(r) => {
            setAdding(false)
            toast(`${[...r.extended, ...r.codes.map((c) => c.agent)].join(', ')} added to ${r.ws}.`, 'success')
            setCodes(r.codes)
            invalidate(keys.members(w.key))
            invalidate(keys.team)
            invalidate(keys.agents)
          }}
        />
      )}
      {codes[0] && <CodeDialog key={codes[0].out.enrolment_code} title={`Enrol ${codes[0].host}`} out={codes[0].out} now={Date.now()} onClose={() => setCodes((c) => c.slice(1))} />}
    </>
  )
}
