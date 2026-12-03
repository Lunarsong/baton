// Makes the app's palette files from the blend's (look step plan, section
// 2.1, rulings 4 and 5). web/src/palettes/palettes.json lists the palettes
// the build ships: each id, the blend file it is made from, its shown name
// and line, and which is the default. For each palette this keeps the blend
// file's unscoped light and dark blocks, gives them the app's selectors, and
// leaves out the scoped .pal-* copies and the four --preview-* tokens, since
// the account page previews a palette as a scope of its own. It writes one
// CSS file per palette, index.css importing them, the default first, and
// index.ts with the ids, names, lines and default for lib/look.ts.
//
//   node scripts/palette-from-mock.mjs          writes the files
//   node scripts/palette-from-mock.mjs --check  exits 1 when a file differs
//
// A palette's values change in the blend's file first, then this runs, so
// the spec and the app never differ; palette-from-mock.test.mjs checks that
// the files match.
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

/** The repository's root, from this file's place in web/scripts. */
export const repoRoot = fileURLToPath(new URL('../..', import.meta.url))

/** Where the generated files go, relative to the repository's root. */
export const outDir = 'web/src/palettes'

/** The tokens the mock-ups' palette files keep for their own previews, which the app's leave out (ruling 5). */
export const previewTokens = ['--preview-dark-bg', '--preview-dark-accent', '--preview-light-bg', '--preview-light-accent']

/** palettes.json: { default, palettes: [{ id, from, name, line }] }. */
export function readList(root = repoRoot) {
  return JSON.parse(readFileSync(join(root, outDir, 'palettes.json'), 'utf8'))
}

/** The index just past the brace that closes a block opened before start. */
function blockEnd(css, start) {
  let quote = ''
  for (let i = start; i < css.length; i++) {
    const c = css[i]
    if (quote) {
      if (c === quote) quote = ''
    } else if (css.startsWith('/*', i)) {
      i = css.indexOf('*/', i + 2) + 1
    } else if (c === '"' || c === "'") {
      quote = c
    } else if (c === '}') {
      return i + 1
    }
  }
  throw new Error('a block is not closed')
}

/** A style sheet's top-level rules: each one's selectors and body. */
export function rules(css) {
  const out = []
  let i = 0
  for (;;) {
    const open = css.indexOf('{', i)
    if (open < 0) return out
    const end = blockEnd(css, open + 1)
    const head = css.slice(i, open).replace(/\/\*[\s\S]*?\*\//g, '')
    out.push({ selectors: head.split(',').map((s) => s.trim()).filter(Boolean), body: css.slice(open + 1, end - 1) })
    i = end
  }
}

/**
 * A block's declarations in order, each { name, value, note }: note is a
 * comment that follows the declaration on its own line, such as a contrast
 * figure. Other comments are left out.
 */
export function declarations(body) {
  const out = []
  let last = null
  let lastEnd = 0
  let i = 0
  while (i < body.length) {
    if (/\s/.test(body[i])) {
      i++
      continue
    }
    if (body.startsWith('/*', i)) {
      const end = body.indexOf('*/', i + 2)
      if (last && !body.slice(lastEnd, i).includes('\n')) last.note = body.slice(i + 2, end).trim()
      i = end + 2
      continue
    }
    let j = i
    let depth = 0
    let quote = ''
    for (; j < body.length; j++) {
      const c = body[j]
      if (quote) {
        if (c === quote) quote = ''
      } else if (c === '"' || c === "'") quote = c
      else if (c === '(') depth++
      else if (c === ')') depth--
      else if (c === ';' && depth === 0) break
    }
    const text = body.slice(i, j).trim()
    const colon = text.indexOf(':')
    if (colon < 1) throw new Error(`not a declaration: ${text}`)
    last = { name: text.slice(0, colon).trim(), value: text.slice(colon + 1).trim() }
    out.push(last)
    lastEnd = j + 1
    i = j + 1
  }
  return out
}

/**
 * A blend palette file's two unscoped blocks: light is the rule that names
 * :root or .t-light, dark the one that names html.dark or .t-dark. A rule
 * that names only scoped selectors (.pal-x.t-light) is left out.
 */
export function blendBlocks(css) {
  const found = {}
  for (const r of rules(css)) {
    const theme = r.selectors.some((s) => s === ':root' || s === '.t-light') ? 'light' : r.selectors.some((s) => s === 'html.dark' || s === '.t-dark') ? 'dark' : ''
    if (!theme) continue
    if (found[theme]) throw new Error(`two unscoped ${theme} blocks`)
    found[theme] = declarations(r.body)
  }
  if (!found.light || !found.dark) throw new Error('a palette needs an unscoped light block and an unscoped dark block')
  return found
}

/** The selectors of a palette's block in one theme: the default also matches a page with no palette shipped, at zero specificity. */
export function selectors(id, theme, isDefault) {
  const scoped = `[data-palette='${id}'][data-theme='${theme}']`
  if (!isDefault) return [scoped]
  return [theme === 'dark' ? ':where(:root)' : ":where(:root[data-theme='light'])", scoped]
}

function block(id, theme, isDefault, decls) {
  const lines = decls
    .filter((d) => !previewTokens.includes(d.name))
    .map((d) => `  ${d.name}: ${d.value};${d.note ? ` /* ${d.note} */` : ''}`)
  return `${selectors(id, theme, isDefault).join(',\n')} {\n${lines.join('\n')}\n}\n`
}

/** One palette's CSS file: its header, then the dark block, then the light. */
export function paletteCSS(p, isDefault, css) {
  const b = blendBlocks(css)
  const head = [
    '/*',
    ` * ${p.name}: ${p.line}.`,
    ' *',
    ' * Generated by web/scripts/palette-from-mock.mjs from',
    ` * ${p.from}, as web/src/palettes/palettes.json lists`,
    " * it. A value changes in the blend's file, then the script runs. A note on",
    " * a line is the blend file's.",
    ' *',
    ` * Each block matches <html> carrying data-palette='${p.id}' and the theme,`,
    ' * and any element carrying both attributes, so a preview on the account',
    ' * page draws from this palette\'s own tokens.',
    ...(isDefault
      ? [
          ' *',
          ' * As the default palette its blocks also match a page with no palette,',
          ' * or one the build does not ship, at zero specificity: dark unless the',
          ' * page says light, so the dark block comes first.',
        ]
      : []),
    ' */',
    '',
  ].join('\n')
  return `${head}${block(p.id, 'dark', isDefault, b.dark)}\n${block(p.id, 'light', isDefault, b.light)}`
}

/** index.css: every palette's file, the default first. */
export function indexCSS(list) {
  const ids = [list.default, ...list.palettes.map((p) => p.id).filter((id) => id !== list.default)]
  return [
    '/* Every palette the build ships, the default first. Generated by',
    '   web/scripts/palette-from-mock.mjs from palettes.json. */',
    ...ids.map((id) => `@import './${id}.css';`),
    '',
  ].join('\n')
}

/** index.ts: the ids, shown names, lines and default, for lib/look.ts. */
export function indexTS(list) {
  const q = (s) => `'${s.replace(/\\/g, '\\\\').replace(/'/g, "\\'")}'`
  return [
    '// The palettes the build ships: each id, stored on the account and never',
    '// shown, with its shown name and line, and the default. Generated by',
    '// web/scripts/palette-from-mock.mjs from palettes.json.',
    `export type Palette = ${list.palettes.map((p) => q(p.id)).join(' | ')}`,
    '',
    'export const palettes: Record<Palette, { name: string; line: string }> = {',
    ...list.palettes.map((p) => `  ${p.id}: { name: ${q(p.name)}, line: ${q(p.line)} },`),
    '}',
    '',
    `export const defaultPalette: Palette = ${q(list.default)}`,
    '',
  ].join('\n')
}

/** Every generated file, by its path from the repository's root. */
export function generate(root = repoRoot) {
  const list = readList(root)
  if (!list.palettes.some((p) => p.id === list.default)) throw new Error(`the default ${list.default} is not a listed palette`)
  for (const p of list.palettes) {
    if (!/^[a-z][a-z0-9-]*$/.test(p.id)) throw new Error(`a palette id is lowercase letters, digits and hyphens: ${p.id}`)
  }
  const files = new Map()
  for (const p of list.palettes) {
    files.set(`${outDir}/${p.id}.css`, paletteCSS(p, p.id === list.default, readFileSync(join(root, p.from), 'utf8')))
  }
  files.set(`${outDir}/index.css`, indexCSS(list))
  files.set(`${outDir}/index.ts`, indexTS(list))
  return files
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const check = process.argv.includes('--check')
  let differ = 0
  for (const [rel, text] of generate()) {
    const p = join(repoRoot, rel)
    let now = ''
    try {
      now = readFileSync(p, 'utf8')
    } catch {
      // A file not written yet.
    }
    if (now === text) continue
    if (check) {
      console.error(`palette-from-mock: ${rel} differs from what palettes.json and the blend make`)
      differ++
    } else {
      writeFileSync(p, text)
      console.log(`palette-from-mock: wrote ${rel}`)
    }
  }
  if (differ) process.exit(1)
}
