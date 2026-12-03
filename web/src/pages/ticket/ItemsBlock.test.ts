import { beforeEach, describe, expect, it, vi } from 'vitest'
import { clearCache } from '../../api/useApi'
import { forgetWholeItems, itemsThatFit, ownerWords, readItems, wholeItem } from './ItemsBlock'

const get = vi.fn()
vi.mock('../../api/client', async (orig) => {
  const real = await orig<typeof import('../../api/client')>()
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { ...real.api, GET: (...a: unknown[]) => get(...a) } }
})

describe('readItems (ui_items_whole; R367, BAT-142)', () => {
  // A 190-character step and a 190-character Done when: item.list cuts the row's Done when to fit 360 bytes.
  const text = 'The receipt prints the gift note under the wrap line, in the same type as the line items, and a note longer than the line wraps to a second line rather than being cut off at the edge of the slip'.slice(0, 190)
  const doneWhen = 'A person who orders with a gift note sees the note printed on the receipt under the wrap line, whole, and a note of two hundred characters wraps onto a second line with none of its words lost'.slice(0, 190)
  const cut = { id: 'i_1', text, done_when: doneWhen.slice(0, 60), state: 'open', owner: '', position: 1, version: 3, truncated: true }
  const plain = { id: 'i_2', text: 'The note field on the payment step', done_when: 'It saves with the order', state: 'open', owner: '', position: 2, version: 1 }
  const whole = { ...cut, done_when: doneWhen, owner: 'role:reviewer', truncated: undefined }
  beforeEach(() => {
    get.mockReset()
    forgetWholeItems()
  })

  it('keeps each whole read by item and version: a reload reads only a row whose version moved, and the outcome reuses the rows read (ui_items_whole_kept; R372)', async () => {
    let row = cut
    get.mockImplementation(async (path: string) => ({ data: path.endsWith('{id}') ? { item: whole } : { items: [row, plain] } }))
    const reads = () => get.mock.calls.filter(([p]) => p === '/v1/tickets/{key}/items/{id}').length
    await readItems('PA-7')
    await readItems('PA-7')
    expect(reads()).toBe(1)
    row = { ...cut, version: 4 }
    expect((await readItems('PA-7')).items![0]!.done_when).toBe(doneWhen)
    expect(reads()).toBe(2)
    // Checking and Done read every item whole for its evidence: the cut row once in all, the uncut one once.
    await Promise.all([wholeItem('PA-7', row), wholeItem('PA-7', plain)])
    expect(reads()).toBe(3)
  })

  it('forgets every kept whole read at sign-out, with the read cache (BAT-152)', async () => {
    get.mockImplementation(async () => ({ data: { item: whole } }))
    await wholeItem('PA-7', cut)
    await wholeItem('PA-7', cut)
    expect(get).toHaveBeenCalledTimes(1)
    clearCache()
    await wholeItem('PA-7', cut)
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('reads each row the list cut whole with item.get, and no other', async () => {
    get.mockImplementation(async (path: string) => ({ data: path.endsWith('{id}') ? { item: whole } : { items: [cut, plain] } }))
    const out = await readItems('PA-7')
    expect(text).toHaveLength(190)
    expect(doneWhen).toHaveLength(190)
    expect(out.items![0]).toEqual({ ...cut, done_when: doneWhen, owner: 'role:reviewer', truncated: false })
    expect(out.items![1]).toBe(plain)
    const reads = get.mock.calls.filter(([p]) => p === '/v1/tickets/{key}/items/{id}')
    expect(reads.map(([, o]) => (o as { params: { path: { id: string } } }).params.path.id)).toEqual(['i_1'])
  })

  it('keeps a row as the list gave it when its read fails', async () => {
    get.mockImplementation(async (path: string) => {
      if (path.endsWith('{id}')) throw new Error('gone')
      return { data: { items: [cut, plain] } }
    })
    const out = await readItems('PA-7')
    expect(out.items).toEqual([cut, plain])
  })
})

describe('ownerWords (ruling 19)', () => {
  it('names a handle, a role, and ticket:holder as the holder', () => {
    expect(ownerWords('impl-1')).toBe('impl-1')
    expect(ownerWords('role:reviewer')).toBe('role reviewer')
    expect(ownerWords('ticket:holder')).toBe('the holder')
  })
})

describe('itemsThatFit (ui_items_lines; DC-G4, R146)', () => {
  it('shows as many whole items as fit six lines: one each, two with what done means', () => {
    const plain = { done_when: '' }
    const told = { done_when: 'the cart test passes' }
    expect(itemsThatFit([told, told, told, told])).toBe(3)
    expect(itemsThatFit([plain, plain, plain, plain, plain, plain, plain])).toBe(6)
    expect(itemsThatFit([told, plain, told, plain, plain])).toBe(4)
  })
  it('always shows the first, and nothing when there is none', () => {
    expect(itemsThatFit([])).toBe(0)
    expect(itemsThatFit([{ done_when: 'x' }], 1)).toBe(1)
  })
})
