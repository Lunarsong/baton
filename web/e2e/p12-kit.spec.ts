// Playwright test p12 (the polish batch, round 0; the audit's kit fixes):
// a full or over-full column says so in a word and a tone (F09), and its
// phone tab says n/limit; a column's category is in its shape's title, not
// beside its name (F19); a toggle that is on is filled with a check (F40);
// a disabled primary never looks live (C-17); a placeholder is dimmer than
// typed text (F27); a phone lists members as cards led by their name, with
// one meta line and the chevron at the top right (F15); and a page that loads shows
// shapes where its content will be (F26). Slice 4's kit parts (R159): a
// picture is the kit's one size, a strip is one Tab stop, Reorder keeps
// each row's shape, and a refused upload is in the danger tone.
import type { Route } from '@playwright/test'
import { agentOn, want } from './support/api'
import { raise } from './support/decision'
import { pictureDecision } from './support/decisionPictures'
import { boardReady, expect, test } from './support/fixtures'
import { demoFile, pasteFile } from './support/pictures'
import { newTicket, openTicket } from './support/ticket'

test('a full column and an over-full one say so in a word and a tone; the category is in the shape’s title', async ({ leadPage: page, lead, isMobile }) => {
  const board = want(await lead.web.call('GET', '/v1/workspaces/PA/board'), 200, 'board.get')
  const count = (s: string): number => board.columns.find((c: { state: string }) => c.state === s).count
  const cfg = want(await lead.web.call('GET', '/v1/workspaces/PA/config'), 200, 'config.get')
  const backlog = count('backlog')
  const ready = count('ready')
  test.skip(backlog < 2, 'the demo needs two tickets in backlog')
  want(
    await lead.web.call('PUT', '/v1/workspaces/PA/config', {
      expected_version: cfg.config_version,
      config: { ...cfg.config, columns: { ...(cfg.config.columns ?? {}), backlog: { wip: backlog - 1 }, ready: { wip: Math.max(ready, 1) } } },
    }),
    200,
    'config.change',
  )
  await page.goto('/w/PA/board')
  await boardReady(page)
  const head = (s: string) => page.locator(`[data-testid="column-head"][data-state="${s}"]`)
  if (isMobile) {
    // The phone's state tabs carry the limit too, and say over or full in
    // words as the desktop's heads do (round 1, R1-25).
    await expect(page.getByRole('tablist', { name: 'States' }).getByRole('tab', { name: new RegExp(`^backlog\\s*${backlog}/${backlog - 1} · over$`) })).toBeVisible()
  } else {
    await expect(head('backlog').getByTestId('column-count')).toHaveAttribute('data-wip', 'over')
    await expect(head('backlog')).toContainText('over')
    if (ready > 0) await expect(head('ready').getByTestId('column-count')).toHaveAttribute('data-wip', 'full')
    // F19: no "in-review review"; the category is the shape's title and name.
    await expect(head('in-review')).not.toContainText('review review')
    await expect(head('in-review').getByRole('img', { name: 'review category' })).toHaveAttribute('title', 'Category: review')
  }
})

test('a toggle that is on is filled and checked; a disabled primary is not drawn in accent @desktop', async ({ leadPage: page, lead }) => {
  const impl = await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  const d = await raise(impl.session, { question: 'Round each line, or the total?' })
  await page.goto(`/d/${d.key}`)
  const card = page.getByTestId('decision-card')
  const other = card.getByTestId('mode-other')
  await expect(other.locator('svg')).toHaveCount(0)
  await other.click()
  await expect(other).toHaveAttribute('aria-pressed', 'true')
  await expect(other.locator('svg')).toHaveCount(1)
  // The fill is the theme's --accent-bg, resolved on a probe as the button
  // resolves it (review q-08), and its border the accent. The button eases
  // into its fill (the kit's transition), so the colours are read until
  // they settle.
  const [accentBg, accentLine] = await other.evaluate((e) => {
    const probe = document.createElement('div')
    probe.style.backgroundColor = 'var(--accent-bg)'
    probe.style.borderColor = 'var(--accent)'
    probe.style.borderStyle = 'solid'
    e.parentElement!.append(probe)
    const out = [getComputedStyle(probe).backgroundColor, getComputedStyle(probe).borderTopColor]
    probe.remove()
    return out
  })
  expect(accentBg).not.toBe('rgba(0, 0, 0, 0)')
  await expect(other).toHaveCSS('background-color', accentBg)
  await expect(other).toHaveCSS('border-top-color', accentLine)
  // Nothing typed yet, so Send is off: not the accent of a live primary.
  const send = page.getByTestId('send-bar').getByTestId('send')
  await expect(send).toBeDisabled()
  const [sendBg, accent] = await send.evaluate((e) => [getComputedStyle(e).backgroundColor, getComputedStyle(e).opacity])
  expect(accent).toBe('1')
  const live = await page.evaluate(() => {
    const b = document.createElement('div')
    b.style.color = getComputedStyle(document.documentElement).getPropertyValue('--accent')
    document.body.append(b)
    const c = getComputedStyle(b).color
    b.remove()
    return c
  })
  expect(sendBg).not.toBe(live)
})

test('a placeholder is dimmer than typed text @desktop', async ({ leadPage: page }) => {
  await page.goto('/me/tokens')
  await page.getByRole('button', { name: /Create/ }).first().click()
  const label = page.getByLabel('Label')
  await expect(label).toHaveAttribute('placeholder', 'e.g. laptop CLI')
  // The placeholder is the theme's --placeholder, resolved on a probe, and
  // not the typed text's colour (review q-08: an unsupported pseudo-element
  // would read as '' and pass vacuously).
  const [text, placeholder, token] = await label.evaluate((e) => {
    const probe = document.createElement('div')
    probe.style.color = 'var(--placeholder)'
    document.body.append(probe)
    const out = [getComputedStyle(e).color, getComputedStyle(e, '::placeholder').color, getComputedStyle(probe).color]
    probe.remove()
    return out
  })
  expect(placeholder).not.toBe('')
  expect(placeholder).toBe(token)
  expect(placeholder).not.toBe(text)
})

test('on a phone the members are one panel of rows: the name and the chevron, the workspaces under them, then last seen · connections @phone', async ({ leadPage: page, lead }) => {
  // Team (ruling R102; R121b), as team.html draws it at 390.
  await agentOn(lead.web, 'PA', 'impl-1', 'box-a', 'implementer')
  await page.goto('/team?ws=PA')
  const row = page.locator('[data-testid="team-row"][data-row="impl-1"]')
  const who = row.locator('td[data-role="primary"]')
  const access = row.locator('td[data-label="Access"]')
  const seen = row.locator('td[data-label="Last seen"]')
  const conns = row.locator('td[data-label="Connections"]')
  const toggle = row.getByTestId('team-row-toggle')
  await expect(who).toContainText('impl-1')
  const [w, a, k, c, x, r] = await Promise.all([who.boundingBox(), access.boundingBox(), seen.boundingBox(), conns.boundingBox(), toggle.boundingBox(), row.boundingBox()])
  // The chevron at the row's end, on the name's line.
  expect(Math.abs(x!.y + x!.height / 2 - (w!.y + w!.height / 2))).toBeLessThan(4)
  expect(r!.x + r!.width - (x!.x + x!.width)).toBeLessThan(12)
  // The workspaces under the name, at the row's start; last seen under them, and the connections after it on its line.
  expect(a!.y).toBeGreaterThan(w!.y + w!.height - 1)
  expect(Math.abs(a!.x - w!.x)).toBeLessThan(2)
  expect(k!.y).toBeGreaterThan(a!.y + a!.height - 1)
  expect(Math.abs(k!.x - w!.x)).toBeLessThan(2)
  expect(Math.abs(c!.y - k!.y)).toBeLessThan(4)
  expect(c!.x).toBeGreaterThan(k!.x + k!.width - 1)
  // No cell's label on screen, and "·" before the connections.
  expect(await access.evaluate((e) => getComputedStyle(e, '::before').content)).toBe('none')
  expect(await seen.evaluate((e) => getComputedStyle(e, '::before').content)).toBe('none')
  expect(await conns.evaluate((e) => getComputedStyle(e, '::before').content)).toBe('"· "')
  // The rows share one panel, a hairline between them, not a card each.
  const lead1 = (await page.locator('[data-testid="team-row"][data-row="lead"]').boundingBox())!
  const rows = await page.getByTestId('team-row').evaluateAll((rs) => rs.map((e) => e.getBoundingClientRect()).map((b) => [b.top, b.bottom]))
  for (let i = 1; i < rows.length; i++) expect(Math.abs(rows[i][0] - rows[i - 1][1])).toBeLessThan(2)
  expect(lead1.width).toBeGreaterThan(350)
})

test('a board that is still loading shows its shapes, then the board', async ({ leadPage: page }) => {
  let release = () => {}
  const held = new Promise<void>((r) => (release = r))
  const board = (u: URL) => u.pathname === '/v1/workspaces/PA/board'
  await page.route(board, async (route: Route) => {
    await held
    await route.continue()
  })
  await page.goto('/w/PA/board')
  await expect(page.getByTestId('skeleton')).toHaveAttribute('data-kind', 'board')
  await expect(page.getByTestId('skeleton')).toHaveAttribute('role', 'status')
  release()
  await expect(page.getByTestId('board')).toBeVisible()
  await expect(page.getByTestId('skeleton')).toHaveCount(0)
  await page.unroute(board)
})

test('a picture is the kit’s one size: 128 × 80 on a desktop and 112 × 70 on a phone, from --pic-w and --pic-h', async ({ leadPage: page, lead, isMobile }) => {
  test.setTimeout(90_000)
  const { d } = await pictureDecision(lead.web)
  await page.goto(`/d/${d.key}`)
  const thumb = page.locator('[data-option="A"] [data-testid="option-pictures"] button[data-picture]').first()
  await expect(thumb).toBeVisible()
  const [w, h] = isMobile ? [112, 70] : [128, 80]
  const [cw, ch] = await thumb.evaluate(() => {
    const r = getComputedStyle(document.documentElement)
    return [r.getPropertyValue('--pic-w').trim(), r.getPropertyValue('--pic-h').trim()]
  })
  expect([cw, ch]).toEqual([`${w}px`, `${h}px`])
  // The picture's frame, its hairline included, is the kit's value,
  // whatever the picture's own shape.
  const frame = (await thumb.locator('img').first().locator('..').boundingBox())!
  expect([Math.round(frame.width), Math.round(frame.height)]).toEqual([w, h])
  // Each option's pictures the same size, so the strips line up as columns.
  const b = (await page.locator('[data-option="B"] [data-testid="option-pictures"] button[data-picture] img').first().locator('..').boundingBox())!
  expect([Math.round(b.width), Math.round(b.height)]).toEqual([w, h])
})

test('a strip of pictures is one Tab stop, and ← and → move along it @desktop', async ({ leadPage: page, lead }) => {
  test.setTimeout(90_000)
  const { d } = await pictureDecision(lead.web)
  await page.goto(`/d/${d.key}`)
  const strip = page.locator('[data-option="A"] [data-testid="option-pictures"]')
  const thumbs = strip.locator('button[data-picture]')
  await expect(thumbs).toHaveCount(2)
  await expect(thumbs.nth(0)).toHaveAttribute('tabindex', '0')
  await expect(thumbs.nth(1)).toHaveAttribute('tabindex', '-1')
  await thumbs.nth(0).focus()
  await page.keyboard.press('ArrowRight')
  await expect(thumbs.nth(1)).toBeFocused()
  await expect(thumbs.nth(1)).toHaveAttribute('tabindex', '0')
  await expect(thumbs.nth(0)).toHaveAttribute('tabindex', '-1')
  // Tab leaves the strip at once: the next stop is not its other picture.
  await page.keyboard.press('Tab')
  await expect(thumbs.nth(0)).not.toBeFocused()
  expect(await strip.evaluate((e) => e.contains(document.activeElement))).toBe(false)
})

test('Reorder keeps each row’s shape: the first Move up and the last Move down are disabled, not hidden', async ({ leadPage: page }) => {
  await page.goto('/w/PA/templates/bug-report')
  await page.getByTestId('template-edit').click()
  const sections = page.getByTestId('template-edit-section')
  await expect(sections).toHaveCount(3)
  const moves = (i: number) => sections.nth(i).getByRole('button', { name: /^Move .* (up|down)$/ })
  for (let i = 0; i < 3; i++) await expect(moves(i)).toHaveCount(2)
  await expect(sections.nth(0).getByRole('button', { name: /up$/ })).toBeDisabled()
  await expect(sections.nth(0).getByRole('button', { name: /down$/ })).toBeEnabled()
  await expect(sections.nth(2).getByRole('button', { name: /down$/ })).toBeDisabled()
  await expect(sections.nth(1).getByRole('button', { name: /up$/ })).toBeEnabled()
  // A disabled move takes its room, as an enabled one does.
  const first = (await sections.nth(0).getByRole('button', { name: /up$/ }).boundingBox())!
  const middle = (await sections.nth(1).getByRole('button', { name: /up$/ }).boundingBox())!
  expect([Math.round(first.width), Math.round(first.height)]).toEqual([Math.round(middle.width), Math.round(middle.height)])
  expect(Math.round(first.x)).toBe(Math.round(middle.x))
})

test('a refused upload’s chip is in the danger tone, with its rule, and adds nothing to the text', async ({ leadPage: page, lead }) => {
  const ticket = await newTicket(lead.web, 'A refused paste', { goal: 'Nothing stored.' })
  await openTicket(page, ticket)
  const box = page.getByTestId('composer-inline')
  await box.getByTestId('composer-body').click()
  await pasteFile(page, '[data-testid="composer-inline"] textarea', await demoFile('chunk.png'))
  const chip = box.getByTestId('upload-chip')
  await expect(chip).toHaveAttribute('data-state', 'refused', { timeout: 15_000 })
  await expect(chip).toContainText('home-path')
  // The theme's --danger-bg and --danger-edge, resolved on a probe as the
  // chip resolves them.
  const [bg, edge] = await chip.evaluate((e) => {
    const probe = document.createElement('div')
    probe.style.backgroundColor = 'var(--danger-bg)'
    probe.style.borderColor = 'var(--danger-edge)'
    probe.style.borderStyle = 'solid'
    e.parentElement!.append(probe)
    const out = [getComputedStyle(probe).backgroundColor, getComputedStyle(probe).borderTopColor]
    probe.remove()
    return out
  })
  expect(bg).not.toBe('rgba(0, 0, 0, 0)')
  await expect(chip).toHaveCSS('background-color', bg)
  await expect(chip).toHaveCSS('border-top-color', edge)
  // Nothing was added to the text.
  await expect(box.getByTestId('composer-body')).toHaveValue('')
})
