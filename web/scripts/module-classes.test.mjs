// Round 2, R2-54: every class a component reads from a CSS module is one its
// module defines. A kit cleanup that removes a class a page still uses (the
// raise form's "Does it replace an earlier decision?" lost its look that
// way) then fails here instead of silently unstyling the page. Only static
// uses are checked (s.name and s['name']); a computed s[variant] is not.
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const src = fileURLToPath(new URL('../src', import.meta.url))

function files(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) return files(p)
    return /\.tsx?$/.test(name) && !/\.test\.tsx?$/.test(name) ? [p] : []
  })
}

/** The class names a module's CSS defines (a Set). */
export function cssClasses(css) {
  const text = css
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"/g, '""')
    .replace(/url\([^)]*\)/g, '')
  const out = new Set()
  for (const m of text.matchAll(/\.(-?[_a-zA-Z][\w-]*)/g)) out.add(m[1])
  return out
}

/** Each module a source file imports ({ path, names }), and the static names it reads from it. */
export function moduleUses(code) {
  const out = []
  for (const m of code.matchAll(/import\s+([A-Za-z_$][\w$]*)\s+from\s+['"]([^'"]+\.module\.css)['"]/g)) {
    const [, alias, path] = m
    const names = new Set()
    for (const u of code.matchAll(new RegExp(`(?<![\\w$.])${alias}\\.([A-Za-z_][\\w]*)`, 'g'))) names.add(u[1])
    for (const u of code.matchAll(new RegExp(`(?<![\\w$.])${alias}\\[['"]([^'"]+)['"]\\]`, 'g'))) names.add(u[1])
    out.push({ path, names: [...names] })
  }
  return out
}

/** Each selector that nests :has() inside :has(), which browsers drop whole (round 2, R2-17). */
export function nestedHas(css) {
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '')
  const out = []
  for (let i = text.indexOf(':has('); i >= 0; i = text.indexOf(':has(', i + 1)) {
    let depth = 0
    for (let j = i + 4; j < text.length; j++) {
      if (text[j] === '(') depth++
      else if (text[j] === ')' && --depth === 0) {
        const inner = text.slice(i + 5, j)
        if (inner.includes(':has(')) out.push(text.slice(i, j + 1))
        break
      }
    }
  }
  return out
}

function cssFiles(dir) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) return cssFiles(p)
    return name.endsWith('.css') ? [p] : []
  })
}

describe('CSS selectors', () => {
  it('finds a :has() inside a :has()', () => {
    expect(nestedHas('.a:has(> .b:not(:has(.c))) {}')).toHaveLength(1)
    expect(nestedHas('.a:has(> .b:not(.c)) .d:has(.e) {}')).toEqual([])
  })

  it('no stylesheet nests :has(), which a browser would drop', () => {
    const found = cssFiles(src).flatMap((f) => nestedHas(readFileSync(f, 'utf8')).map((s) => `${relative(src, f)}: ${s}`))
    expect(found).toEqual([])
  })
})

describe('CSS module classes', () => {
  it('reads a stylesheet and a component the way the check needs', () => {
    expect([...cssClasses('/* .gone */ .a, .b-c:hover { content: ".x"; width: 0.5em } @media (max-width: 1px) { .d > .e {} }')].sort()).toEqual(['a', 'b-c', 'd', 'e'])
    expect(moduleUses("import s from './X.module.css'\nconst a = s.one; cx(s['two'], s[variant], other.s.no)")).toEqual([{ path: './X.module.css', names: ['one', 'two'] }])
  })

  it('every class a component uses is defined by its module', () => {
    const missing = []
    for (const file of files(src)) {
      const code = readFileSync(file, 'utf8')
      for (const { path, names } of moduleUses(code)) {
        const defined = cssClasses(readFileSync(resolve(dirname(file), path), 'utf8'))
        for (const n of names) if (!defined.has(n)) missing.push(`${relative(src, file)}: ${n} (${path})`)
      }
    }
    expect(missing).toEqual([])
  })
})
