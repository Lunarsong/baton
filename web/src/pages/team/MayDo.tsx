// What an agent may do through one connection (BAT-68), on its card in the
// agent's opened row on Team: each permission in one list, in plain words
// with its key beside it. What it holds is quiet; what it lacks is a button
// that gives it, for a viewer who may change the connection. A stronger one
// (decide, propose, provision) asks once more first, in GiveDialog.
import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { api, ApiError, call } from '../../api/client'
import type { ConnectionRow, ConnectionUpdateBody, ConnectionUpdateOut } from '../../api/types'
import { GiveButton, PermissionConfirm } from '../../components/PermissionConfirm'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Check, Lock, Plus } from '../../icons'
import { SCOPE_WORDS } from '../../lib/approvals'
import { asksFirst, givenWords, inUse, withScope, type MaySlot } from '../../lib/connections'
import { conflictText } from '../../lib/problem'
import { useIdemKey, useSubmit } from '../../lib/useSubmit'
import { Alert } from '../../ui/Alert'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import s from './MayDo.module.css'

/** When what is added starts (BAT-D123). */
export const AT_ONCE = 'What is added works at once, in the session the agent is in.'

/** Sends connection.update for m, at the version the page shows it at. */
export async function sendScopes(m: ConnectionRow, change: Pick<ConnectionUpdateBody, 'scopes' | 'confirm'>, idem: ReturnType<typeof useIdemKey>): Promise<ConnectionUpdateOut> {
  try {
    const r = await call(() =>
      api.PATCH('/v1/agents/{handle}/connections/{id}', {
        params: { path: { handle: m.agent, id: m.id } },
        body: { ...change, expected_version: m.version, idempotency_key: idem.get(JSON.stringify([m.id, m.version, change.scopes])) },
      }),
    )
    idem.settle()
    return r
  } catch (e) {
    idem.settle(e)
    throw e
  }
}

/** Why a permission was not given. Of a connection changed meanwhile, who changed it: the page reads it again, so the next press goes by what it holds now. */
export function NotGiven({ host, error }: { host: string; error: unknown }) {
  if (!(error instanceof ApiError && error.code === 'version_conflict')) return <ProblemNotice error={error} />
  return (
    <Alert tone="warning" role="alert">
      {conflictText(host, error.problem)} Nothing was given. Press again to give it.
    </Alert>
  )
}

/** The list. busy is the permission on its way; give is absent for a viewer who may not change the connection. */
export function MayDo({ slots, host, busy, give }: { slots: readonly MaySlot[]; host: string; busy?: string; give?: (scope: string) => void }) {
  return (
    <ul className={s.list} data-testid="connection-permissions">
      {slots.map((x) => (
        <Slot key={x.scope} slot={x} asks={!!give && asksFirst(x.scope)}>
          {(words) =>
            give ? (
              // One at a time: each sends the connection's whole set.
              <GiveOne scope={x.scope} host={host} busy={busy === x.scope} onClick={() => !busy && give(x.scope)}>
                {words}
              </GiveOne>
            ) : (
              <span className={s.lacks}>
                <Lock size={14} />
                <span>
                  <span className="sr-only">Not yet: </span>
                  {words}
                </span>
              </span>
            )
          }
        </Slot>
      ))}
    </ul>
  )
}

/** One permission's place, which stays where it is when the permission is given. asks: its button opens a question, which its three dots say. */
function Slot({ slot: x, asks, children }: { slot: MaySlot; asks: boolean; children: (words: ReactNode) => ReactNode }) {
  const ref = useRef<HTMLLIElement>(null)
  // When the button goes, the focus it had stays in its place.
  useLayoutEffect(() => {
    if (x.held && ref.current?.dataset.focused) ref.current.focus()
    delete ref.current?.dataset.focused
  }, [x.held])
  const words = (
    <>
      {x.words}
      {!x.held && asks && '…'}
      {x.key && (
        // The key is a chip, apart from the words, so nobody reads it as the
        // end of them; a screen reader pauses before it.
        <>
          <span className="sr-only">,</span>
          <span className={s.apart}> </span>
          <span className={s.key}>{x.key}</span>
        </>
      )}
    </>
  )
  return (
    <li ref={ref} tabIndex={-1} className={s.slot} data-scope={x.scope} data-held={x.held ? '' : undefined} title={SCOPE_WORDS[x.scope]}>
      {x.held ? (
        <span className={s.holds}>
          <Check size={14} />
          <span>{words}</span>
        </span>
      ) : (
        children(words)
      )}
    </li>
  )
}

function GiveOne({ scope, host, busy, onClick, children }: { scope: string; host: string; busy: boolean; onClick: () => void; children: ReactNode }) {
  const at = useRef<HTMLElement | null>(null)
  useLayoutEffect(() => {
    const slot = at.current?.closest('li')
    return () => {
      if (slot?.contains(document.activeElement)) slot.dataset.focused = 'true'
    }
  }, [])
  return (
    <Button size="sm" className={s.give} icon={<Plus size={14} />} busy={busy} onClick={onClick} data-testid="connection-give" data-give={scope}>
      <span ref={at} className={s.words}>
        {children}
        <span className="sr-only">: allow it on {host}</span>
      </span>
    </Button>
  )
}

/** A stronger permission, given to one connection: asked once, in words (R95(a), revised). m is its row as the page has it now, which reread reads again after a refusal. */
export function GiveDialog({ m, scope, onClose, onDone, reread }: { m: ConnectionRow; scope: string; onClose: () => void; onDone: (text: string, added: string[]) => void; reread: () => Promise<void> }) {
  const idem = useIdemKey()
  const submit = useSubmit(async () => {
    try {
      await sendScopes(m, withScope(m, scope), idem)
    } catch (e) {
      void reread()
      throw e
    }
    onDone(givenWords(m, scope), [scope])
  })
  return (
    <Dialog
      title={`Permissions of ${m.host_label}`}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <GiveButton busy={submit.busy} onClick={() => void submit.run()}>
            Give this permission
          </GiveButton>
        </>
      }
    >
      <NotGiven host={m.host_label} error={submit.error} />
      <PermissionConfirm who={m.agent} powers={[scope]} note={inUse(m) ? AT_ONCE : undefined} />
    </Dialog>
  )
}
