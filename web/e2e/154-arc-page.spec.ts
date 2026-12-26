// Playwright spec 154-arc-page (arcs plan section 6 and 7): the ticket route
// laid out for the arc type, as docs/design/arcs/arc-building.html draws an
// arc in Building: the steps strip and the arc's line, How it is going from
// the rollup, Plan and tickets with a ticket made from a plan item and those
// added after the plan, the brief, and the focus, agents and planner at the
// side.
import AxeBuilder from '@axe-core/playwright'
import { agentOn, humanOn, want } from './support/api'
import { arcsWorld, builtArc, child, expect44, focusOf, newArc, shape, toChecking } from './support/arcs'
import { answer, claimMove, move, raise } from './support/decision'
import { append, key } from './support/ticket'
import { expect, test } from './support/fixtures'

test('plan review: the call, When you approve with Then put it in, Send back… with a reason, Approve plan into Now in one move @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const wrap = await newArc(lead.web, 'Gift wrap at checkout')
  await shape(lead.web, w.planner, wrap, ['A wrap option on the payment step'])

  // Then put it in's choice lasts only while its arc is in Plan review.
  await page.goto(`/t/${wrap}`)
  // When you approve is one click away, under the call (d15c).
  await page.getByTestId('arc-what-approving').click()
  const when = page.getByTestId('arc-when')
  // The Now chip reads Now, after the arc last in Now, as Next's does: never a rank.
  const nowChip = { name: `Now after ${w.checkout}`, exact: true }
  await expect(when.getByRole('radio', { name: /^Now/ })).toHaveAccessibleName(nowChip.name)
  // An arc in no lane starts at Now while Now has room (R411).
  await expect(when.getByRole('radio', nowChip)).toHaveAttribute('aria-checked', 'true')
  const leaveChip = when.locator('[data-place="leave"]')
  await leaveChip.click()
  await expect(leaveChip).toHaveAttribute('aria-checked', 'true')

  // Send back… asks what should change; Cancel returns focus; with words, the plan goes back to Shaping.
  await page.getByTestId('arc-send-back').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText('Send the plan back to plan-1?')
  await expect(dlg).toContainText('plan-1 gets your words exactly as written.')
  await expect(dlg.getByTestId('arc-move-confirm')).toBeDisabled()
  await dlg.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByTestId('arc-send-back')).toBeFocused()
  await page.getByTestId('arc-send-back').click()
  await dlg.getByRole('textbox').fill('Split the wrap option from the gift note.')
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Shaping')
  await expect(page.getByTestId('arc-call')).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${wrap}`), 200, 'ticket.get').ticket.state).toBe('shaping')
  // The planner submits it again: back in Plan review, the choice starts over at Now.
  want(await claimMove(w.planner.session, wrap, 'plan-review'), 200, 'submit the plan again')
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Plan review', { timeout: 15_000 })
  await expect(when.getByRole('radio', nowChip)).toHaveAttribute('aria-checked', 'true')

  // The call, as plan-review.html draws it, and When you approve with Then put it in at edit level.
  await page.goto(`/t/${w.invoices}`)
  await expect(page.getByTestId('arc-strip').getByTestId('arc-approval-owed')).toHaveText('Plan waits on you')
  const callBox = page.getByTestId('arc-call')
  await expect(callBox).toContainText('Waiting for your approval: 3 steps, no ticket yet')
  if (test.info().project.name === 'phone') {
    // On a phone the buttons are pinned at the screen's foot under "Approve the plan?" (plan-review-phone.html).
    await expect(callBox.locator('#arc-call-title ~ p')).toHaveText('No ticket exists yet.')
    const acts = page.getByTestId('arc-call-acts')
    // The tick makes a ticket from each of the 3 steps, and the foot counts them.
    await expect(acts).toContainText(`Approve the plan?3 tickets, then Now after ${w.checkout} · asks you to confirm`)
    const box = (await acts.boundingBox())!
    expect(Math.round(box.y + box.height)).toBe(page.viewportSize()!.height)
    // The page's foot leaves room for the pinned bar: scrolled to the end, its last control and its last line sit above the bar.
    await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight))
    const foot = await page.evaluate(() => {
      const bar = document.querySelector('[data-testid="arc-call-acts"]')!.getBoundingClientRect()
      const shown = (sel: string) => Array.from(document.querySelectorAll<HTMLElement>(sel)).filter((e) => !e.closest('[data-sticky-bar]') && e.checkVisibility({ visibilityProperty: true, opacityProperty: true, contentVisibilityAuto: true }))
      const controls = shown('main a[href], main button, main textarea, main input, main select')
      // A line's bottom as shown: cut by any scrolling box it sits in.
      const shownBottom = (e: HTMLElement) => {
        let b = e.getBoundingClientRect().bottom
        for (let a = e.parentElement; a; a = a.parentElement) if (/auto|scroll|hidden/.test(getComputedStyle(a).overflowY)) b = Math.min(b, a.getBoundingClientRect().bottom)
        return b
      }
      const lines = shown('main *').filter((e) => e.children.length === 0 && (e.textContent ?? '').trim() !== '')
      return { control: Math.round(controls[controls.length - 1]!.getBoundingClientRect().bottom), line: Math.round(Math.max(...lines.map(shownBottom))), bar: Math.round(bar.top) }
    })
    expect(foot.control).toBeLessThanOrEqual(foot.bar)
    expect(foot.line).toBeLessThanOrEqual(foot.bar)
    // What approving does, under the call's words on a phone, opens When you approve under the call (d15c).
    await page.getByTestId('arc-what-approving').click()
  } else {
    await expect(callBox).toContainText('No ticket exists yet. Approve asks you to confirm; Send back… returns it to plan-1 with your words.')
    // What approving does opens When you approve under the call (d15c), in three columns: its label, the steps, and Then put it in with its choices stacked on the right (plan-review.html).
    await page.getByTestId('arc-what-approving').click()
    const steps = (await page.getByTestId('arc-when').locator('ol').boundingBox())!
    const choices = page.getByTestId('arc-when').getByTestId('arc-place-choice')
    expect((await choices.boundingBox())!.x).toBeGreaterThanOrEqual(steps.x + steps.width)
    const xs = await choices.getByRole('radio').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().x)))
    expect(xs.length).toBeGreaterThan(1)
    expect(new Set(xs).size).toBe(1)
    // The label and Then put it in start level with step 1's first line: the label with no line under it, Then put it in with no
    // line over it and a hairline on its left (BAT-147).
    const lines = await page.getByTestId('arc-when').evaluate((el) => {
      const top = (e: Element) => Math.round(e.getBoundingClientRect().top)
      const head = el.firstElementChild!
      const place = el.querySelector('[data-testid="arc-place-choice"]')!.parentElement!
      return { label: top(head.querySelector('h2')!), step1: top(el.querySelector('ol > li')!), place: top(place.querySelector('#arc-place-lbl')!), under: getComputedStyle(head).borderBottomWidth, over: getComputedStyle(place).borderTopWidth, left: getComputedStyle(place).borderLeftWidth }
    })
    expect(lines).toEqual({ label: lines.step1, step1: lines.step1, place: lines.step1, under: '0px', over: '0px', left: '1px' })
  }
  await expect(page.getByTestId('edit-brief')).toHaveCount(0)
  // The plan as a draft: its items and no ticket yet; nothing is going, so How it is going is not drawn.
  await expect(page.getByTestId('arc-plan')).toContainText('Review the plan: 3 steps')
  await expect(page.getByTestId('arc-plan').getByTestId('arc-item')).toHaveCount(3)
  await expect(page.getByTestId('arc-plan-note')).toHaveText('No ticket yet: plan-1 opens one for each piece of a step.')
  await expect(page.getByTestId('arc-going')).toHaveCount(0)
  await expect(when).toContainText(`${w.invoices} moves to Building and returns to the planners’ ready list.`)
  await expect(when.getByRole('radio', nowChip)).toHaveAttribute('aria-checked', 'true')
  // Its leave chip says what leaving means (R411).
  await expect(leaveChip).toHaveText('Leave out of the focusits tickets aren’t offered')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  const version = (await focusOf(lead.web)).version as number
  await leaveChip.click()
  await expect(leaveChip).toHaveAttribute('aria-checked', 'true')
  // Leaving the arc and coming back through the app's own links starts the choice over.
  await page.getByTestId('ticket-crumbs').getByRole('link', { name: 'Projects' }).click()
  await page.getByRole('link', { name: 'Invoices in one click' }).first().click()
  await page.getByTestId('arc-what-approving').click()
  await expect(when.getByRole('radio', nowChip)).toHaveAttribute('aria-checked', 'true')

  // Approve plan confirms, naming the place; one move approves it and writes the place.
  await page.getByTestId('arc-approve').click()
  await expect(dlg).toContainText(`Approve the plan for ${w.invoices}?`)
  // In the chip's words, never a rank (R372).
  await expect(dlg).toContainText(`It goes into Now after ${w.checkout}, as focus version ${version + 1}.`)
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText('Building')
  await expect(page.getByTestId('arc-place')).toContainText('Now 2')
  await expect(page.getByTestId('arc-call')).toHaveCount(0)
  await expect(page.getByTestId('arc-send-back')).toHaveText('Send back to shaping…')
  const f = await focusOf(lead.web)
  expect(f.version).toBe(version + 1)
  expect((f.now as { arc: string }[]).map((r) => r.arc)).toEqual([w.checkout, w.invoices])
})

test('building: the steps, the arc’s line, How it is going, the plan with its tickets, the brief and the side', async ({ leadPage: page, lead }) => {
  test.setTimeout(120_000)
  const w = await arcsWorld(lead.web)
  const items = want(await lead.web.call('GET', `/v1/tickets/${w.checkout}/items?state=all`), 200, 'item.list').items as { id: string; text: string }[]
  const planned = want(
    await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Gift card total on the order', priority: 'normal', parent: w.checkout, fields: { from_item: items[0]!.id }, summary: { goal: 'The order total counts the gift card.' }, idempotency_key: `planned-${Date.now()}` }),
    201,
    'ticket.create from a plan item',
  ).ticket.key as string
  // A decision that asks lead holds the planned ticket (B2-G22).
  const QUESTION = 'Can a discount code and a gift card be used on the same order?'
  const asked = await raise(w.impl2.session, { question: QUESTION, addressee: 'lead', blocks: [planned] })

  await page.goto(`/t/${w.checkout}`)
  // The header as the design draws it: the crumbs through Arcs, the title and Edit brief; no ticket facts or Move.
  await expect(page.getByTestId('ticket-crumbs')).toContainText('Projects')
  await expect(page.getByTestId('edit-brief')).toBeVisible()
  await expect(page.getByTestId('move-ticket')).toHaveCount(0)
  await expect(page.getByTestId('ticket-live')).toHaveCount(0)
  const strip = page.getByTestId('arc-strip')
  await expect(strip.getByTestId('arc-live')).toBeVisible()
  await expect(strip.locator('[aria-current="step"]')).toHaveText('Building')
  await expect(strip.locator('[data-mark="past"]')).not.toHaveCount(0)
  await expect(strip.locator('[data-mark="aside"]')).toHaveText('Dropped')
  await expect(page.getByTestId('arc-place')).toContainText('Now 1')
  await expect(page.getByTestId('arc-planner')).toContainText('plan-1')

  const going = page.getByTestId('arc-going')
  await expect(going.getByTestId('arc-hill')).toBeVisible()
  await expect(going.getByTestId('arc-hill-reason')).toHaveText(/still being worked out\.$|only building is left\.$/)
  await expect(going.getByTestId('arc-progress')).toContainText('done')
  await expect(going.getByTestId('arc-stuck')).toBeVisible()
  await expect(going.getByTestId('arc-added-line')).toContainText('6 tickets')

  // The plan: its two items in order, the planned ticket under the first, the six lead filed after the plan.
  const plan = page.getByTestId('arc-plan')
  // The head counts the steps by their own state, then every ticket: the planned one and the six added (R394).
  await expect(plan.getByTestId('arc-plan-head')).toHaveText(/^Approved by lead · (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \d{1,2} [A-Z][a-z]{2} · 0 of 2 steps done · 7 tickets$/)
  await expect(plan.getByTestId('arc-item')).toHaveCount(2)
  await expect(plan.getByTestId('arc-item').first()).toContainText(items[0]!.text)
  await expect(plan.getByTestId('arc-item').first().locator(`[data-key="${planned}"]`)).toBeVisible()
  await expect(plan.getByTestId('arc-added').getByTestId('arc-child')).toHaveCount(6)
  // Each ticket's link is its whole row, 44 pixels or more (R279, B-S4).
  await expect44(plan.getByTestId('arc-child').locator('a'))
  await expect(plan.getByTestId('arc-added-by').first()).toHaveText(/^Added by lead · (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \d{1,2} [A-Z][a-z]{2}$/)

  // The decision that holds the arc and asks lead, as arc-building.html draws it: the call with Answer… to its card; the arc's line, the hill, Stuck, the release line and the ticket's row name it.
  const call = page.getByTestId('arc-decision')
  await expect(call.getByRole('heading')).toHaveText(`${asked.key} ${QUESTION}`)
  await expect(call.getByTestId('arc-decision-words')).toHaveText(new RegExp(`^impl-2 asked you on (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \\d{1,2} [A-Z][a-z]{2}\\. ${planned} waits on your answer; until then nothing is chosen for you\\.$`))
  await expect(call.getByTestId('arc-answer')).toHaveAttribute('href', `/d/${asked.key}`)
  // On a phone Answer… is pinned at the window's foot, and the quick-action button stays off it.
  if (page.viewportSize()!.width < 700) {
    await expect
      .poll(async () => {
        const [q, a] = await Promise.all([page.getByTestId('quick-actions').boundingBox(), call.getByTestId('arc-answer').boundingBox()])
        return !!q && !!a && q.x < a.x + a.width && a.x < q.x + q.width && q.y < a.y + a.height && a.y < q.y + q.height
      }, { message: 'the quick-action button meets Answer…' })
      .toBe(false)
  }
  // One waits on lead, the one the decision holds: the world's blocked ticket waits on another ticket, which the rollup names by its key.
  await expect(strip.getByTestId('arc-owed')).toHaveText('1 waits on you')
  await expect(going.getByTestId('arc-hill-reason')).toHaveText(`${asked.key} is not settled yet, so part of item 1 is still being worked out.`)
  await expect(going.getByTestId('arc-stuck')).toContainText(`${planned} waits on ${asked.key} you`)
  await expect(going.getByTestId('arc-release')).toContainText(`open; ${asked.key} has waited on you since`)
  const held = plan.getByTestId('arc-item').first().locator(`[data-key="${planned}"]`)
  await expect(held.getByTestId('arc-child-blocked')).toHaveText(new RegExp(`^[A-Z][a-z ]+, blocked by ${asked.key}$`))
  await expect(held).toContainText('Waits on you')
  // The tickets' states in words, by their labels.
  await expect(plan.getByTestId('arc-added')).toContainText('In progress')
  await expect(plan.getByTestId('arc-added')).not.toContainText('in-progress')

  // The world's arcs are filed with no brief; search is paused, so checkout is Now's one arc.
  await expect(page.getByTestId('arc-brief')).toContainText('No brief written yet.')
  // The side panels are folded into one row under the plan, each one click away (d15c).
  await page.locator('[data-testid="fold-chip"][data-fold="focus"]').click()
  await expect(page.getByTestId('arc-position')).toHaveText('Now 1 of 1 project in Now')
  await page.locator('[data-testid="fold-chip"][data-fold="agents"]').click()
  await expect(page.getByTestId('arc-agents')).toContainText('impl-1')
  await expect(page.getByTestId('arc-agents')).toContainText('Gift card totals')
  await page.locator('[data-testid="fold-chip"][data-fold="planner"]').click()
  await expect(page.getByTestId('arc-planner-panel')).toContainText('Parked')
  // A ticket's own blocks give way to the arc's.
  await expect(page.getByTestId('top-left')).toHaveCount(0)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Live: an agent files a ticket under the arc; it shows, with who added it, and the counts follow, without a reload.
  const filed = await child(w.impl2.session, w.checkout, 'Gift card PIN reset')
  await expect(plan.getByTestId('arc-added').locator(`[data-key="${filed}"]`)).toContainText('Added by impl-2', { timeout: 15_000 })
  await expect(plan.getByTestId('arc-plan-head')).toContainText('0 of 2 steps done · 8 tickets')
  await expect(going.getByTestId('arc-added-line')).toContainText('7 tickets')

  // Edit brief opens the summary's editor in the brief's place.
  await page.getByTestId('edit-brief').click()
  await expect(page.getByTestId('top-left')).toBeVisible()
  await expect(page.getByTestId('arc-brief')).toHaveCount(0)
  await expect(page.getByTestId('edit-brief')).toHaveCount(0)

  // A child reads as a ticket, with no arc blocks.
  await plan.getByTestId('arc-item').first().locator(`[data-key="${planned}"]`).getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`/t/${planned}$`))
  await expect(page.getByTestId('top-left')).toBeVisible()
  await expect(page.getByTestId('arc-strip')).toHaveCount(0)
})

test('a step with no ticket shows its own state: Open, or Done with its pull request and who settled it; a dropped one is apart under Dropped steps; the head counts the live steps (R394)', async ({ leadPage: page, lead }) => {
  const PR = 'https://git.example.com/project-a/shop/pull/412'
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead.web, 'Customers can split a refund across cards')
  await shape(lead.web, planner, arc, ['Support staff choose which cards a refund goes back to', 'Each part is refunded to its own card', 'The refund email lists each card’s part', 'Finance sees split refunds in the daily report', 'A split over the card limit asks a second person'])
  want(await move(lead.web, arc, 'building', { place: 'now:1' }), 200, 'approve plan into Now 1')
  const items = (want(await lead.web.call('GET', `/v1/tickets/${arc}/items`, undefined, { state: 'all' }), 200, 'item.list').items as { id: string; version: number; position: number }[]).sort((a, b) => a.position - b.position)
  // Step 1: a ticket made from it. Step 2: settled done by the planner with its pull request, no ticket made. Step 3: open, nothing yet. Step 4: dropped.
  // Step 5: settled done with an entry on the arc as its evidence.
  const shown = await append(lead.web, arc, { type: 'note', body: 'The second-person check, shown on the test shop.' })
  want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${items[4]!.id}`, { expected_version: items[4]!.version, state: 'done', fields: { evidence: [{ entry: shown }] }, idempotency_key: key('met') }), 200, 'item.update done with an entry')
  want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'Refund form lists the order’s cards', priority: 'normal', parent: arc, fields: { from_item: items[0]!.id }, summary: { goal: 'The refund form lists the order’s cards.' }, idempotency_key: key('from') }), 201, 'ticket.create from a step')
  want(await planner.session.call('PATCH', `/v1/tickets/${arc}/items/${items[1]!.id}`, { expected_version: items[1]!.version, state: 'done', fields: { confidence: 'verified', evidence: [{ url: PR, url_kind: 'pull_request' }] }, idempotency_key: key('met') }), 200, 'item.update done with its pull request')
  want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${items[3]!.id}`, { expected_version: items[3]!.version, state: 'dropped', reason: 'Finance reads the provider’s own report.', idempotency_key: key('drop') }), 200, 'item.update dropped')

  await page.goto(`/t/${arc}`)
  const plan = page.getByTestId('arc-plan')
  const steps = plan.getByTestId('arc-item')
  // Building lists and numbers the four live steps only; the dropped one is apart, closed, and the head counts it nowhere.
  await expect(steps).toHaveCount(4)
  await expect(plan.getByTestId('arc-plan-head')).toHaveText(/ · 2 of 4 steps done · 1 ticket$/)
  await expect(plan.getByTestId('arc-step-dropped')).toHaveCount(0)
  await expect(steps.nth(0).getByTestId('arc-step-state')).toHaveText('0 of 1 done')
  // A step with tickets keeps its count as drawn: in the step's own weight, on the first line of the step's words.
  const count = steps.nth(0).getByTestId('arc-step-state')
  expect(await count.getByText(/of 1 done/).evaluate((e) => getComputedStyle(e).fontWeight)).toBe(await steps.nth(0).locator('h3').evaluate((e) => getComputedStyle(e).fontWeight))
  const [c, w] = [await count.boundingBox(), await steps.nth(0).getByText(/^Support staff choose/).boundingBox()]
  expect(Math.abs(c!.y - w!.y)).toBeLessThan(6)
  await expect(steps.nth(2).getByTestId('arc-step-state')).toHaveText('No ticketMake one')
  // The settled step shows Done and its pull request; pressing Done says who settled it, when, and its evidence.
  const done = steps.nth(1)
  await expect(done.getByTestId('arc-step-done')).toHaveText('Done')
  // An outside link's name also says it opens in a new tab (R129), so its text starts with the words drawn.
  await expect(done.getByTestId('arc-step-evidence')).toHaveText(/^pull request #412\b/)
  await expect(done.getByTestId('arc-step-evidence')).toHaveAttribute('href', PR)
  // A screen reader hears what Done opens, not a command; the badge's word stays in the name.
  await expect(done.getByTestId('arc-step-done')).toHaveAccessibleName('Step 2 is done: who settled it, and its evidence')
  // Evidence that is an entry or an attachment reads as the link does: 13 px, muted.
  const entry = steps.nth(3).getByTestId('arc-step-evidence')
  await expect(entry).toHaveText('an entry on the project')
  const look = (e: Element) => `${getComputedStyle(e).fontSize} ${getComputedStyle(e).color}`
  expect(await entry.evaluate(look)).toBe(await done.getByTestId('arc-step-evidence').evaluate(look))
  expect(await entry.evaluate((e) => getComputedStyle(e).fontSize)).toBe('13px')
  await done.getByTestId('arc-step-done').click()
  const told = done.getByTestId('arc-step-done-panel')
  await expect(told.getByTestId('arc-step-settled')).toHaveText(/^plan-1 settled this step on (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \d{1,2} [A-Z][a-z]{2}\. No ticket was made from it\.$/)
  await expect(told).toContainText('verified')
  await expect(told.getByRole('link')).toHaveText(/^git\.example\.com\/project-a\/shop\/pull\/412\b/)
  await expect(told).toContainText('Pull request')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])
  await page.keyboard.press('Escape')
  await expect(told).toBeHidden()
  // The dropped step: one closed group after the plan, which opens to the step, why, and who dropped it when.
  const gone = plan.getByTestId('arc-dropped-steps')
  await expect(gone.locator('summary')).toHaveText('Dropped steps (1)')
  await expect(gone).not.toHaveAttribute('open')
  await gone.locator('summary').click()
  await expect(gone.getByTestId('arc-dropped-step').locator('b')).toHaveText('Finance sees split refunds in the daily report')
  await expect(gone.getByTestId('arc-drop-reason')).toHaveText('Dropped: Finance reads the provider’s own report.')
  await expect(gone.getByTestId('arc-step-settled')).toHaveText(/^lead dropped this step on (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \d{1,2} [A-Z][a-z]{2}\. No ticket was made from it\.$/)
  await expect(gone.getByTestId('arc-dropped-tickets')).toHaveCount(0)
})

test('a ticket moved onto another step follows on the plan, and a dropped step counts none of the tickets still made from it (BAT-183)', async ({ leadPage: page, lead }) => {
  const planner = await agentOn(lead.web, 'PA', 'plan-3', 'box-r', 'coordinator', ['read', 'write', 'arcs_propose'])
  const arc = await newArc(lead.web, 'Customers can pay with two gift cards')
  await shape(lead.web, planner, arc, ['Customers add a second gift card at checkout', 'The order total takes both cards', 'The receipt lists each card’s part'])
  want(await move(lead.web, arc, 'building', { place: 'now:1' }), 200, 'approve plan into Now 1')
  const items = (want(await lead.web.call('GET', `/v1/tickets/${arc}/items`), 200, 'item.list').items as { id: string; version: number; position: number }[]).sort((a, b) => a.position - b.position)
  const made = want(await lead.web.call('POST', '/v1/workspaces/PA/tickets', { type: 'task', title: 'A second gift card field', priority: 'normal', parent: arc, fields: { from_item: items[0]!.id }, summary: { goal: 'Checkout takes a second gift card.' }, idempotency_key: key('from') }), 201, 'ticket.create from step 1').ticket.key as string

  await page.goto(`/t/${arc}`)
  const plan = page.getByTestId('arc-plan')
  const steps = plan.getByTestId('arc-item')
  await expect(steps.nth(0).getByTestId('arc-step-state')).toHaveText('0 of 1 done')
  await expect(steps.nth(1).getByTestId('arc-step-state')).toHaveText('No ticketMake one')

  // The planner moves the ticket onto step 2 with ticket.update; the page follows the event.
  const version = want(await lead.web.call('GET', `/v1/tickets/${made}`), 200, 'ticket.get').ticket.version as number
  want(await planner.session.call('PATCH', `/v1/tickets/${made}`, { expected_version: version, fields: { from_item: items[1]!.id }, idempotency_key: key('move') }), 200, 'ticket.update onto step 2')
  await expect(steps.nth(0).getByTestId('arc-step-state')).toHaveText('No ticketMake one')
  await expect(steps.nth(1).getByTestId('arc-step-state')).toHaveText('0 of 1 done')
  await expect(steps.nth(1).locator(`[data-key="${made}"]`)).toBeVisible()

  // Step 2 dropped with the ticket still on it: the drop stands and warns, and the step leaves the plan for Dropped steps, counting it nowhere.
  const dropped = want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${items[1]!.id}`, { expected_version: items[1]!.version, state: 'dropped', reason: 'The total already takes both cards.', idempotency_key: key('drop') }), 200, 'item.update dropped')
  expect((dropped.warnings as { code: string; detail: string }[] | undefined)?.map((w) => w.code)).toEqual(['item_has_tickets'])
  expect(dropped.warnings[0].detail).toContain(made)
  await expect(steps).toHaveCount(2)
  await expect(steps.locator(`[data-key="${made}"]`)).toHaveCount(0)
  // The ticket is on a dropped step, its own group, not added after the plan; How it is going counts it apart (R405).
  const onDropped = plan.getByTestId('arc-on-dropped')
  await expect(onDropped.locator(`[data-key="${made}"]`)).toBeVisible()
  await expect(onDropped).toContainText('On a dropped step')
  await expect(onDropped).toContainText('Made from a step the plan has since dropped; move each onto an open step.')
  await expect(plan.getByTestId('arc-added')).toHaveCount(0)
  await expect(page.getByTestId('arc-dropped-line')).toHaveText(/On a dropped step\s*1 ticket, still open/)
  await expect(page.getByTestId('arc-added-line')).toHaveCount(0)
  await expect(plan.getByTestId('arc-plan-head')).toHaveText(/ · 0 of 2 steps done · 1 ticket$/)
  const gone = plan.getByTestId('arc-dropped-steps')
  await gone.locator('summary').click()
  await expect(gone.getByTestId('arc-drop-reason')).toHaveText('Dropped: The total already takes both cards.')
  await expect(gone.getByTestId('arc-step-settled')).toHaveText(/^lead dropped this step on (Sun|Mon|Tue|Wed|Thu|Fri|Sat) \d{1,2} [A-Z][a-z]{2}\.$/)
  await expect(gone.getByTestId('arc-dropped-tickets')).toHaveText(`Still on it: ${made}`)
})

test('shaping and plan review open with the summary; plan review shows What the reviewer said, Settled while shaping and Size; checking shows Reviewed against the plan (R279)', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift notes at checkout')
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  const sum = want(await w.planner.session.call('GET', `/v1/tickets/${arc}/summary`), 200, 'summary.get').summary
  want(await w.planner.session.call('PATCH', `/v1/tickets/${arc}/summary`, { expected_version: sum.version, idempotency_key: key('summary'), status: 'Drafting the plan: one item so far.', next_step: 'Ask for a review of the plan.' }), 200, 'summary.update')
  // The page opens with the brief, then the summary under it (R468).
  const firstArcPanel = () => page.locator('[data-testid="arc-top"] > [data-testid^="arc-"]').nth(1)

  // Shaping: the summary is the first panel, with who wrote it, when and its revision.
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-summary')).toContainText('Drafting the plan: one item so far.')
  await expect(page.getByTestId('arc-summary')).toContainText('Ask for a review of the plan.')
  await expect(page.getByTestId('arc-summary-by')).toHaveText(new RegExp(`^Summary by ${w.planner.handle} · \\d\\d:\\d\\d · revision ${sum.version + 1}$`))
  await expect(firstArcPanel()).toHaveAttribute('data-testid', 'arc-summary')

  // A decision settled while shaping, the plan to review, and a reviewer's verdict.
  const d = await raise(w.planner.session, { question: 'Should a gift note print on the receipt?', addressee: 'lead', about: [arc] })
  want(await answer(lead.web, d.key, { kind: 'change', option: 'A', text: 'Yes, under the gift wrap line only.' }), 201, 'decision.answer')
  for (const text of ['A note field on the payment step', 'The note on the receipt']) want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, idempotency_key: key('item') }), 201, 'item.add')
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release')
  want(await w.impl1.session.call('POST', `/v1/tickets/${arc}/reviews`, { idempotency_key: key('review'), verdict: 'READY', body: 'Each item has a done when a test can show.' }), 200, 'review.submit')

  await page.goto(`/t/${arc}`)
  await expect(firstArcPanel()).toHaveAttribute('data-testid', 'arc-summary')
  // Plan review's account is folded under the plan, each part one click away (d15c).
  await expect(page.locator('[data-testid="fold-chip"][data-fold="review"]')).toHaveText(`What ${w.impl1.handle} saidReady`)
  await page.locator('[data-testid="fold-chip"][data-fold="review"]').click()
  const review = page.getByTestId('arc-review')
  await expect(review.getByRole('heading')).toHaveText(`What ${w.impl1.handle} said`)
  await expect(review.getByTestId('arc-review-verdict')).toHaveText('Ready')
  await expect(review).toContainText('Each item has a done when a test can show.')
  await page.locator('[data-testid="fold-chip"][data-fold="settled"]').click()
  const settled = page.getByTestId('arc-settled')
  await expect(settled.getByRole('heading', { name: 'Settled while shaping, 1' })).toBeVisible()
  await expect(settled).toContainText(d.key)
  await expect(settled).toContainText('Should a gift note print on the receipt?')
  await expect(settled).toContainText('Yes, under the gift wrap line only.')
  // Size counts the tickets under the arc, never its steps: none is made yet (R114).
  await page.locator('[data-testid="fold-chip"][data-fold="size"]').click()
  await expect(page.getByTestId('arc-size-tickets')).toHaveText('0')
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Checking: the outcome's review, against the plan; no summary panel.
  const b = await builtArc(lead.web, w)
  await toChecking(lead.web, w, b)
  want(await w.impl2.session.call('POST', `/v1/tickets/${b.arc}/reviews`, { idempotency_key: key('review'), verdict: 'READY', body: 'Both done whens hold: I re-ran both test runs.' }), 200, 'review.submit of the outcome')
  await page.goto(`/t/${b.arc}`)
  await page.locator('[data-testid="fold-chip"][data-fold="review"]').click()
  const outcome = page.getByTestId('arc-review')
  await expect(outcome.getByRole('heading')).toHaveText('Reviewed against the plan')
  await expect(outcome.getByTestId('arc-review-verdict')).toHaveText('Matches the plan')
  await expect(outcome).toContainText(w.impl2.handle)
  await expect(page.getByTestId('arc-summary')).toHaveCount(0)
})

test('checking and done: children_open holds it in Building; Accept outcome; Reopen… with a reason to Building at the top of Next @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const b = await builtArc(lead.web, w)
  // An open ticket under the arc refuses the move into Checking, naming it.
  const early = await claimMove(w.planner.session, b.arc, 'checking')
  expect(early.status).toBe(409)
  expect(early.body.code).toBe('children_open')
  expect(early.body.children).toEqual([b.open])
  await toChecking(lead.web, w, b)

  await page.goto(`/t/${b.arc}`)
  const strip = page.getByTestId('arc-strip')
  await expect(strip.locator('[aria-current="step"]')).toHaveText('Checking')
  const callBox = page.getByTestId('arc-call')
  await expect(callBox).toContainText('Waiting for you to accept the outcome')
  await expect(strip.getByTestId('arc-approval-owed')).toHaveText('Outcome waits on you')
  await expect(page.getByTestId('edit-brief')).toHaveCount(0)
  await expect(page.getByTestId('arc-when')).toHaveCount(0)
  // The outcome against the approved plan: each item met with its evidence, the leftover with its reason; no How it is going.
  const plan = page.getByTestId('arc-plan')
  await expect(plan).toContainText('Outcome, against the approved plan')
  await expect(plan.getByTestId('arc-met')).toHaveText(['Met', 'Met'])
  await expect(plan.getByTestId('arc-evidence').first().getByRole('link')).toHaveText('ci.example.org/runs/9512')
  // Each item's tickets inside it under a Tickets label, and the leftovers as their own panel after the outcome (arc-checking.html).
  const tix = plan.getByTestId('arc-item').first().getByTestId('arc-item-tickets')
  await expect(tix.locator('b').first()).toHaveText('Tickets')
  await expect(tix.locator(`[data-key="${b.done[0]}"]`)).toContainText('Done')
  await expect(plan.getByTestId('arc-leftovers')).toHaveCount(0)
  await expect(page.getByTestId('arc-leftovers')).toContainText('Leftovers, settled')
  await expect(page.getByTestId('arc-leftovers').getByTestId('arc-leftover')).toHaveText(['Rate limits for the code endpointMoved to a follow-up arc for abuse limits.'])
  await expect(plan.getByTestId('arc-added').locator(`[data-key="${b.open}"]`)).toBeVisible()
  await expect(page.getByTestId('arc-going')).toHaveCount(0)
  expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([])

  // Accept outcome confirms; one move takes it to Done.
  await page.getByTestId('arc-approve').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText(`Accept the outcome of ${b.arc}?`)
  await dlg.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.getByTestId('arc-approve')).toBeFocused()
  await page.getByTestId('arc-approve').click()
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(strip.locator('[aria-current="step"]')).toHaveText('Done')
  await expect(page.getByTestId('arc-call')).toHaveCount(0)
  await expect(strip.getByTestId('arc-approval-owed')).toHaveCount(0)
  expect(want(await lead.web.call('GET', `/v1/tickets/${b.arc}`), 200, 'ticket.get').ticket.state).toBe('done')

  // Reopen… asks why; with a reason the arc goes back to Building, at the top of Next.
  await page.getByTestId('arc-reopen').click()
  await expect(dlg).toContainText(`Reopen ${b.arc}?`)
  await expect(dlg.getByTestId('arc-move-confirm')).toBeDisabled()
  await dlg.getByRole('textbox').fill('The receipt still shows the full price.')
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(strip.locator('[aria-current="step"]')).toHaveText('Building')
  await expect(page.getByTestId('arc-place')).toContainText('Next')
  // Its tickets are all closed still, so Building has its call (BAT-283).
  await expect(page.getByTestId('arc-call')).toContainText('Every ticket is closed')
  await expect(page.getByTestId('arc-send-back')).toHaveText(test.info().project.name === 'phone' ? 'Send back…' : 'Send back to shaping…')
  await expect(page.getByTestId('arc-reopen')).toHaveCount(0)
  expect(((await focusOf(lead.web)).next as { arc: string }[])[0]!.arc).toBe(b.arc)

  // A parent arc lists its smaller arc on its own, not among its tickets, and counts it in the plan's head.
  await page.goto(`/t/${w.search}`)
  await expect(page.getByTestId('arc-smaller').locator(`[data-key="${w.searchSmall}"]`)).toContainText('Typo hints in the search box')
  await expect(page.getByTestId('arc-plan-head')).toContainText('1 effort')
  await expect(page.getByTestId('arc-plan').locator(`[data-key="${w.searchSmall}"]`)).toHaveCount(0)

  // Paused with Hold, as arc-parent.html draws it: the chip and where it was, who finishes and hands off,
  // its ready ticket out of agents' lists, its smaller arc held with it, and Held in place of the hill.
  await expect(strip.getByTestId('arc-paused')).toHaveText('Paused · Hold')
  await expect(strip.getByTestId('arc-place')).toHaveText('Was Now 2')
  const pause = page.getByTestId('arc-paused-panel')
  // Its head says since when, in which focus version and by whom, from focus.get's paused row (B2-G23).
  const pausedRow = ((await focusOf(lead.web)).paused as { arc: string; paused_version?: number; paused_by?: string }[]).find((p) => p.arc === w.search)!
  expect(pausedRow.paused_version).toBeGreaterThan(0)
  await expect(pause.getByTestId('arc-paused-since')).toHaveText(new RegExp(`^since today \\d\\d:\\d\\d · focus version ${pausedRow.paused_version} · by ${pausedRow.paused_by}$`))
  await expect(pause.getByTestId('arc-finishing')).toHaveText(new RegExp(`^impl-2 finishes its step on ${w.search.split('-')[0]}-\\d+, then hands off\\. .+ goes first when ${w.search} is back\\.$`))
  await expect(pause.getByTestId('arc-ready-held')).toHaveText('Its 1 ready ticket is out of agents’ lists.A person can still pick one up by hand.')
  await expect(pause.getByTestId('arc-smaller-paused')).toContainText(`Its effort, ${w.searchSmall}, is held with it: nothing new starts on it until ${w.search} is back.`)
  await expect(pause.getByTestId('arc-paused-change')).toHaveAttribute('href', '/w/PA/arcs/focus')
  await expect(page.getByTestId('arc-going').getByTestId('arc-held')).toHaveText('Held')
  await expect(page.getByTestId('arc-hill-reason')).toHaveCount(0)
  await expect(page.getByTestId('arc-progress')).toContainText('ready, held')
  // Until the focus version that paused it, as arc-parent.html's Focus panel says.
  await page.locator('[data-testid="fold-chip"][data-fold="focus"]').click()
  await expect(page.getByTestId('arc-before')).toHaveText(`Now 2, until version ${pausedRow.paused_version}`)
  await page.locator('[data-testid="fold-chip"][data-fold="agents"]').click()
  await expect(page.getByTestId('arc-then-none')).toContainText('Then none. Once impl-2 hands off, no agent is offered work here')
  // The smaller arc's row: its state, held with its parent, its tickets, who made it, and no planner yet.
  const small = page.getByTestId('arc-smaller').locator(`[data-key="${w.searchSmall}"]`)
  await expect(small.getByTestId('arc-smaller-place')).toHaveText(`Held with ${w.search}`)
  await expect(small.getByTestId('arc-smaller-planner')).toHaveText('No planner yet')
  await expect(small).toContainText(/No tickets yet\. lead made it on /)
  await expect(small.getByTestId('arc-smaller-waits')).toHaveCount(0)
  await expect(small.getByTestId('arc-child-blocked')).toHaveCount(0)

  // A smaller arc held by a decision that asks lead is marked as a ticket's row is: blocked by the decision, Waits on you.
  const held = await raise(w.impl2.session, { question: 'Should typo hints cover product codes too?', addressee: 'lead', blocks: [w.searchSmall] })
  await page.reload()
  await expect(small.getByTestId('arc-smaller-waits')).toHaveText('Waits on you')
  await expect(small.getByTestId('arc-child-blocked')).toHaveText(`To shape, blocked by ${held.key}`)

  // Add a smaller arc opens New arc with this arc chosen as Part of.
  await expect(page.getByTestId('arc-smaller').getByTestId('arc-add-smaller')).toHaveText('Add an effort')
  await page.getByTestId('arc-add-smaller').click()
  await expect(page).toHaveURL(new RegExp(`/w/PA/arcs/new\\?parent=${w.search}$`))
  await expect(page.getByTestId('na-parent')).toHaveValue(w.search)
  // Part of alone, as the link chose it, keeps no draft.
  await page.waitForTimeout(800)
  await expect(page.getByTestId('na-saved')).toHaveText('Kept in this browser as you write')
})

test('an idea (R347): the call with Shape this and Drop… at edit level; Shape this hands it to a planner; Drop… asks why; below edit, who can and no buttons', async ({ leadPage: page, lead, browser, baton }) => {
  test.setTimeout(120_000)
  const planner = await agentOn(lead.web, 'PA', 'plan-1', 'box-p', 'coordinator', ['read', 'write', 'arcs_propose'])
  const [idea, other, third] = [await newArc(planner.session, 'Receipts by text message'), await newArc(planner.session, 'Cache the tax table'), await newArc(planner.session, 'Split the checkout script bundle')]
  const state = async (k: string) => want(await lead.web.call('GET', `/v1/tickets/${k}`), 200, 'ticket.get').ticket.state
  const phone = test.info().project.name === 'phone'

  await page.goto(`/t/${idea}`)
  const callBox = page.getByTestId('arc-call')
  await expect(callBox).toHaveAttribute('data-call', 'idea')
  await expect(callBox.locator('#arc-call-title')).toHaveText('An idea')
  if (phone) {
    // On a phone the call keeps its one line in the box, above the buttons pinned at the foot under "Shape this idea?" and where the arc goes (R354, plan-review-phone.html).
    const line = callBox.getByTestId('arc-call-line')
    await expect(line).toHaveText('Shape this hands it to a planner, who shapes it into a plan for approval.')
    const acts = page.getByTestId('arc-call-acts')
    await expect(acts.locator('p')).toHaveText(`Shape this idea?${idea} goes to To shape, for a planner`)
    const [l, a] = [(await line.boundingBox())!, (await acts.boundingBox())!]
    expect(l.y + l.height).toBeLessThanOrEqual(a.y)
    expect(Math.round(a.y + a.height)).toBe(page.viewportSize()!.height)
  } else await expect(page.getByTestId('arc-call-line')).toHaveText('Shape this hands it to a planner, who shapes it into a plan for approval. Drop… closes it and asks why.')
  expect((await new AxeBuilder({ page }).include('main').analyze()).violations).toEqual([])
  await page.getByTestId('arc-shape').click()
  await expect(page.getByText(`${idea} waits for a planner.`)).toBeVisible()
  await expect.poll(() => state(idea)).toBe('to-shape')
  await expect(page.getByTestId('arc-call')).toHaveCount(0)

  // Drop… asks why, and drops it with the reason.
  await page.goto(`/t/${other}`)
  await page.getByTestId('arc-drop').click()
  const dlg = page.getByTestId('arc-move-dialog')
  await expect(dlg).toContainText(`Drop ${other}?`)
  await expect(dlg.getByTestId('arc-move-confirm')).toBeDisabled()
  await dlg.getByRole('textbox').fill('The tax table is small enough as it is.')
  await dlg.getByTestId('arc-move-confirm').click()
  await expect(page.getByText(`${other} is dropped.`)).toBeVisible()
  await expect.poll(() => state(other)).toBe('dropped')

  // Below edit: the call says who can, with no buttons.
  const web = await humanOn(lead.web, 'PA', 'mia', 'member')
  const ctx = await browser.newContext({ baseURL: baton.url, viewport: test.info().project.use.viewport ?? undefined })
  await ctx.addCookies([web.browserCookie(baton.url)])
  const p = await ctx.newPage()
  await p.goto(`/t/${third}`)
  await expect(p.getByTestId('arc-call-line')).toHaveText('Shape this needs the projects permission at edit level; someone at edit sends it to a planner from here.')
  await expect(p.getByTestId('arc-call').getByRole('button')).toHaveCount(0)
  await expect(p.getByTestId('arc-shape')).toHaveCount(0)
  await ctx.close()
})

test('a step and its Done when read whole in every phase, where item.list cuts the row to fit (R367, BAT-142)', async ({ leadPage: page, lead }) => {
  test.setTimeout(150_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift notes on the receipt')
  // A 190-character step and a 190-character Done when: over item.list's 360-byte row, which cuts the Done when first.
  const text = 'The receipt prints the gift note under the wrap line, in the same type as the line items, and a note longer than the line wraps to a second line rather than being cut off at the edge of the slip'.slice(0, 190)
  const doneWhen = 'A person who orders with a gift note sees the note printed on the receipt under the wrap line, whole, and a note of two hundred characters wraps onto a second line with none of its words lost'.slice(0, 190)
  expect([text.length, doneWhen.length]).toEqual([190, 190])
  want(await move(lead.web, arc, 'to-shape'), 200, 'shape this')
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text, done_when: doneWhen, idempotency_key: key('item') }), 201, 'item.add')
  const row = want(await lead.web.call('GET', `/v1/tickets/${arc}/items`, undefined, { state: 'all' }), 200, 'item.list').items[0] as { id: string; version: number; truncated?: boolean; done_when: string }
  expect(row.truncated).toBe(true)
  expect(row.done_when.length).toBeLessThan(150)

  // The page draws the step and its Done when whole, never the cut row first.
  const whole = async (phase: string) => {
    await page.goto(`/t/${arc}`)
    await expect(page.getByTestId('arc-strip').locator('[aria-current="step"]')).toHaveText(phase)
    const step = page.getByTestId('arc-item').first()
    await expect(step.getByText(text, { exact: true })).toBeVisible()
    await expect(step.getByText(doneWhen, { exact: true })).toBeVisible()
    expect(await page.getByText(row.done_when, { exact: true }).count()).toBe(0)
  }
  await whole('Shaping')
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')
  await whole('Plan review')
  want(await move(lead.web, arc, 'building'), 200, 'approve plan')
  await whole('Building')
  want(await claimMove(w.planner.session, arc, 'checking'), 200, 'the planner takes it to Checking')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the outcome')
  await whole('Checking')
  // Met, then accepted: Done draws it in the outcome, against the approved plan.
  want(await lead.web.call('PATCH', `/v1/tickets/${arc}/items/${row.id}`, { expected_version: row.version, state: 'done', idempotency_key: key('met') }), 200, 'item met')
  want(await move(lead.web, arc, 'done'), 200, 'accept')
  await whole('Done')
})

test('after each arc call’s action, focus lands on the step the arc is now at, by keyboard (R367, BAT-127) @desktop @webkit', async ({ leadPage: page, lead }) => {
  test.setTimeout(180_000)
  const w = await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift receipts by email')
  const dropMe = await newArc(lead.web, 'Gift receipts by post')
  const strip = page.getByTestId('arc-strip')
  const step = strip.locator('[aria-current="step"]')
  const press = async (testid: string) => {
    await page.getByTestId(testid).focus()
    await page.keyboard.press('Enter')
  }
  // A dialog's call: the reason typed where the dialog opens, then its confirm by Enter.
  const confirm = async (reason?: string) => {
    const dlg = page.getByTestId('arc-move-dialog')
    await expect(dlg).toBeVisible()
    if (reason) await page.keyboard.type(reason)
    await dlg.getByTestId('arc-move-confirm').focus()
    await page.keyboard.press('Enter')
  }
  // Each landing is said in a polite live region (R372).
  const landed = async (label: string, moved = arc) => {
    await expect(step).toHaveText(label)
    await expect(step).toBeFocused()
    await expect(strip.getByTestId('arc-landed')).toHaveText(`${moved} moved to ${label}`)
  }

  // An idea: Shape this; another: Drop… with a reason.
  await page.goto(`/t/${arc}`)
  await press('arc-shape')
  await landed('To shape')
  await page.goto(`/t/${dropMe}`)
  await press('arc-drop')
  await confirm('Email receipts cover it.')
  await landed('Dropped', dropMe)

  // Plan review: Send back… with words, then Approve plan.
  want(await claimMove(w.planner.session, arc, 'shaping'), 200, 'claim and shape')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/items`, { text: 'A receipt email after payment', idempotency_key: key('item') }), 201, 'item.add')
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit plan')
  await page.goto(`/t/${arc}`)
  await press('arc-send-back')
  await confirm('Say which email address it goes to.')
  await landed('Shaping')
  want(await move(w.planner.session, arc, 'plan-review'), 200, 'submit the plan again')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the plan')
  await page.goto(`/t/${arc}`)
  // Approved with no ticket made from its step (R408's tick unticked), so the planner can take it to Checking with no open child.
  await page.getByTestId('arc-make-tick').uncheck()
  await press('arc-approve')
  await confirm()
  await landed('Building')

  // Checking: Accept outcome; then Done: Reopen… with a reason.
  want(await claimMove(w.planner.session, arc, 'checking'), 200, 'the planner takes it to Checking')
  want(await w.planner.session.call('POST', `/v1/tickets/${arc}/claim/release`, { idempotency_key: key('release') }), 200, 'claim.release after the outcome')
  await page.goto(`/t/${arc}`)
  await press('arc-approve')
  await confirm()
  await landed('Done')
  await press('arc-reopen')
  await confirm('The email has no order number.')
  await landed('Building')
})

test('focus the person moves while the arc redraws stays where they moved it (R372) @desktop @webkit', async ({ leadPage: page, lead }) => {
  await arcsWorld(lead.web)
  const arc = await newArc(lead.web, 'Gift receipts in the app')
  await page.goto(`/t/${arc}`)
  await expect(page.getByTestId('arc-shape')).toBeVisible()
  // The arc's reads are held, so the person moves on before it redraws.
  let hold = false
  await page.route(`**/v1/tickets/${arc}**`, async (route) => {
    if (hold && route.request().method() === 'GET') await new Promise((r) => setTimeout(r, 2500))
    await route.continue()
  })
  hold = true
  await page.getByTestId('arc-shape').focus()
  await page.keyboard.press('Enter')
  await page.waitForTimeout(600)
  const needs = page.getByRole('navigation', { name: 'Main' }).getByRole('link').first()
  await needs.focus()
  const step = page.getByTestId('arc-strip').locator('[aria-current="step"]')
  await expect(step).toHaveText('To shape', { timeout: 15_000 })
  await page.waitForTimeout(500)
  await expect(needs).toBeFocused()
  await expect(page.getByTestId('arc-landed')).toHaveText('')
})
