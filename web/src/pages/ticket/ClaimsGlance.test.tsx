// @vitest-environment jsdom
// The side panel's Claims row (ticket-3.html, At a glance; R275): how many
// claims the ticket has had, and since when the live one runs; a link to
// Progress when the ticket has that panel.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { components } from '../../api/schema'
import { clock } from '../../lib/format'
import { claimsGlance, GlancePanel } from './SidePanels'
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

type SnapshotClaim = components['schemas']['SnapshotClaim']
type ClaimBrief = components['schemas']['ClaimBrief']

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(el: React.ReactNode): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const now = new Date(2026, 10, 2, 14, 0).getTime()
const min = 60_000
const active: ClaimBrief = { id: 'c_1', actor: 'impl-2', host_label: 'box-b', session: 's_1', role: 'implementer', state: 'active', taken_at: now - 280 * min, version: 4 }
const none = null as unknown as ClaimBrief

describe('claimsGlance', () => {
  it('says the count and since when the live claim runs, its clock time today, its weekday within the week, its date before', () => {
    expect(claimsGlance({ active, last: none, claims_count: 1 }, now)).toBe(`1 · this one since ${clock(active.taken_at)}`)
    expect(claimsGlance({ active: { ...active, taken_at: new Date(2026, 9, 30, 9, 20).getTime() }, last: none, claims_count: 3 }, now)).toBe('3 · this one since Fri\u00a009:20')
    expect(claimsGlance({ active: { ...active, taken_at: new Date(2026, 9, 20, 9, 20).getTime() }, last: none, claims_count: 3 }, now)).toBe('3 · this one since 20\u00a0Oct')
    expect(claimsGlance({ active: none, last: { ...active, state: 'released' }, claims_count: 2 }, now)).toBe('2 · none live')
    expect(claimsGlance({ active: none, last: none }, now)).toBe('None yet')
  })
})

describe('GlancePanel', () => {
  const panel = (claim: SnapshotClaim | undefined) => mount(<GlancePanel cur={undefined} counts={{}} claim={claim} now={now} onShow={() => {}} onGoToEntry={() => {}} />)

  it('draws the Claims row before Hand-off, a link to Progress under an agent’s live claim', () => {
    const host = panel({ active, last: none, claims_count: 1 })
    const row = host.querySelector('[data-testid="glance-claims"]')
    expect(row?.textContent).toBe(`Claims1 · this one since ${clock(active.taken_at)}`)
    expect(row?.getAttribute('href')).toBe('#progress')
    expect(row?.nextElementSibling?.getAttribute('data-testid')).toBe('glance-handoff')
  })

  it('is no link when the ticket has no Progress panel, and no row before the claim block is read', () => {
    const row = panel({ active: { ...active, actor: 'lead', human: true }, last: none, claims_count: 1 }).querySelector('[data-testid="glance-claims"]')
    expect(row?.tagName).toBe('DIV')
    expect(panel(undefined).querySelector('[data-testid="glance-claims"]')).toBeNull()
  })
})
