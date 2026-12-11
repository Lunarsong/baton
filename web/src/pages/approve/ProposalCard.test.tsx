// @vitest-environment jsdom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearCache } from '../../api/useApi'
import type { ProposalView } from '../../api/types'
import { newProposalDraft, ProposalCard } from './ProposalCard'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.UTC(2026, 10, 6, 10, 30)

// impl-4's connection given arcs · Edit, proposed by coord-4 in PA.
const pending = {
  key: 'PA-P1',
  operation: 'connection.update',
  params: { handle: 'impl-4', id: 'c_1' },
  body: { expected_version: 1, scopes: ['read', 'write', 'arcs'] },
  body_hash: 'ab'.repeat(32),
  what: 'Change the connection of impl-4',
  reason: 'impl-4 keeps the focus in step with the release.',
  state: 'pending',
  proposed: { at: NOW - 60_000, by: { kind: 'agent', handle: 'coord-4' }, seq: 1 },
  expires_at: NOW + 3_600_000,
  version: 1,
} as unknown as ProposalView

// An item as item.list reads it, for an item's change.
const items = [{ id: 'i_1', version: 1, text: 'Ask the courier for its dates', done_when: 'The date is on the page', owner: 'planner-1' }]
const get = vi.fn(async (..._a: unknown[]) => ({ data: { items } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as object
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (...a: unknown[]) => get(...a) } }
})

let cleanup: (() => void)[] = []
afterEach(() => {
  clearCache()
  for (const c of cleanup) c()
  cleanup = []
})

function mount(p: ProposalView): HTMLElement {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ProposalCard mode="batch" p={p} draft={newProposalDraft()} onDraft={() => undefined} now={NOW} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('a document’s edit', () => {
  it('links to its review and prints none of its text, raw or as JSON', () => {
    const host = mount({ ...pending, operation: 'doc.save', params: { ws: 'PA', doc: 'PA-12' }, body: { expected_version: 1, text: '## Rules\n\n**Round** each line.' }, what: 'Change to the document "Rules" (PA-12, now version 1)' })
    const review = '/w/PA/docs/PA-12?proposal=PA-P1'
    expect(host.querySelector('[data-testid="proposal-doc-review"]')?.getAttribute('href')).toBe(review)
    expect([...host.querySelectorAll('a')].find((a) => a.textContent === 'PA-P1')?.getAttribute('href')).toBe(review)
    expect(host.textContent).not.toContain('Round')
    expect(host.querySelector('[data-testid="proposal-json"], [data-testid="proposal-fields"]')).toBeNull()
  })
})

describe('an item’s change', () => {
  it('shows its words formatted, never its markdown', () => {
    const host = mount({ ...pending, operation: 'item.update', params: { key: 'PA-7', id: 'i_1' }, body: { expected_version: 1, fields: { text: 'Ask, and **keep** them', done_when: 'It is `on` the page' } } })
    const card = host.querySelector('[data-testid="item-proposal"]')!
    expect(card.querySelector('strong')?.textContent).toBe('keep')
    expect(card.textContent).not.toMatch(/\*\*|`/)
  })
  it('shows what the item is now beside what it becomes, the words taken out and put in marked', async () => {
    const host = mount({ ...pending, operation: 'item.update', params: { key: 'PA-7', id: 'i_1' }, body: { expected_version: 1, fields: { text: 'Ask the courier for its dates, and keep them', done_when: 'The date is on the page' } } })
    await act(async () => {})
    const card = host.querySelector('[data-testid="item-proposal"]')!
    const item = card.querySelectorAll('dd')[0]!
    expect([...item.querySelectorAll('ins')].map((e) => e.textContent)).toEqual(['Put in: dates, and keep them'])
    expect(item.querySelector('del')?.textContent).toBe('Taken out: dates')
    // Done when stays as it is: no marks.
    expect(card.querySelectorAll('dd')[1]!.querySelector('ins, del')).toBeNull()
    expect(card.querySelector('[data-testid="item-moved"]')).toBeNull()
  })
  it('says when the item has changed since it was proposed', async () => {
    const host = mount({ ...pending, operation: 'item.update', params: { key: 'PA-7', id: 'i_1' }, body: { expected_version: 0, fields: { text: 'Ask twice' } } })
    await act(async () => {})
    expect(host.querySelector('[data-testid="item-moved"]')).not.toBeNull()
  })
})

describe('its top', () => {
  it('says who asks, why it waits and what approving does, under a short heading', () => {
    const host = mount({ ...pending, may_approve: true, operation: 'item.update', params: { key: 'PA-7', id: 'i_1' }, what: 'On PA-7\'s item "Ask", reword it to "Ask twice"', body: { expected_version: 1, fields: { text: 'Ask twice' } } })
    expect(host.querySelector('[data-testid="proposal-what"]')?.textContent).toBe('Reword an item on PA-7')
    const why = host.querySelector('[data-testid="proposal-why"]')
    expect(why?.textContent).toBe('coord-4, an agent, asks for this. An agent changes only the items it or its role owns, so this waits for a person, or an agent allowed to approve. Approving changes the item at once.')
    // First in the card's body, before the proposer's reason.
    expect(host.querySelector('[data-testid="proposal-what"]')?.nextElementSibling).toBe(why)
    expect(host.querySelector('[data-testid="proposal-cannot-approve"]')).toBeNull()
    // Who may not approve it reads that instead.
    const not = mount({ ...pending, may_approve: false })
    expect(not.querySelector('[data-testid="proposal-why"]')).toBeNull()
    expect(not.querySelector('[data-testid="proposal-cannot-approve"]')?.textContent).toBe('You can’t approve it; you can deny it.')
  })
  it('keeps the version it was made against in the technical details only', () => {
    const host = mount({ ...pending, may_approve: true, operation: 'member.remove', params: { ws: 'PA', handle: 'impl-4' }, what: 'Remove impl-4 from PA', body: { expected_version: 6 } })
    expect(host.querySelector('[data-testid="proposal-fields"]')).toBeNull()
    const json = host.querySelector('[data-testid="proposal-json"]')!
    expect(json.querySelector('summary')?.textContent).toBe('Technical details')
    expect(json.textContent).toContain('Made against version 6.')
  })
  it('names a focus change’s projects by place', () => {
    const host = mount({ ...pending, state: 'approved', operation: 'focus.change', params: { ws: 'PA' }, what: "Set PA's focus: Now PA-1; Next none; paused none", body: { expected_version: 2, now: [{ arc: 'PA-1' }] } })
    expect([...host.querySelectorAll('[data-testid="proposal-fields"] dd')].map((d) => d.textContent)).toEqual(['PA-1', 'none', 'none'])
    expect(host.textContent).not.toContain('JSON')
  })
})

describe('a connection’s permissions', () => {
  it('marks those it takes away', () => {
    const host = mount({ ...pending, what: "Set connection box-a (impl-4)'s scopes from read, write, decide to read, write", body: { expected_version: 1, scopes: ['read', 'write'] } })
    expect([...host.querySelectorAll('[data-testid="proposal-permission-gone"]')].map((li) => li.textContent)).toEqual(['decidetaken away'])
  })
})

describe('a config change’s Changes (BAT-176)', () => {
  it('reads as the text, line by line, with no JSON escapes', () => {
    const rules = (third: string) => `# Rules\n\nKeep "claims" short.\n${third}\nAsk first.\nRun the checks.\nSay why.`
    const host = mount({
      ...pending,
      operation: 'config.change',
      params: { ws: 'PA' },
      body: { expected_version: 3, config: {} },
      what: 'Change the workflow config of PA',
      diff: [
        { path: 'agent_rules', before: rules('Claim one ticket.'), after: `${rules('Claim "one" ticket at a time.')}\nHand off by noon.` },
        { path: 'decision_kinds[0].roles', after: ['owner', 'lead'] },
        { path: 'labels[2]', after: 'web-ui' },
      ],
    } as unknown as ProposalView)
    const diff = host.querySelector<HTMLElement>('[data-testid="proposal-diff"]')!
    const text = diff.textContent ?? ''
    expect(text).not.toMatch(/\\n|\\"/)
    expect(text).toContain('3 unchanged lines')
    const added = [...diff.querySelectorAll('[data-sign="+"]')].map((e) => e.textContent?.replace(/^\+added: /, ''))
    // The roles, a list added whole, as their entries.
    expect(added).toEqual(['Claim "one" ticket at a time.', 'Hand off by noon.', 'owner', 'lead', 'web-ui'])
    expect([...diff.querySelectorAll('[data-sign="-"]')].map((e) => e.textContent?.replace(/^−removed: /, ''))).toEqual(['Claim one ticket.'])
  })
})

describe('the proposal card in a batch (R281)', () => {
  it('offers Approve only when the server says its viewer may approve it', () => {
    const approve = (p: ProposalView) => mount(p).querySelector<HTMLButtonElement>('[data-testid="choose-approve"]')
    expect(approve({ ...pending, may_approve: true })?.disabled).toBe(false)
    expect(approve({ ...pending, may_approve: false })?.disabled).toBe(true)
    expect(approve(pending)?.disabled).toBe(true)
  })
})

describe('a config change that lowers the human-only floor (R444)', () => {
  it('lists each lowered rule in the floor check’s words, and says it is approved alone', () => {
    // The server names states by their labels (R445).
    const lowers = ['Agents may now move a ticket from Backlog to Won’t fix. Only people could before.', 'Agents may now write wont_fix_reason. Only people could before.']
    const host = mount({ ...pending, operation: 'config.change', params: { ws: 'PA' }, body: { expected_version: 3, config: {} }, what: 'Change the workflow config of PA', lowers })
    const box = host.querySelector('[data-testid="proposal-lowers"]')
    expect([...host.querySelectorAll('[data-testid="proposal-lowered"]')].map((li) => li.textContent)).toEqual(lowers)
    expect(box?.textContent).toContain('never in a batch')
  })
  it('says nothing of the floor for a change that keeps it', () => {
    const host = mount({ ...pending, operation: 'config.change', params: { ws: 'PA' }, body: { expected_version: 3, config: {} }, what: 'Change the workflow config of PA' })
    expect(host.querySelector('[data-testid="proposal-lowers"]')).toBeNull()
  })
})
