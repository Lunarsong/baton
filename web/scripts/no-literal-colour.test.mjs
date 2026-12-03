// No literal colour outside the palettes (look step plan, section 4.3): every
// stylesheet under web/src, theme.css and the CSS modules among them, draws
// its colours from the palette's tokens (web/src/palettes/, generated from
// the blend's palette files), so a palette or theme changes every colour on
// the screen and a page fixer never adds one. As blend.css states, the one
// colour word allowed is black inside a mask, where it means "shown", not a
// colour; transparent and currentColor are allowed everywhere; and the
// system's colours (Canvas, Highlight and the rest) are allowed under
// @media (forced-colors: active), where they are the only colours there are.
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const src = fileURLToPath(new URL('../src', import.meta.url))
const palettes = join(src, 'palettes')

/** Every stylesheet under web/src but the palettes. */
function sheets(dir = src) {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name)
    if (p === palettes) return []
    if (statSync(p).isDirectory()) return sheets(p)
    return name.endsWith('.css') ? [p] : []
  })
}

/** CSS's named colours (CSS Color 4), lower case. */
const named = new Set(
  `aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse
  chocolate coral cornflowerblue cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta
  darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet
  deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green
  greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral
  lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray
  lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue mediumorchid mediumpurple
  mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite
  navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip peachpuff peru pink
  plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue
  slateblue slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow
  yellowgreen`.split(/\s+/),
)

/** The system's colours, allowed only under forced colours. */
const system = new Set(
  'accentcolor accentcolortext activetext buttonborder buttonface buttontext canvas canvastext field fieldtext graytext highlight highlighttext linktext mark marktext selecteditem selecteditemtext visitedtext'.split(
    ' ',
  ),
)

/** Black as a mask's "shown", however it is spelt. */
const maskBlack = /^(black|#000|#000000|#000000ff|rgb\(\s*0[\s,]+0[\s,]+0\s*\))$/i

/**
 * Each declaration in a stylesheet: its property, its value, and the
 * preludes of the blocks it sits in (selectors and at-rules), comments
 * removed. Quotes and parentheses are read through, so a data URI or a
 * :where() never splits a declaration.
 */
export function declarationsOf(css) {
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '')
  const out = []
  const stack = []
  let buf = ''
  let quote = ''
  let paren = 0
  for (const ch of text) {
    if (quote) {
      buf += ch
      if (ch === quote) quote = ''
      continue
    }
    if (ch === '"' || ch === "'") {
      quote = ch
      buf += ch
      continue
    }
    if (ch === '(') paren++
    if (ch === ')') paren--
    if (paren > 0 || ch === ')') {
      buf += ch
      continue
    }
    if (ch === '{') {
      stack.push(buf.trim())
      buf = ''
      continue
    }
    if (ch === ';' || ch === '}') {
      const d = buf.trim()
      buf = ''
      const i = d.indexOf(':')
      if (i > 0 && stack.length > 0 && !d.startsWith('@')) out.push({ prop: d.slice(0, i).trim().toLowerCase(), value: d.slice(i + 1).trim(), context: [...stack] })
      if (ch === '}') stack.pop()
      continue
    }
    buf += ch
  }
  return out
}

/** The colour literals a declaration holds that the rule does not allow. */
export function literalColours({ prop, value, context }) {
  const forced = context.some((c) => /forced-colors\s*:\s*active/i.test(c))
  const mask = /^(-webkit-)?mask(-image)?$/.test(prop)
  // Token names are not colours, and neither are a string's words, except
  // a data URI's, which can draw.
  const scanned = value
    .replace(/--[\w-]+/g, '')
    .replace(/(["'])(?:(?!\1)[^\\]|\\.)*\1/g, (m) => (/^.data:/.test(m) ? m : '""'))
  const found = []
  for (const m of scanned.matchAll(/#[0-9a-f]{3,8}\b/gi)) found.push(m[0])
  for (const m of scanned.matchAll(/(?<![\w-])(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\([^()]*\)/gi)) found.push(m[0])
  for (const m of scanned.matchAll(/(?<![\w#-])([a-z]+)(?![\w(-])/gi)) {
    const w = m[1].toLowerCase()
    if (named.has(w)) found.push(m[1])
    else if (system.has(w) && !forced) found.push(m[1])
  }
  return found.filter((c) => !(mask && maskBlack.test(c)))
}

describe('the literal-colour scan', () => {
  const scan = (css) => declarationsOf(css).flatMap(literalColours)

  it('finds a hex value, a colour function and a named colour outside the palettes', () => {
    expect(scan('.a { color: #fff; } .b { background: rgb(255 255 255 / 0.4); } .c { border-color: red; }')).toEqual(['#fff', 'rgb(255 255 255 / 0.4)', 'red'])
  })

  it('finds a colour a data URI draws', () => {
    expect(scan(`.a { background: url("data:image/svg+xml,%3Csvg fill='teal'/%3E"); }`)).toEqual(['teal'])
  })

  it('allows tokens, transparent, currentColor and a mix of tokens', () => {
    expect(scan('.a { color: var(--text); background: color-mix(in srgb, var(--accent) 30%, transparent); fill: currentColor; }')).toEqual([])
  })

  it("allows black inside a mask, as a mask's \"shown\", but no other colour there", () => {
    expect(scan(`.a { mask-image: linear-gradient(to right, black, transparent); -webkit-mask: url("data:image/svg+xml,%3Cpath stroke='black'/%3E") center; }`)).toEqual([])
    expect(scan('.a { -webkit-mask-image: linear-gradient(#000 50%, transparent); }')).toEqual([])
    expect(scan('.a { mask-image: linear-gradient(red, transparent); }')).toEqual(['red'])
    expect(scan('.a { background: linear-gradient(black, transparent); }')).toEqual(['black'])
  })

  it("allows the system's colours only under forced colours", () => {
    expect(scan('@media (forced-colors: active) { .a { outline: 2px solid Highlight; } }')).toEqual([])
    expect(scan('.a { outline: 2px solid Highlight; }')).toEqual(['Highlight'])
  })

  it('reads past comments, strings and property names', () => {
    expect(scan(`/* the browser's black triangle */ .a { white-space: nowrap; content: 'Red'; grid-area: title; }`)).toEqual([])
  })
})

describe('every stylesheet outside the palettes', () => {
  it('holds no literal colour', () => {
    const found = []
    for (const p of sheets()) {
      for (const d of declarationsOf(readFileSync(p, 'utf8'))) {
        for (const c of literalColours(d)) found.push(`${relative(src, p)}: ${d.prop}: ${c}`)
      }
    }
    expect(found).toEqual([])
  })

  it('include theme.css and the kit, and leave out the palettes', () => {
    const rel = sheets().map((p) => relative(src, p))
    expect(rel).toContain('theme.css')
    expect(rel).toContain('ui/Button.module.css')
    expect(rel.some((p) => p.startsWith('palettes'))).toBe(false)
  })
})
