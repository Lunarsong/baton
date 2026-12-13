// @vitest-environment jsdom
// Finished's list (BAT-249): Select all takes the rows folded behind Show
// more too; Dismiss selected and Send back selected send the rows chosen
// and no other; Dismiss all sends all; Send back asks for one reason
// first; a done row offers Reopen.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { FinishedRow } from '../../lib/finished'
import { FinishedList, FOLD_AT, type FinishedListProps } from './Finished'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const NOW = new Date(2026, 11, 2, 15, 0).getTime()
const row = (i: number): FinishedRow => ({
  id: `e1.${100 - i}`,
  by: 'review',
  at: NOW - (i + 1) * 60_000,
  workspace: 'PA',
  ticket: `PA-${100 - i}`,
  title: `Ticket ${i}`,
  state: i === 1 ? 'done' : 'approved',
  version: 4,
  review: `e_01REVIEW${i}`,
  reviewer: { handle: 'rev-2', kind: 'agent' },
  send_back: i !== 1,
  reopen: i === 1,
})
const ROWS = Array.from({ length: FOLD_AT + 5 }, (_, i) => row(i))

function mount(over: Partial<FinishedListProps> = {}) {
  const onDismiss = vi.fn(async () => 1)
  const onBack = vi.fn(async () => ({ kind: 'send' as const, moved: 1, not: [] }))
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <FinishedList rows={ROWS} beyond={0} now={NOW} category={(_w, st) => (st === 'done' ? 'done' : 'review')} wsName={() => 'Project A'} onDismiss={onDismiss} onBack={onBack} {...over} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { onDismiss, onBack }
}

const q = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`)!
const click = async (el: Element) => act(async () => (el as HTMLElement).click())
const pickOf = (key: string) => document.querySelector<HTMLInputElement>(`[data-testid="finished-row"][data-key="${key}"] [data-testid="finished-pick"]`)!

describe('Finished (BAT-249)', () => {
  it('Select all takes the folded rows; Dismiss selected sends the rows chosen and no other', async () => {
    const { onDismiss } = mount()
    expect(document.querySelectorAll('[data-testid="finished-row"]').length).toBe(FOLD_AT)
    expect(q('finished-more').textContent).toBe('5 more · Show all')
    expect(q('finished-select-all').parentElement?.textContent).toBe(`Select all ${ROWS.length}`)
    await click(q('finished-select-all'))
    await click(pickOf('PA-98'))
    await click(q('finished-dismiss'))
    const ids = ROWS.map((r) => r.id).filter((id) => id !== 'e1.98')
    expect(onDismiss).toHaveBeenCalledWith({ ids })
    expect(ids).toContain(ROWS[ROWS.length - 1]!.id)
    expect(q('finished-result').textContent).toBe('Dismissed 1.')
  })

  it("a day's checkbox takes the day's folded rows too", async () => {
    const { onDismiss } = mount()
    await click(document.querySelector('[aria-label="Select Today"]')!)
    await click(q('finished-dismiss'))
    expect(onDismiss).toHaveBeenCalledWith({ ids: ROWS.map((r) => r.id) })
  })

  it('Dismiss all sends all', async () => {
    const { onDismiss } = mount()
    await click(q('finished-dismiss-all'))
    expect(onDismiss).toHaveBeenCalledWith({ all: true })
  })

  it('Send back selected asks for one reason, then sends the rows chosen and no other', async () => {
    const { onBack } = mount()
    await click(q('finished-select-all'))
    await click(pickOf('PA-97'))
    await click(q('finished-send-back'))
    const listed = [...document.querySelectorAll('[data-testid="back-confirm-row"]')].map((e) => e.getAttribute('data-key'))
    expect(listed).toHaveLength(ROWS.length - 1)
    expect(listed).not.toContain('PA-97')
    const go = document.querySelector<HTMLButtonElement>('[data-testid="back-confirm-go"]')!
    expect(go.disabled).toBe(true)
    const input = document.querySelector<HTMLInputElement>('[data-testid="back-reason"]')!
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, 'The totals need another look.')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await click(go)
    expect(onBack).toHaveBeenCalledTimes(1)
    const [kind, sent, reason] = onBack.mock.calls[0] as unknown as [string, FinishedRow[], string]
    expect(kind).toBe('send')
    expect(reason).toBe('The totals need another look.')
    expect(sent.map((r) => r.ticket)).toEqual(ROWS.map((r) => r.ticket).filter((k) => k !== 'PA-97'))
    expect(q('finished-result').textContent).toBe('Sent back 1.')
  })

  it('a done row offers Reopen; an approved one Send back', async () => {
    mount()
    const done = document.querySelector('[data-testid="finished-row"][data-key="PA-99"]')!
    expect(done.querySelector('[data-testid="finished-row-reopen"]')).not.toBeNull()
    expect(done.querySelector('[data-testid="finished-row-send-back"]')).toBeNull()
    await click(done.querySelector('[data-testid="finished-row-reopen"]')!)
    const confirm = document.querySelector('[data-testid="back-confirm"]')!
    expect(confirm.textContent).toMatch(/Reopen PA-99\?/)
    // One ticket, in single words (BAT-30, L3).
    expect(confirm.textContent).toMatch(/The ticket reopens with this reason\./)
    expect(confirm.textContent).not.toMatch(/Each ticket/)
    expect(document.querySelector('[data-testid="back-confirm-go"]')?.textContent).toBe('Reopen')
  })

  it("a row's Reopen goes to the page's move when it gives one (BAT-30, M1)", async () => {
    const onReopen = vi.fn()
    mount({ onReopen })
    await click(document.querySelector('[data-testid="finished-row"][data-key="PA-99"] [data-testid="finished-row-reopen"]')!)
    expect(onReopen).toHaveBeenCalledWith(expect.objectContaining({ ticket: 'PA-99' }))
    expect(document.querySelector('[data-testid="back-confirm"]')).toBeNull()
  })

  it('Now shows the state by its name, as C-finished draws it (BAT-30, L2)', () => {
    mount({ rows: ACTS, label: (_w, st) => (st === 'wont-fix' ? "Won't fix" : st) })
    expect(rowOf('PB-14').querySelector('[data-testid="finished-now"]')?.textContent).toBe("won't fix")
  })
})

const ACTS: FinishedRow[] = [
  { id: 'e1.900', at: NOW - 30_000, by: 'review', workspace: 'PA', ticket: 'PA-3', title: 'Retry the export', state: 'approved', version: 2, review: 'e_01REVIEW', reviewer: { handle: 'rev-2', kind: 'agent' }, send_back: true, reopen: false },
  { id: 'e1.899', at: NOW - 40_000, by: 'coordinator', workspace: 'PA', ticket: 'PA-9', title: 'Search that forgives typos', state: 'dropped', version: 5, send_back: false, reopen: false, actor: 'lead-coord', act: 'dropped', to: 'dropped', reason: 'no budget this quarter', undo: 'restore', restore_to: 'shaping', read: 'ticket.get' },
  { id: 'e1.898', at: NOW - 50_000, by: 'coordinator', workspace: 'PA', ticket: '', title: 'Which currency?', state: 'answered', version: 0, send_back: false, reopen: false, actor: 'lead-coord', act: 'answered', reason: 'Option B, the home currency', undo: 'override', object: 'PA-D7', read: 'decision.get' },
  { id: 'e1.897', at: NOW - 60_000, by: 'coordinator', workspace: 'PB', ticket: 'PB-14', title: 'Export fails on leap days', state: 'wont-fix', version: 3, send_back: false, reopen: false, actor: 'lead-coord', act: 'wont_fix', to: 'wont-fix', reason: 'duplicate of PB-12', undo: 'reopen', read: 'ticket.get' },
  { id: 'e1.896', at: NOW - 70_000, by: 'coordinator', workspace: 'PB', ticket: 'PB-3', title: 'Import the statement', state: 'in-progress', version: 3, send_back: false, reopen: false, actor: 'lead-coord', act: 'wait_cancelled', reason: 'the vendor replied by mail', undo: 'ticket', read: 'ticket.get' },
]
const rowOf = (key: string) => document.querySelector<HTMLElement>(`[data-testid="finished-row"][data-key="${key}"]`)!

describe("coordinators' acts in Finished (BAT-D54 C)", () => {
  it('names who did it in Done by, with the chip, and what happened and why', () => {
    mount({ rows: ACTS, label: (_w, st) => (st === 'shaping' ? 'Shaping' : st === 'wont-fix' ? "Won't fix" : st) })
    expect(rowOf('PA-9').querySelector('[data-testid="finished-by"]')?.textContent).toMatch(/lead-coord\s*coordinator/)
    expect(rowOf('PA-9').querySelector('[data-testid="finished-line"]')?.textContent).toMatch(/^Dropped: no budget this quarter/)
    expect(rowOf('PB-14').querySelector('[data-testid="finished-line"]')?.textContent).toMatch(/^Moved to won't fix: duplicate of PB-12/)
    expect(rowOf('PA-3').querySelector('[data-testid="finished-line"]')?.textContent).toMatch(/^Approved by review/)
    expect(rowOf('PA-D7').querySelector('a')?.getAttribute('href')).toBe('/d/PA-D7')
  })
  it("each act offers its own undo: Restore to restore_to, Reopen, Override, else Open", () => {
    const onRestore = vi.fn()
    mount({ rows: ACTS, label: (_w, st) => (st === 'shaping' ? 'Shaping' : st), onRestore })
    const restore = rowOf('PA-9').querySelector<HTMLElement>('[data-testid="finished-row-restore"]')!
    expect(restore.textContent).toBe('Restore to Shaping…')
    act(() => restore.click())
    expect(onRestore).toHaveBeenCalledWith(ACTS[1])
    expect(rowOf('PB-14').querySelector('[data-testid="finished-row-reopen"]')?.textContent).toBe('Reopen…')
    expect(rowOf('PA-D7').querySelector('[data-testid="finished-row-override"]')?.getAttribute('href')).toBe('/d/PA-D7')
    const open = rowOf('PB-3').querySelector('[data-testid="finished-row-open"]')
    expect(open?.textContent).toBe('Open PB-3')
    expect(rowOf('PB-3').querySelector('button')).toBeNull()
  })
  it('the filter keeps By coordinators or Approved by review; Send back counts approved tickets alone', async () => {
    const onFilter = vi.fn()
    mount({ rows: ACTS, filter: 'coordinators', onFilter })
    expect([...document.querySelectorAll('[data-testid="finished-row"]')].map((r) => r.getAttribute('data-key'))).toEqual(['PA-9', 'PA-D7', 'PB-14', 'PB-3'])
    expect(q('finished-select-all').parentElement?.textContent).toBe('Select all 4')
    await click([...document.querySelectorAll('[data-testid="finished-filter"] [role=tab]')].find((b) => b.textContent?.startsWith('Approved by review'))!)
    expect(onFilter).toHaveBeenCalledWith('review')
  })
  it('Send back selected counts the approved tickets picked, and says so when acts are picked too', async () => {
    mount({ rows: ACTS })
    await click(pickOf('PA-3'))
    await click(pickOf('PA-9'))
    expect(q('finished-send-back').textContent).toBe('Send back selected (1)')
    expect(q('finished-dismiss').textContent).toBe('Dismiss selected (2)')
    expect(q('finished-picked-note').textContent).toMatch(/1 of the 2 picked/)
  })
})
