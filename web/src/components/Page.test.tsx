// Round 1, R1-06: a page's actions list secondaries first and at most one
// primary, last, as dialog footers do (rulings R92 and R110).
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { Button } from '../ui/Button'
import { actionCount, actionsPlace, Page, primaryLast } from './Page'

describe('primaryLast', () => {
  it('takes secondaries then one primary, last', () => {
    expect(primaryLast([<Button key="a">Add connection</Button>, <Button key="b" variant="primary">Add member</Button>])).toBe(true)
    expect(primaryLast(<Button>Create workspace</Button>)).toBe(true)
  })
  it('refuses a primary first, or two primaries', () => {
    expect(primaryLast([<Button key="a" variant="primary">Add member</Button>, <Button key="b">Add connection</Button>])).toBe(false)
    expect(primaryLast([<Button key="a" variant="primary">Create account</Button>, <Button key="b" variant="primary">Create workspace</Button>])).toBe(false)
  })
})

describe('actionCount', () => {
  it('counts a fragment’s actions one by one, and skips what is not drawn', () => {
    expect(actionCount(<Button>Create token</Button>)).toBe(1)
    expect(actionCount(<>{false}<Button>Add connection</Button><Button variant="primary">Add member</Button></>)).toBe(2)
    expect(actionCount(null)).toBe(0)
  })
})

// Round 3, R3-05: on a phone an item's page, or a long title, puts its
// actions under the title; a short page name keeps one action beside it.
describe('actionsPlace', () => {
  it('keeps one action beside a short page name', () => {
    expect(actionsPlace(<Button>New ticket</Button>, 'Board')).toBe('one')
    expect(actionsPlace(null, 'Board')).toBeUndefined()
  })
  it('puts the actions in a row under an item, a long title, or two actions', () => {
    expect(actionsPlace(<Button>Change kind…</Button>, <span>Which rounding mode?</span>, true)).toBe('row')
    expect(actionsPlace(<Button>Edit</Button>, 'A title that is longer than thirty-two characters')).toBe('row')
    expect(actionsPlace(<><Button>Add connection</Button><Button variant="primary">Add member</Button></>, 'Team')).toBe('row')
  })
  it('puts one action whose words run past 32 characters in the row, and keeps a shorter one beside the name (R161)', () => {
    expect(actionsPlace(<Button>Approve in a batch · {'1 request'}</Button>, 'Decide')).toBe('one')
    expect(actionsPlace(<Button>Approve in a batch · {'1 request and 1 proposal'}</Button>, 'Decide')).toBe('row')
  })
})

describe('the frame mark', () => {
  it('marks a column frame for the quick-action button, and not a wide one that fills the window (R265)', () => {
    expect(renderToStaticMarkup(<Page title="Dashboard">rows</Page>)).toContain('data-page-frame=""')
    expect(renderToStaticMarkup(<Page title="Board" wide>columns</Page>)).not.toContain('data-page-frame')
  })
})
