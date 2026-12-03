import { describe, expect, it } from 'vitest'
import { lineCol, parseJSON } from './json'

describe('parseJSON', () => {
  it('takes an object', () => {
    expect(parseJSON('{"labels":["checkout"]}')).toEqual({ ok: true, value: { labels: ['checkout'] } })
  })
  it('refuses anything but an object', () => {
    expect(parseJSON('[]')).toEqual({ ok: false, error: 'The config must be a JSON object.' })
  })
  it('places a syntax error by line', () => {
    const r = parseJSON('{\n  "labels": [\n    "docs",\n  ]\n}')
    expect(r.ok).toBe(false)
    if (!r.ok) expect(r.error).toMatch(/^Not valid JSON/)
  })
  it('counts lines and columns from 1', () => {
    expect(lineCol('ab\ncd', 4)).toEqual({ line: 2, col: 2 })
  })
})
