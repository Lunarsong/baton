// A field that holds a list of words reads one per line in Details, as the
// brief reads its no-gos (BAT-210), never as the list's JSON.
import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it } from 'vitest'
import type { TicketView } from '../../api/types'
import { DetailsPanel } from './SidePanels'

const t = {
  key: 'PA-1',
  title: 'Gift cards',
  type: 'arc',
  state: 'building',
  labels: [],
  fields: { no_gos: ['No cards that never expire', 'No cash for a card’s balance'], rows: [{ a: '1' }] },
  created: { by: { handle: 'lead' }, at: 0 },
  changed: { by: { handle: 'lead' }, at: 0 },
  created_by: { handle: 'lead' },
  created_at: 0,
} as unknown as TicketView

it('reads a list of words one per line, and a table field still as a table', () => {
  const html = renderToStaticMarkup(<DetailsPanel t={t} cfg={undefined} now={0} canWrite={false} onEdit={() => {}} />)
  const items = [...html.matchAll(/<li>(.*?)<\/li>/g)].map((m) => m[1].replace(/<[^>]+>/g, ''))
  expect(items).toEqual(['No cards that never expire', 'No cash for a card’s balance'])
  expect(html).not.toContain('[&quot;No cards')
  expect(html).toContain('<table')
})
