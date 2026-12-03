import { describe, expect, it } from 'vitest'
import { dashHref, dashView, decisionsHref } from './dashboard'

describe('the Dashboard views (BAT-244, D115 A)', () => {
  it('reads ?view=, with Waiting on you for anything else', () => {
    expect(dashView('')).toBe('waiting')
    expect(dashView('?view=tickets')).toBe('tickets')
    expect(dashView('?view=decisions&tab=ratify')).toBe('decisions')
    expect(dashView('?view=nope')).toBe('waiting')
  })
  it('links a view with the switcher kept', () => {
    expect(dashHref('waiting')).toBe('/')
    expect(dashHref('tickets', 'PA')).toBe('/?view=tickets&ws=PA')
    expect(dashHref('decisions')).toBe('/?view=decisions')
  })
})

describe('/decide redirects to the Decisions view', () => {
  it('keeps every filter, unchanged and in order', () => {
    expect(decisionsHref('')).toBe('/?view=decisions')
    expect(decisionsHref('?tab=decided&q=refund%20card&ws=PA')).toBe('/?view=decisions&tab=decided&q=refund+card&ws=PA')
    expect(decisionsHref('?others=1&open=PA-D3&urgency=high&kind=choice&ticket=PA-7')).toBe('/?view=decisions&others=1&open=PA-D3&urgency=high&kind=choice&ticket=PA-7')
  })
  it('never carries a second view', () => {
    expect(decisionsHref('?view=tickets&tab=approve')).toBe('/?view=decisions&tab=approve')
  })
})
