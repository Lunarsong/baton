import { describe, expect, it } from 'vitest'
import { moveIsPrimary } from './TicketHeader'

describe('the ticket\'s one primary action (R92; ui_summary_edit_one_primary)', () => {
  it('is Move when nothing else asks for it', () => {
    expect(moveIsPrimary(false, false)).toBe(true)
  })
  it('steps back while an approval waits on the viewer', () => {
    expect(moveIsPrimary(true, false)).toBe(false)
  })
  it('steps back while the summary is edited, whose Save summary is the primary', () => {
    expect(moveIsPrimary(false, true)).toBe(false)
  })
})
