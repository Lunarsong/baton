// Templates as the pages show them (slice 4 plan, sections 2 and 6; F7, R87;
// templates.md): what a template makes in words, its fields and sections as
// lines the kit's Diff compares, the description a ticket starts with from
// its sections, and who may change one (templates.editors).
import type { components } from '../api/schema'
import { keyedChanges, type DiffChange } from './diff'

export type TemplateRow = components['schemas']['TemplateRow']
export type TemplateView = components['schemas']['TemplateView']
export type TemplateField = components['schemas']['TemplateField']
export type TemplateSection = components['schemas']['TemplateSection']
export type TemplateItem = components['schemas']['TemplateItem']
export type TargetKind = TemplateRow['target_kind']

/** "a ticket of type bug", "an entry of type hand-off", "a decision". */
export function targetText(kind: TargetKind, target?: string): string {
  if (kind === 'decision') return 'a decision'
  const what = kind === 'ticket' ? 'a ticket' : 'an entry'
  return target ? `${what} of type ${target}` : what
}

/** A version in words: "v2 active", "v0 · built in". */
export function versionText(v: number, seed?: boolean): string {
  return seed || v === 0 ? 'v0 · built in' : `v${v}`
}

export const FIELD_TYPES: { value: TemplateField['type']; label: string }[] = [
  { value: 'text', label: 'Text' },
  { value: 'number', label: 'Number' },
  { value: 'enum', label: 'One of a list' },
  { value: 'url', label: 'Web address' },
  { value: 'revision', label: 'Revision' },
  { value: 'reference', label: 'Reference' },
  { value: 'table', label: 'Table' },
  { value: 'checklist', label: 'Checklist' },
]

export function typeWords(t: TemplateField['type']): string {
  return FIELD_TYPES.find((x) => x.value === t)?.label ?? t
}

/** A field as one line for the Diff: its type, marks and limits. */
export function fieldLine(f: TemplateField): string {
  const parts: string[] = [typeWords(f.type)]
  if (f.type === 'enum' && f.values?.length) parts.push(f.values.join(' | '))
  if (f.type === 'table' && f.columns?.length) parts.push(`columns ${f.columns.join(', ')}`)
  if (f.max) parts.push(`at most ${f.max}`)
  if (f.required) parts.push('required')
  if (f.writable_by === 'human') parts.push('human only')
  if (f.immutable) parts.push('can’t change once set')
  if (f.type === 'checklist') for (const it of f.items ?? []) parts.push(`item “${it.text}”${it.done_when ? ` done when “${it.done_when}”` : ''}`)
  if (f.doc) parts.push(f.doc)
  return parts.join(' · ')
}

/** A section as one line for the Diff. */
export function sectionLine(s: TemplateSection): string {
  return [s.required ? 'required' : 'optional', s.hint ?? ''].filter(Boolean).join(' · ')
}

/** Two versions as the Diff's rows: fields by name, then sections by heading. */
export function versionChanges(before: Pick<TemplateView, 'fields' | 'sections'> | undefined, after: Pick<TemplateView, 'fields' | 'sections'>): DiffChange[] {
  const fields = (v?: Pick<TemplateView, 'fields'>) => new Map((v?.fields ?? []).map((f) => [`field ${f.name}`, fieldLine(f)]))
  const sections = (v?: Pick<TemplateView, 'sections'>) => new Map((v?.sections ?? []).map((s) => [`## ${s.heading}`, sectionLine(s)]))
  return [...keyedChanges(fields(before), fields(after)), ...keyedChanges(sections(before), sections(after))]
}

/** The description a ticket from the template starts with: each section's heading, its hint as a line under it. */
export function descriptionFrom(sections: readonly TemplateSection[] | null | undefined): string {
  return (sections ?? []).map((s) => `## ${s.heading}\n\n`).join('')
}

/** The checklist items a ticket from the template starts with (F7). */
export function startingItems(fields: readonly TemplateField[] | null | undefined): TemplateItem[] {
  return (fields ?? []).filter((f) => f.type === 'checklist').flatMap((f) => f.items ?? [])
}

/**
 * Whether the viewer may change a workspace's templates (templates.editors):
 * human members by default, or admins when the config says so. A viewer and
 * every agent see the pages read-only; agents propose through the API.
 */
export function mayEdit(editors: 'members' | 'admins' | undefined, access: string | undefined): boolean {
  if (access === 'admin') return true
  return (editors ?? 'members') === 'members' && access === 'member'
}

/** An empty field of a type, as the editor adds one. */
export function newField(type: TemplateField['type'] = 'text'): TemplateField {
  return { name: '', type, ...(type === 'checklist' ? { items: [{ text: '' }] } : {}), ...(type === 'enum' ? { values: [] } : {}) }
}

/** A template's body for template.edit: the fields and sections, trimmed, without empty rows. */
export function editBody(kind: TargetKind, target: string | undefined, fields: TemplateField[], sections: TemplateSection[]) {
  const clean = (f: TemplateField): TemplateField => {
    const out: TemplateField = { name: f.name.trim(), type: f.type }
    if (f.doc?.trim()) out.doc = f.doc.trim()
    if (f.required) out.required = true
    if (f.immutable) out.immutable = true
    if (f.writable_by === 'human') out.writable_by = 'human'
    if (f.type === 'text' && f.max) out.max = f.max
    if (f.type === 'enum') out.values = (f.values ?? []).map((v) => v.trim()).filter(Boolean)
    if (f.type === 'table') out.columns = (f.columns ?? []).map((v) => v.trim()).filter(Boolean)
    if (f.type === 'checklist') out.items = (f.items ?? []).filter((it) => it.text.trim()).map((it) => ({ text: it.text.trim(), ...(it.done_when?.trim() ? { done_when: it.done_when.trim() } : {}) }))
    return out
  }
  return {
    target_kind: kind,
    ...(kind !== 'decision' && target ? { target } : {}),
    fields: fields.filter((f) => f.name.trim()).map(clean),
    sections: sections.filter((s) => s.heading.trim()).map((s) => ({ heading: s.heading.trim(), ...(s.required ? { required: true } : {}), ...(s.hint?.trim() ? { hint: s.hint.trim() } : {}) })),
  }
}
