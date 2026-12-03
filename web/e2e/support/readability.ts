// The readability batch's world (R464 to R468; readability plan, Lane 0):
// one world for every lane's specs and pictures, as the chosen designs drew
// it, d15c's Dashboard and project pages with d16b's decision contexts.
//
// Project A. PA-1 Gift cards, a project with its brief, seven steps,
// approved into Building (Now 1), with six tickets from its steps: impl-1
// holds PA-6 and asks lead PA-D1 (high, blocking it, with a default in two
// days); impl-2 holds PA-5 and asks PA-D2; plan-1 asks PA-D3 on PA-7; two
// steps have no ticket (the Dashboard's Check row). PA-8 Receipts, a second
// project with its brief, eight steps and three tickets, waits in Plan
// review on lead, and plan-1 asks lead a question on PA-11. PA-12, a ticket
// in no project, where impl-2 asks lead a question. Then impl-2 asks lead
// where the gift card field goes, blocking PA-4, twice: PA-D4 with an
// agent's long context (bold-led parts and four pictures in it) and PA-D5
// with its context written to the guide (under 600 characters) and the
// pictures on each choice. With effort, PA-13 Gift card refunds, an effort
// in PA-1 with five steps, one done, Building, each step with its ticket.
import { agentOn, want, type WebClient } from './api'
import { claimMove, move, raise } from './decision'
import { attach, ready } from './pictures'
import { append, key } from './ticket'

/** A brief as New project writes it: the goal, the notes under their headings, the no-gos one per line. */
const brief = (goal: string, notes: Record<string, string>, noGos: string[]) => ({
  summary: { goal, notes: Object.entries(notes).map(([h, t]) => `## ${h}\n${t}`).join('\n\n') },
  fields: { no_gos: noGos },
})

/** PA-D4's context as an agent wrote it long (d16b): five bold-led parts and four pictures, cited by file name until the world attaches them. */
export const LONG_CONTEXT = `The gift card field needs a home before PA-4 can finish. Checkout has no place to type a gift card code today, and the two places that fit both work: they differ in what a shopper sees first and in how much of the payment step changes.

**What changes for you.** Whichever you pick, the payment step is where support's screenshots will be taken from, and the FAQ's "How do I use a gift card?" answer gets new pictures. With A, the payment step grows by one field and its error line; with B, the order summary takes both kinds of code in one box, and the payment step stays as it is.

The help pages link to the payment step by its heading, so A keeps those links and B moves two of them.

![The payment step with the field under the card](attachment:{a-desktop.png})

**Why now.** PA-4 is the second step of the Gift cards project, and the three tickets after it (the balance, the refund and the receipt line) all read the code from wherever this field puts it. Building them before this is settled means building them twice. Support also asked for it twice this month: shoppers with a card from the holiday sale write in to ask where to type its code.

**What each choice means.** A, in the payment step under the card: a shopper types the code where they pay, sees the amount come off the total at once, and pays the rest with the card. On a phone the field sits under the card number, so the keyboard covers the total while they type.

![A on a phone](attachment:{a-phone.png})

B, in the order summary beside the discount code: one box takes either kind of code and says which it was. Shoppers who already know the discount box find it; shoppers who don't may type a gift card code into it and expect a discount. The total updates in the summary, above the payment step.

![B on a desktop](attachment:{b-desktop.png}) ![B on a phone](attachment:{b-phone.png})

**What I checked.** I tried both on the preview with the five test orders from the terms page. Both give the same totals. B needed one more change to the summary's layout at 390 pixels wide, and its box had to say which kind of code it took. Neither changes the order of the discount code and the gift card, which PA-D1 settles.

**Not decided here.** This settles where the field goes, nothing more. The look of the field (its label, its placeholder and its error line) follows the design guide either way. Whether a shopper can use two gift cards on one order is a later ticket in the plan, and is not part of this choice.`

/** PA-D5's context, written to the guide: why it is asked, what each choice changes, details on the ticket (460 characters). */
export const SHORT_CONTEXT = `PA-4 adds a gift card field at checkout. The three tickets after it read the code from wherever the field puts it, so this is settled first.

**What changes for you.** A grows the payment step by one field and keeps the help pages' links. B puts both kinds of code in the order summary's box and moves two links. Both give the same totals; the pictures are on each choice.

**Not decided here.** The field's look, and two gift cards on one order. More on PA-4.`

export const PICTURES = ['a-desktop.png', 'a-phone.png', 'b-desktop.png', 'b-phone.png'] as const

/** The world's keys, titles and counts, for the specs to find what they draw. */
export interface ReadabilityWorld {
  /** PA-D1 (high, blocks PA-6, a default in two days), PA-D2 (blocks PA-5), PA-D3 (low, blocks PA-7), PA-D4 (long), PA-D5 (short). */
  D: string
  D2: string
  D3: string
  D4: string
  D5: string
  /** PA-4 Pay with a gift card at checkout, which PA-D4 and PA-D5 block. */
  t4: string
  t5: string
  t6: string
  t7: string
  /** PA-1 Gift cards, Building; PA-8 Receipts, Plan review; PA-11 a Receipts ticket plan-1 asks on; PA-12 in no project. */
  arc: string
  rarc: string
  r3: string
  loose: string
  /** PA-13 Gift card refunds, the effort in PA-1, with { effort: true }; else empty. */
  effort: string
  titles: Record<string, string>
  /** Each arc's steps: [total, done]. */
  steps: Record<string, [number, number]>
  /** The four pictures' attachment ids on PA-4, by file name. */
  pics: Record<string, string>
}

/** Builds the readability world in a fresh workspace PA, as lead. */
export async function readabilityWorld(lead: WebClient, opts: { effort?: boolean } = {}): Promise<ReadabilityWorld> {
  want(await lead.call('POST', '/v1/workspaces', { key: 'PA', name: 'Project A', admin: 'lead' }), 201, 'workspace.create')
  const plan = await agentOn(lead, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write'])
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'claim'])
  const impl2 = await agentOn(lead, 'PA', 'impl-2', 'box-b', 'implementer', ['read', 'write', 'claim', 'attach'])
  const arcOf = async (title: string, b: ReturnType<typeof brief> | Record<string, never>, parent?: string) =>
    want(await lead.call('POST', '/v1/workspaces/PA/tickets', { type: 'arc', title, priority: 'normal', ...(parent ? { parent } : {}), idempotency_key: key('arc'), ...b }), 201, `arc ${title}`).ticket.key as string
  const shape = async (a: string, steps: [string, string][]) => {
    want(await move(lead, a, 'to-shape'), 200, 'shape this')
    want(await claimMove(plan.session, a, 'shaping'), 200, 'claim and shape')
    for (const [text, done_when] of steps) want(await plan.session.call('POST', `/v1/tickets/${a}/items`, { text, done_when, idempotency_key: key('item') }), 201, 'item.add')
    want(await move(plan.session, a, 'plan-review'), 200, 'submit plan')
    want(await plan.session.call('POST', `/v1/tickets/${a}/claim/release`, { idempotency_key: key('release') }), 200, 'release after the plan')
    const items = want(await lead.call('GET', `/v1/tickets/${a}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string; position: number; version?: number }[]
    return items.sort((x, y) => x.position - y.position)
  }
  // A ticket from a step, filed by lead unless an agent's client is given (an agent's ticket is not news to lead).
  const from = async (a: string, items: { id: string }[], i: number, title: string, by: { call: WebClient['call'] } = lead) =>
    want(await by.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title, priority: 'normal', parent: a, fields: { from_item: items[i]!.id }, summary: { goal: `${title}, as the brief says.` }, idempotency_key: key('from') }), 201, `ticket ${title}`).ticket.key as string
  const done = async (a: string, it: { id: string; version?: number }) =>
    want(await lead.call('PATCH', `/v1/tickets/${a}/items/${it.id}`, { expected_version: it.version ?? 1, state: 'done', idempotency_key: key('done') }), 200, 'step done')
  const ask = async (c: { call: WebClient['call'] }, t: string, body: string) =>
    want(await c.call('POST', `/v1/tickets/${t}/entries`, { idempotency_key: key('question'), type: 'question', body, fields: { addressee: 'lead' } }), 201, 'question')

  const arc = await arcOf('Gift cards', brief('Shoppers can buy a gift card, pay with it at checkout, and get a refund back onto it.', {
    Needs: 'A card for 10.00 to 200.00, sent by email.\nCheckout takes a card’s code and lowers the total.\nRefunds go back to the card.',
    'Done when': 'A shopper pays part of an order with a card, returns it and sees the amount back on the card.',
    'Rough size': 'A week or two',
  }, ['No cards that never expire', 'No cash for a card’s balance']))
  const items = await shape(arc, [
    ['A shopper buys a gift card', 'A paid card arrives by email with its code.'],
    ['A shopper pays with a gift card', 'A valid card lowers the total before payment.'],
    ['A card that does not cover the total asks for a second payment', 'The rest goes on a bank card in the same checkout.'],
    ['A discount code and a gift card work on one order', 'An order with both charges what the terms page says.'],
    ['Refunds go back to the gift card', 'A refunded order puts the amount back on the card.'],
    ['Receipts list the gift card', 'The receipt names the card and the amount taken from it.'],
    ['Cards expire after two years', 'An expired card is refused at checkout with its date.'],
  ])
  want(await move(lead, arc, 'building', { place: 'now:1' }), 200, 'approve plan into Now 1')
  await from(arc, items, 0, 'Gift card product page')
  await from(arc, items, 0, 'Gift card email with its code')
  const t4 = await from(arc, items, 1, 'Pay with a gift card at checkout')
  const t5 = await from(arc, items, 2, 'Second payment for the rest')
  const t6 = await from(arc, items, 3, 'Apply the discount code before the gift card')
  const t7 = await from(arc, items, 4, 'Refund to the gift card')
  await done(arc, items[0]!)
  want(await move(lead, t6, 'ready'), 200, 'PA-6 to ready')
  want(await claimMove(impl.session, t6, 'in-progress'), 200, 'impl-1 claims PA-6')
  await append(impl.session, t6, { type: 'note', body: 'Started on the order of the two: totals.go applies the gift card first, then the discount code.' })
  await append(impl.session, t6, { type: 'note', body: 'The terms page and the shop’s FAQ disagree on which comes off first, so the fix waits on lead.' })
  const d = await raise(impl.session, {
    question: 'Should a discount code come off before or after the gift card?',
    kind: 'technical', addressee: 'lead', blocks: [t6], urgency: 'high',
    default: { option: 'A', deadline: Date.now() + 2 * 86_400_000, on_deadline: 'apply_default' },
    options: [
      { key: 'A', label: 'The discount code first, then the gift card', explanation: 'As the terms page says: 10% off 50.00 is 45.00, and the card pays 8.50 of it, leaving 36.50.', trade_off: 'The FAQ needs a new line.' },
      { key: 'B', label: 'The gift card first, then the discount code', explanation: 'As totals.go does today: the card pays 8.50 of 50.00, and 10% off 41.50 leaves 37.35.', trade_off: 'The terms page changes.' },
    ],
    recommendation: { option: 'A', reason: 'The terms page is what customers agreed to.' },
    context: 'The terms page takes the code off first; totals.go and the FAQ take the card off first. TestCheckoutTotals fails on an order with both.',
  })
  want(await move(lead, t5, 'ready'), 200, 'PA-5 to ready')
  want(await claimMove(impl2.session, t5, 'in-progress'), 200, 'impl-2 claims PA-5')
  const d2 = await raise(impl2.session, {
    question: 'Should the second payment take PayPal as well as bank cards?',
    kind: 'scope', addressee: 'lead', blocks: [t5], urgency: 'normal',
    options: [{ key: 'A', label: 'Bank cards only, as today' }, { key: 'B', label: 'Bank cards and PayPal' }],
    recommendation: { option: 'A', reason: 'Checkout takes bank cards only today; PayPal can follow.' },
    context: 'A 20.00 card on a 36.50 order leaves 16.50 to pay; checkout takes bank cards only today.',
  })
  const d3 = await raise(plan.session, {
    question: 'Should a refund to an expired gift card go back to the original payment instead?',
    kind: 'scope', addressee: 'lead', blocks: [t7], urgency: 'low',
    options: [{ key: 'A', label: 'Back to the original payment' }, { key: 'B', label: 'A new gift card' }],
    recommendation: { option: 'B', reason: 'The money stays a gift.' },
    context: 'The terms page says nothing about expired cards; support refunds by hand today.',
  })

  const rarc = await arcOf('Receipts a shopper can check against what they paid', brief('Every order sends a receipt that lists what was paid, how, and what came off, on a phone too.', {
    Needs: 'Each line of the order with its price and the taxes.\nThe gift card and the discount code, each with its amount.\nA new receipt when an order is refunded.',
    'Done when': 'A shopper can add up the receipt and get the amount their bank shows.',
    'Rough size': 'A few days',
  }, ['No receipts by text message']))
  const ritems = await shape(rarc, [
    ['A receipt lists every line of the order', 'The emailed receipt names each item, its price and the taxes.'],
    ['Receipts name the gift card and the amount taken', 'An order paid partly by gift card shows the card’s last four digits and the amount.'],
    ['Discount codes show on the receipt', 'The code and the amount it took off appear above the total.'],
    ['A refund sends a new receipt', 'A refunded order emails a receipt with the refund and where it went.'],
    ['Receipts read well on a phone', 'The receipt reads at 390 pixels wide without sideways scrolling.'],
    ['A shopper can download a PDF receipt', 'The order page has a PDF that matches the emailed receipt.'],
    ['Receipts carry the shop’s tax number', 'Every receipt shows the tax number from the shop settings.'],
    ['Sent receipts stay as they were sent', 'Changing a price or a tax rate leaves sent receipts unchanged.'],
  ])
  await from(rarc, ritems, 1, 'Gift card line on the receipt')
  await from(rarc, ritems, 4, 'Receipt layout at phone width')
  const r3 = await from(rarc, ritems, 5, 'PDF receipt on the order page', plan.session)
  await done(rarc, ritems[0]!)
  await done(rarc, ritems[2]!)
  await ask(plan.session, r3, 'Should the PDF receipt carry the shop’s logo, or stay plain text like the email?')
  const loose = want(await impl2.session.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Footer links open in the same tab', priority: 'normal', summary: { goal: 'The footer’s links stay in the shop’s tab.' }, idempotency_key: key('loose') }), 201, 'ticket PA-12').ticket.key as string
  await ask(impl2.session, loose, 'Should the footer’s Help link open the new help centre or the old FAQ page?')

  // PA-D4 and PA-D5: where the gift card field goes, blocking PA-4, its pictures attached there by impl-2.
  const pics: Record<string, string> = {}
  for (const f of PICTURES) pics[f] = await attach(impl2.session, t4, f)
  for (const id of Object.values(pics)) await ready(lead, t4, id)
  const field = (context: string, images: boolean) => ({
    question: 'Where should the gift card field go at checkout?', kind: 'scope', addressee: 'lead', urgency: 'normal' as const, blocks: [t4], context,
    recommendation: { option: 'A', reason: 'The help pages keep their links, and the total changes where the shopper pays.' },
    options: [
      { key: 'A', label: 'In the payment step, under the card', explanation: 'Customers enter the code where they pay; the payment step grows by one field.', ...(images ? { images: [{ image: `attachment:${pics['a-desktop.png']}`, caption: 'On a desktop' }, { image: `attachment:${pics['a-phone.png']}`, caption: 'On a phone' }] } : {}) },
      { key: 'B', label: 'In the order summary, beside the discount code', explanation: 'One box takes both kinds of code; the payment step stays as it is.', ...(images ? { images: [{ image: `attachment:${pics['b-desktop.png']}`, caption: 'On a desktop' }, { image: `attachment:${pics['b-phone.png']}`, caption: 'On a phone' }] } : {}) },
    ],
  })
  const d4 = await raise(impl2.session, field(LONG_CONTEXT.replace(/\{([a-z-]+\.png)\}/g, (_, f: string) => pics[f]!), false))
  const d5 = await raise(impl2.session, field(SHORT_CONTEXT, true))

  let effort = ''
  const steps: Record<string, [number, number]> = { [arc]: [7, 1], [rarc]: [8, 2] }
  const titles: Record<string, string> = { [arc]: 'Gift cards', [rarc]: 'Receipts a shopper can check against what they paid' }
  if (opts.effort) {
    effort = await arcOf('Gift card refunds', {}, arc)
    const eitems = await shape(effort, [
      ['A refund puts the amount back on the card', 'The card’s balance rises by the refund.'],
      ['A partial refund splits between the card and the bank card', 'Each payment gets back what it paid, the card first.'],
      ['An expired card’s refund goes to a new card', 'The shopper gets a new card’s code by email.'],
      ['The refund email names the card', 'The email shows the card’s last four digits and the amount.'],
      ['Support can see a card’s refunds', 'The card’s page lists each refund with its order.'],
    ])
    want(await move(lead, effort, 'building', { place: 'now:2' }), 200, 'approve the effort into Now 2')
    const etitles = ['Refund onto the card', 'Split a partial refund', 'New card for an expired one', 'Refund email names the card', 'Card page lists its refunds']
    for (const [i, title] of etitles.entries()) await from(effort, eitems, i, title)
    await done(effort, eitems[0]!)
    steps[effort] = [5, 1]
    titles[effort] = 'Gift card refunds'
  }
  return { D: d.key, D2: d2.key, D3: d3.key, D4: d4.key, D5: d5.key, t4, t5, t6, t7, arc, rarc, r3, loose, effort, titles, steps, pics }
}
