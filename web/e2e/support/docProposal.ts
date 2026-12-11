// A document and an agent's proposed edit to it, for 184 and 185 (design-docs plan, section 6).
import { expect } from '@playwright/test'
import { agentOn, want, type BearerClient, type WebClient } from './api'

export const TEXT = '## The problem\n\nA shopper without an account stops at the sign-up step.\n\n## Finding an order later\n\nA guest finds an order with its number and email, as we settled.\n\n## What we leave out\n\n- A hidden account per email.\n'
export const PROPOSED = TEXT.replace('with its number and email, as we settled.', 'from a receipt link, as we settled.\n\nThat link works for 30 days.')

type Outline = { id: string; heading: string }[]

/** A document, of the text from if given, and plan-1's proposed edit to its second section, or the text given, naming the sections picked. */
export async function proposed(
  web: WebClient,
  host: string,
  edit: { from?: string; text?: string; sections?: (o: Outline) => string[] } = {},
): Promise<{ key: string; proposal: string; order: string; outline: Outline; plan: BearerClient }> {
  const r = await web.call('POST', '/v1/workspaces/PA/docs', { title: 'Guest checkout: the design', text: edit.from ?? TEXT })
  expect([200, 201], `doc.create: ${JSON.stringify(r.body)}`).toContain(r.status)
  const key = (r.body as { doc: string }).doc
  const read = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}`), 200, 'doc.read') as { outline: Outline }
  const order = read.outline.find((s) => s.heading === 'Finding an order later')!.id
  const plan = await agentOn(web, 'PA', 'plan-1', host, 'coordinator', ['read', 'write'])
  const p = want(
    await plan.session.call('POST', `/v1/workspaces/PA/docs/${key}/proposals`, { read: 1, text: edit.text ?? PROPOSED, sections: edit.sections?.(read.outline) ?? [order], reason: 'A guest opens the order from the receipt link.', idempotency_key: `p-${key}` }),
    201,
    'doc.propose',
  ) as { proposal: string }
  return { key, proposal: p.proposal, order, outline: read.outline, plan: plan.session }
}

/** What doc.approval names as approving's changes: each section's id and change, in its order. */
export async function approvalSections(web: WebClient, key: string, proposal: string): Promise<string[][]> {
  const a = want(await web.call('GET', `/v1/workspaces/PA/docs/${key}/proposals/${proposal}`), 200, 'doc.approval') as { sections: { id: string; change: string }[] }
  return a.sections.map((x) => [x.id, x.change])
}
