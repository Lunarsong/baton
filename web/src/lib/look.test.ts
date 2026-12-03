// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import bootSrc from '../../public/boot.js?raw'
import { applyLook, defaultPalette, paletteKey, palettes, rememberedLook, themeKey } from './look'

const root = () => document.documentElement

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
  delete root().dataset.theme
  delete root().dataset.palette
})

describe('applyLook and rememberedLook (ui_look_cached)', () => {
  it('applies both attributes and remembers both, so the next first paint shows the account look', () => {
    expect(rememberedLook()).toEqual({ theme: 'dark', palette: defaultPalette })
    applyLook({ theme: 'light', palette: 'graphite' })
    expect(root().dataset.theme).toBe('light')
    expect(root().dataset.palette).toBe('graphite')
    expect(localStorage.getItem(themeKey)).toBe('light')
    expect(localStorage.getItem(paletteKey)).toBe('graphite')
    expect(rememberedLook()).toEqual({ theme: 'light', palette: 'graphite' })
  })

  it('keeps the value shown when one is left out', () => {
    applyLook({ theme: 'light', palette: 'graphite' })
    applyLook({ theme: 'dark' })
    expect(rememberedLook()).toEqual({ theme: 'dark', palette: 'graphite' })
    applyLook({ palette: 'slate' })
    expect(rememberedLook()).toEqual({ theme: 'dark', palette: 'slate' })
  })
})

describe('applyLook and rememberedLook', () => {
  it('falls back to dark and the default palette for an unknown value', () => {
    applyLook({ theme: 'blue', palette: 'mauve' })
    expect(root().dataset.theme).toBe('dark')
    expect(root().dataset.palette).toBe(defaultPalette)
    localStorage.setItem(themeKey, 'blue')
    localStorage.setItem(paletteKey, 'mauve')
    expect(rememberedLook()).toEqual({ theme: 'dark', palette: defaultPalette })
  })

  it('still applies the look when storage throws', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage is off')
    })
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage is off')
    })
    applyLook({ theme: 'light', palette: 'graphite' })
    expect(root().dataset.theme).toBe('light')
    expect(root().dataset.palette).toBe('graphite')
    expect(rememberedLook()).toEqual({ theme: 'dark', palette: defaultPalette })
  })

  it('offers each shipped palette with its shown name and line', () => {
    expect(Object.keys(palettes)).toContain(defaultPalette)
    for (const p of Object.values(palettes)) {
      expect(p.name).not.toBe('')
      expect(p.line).not.toBe('')
    }
  })
})

/** Runs public/boot.js against a stub <html> and storage, as a page's head would. */
function boot(stored: Record<string, string> | 'throws'): Record<string, string> {
  const attrs: Record<string, string> = { 'data-theme': 'dark', 'data-palette': 'slate' }
  const doc = { documentElement: { setAttribute: (k: string, v: string) => void (attrs[k] = v) } }
  const storage = {
    getItem: (k: string) => {
      if (stored === 'throws') throw new Error('storage is off')
      return stored[k] ?? null
    },
  }
  new Function('document', 'localStorage', bootSrc)(doc, storage)
  return attrs
}

describe('public/boot.js', () => {
  it('sets the remembered theme and palette', () => {
    expect(boot({ [themeKey]: 'light', [paletteKey]: 'graphite' })).toEqual({ 'data-theme': 'light', 'data-palette': 'graphite' })
  })

  it("keeps index.html's look when nothing is remembered", () => {
    expect(boot({})).toEqual({ 'data-theme': 'dark', 'data-palette': 'slate' })
  })

  it('takes no value that is not a theme or an id', () => {
    expect(boot({ [themeKey]: 'light; x', [paletteKey]: "graphite'] *{" })).toEqual({ 'data-theme': 'dark', 'data-palette': 'slate' })
    expect(boot({ [themeKey]: 'Light', [paletteKey]: 'Graphite' })).toEqual({ 'data-theme': 'dark', 'data-palette': 'slate' })
  })

  it('does nothing when storage throws', () => {
    expect(boot('throws')).toEqual({ 'data-theme': 'dark', 'data-palette': 'slate' })
  })
})
