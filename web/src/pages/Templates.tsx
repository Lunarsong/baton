// Templates (slice 4 plan, section 6; F7, R87; templates.md): the list at
// /w/:ws/templates, in Team's toolbar and table, and a template at
// /w/:ws/templates/:key, in the ticket page's two columns: its fields (a
// checklist's items with their done-when), its sections, and its versions in
// the side column, each with Diff against the active one and Activate. Who
// may change a template is templates.editors; anyone else, and every agent,
// sees the pages read-only, and agents propose through the API. Nothing is
// approved from a row (R64): a proposed version opens its card.
import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router'
import { api, call } from '../api/client'
import { useConfig } from '../api/queries'
import { invalidate, TRUST_UNHEARD, useApi } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { Plus } from '../icons'
import { agoShort, plural } from '../lib/format'
import { allPages } from '../lib/pages'
import { limiter } from '../lib/queue'
import { mayEdit, targetText, typeWords, versionChanges, versionText, type TemplateRow, type TemplateView } from '../lib/templates'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Button, ButtonLink } from '../ui/Button'
import { Dialog } from '../ui/Dialog'
import { Diff } from '../ui/Diff'
import { Disclosure } from '../ui/Disclosure'
import { EmptyState } from '../ui/EmptyState'
import { Panel } from '../ui/Panel'
import { TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import s from './Templates.module.css'

export const templateKeys = {
  list: (ws: string) => `template.list:${ws}`,
  one: (ws: string, key: string) => `template.get:${ws}:${key}`,
}

/** A template's key as a name: "bug-report" → "Bug report". */
export function templateName(key: string): string {
  const w = key.replace(/[-_]+/g, ' ').trim()
  return w ? w.charAt(0).toUpperCase() + w.slice(1) : key
}

export function useTemplates(ws: string | undefined) {
  return useApi(ws ? templateKeys.list(ws) : null, () => allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/templates', { params: { path: { ws: ws! }, query: { limit: 100, cursor } } })), 'templates'), { trust: TRUST_UNHEARD })
}

export function TemplatesPage() {
  const { ws = '' } = useParams()
  const { membership } = useSession()
  const config = useConfig(ws)
  const list = useTemplates(ws)
  const editor = mayEdit(config.data?.config.templates?.editors, membership(ws)?.access)
  const rows = newestFirst(list.data?.templates ?? [])
  const live = rows.filter((r) => r.state === 'active')
  const retired = rows.filter((r) => r.state === 'retired')
  return (
    <Page
      title="Templates"
      sub={membership(ws)?.name ?? ws}
      actions={
        editor ? (
          <ButtonLink to={`/w/${ws}/templates/new`} icon={<Plus size={14} />} data-testid="template-new">
            New template
          </ButtonLink>
        ) : undefined
      }
      testid="templates-page"
    >
      <div className={s.stack}>
      <ProblemNotice error={list.error} title="The templates could not be read." />
      <Panel label="Templates" testid="template-list">
        <TemplateTable ws={ws} rows={live} />
      </Panel>
      {retired.length > 0 && (
        <Disclosure summary={`Retired (${retired.length})`} testid="templates-retired">
          <Panel label="Retired templates">
            <TemplateTable ws={ws} rows={retired} muted />
          </Panel>
        </Disclosure>
      )}
      </div>
    </Page>
  )
}

/** The rows newest change first (templates.md), a seed nobody has changed after them by key. */
export function newestFirst(rows: TemplateRow[]): TemplateRow[] {
  return [...rows].sort((a, b) => (b.changed?.seq ?? 0) - (a.changed?.seq ?? 0) || a.key.localeCompare(b.key))
}

/** A row's last change: "lead · 26 Oct", or "Built in" for a seed nobody has changed. */
export function lastChange(r: TemplateRow, now = Date.now()): string {
  return r.changed ? `${r.changed.by.handle ?? 'someone'} · ${agoShort(r.changed.at, now)}` : 'Built in'
}

function TemplateTable({ ws, rows, muted }: { ws: string; rows: TemplateRow[]; muted?: boolean }) {
  return (
    <table className={s.table}>
      <thead>
        <tr>
          <th scope="col">Name</th>
          <th scope="col">Active version</th>
          <th scope="col">Last change</th>
          <th scope="col">
            <span className="sr-only">Proposed</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.key} className={muted ? s.muted : undefined} data-testid="template-row" data-key={r.key}>
            <td>
              <Link to={`/w/${ws}/templates/${r.key}`} className={s.name}>
                {templateName(r.key)}
              </Link>{' '}
              <code className={s.key}>{r.key}</code>
              <span className={s.meta}>
                {targetText(r.target_kind, r.target)} · {plural(r.fields, 'field')}, {plural(r.sections, 'section')}
              </span>
            </td>
            <td>
              <span className={s.cell}>{muted ? 'Retired' : versionText(r.active_version, r.seed && r.active_version === 0)}</span>
            </td>
            <td data-testid="template-changed">
              <span className={s.cell}>{lastChange(r)}</span>
            </td>
            <td className={s.end}>
              {(r.proposed ?? 0) > 0 && (
                <Badge tone="warning" testid="template-proposed">
                  {r.proposed} proposed
                </Badge>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

const readVersion = limiter(3)

export function TemplatePage() {
  const { ws = '', key = '' } = useParams()
  const { membership } = useSession()
  const config = useConfig(ws)
  const editor = mayEdit(config.data?.config.templates?.editors, membership(ws)?.access)
  const one = useApi(ws && key ? templateKeys.one(ws, key) : null, () => call(() => api.GET('/v1/workspaces/{ws}/templates/{key}', { params: { path: { ws, key } } })))
  const t = one.data?.template
  const row = (useTemplates(ws).data?.templates ?? []).find((r) => r.key === key)
  const [versions, setVersions] = useState<TemplateView[]>([])
  const [diffOf, setDiffOf] = useState<TemplateView>()
  const [activating, setActivating] = useState<TemplateView>()
  const [retiring, setRetiring] = useState(false)
  const proposals = useApi(ws ? `proposal.list:${ws}:template` : null, () => call(() => api.GET('/v1/proposals', { params: { query: { workspace: ws, limit: 50 } } })))

  // Every version, newest first: the active one is read; the others each by number.
  useEffect(() => {
    if (!t || !row) return
    let live = true
    // From the newest down to the first: a seed's first is its version 0.
    const low = row.seed ? 0 : 1
    const numbers = Array.from({ length: Math.max(0, row.latest - low + 1) }, (_, i) => row.latest - i)
    void Promise.all(
      numbers.map((n) =>
        n === t.version
          ? Promise.resolve(t)
          : readVersion(() => call(() => api.GET('/v1/workspaces/{ws}/templates/{key}', { params: { path: { ws, key }, query: { version: String(n) } } })).then((r) => r.template)),
      ),
    ).then(
      (vs) => live && setVersions(vs),
      () => {},
    )
    return () => {
      live = false
    }
  }, [t, row, ws, key])

  if (!t) {
    return (
      <Page title={templateName(key)} crumbs={[{ label: 'Templates', to: `/w/${ws}/templates` }, { label: key }]}>
        <ProblemNotice error={one.error} title="The template could not be read." />
      </Page>
    )
  }
  const active = versions.find((v) => v.version === t.active_version) ?? t
  const waiting = (proposals.data?.proposals ?? []).filter((p) => p.operation === 'template.edit' && p.what.includes(` ${key} `))
  const reload = () => {
    invalidate(templateKeys.one(ws, key))
    invalidate(templateKeys.list(ws))
  }
  return (
    <Page
      title={templateName(t.key)}
      crumbs={[{ label: 'Templates', to: `/w/${ws}/templates` }, { label: t.key }]}
      meta={
        <span className={s.meta} data-testid="template-facts">
          {targetText(t.target_kind, t.target)} · {versionText(t.active_version, t.seed)}, active
          {t.activated ? ` · activated by ${t.activated.by?.handle ?? ''} ${agoShort(t.activated.at, Date.now())}` : ''}
        </span>
      }
      actions={
        <>
          {t.target_kind === 'ticket' && <ButtonLink to={`/w/${ws}/new?template=${encodeURIComponent(t.key)}`}>Use this template</ButtonLink>}
          {editor && (
            <Button onClick={() => setRetiring(true)} data-testid="template-retire">
              Retire…
            </Button>
          )}
          {editor && (
            <ButtonLink variant="primary" to={`/w/${ws}/templates/${t.key}/edit`} data-testid="template-edit">
              Edit
            </ButtonLink>
          )}
        </>
      }
      testid="template-page"
    >
      <div className={s.cols}>
        <div className={s.main}>
          <Panel title="Fields" count={(active.fields ?? []).length} testid="template-fields">
            {(active.fields ?? []).length === 0 ? (
              <p className={s.none}>No fields</p>
            ) : (
              <table className={s.table}>
                <thead>
                  <tr>
                    <th scope="col">Name</th>
                    <th scope="col">Type</th>
                    <th scope="col">Required</th>
                    <th scope="col">Marks</th>
                  </tr>
                </thead>
                <tbody>
                  {(active.fields ?? []).map((f) => (
                    <FieldRow key={f.name} f={f} />
                  ))}
                </tbody>
              </table>
            )}
          </Panel>
          <Panel title="Sections" count={(active.sections ?? []).length} testid="template-sections">
            {(active.sections ?? []).length === 0 ? (
              <p className={s.none}>No sections</p>
            ) : (
              <ol className={s.sections}>
                {(active.sections ?? []).map((x) => (
                  <li key={x.heading}>
                    <b>## {x.heading}</b> {x.required && <span className={s.req}>Required</span>}
                    {x.hint && <span className={s.meta}>{x.hint}</span>}
                  </li>
                ))}
              </ol>
            )}
          </Panel>
        </div>
        <aside className={s.side} aria-label="Versions">
          <Panel title="Versions" count={versions.length} testid="template-versions">
            <ul className={s.versions}>
              {waiting.map((p) => (
                <li key={p.key} data-testid="template-proposal">
                  <span>
                    <Badge tone="warning">proposed</Badge> by {p.proposer} · {agoShort(p.proposed_at, Date.now())}
                  </span>
                  <Link to={`/p/${p.key}`}>Review</Link>
                </li>
              ))}
              {versions.map((v) => (
                <li key={v.version} data-testid="template-version" data-version={v.version}>
                  <span>
                    <b>{versionText(v.version, v.seed)}</b> <Badge tone={v.version === t.active_version ? 'success' : 'neutral'}>{v.version === t.active_version ? 'active' : v.state}</Badge>
                    {v.created && (
                      <span className={s.meta}>
                        {' '}
                        {v.created.by?.handle ?? ''} · {agoShort(v.created.at, Date.now())}
                      </span>
                    )}
                  </span>
                  <span className={s.vacts}>
                    {v.version !== t.active_version && (
                      <Button variant="ghost" size="sm" onClick={() => setDiffOf(v)} data-testid="template-diff">
                        Diff
                      </Button>
                    )}
                    {editor && v.version !== t.active_version && (
                      <Button size="sm" onClick={() => setActivating(v)} data-testid="template-activate">
                        Activate
                      </Button>
                    )}
                  </span>
                </li>
              ))}
            </ul>
          </Panel>
        </aside>
      </div>
      {diffOf && (
        <Dialog title={`${versionText(diffOf.version, diffOf.seed)} against the active ${versionText(t.active_version, t.seed)}`} onClose={() => setDiffOf(undefined)} wide testid="template-diff-dialog">
          <Diff changes={versionChanges(active, diffOf)} label="What changes" paths unit={['line', 'lines']} beforeLabel={`Active ${versionText(t.active_version)}`} afterLabel={versionText(diffOf.version)} testId="template-version-diff" />
        </Dialog>
      )}
      {activating && <ActivateDialog ws={ws} t={t} v={activating} onClose={() => setActivating(undefined)} onDone={reload} />}
      {retiring && <RetireDialog ws={ws} t={t} onClose={() => setRetiring(false)} onDone={reload} />}
    </Page>
  )
}

function FieldRow({ f }: { f: TemplateView['fields'] extends (infer X)[] | null ? X : never }) {
  return (
    <>
      <tr data-testid="template-field" data-field={f.name}>
        <td>
          <code>{f.name}</code>
          {f.doc && <span className={s.meta}>{f.doc}</span>}
        </td>
        <td>
          {typeWords(f.type)}
          {f.type === 'enum' && (
            <span className={s.chips}>
              {(f.values ?? []).map((v) => (
                <span key={v} className={s.chip}>
                  {v}
                </span>
              ))}
            </span>
          )}
          {f.type === 'table' && <span className={s.meta}>{(f.columns ?? []).join(', ')}</span>}
        </td>
        <td>{f.required ? 'Required' : ''}</td>
        <td>
          {f.writable_by === 'human' && <span className={s.perm}>Human only</span>}
          {f.immutable && <span className={s.perm}>Can’t change once set</span>}
        </td>
      </tr>
      {f.type === 'checklist' && (f.items ?? []).length > 0 && (
        <tr className={s.itemsRow}>
          <td colSpan={4}>
            <ul data-testid="template-items">
              {(f.items ?? []).map((it, i) => (
                <li key={i}>
                  {it.text}
                  {it.done_when && <span className={s.meta}>Done when {it.done_when}</span>}
                </li>
              ))}
            </ul>
          </td>
        </tr>
      )}
    </>
  )
}

function ActivateDialog({ ws, t, v, onClose, onDone }: { ws: string; t: TemplateView; v: TemplateView; onClose: () => void; onDone: () => void }) {
  const idem = useIdemKey()
  const toast = useToast()
  const go = useSubmit(async () => {
    try {
      await call(() => api.POST('/v1/workspaces/{ws}/templates/{key}/activate', { params: { path: { ws, key: t.key } }, body: { version: v.version, expected_version: t.row_version, idempotency_key: idem.get() } }))
      idem.settle()
      toast(`${templateName(t.key)} ${versionText(v.version)} is active.`, 'success')
      onDone()
      onClose()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  return (
    <Dialog
      title={`Activate ${versionText(v.version)}?`}
      onClose={onClose}
      testid="template-activate-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="primary" busy={go.busy} onClick={() => void go.run()}>
            Activate {versionText(v.version)}
          </Button>
        </>
      }
    >
      <ProblemNotice error={go.error} />
      <p>
        {t.target_kind === 'ticket' ? 'Tickets' : t.target_kind === 'entry' ? 'Entries' : 'Decisions'} created from now on use {versionText(v.version)}. Those already created keep {versionText(t.active_version)}.
      </p>
    </Dialog>
  )
}

function RetireDialog({ ws, t, onClose, onDone }: { ws: string; t: TemplateView; onClose: () => void; onDone: () => void }) {
  const idem = useIdemKey()
  const toast = useToast()
  const [reason, setReason] = useState('')
  const go = useSubmit(async () => {
    try {
      await call(() => api.POST('/v1/workspaces/{ws}/templates/{key}/retire', { params: { path: { ws, key: t.key } }, body: { reason: reason.trim() || undefined, expected_version: t.row_version, idempotency_key: idem.get() } }))
      idem.settle()
      toast(`${templateName(t.key)} is retired.`, 'success')
      onDone()
      onClose()
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  return (
    <Dialog
      title={`Retire ${templateName(t.key)}?`}
      onClose={onClose}
      dirty={reason.trim() !== '' && !go.busy}
      testid="template-retire-dialog"
      footer={
        <>
          <Button onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant="danger" busy={go.busy} onClick={() => void go.run()}>
            Retire it
          </Button>
        </>
      }
    >
      <ProblemNotice error={go.error} />
      <p>Nothing new is created from it. What was created from it keeps its version.</p>
      <TextField label="Why (optional)" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} />
    </Dialog>
  )
}

/** Nothing to show yet: a template that is not there. */
export function NoTemplate({ ws }: { ws: string }) {
  return (
    <EmptyState title="No such template." action={<Link to={`/w/${ws}/templates`}>All templates</Link>}>
      It may have been retired.
    </EmptyState>
  )
}
