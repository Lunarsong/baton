import { describe, expect, it } from 'vitest'
import { parseLinkFragment } from './links'

describe('parseLinkFragment (ui_link_handle)', () => {
  it('reads the token and the handle the link names', () => {
    expect(parseLinkFragment('#bt_in_ABC123&handle=dev-1')).toEqual({ token: 'bt_in_ABC123', handle: 'dev-1' })
  })
  it('reads a link without a handle as its token alone', () => {
    expect(parseLinkFragment('#bt_in_ABC123')).toEqual({ token: 'bt_in_ABC123' })
  })
})
