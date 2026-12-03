// Changes between two versions as the kit's Diff shows them (templates.md,
// The kit's two parts): a list of rows, each unchanged, or a change with its
// old and new line. lineChanges diffs two lists of lines by their longest
// common run, so a moved or edited line shows as its old line, then its new
// one.
export interface DiffChange {
  /** What the line is about: a field's name, a config path. */
  path?: string
  /** The old line; absent for an added one. */
  before?: string
  /** The new line; absent for a removed one. */
  after?: string
}

export function isChange(c: DiffChange): boolean {
  return c.before !== c.after
}

/** Two lists of lines as rows: unchanged, removed, added, or changed (an old and a new line together). */
export function lineChanges(a: readonly string[], b: readonly string[]): DiffChange[] {
  const n = a.length
  const m = b.length
  const L: number[][] = Array.from({ length: n + 1 }, () => new Array<number>(m + 1).fill(0))
  for (let i = n - 1; i >= 0; i--) for (let j = m - 1; j >= 0; j--) L[i][j] = a[i] === b[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1])
  const out: DiffChange[] = []
  let i = 0
  let j = 0
  const removed: string[] = []
  const added: string[] = []
  const flush = () => {
    const k = Math.max(removed.length, added.length)
    for (let x = 0; x < k; x++) out.push({ before: removed[x], after: added[x] })
    removed.length = 0
    added.length = 0
  }
  while (i < n || j < m) {
    if (i < n && j < m && a[i] === b[j]) {
      flush()
      out.push({ before: a[i], after: b[j] })
      i++
      j++
    } else if (j < m && (i >= n || L[i][j + 1] >= L[i + 1][j])) added.push(b[j++])
    else removed.push(a[i++])
  }
  flush()
  return out
}

/** Keyed records as rows: each key's old and new line, in the new order, then the removed. */
export function keyedChanges(before: ReadonlyMap<string, string>, after: ReadonlyMap<string, string>): DiffChange[] {
  const out: DiffChange[] = []
  for (const [k, v] of after) out.push({ path: k, before: before.get(k), after: v })
  for (const [k, v] of before) if (!after.has(k)) out.push({ path: k, before: v })
  return out
}
