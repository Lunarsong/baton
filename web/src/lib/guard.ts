// Guards name the code that enforces each of the UI's behaviours, so that a
// test run can switch one off and show that its test then fails: the spike's
// guard pattern, as internal/guard has it for the Go packages.
//
//   const csrfHeader = guard('ui_csrf_header', 'writes go without X-CSRF-Token')
//   if (!csrfHeader.off()) headers.set('X-CSRF-Token', token)
//
// In a build every guard is on: import.meta.env.MODE is replaced by
// "production", and the branch that reads the list is removed. Only Vitest
// (MODE "test") reads BATON_GUARD_OFF, a comma-separated list of guard names.
// scripts/guard-check.mjs runs each case in ui-guardcases.txt that way.

export interface Guard {
  readonly name: string
  off(): boolean
}

const declared = new Map<string, string>()

function offList(): Set<string> {
  if (import.meta.env.MODE !== 'test') return new Set()
  const env = (globalThis as { process?: { env?: Record<string, string | undefined> } }).process?.env
  return new Set((env?.BATON_GUARD_OFF ?? '').split(',').map((s) => s.trim()).filter(Boolean))
}

const off = offList()

/** Declares a guard and what switching it off means. A name is declared once. */
export function guard(name: string, meaning: string): Guard {
  if (!name || !meaning) throw new Error('guard: a guard needs a name and a meaning')
  if (declared.has(name)) throw new Error(`guard: ${name} is declared twice`)
  declared.set(name, meaning)
  return { name, off: () => off.has(name) }
}

/** Every declared guard, by name, with what switching it off means. */
export function declaredGuards(): [string, string][] {
  return [...declared.entries()].sort(([a], [b]) => a.localeCompare(b))
}
