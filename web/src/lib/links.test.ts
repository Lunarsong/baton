import { describe, expect, it } from 'vitest'
import { afterSignIn, parseLinkFragment } from './links'

describe('parseLinkFragment (ui_link_handle)', () => {
  it('reads the token and the handle the link names', () => {
    expect(parseLinkFragment('#bt_in_ABC123&handle=dev-1')).toEqual({ token: 'bt_in_ABC123', handle: 'dev-1' })
  })
  it('reads a link without a handle as its token alone', () => {
    expect(parseLinkFragment('#bt_in_ABC123')).toEqual({ token: 'bt_in_ABC123' })
  })
})

describe('afterSignIn', () => {
  it('keeps the page, its search and its place on the page', () => {
    expect(afterSignIn({ pathname: '/t/PA-1', search: '?view=all', hash: '#entry-e_1' })).toBe('/t/PA-1?view=all#entry-e_1')
  })
  it('leaves out a link’s token, which a mistyped path would put in the address’s query', () => {
    for (const hash of ['#bt_su_ABC123', '#bt_in_ABC123&handle=dev-1', '#bt_rs_ABC123&handle=dev-1']) expect(afterSignIn({ pathname: '/invites', search: '', hash })).toBe('/invites')
  })
})
