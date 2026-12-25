// A workspace's members on Team (ruling R102; plan section 6): invite a
// person with access and free role labels, edit a member, remove one; 422
// last_admin is shown as a message. Only an admin of the workspace sees
// these: Invite a person in Team's header (under All workspaces it asks
// which workspace), Edit and Remove in a member's opened row, each naming
// its workspace. An agent joins with Add agent (team/AddAgent).
import { useRef, useState, type FormEvent } from 'react'
import { api, ApiError, call } from '../../api/client'
import { hasAccount, keys, useAgents, usePeople } from '../../api/queries'
import type { MemberView } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { accessChoices, accessFor } from '../../lib/members'
import { conflictText, problemText } from '../../lib/problem'
import { checkHandle } from '../../lib/password'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { useMe } from '../../session'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { Select } from '../../ui/Select'
import { TextField } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { RolePicker } from './RolePicker'
import f from '../Forms.module.css'

type Access = MemberView['access']
const accessLevels: { value: Access; label: string }[] = [
  { value: 'admin', label: 'admin' },
  { value: 'member', label: 'member' },
  { value: 'viewer', label: 'viewer (reads only)' },
  { value: 'agent', label: 'agent' },
]

/** Rethrows a refusal; a version conflict first fetches the member lists again. */
export function staleRefetch(ws: string) {
  return (e: unknown): never => {
    if (e instanceof ApiError && e.code === 'version_conflict') {
      invalidate(keys.members(ws))
      invalidate(keys.team)
    }
    throw e
  }
}

/** Role labels from a comma- or space-separated text. */
export function parseRoles(text: string): string[] {
  return [...new Set(text.split(/[\s,]+/).map((r) => r.trim()).filter(Boolean))]
}

/**
 * A last_admin refusal as a message; a version conflict says who changed
 * the membership (the list has been fetched again); anything else as the
 * problem.
 */
function LastAdmin({ error, handle }: { error: unknown; handle?: string }) {
  if (error instanceof ApiError && error.code === 'last_admin') {
    return (
      <p role="alert" data-testid="last-admin">
        {problemText(error.problem)}
      </p>
    )
  }
  if (error instanceof ApiError && error.code === 'version_conflict') {
    return (
      <p role="alert" className={f.notice} data-testid="member-conflict">
        {conflictText(handle ?? 'This membership', error.problem)} Close this and try again on the refreshed list.
      </p>
    )
  }
  return <ProblemNotice error={error} />
}

/** Removing a member from ws, with last_admin said as a message. */
export function RemoveMemberDialog({ ws, member, onClose, onRemoved }: { ws: string; member: MemberView; onClose: () => void; onRemoved: () => Promise<void> }) {
  const toast = useToast()
  const remove = useSubmit(async () => {
    await call(() => api.POST('/v1/workspaces/{ws}/members/{handle}/remove', { params: { path: { ws, handle: member.handle } }, body: { expected_version: member.version } })).catch(staleRefetch(ws))
    toast(`${member.handle} removed from ${ws}.`, 'success')
    await onRemoved()
  })
  return (
    <Dialog
      title={`Remove ${member.handle} from ${ws}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="danger" busy={remove.busy} onClick={() => void remove.run()}>
            Remove
          </Button>
        </>
      }
    >
      <LastAdmin error={remove.error} handle={member.handle} />
      <p>Their sessions keep no acting role in {ws}, so their next write there is refused.</p>
    </Dialog>
  )
}

/** Editing a member of ws: access and role labels. */
export function MemberDialog({ ws, member, onClose, onSaved }: { ws: string; member: MemberView; onClose: () => void; onSaved: () => Promise<void> }) {
  const toast = useToast()
  const [chosen, setAccess] = useState<Access>(member.access)
  const access = accessFor(member.kind, chosen)
  const [roles, setRoles] = useState((member.roles ?? []).join(', '))

  const submit = useSubmit(async () => {
    await call(() =>
      api.PATCH('/v1/workspaces/{ws}/members/{handle}', {
        params: { path: { ws, handle: member.handle } },
        body: { expected_version: member.version, access, roles: parseRoles(roles) },
      }),
    ).catch(staleRefetch(ws))
    toast(`${member.handle} saved.`, 'success')
    await onSaved()
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    void submit.run()
  }

  return (
    <Dialog
      title={`Edit ${member.handle}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form="member-form" variant="primary" busy={submit.busy}>
            Save
          </Button>
        </>
      }
    >
      <form id="member-form" onSubmit={onSubmit} noValidate>
        <LastAdmin error={submit.error} handle={member.handle} />
        <p className={f.muted}>In {ws}.</p>
        <Select
          label="Access"
          name="access"
          value={access}
          onChange={(e) => setAccess(e.target.value as Access)}
          options={accessLevels.filter((l) => accessChoices(member.kind).includes(l.value))}
          hint={member.kind === 'agent' ? 'An agent’s access is agent; its sessions act in one of its roles.' : 'A viewer reads only.'}
        />
        <RolePicker ws={ws} label="Roles" name="roles" value={roles} onChange={setRoles} multiple placeholder="e.g. implementer, reviewer" />
      </form>
    </Dialog>
  )
}

/** A link shown once: a new person's invitation, or a new link for one. */
export interface ShownLink {
  title: string
  url?: string
  expiresAt?: number
}

/**
 * Invite a person (R121b): a person joins a workspace with an access and
 * role labels. Without a workspace (Team's All workspaces) it asks which
 * one first, from choices. The person has an account already, or, for an
 * operator, a new handle makes one, whose invitation link is shown once
 * afterwards (person.create, operators only, then member.add). A handle
 * agent.list names is an agent's, which joins with Add agent.
 */
export function InviteDialog({ ws: fixedWs, choices, onClose, onInvited }: { ws?: string; choices?: { key: string; name: string }[]; onClose: () => void; onInvited: (ws: string, link?: ShownLink) => Promise<void> }) {
  const me = useMe()
  const operator = me.person.operator
  const toast = useToast()
  const people = usePeople()
  const agents = useAgents()
  const idemAccount = useIdemKey()
  const idemMember = useIdemKey()
  const [ws, setWs] = useState(fixedWs ?? choices?.[0]?.key ?? '')
  const [handle, setHandle] = useState('')
  const [access, setAccess] = useState<Access>('member')
  const [roles, setRoles] = useState('')
  const [checked, setChecked] = useState(false)
  // An account made by an earlier try, so a retry after member.add's refusal does not make it again.
  const made = useRef<{ handle: string; link?: ShownLink } | undefined>(undefined)
  const h = handle.trim()
  const known = (people.data?.people ?? []).some((p) => p.handle === h)
  const agent = (agents.data?.agents ?? []).some((a) => a.handle === h)
  const handleError = !h ? 'Their handle.' : agent ? `${h} is an agent: enrol it instead.` : known || made.current?.handle === h ? '' : checkHandle(h)
  const listId = `people-${ws || 'any'}`

  const submit = useSubmit(async () => {
    let link = made.current?.handle === h ? made.current.link : undefined
    if (operator && made.current?.handle !== h && !(await hasAccount('person', h))) {
      try {
        const r = await call(() => api.POST('/v1/people', { body: { handle: h, idempotency_key: idemAccount.get() } }))
        idemAccount.settle()
        link = { title: `Invitation for ${h}`, url: r.invitation_link, expiresAt: r.invitation_expires_at }
        made.current = { handle: h, link }
        invalidate(keys.people)
      } catch (e) {
        idemAccount.settle(e)
        throw e
      }
    }
    try {
      await call(() => api.POST('/v1/workspaces/{ws}/members', { params: { path: { ws } }, body: { handle: h, access, roles: parseRoles(roles), idempotency_key: idemMember.get() } }))
      idemMember.settle()
    } catch (e) {
      idemMember.settle(e)
      throw e
    }
    toast(`${h} added to ${ws}.`, 'success')
    await onInvited(ws, link)
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (ws && !handleError) void submit.run()
  }

  return (
    <Dialog
      title={fixedWs ? `Invite a person to ${fixedWs}` : 'Invite a person'}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form="invite-form" variant="primary" busy={submit.busy}>
            Invite
          </Button>
        </>
      }
    >
      <form id="invite-form" onSubmit={onSubmit} noValidate>
        <LastAdmin error={submit.error} />
        {!fixedWs && (
          <Select
            label="Workspace"
            name="workspace"
            value={ws}
            onChange={(e) => setWs(e.target.value)}
            options={(choices ?? []).map((w) => ({ value: w.key, label: `${w.key} · ${w.name}` }))}
            error={checked && !ws ? 'Choose the workspace they join.' : undefined}
          />
        )}
        <TextField
          label="Handle"
          name="handle"
          value={handle}
          onChange={(e) => setHandle(e.target.value)}
          list={listId}
          autoCapitalize="none"
          spellCheck={false}
          hint={operator ? 'A person with an account here, or a new handle: it makes their account, with an invitation link to send them.' : 'A person with an account on this server; an operator makes new accounts.'}
          error={checked ? handleError || undefined : undefined}
        />
        <datalist id={listId}>
          {(people.data?.people ?? []).map((p) => (
            <option key={p.handle} value={p.handle} />
          ))}
        </datalist>
        <Select label="Access" name="access" value={access} onChange={(e) => setAccess(e.target.value as Access)} options={accessLevels.filter((l) => l.value !== 'agent')} hint="A viewer reads only." />
        <RolePicker ws={ws} label="Roles" name="roles" value={roles} onChange={setRoles} multiple placeholder="e.g. reviewer" />
      </form>
    </Dialog>
  )
}
