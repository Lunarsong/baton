// Personal tokens (plan section 6): create (shown once), list with last use
// (including uses not yet flushed), revoke. A personal token only starts
// human CLI sessions, which never pass the human-only floor. A token.list
// row cut to its budget (appendix C2; slice 1 ruling R14) says how many
// workspaces it left out, and token.get shows it whole.
import { useEffect, useState, type FormEvent } from 'react'
import { api, call } from '../api/client'
import { keys } from '../api/queries'
import type { TokenCreateOut, TokenView } from '../api/types'
import { useApi } from '../api/useApi'
import { CheckList } from '../components/CheckList'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { Secret, ShownOnce } from '../components/Secret'
import { ListShortfall, ShowWhole, useWholeRows } from '../components/Whole'
import { Plus } from '../icons'
import { lastWs } from '../lib/current'
import { ago, dateTime, plural, shortId, until } from '../lib/format'
import { useNow } from '../lib/hooks'
import { allPages, moreThanShown } from '../lib/pages'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useMe } from '../session'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { EmptyState } from '../ui/EmptyState'
import { Loading } from '../ui/Spinner'
import { Table } from '../ui/Table'
import { TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import f from './Forms.module.css'
import { ReasonDialog } from './team/Connections'
import { ShortId } from '../ui/ShortId'
import { SCOPE_WORDS } from '../lib/approvals'

/** How a personal token starts a session; FILE and LABEL are the reader's. */
const SESSION_COMMAND = 'baton session start --token-file FILE --host-label LABEL'

const tokenKey = (t: TokenView) => t.id

/** A token.list row whole: token.get, which a cut row names. */
async function wholeToken(t: TokenView): Promise<TokenView> {
  return (await call(() => api.GET('/v1/me/tokens/{id}', { params: { path: { id: t.id } } }))).token
}

export function MeTokensPage() {
  const now = useNow(5000)
  const toast = useToast()
  const tokens = useApi(keys.tokens, () => allPages((cursor?: string) => call(() => api.GET('/v1/me/tokens', { params: { query: { limit: 200, cursor } } })), 'tokens'))
  const whole = useWholeRows<TokenView>(tokenKey, wholeToken)
  const [creating, setCreating] = useState(false)
  const [created, setCreated] = useState<TokenCreateOut>()
  const [revoking, setRevoking] = useState<TokenView>()
  const reload = tokens.reload

  // Last use changes as the token is used elsewhere.
  useEffect(() => {
    const t = setInterval(() => void reload(), 5000)
    return () => clearInterval(t)
  }, [reload])

  const list = whole.show(tokens.data?.tokens ?? [])
  return (
    <Page
      title="Personal tokens"
      sub="A token starts command-line sessions as you. They write as you, but can’t do what only a human may do."
      actions={
        <Button variant="primary" icon={<Plus size={14} />} onClick={() => setCreating(true)}>
          Create token
        </Button>
      }
    >
      <ProblemNotice error={whole.error} />
      <ListShortfall shown={list.length} page={tokens.data} />
      {tokens.loading && !tokens.data ? (
        <Loading what="Loading tokens" />
      ) : (
        <Table
          rows={list}
          rowKey={(t) => t.id}
          error={tokens.error}
          what="Your tokens"
          onRetry={() => tokens.reload()}
          empty={<EmptyState title="No tokens yet.">Create one to use the CLI as yourself.</EmptyState>}
          columns={[
            { key: 'label', header: 'Label', role: 'primary', render: (t) => <strong data-testid="token-label">{t.label}</strong> },
            { key: 'id', header: 'Id', role: 'meta', render: (t) => <ShortId id={t.id} label="Token" /> },
            {
              key: 'scope',
              header: 'Workspaces and permissions',
              // On a phone a token reads as Team's and Server admin's cards do:
              // its label, then one meta line (round 2, R2-14).
              role: 'meta',
              render: (t) => (
                <span className={f.inline}>
                  {(t.workspaces ?? []).join(', ')}
                  {/* Each permission as the blend's .perm chip. */}
                  {(t.scopes ?? []).map((sc) => (
                    <span key={sc} className={f.perm}>
                      {sc}
                    </span>
                  ))}
                  {t.truncated && (
                    <ShowWhole
                      more={moreThanShown((t.workspaces ?? []).length, t.workspaces_count)}
                      what={`workspaces of ${t.label}`}
                      busy={whole.busyKey === t.id}
                      onClick={() => void whole.fetchWhole(t)}
                    />
                  )}
                </span>
              ),
            },
            {
              key: 'use',
              header: 'Last used',
              render: (t) => (
                <span data-testid="token-last-use">
                  {t.last_use ? `${ago(t.last_use.at, now)}${t.last_use.address ? ` from ${t.last_use.address}` : ''}${t.last_use.install_id ? ` · install ${shortId(t.last_use.install_id)}` : ''}` : 'never'}
                </span>
              ),
            },
            {
              key: 'state',
              header: 'State',
              role: 'meta',
              render: (t) =>
                t.revoked_at ? (
                  <Badge tone="danger">revoked {ago(t.revoked_at, now)}</Badge>
                ) : t.expires_at <= now ? (
                  <Badge>expired</Badge>
                ) : (
                  <span title={dateTime(t.expires_at)}>expires {until(t.expires_at, now)}</span>
                ),
            },
            {
              key: 'act',
              header: '',
              label: 'Actions',
              role: 'actions',
              render: (t) =>
                !t.revoked_at && t.expires_at > now ? (
                  <Button size="sm" variant="ghost" data-tone="danger" onClick={() => setRevoking(t)}>
                    Revoke
                  </Button>
                ) : null,
            },
          ]}
        />
      )}
      {/* Under the table, the command that starts a session with a token,
          a block to copy, not inside a sentence (audit F28). */}
      <div className={f.under}>
        <Secret label="Start a session with a token" value={SESSION_COMMAND} oneLine testId="tokens-command" />
      </div>
      {creating && (
        <CreateTokenDialog
          onClose={() => setCreating(false)}
          onCreated={(r) => {
            setCreating(false)
            setCreated(r)
            void reload()
          }}
        />
      )}
      {created && (
        <Dialog title={`Token “${created.token.label}”`} onClose={() => setCreated(undefined)} wide footer={<Button onClick={() => setCreated(undefined)}>Done</Button>}>
          <ShownOnce />
          <Secret label="Personal token" value={created.personal_token} testId="personal-token" />
          <p>Save it to a file only you can read, then start a session with it:</p>
          {/* A command to copy, on one line, never broken at a hyphen (audit F28). */}
          <Secret label="Command" value={SESSION_COMMAND} oneLine testId="token-command" />
        </Dialog>
      )}
      {revoking && (
        <ReasonDialog
          title={`Revoke “${revoking.label}”`}
          lead="The token stops working at once, and the CLI sessions it started end."
          action="Revoke token"
          onClose={() => setRevoking(undefined)}
          send={async (reason) => {
            const r = await call(() => api.POST('/v1/tokens/{id}/revoke', { params: { path: { id: revoking.id } }, body: { reason } }))
            toast(`Token revoked; ${plural(r.sessions_ended, 'session')} ended.`, 'success')
            setRevoking(undefined)
            void reload()
          }}
        />
      )}
    </Page>
  )
}

function CreateTokenDialog({ onClose, onCreated }: { onClose: () => void; onCreated: (r: TokenCreateOut) => void }) {
  const me = useMe()
  const idem = useIdemKey()
  const mine = me.memberships
  const [label, setLabel] = useState('')
  // The workspace in use is checked to start with, as the only one is.
  const current = lastWs(me.person.handle)
  const [wss, setWss] = useState<string[]>(
    mine.length === 1 ? [mine[0].workspace] : mine.some((m) => m.workspace === current) && current ? [current] : [],
  )
  const [scopes, setScopes] = useState<string[]>(['read', 'write'])
  const [days, setDays] = useState('30')
  const [checked, setChecked] = useState(false)
  const daysError = !(Number(days) >= 1 && Number(days) <= 365) ? '1 to 365 days.' : ''

  const submit = useSubmit(async () => {
    try {
      const r = await call(() =>
        api.POST('/v1/me/tokens', {
          body: { label: label.trim(), workspaces: wss, scopes: scopes as ('read' | 'write' | 'decide')[], expires_in_days: Number(days), idempotency_key: idem.get() },
        }),
      )
      idem.settle()
      onCreated(r)
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (label.trim() && wss.length && scopes.length && !daysError) void submit.run()
  }

  return (
    <Dialog
      title="Create a personal token"
      onClose={onClose}
      fill
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" form="create-token" variant="primary" busy={submit.busy}>
            Create token
          </Button>
        </>
      }
    >
      <form id="create-token" onSubmit={onSubmit} noValidate>
        <ProblemNotice error={submit.error} />
        <TextField label="Label" name="label" value={label} onChange={(e) => setLabel(e.target.value)} maxLength={80} placeholder="e.g. laptop CLI" error={checked && !label.trim() ? 'Required.' : undefined} />
        <CheckList
          legend="Workspaces"
          items={mine.map((m) => ({ value: m.workspace, label: `${m.workspace}${m.name ? ` · ${m.name}` : ''}` }))}
          value={wss}
          onChange={setWss}
          hint="Some of your own workspaces."
          error={checked && wss.length === 0 ? 'Choose at least one workspace.' : undefined}
        />
        <CheckList
          legend="Permissions"
          // The permission list every picker uses, each with its words under
          // it; decide keeps the token's own note (round 1, R1-62).
          items={(['read', 'write', 'attach', 'decide'] as const).map((sc) => ({ value: sc, label: sc, hint: sc === 'decide' ? `${SCOPE_WORDS[sc]} Only where the workspace lets tokens answer.` : SCOPE_WORDS[sc] }))}
          value={scopes}
          onChange={setScopes}
          error={checked && scopes.length === 0 ? 'Choose at least one permission.' : undefined}
        />
        <TextField label="Expires after (days)" name="expires_in_days" inputMode="numeric" value={days} onChange={(e) => setDays(e.target.value)} hint="At most a year." error={checked ? daysError || undefined : undefined} />
      </form>
    </Dialog>
  )
}
