// Round 2, R2-84: a row whose actions are all quiet (ghost or link buttons,
// plain links) puts them at the card's top right on a phone.
import { describe, expect, it } from 'vitest'
import { Button } from './Button'
import { actionsLayout, quietActions } from './Table'

describe('quietActions', () => {
  it('is quiet for ghost and link buttons and plain links, not for a secondary', () => {
    expect(quietActions(<Button variant="ghost">Disable</Button>)).toBe(true)
    expect(quietActions(<a href="/team">Team of PA</a>)).toBe(true)
    expect(quietActions(<span><Button size="sm">Edit</Button><Button variant="ghost">Remove</Button></span>)).toBe(false)
    expect(quietActions(<Button variant="danger">Revoke</Button>)).toBe(false)
  })
})

// Round 3, R3-06: a quiet danger beside other actions goes to the card's top
// right on a phone, the others keep one trailing row.
describe('actionsLayout', () => {
  it('puts one quiet action at the top right, and splits a quiet danger from the rest', () => {
    expect(actionsLayout(<Button variant="ghost" data-tone="danger">Revoke</Button>)).toBe('quiet')
    expect(actionsLayout(<a href="/team">Team of PA</a>)).toBe('quiet')
    expect(actionsLayout(<span><Button size="sm">Edit</Button><Button variant="ghost" data-tone="danger">Remove</Button></span>)).toBe('split')
    expect(
      actionsLayout(
        <span>
          <Button variant="ghost">Make operator</Button>
          <Button variant="ghost">Password reset link</Button>
          <Button variant="ghost" data-tone="danger">Disable</Button>
        </span>,
      ),
    ).toBe('split')
    expect(actionsLayout(<span><Button>Make operator</Button><Button>Enable</Button></span>)).toBeUndefined()
  })
})
