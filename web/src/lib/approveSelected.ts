// Approve selected (BAT-248): the Dashboard's Approve section selects
// ticket approvals and approves them in one step, with
// ticket.transition_many. Each ticket is its own move on the server,
// checked by its rules and recorded with its own approval; one that cannot
// move is refused alone, and the result names each refusal with its reason
// and a link.

/** The most tickets one ticket.transition_many call takes. */
export const MANY_MAX = 200

/**
 * A row takes a checkbox when it is a ticket's approval asked of the
 * viewer, not only their view. A plan's approval (owed by the one who asked
 * for it, or by the arcs' approvers) takes none: a plan is approved on its
 * own page.
 */
export function selectable(r: { kind: string; ticket?: string; lean?: boolean; owed_by?: string; asked_by?: string }): boolean {
  return r.kind === 'approval' && !!r.ticket && !r.lean && !r.asked_by && r.owed_by !== 'arcs_approvers'
}

/**
 * The rows Select all selects: every ticket approval of the section, the
 * rows folded behind Show more too, once each, in the section's order.
 * Before the whole section is read, the rows shown.
 */
export function approvable<R extends { kind: string; ticket?: string; lean?: boolean }>(shown: readonly R[], whole: readonly R[] | undefined): R[] {
  const seen = new Set<string>()
  return (whole ?? shown).filter((r) => {
    if (!selectable(r) || seen.has(r.ticket ?? '')) return false
    seen.add(r.ticket ?? '')
    return true
  })
}

/** The keys to approve: the rows selected that the section still lists, in its order. */
export function chosen(selected: ReadonlySet<string>, listed: readonly string[]): string[] {
  return listed.filter((k) => selected.has(k))
}

/**
 * Each ticket chosen, planned from its row and its version as just read:
 * the move that approves its state, or why it is not approved (it moved,
 * it left the state its row shows, or the viewer may not approve it).
 * stateName names a state.
 */
export function plan(
  rows: readonly { ticket?: string; state?: string }[],
  read: ReadonlyMap<string, { state: string; version: number }>,
  toOf: (state: string) => string | undefined,
  stateName: (key: string) => string = (k) => k,
): { planned: Planned[]; not: NotApproved[] } {
  const planned: Planned[] = []
  const not: NotApproved[] = []
  for (const r of rows) {
    const key = r.ticket ?? ''
    const t = read.get(key)
    const to = t && toOf(t.state)
    if (!t) not.push({ key, line: `${key}: It is no longer waiting in ${r.state ? stateName(r.state) : 'its state'}.` })
    else if (r.state && t.state !== r.state) not.push({ key, line: `${key}: It moved to ${stateName(t.state)} since this list was read.` })
    else if (!to) not.push({ key, line: `${key}: You may not approve it from here.` })
    else planned.push({ key, version: t.version, to })
  }
  return { planned, not }
}

/** A ticket ready to send: its key, its version as read and its approve target. */
export interface Planned {
  key: string
  version: number
  to: string
}

/** The calls to send: one per target state, at most MANY_MAX tickets each, in order. */
export function batches(planned: readonly Planned[]): { to: string; tickets: { key: string; expected_version: number }[] }[] {
  const out: { to: string; tickets: { key: string; expected_version: number }[] }[] = []
  const open = new Map<string, (typeof out)[number]>()
  for (const p of planned) {
    let b = open.get(p.to)
    if (!b || b.tickets.length >= MANY_MAX) {
      b = { to: p.to, tickets: [] }
      open.set(p.to, b)
      out.push(b)
    }
    b.tickets.push({ key: p.key, expected_version: p.version })
  }
  return out
}

/** One ticket's result, as ticket.transition_many answers it. */
export interface ManyResult {
  index: number
  key: string
  status: number
  problem?: Refusal | null
}

/** The members of a refusal's problem that say why in plain words. */
export interface Refusal {
  code?: string
  detail?: string
  title?: string
  open?: Record<string, number> | null
  waits?: unknown
  violations?: { code?: string }[] | null
}

/** A ticket not approved: its line, which starts with its key, once. */
export interface NotApproved {
  key: string
  line: string
}

/** The results split into the tickets approved and those not, each with its line. */
export function outcome(results: readonly ManyResult[], verb = 'approve it'): { approved: string[]; not: NotApproved[] } {
  const approved: string[] = []
  const not: NotApproved[] = []
  for (const r of results) {
    if (r.status < 300) approved.push(r.key)
    else not.push({ key: r.key, line: refusalLine(r.key, r.status, r.problem ?? undefined, verb) })
  }
  return { approved, not }
}

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/**
 * Why a ticket was not approved, in plain words, its key once:
 * "PA-1: 1 blocker finding is open. Resolve or decline it, then approve."
 * The common refusals have their own words; any other is its detail,
 * without the API paths a fix names for an agent.
 */
export function refusalLine(key: string, status: number, p: Refusal | undefined, verb = 'approve it'): string {
  const say = (why: string) => `${key}: ${why}`
  switch (p?.code) {
    case 'blocked': {
      const open = p.open ?? {}
      // Each kind open: its count, and what closes it ("it" or "them").
      const kinds: { n: number; what: string; fix: (it: string) => string }[] = []
      for (const [k, n] of Object.entries(open)) {
        if (k.startsWith('findings.') && n > 0) kinds.push({ n, what: count(n, `${k.slice(9)} finding`, `${k.slice(9)} findings`), fix: (it) => `Resolve or decline ${it}` })
      }
      const q = open.questions ?? 0
      if (q > 0) kinds.push({ n: q, what: count(q, 'question', 'questions'), fix: (it) => `Have ${it} answered or withdrawn` })
      const items = open.items ?? 0
      if (items > 0) kinds.push({ n: items, what: count(items, 'item', 'items'), fix: (it) => `Tick or drop ${it}` })
      const waits = Array.isArray(p.waits) ? p.waits.length : 0
      if (waits > 0) kinds.push({ n: waits, what: count(waits, 'wait', 'waits'), fix: (it) => `Wait for ${it} to close` })
      if (kinds.length === 0) break
      const one = kinds.length === 1 && kinds[0].n === 1
      const fix = kinds.length === 1 ? kinds[0].fix(one ? 'it' : 'them') : 'Close them'
      return say(`${kinds.map((x) => x.what).join(' and ')} ${one ? 'is' : 'are'} open. ${fix}, then ${verb.replace(/ it$/, '')}.`)
    }
    case 'version_conflict':
      return say(`It changed since this list was read. Open it, then ${verb} again.`)
    case 'human_only':
      return say(`Only a person may ${verb}.`)
    case 'not_found':
    case 'not_member':
    case 'access_required':
      return say('You have no access to it.')
  }
  const detail = (p?.detail || p?.title || `Refused (${status}).`).replace(/\s*\((?:GET|POST|PUT|PATCH|DELETE) \/v1\/[^)]*\)/g, '').replace(/\s*\S*\/v1\/\S*/g, '')
  return detail.startsWith(`${key} `) ? detail : say(detail)
}

/** "Approved 98. 7 not approved:", or "Approved 5." when every one was. */
export function resultLine(approved: number, not: number): string {
  return not > 0 ? `Approved ${approved}. ${not} not approved:` : `Approved ${approved}.`
}
