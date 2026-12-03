// R416, R467: the viewer steps through a decision's pictures in the card's
// order: the context, which comes above the options, the options in order,
// then the Links'.
import { describe, expect, it } from 'vitest'
import type { DecisionView } from '../api/types'
import { decisionPictures } from './decisionPictures'

const ref = (n: number) => `attachment:at_${String(n).padStart(26, '0')}`

function decision(looks: boolean): DecisionView {
  return {
    key: 'PA-D7',
    context: `The receipt prints one line per item.\n\n![The refusal on a phone](${ref(1)})`,
    looks: looks ? [{ label: 'The receipt today', image: ref(2) }] : [],
    options: [
      { key: 'A', label: 'Per line', images: [{ image: ref(3) }] },
      { key: 'B', label: 'Per order', images: [{ image: ref(4) }] },
    ],
  } as unknown as DecisionView
}

describe('decisionPictures (R416, R467)', () => {
  it('puts the context before the options and the Links after them', () => {
    expect(decisionPictures(decision(true)).map((p) => p.option ?? p.place)).toEqual(['context', 'A', 'B', 'look'])
  })
  it('puts the context first with no looks', () => {
    expect(decisionPictures(decision(false)).map((p) => p.option ?? p.place)).toEqual(['context', 'A', 'B'])
  })
})
