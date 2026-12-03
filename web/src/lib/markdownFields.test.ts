// Ruling R52: every field the API calls markdown is edited with the one
// editor. The schema's list (format: markdown in api/openapi.json's request
// bodies) must be the manifest's, and every control bound to one must be a
// <MarkdownEditor>.
import { describe, expect, it } from 'vitest'
import openapi from '../../../api/openapi.json?raw'
import { MARKDOWN_FIELDS } from './markdownFields'

const spec = JSON.parse(openapi)

/** The UI's source files, by path from web/ ("src/pages/Ticket.tsx"), tests left out. */
const sourceFiles = Object.entries(import.meta.glob(['../**/*.ts', '../**/*.tsx', '!../**/*.test.ts', '!../**/*.test.tsx', '!../api/schema.d.ts'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>).map(
  ([k, src]) => ({ file: k.replace(/^\.\.\//, 'src/'), src }),
)

type Schema = Record<string, unknown> & { $ref?: string; properties?: Record<string, Schema>; items?: Schema; format?: string }

function resolve(s: Schema): Schema {
  let x = s
  for (let i = 0; x.$ref && i < 20; i++) x = spec.components.schemas[x.$ref.split('/').pop()!]
  return x
}

function walk(s: Schema, path: string, out: Set<string>, depth = 0) {
  if (depth > 12) return
  const x = resolve(s)
  if (x.format === 'markdown') out.add(path)
  for (const [k, v] of Object.entries(x.properties ?? {})) walk(v, path ? `${path}.${k}` : k, out, depth + 1)
  if (x.items) walk(x.items, `${path}[]`, out, depth + 1)
  for (const k of ['allOf', 'anyOf', 'oneOf']) for (const v of (x[k] as Schema[] | undefined) ?? []) walk(v, path, out, depth + 1)
}

/** Every markdown field of every request body, as "<operation> <path>". */
function schemaMarkdownFields(): string[] {
  const out = new Set<string>()
  for (const ops of Object.values(spec.paths as Record<string, Record<string, { operationId: string; requestBody?: { content: Record<string, { schema: Schema }> } }>>)) {
    for (const op of Object.values(ops)) {
      const body = op.requestBody?.content?.['application/json']?.schema
      if (!body) continue
      const paths = new Set<string>()
      walk(body, '', paths)
      for (const p of paths) out.add(`${op.operationId} ${p}`)
    }
  }
  return [...out].sort()
}

/** Each apiField in the UI's source: the element it is on, its file, and the keys it can name. */
function bindings() {
  const out: { element: string; file: string; value: string; matches: (key: string) => boolean }[] = []
  for (const { file: rel, src } of sourceFiles) {
    for (const m of src.matchAll(/apiField=(?:"([^"]*)"|\{`([^`]*)`\})/g)) {
      const before = src.slice(0, m.index)
      const el = /<([A-Za-z][\w.]*)\s+$/.exec(before)
      const value = m[1] ?? m[2]
      const re = new RegExp('^' + value.split(/\$\{[^}]*\}/).map((p) => p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('[^ ]+') + '$')
      out.push({ element: el ? el[1] : '(not first)', file: rel, value, matches: (k) => re.test(k) })
    }
  }
  return out
}

describe('MARKDOWN_FIELDS (R52)', () => {
  it('lists exactly the request bodies\' markdown fields the schema marks', () => {
    const fromSchema = schemaMarkdownFields()
    expect(fromSchema.length).toBeGreaterThan(10)
    expect(Object.keys(MARKDOWN_FIELDS).sort()).toEqual(fromSchema)
  })

  it('binds each field a form offers with <MarkdownEditor>, and nothing else binds one', () => {
    const found = bindings()
    expect(sourceFiles.length).toBeGreaterThan(50)
    // apiField comes right after the element's name, so this can read which element carries it.
    for (const b of found) expect(`${b.file}: <${b.element} apiField="${b.value}">`).toBe(`${b.file}: <MarkdownEditor apiField="${b.value}">`)
    for (const [key, f] of Object.entries(MARKDOWN_FIELDS)) {
      const hits = found.filter((b) => b.matches(key))
      if ('none' in f) {
        expect(hits.map((h) => h.file), `${key} is listed as offered by no form`).toEqual([])
        continue
      }
      for (const site of [f.site, ...(f.also ?? [])]) expect(hits.map((h) => h.file), `${key}: bound in ${site}`).toContain(site)
      expect(new Set(hits.map((h) => h.file)), `${key} is bound only where listed`).toEqual(new Set([f.site, ...(f.also ?? [])]))
    }
    for (const b of found) expect(Object.keys(MARKDOWN_FIELDS).some((k) => b.matches(k)), `${b.file}'s apiField "${b.value}" names a markdown field`).toBe(true)
  })
})
