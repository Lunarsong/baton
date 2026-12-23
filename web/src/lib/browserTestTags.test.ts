import { expect, test } from 'vitest'

const specs = import.meta.glob('../../e2e/*.spec.ts', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

// playwright.config.ts runs a browser test with neither tag on both sizes,
// one tagged @desktop on desktop alone and one tagged @phone on the phone
// alone: one with both tags runs on neither, and nothing says so.
test('no browser test is tagged both @desktop and @phone', () => {
  expect(Object.keys(specs).length).toBeGreaterThan(100)
  const both = Object.entries(specs).flatMap(([file, src]) =>
    src
      .split('\n')
      .filter((l) => l.includes('@desktop') && l.includes('@phone'))
      .map((l) => `${file}: ${l.trim()}`),
  )
  expect(both).toEqual([])
})
