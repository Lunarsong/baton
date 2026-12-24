// @vitest-environment jsdom
// The ticket reads You asked (needs.get's asked section) only for a viewer
// whose question its stream holds an answer to (R263, R267), or whom Needs
// me's counts (the app bar's read) count an answer waiting on, which may be
// older than the stream's first page (R277): a viewer with neither never
// reads it. The hook runs through the real client, against a fetch that
// answers as the server does and records every read.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'

const server = vi.hoisted(() => {
  const state: { seen: string[]; answers: number; hold?: Promise<void> } = { seen: [], answers: 0 }
  // The client is made when its module loads, with the fetch there then.
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const r = input instanceof Request ? input : new Request(String(input), init)
    const u = new URL(r.url)
    state.seen.push(`${r.method} ${u.pathname}${u.search}`)
    const counts = u.searchParams.get('fields') === 'counts'
    if (!counts) await state.hold
    const body = u.pathname !== '/v1/needs' ? {} : counts ? { counts: { answers: state.answers }, unread: 0 } : { sections: [{ section: 'asked', count: 0, more: 0, rows: [] }] }
    return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })
  }) as typeof fetch
  return state
})

import type { EntryRow } from '../../api/types'
import { clearCache } from '../../api/useApi'
import { useAskedHere } from './asked'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const row = (x: Partial<EntryRow>) => ({ type: 'note', author: 'lead', state: 'open', ...x }) as EntryRow
// lead's question, answered by impl-2; ana's open question; a note of ana's.
const stream = [
  row({ id: 'e_q', type: 'question', author: 'lead', state: 'answered', why: { reason: 'answered', by: 'e_a' } as EntryRow['why'] }),
  row({ id: 'e_a', type: 'answer', author: 'impl-2', target: 'e_q' }),
  row({ id: 'e_q2', type: 'question', author: 'ana', state: 'open' }),
  row({ id: 'e_n', type: 'note', author: 'ana' }),
]

// Each render's settled, in order.
let settles: boolean[] = []
function Probe({ me, rows }: { me: string; rows: EntryRow[] }) {
  const { answers, settled } = useAskedHere(rows, me, 'PA', 'PA-1')
  settles.push(settled)
  return <span data-answers={answers.size} />
}

async function view(me: string, rows = stream) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<Probe me={me} rows={rows} />))
  await act(async () => new Promise((r) => setTimeout(r, 20)))
  const answers = host.querySelector('span')!.dataset.answers
  await act(async () => root.unmount())
  host.remove()
  return answers
}

afterEach(() => {
  server.seen = []
  server.answers = 0
  server.hold = undefined
  clearCache()
})

const sectionReads = () => server.seen.filter((s) => s.startsWith('GET /v1/needs') && s.includes('section=asked'))

describe('the ticket’s You asked read', () => {
  it('is never made for a viewer who asked nothing answered on the ticket and has no answer counted', async () => {
    for (const me of ['ana', 'impl-2', 'rev-1', '']) {
      expect(await view(me)).toBe('0')
      expect(sectionReads()).toEqual([])
    }
    // Signed out, not even the counts are read.
    server.seen = []
    await view('')
    expect(server.seen.filter((s) => s.startsWith('GET /v1/needs'))).toEqual([])
  })

  it('is made, for the asked section, for the viewer whose question the stream holds an answer to', async () => {
    expect(await view('lead')).toBe('1')
    const reads = sectionReads()
    expect(reads).toHaveLength(1)
    expect(reads[0]).toContain('workspace=PA')
  })

  it('is made when the Dashboard counts an answer waiting on the viewer, though the stream holds none of it (R277)', async () => {
    server.answers = 1
    expect(await view('lead', [])).toBe('0')
    const reads = sectionReads()
    expect(reads).toHaveLength(1)
    expect(reads[0]).toContain('workspace=PA')
  })

  // Another answer already waits on lead, so the read's key is set when
  // the ticket opens; an answer that arrives later, live, is read again.
  it('is made again when the stream gains an answer to the viewer’s question that no mark holds, and only then', async () => {
    server.answers = 1
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const step = async (rows: EntryRow[]) => {
      await act(async () => root.render(<Probe me="lead" rows={rows} />))
      await act(async () => new Promise((r) => setTimeout(r, 20)))
      return sectionReads().length
    }
    expect(await step([])).toBe(1)
    // The stream's first page, with an answer lead accepted long ago: no read for it.
    const loaded = stream.map((r, i) => ({ ...r, seq: i + 1 }))
    expect(await step(loaded)).toBe(1)
    // impl-2 answers lead's second question, live: the section is read again.
    const live = [
      ...loaded,
      row({ id: 'e_q3', seq: 5, type: 'question', author: 'lead', state: 'answered', why: { reason: 'answered', by: 'e_a3' } as EntryRow['why'] }),
      row({ id: 'e_a3', seq: 6, type: 'answer', author: 'impl-2', target: 'e_q3' }),
    ]
    expect(await step(live)).toBe(2)
    // The read gave no row for it (here, none at all): it is not read a third time.
    expect(await step([...live, row({ id: 'e_n2', seq: 7, type: 'note', author: 'ana' })])).toBe(2)
    await act(async () => root.unmount())
    host.remove()
  })

  // The section's read began before the answer was there, so what it brings
  // lacks it, though the stream holds it by then: it is read once more.
  it('is made again for an answer the stream gains while the section is still being read', async () => {
    server.answers = 1
    let go = () => {}
    server.hold = new Promise<void>((r) => (go = r))
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    const step = async (rows: EntryRow[]) => {
      await act(async () => root.render(<Probe me="lead" rows={rows} />))
      await act(async () => new Promise((r) => setTimeout(r, 20)))
      return sectionReads().length
    }
    const asked = row({ id: 'e_q3', seq: 1, type: 'question', author: 'lead', state: 'open' })
    expect(await step([asked])).toBe(1)
    const live = [
      { ...asked, state: 'answered', why: { reason: 'answered', by: 'e_a3' } } as EntryRow,
      row({ id: 'e_a3', seq: 2, type: 'answer', author: 'impl-2', target: 'e_q3' }),
    ]
    expect(await step(live)).toBe(1)
    go()
    expect(await step(live)).toBe(2)
    expect(await step([...live, row({ id: 'e_n2', seq: 3, type: 'note', author: 'ana' })])).toBe(2)
    await act(async () => root.unmount())
    host.remove()
  })

  // A link's arrival waits for it (Ticket.tsx), so the stream already draws a waiting answer whole.
  it('is settled only once the reads it makes have answered; at once for nobody signed in', async () => {
    settles = []
    await view('lead')
    expect(settles[0]).toBe(false)
    expect(settles.at(-1)).toBe(true)
    settles = []
    clearCache()
    await view('ana')
    expect(settles[0]).toBe(false)
    expect(settles.at(-1)).toBe(true)
    settles = []
    await view('')
    expect(settles.every(Boolean)).toBe(true)
  })
})
