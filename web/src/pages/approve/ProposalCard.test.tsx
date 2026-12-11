// @vitest-environment jsdom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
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

let cleanup: (() => void)[] = []
afterEach(() => {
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
