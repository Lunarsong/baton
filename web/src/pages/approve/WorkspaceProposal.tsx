// A proposed workspace (BAT-4) on its card: its key, name and admin as
// approving makes it, its proposer where the approval lets it in, its role
// there and what it can do (BAT-D133), and the workspace it could be taken
// for. Once approved, a line says that it is made, then whether its proposer
// is in it, and offers to add one that isn't through Add agent's dialog.
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { keys, useMembers } from '../../api/queries'
import type { ProposalView } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { joinCan, joinPowers, newWorkspace, workspaceStop } from '../../lib/newWorkspace'
import { useSession } from '../../session'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { ErrorState } from '../../ui/ErrorState'
import { Key } from '../../ui/Key'
import { useToast } from '../../ui/Toast'
import { AddAgentDialog, type AddAgentResult } from '../team/AddAgent'
import { CodeDialog } from '../team/Connections'
import { whole } from './ApprovalWhy'
import s from './Approve.module.css'

/** A workspace's key as the page writes keys, so that O and 0 differ. */
export const WsKey = ({ children }: { children: ReactNode }) => <Key className={s.wsKey}>{children}</Key>

/** What approving makes; the notes beside it while it waits. */
export function WorkspaceProposal({ p, open, Title }: { p: ProposalView; open: boolean; Title: 'h2' | 'h3' }) {
  const w = newWorkspace(p)
  if (!w) return null
  const like = p.workspace_facts?.looks_like
  const notes = open && !workspaceStop(p)
  return (
    <>
      <Title className={s.partTitle}>The workspace</Title>
      <dl className={s.factsDl} data-testid="proposal-workspace">
        <div>
          <dt>Key</dt>
          <dd className={s.factNoted}>
            <WsKey>{w.key}</WsKey>
            {notes && (
              <span className={s.factNote}>
                Its tickets will be <WsKey>{w.key}-1</WsKey>, <WsKey>{w.key}-2</WsKey> …
              </span>
            )}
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
            {notes && !w.join && <span className={s.factNote}>{whole(`${p.proposed.by?.handle ?? 'Its proposer'} is not a member of it`, p.proposed.by?.handle)}</span>}
          </dd>
        </div>
        {open && w.join && (
          <div data-testid="proposal-joins">
            <dt>Joins</dt>
            <dd className={s.factNoted}>
              <span>{whole(`${w.join.agent}, as ${w.join.roles}`, w.join.agent)}</span>
              {/* What a person weighs, in the ink of the fact itself; the rest as a note. */}
              {notes && joinPowers(w.join.scopes) && <span data-testid="proposal-joins-powers">{joinPowers(w.join.scopes)}</span>}
              {notes && <span className={s.factNote}>{joinCan(w.join.scopes)}</span>}
            </dd>
          </div>
        )}
      </dl>
      {notes && <p className={s.sub}>Starts with the Basic workflow, and nothing else.</p>}
      {open && like && (
        <Alert
          tone="warning"
          role="none"
          testid="proposal-looks-like"
          title={
            like.same_name ? (
              <>
                <WsKey>{like.key}</WsKey> has this name too: {like.name}.
              </>
            ) : (
              <>
                Looks like <WsKey>{like.key}</WsKey>, {like.name}.
              </>
            )
          }
        >
          Approve this one only if you want both.
        </Alert>
      )}
    </>
  )
}

/**
 * An approved workspace, to its admin: that it is made, at once, and, when
 * the session and its members are read, whether its proposer is in it, with
 * Add … when it isn't. A read that fails says so below, with Try again.
 */
export function WorkspaceMade({ p }: { p: ProposalView }): ReactNode {
  const { me, membership, refresh } = useSession()
  const toast = useToast()
  const w = newWorkspace(p)
  const agent = p.proposed.by?.handle ?? ''
  const mine = !!w && me?.person.handle === w.admin
  const joined = mine && !!membership(w.key)
  // The session read before the approval doesn't hold the new workspace.
  const asked = useRef(false)
  const [unread, setUnread] = useState<unknown>()
  const ask = useCallback(() => refresh().then(() => setUnread(undefined), setUnread), [refresh])
  useEffect(() => {
    if (!mine || joined || asked.current) return
    asked.current = true
    invalidate(keys.workspaces)
    invalidate(keys.team)
    void ask()
  }, [mine, joined, ask])
  const read = useMembers(joined ? w.key : undefined)
  const members = read.data?.members
  const [adding, setAdding] = useState(false)
  const [codes, setCodes] = useState<AddAgentResult['codes']>([])
  if (!mine || !w) return null
  const inIt = members?.some((m) => m.handle === agent)
  return (
    <>
      <Alert
        tone="info"
        testid="workspace-made"
        action={
          inIt === false && (
            <Button onClick={() => setAdding(true)} data-testid="workspace-add-agent">
              Add {agent} to {w.key}…
            </Button>
          )
        }
      >
        <WsKey>{w.key}</WsKey> is made.{members && <> {whole(inIt ? `${agent} is in it.` : `${agent} isn’t in it.`, agent)}</>}
      </Alert>
      {/* One sentence for both reads: the session's says that the workspace is there, the members' who is in it. */}
      {!members && <ErrorState inline error={joined ? read.error : unread} what={`${w.key}’s member list`} title={`Could not check whether ${agent} is in ${w.key}.`} onRetry={joined ? read.reload : ask} />}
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
