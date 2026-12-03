// Playwright test 172 (BAT-118): on a phone, every Dashboard row's words lie
// inside its card. A row's newest-entry line (an FYI reply's, a question's
// latest) wraps under its label as replies.css draws .nrow-latest at 390;
// a You asked answer keeps its one cut line, More beside it (R263). The
// FYI reply row is drawn in ask-3.html. HF20_SHOTS names a folder for the
// pictures, with the design's row beside the app's.
import { expect, test } from './support/fixtures'
import { needsWorld } from './support/needs'
import { shot } from './support/shots'
import { append, setLook } from './support/ticket'

const LONG = 'Should the plain-text email keep the last four characters'

test('every Dashboard row\'s words lie inside its card at 390, an FYI reply\'s long line wrapping @phone', async ({ leadPage: page, lead, baton }) => {
  test.setTimeout(120_000)
  const w = await needsWorld(baton, lead)
  // A note on a ticket lead filed is a reply in lead's FYI; a question addressed to lead there waits under Answer instead (BAT-212).
  await append(w.impl.session, w.questions.ticket, { type: 'note', body: `${LONG}, as the HTML one does? I would keep them: the HTML one masks all but the last four, and the plain-text one still shows the whole code.` })
  await setLook(lead, { palette: 'slate', theme: 'light' })
  await page.goto('/?ws=PA')
  await expect(page.locator('#main [role="status"][data-state="live"]')).toHaveText('Live')
  const fyi = page.locator('[data-testid="needs-section"][data-section="fyi"] li').filter({ has: page.getByTestId('needs-reply-words').filter({ hasText: LONG }) })
  await expect(fyi).toBeVisible()
  await fyi.evaluate((el) => el.scrollIntoView({ block: 'center' }))
  await shot(page, 'fyi-390', 'ask-3.html', 'li.nrow:has-text("you filed it")')
  // Each text run's box, cut by the boxes inside its row that clip it, against its list's: none may pass the card's sides.
  const { rows, out } = await page.evaluate(() => {
    const out: string[] = []
    const lists = Array.from(document.querySelectorAll('#main [data-testid="needs-section"] ul'))
    let rows = 0
    for (const ul of lists) {
      const card = ul.getBoundingClientRect()
      for (const li of Array.from(ul.children)) {
        rows++
        const walk = document.createTreeWalker(li, NodeFilter.SHOW_TEXT)
        for (let n = walk.nextNode(); n; n = walk.nextNode()) {
          const text = (n.textContent ?? '').trim()
          if (!text || n.parentElement?.closest('.sr-only')) continue
          const range = document.createRange()
          range.selectNodeContents(n)
          let { left, right } = range.getBoundingClientRect()
          for (let el = n.parentElement; el && li.contains(el); el = el.parentElement) {
            const cs = getComputedStyle(el)
            if (cs.display === 'inline' || cs.display === 'contents' || cs.overflowX === 'visible') continue
            const b = el.getBoundingClientRect()
            left = Math.max(left, b.left)
            right = Math.min(right, b.right)
          }
          if (right > left && (left < card.left - 0.5 || right > card.right + 0.5)) out.push(`"${text.slice(0, 40)}": ${Math.round(left)} to ${Math.round(right)}, its card ${Math.round(card.left)} to ${Math.round(card.right)}`)
        }
      }
    }
    return { rows, out }
  })
  expect(rows, 'the rows measured').toBeGreaterThan(4)
  expect(out, 'words past their card').toEqual([])
})
