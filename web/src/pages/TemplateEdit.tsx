// Editing a template (/w/:ws/templates/:key/edit, and New template at
// /w/:ws/templates/new; templates.md): one column of the template's fields
// and sections, at most 720 pixels wide. Each field is a row (its name,
// type, its type's own settings, and Required, Human only and Can't change
// once set), ordered with the kit's Reorder; a checklist field's items each
// carry their done-when (F7); sections are ordered the same way. What
// changes is the kit's Diff of the draft against the active version, live.
// Save version is the one primary, with Activate it now ticked by default; a
// version is never edited once saved, and Save makes the next one.
import { useEffect, useMemo, useState, type KeyboardEvent } from 'react'
import { useNavigate, useParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { useConfig } from '../api/queries'
import { invalidate, useApi } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { RedactedUnder } from '../components/RedactedUnder'
import { Plus, Trash } from '../icons'
import { COMPOSER_TYPES } from '../lib/entries'
import { redactedWithin } from '../lib/redacted'
import { editBody, FIELD_TYPES, mayEdit, newField, versionChanges, versionText, type TargetKind, type TemplateField, type TemplateSection } from '../lib/templates'
import { useIdemKey, useSubmit } from '../lib/useSubmit'
import { leaveThen, useDraft } from '../lib/drafts'
import { useSession } from '../session'
import { Button } from '../ui/Button'
import { Checkbox } from '../ui/Check'
import { Diff } from '../ui/Diff'
import { EmptyState } from '../ui/EmptyState'
import { Panel } from '../ui/Panel'
import { Reorder, reorderKey, useAnnouncer } from '../ui/Reorder'
import { Select } from '../ui/Select'
import { TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import { templateKeys, templateName } from './Templates'
import s from './Templates.module.css'

/** Moves one element of a list. */
function moved<T>(xs: readonly T[], from: number, to: number): T[] {
  const out = [...xs]
  const [x] = out.splice(from, 1)
  out.splice(to, 0, x)
  return out
}

let rowSeq = 0
const keyed = <T,>(x: T) => ({ k: `r${++rowSeq}`, x })

export function TemplateEditPage() {
  const { ws = '', key: routeKey } = useParams()
  const isNew = !routeKey
  const { membership } = useSession()
  const config = useConfig(ws)
  const one = useApi(ws && routeKey ? templateKeys.one(ws, routeKey) : null, () => call(() => api.GET('/v1/workspaces/{ws}/templates/{key}', { params: { path: { ws, key: routeKey! } } })))
  const editor = mayEdit(config.data?.config.templates?.editors, membership(ws)?.access)
  if (!editor) {
    return (
      <Page title="Templates">
        <EmptyState title="Only a template’s editors change it.">The workspace’s config names who may: its members, or its admins. Agents propose a version through the API.</EmptyState>
      </Page>
    )
  }
  if (!isNew && !one.data) return <Page title={templateName(routeKey ?? '')}><ProblemNotice error={one.error} title="The template could not be read." /></Page>
  return <Editor key={routeKey ?? 'new'} ws={ws} active={one.data?.template} types={config.data?.config.types ?? []} />
}

function Editor({ ws, active, types }: { ws: string; active?: import('../lib/templates').TemplateView; types: string[] }) {
  const navigate = useNavigate()
  const toast = useToast()
  const idem = useIdemKey()
  const [announce, live] = useAnnouncer()
  const [tkey, setTkey] = useState(active?.key ?? '')
  const [kind, setKind] = useState<TargetKind>(active?.target_kind ?? 'ticket')
  const [target, setTarget] = useState(active?.target ?? '')
  const [fields, setFields] = useState(() => (active?.fields ?? []).map((f) => keyed<TemplateField>({ ...f, items: f.items ? [...f.items] : f.items })))
  const [sections, setSections] = useState(() => (active?.sections ?? []).map((x) => keyed<TemplateSection>({ ...x })))
  const [activate, setActivate] = useState(true)
  // The version it began from, read again as a redaction left it: what nobody typed over lets go of the words.
  const [was, setWas] = useState(active)
  const [redacted, setRedacted] = useState(false)
  useEffect(() => {
    if (!active || !was || active === was || active.version !== was.version) return
    const texts = (t: Pick<typeof active, 'fields' | 'sections'>) => ({ fields: t.fields ?? [], sections: t.sections ?? [] })
    const r = redactedWithin(texts(was), texts(active), { fields: fields.map((f) => f.x), sections: sections.map((x) => x.x) })
    setWas(active)
    setFields(fields.map((f, i) => ({ ...f, x: r.draft.fields[i]! })))
    setSections(sections.map((x, i) => ({ ...x, x: r.draft.sections[i]! })))
    if (r.told) setRedacted(true)
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a read that arrives does this, never what is typed
  }, [active])
  const body = editBody(
    kind,
    target,
    fields.map((f) => f.x),
    sections.map((x) => x.x),
  )
  const changes = useMemo(() => versionChanges(active, body), [active, body])
  const setField = (i: number, p: Partial<TemplateField>) => setFields((fs) => fs.map((f, j) => (j === i ? { ...f, x: { ...f.x, ...p } } : f)))
  const setSection = (i: number, p: Partial<TemplateSection>) => setSections((xs) => xs.map((x, j) => (j === i ? { ...x, x: { ...x.x, ...p } } : x)))
  const targets = kind === 'ticket' ? types : kind === 'entry' ? [...COMPOSER_TYPES] : []

  const save = useSubmit(async () => {
    const k = tkey.trim()
    try {
      await call(() => api.POST('/v1/workspaces/{ws}/templates/{key}', { params: { path: { ws, key: k } }, body: { ...body, activate, idempotency_key: idem.get() } }))
      idem.settle()
      invalidate(templateKeys.list(ws))
      invalidate(templateKeys.one(ws, k))
      toast(`${templateName(k)}: a new version is saved${activate ? ' and active' : ''}.`, 'success')
      navigate(`/w/${ws}/templates/${k}`)
    } catch (e) {
      idem.settle(e)
      throw e
    }
  })
  useDraft((changes.length > 0 || (!active && tkey.trim() !== '')) && !save.busy)
  const conflict = save.error instanceof ApiError && save.error.code === 'version_conflict'
  const rowKeys = (i: number, n: number, name: string, move: (to: number) => void) => (e: KeyboardEvent) => reorderKey(e, i, n, name, move, announce)

  return (
    <Page
      title={active ? `Edit ${templateName(active.key)}` : 'New template'}
      crumbs={[{ label: 'Templates', to: `/w/${ws}/templates` }, { label: active?.key ?? 'New' }]}
      testid="template-edit-page"
    >
      {live}
      <form
        className={s.form}
        noValidate
        onSubmit={(e) => {
          e.preventDefault()
          void save.run()
        }}
      >
        <ProblemNotice error={save.error} title={conflict ? 'Another version was saved meanwhile.' : save.error instanceof ApiError && save.error.code === 'template_invalid' ? 'The template can’t be saved as it is.' : undefined} />
        {!active && <TextField label="Key" kind="handle" value={tkey} onChange={(e) => setTkey(e.target.value)} hint="How agents and New ticket name it: lower-case letters, digits and -." maxLength={40} data-testid="template-key" />}
        <div className={s.pair}>
          <Select
            label="Makes"
            value={kind}
            onChange={(e) => setKind(e.target.value as TargetKind)}
            options={[
              { value: 'ticket', label: 'A ticket' },
              { value: 'entry', label: 'An entry' },
              { value: 'decision', label: 'A decision' },
            ]}
            disabled={!!active}
          />
          {kind !== 'decision' && <Select label="Of type" value={target} onChange={(e) => setTarget(e.target.value)} options={[{ value: '', label: 'Choose…' }, ...targets.map((t) => ({ value: t }))]} />}
        </div>

        <fieldset className={s.group}>
          <legend>Fields</legend>
          {fields.map((f, i) => (
            <div key={f.k} className={s.frow} onKeyDown={rowKeys(i, fields.length, f.x.name || `field ${i + 1}`, (to) => setFields((fs) => moved(fs, i, to)))} data-testid="template-edit-field">
              <div className={s.fgrid}>
                <TextField label="Name" kind="handle" value={f.x.name} onChange={(e) => setField(i, { name: e.target.value })} className={s.mono} />
                <Select label="Type" value={f.x.type} onChange={(e) => setField(i, { ...newField(e.target.value as TemplateField['type']), name: f.x.name })} options={FIELD_TYPES} />
                {f.x.type === 'text' && <TextField label="At most" inputMode="numeric" value={f.x.max ? String(f.x.max) : ''} onChange={(e) => setField(i, { max: Number(e.target.value) || undefined })} />}
                {f.x.type === 'enum' && <TextField label="Values" value={(f.x.values ?? []).join(', ')} onChange={(e) => setField(i, { values: e.target.value.split(',').map((v) => v.trimStart()) })} hint="Commas between them; at most 16." />}
                {f.x.type === 'table' && <TextField label="Columns" value={(f.x.columns ?? []).join(', ')} onChange={(e) => setField(i, { columns: e.target.value.split(',').map((v) => v.trimStart()) })} />}
              </div>
              <div className={s.fchecks}>
                <Checkbox label="Required" checked={!!f.x.required} onChange={(e) => setField(i, { required: e.target.checked })} />
                <Checkbox label="Human only" checked={f.x.writable_by === 'human'} onChange={(e) => setField(i, { writable_by: e.target.checked ? 'human' : undefined })} />
                <Checkbox label="Can’t change once set" checked={!!f.x.immutable} onChange={(e) => setField(i, { immutable: e.target.checked })} />
                <span className={s.rowActs}>
                  <Reorder index={i} count={fields.length} name={f.x.name || `field ${i + 1}`} onMove={(to) => setFields((fs) => moved(fs, i, to))} announce={announce} />
                  <Button variant="ghost" size="sm" icon={<Trash size={14} />} onClick={() => setFields((fs) => fs.filter((_, j) => j !== i))} aria-label={`Remove ${f.x.name || `field ${i + 1}`}`}>
                    Remove
                  </Button>
                </span>
              </div>
              {f.x.type === 'checklist' && (
                <div className={s.items}>
                  {(f.x.items ?? []).map((it, j) => (
                    <div key={j} className={s.item} data-testid="template-edit-item">
                      <TextField label={`Item ${j + 1}`} value={it.text} onChange={(e) => setField(i, { items: (f.x.items ?? []).map((x, k) => (k === j ? { ...x, text: e.target.value } : x)) })} maxLength={120} />
                      <TextField
                        label="Done when"
                        value={it.done_when ?? ''}
                        onChange={(e) => setField(i, { items: (f.x.items ?? []).map((x, k) => (k === j ? { ...x, done_when: e.target.value } : x)) })}
                        maxLength={160}
                        hint="What must be true for this item to count as done; agents read it before they start."
                      />
                      <span className={s.rowActs}>
                        <Reorder index={j} count={(f.x.items ?? []).length} name={it.text || `item ${j + 1}`} onMove={(to) => setField(i, { items: moved(f.x.items ?? [], j, to) })} announce={announce} />
                        <Button variant="ghost" size="sm" icon={<Trash size={14} />} onClick={() => setField(i, { items: (f.x.items ?? []).filter((_, k) => k !== j) })} aria-label={`Remove item ${j + 1}`}>
                          Remove
                        </Button>
                      </span>
                    </div>
                  ))}
                  <Button variant="ghost" size="sm" icon={<Plus size={14} />} onClick={() => setField(i, { items: [...(f.x.items ?? []), { text: '' }] })} disabled={(f.x.items ?? []).length >= 10}>
                    Add an item
                  </Button>
                </div>
              )}
            </div>
          ))}
          <Button icon={<Plus size={14} />} onClick={() => setFields((fs) => [...fs, keyed(newField())])} disabled={fields.length >= 12} data-testid="template-add-field">
            Add a field
          </Button>
        </fieldset>

        <fieldset className={s.group}>
          <legend>Sections</legend>
          {sections.map((x, i) => (
            <div key={x.k} className={s.frow} onKeyDown={rowKeys(i, sections.length, x.x.heading || `section ${i + 1}`, (to) => setSections((xs) => moved(xs, i, to)))} data-testid="template-edit-section">
              <div className={s.fgrid}>
                <TextField label="Heading" value={x.x.heading} onChange={(e) => setSection(i, { heading: e.target.value })} maxLength={80} />
                <TextField label="Hint" value={x.x.hint ?? ''} onChange={(e) => setSection(i, { hint: e.target.value })} maxLength={240} />
              </div>
              <div className={s.fchecks}>
                <Checkbox label="Required" checked={!!x.x.required} onChange={(e) => setSection(i, { required: e.target.checked })} />
                <span className={s.rowActs}>
                  <Reorder index={i} count={sections.length} name={x.x.heading || `section ${i + 1}`} onMove={(to) => setSections((xs) => moved(xs, i, to))} announce={announce} />
                  <Button variant="ghost" size="sm" icon={<Trash size={14} />} onClick={() => setSections((xs) => xs.filter((_, j) => j !== i))} aria-label={`Remove ${x.x.heading || `section ${i + 1}`}`}>
                    Remove
                  </Button>
                </span>
              </div>
            </div>
          ))}
          <Button icon={<Plus size={14} />} onClick={() => setSections((xs) => [...xs, keyed<TemplateSection>({ heading: '' })])} disabled={sections.length >= 8} data-testid="template-add-section">
            Add a section
          </Button>
        </fieldset>

        <Panel title="What changes" testid="template-what-changes">
          <div className={s.pad}>
            <Diff changes={changes} label="What changes" paths unit={['line', 'lines']} beforeLabel={active ? `Active ${versionText(active.active_version, active.seed)}` : 'Before'} afterLabel="This draft" empty={active ? 'Nothing changes yet.' : 'An empty template.'} testId="template-draft-diff" />
          </div>
        </Panel>

        <RedactedUnder told={redacted} />
        <div className={s.foot}>
          <Button onClick={() => leaveThen(() => navigate(active ? `/w/${ws}/templates/${active.key}` : `/w/${ws}/templates`))}>Cancel</Button>
          <Checkbox label="Activate it now" checked={activate} onChange={(e) => setActivate(e.target.checked)} />
          <Button type="submit" variant="primary" busy={save.busy} disabled={!tkey.trim()} data-testid="template-save">
            Save version
          </Button>
        </div>
      </form>
    </Page>
  )
}
