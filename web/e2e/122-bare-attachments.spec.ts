// Agents' pictures made easy (R223.2, R223.3): a note that names files by
// bare id, as "receipt-after.png (at_…)", shows each file of the workspace
// as its chip in place (a picture's thumbnail and name, opening the viewer;
// a file's name), and an id of no file stays text; the reply's
// bare_attachment warning gives the line that cites the picture. A
// decision about no ticket whose pictures live on one links that ticket,
// and its card shows every picture. An option's text is plain (R228): a
// cite line written there is a bare id, and the warning under that
// option's field gives the entry for its images; the decision amended as
// it says carries no warning and shows each option's picture in its
// strip. With BATON_SCREENS set, the reader's view of the note and of
// both decisions is captured in Slate light and Graphite dark.
import { mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { agentOn, want, type WebClient } from './support/api'
import { raise } from './support/decision'
import { expect, test } from './support/fixtures'
import { attach, ready } from './support/pictures'
import { LOOKS, lookName, newTicket, openTicket, setLook } from './support/ticket'

const NOBODY = 'at_01JB7K2FZZZZZZZZZZZZZZZZZZ'

/** A note by an agent naming two pictures and a log by bare id, and one id of no file. */
async function bareNote(lead: WebClient) {
  const impl = await agentOn(lead, 'PA', 'impl-1', 'box-a', 'implementer', ['read', 'write', 'attach'])
  const t = await newTicket(lead, 'Receipt total after the discount fix', { goal: 'The receipt lists the discount before the gift card.' })
  const after = await attach(impl.session, t, 'b-desktop.png', 'receipt-after.png')
  const before = await attach(impl.session, t, 'a-desktop.png', 'receipt-before.png')
  const log = await attach(impl.session, t, 'checkout/build.log', 'build.log')
  await ready(lead, t, after)
  await ready(lead, t, before)
  const body = `Fixed the order of the lines. The total after the fix: receipt-after.png (${after}); before it: receipt-before.png (${before}). The build log is ${log}. ${NOBODY} is no file here.`
  const r = want(await impl.session.call('POST', `/v1/tickets/${t}/entries`, { idempotency_key: `bare-${t}`, type: 'note', body }), 201, 'entry.append')
  return { impl, t, after, before, log, entry: r.entry.id as string, warnings: r.warnings as { code: string; detail: string }[] | undefined }
}

/** A decision about no ticket, each option citing its own picture on t, the context naming one bare. */
async function linkedDecision(n: Awaited<ReturnType<typeof bareNote>>) {
  return raise(n.impl.session, {
    question: 'Which receipt layout ships?',
    addressee: 'lead',
    context: `The receipt today is receipt-before.png (${n.before}).`,
    options: [
      { key: 'A', label: 'Discount first', explanation: 'The discount, then the gift card.', images: [{ image: `attachment:${n.after}`, caption: 'On a desktop' }] },
      { key: 'B', label: 'As today', explanation: 'The gift card, then the discount.', images: [{ image: `attachment:${n.before}`, caption: 'On a desktop' }] },
    ],
  })
}

type Warning = { code: string; field: string; detail: string }

/**
 * A decision about t whose options name their pictures in their text, A as
 * a cite line and B by bare id, then amended as each option's warning
 * says: the id out of its text, the entry in its images.
 */
async function optionsFollowed(n: Awaited<ReturnType<typeof bareNote>>) {
  const d = await raise(n.impl.session, {
    question: 'Which receipt layout ships?',
    addressee: 'lead',
    context: 'The receipt lists the gift card first today.',
    about: [n.t],
    options: [
      { key: 'A', label: 'Discount first', explanation: `The discount, then the gift card: ![receipt-after.png](attachment:${n.after})` },
      { key: 'B', label: 'As today', explanation: `The gift card, then the discount, as ${n.before} shows.` },
    ],
  })
  const warnings = (d.reply.warnings ?? []) as Warning[]
  const entry = (field: string) => {
    const m = /\{"image":[^}]*\}/.exec(warnings.find((w) => w.field === field)?.detail ?? '')
    if (!m) throw new Error(`no images entry under ${field}: ${JSON.stringify(warnings)}`)
    return JSON.parse(m[0])
  }
  const amended = want(
    await n.impl.session.call('PATCH', `/v1/decisions/${d.key}`, {
      expected_version: d.version,
      options: [
        { key: 'A', label: 'Discount first', explanation: 'The discount, then the gift card.', images: [entry('options[A].explanation')] },
        { key: 'B', label: 'As today', explanation: 'The gift card, then the discount.', images: [entry('options[B].explanation')] },
      ],
    }),
    200,
    'decision.amend',
  )
  return { key: d.key, warnings, amended: (amended.warnings ?? []) as Warning[] }
}

test("an option's bare id: following the warning leaves no warning and the picture in the option's strip", async ({ leadPage: page, lead }) => {
  const n = await bareNote(lead.web)
  const d = await optionsFollowed(n)
  // The two pictures impl-1 attached are cited nowhere yet, so R297's
  // pictures_not_in_decision follows, listing each one (R298).
  expect(d.warnings.map((w) => `${w.code} ${w.field}`)).toEqual([
    'bare_attachment options[A].explanation',
    'bare_attachment options[B].explanation',
    'pictures_not_in_decision fields.context',
  ])
  for (const w of d.warnings.slice(0, 2)) expect(w.detail).not.toContain('](attachment:')
  expect(d.warnings[2].detail).toContain(n.after)
  expect(d.warnings[2].detail).toContain(n.before)
  expect(d.amended).toEqual([])
  await page.goto(`/d/${d.key}`)
  await expect(page.locator(`[data-option="A"] [data-testid="option-pictures"] [data-picture="${n.after}"]`).first()).toBeVisible()
  await expect(page.locator(`[data-option="B"] [data-testid="option-pictures"] [data-picture="${n.before}"]`).first()).toBeVisible()
  await expect(page.getByTestId('option-explanation').first()).not.toContainText('attachment:')
})

test('a note naming files by bare id shows each as its chip, and the reply says how to cite it', async ({ leadPage: page, lead }) => {
  const n = await bareNote(lead.web)
  expect(n.warnings?.[0]?.code).toBe('bare_attachment')
  expect(n.warnings?.[0]?.detail).toContain(`(attachment:${n.after})`)
  await openTicket(page, n.t)
  const body = page.locator(`[data-entry="${n.entry}"] [data-testid="entry-body"]`)
  const chips = body.getByTestId('bare-attachment')
  await expect(chips).toHaveCount(3)
  await expect(chips.nth(0).locator('img')).toBeVisible()
  await expect(chips.nth(0)).toContainText('receipt-after.png')
  await expect(chips.nth(2)).toContainText('build.log')
  await expect(body).toContainText(`${NOBODY} is no file here.`)
  await chips.nth(0).getByRole('button', { name: 'receipt-after.png' }).click()
  const viewer = page.getByRole('dialog')
  await expect(viewer).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(viewer).toHaveCount(0)
})

test("a decision about no ticket links its pictures' ticket and shows every picture", async ({ leadPage: page, lead }) => {
  const n = await bareNote(lead.web)
  const d = await linkedDecision(n)
  expect(d.reply.warnings?.map((w: { code: string }) => w.code)).toEqual(['pictures_linked', 'bare_attachment'])
  const got = want(await lead.web.call('GET', `/v1/decisions/${d.key}`), 200, 'decision.get').decision
  expect(got.about).toEqual([n.t])
  await page.goto(`/d/${d.key}`)
  await expect(page.locator(`[data-picture="${n.after}"]`).first()).toBeVisible()
  await expect(page.locator(`[data-picture="${n.before}"]`).first()).toBeVisible()
  await expect(page.getByTestId('bare-attachment').first()).toContainText('receipt-before.png')
})

const out = process.env.BATON_SCREENS
for (const look of LOOKS.filter((l) => lookName(l) === 'slate-light' || lookName(l) === 'graphite-dark')) {
  const theme = lookName(look)
  test(`bare attachment screens, ${theme}`, async ({ leadPage: page, lead }, info) => {
    test.skip(!out, 'captures run with BATON_SCREENS')
    test.setTimeout(120_000)
    const dir = join(out!, info.project.name, theme)
    mkdirSync(dir, { recursive: true })
    const n = await bareNote(lead.web)
    const d = await linkedDecision(n)
    await setLook(lead, look, { page, path: `/t/${n.t}` })
    await openTicket(page, n.t)
    const entry = page.locator(`[data-entry="${n.entry}"]`)
    await entry.scrollIntoViewIfNeeded()
    await page.waitForTimeout(400)
    await page.screenshot({ path: join(dir, '01-reader-note.png') })
    await entry.screenshot({ path: join(dir, '01-reader-note-entry.png') })
    await page.goto(`/d/${d.key}`)
    await expect(page.locator(`[data-picture="${n.after}"]`).first()).toBeVisible()
    await page.waitForTimeout(400)
    await page.screenshot({ path: join(dir, '02-reader-decision.png'), fullPage: true })
    // The lead reading the agent's decision, amended as the warning said:
    // each option's picture in its strip.
    const f = await optionsFollowed(n)
    await page.goto(`/d/${f.key}`)
    await expect(page.locator(`[data-option="B"] [data-picture="${n.before}"]`).first()).toBeVisible()
    await page.waitForTimeout(400)
    await page.screenshot({ path: join(dir, '03-reader-options-followed.png'), fullPage: true })
  })
}
