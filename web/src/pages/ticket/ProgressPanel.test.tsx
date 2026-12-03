// @vitest-environment jsdom
// The ticket's Progress panel (ticket-3.html): the snapshot's newest notes
// with their times and the newest work pointer; nothing for a ticket with
// no claim to report on.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { components } from '../../api/schema'
import { workWords } from '../../lib/holdLine'
import { ProgressNotes } from './ProgressPanel'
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

const now = Date.UTC(2026, 10, 2, 14, 0)
const min = 60_000
const active: ClaimBrief = { id: 'c_1', actor: 'impl-2', host_label: 'box-b', session: 's_1', role: 'implementer', state: 'active', taken_at: now - 120 * min, version: 4 }

describe('workWords', () => {
  it('says the branch, the head and the paths, and nothing for no pointer', () => {
    expect(workWords({ branch: 'checkout-gift', head: '9c1e2ab' })).toBe('branch checkout-gift · at 9c1e2ab')
    expect(workWords({ head: '9c1e2ab', paths: ['checkout/totals.go', 'checkout/gift.go'] })).toBe('at 9c1e2ab · checkout/totals.go · checkout/gift.go')
    expect(workWords(undefined)).toBe('')
    expect(workWords({})).toBe('')
  })
})

describe('ProgressNotes', () => {
  it('lists the newest notes, newest first, with their times and the work pointer', () => {
    const claim: SnapshotClaim = {
      active,
      last: null as unknown as ClaimBrief,
      progress: [
        { at: now - 4 * min, claim: 'c_1', note: 'Code check passes; drafting the covered amount.' },
        { at: now - 60 * min, claim: 'c_1', note: 'Running the checkout suite.', truncated: true },
        { at: now - 120 * min, claim: 'c_1', note: 'Gift card field added to the payment step.' },
      ],
      work: { branch: 'checkout-gift', head: '9c1e2ab' },
    }
    const host = mount(<ProgressNotes claim={claim} now={now} />)
    // "3 newest" is a count by the title, inside the heading, as ticket-3.html draws it.
    expect(host.querySelector('h2')?.textContent).toBe('Progress, 3 newest')
    expect(host.querySelector('h2 [data-testid="progress-count"]')?.textContent).toBe('3 newest')
    const rows = [...host.querySelectorAll('[data-testid="progress-note"]')].map((r) => r.textContent)
    expect(rows).toEqual([
      'Code check passes; drafting the covered amount.4 min ago',
      'Running the checkout suite.…1 h ago',
      'Gift card field added to the payment step.2 h ago',
    ])
    expect(host.querySelector('[data-testid="progress-work"]')?.textContent).toBe('Work branch checkout-gift · at 9c1e2ab')
    // As many notes as it lists: no "All".
    expect(host.querySelector('[data-testid="progress-all"]')).toBeNull()
  })

  it('says under each note where the work was when it was reported, and no work line at the foot (ticket-3.html; BAT-104)', () => {
    const claim: SnapshotClaim = {
      active,
      last: null as unknown as ClaimBrief,
      progress: [
        { at: now - 4 * min, claim: 'c_1', note: 'Code check passes.', work: { branch: 'checkout-gift', head: '9c1e2ab' } },
        { at: now - 60 * min, claim: 'c_1', note: 'Running the checkout suite.' },
        { at: now - 120 * min, claim: 'c_1', note: 'Gift card field added.', work: { branch: 'checkout-gift', head: '3be42a0' } },
      ],
      work: { branch: 'checkout-gift', head: '9c1e2ab' },
    }
    const host = mount(<ProgressNotes claim={claim} now={now} />)
    const rows = [...host.querySelectorAll('[data-testid="progress-note"]')].map((r) => r.querySelector('[data-testid="progress-note-work"]')?.textContent ?? '')
    expect(rows).toEqual(['branch checkout-gift · at 9c1e2ab', '', 'branch checkout-gift · at 3be42a0'])
    expect(host.querySelector('[data-testid="progress-work"]')).toBeNull()
    // A pointer newer than the newest note's keeps its line at the foot.
    const newer = mount(<ProgressNotes claim={{ ...claim, work: { branch: 'checkout-gift', head: 'aa11bb2' } }} now={now} />)
    expect(newer.querySelector('[data-testid="progress-work"]')?.textContent).toBe('Work branch checkout-gift · at aa11bb2')
  })

  it('says a quiet note with its time and the clock, and how many notes there are in all at the head (R275)', () => {
    const quiet = now - 60 * min + 110 * min
    const claim: SnapshotClaim = {
      active,
      last: null as unknown as ClaimBrief,
      progress_count: 9,
      progress: [
        { at: now - 4 * min, claim: 'c_1', note: 'Code check passes; drafting the covered amount.' },
        { at: now - 60 * min, claim: 'c_1', note: 'Running the checkout suite.', quiet_until: quiet },
        { at: now - 120 * min, claim: 'c_1', note: 'Gift card field added to the payment step.' },
      ],
    }
    const host = mount(<ProgressNotes claim={claim} now={now} />)
    const hh = new Date(quiet)
    const at = `${String(hh.getHours()).padStart(2, '0')}:${String(hh.getMinutes()).padStart(2, '0')}`
    const rows = [...host.querySelectorAll('[data-testid="progress-note"]')]
    expect(rows[1].textContent).toBe(`Quiet until ${at}: Running the checkout suite.1 h ago`)
    expect(rows.map((r) => r.querySelectorAll('[data-testid="progress-quiet"]').length)).toEqual([0, 1, 0])
    expect(host.querySelector('[data-testid="progress-all"]')?.textContent).toBe('All 9')
  })

  it('says a live claim has reported nothing yet', () => {
    const host = mount(<ProgressNotes claim={{ active, last: null as unknown as ClaimBrief }} now={now} />)
    expect(host.querySelector('[data-testid="progress-none"]')?.textContent).toBe('impl-2 has reported no progress yet.')
    expect(host.querySelector('[data-testid="progress-work"]')).toBeNull()
  })

  it("draws nothing for a person's live claim with nothing reported: their writes renew it, and they report no notes", () => {
    const host = mount(<ProgressNotes claim={{ active: { ...active, actor: 'lead', host_label: undefined, human: true }, last: null as unknown as ClaimBrief }} now={now} />)
    expect(host.querySelector('[data-testid="progress-block"]')).toBeNull()
  })

  it('draws nothing for a ticket with no live claim and nothing reported', () => {
    const host = mount(<ProgressNotes claim={{ active: null as unknown as ClaimBrief, last: { ...active, state: 'released', ended_at: now - min } }} now={now} />)
    expect(host.querySelector('[data-testid="progress-block"]')).toBeNull()
    expect(mount(<ProgressNotes claim={undefined} now={now} />).textContent).toBe('')
  })
})
