// Parsing the config page's JSON, with the place of a syntax error in
// lines and columns rather than a character offset.

export type Parsed = { ok: true; value: unknown } | { ok: false; error: string }

export function parseJSON(text: string): Parsed {
  try {
    const value: unknown = JSON.parse(text)
    if (!value || typeof value !== 'object' || Array.isArray(value)) return { ok: false, error: 'The config must be a JSON object.' }
    return { ok: true, value }
  } catch (e) {
    const msg = e instanceof Error ? e.message : String(e)
    const at = /position (\d+)/.exec(msg)
    if (at) {
      const { line, col } = lineCol(text, Number(at[1]))
      return { ok: false, error: `Not valid JSON at line ${line}, column ${col}: ${msg.replace(/ in JSON at position \d+.*$/, '')}.` }
    }
    return { ok: false, error: `Not valid JSON: ${msg}` }
  }
}

export function lineCol(text: string, pos: number): { line: number; col: number } {
  const before = text.slice(0, pos)
  const line = before.split('\n').length
  const col = pos - before.lastIndexOf('\n')
  return { line, col }
}
