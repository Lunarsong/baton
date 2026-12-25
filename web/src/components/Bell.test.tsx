// @vitest-environment jsdom
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import { clearCache } from '../api/useApi'
import type { Notification } from '../lib/notifications'
import { Bell } from './Bell'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let done = () => {}
afterEach(() => {
  done()
  clearCache()
  vi.restoreAllMocks()
})

const tid = (id: string) => `[data-testid="${id}"]`
const row = (n: number) => ({ id: `e1.${n}`, kind: 'claim_broken', workspace: 'PA', ticket: `PA-${n}`, actor: 'lead', at: 0, new: true, text: `lead broke your claim on PA-${n}: it stood idle` }) as unknown as Notification

/** The bell with its reads held: answer(rows) lets the reads asked for so far come back. */
async function bell() {
  let waiting: ((v: unknown) => void)[] = []
  vi.spyOn(api, 'GET').mockImplementation((() => new Promise((r) => waiting.push(r))) as never)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter><Bell names={new Map()} /></MemoryRouter>))
  done = () => {
    act(() => root.unmount())
    host.remove()
  }
  let asOf = 60
  const answer = (...rows: Notification[]) =>
    act(async () => {
      const w = waiting
      waiting = []
      for (const r of w) r({ data: { notifications: rows, new: rows.length, as_of: { PA: asOf++ } }, response: new Response('{}') })
    })
  const fail = () =>
    act(async () => {
      const w = waiting
      waiting = []
      for (const r of w) r({ error: { type: 'about:blank', title: 'No', status: 500, code: 'internal', detail: 'No.' }, response: new Response('{}', { status: 500 }) })
    })
  const press = () => act(async () => host.querySelector<HTMLElement>(tid('bell'))!.click())
  const markAll = () => act(async () => host.querySelector<HTMLElement>(tid('bell-read-all'))!.click())
  const again = () => act(async () => window.dispatchEvent(new Event('focus')))
  const text = () => host.querySelector(tid('bell-list'))?.textContent ?? ''
  const rows = () => host.querySelectorAll(tid('bell-row')).length
  const pill = () => host.querySelector(tid('bell-pill'))?.textContent
  return { answer, fail, press, markAll, again, text, rows, pill }
}

it('opened before its first read, the list says it is reading, then shows the rows, none behind a pill', async () => {
  const b = await bell()
  await b.press()
  expect(b.text()).toContain('Reading your notifications…')
  await b.answer(row(7))
  expect(b.rows()).toBe(1)
  expect(b.pill()).toBeUndefined()
  expect(b.text()).not.toContain('No notifications.')
})

it('opened empty, it takes the first rows to come at once and holds the next behind the pill', async () => {
  const b = await bell()
  await b.answer()
  await b.press()
  expect(b.text()).toContain('No notifications.')
  await b.answer(row(7))
  expect(b.rows()).toBe(1)
  await b.again()
  await b.answer(row(8), row(7))
  expect(b.rows()).toBe(1)
  expect(b.pill()).toBe('1 new')
})

it('a first read that failed says so, not No notifications, and the next read shows the rows', async () => {
  const b = await bell()
  await b.press()
  await b.fail()
  expect(b.text()).toContain('could not be read')
  expect(b.text()).not.toContain('No notifications.')
  await b.again()
  await b.answer(row(7))
  expect(b.rows()).toBe(1)
})

it('its rows gone while it is open, a new one waits behind the pill, beside no word that there are none', async () => {
  const b = await bell()
  await b.answer(row(7))
  await b.press()
  await b.answer(row(8))
  expect(b.rows()).toBe(0)
  expect(b.pill()).toBe('1 new')
  expect(b.text()).not.toContain('No notifications.')
})

it('Mark all read after rows came into an empty list reads to the read that brought them', async () => {
  const b = await bell()
  const sent = vi.spyOn(api, 'POST').mockImplementation((async () => ({ data: {}, response: new Response('{}') })) as never)
  await b.answer()
  await b.press()
  await b.answer({ ...row(7), id: 'PA:7', seq: 7 })
  await b.markAll()
  expect(sent.mock.calls.map((c) => (c[1] as { body: unknown }).body)).toEqual([{ scope: 'notify', workspace: 'PA', seq: 61 }])
})
