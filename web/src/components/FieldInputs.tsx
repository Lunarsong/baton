import { useId } from 'react'
import { Close, Plus } from '../icons'
import { fieldLabel, limitText } from '../lib/format'
import type { FieldInput as Value, FieldSpec, TableRows } from '../lib/workflow'
import { Button } from '../ui/Button'
import { useMentionable } from '../lib/useMentionable'
import { MarkdownEditor } from '../ui/MarkdownEditor'
import { Select } from '../ui/Select'
import { TextArea, TextField } from '../ui/TextField'
import s from './FieldInputs.module.css'

export interface FieldInputProps {
  spec: FieldSpec
  value: Value
  onChange: (v: Value) => void
  error?: string
  /** The label, when it should differ from the field's name. */
  label?: string
  /** The ticket's workspace: typing "@" in a summary field offers its members. */
  ws?: string
}

/** One ticket field's input, typed from the config: text, revision, url, reference, enum or table; or a summary field, as markdown. */
export function FieldInput({ spec, value, onChange, error, label, ws }: FieldInputProps) {
  const name = label ?? (spec.kind === 'reason' ? 'Reason' : fieldLabel(spec.name))
  const offered = useMentionable(spec.kind === 'summary' ? ws : undefined)
  // Plain sentences, each ending in a full stop. The server's type text
  // ("revision: 7 to 40 hex characters") is not shown: a placeholder, the
  // table's columns or the counter already say it.
  const hint = [spec.kind === 'reason' ? 'Recorded with the move.' : '', spec.humanOnly ? 'Only a human may set it.' : '']
    .filter(Boolean)
    .join(' ')
  switch (spec.kind) {
    case 'table':
      return <TableEditor spec={spec} rows={value as TableRows} onChange={onChange} error={error} label={name} />
    case 'enum':
      return (
        <Select
          label={name}
          name={spec.path}
          value={value as string}
          onChange={(e) => onChange(e.target.value)}
          options={[{ value: '', label: 'Choose…' }, ...(spec.values ?? []).map((v) => ({ value: v }))]}
          hint={hint || undefined}
          error={error}
        />
      )
    case 'summary': {
      // A summary field a move asks for: markdown, in the shared editor (ruling R52).
      const v = value as string
      return (
        <MarkdownEditor
          apiField={`ticket.transition ${spec.path}`}
          variant={spec.name === 'notes' ? 'block' : 'inline'}
          label={name}
          name={spec.path}
          value={v}
          onChange={(t) => onChange(t)}
          rows={spec.name === 'notes' ? 4 : 2}
          members={ws ? offered : undefined}
          hint={[hint, spec.max ? limitText(spec.max - [...v].length, spec.max) : ''].filter(Boolean).join(' ') || undefined}
          error={error}
        />
      )
    }
    case 'revision':
      return (
        <TextField
          label={name}
          name={spec.path}
          className={s.mono}
          value={value as string}
          onChange={(e) => onChange(e.target.value)}
          placeholder="7 to 40 hexadecimal characters"
          autoCapitalize="none"
          spellCheck={false}
          maxLength={40}
          hint={hint || undefined}
          error={error}
        />
      )
    case 'reference':
      // Where the work's result is (R208): a revision, an address, an
      // entry or attachment of the ticket, or a tag.
      return (
        <TextField
          label={name}
          name={spec.path}
          className={s.mono}
          value={value as string}
          onChange={(e) => onChange(e.target.value)}
          placeholder="A revision, address, e_… or tag"
          autoCapitalize="none"
          spellCheck={false}
          maxLength={2000}
          hint={hint || undefined}
          error={error}
        />
      )
    case 'url':
      return (
        <TextField
          label={name}
          name={spec.path}
          type="url"
          value={value as string}
          onChange={(e) => onChange(e.target.value)}
          placeholder="https://…"
          hint={hint || undefined}
          error={error}
        />
      )
    default: {
      const v = value as string
      const max = spec.max || (spec.kind === 'reason' ? 200 : undefined)
      // The kit's one counter sentence (round 1, R1-53).
      const count = max ? limitText(max - [...v].length, max) : ''
      return (
        <TextArea
          label={name}
          name={spec.path}
          value={v}
          onChange={(e) => onChange(e.target.value)}
          rows={3}
          hint={[hint, count].filter(Boolean).join(' ') || undefined}
          error={error}
        />
      )
    }
  }
}

function TableEditor({ spec, rows, onChange, error, label }: { spec: FieldSpec; rows: TableRows; onChange: (v: Value) => void; error?: string; label: string }) {
  const id = useId()
  const cols = spec.columns ?? []
  const set = (i: number, col: string, v: string) => onChange(rows.map((r, j) => (j === i ? { ...r, [col]: v } : r)))
  const add = () => onChange([...rows, Object.fromEntries(cols.map((c) => [c, '']))])
  const remove = (i: number) => onChange(rows.length > 1 ? rows.filter((_, j) => j !== i) : [Object.fromEntries(cols.map((c) => [c, '']))])
  return (
    <fieldset className={s.table} aria-describedby={error ? `${id}-error` : undefined} data-field={spec.path}>
      <legend className={s.legend}>{label}</legend>
      <div className={s.rows}>
        {rows.map((r, i) => (
          <div key={i} className={s.row}>
            {cols.map((c) => (
              <TextField
                key={c}
                label={`${fieldLabel(c)}, row ${i + 1}`}
                hideLabel={i > 0}
                className={s.cell}
                name={`${spec.path}[${i}].${c}`}
                value={r[c] ?? ''}
                onChange={(e) => set(i, c, e.target.value)}
                placeholder={fieldLabel(c)}
                aria-invalid={error && i === 0 ? true : undefined}
              />
            ))}
            <Button variant="ghost" size="sm" className={s.remove} icon={<Close size={14} />} aria-label={`Remove row ${i + 1}`} onClick={() => remove(i)}>
              {/* On a phone the button says what it does, at the row's end (round 1, R1-81). */}
              <span className={s.removeWords} aria-hidden="true">
                Remove row
              </span>
            </Button>
          </div>
        ))}
      </div>
      <Button size="sm" icon={<Plus size={14} />} onClick={add} disabled={rows.length >= 50}>
        Add row
      </Button>
      {error && (
        <div id={`${id}-error`} className={s.error}>
          {error}
        </div>
      )}
    </fieldset>
  )
}
