// Put it in Now on a stale focus (review 44, S1): a 409 version_conflict
// reads the focus again and tries once more by itself, on the version it
// read; stale again, it ends in a person's words (FocusMoved), never the
// API's words for agents. An arc placed meanwhile needs no second save, and
// a Now filled meanwhile is said so, not refused too_many_in_now.
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import type { Focus } from '../../lib/arcs'
import { FocusMoved, putArc } from './data'

const get = vi.fn()
const put = vi.fn()
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { GET: (...a: unknown[]) => get(...a), PUT: (...a: unknown[]) => put(...a) } }
})
afterEach(() => {
  get.mockReset()
  put.mockReset()
})

const at = (version: number, more: Partial<Focus> = {}) => ({ version, now_max: 3, loose_at: 1, now: [{ arc: 'PA-1', at_least: 0, at_most: 0 }], next: [], paused: [], ...more }) as unknown as Focus
const stale = () => {
  throw new ApiError({ type: 'about:blank', title: 'Version conflict', status: 409, code: 'version_conflict', detail: 'Focus PA is at version 2; you sent 1. Resend with expected_version 2.' } as never)
}
const sent = () => put.mock.calls.map((c) => (c[1] as { body: { expected_version: number; now?: { arc: string }[] } }).body)

describe('Put it in Now on a stale focus', () => {
  it('reads the focus again and saves on the version it read, with no second click', async () => {
    put.mockImplementationOnce(stale).mockResolvedValueOnce({ data: { version: 3 } })
    get.mockResolvedValueOnce({ data: at(2, { next: [{ arc: 'PA-3' }] }) })
    expect(await putArc('PA', 'PA-3', 'now', at(1))).toEqual({ version: 3, lane: 'now' })
    expect(get).toHaveBeenCalledTimes(1)
    expect(sent().map((b) => b.expected_version)).toEqual([1, 2])
    expect(sent()[1]!.now!.map((r) => r.arc)).toEqual(['PA-1', 'PA-3'])
  })

  it('stale twice: a person’s words, not the API’s', async () => {
    put.mockImplementation(stale)
    get.mockResolvedValue({ data: at(2) })
    const e = await putArc('PA', 'PA-3', 'now', at(1)).catch((x: unknown) => x)
    expect(e).toBeInstanceOf(FocusMoved)
    expect((e as Error).message).toBe('PA-3 isn’t in Now: the focus changed while this saved, and again as it tried once more. Nothing was saved, so try again.')
    expect((e as Error).message).not.toContain('expected_version')
    expect(put).toHaveBeenCalledTimes(2)
  })

  it('placed meanwhile: no second save', async () => {
    put.mockImplementationOnce(stale)
    get.mockResolvedValueOnce({ data: at(2, { now: [{ arc: 'PA-1' }, { arc: 'PA-3' }] } as Partial<Focus>) })
    expect(await putArc('PA', 'PA-3', 'now', at(1))).toEqual({ version: 2, lane: 'now' })
    expect(put).toHaveBeenCalledTimes(1)
  })

  it('Now filled meanwhile: says so, with no second save', async () => {
    put.mockImplementationOnce(stale)
    get.mockResolvedValueOnce({ data: at(2, { now_max: 1 }) })
    const e = await putArc('PA', 'PA-3', 'now', at(1)).catch((x: unknown) => x)
    expect(e).toBeInstanceOf(FocusMoved)
    expect((e as Error).message).toBe('PA-3 isn’t in Now: Now filled while this saved (1 of 1). Nothing was saved.')
    expect(put).toHaveBeenCalledTimes(1)
  })

  it('any other refusal is the API’s, unchanged', async () => {
    const refused = new ApiError({ type: 'about:blank', title: 'Forbidden', status: 403, code: 'forbidden', detail: 'No.' } as never)
    put.mockRejectedValueOnce(refused)
    await expect(putArc('PA', 'PA-3', 'now', at(1))).rejects.toBe(refused)
    expect(get).not.toHaveBeenCalled()
  })
})
