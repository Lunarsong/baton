// The app's palettes against the blend's (look step plan, section 2.1): each
// shipped palette file is what the script makes from its blend file; both
// blocks of each hold every token the blend's overview lists, less its
// theme previews; the default palette carries the fallback selectors; and
// palettes.json's ids are the API's palette enum.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { blendBlocks, declarations, generate, previewTokens, readList, repoRoot, rules, selectors } from './palette-from-mock.mjs'

const read = (rel) => readFileSync(join(repoRoot, rel), 'utf8')

/**
 * The tokens the overview (docs/design/blend/index.html) lists under
 * "Tokens a palette defines", group by group, less the theme previews and
 * the tokens blend.css derives, which a palette does not set.
 */
function listedTokens() {
  const html = read('docs/design/blend/index.html')
  const section = html.slice(html.indexOf('aria-labelledby="h-tokens"'))
  const table = section.slice(0, section.indexOf('</table>'))
  const out = []
  for (const row of table.matchAll(/<tr><td>([^<]+)<\/td><td>([\s\S]*?)<\/td><\/tr>/g)) {
    const group = row[1].trim()
    if (group === 'Theme previews' || group.startsWith('Derived')) continue
    for (const c of row[2].matchAll(/<code>(--[a-z0-9-]+)<\/code>/g)) out.push(c[1])
  }
  return out
}

describe('the palettes the build ships', () => {
  const list = readList()

  it('are each what palette-from-mock makes from its blend file', () => {
    for (const [rel, text] of generate()) {
      expect(read(rel), `${rel}: run node web/scripts/palette-from-mock.mjs`).toBe(text)
    }
  })

  it('hold every token the overview lists, in both themes, less the theme previews', () => {
    const want = listedTokens()
    expect(want.length).toBeGreaterThan(40)
    expect(want).toContain('--person-bg')
    expect(want).toContain('--elev-3')
    for (const p of list.palettes) {
      const css = read(`web/src/palettes/${p.id}.css`)
      const blocks = rules(css)
      expect(blocks).toHaveLength(2)
      for (const [i, theme] of ['dark', 'light'].entries()) {
        const names = declarations(blocks[i].body).map((d) => d.name)
        expect(blocks[i].selectors, `${p.id} ${theme}`).toContain(`[data-palette='${p.id}'][data-theme='${theme}']`)
        expect(names, `${p.id} ${theme}`).toContain('color-scheme')
        for (const t of want) expect(names, `${p.id} ${theme}`).toContain(t)
        for (const t of previewTokens) expect(names, `${p.id} ${theme}`).not.toContain(t)
      }
    }
  })

  it('take their values from the blend file, light and dark', () => {
    for (const p of list.palettes) {
      const blend = blendBlocks(read(p.from))
      const app = rules(read(`web/src/palettes/${p.id}.css`))
      for (const [i, theme] of ['dark', 'light'].entries()) {
        const want = blend[theme].filter((d) => !previewTokens.includes(d.name)).map((d) => [d.name, d.value])
        expect(declarations(app[i].body).map((d) => [d.name, d.value]), `${p.id} ${theme}`).toEqual(want)
      }
    }
  })

  it('give the default palette the fallback selectors, at zero specificity, dark first', () => {
    for (const p of list.palettes) {
      const blocks = rules(read(`web/src/palettes/${p.id}.css`))
      const isDefault = p.id === list.default
      expect(blocks[0].selectors).toEqual(selectors(p.id, 'dark', isDefault))
      expect(blocks[1].selectors).toEqual(selectors(p.id, 'light', isDefault))
      expect(blocks[0].selectors.includes(':where(:root)')).toBe(isDefault)
      expect(blocks[1].selectors.includes(":where(:root[data-theme='light'])")).toBe(isDefault)
    }
    expect(read('web/src/theme.css')).toContain("@import './palettes/index.css';")
    expect(read('web/index.html')).toContain(`data-palette="${list.default}"`)
  })

  it("list the ids the API's palette enum holds", () => {
    const api = JSON.parse(read('api/openapi.json'))
    const ids = list.palettes.map((p) => p.id).sort()
    for (const schema of ['PersonView', 'MeUpdateBody']) {
      expect([...api.components.schemas[schema].properties.palette.enum].sort(), schema).toEqual(ids)
    }
  })
})
