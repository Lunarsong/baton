// @vitest-environment jsdom
// What agents decided without the viewer (BAT-185): one card for each
// agent, folded when it holds many; Confirm, Confirm all and Change…, each
// with its undo window; and what was refused stays, saying why.
import { act, createRef } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { DecisionRow } from '../../api/types'
import { api } from '../../api/client'
import { hideHold, liveHolds, undoHold } from '../../lib/heldSend'
import { OwnRecords } from './OwnRecords'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.UTC(2026, 11, 20, 12)
const DAY = 86_400_000
const rec = (n: number, by = 'impl-1'): DecisionRow =>
  ({ key: `PA-D${n}`, question: `Call ${n}`, raised_by: by, raised_at: NOW - n * 1000, version: n, state: 'answered', ticket: `PA-${n}`, waiting_for: 'ratify', own_record: { source: `pull request ${n}`, stands_at: NOW + 7 * DAY, may_change: true } }) as DecisionRow

let host: HTMLElement
let root: ReturnType<typeof createRoot>
const post = vi.fn()
beforeEach(() => {
  vi.useFakeTimers()
  post.mockReset()
  vi.spyOn(api, 'POST').mockImplementation(post as never)
  host = document.body.appendChild(document.createElement('div'))
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  for (const h of [...liveHolds()]) {
    undoHold(h)
    hideHold(h)
  }
  host.remove()
  vi.restoreAllMocks()
  vi.useRealTimers()
})
const shown = createRef<string[]>() as { current: string[] }
const draw = (rows: DecisionRow[], total = rows.length) =>
  act(() =>
    root.render(
      <MemoryRouter>
        <OwnRecords rows={rows} total={total} start={2} focus={-1} onFocus={() => {}} shown={shown} />
      </MemoryRouter>,
    ),
  )
const all = (id: string) => [...host.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)]
const press = (el: HTMLElement) => act(() => el.click())
const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms))
const reply = (data: unknown, status = 200) => ({ data, response: new Response(null, { status }) })

describe('OwnRecords', () => {
  it('offers a change only where the server says that the viewer may make one', () => {
    draw([rec(1), { ...rec(2), own_record: { ...rec(2).own_record!, may_change: false } }])
    expect(all('own-confirm')).toHaveLength(2)
    expect(all('own-change').map((b) => b.closest<HTMLElement>('[data-key]')!.dataset.key)).toEqual(['PA-D1'])
  })

  it('draws one card for each agent, and folds one of many behind its head', () => {
    draw([rec(1), rec(2), ...[3, 4, 5, 6, 7, 8].map((n) => rec(n, 'rev-1'))])
    expect(all('own-card').map((c) => c.querySelector('h2')!.textContent)).toEqual(['2 decided without you, by impl-1', '6 decided without you, by rev-1'])
    expect(shown.current).toEqual(['PA-D1', 'PA-D2'])
    expect(all('own-row').map((r) => r.dataset.rowIndex)).toEqual(['2', '3'])
    press(all('own-show')[0])
    expect(shown.current).toHaveLength(8)
  })

  it('confirms all in one request after its undo window, and says which was refused and why', async () => {
    post.mockResolvedValue(reply({ results: [{ index: 0, status: 200, ack: {} }, { index: 1, status: 409, problem: { code: 'version_conflict' } }] }))
    draw([rec(1), rec(2)])
    press(all('own-confirm-all')[0])
    expect(all('own-held')[0].textContent).toBe('Confirming 2 in 10 s')
    expect(document.activeElement).toBe(all('own-undo')[0])
    press(all('own-undo')[0])
    await wait(11_000)
    expect(post).not.toHaveBeenCalled()
    press(all('own-confirm-all')[0])
    await wait(11_000)
    expect(post).toHaveBeenCalledTimes(1)
    expect(post.mock.calls[0][0]).toBe('/v1/decisions/answers')
    expect(post.mock.calls[0][1].body.answers).toMatchObject([
      { decision: 'PA-D1', kind: 'ratify', expected_version: 1 },
      { decision: 'PA-D2', kind: 'ratify', expected_version: 2 },
    ])
    expect(all('own-failed').map((f) => [f.closest<HTMLElement>('[data-key]')!.dataset.key, f.textContent])).toEqual([['PA-D2', 'It changed since you read it. Look again, then confirm it.']])
  })

  it('sends more than a batch holds in parts, and a part that fails says so for its own', async () => {
    const ok = (n: number) => reply({ results: Array.from({ length: n }, (_, index) => ({ index, status: 200, ack: {} })) })
    post.mockResolvedValueOnce(ok(50)).mockRejectedValueOnce(new Error('No connection.'))
    draw(Array.from({ length: 53 }, (_, i) => rec(i + 1)))
    press(all('own-show')[0])
    press(all('own-confirm-all')[0])
    await wait(11_000)
    expect(post.mock.calls.map((c) => c[1].body.answers.length)).toEqual([50, 3])
    expect(all('own-failed').map((f) => f.closest<HTMLElement>('[data-key]')!.dataset.key)).toEqual(['PA-D51', 'PA-D52', 'PA-D53'])
  })

  it('changes one in words, keeps them on Undo, and leaves it out of Confirm all while it is written', async () => {
    post.mockResolvedValue(reply({ decision: {}, unblocked_count: 0 }))
    draw([rec(1), rec(2), rec(3)])
    press(all('own-change')[0])
    expect(all('own-confirm-all')[0].textContent).toContain('Confirm all 2')
    const send = () => all('own-change-send')[0] as HTMLButtonElement
    expect(send().disabled).toBe(true)
    const box = all('own-change-text')[0] as HTMLTextAreaElement
    act(() => {
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(box, 'Keep both.')
      box.dispatchEvent(new Event('input', { bubbles: true }))
    })
    // Settled meanwhile: the line stays while its change is written.
    draw([rec(2), rec(3)])
    expect(all('own-change-text')).toHaveLength(1)
    press(send())
    press(all('own-undo')[0])
    expect((all('own-change-text')[0] as HTMLTextAreaElement).value).toBe('Keep both.')
    press(send())
    await wait(11_000)
    const [path, { params, body }] = post.mock.calls[0]
    expect([path, params.path.key]).toEqual(['/v1/decisions/{key}/answers', 'PA-D1'])
    expect(body).toMatchObject({ kind: 'override', text: 'Keep both.', expected_version: 1 })
    expect(body).not.toHaveProperty('option')
    expect(all('own-change-text')).toHaveLength(0)
  })

  it('keeps the words of a change to one that was answered meanwhile, and says so for a person', async () => {
    post.mockResolvedValue({ error: { type: 'about:blank', title: 'Conflict', status: 409, code: 'version_conflict', detail: 'PA-D1 is at version 2; you sent 1.', fix: 'Merge into current.', retryable: false }, response: new Response(null, { status: 409 }) })
    draw([rec(1), rec(2)])
    press(all('own-change')[0])
    act(() => {
      const box = all('own-change-text')[0] as HTMLTextAreaElement
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(box, 'Keep both.')
      box.dispatchEvent(new Event('input', { bubbles: true }))
    })
    press(all('own-change-send')[0])
    await wait(11_000)
    expect(all('own-failed').map((f) => f.textContent)).toEqual(['It changed since you read it. Your words are kept: open it to see what stands now.'])
    expect((all('own-change-text')[0] as HTMLTextAreaElement).value).toBe('Keep both.')
  })

  it('says how many it shows when there are more than were read', () => {
    draw([rec(1), rec(2)], 230)
    expect(all('own-more')[0].textContent).toContain('Showing 2 of 230.')
  })
})
