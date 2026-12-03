import { describe, expect, it } from 'vitest'
import { contextMeta, contextParts, readLength } from './contextParts'

const ref = (n: number) => `attachment:at_${String(n).padStart(26, '0')}`

// d16b's contexts.json (R466): PA-D4 as an agent wrote it long, PA-D5 to the guide.
const LONG = `The gift card field needs a home before PA-4 can finish. Checkout has no place to type a gift card code today, and the two places that fit both work: they differ in what a shopper sees first and in how much of the payment step changes.

**What changes for you.** Whichever you pick, the payment step is where support's screenshots will be taken from, and the FAQ's "How do I use a gift card?" answer gets new pictures. With A, the payment step grows by one field and its error line; with B, the order summary takes both kinds of code in one box, and the payment step stays as it is.

The help pages link to the payment step by its heading, so A keeps those links and B moves two of them.

![The payment step with the field under the card](${ref(1)})

**Why now.** PA-4 is the second step of the Gift cards effort, and the three tickets after it (the balance, the refund and the receipt line) all read the code from wherever this field puts it. Building them before this is settled means building them twice. Support also asked for it twice this month: shoppers with a card from the holiday sale write in to ask where to type its code.

**What each choice means.** A, in the payment step under the card: a shopper types the code where they pay, sees the amount come off the total at once, and pays the rest with the card. On a phone the field sits under the card number, so the keyboard covers the total while they type.

![A on a phone](${ref(2)})

B, in the order summary beside the discount code: one box takes either kind of code and says which it was. Shoppers who already know the discount box find it; shoppers who don't may type a gift card code into it and expect a discount. The total updates in the summary, above the payment step.

![B on a desktop](${ref(3)}) ![B on a phone](${ref(4)})

**What I checked.** I tried both on the preview with the five test orders from the terms page. Both give the same totals. B needed one more change to the summary's layout at 390 pixels wide, and its box had to say which kind of code it took. Neither changes the order of the discount code and the gift card, which PA-D1 settles.

**Not decided here.** This settles where the field goes, nothing more. The look of the field (its label, its placeholder and its error line) follows the design guide either way. Whether a shopper can use two gift cards on one order is a later ticket in the plan, and is not part of this choice.`

const SHORT = `PA-4 adds a gift card field at checkout. The three tickets after it read the code from wherever the field puts it, so this is settled first.

**What changes for you.** A grows the payment step by one field and keeps the help pages' links. B puts both kinds of code in the order summary's box and moves two links. Both give the same totals; the pictures are on each choice.

**Not decided here.** The field's look, and two gift cards on one order. More on PA-4.`

const para = (s: string) => `${s} ${'Each line here is plain words written to fill the context past its fold. '.repeat(3)}`

describe('contextParts (R466)', () => {
  it('reads d16b’s long context: the summary, five parts from the bold leads, the pictures to their parts', () => {
    const c = contextParts(LONG)
    expect(c.summary).toMatch(/^The gift card field needs a home before PA-4 can finish\..*payment step changes\.$/)
    expect(c.parts.map((p) => p.label)).toEqual(['What changes for you', 'Why now', 'What each choice means', 'What I checked', 'Not decided here'])
    expect(c.parts.map((p) => p.pictures.length)).toEqual([1, 0, 3, 0, 0])
    // A paragraph of pictures alone goes to its part's thumbnails, not its text.
    expect(c.parts[2].alone.map((x) => x.alt)).toEqual(['A on a phone', 'B on a desktop', 'B on a phone'])
    expect(c.parts[2].body).not.toContain('attachment:')
    expect(c.parts[2].body).toContain('B, in the order summary beside the discount code')
    // The lead leaves the part's text; its first line is the words after it.
    expect(c.parts[0].body).not.toContain('What changes for you')
    expect(c.parts[0].body).toContain('The help pages link to the payment step')
    expect(c.parts[0].first).toMatch(/^Whichever you pick, the payment step/)
    expect(c.pictures.map((x) => x.id)).toEqual(['at_00000000000000000000000001', 'at_00000000000000000000000002', 'at_00000000000000000000000003', 'at_00000000000000000000000004'])
    expect(c.leads).toBe(true)
    expect(c.folds).toBe(true)
    expect(contextMeta(c)).toBe('5 parts · 4 pictures · about 2 minutes to read')
  })

  it('reads d16b’s short context whole: under about 600 characters nothing folds', () => {
    const c = contextParts(SHORT)
    expect(c.folds).toBe(false)
    expect(c.chars).toBeLessThan(600)
    expect(c.summary).toMatch(/^PA-4 adds a gift card field/)
    expect(c.parts.map((p) => [p.label, p.first])).toEqual([
      ['What changes for you', expect.stringMatching(/^A grows the payment step/)],
      ['Not decided here', "The field's look, and two gift cards on one order. More on PA-4."],
    ])
    expect(contextMeta(c)).toBe('2 parts · about 1 minute to read')
  })

  it('gives a context with no leads its summary and one part, The rest of the context; bold words mid-paragraph are not leads', () => {
    const text = [para('The first paragraph says why.'), para('A second one with **a bold word** in its middle.'), para('**Not** a lead either, since **two** bold runs start it?'.replace('**Not** a lead', 'Still not a lead')), '- **A:** a list item that starts with bold stays in the text'].join('\n\n')
    const c = contextParts(text)
    expect(c.leads).toBe(false)
    expect(c.folds).toBe(true)
    expect(c.summary).toMatch(/^The first paragraph says why\./)
    expect(c.parts).toHaveLength(1)
    expect(c.parts[0].label).toBe('The rest of the context')
    expect(c.parts[0].body).toContain('**a bold word**')
    expect(c.parts[0].body).toContain('- **A:** a list item')
    expect(c.parts[0].first).toMatch(/^A second one with a bold word in its middle\./)
  })

  it('reads BAT-208’s shape: a lead is a heading, a bold line alone, or an opening bold run ending in . or :; a fence is never split', () => {
    const text = [
      para('Why it is asked, in a line or two.'),
      '### What changes',
      para('The words under a heading are its part.'),
      '**Background**',
      para('A bold line alone is a lead, as a heading is.'),
      '**Note** that ' + para('a bold run with words after it and no stop is emphasis.'),
      '**Risk:** ' + para('a lead that ends with a colon inside the bold.'),
      '**Cost**: ' + para('a lead whose colon follows the bold.'),
      '```\nfirst line of code\n\n**not a lead** inside a fence\n```',
      '**' + 'A bold run far too long to be anyone’s label for a part of a context. '.repeat(2) + '** and words after it.',
    ].join('\n\n')
    const c = contextParts(text)
    expect(c.parts.map((p) => p.label)).toEqual(['What changes', 'Background', 'Risk', 'Cost'])
    expect(c.parts[0].body).not.toContain('**Background**')
    expect(c.parts[1].first).toMatch(/^A bold line alone is a lead, as a heading is\./)
    expect(c.parts[1].body).toContain('**Note** that a bold run')
    expect(c.parts[2].first).toMatch(/^a lead that ends with a colon inside the bold\./)
    expect(c.parts[3].first).toMatch(/^a lead whose colon follows the bold\./)
    expect(c.parts[3].body).toContain('```\nfirst line of code\n\n**not a lead** inside a fence\n```')
    expect(c.parts[3].body).toContain('A bold run far too long')
  })

  it('reads a paragraph that is only a short bold run as a lead, with or without a stop, its words on the next line or in the next paragraph', () => {
    const text = [
      para('Why it is asked, in a line or two.'),
      '**Background**',
      para('Words in the paragraph after the bold line.'),
      '**Options.**',
      para('Words after a bold line that ends in a stop.'),
      '__Costs__:',
      para('Words after a bold line with its colon outside.'),
      '**Risks**\n' + para('Words on the line under the bold, in its paragraph.'),
      '**Note** that ' + para('words after the bold keep it emphasis.'),
    ].join('\n\n')
    const c = contextParts(text)
    expect(c.leads).toBe(true)
    expect(c.parts.map((p) => p.label)).toEqual(['Background', 'Options', 'Costs', 'Risks'])
    expect(c.parts[0].first).toMatch(/^Words in the paragraph after the bold line\./)
    expect(c.parts[1].first).toMatch(/^Words after a bold line that ends in a stop\./)
    expect(c.parts[2].first).toMatch(/^Words after a bold line with its colon outside\./)
    expect(c.parts[3].first).toMatch(/^Words on the line under the bold, in its paragraph\./)
    expect(c.parts[3].body).toContain('**Note** that words after the bold')
  })

  it('counts the context as read, as the server’s context_long does: no marks, no pictures', () => {
    // internal/mdref's ReadLength cases.
    for (const [md, want] of [
      ['Plain words.', 12],
      ['**What changes for you.** A grows.', 30],
      ['See [the plan](https://example.org/plans/gift-cards) first.', 19],
      ['![A on a phone][a]\n\n[a]: attachment:at_01JB7K2FA0000000000000000A', 0],
      ['# Why now\n\n> Support asked twice.\n\n- one\n- two', 7 + 20 + 3 + 3],
      ['Run `go test` now.', 16],
      ['```\nab\ncd\n```', 6],
      ['two\nlines', 9],
      ['<https://example.org> and https://example.org', 19 + 5 + 19],
      ['Prix: 12 €, déjà vu.', 20],
    ] as const) expect([md, readLength(md)]).toEqual([md, want])
    // A context 600 characters as read stays whole; one more folds.
    const at = (n: number) => `**Why.** ${'x'.repeat(n - 5)}\n\n![a picture](${ref(1)})`
    expect(contextParts(at(600)).folds).toBe(false)
    expect(contextParts(at(601)).folds).toBe(true)
  })

  it('puts paragraphs between the summary and the first lead in a part of their own, More context', () => {
    const c = contextParts([para('Summary.'), para('More before any lead.'), '**Why now.** ' + para('Then the lead.')].join('\n\n'))
    expect(c.summary).toMatch(/^Summary\./)
    expect(c.parts.map((p) => p.label)).toEqual(['More context', 'Why now'])
  })

  it('keeps a summary that holds a picture, and pictures before any part go to the row alone', () => {
    const c = contextParts(`![Before anything](${ref(9)})\n\nThe summary.`)
    expect(c.summary).toBe('The summary.')
    expect(c.loose.map((x) => x.alt)).toEqual(['Before anything'])
    expect(c.pictures).toHaveLength(1)
    expect(contextParts('').parts).toEqual([])
  })

  it('starts a part at a heading with no blank line before it, and counts it as the server does', () => {
    const c = contextParts('Why it is asked.\n## What changes\nThe step grows.\n## Why now\nPA-4 waits on it.')
    expect(c.summary).toBe('Why it is asked.')
    expect(c.parts.map((p) => [p.label, p.first])).toEqual([['What changes', 'The step grows.'], ['Why now', 'PA-4 waits on it.']])
    expect(readLength('Why it is asked.\n## Why now')).toBe(16 + 7)
  })

  it('names no parts in the meta line of a context that has none', () => {
    expect(contextMeta({ parts: [], pictures: [{ id: ref(1), alt: '' }], minutes: 1 })).toBe('1 picture · about 1 minute to read')
  })
})
