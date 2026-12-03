// A workflow draft put on top of a version saved meanwhile (R190, FM-2).
// When someone saved the workflow while the draft was open, the draft is
// merged onto the new version change by change, keyed as config.validate
// keys its changes (a state and its members, the columns' order, the
// initial state, a move by from and to and its rule, every other section
// whole): where the draft still holds the old value it takes theirs; where
// both changed the same thing, the draft's is kept and named, so the alert
// can say so. A state they removed stays removed, and the draft's changes
// to it (its settings, its moves, the initial state or a map target) are
// dropped with it and listed, so the alert can say so and the state can be
// added back (R191). Saving never quietly sets back another person's change.
import type { Config, State, Transition } from '../api/types'
import type { Draft } from './workflowDraft'

type Obj = Record<string, unknown>

const isObj = (v: unknown): v is Obj => !!v && typeof v === 'object' && !Array.isArray(v)

/** JSON with members sorted, so two values compare by content and not by member order. */
function canon(v: unknown): string | undefined {
  return JSON.stringify(v, (_k, x: unknown) => (isObj(x) ? Object.fromEntries(Object.keys(x).sort().map((k) => [k, x[k]])) : x))
}

/** A member the config leaves out when empty: none, "", false, 0, [] or {}. */
function empty(v: unknown): boolean {
  return v === undefined || v === null || v === '' || v === false || v === 0 || (Array.isArray(v) && v.length === 0) || (isObj(v) && Object.keys(v).length === 0)
}

/** o without its empty members; undefined when none is left. */
function clean(o: unknown): Obj | undefined {
  if (!isObj(o)) return undefined
  const out: Obj = {}
  for (const [k, v] of Object.entries(o)) if (!empty(v)) out[k] = v
  return Object.keys(out).length ? out : undefined
}

/** Equal once empty members are left out, as the config stores them. */
const same = (a: unknown, b: unknown) => canon(empty(a) ? undefined : isObj(a) ? clean(a) : a) === canon(empty(b) ? undefined : isObj(b) ? clean(b) : b)

/**
 * One change's three ways: the old version's value, theirs and the draft's.
 * The draft's unless it still holds the old value; where both changed it
 * differently, the draft's is kept and the path is named in both.
 */
function pick<T>(o: T, t: T, m: T, path: string, both: string[], eq: (a: unknown, b: unknown) => boolean = same): T {
  if (eq(m, o)) return t
  if (!eq(t, o) && !eq(t, m)) both.push(path)
  return m
}

const statesOf = (c: Config): State[] => c.workflow.states ?? []
const stateMap = (c: Config) => new Map(statesOf(c).map((s) => [s.name, s]))
const wipOf = (c: Config, k: string) => {
  const w = c.columns?.[k]?.wip
  return w && w > 0 ? w : undefined
}
const memberOf = (s: State | undefined): Obj | undefined => {
  if (!s) return undefined
  const { name: _name, ...rest } = s
  return clean(rest) ?? {}
}

/** A move's rule: its edge without from and to, empty members and guards left out. */
function ruleOf(e: Transition): Obj {
  const { from: _from, to: _to, ...rest } = e
  const out: Obj = {}
  for (const [k, v] of Object.entries(rest)) {
    const x = k === 'guards' ? clean(v) : v
    if (!empty(x)) out[k] = x
  }
  return out
}

type Move = { from: string; to: string; rule: Obj }

/** Each move by "from->to", with the first edge that defines it, as config.validate reads them. */
function movesOf(c: Config): Map<string, Move> {
  const out = new Map<string, Move>()
  for (const e of c.workflow.transitions ?? []) for (const f of e.from ?? []) if (!out.has(`${f}->${e.to}`)) out.set(`${f}->${e.to}`, { from: f, to: e.to, rule: ruleOf(e) })
  return out
}

const union = <T>(...xs: Iterable<T>[]) => [...new Set(xs.flatMap((x) => [...x]))]

/** Whether one side changed a state: the state itself, its WIP limit, or a move into or out of it. */
function touched(o: Config, s: Config, name: string): boolean {
  if (!same(memberOf(stateMap(o).get(name)), memberOf(stateMap(s).get(name))) || stateMap(o).has(name) !== stateMap(s).has(name)) return true
  if (wipOf(o, name) !== wipOf(s, name)) return true
  const mo = movesOf(o)
  const ms = movesOf(s)
  return union(mo.keys(), ms.keys()).some((k) => {
    const a = mo.get(k) ?? ms.get(k)!
    return (a.from === name || a.to === name) && (mo.has(k) !== ms.has(k) || !same(mo.get(k)?.rule, ms.get(k)?.rule))
  })
}

/** A move's rule three ways: its label and any other member, and each guard by name. */
function mergeRule(k: string, o: Obj, t: Obj, m: Obj, both: string[]): Obj {
  const out: Obj = {}
  for (const member of union(Object.keys(o), Object.keys(t), Object.keys(m))) {
    if (member === 'guards') {
      const [go, gt, gm] = [o, t, m].map((r) => (r.guards ?? {}) as Obj)
      const g: Obj = {}
      for (const name of union(Object.keys(go), Object.keys(gt), Object.keys(gm))) {
        const v = pick(go[name], gt[name], gm[name], `moves.${k}.guards.${name}`, both)
        if (!empty(v)) g[name] = v
      }
      if (Object.keys(g).length) out.guards = g
      continue
    }
    const v = pick(o[member], t[member], m[member], `moves.${k}.${member}`, both)
    if (!empty(v)) out[member] = v
  }
  return out
}

/**
 * The draft mine, made from the config old, put on top of theirs, the
 * version saved meanwhile. both lists the paths both changed, where the
 * draft's change is kept; lost, the states they removed that the draft had
 * changed, and dropped, the paths of the draft's changes that went with them.
 */
export function rebaseDraft(old: Config, theirs: Config, mine: Draft): { draft: Draft; both: string[]; lost: string[]; dropped: string[] } {
  const both: string[] = []
  const M = mine.cfg
  const [so, st, sm] = [stateMap(old), stateMap(theirs), stateMap(M)]
  // The states they removed that the draft still has: these stay removed.
  const gone = new Set([...so.keys()].filter((n) => !st.has(n) && sm.has(n)))
  const lost = new Set<string>()
  const dropped: string[] = []
  const lose = (state: string, path: string) => {
    lost.add(state)
    dropped.push(path)
  }

  // The states: which are kept, and each one's members and WIP limit.
  const kept = new Map<string, { state: State; wip?: number }>()
  for (const n of union(sm.keys(), st.keys(), so.keys())) {
    const [o, t, m] = [so.get(n), st.get(n), sm.get(n)]
    if (o && t && m) {
      const merged: State = { name: n } as State
      const [mo, mt, mm] = [memberOf(o)!, memberOf(t)!, memberOf(m)!]
      for (const k of union(Object.keys(mt), Object.keys(mm), Object.keys(mo))) {
        const v = pick(mo[k], mt[k], mm[k], `states.${n}.${k}`, both)
        if (!empty(v)) (merged as Obj)[k] = v
      }
      const state = same(memberOf(merged), mt) ? structuredClone(t) : same(memberOf(merged), mm) ? structuredClone(m) : merged
      kept.set(n, { state, wip: pick(wipOf(old, n), wipOf(theirs, n), wipOf(M, n), `states.${n}.wip`, both) })
    } else if (o) {
      // Removed by one side or both, it stays removed. The draft's removal
      // of a state they changed is named; the draft's changes to a state
      // they removed are dropped.
      if (!m && t && touched(old, theirs, n)) both.push(`states.${n}`)
      if (m && !t) {
        const [mo, mm] = [memberOf(o)!, memberOf(m)!]
        for (const k of union(Object.keys(mo), Object.keys(mm))) if (!same(mo[k], mm[k])) lose(n, `states.${n}.${k}`)
        if (wipOf(old, n) !== wipOf(M, n)) lose(n, `states.${n}.wip`)
      }
    } else if (m) {
      if (t && (!same(memberOf(m), memberOf(t)) || wipOf(M, n) !== wipOf(theirs, n))) both.push(`states.${n}`)
      kept.set(n, { state: structuredClone(m), wip: wipOf(M, n) })
    } else if (t) kept.set(n, { state: structuredClone(t), wip: wipOf(theirs, n) })
  }

  // The columns' order: the draft's when it changed the order of the
  // states it kept, else theirs; a state only the other side has goes
  // after the state before it there.
  const names = (c: Config) => statesOf(c).map((s) => s.name)
  const order = (a: Config, b: Config) => names(a).filter((x) => stateMap(b).has(x))
  const mineMoved = canon(order(old, M)) !== canon(order(M, old))
  const theirsMoved = canon(order(old, theirs)) !== canon(order(theirs, old))
  const common = (c: Config) => names(c).filter((x) => so.has(x) && st.has(x) && sm.has(x))
  if (mineMoved && theirsMoved && canon(common(M)) !== canon(common(theirs))) both.push('workflow.order')
  const [first, other] = mineMoved ? [M, theirs] : [theirs, M]
  const list = names(first).filter((x) => kept.has(x))
  names(other).forEach((x, i) => {
    if (!kept.has(x) || list.includes(x)) return
    const before = names(other)
      .slice(0, i)
      .reverse()
      .find((y) => list.includes(y))
    list.splice(before === undefined ? 0 : list.indexOf(before) + 1, 0, x)
  })

  // The moves: each by from and to, then laid out as the side that
  // changed them lays its edges out, a shared rule kept shared.
  const [mvo, mvt, mvm] = [movesOf(old), movesOf(theirs), movesOf(M)]
  const rules = new Map<string, Obj>()
  for (const k of union(mvm.keys(), mvt.keys(), mvo.keys())) {
    const [o, t, m] = [mvo.get(k), mvt.get(k), mvm.get(k)]
    const mv = (o ?? t ?? m)!
    if (gone.has(mv.from) || gone.has(mv.to)) {
      // Into or out of a state they removed: it goes with the state.
      if (m && !(o && same(o.rule, m.rule))) lose(gone.has(mv.to) ? mv.to : mv.from, `moves.${k}`)
      continue
    }
    let rule: Obj | undefined
    if (o && t && m) rule = mergeRule(k, o.rule, t.rule, m.rule, both)
    else if (o) {
      if (!m && t && !same(o.rule, t.rule)) both.push(`moves.${k}`)
      if (m && !t) {
        if (!same(o.rule, m.rule)) {
          both.push(`moves.${k}`)
          rule = m.rule
        }
      }
    } else if (m) {
      if (t && !same(m.rule, t.rule)) both.push(`moves.${k}`)
      rule = m.rule
    } else rule = t!.rule
    if (!rule) continue
    if (!kept.has(mv.from) || !kept.has(mv.to)) {
      // Into or out of a state the draft removes.
      if (t && !(o && same(o.rule, t.rule))) both.push(`moves.${k}`)
      continue
    }
    rules.set(k, rule)
  }
  const mineSame = mvo.size === mvm.size && [...mvo].every(([k, o]) => mvm.has(k) && same(o.rule, mvm.get(k)!.rule))
  const transitions: Transition[] = []
  const placed = new Set<string>()
  for (const side of mineSame ? [theirs, M] : [M, theirs])
    for (const e of side.workflow.transitions ?? []) {
      const groups = new Map<string, { rule: Obj; from: string[] }>()
      for (const f of e.from ?? []) {
        const k = `${f}->${e.to}`
        const rule = rules.get(k)
        if (!rule || placed.has(k)) continue
        placed.add(k)
        const g = groups.get(canon(rule)!) ?? { rule, from: [] }
        g.from.push(f)
        groups.set(canon(rule)!, g)
      }
      for (const [key, g] of groups) transitions.push(key === canon(ruleOf(e)) ? { ...structuredClone(e), from: g.from } : ({ from: g.from, to: e.to, ...structuredClone(g.rule) } as Transition))
    }

  // The initial state: the draft's, unless it is a state they removed.
  const initial = gone.has(M.workflow.initial) && M.workflow.initial !== old.workflow.initial
    ? (lose(M.workflow.initial, 'workflow.initial'), theirs.workflow.initial)
    : pick(old.workflow.initial, theirs.workflow.initial, M.workflow.initial, 'workflow.initial', both)

  // Every other section whole.
  const cfg: Obj = {}
  const [co, ct, cm] = [old, theirs, M] as unknown as Obj[]
  for (const k of union(Object.keys(ct), Object.keys(cm), Object.keys(co))) {
    if (k === 'workflow' || k === 'columns') {
      if (k === 'workflow')
        cfg.workflow = {
          ...theirs.workflow,
          initial,
          states: list.map((n) => kept.get(n)!.state),
          transitions,
        }
      continue
    }
    const v = pick(co[k], ct[k], cm[k], k, both, (a, b) => canon(a) === canon(b))
    if (v !== undefined) cfg[k] = structuredClone(v)
  }
  const wips = [...kept].filter(([, s]) => s.wip).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0))
  if (wips.length) cfg.columns = Object.fromEntries(wips.map(([n, s]) => [n, { ...((theirs.columns?.[n] ?? M.columns?.[n] ?? {}) as Obj), wip: s.wip }]))

  // The draft's map, for the states it removes that theirs still has, to a
  // state theirs did not remove.
  const map = Object.fromEntries(
    Object.entries(mine.map).filter(([k, to]) => {
      if (!st.has(k) || kept.has(k)) return false
      if (gone.has(to)) lose(to, `map.${k}`)
      return !gone.has(to)
    }),
  )
  const out = canon(cfg) === canon(theirs) ? structuredClone(theirs) : (cfg as unknown as Config)
  return { draft: { cfg: out, map }, both: [...new Set(both)], lost: [...lost], dropped: [...new Set(dropped)] }
}

/** "a, b and c". */
export function listWords(xs: readonly string[]): string {
  return xs.length <= 1 ? (xs[0] ?? '') : `${xs.slice(0, -1).join(', ')} and ${xs[xs.length - 1]}`
}

const setting: Record<string, string> = { label: 'display name', description: 'description', category: 'category', awaits_human: 'awaits a human', required_fields: 'required fields', required_one_of: 'field sets', wip: 'WIP limit' }

/** A path both changed, in words: "Done’s description", "the move Ready → Doing". */
export function pathWords(path: string, label: (key: string) => string): string {
  if (path === 'workflow.order') return 'the columns’ order'
  let m = /^states\.([^.]+)$/.exec(path)
  if (m) return `the state ${label(m[1])}`
  m = /^states\.([^.]+)\.(\w+)$/.exec(path)
  if (m) return `${label(m[1])}’s ${setting[m[2]] ?? m[2].replace(/_/g, ' ')}`
  if (path === 'workflow.initial') return 'the state new tickets start in'
  m = /^map\.(.+)$/.exec(path)
  if (m) return `where ${label(m[1])}’s tickets go`
  m = /^moves\.(.+?)->([^.]+)$/.exec(path)
  if (m) return `the move ${label(m[1])} → ${label(m[2])}`
  m = /^moves\.(.+?)->([^.]+)\.(.+)$/.exec(path)
  if (m) return `${label(m[1])} → ${label(m[2])}’s ${m[3].replace(/^guards\./, '').replace(/_/g, ' ')}`
  return `the ${path.replace(/_/g, ' ')}`
}

/**
 * Whose save the draft is put on top of: whom for the alert ("pat", "you",
 * "they" when the refusal named no save) and the bar's "on top of pat’s".
 */
export function saversWords(saves: readonly { who: string; yours?: boolean }[], version: number): { whom: string; onTopOf: string } {
  const others = [...new Set(saves.filter((s) => !s.yours).map((s) => s.who))]
  const yours = saves.some((s) => s.yours)
  if (others.length) return { whom: listWords(yours ? [...others, 'you'] : others), onTopOf: listWords(others.map((o) => `${o}’s`)) }
  return yours ? { whom: 'you', onTopOf: 'yours' } : { whom: 'they', onTopOf: `version ${version}` }
}

/**
 * The alert's second line once the draft is put on top: "Your 8 changes are
 * compared with version 13 again; none of them touches what pat changed.
 * Check the review, then save." (workflow-editor.html; on a phone, as
 * workflow-editor-phone.html, without the last sentence). Where both
 * changed the same thing, it names it (both: pathWords of each path) and
 * says yours is kept.
 */
export function rebaseWords(o: { changes: number; version: number; who: string; both: readonly string[]; phone?: boolean }): string {
  const one = o.changes === 1
  const yours = one ? 'Your change is' : `Your ${o.changes} changes are`
  const touch = o.both.length
    ? `you both changed ${listWords(o.both)}, and ${o.both.length === 1 ? 'yours is' : 'yours are'} kept`
    : `${one ? 'it does not touch' : 'none of them touches'} what ${o.who} changed`
  return `${yours} compared with version ${o.version} again; ${touch}.${o.phone ? '' : ' Check the review, then save.'}`
}

/**
 * The alert's line for the draft's changes dropped with the states they
 * removed (R191): "pat removed QA, so your changes to it were dropped: QA’s
 * description and the move Backlog → QA. You can add the state back."
 * lost names the states, dropped the changes in words (pathWords); empty
 * when nothing was dropped.
 */
export function droppedWords(o: { who: string; lost: readonly string[]; dropped: readonly string[] }): string {
  if (!o.dropped.length) return ''
  const one = o.lost.length === 1
  const single = o.dropped.length === 1
  return `${o.who} removed ${listWords(o.lost)}, so your ${single ? 'change' : 'changes'} to ${one ? 'it' : 'them'} ${single ? 'was' : 'were'} dropped: ${listWords(o.dropped)}. You can add the ${one ? 'state' : 'states'} back.`
}
