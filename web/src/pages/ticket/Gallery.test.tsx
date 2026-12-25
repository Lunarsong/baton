// @vitest-environment jsdom
// The gallery's reads (BAT-154): one read of the ticket's attachments, each
// live row with its metadata, gives every tile, chip and count, with no
// read for each tile; each kind counts its live files and its redacted
// ones, never a withdrawn one (review round 2, S4).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearCache } from '../../api/useApi'
import { Gallery } from './Gallery'

const row = (id: string, kind: string, state: string, meta?: Record<string, string>) => ({ id, filename: `${id}.png`, kind, media_type: 'image/png', size: 10, state, linted: true, by: 'impl-1', at: 0, used: 0, ...(meta ? { meta } : {}) })
const ROWS = [row('at_1', 'image', 'ready', { screen: 'checkout' }), row('at_2', 'image', 'no_preview'), row('at_3', 'text', 'ready'), row('at_4', 'image', 'redacted'), row('at_5', 'image', 'withdrawn')]
const sent: { path: string; query: Record<string, unknown> }[] = []
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
    api: {
      GET: vi.fn(async (path: string, init: { params: { query?: Record<string, unknown> } }) => {
        sent.push({ path, query: init.params.query ?? {} })
        return { data: { attachments: ROWS, total: ROWS.length } }
      }),
    },
  }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
const cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.splice(0)) c()
  sent.length = 0
  clearCache()
})

describe('Gallery reads', () => {
  it('reads the ticket’s attachments once, with their metadata, and counts live plus redacted from the rows', async () => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<Gallery ticket="PA-7" canWrite={false} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    await act(async () => {})
    expect(sent).toEqual([{ path: '/v1/tickets/{key}/attachments', query: { state: 'all', meta: true, limit: 200, cursor: undefined } }])
    // The panel's count is All's: three live files and one redacted.
    expect(host.querySelector('h2, h3')?.parentElement?.textContent).toContain('Attachments4')
    expect(host.querySelectorAll('[data-testid="gallery-item"]')).toHaveLength(4)
    expect(host.querySelector('[data-testid="gallery-meta"]')?.textContent).toBe('screen=checkout')
    expect(host.querySelector('a[aria-label^="at_2.png: no preview"]')?.textContent).toBe('No previewtoo large, or it cannot be drawn')
  })

  // R457: the server's place for an arc's pictures reads as a project's, used or redacted.
  it('says the project’s pictures where the server says the arc’s', async () => {
    const used = (id: string, state: string) => ({ ...row(id, 'image', state), used: 1, used_in: "the arc's pictures" }) as (typeof ROWS)[number]
    const kept = ROWS.splice(0, ROWS.length, used('at_6', 'ready'), used('at_7', 'redacted'))
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<Gallery ticket="PA-7" canWrite={false} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
      ROWS.splice(0, ROWS.length, ...kept)
    })
    await act(async () => {})
    expect([...host.querySelectorAll('[data-testid="gallery-used"]')].map((e) => e.textContent)).toEqual(["Used in the project's pictures", "Was in the project's pictures"])
  })
})
