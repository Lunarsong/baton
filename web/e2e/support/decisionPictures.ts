// A decision with pictures, as slice 4's specs 110 to 112 raise it (plan
// section 7): impl-1, with the attach scope, attaches screenshots to the
// ticket the decision blocks, then raises it about that ticket with two
// pictures in each option's card, in the same views and order, and one on
// its look (decision-visuals.md).
import { agentOn, type WebClient } from './api'
import { raise } from './decision'
import { goalTicket } from './needs'
import { attach, ready } from './pictures'

export const LOOK_URL = 'https://previews.example.org/checkout'

export async function pictureDecision(lead: WebClient, opts: { context?: boolean } = {}) {
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const ticket = await goalTicket(lead, 'Pictures: the gift card field at checkout')
  const files = ['a-desktop.png', 'a-phone.png', 'b-desktop.png', 'b-phone.png', 'look.png']
  const ids: Record<string, string> = {}
  for (const f of files) ids[f] = await attach(impl.session, ticket, f)
  for (const f of files) await ready(lead, ticket, ids[f])
  const ref = (f: string) => `attachment:${ids[f]}`
  const d = await raise(impl.session, {
    question: 'Where should the gift card field go at checkout?',
    addressee: 'lead',
    blocks: [ticket],
    options: [
      { key: 'A', label: 'In the payment step, under the card', explanation: 'Customers enter the code where they pay.', images: [{ image: ref('a-desktop.png'), caption: 'On a desktop' }, { image: ref('a-phone.png'), caption: 'On a phone' }] },
      { key: 'B', label: 'In the order summary, beside the discount code', explanation: 'One box takes both kinds of code.', images: [{ image: ref('b-desktop.png'), caption: 'On a desktop' }, { image: ref('b-phone.png'), caption: 'On a phone' }] },
    ],
    looks: [{ url: LOOK_URL, label: 'The checkout on a phone', kind: 'design', image: ref('look.png') }],
    ...(opts.context ? { context: `A customer who types a wrong code sees this: ![The refusal on a phone](${ref('a-phone.png')})` } : {}),
  })
  return { impl, ticket, ids, d }
}
