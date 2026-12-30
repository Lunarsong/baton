// A template's proposed version on the follow-up's card (templates.md, A
// template proposal; R64): the version read-only, as the template page's
// Fields and Sections, and the kit's Diff against the active version, the
// stale case saying what moved. Only the card approves; nothing here does.
// An allowed text's proposal shows the entry as the Lint page's Allowed row
// does: the text in mono, its kind, the rule it would pass and the reason,
// never a matched text from a write.
import { api, ApiError, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { Markdown } from '../../components/Markdown'
import { versionChanges, typeWords, type TemplateField, type TemplateSection, type TargetKind } from '../../lib/templates'
import { targetText, versionText } from '../../lib/templates'
import { Alert } from '../../ui/Alert'
import { Diff } from '../../ui/Diff'
import s from './Approve.module.css'
import { KeyText } from '../../components/KeyText'

interface Body {
  target_kind?: TargetKind
  target?: string
  fields?: TemplateField[] | null
  sections?: TemplateSection[] | null
  activate?: boolean
  pattern?: string
  kind?: string
  rule?: string
  reason?: string
}

export function TemplateProposal({ ws, tkey, body, Title }: { ws?: string; tkey?: string; body: unknown; Title: 'h2' | 'h3' }) {
  const b = (body ?? {}) as Body
  const active = useApi(ws && tkey ? `template.get:${ws}:${tkey}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/templates/{key}', { params: { path: { ws: ws!, key: tkey! } } })))
  const t = active.data?.template
  // A template the workspace does not have yet: the proposal writes its first version.
  const none = active.error instanceof ApiError && active.error.status === 404
  return (
    <div data-testid="template-proposal-card">
      <Title className={s.partTitle}>The version</Title>
      <p className={s.muted}>
        {targetText(b.target_kind ?? 'ticket', b.target)}
        {b.activate === false ? ' · approving keeps the active version; it is activated later' : ' · approving also makes it the active version'}
      </p>
      {(b.fields ?? []).length > 0 && (
        <ul className={s.tplList} aria-label="Fields">
          {(b.fields ?? []).map((f) => (
            <li key={f.name}>
              <code>{f.name}</code> {typeWords(f.type)}
              {f.required ? ' · Required' : ''}
              {f.writable_by === 'human' ? ' · Human only' : ''}
              {f.immutable ? ' · Can’t change once set' : ''}
              {f.type === 'checklist' &&
                (f.items ?? []).map((it, i) => (
                  <span key={i} className={s.tplItem}>
                    {it.text}
                    {it.done_when ? ` · Done when ${it.done_when}` : ''}
                  </span>
                ))}
            </li>
          ))}
        </ul>
      )}
      {(b.sections ?? []).length > 0 && (
        <ul className={s.tplList} aria-label="Sections">
          {(b.sections ?? []).map((x) => (
            <li key={x.heading}>
              <b>{x.heading}</b>
              {x.required ? ' · Required' : ''}
              {x.hint && <Markdown text={x.hint} compact />}
            </li>
          ))}
        </ul>
      )}
      <Title className={s.partTitle}>{none ? 'Its first version' : `Against the active ${t ? versionText(t.active_version, t.seed) : 'version'}`}</Title>
      {none ? <p className={s.muted}>This template has no version yet, so all of it is new.</p> : active.error ? <Alert tone="warning">The active version could not be read, so the changes are not shown.</Alert> : <Diff changes={versionChanges(t, { fields: b.fields ?? [], sections: b.sections ?? [] })} label="What changes" paths unit={['line', 'lines']} testId="template-proposal-diff" />}
    </div>
  )
}

export function AllowProposal({ body, Title }: { body: unknown; Title: 'h2' | 'h3' }) {
  const b = (body ?? {}) as Body
  const wide = b.kind === 're2' && /^\^?\/?[^/]{0,4}(\.\*|\.\+)/.test(b.pattern ?? '')
  return (
    <div data-testid="allow-proposal-card">
      <Title className={s.partTitle}>What it lets through</Title>
      <dl className={s.factsDl}>
        <div>
          <dt>Text</dt>
          <dd>
            <code>{b.pattern}</code> {b.kind === 're2' ? '(a pattern)' : '(literal text)'}
          </dd>
        </div>
        <div>
          <dt>Past the rule</dt>
          <dd>
            <code>{b.rule}</code>
          </dd>
        </div>
        <div>
          <dt>Why</dt>
          <dd>{b.reason && <KeyText text={b.reason} />}</dd>
        </div>
      </dl>
      {wide && <Alert tone="warning">This pattern allows a wide range of text; a narrower one is safer.</Alert>}
    </div>
  )
}
