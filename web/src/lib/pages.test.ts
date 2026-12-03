import { describe, expect, it } from 'vitest'
import { allPages, MAX_PAGES, membershipsCut, moreThanShown, shortfallText } from './pages'

type Page = { rows: number[] | null; next_cursor?: string; total: number }

describe('allPages (ui_all_pages)', () => {
  it('follows next_cursor to the last page and joins the rows in order', async () => {
    const pages: Record<string, Page> = {
      '': { rows: [1, 2], next_cursor: 'a', total: 5 },
      a: { rows: [3, 4], next_cursor: 'b', total: 5 },
      b: { rows: [5], total: 5 },
    }
    const asked: string[] = []
    const got = await allPages(async (cursor?: string): Promise<Page> => {
      asked.push(cursor ?? '')
      return pages[cursor ?? '']
    }, 'rows')
    expect(got.rows).toEqual([1, 2, 3, 4, 5])
    expect(got.next_cursor).toBeUndefined()
    expect(got.total).toBe(5)
    expect(asked).toEqual(['', 'a', 'b'])
  })

  it('stops when a cursor does not move', async () => {
    let calls = 0
    const got = await allPages(async (): Promise<Page> => {
      calls++
      return { rows: [calls], next_cursor: 'same', total: 9 }
    }, 'rows')
    expect(calls).toBe(2)
    expect(got.rows).toEqual([1, 2])
  })
})

describe('a list cut short (ui_list_shortfall)', () => {
  it('keeps the cursor when it stops after MAX_PAGES pages, and says how many it shows of the total', async () => {
    let n = 0
    const got = await allPages(async (): Promise<Page> => {
      n++
      return { rows: [n], next_cursor: `c${n}`, total: 500 }
    }, 'rows')
    expect(n).toBe(MAX_PAGES)
    expect(got.next_cursor).toBe(`c${MAX_PAGES}`)
    expect(shortfallText(got.rows!.length, got)).toBe(`Showing ${MAX_PAGES} of 500.`)
    expect(shortfallText(5, { total: 5 })).toBeUndefined()
  })
})

describe('moreThanShown', () => {
  it('counts what a cut list left out', () => {
    expect(moreThanShown(3, 20)).toBe(17)
    expect(moreThanShown(3, undefined)).toBe(0)
    expect(moreThanShown(3, 3)).toBe(0)
  })
})

describe('membershipsCut (ui_whole_memberships)', () => {
  it('says when a sign-in listed only some memberships', () => {
    expect(membershipsCut({ memberships: [{}], memberships_count: 50, truncated: true })).toBe(true)
    expect(membershipsCut({ memberships: [], memberships_count: 3 })).toBe(true)
    expect(membershipsCut({ memberships: [{}, {}] })).toBe(false)
  })
})
