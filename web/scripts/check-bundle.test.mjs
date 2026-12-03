import { describe, expect, it } from 'vitest'
import { checkCSS, checkFonts, checkHTML, uprightFontBudget } from './check-bundle.mjs'

describe('checkHTML', () => {
  it('passes the page Vite builds', () => {
    const html =
      '<!doctype html><html lang="en" data-theme="dark"><head><meta charset="utf-8"><link rel="icon" href="/favicon.svg">' +
      '<script type="module" crossorigin src="/assets/index-abc.js"></script><link rel="stylesheet" crossorigin href="/assets/index-abc.css"></head>' +
      '<body><div id="root"></div></body></html>'
    expect(checkHTML(html)).toEqual([])
  })
  it('passes the head script that sets the look, and the font preloads', () => {
    const html =
      '<!doctype html><html lang="en" data-theme="dark" data-palette="slate"><head><script src="/boot.js"></script>' +
      '<link rel="preload" href="/assets/nunito-sans-latin-abc.woff2" as="font" type="font/woff2" crossorigin></head><body></body></html>'
    expect(checkHTML(html)).toEqual([])
  })
  it('finds an inline script, a style element and attributes', () => {
    const html = '<script>alert(1)</script><style>p{}</style><div style="color:red" onclick="x()"></div>'
    expect(checkHTML(html)).toEqual([
      'an inline <script> element',
      'a <style> element',
      'a style attribute: <div style="color:red" onclick="x()">',
      'an event-handler attribute (onclick): <div style="color:red" onclick="x()">',
    ])
  })
  it('finds a resource from another origin', () => {
    expect(checkHTML('<script src="https://cdn.example.org/x.js"></script>')).toEqual([
      'a resource from another origin: src="https://cdn.example.org/x.js"',
    ])
    expect(checkHTML('<link rel="stylesheet" href="//fonts.example.org/a.css">')).toHaveLength(1)
  })
})

describe('checkCSS', () => {
  it('finds remote fonts and imports', () => {
    expect(checkCSS('@font-face{src:url(https://fonts.example.org/a.woff2)}')).toHaveLength(1)
    expect(checkCSS('@import "https://example.org/x.css";')).toHaveLength(1)
    expect(checkCSS('.a{background:url(/assets/a.svg)}')).toEqual([])
  })
})

describe('checkFonts', () => {
  it('counts the upright files against the budget, not the italic', () => {
    const files = [
      { name: 'assets/nunito-sans-latin-a.woff2', bytes: 100_000 },
      { name: 'assets/nunito-sans-latin-italic-b.woff2', bytes: 100_000 },
      { name: 'assets/jetbrains-mono-latin-c.woff2', bytes: 60_000 },
      { name: 'assets/index-d.js', bytes: 500_000 },
    ]
    const r = checkFonts(files)
    expect(r.upright).toBe(160_000)
    expect(r.fonts.map((f) => f.italic)).toEqual([false, true, false])
    expect(r.problems).toEqual([])
  })
  it('fails the upright files over the budget', () => {
    const r = checkFonts([{ name: 'assets/a.woff2', bytes: uprightFontBudget }, { name: 'assets/b.woff2', bytes: 1 }])
    expect(r.problems).toHaveLength(1)
  })
})
