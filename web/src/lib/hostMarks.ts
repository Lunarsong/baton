// A path a reader needs, marked with its host (R209, BAT-29): what an
// entry's refusal offers to mark, the home variable a marked home path's
// account name is stored as, and the draft with each path marked.
import type { ProblemDoc } from '../api/client'
import { HOST_MARK } from './markdown'

/** The path rules a mark lets pass (internal/lint, IsPathRule): a refusal of these alone offers marks. */
const MARKABLE = new Set(['home-path', 'abs-path'])

/** A refused path the step offers to mark. */
export interface MarkablePath {
  path: string
  /** A home path's form from its home folder's variable, as a marked one is stored and as it is written on every host. */
  home?: string
}

/** What an entry's refusal offers to mark: its paths, and the workspace's hosts to choose from. */
export interface MarkOffer {
  paths: MarkablePath[]
  hosts: string[]
}

/**
 * A home path from its home folder's variable, in the host's own form, as
 * the server stores a marked one (3b, internal/lint's rewriteHome), the rest
 * kept as written: C:\Users\sam\x and C:\Documents and Settings\sam\x
 * are %USERPROFILE%\x, c:/Users/sam/x is %USERPROFILE%/x, and /Users/sam/x,
 * /home/sam/x and ~sam/x are $HOME/x. Undefined for any other path, a WSL
 * /mnt/c/Users/sam/x among them.
 */
export function homeForm(path: string): string | undefined {
  const win = /^[A-Za-z]:[\\/](?:Users|Documents and Settings)[\\/][^\\/]+([\\/].*)?$/i.exec(path)
  if (win) return `%USERPROFILE%${win[1] ?? ''}`
  const unix = /^\/(?:Users|home)\/[^/]+(\/.*)?$/.exec(path) ?? /^~[\p{L}_][\p{L}\p{N}._-]*([\\/].*)$/u.exec(path)
  if (unix) return `$HOME${unix[1] ?? ''}`
  return undefined
}

/**
 * What a refusal of an entry's text offers to mark: every match a path rule
 * in the body, the paths as the draft holds them (each once), and the hosts
 * it lists. Null when it offers none: another rule refused too (marking
 * would not help), a match was left out, or the workspace has no live
 * connection to name (hosts empty), or the write takes no marks (no hosts).
 */
export function markOffer(problem: ProblemDoc | undefined, body: string): MarkOffer | null {
  if (!problem || problem.code !== 'redaction_lint' || problem.omitted) return null
  const hosts = Array.isArray(problem.hosts) ? (problem.hosts as string[]) : []
  const matches = Array.isArray(problem.matches) ? (problem.matches as { field: string; start: number; end: number; rule: string }[]) : []
  if (hosts.length === 0 || matches.length === 0 || matches.some((m) => m.field !== 'body' || !MARKABLE.has(m.rule))) return null
  // Offsets are in characters (code points), as the server counts them.
  const chars = [...body]
  const paths: MarkablePath[] = []
  for (const m of matches) {
    const path = chars.slice(m.start, m.end).join('')
    if (path && !paths.some((p) => p.path === path)) paths.push({ path, home: homeForm(path) })
  }
  return { paths, hosts }
}

/** The places of each written-out (unmarked) occurrence of path in text. */
function unmarked(text: string, path: string): number[] {
  const marks = [...text.matchAll(HOST_MARK)].map((m) => [m.index, m.index + m[0].length])
  const out: number[] = []
  for (let i = text.indexOf(path); i >= 0; i = text.indexOf(path, i + path.length)) {
    if (!marks.some(([a, b]) => a <= i && i < b)) out.push(i)
  }
  return out
}

/** Whether text still holds path written out, outside a mark. */
export function holdsUnmarked(text: string, path: string): boolean {
  return unmarked(text, path).length > 0
}

/** text with every written-out occurrence of path replaced by with(path). */
function replaceUnmarked(text: string, path: string, by: string): string {
  let out = text
  for (const i of unmarked(text, path).reverse()) out = out.slice(0, i) + by + out.slice(i + path.length)
  return out
}

/** The draft with each path marked as a path on host: [PATH](host:LABEL). */
export function markPaths(text: string, paths: readonly string[], host: string): string {
  // The longer paths first, so one that holds another is marked whole.
  return [...paths].sort((a, b) => b.length - a.length).reduce((t, p) => replaceUnmarked(t, p, `[${p}](host:${host})`), text)
}

/** The draft with a home path written in its portable form instead. */
export function writePortable(text: string, path: string, portable: string): string {
  return replaceUnmarked(text, path, portable)
}
