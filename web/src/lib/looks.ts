// A decision's looks (slice 2c plan, ruling 33; R127, R133;
// decision-2c.html): what the asker wants seen before an answer, each a
// labelled link of a kind (a mock-up, a page, a pull request). The host a
// look opens on is parsed from its address, never taken from its label, and
// never shortened (decision-visuals.md, items 2 and 6).
import type { DecisionLook, DecisionOption } from '../api/types'
import { guard } from './guard'
import { whereOpens, type Where } from './where'

const hostFromAddress = guard('ui_looks_host', "a look shows the host its label names, so a label can pass one place off as another")

export const LOOK_KIND: Record<DecisionLook['kind'], { one: string; many: string }> = {
  design: { one: 'Mock-up', many: 'mock-ups' },
  page: { one: 'Page', many: 'pages' },
  pull_request: { one: 'Pull request', many: 'pull requests' },
}

/** "2 mock-ups, 1 pull request": a decision's looks counted by kind, for the Links heading. */
export function lookCounts(looks: readonly Pick<DecisionLook, 'kind'>[]): string {
  const order: DecisionLook['kind'][] = ['design', 'page', 'pull_request']
  return order
    .map((k) => {
      const n = looks.filter((l) => l.kind === k).length
      return n ? `${n} ${n === 1 ? LOOK_KIND[k].one.toLowerCase() : LOOK_KIND[k].many}` : ''
    })
    .filter(Boolean)
    .join(', ')
}

/** Where a look opens: its host and where that host opens, parsed from its address. */
export function lookWhere(look: Pick<DecisionLook, 'url' | 'label'>): Where | undefined {
  if (hostFromAddress.off()) {
    const m = /\b([a-z0-9.-]+\.[a-z]{2,}|(?:\d{1,3}\.){3}\d{1,3}(?::\d+)?)\b/i.exec(look.label)
    if (m) return { host: m[1], kind: 'public', note: '' }
  }
  return whereOpens(look.url)
}

/** An option's look: the decision's look it names, and its address with the fragment. */
export function optionLook(o: Pick<DecisionOption, 'look'>, looks: readonly DecisionLook[]): { look: DecisionLook; href: string } | undefined {
  const n = o.look?.n
  if (!n) return undefined
  const look = looks[n - 1]
  if (!look) return undefined
  const frag = o.look?.fragment ?? ''
  const href = frag ? `${look.url.replace(/#.*$/, '')}${frag}` : look.url
  return { look, href }
}

/**
 * A decision's looks, counted (R127) in the words of the card's heading,
 * Links (R467): "2 links". A row carries one count of its looks, not one
 * per kind (R150), so the words name no kind.
 */
export function lookWords(n: number): string {
  return n === 1 ? '1 link' : `${n} links`
}
