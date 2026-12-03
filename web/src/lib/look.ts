// The look: a theme (dark or light) and a palette (look step plan, section
// 2.5). Both are stored per account, and auth.session says which
// (session.tsx applies them). This browser also keeps the last look it
// showed, under the keys 'baton.theme' and 'baton.palette', which
// public/boot.js reads to set both attributes on <html> before the first
// paint: the one place the keys are written twice, named in both files.
// auth.session stays the source of truth: the account's look is applied,
// then kept.
import { defaultPalette, palettes, type Palette } from '../palettes'
import { guard } from './guard'

export { palettes, defaultPalette, type Palette } from '../palettes'

export type Theme = 'dark' | 'light'

const lookCached = guard('ui_look_cached', "the page's first paint is the default look whatever the account's, until auth.session answers")

/** The storage keys public/boot.js reads. */
export const themeKey = 'baton.theme'
export const paletteKey = 'baton.palette'

function isTheme(v: unknown): v is Theme {
  return v === 'dark' || v === 'light'
}

function isPalette(v: unknown): v is Palette {
  return typeof v === 'string' && Object.hasOwn(palettes, v)
}

/**
 * Sets data-theme and data-palette on <html>, and keeps both for the next
 * load's first paint. A value left out keeps the one shown; an unknown one
 * falls back to the default, dark or the default palette.
 */
export function applyLook(look: { theme?: string; palette?: string }): void {
  const root = document.documentElement
  const theme: Theme = look.theme === undefined ? (isTheme(root.dataset.theme) ? root.dataset.theme : 'dark') : isTheme(look.theme) ? look.theme : 'dark'
  const palette: Palette =
    look.palette === undefined ? (isPalette(root.dataset.palette) ? root.dataset.palette : defaultPalette) : isPalette(look.palette) ? look.palette : defaultPalette
  root.dataset.theme = theme
  root.dataset.palette = palette
  if (lookCached.off()) return
  try {
    globalThis.localStorage?.setItem(themeKey, theme)
    globalThis.localStorage?.setItem(paletteKey, palette)
  } catch {
    // Storage can be off; the look then comes from auth.session alone.
  }
}

/** The look last shown in this browser: dark and the default palette when none is kept. */
export function rememberedLook(): { theme: Theme; palette: Palette } {
  try {
    const theme = globalThis.localStorage?.getItem(themeKey)
    const palette = globalThis.localStorage?.getItem(paletteKey)
    return { theme: isTheme(theme) ? theme : 'dark', palette: isPalette(palette) ? palette : defaultPalette }
  } catch {
    return { theme: 'dark', palette: defaultPalette }
  }
}
