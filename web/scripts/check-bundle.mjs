// Checks the built UI in web/dist (plan sections 6 and 12): the page must run
// under the strict content security policy of appendix G10, so it may hold no
// inline script, no <style> element, no style or event-handler attribute, and
// load nothing from another origin; the style sheets load no remote fonts or
// images. It also checks that dist/.keep survived the build, since a Go build
// without a UI build needs it, and prints each font file's size: the upright
// files together stay within the fonts' budget (look step plan, section 6).
//
//   node scripts/check-bundle.mjs [DIST]
//
// It prints each problem and exits 1 when there is any.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

/** Problems in one HTML document. */
export function checkHTML(html) {
  const problems = []
  for (const m of html.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script\s*>/gi)) {
    const [, attrs, body] = m
    if (!/\bsrc\s*=/i.test(attrs)) problems.push('an inline <script> element')
    else if (body.trim() !== '') problems.push('a <script> element with both src and a body')
  }
  if (/<style\b/i.test(html)) problems.push('a <style> element')
  for (const m of html.matchAll(/<[a-z][^>]*>/gi)) {
    const tag = m[0]
    if (/\sstyle\s*=/i.test(tag)) problems.push(`a style attribute: ${tag}`)
    const handler = tag.match(/\s(on[a-z]+)\s*=/i)
    if (handler) problems.push(`an event-handler attribute (${handler[1]}): ${tag}`)
    for (const a of tag.matchAll(/\s(src|href|action|formaction|poster|data)\s*=\s*("([^"]*)"|'([^']*)'|([^\s>]+))/gi)) {
      const value = (a[3] ?? a[4] ?? a[5] ?? '').trim()
      if (isOffOrigin(value)) problems.push(`a resource from another origin: ${a[1]}="${value}"`)
      if (/^javascript:/i.test(value)) problems.push(`a javascript: URL: ${a[1]}`)
    }
  }
  return problems
}

/** Problems in one style sheet. */
export function checkCSS(css) {
  const problems = []
  for (const m of css.matchAll(/url\(\s*(['"]?)([^'")]*)\1\s*\)/gi)) {
    if (isOffOrigin(m[2])) problems.push(`a url() from another origin: ${m[2]}`)
  }
  for (const m of css.matchAll(/@import\s+(?:url\()?\s*['"]?([^'")\s;]+)/gi)) {
    if (isOffOrigin(m[1])) problems.push(`an @import from another origin: ${m[1]}`)
  }
  return problems
}

/** The upright font files' budget, together, in bytes (250 KB). */
export const uprightFontBudget = 250_000

/**
 * The fonts in a list of built files, each { name, bytes, italic }, and the
 * problem when the upright ones together are over the budget.
 */
export function checkFonts(files) {
  const fonts = files.filter((f) => f.name.endsWith('.woff2')).map((f) => ({ ...f, italic: /italic/i.test(f.name) }))
  const upright = fonts.filter((f) => !f.italic).reduce((n, f) => n + f.bytes, 0)
  const problems = upright > uprightFontBudget ? [`the upright fonts are ${upright} bytes together, over the budget of ${uprightFontBudget}`] : []
  return { fonts, upright, problems }
}

function isOffOrigin(value) {
  return /^(https?:)?\/\//i.test(value)
}

function walk(dir) {
  const out = []
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) out.push(...walk(p))
    else out.push(p)
  }
  return out
}

/** Problems in a built dist directory. */
export function checkDist(dist) {
  const problems = []
  if (!existsSync(join(dist, '.keep'))) problems.push('.keep: missing; the Go build needs it when the UI is not built')
  const index = join(dist, 'index.html')
  if (!existsSync(index)) {
    problems.push('index.html: missing')
    return problems
  }
  for (const f of walk(dist)) {
    const name = relative(dist, f)
    if (f.endsWith('.html')) for (const p of checkHTML(readFileSync(f, 'utf8'))) problems.push(`${name}: ${p}`)
    if (f.endsWith('.css')) for (const p of checkCSS(readFileSync(f, 'utf8'))) problems.push(`${name}: ${p}`)
    if (f.endsWith('.map')) problems.push(`${name}: a source map; the build ships none`)
  }
  problems.push(...fontsIn(dist).problems)
  return problems
}

/** checkFonts over a built dist directory. */
export function fontsIn(dist) {
  return checkFonts(walk(dist).map((f) => ({ name: relative(dist, f), bytes: statSync(f).size })))
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const dist = process.argv[2] ?? fileURLToPath(new URL('../dist', import.meta.url))
  const problems = checkDist(dist)
  if (problems.length > 0) {
    for (const p of problems) console.error(`check-bundle: ${p}`)
    process.exit(1)
  }
  const files = walk(dist).filter((f) => !f.endsWith('.keep')).length
  const fonts = fontsIn(dist)
  for (const f of fonts.fonts) console.log(`check-bundle: ${f.name}: ${f.bytes} bytes${f.italic ? ' (italic)' : ''}`)
  console.log(`check-bundle: the upright fonts are ${fonts.upright} bytes together, within ${uprightFontBudget}`)
  console.log(`check-bundle: ${files} files, no inline script or style, nothing from another origin`)
}
