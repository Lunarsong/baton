// @vitest-environment jsdom
// Review round 3, S1 (BAT-23 on the review path): the review step, closed
// after its move, gives focus to the ticket's card where the board draws it
// now. The control that opened it (the card's old link, or its For you
// chip) is gone by then: the board drew the card again in its new column.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import { Dialog } from '../ui/Dialog'
import { reviewReturn } from './ReviewSheet'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

// jsdom has no modal dialogs: open and close are enough here.
const proto = HTMLDialogElement.prototype as unknown as { showModal?: () => void; close?: () => void }
proto.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
proto.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  document.body.innerHTML = ''
})

/** A board's card in a column: its article and its title link. */
function cardIn(column: HTMLElement, key: string): HTMLAnchorElement {
  const article = document.createElement('article')
  const link = document.createElement('a')
  link.href = `/t/${key}`
  link.dataset.cardLink = key
  link.textContent = key
  article.append(link)
  column.append(article)
  return link
}

describe('reviewReturn (ui_review_returns_focus; review round 3, S1)', () => {
  it('gives focus to the moved card in its new column when the step closes', () => {
    const main = document.createElement('main')
    main.id = 'main'
    main.tabIndex = -1
    const awaiting = document.createElement('section')
    const approved = document.createElement('section')
    main.append(awaiting, approved)
    document.body.append(main)
    const old = cardIn(awaiting, 'PA-7')
    old.focus()

    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    cleanup.push(() => act(() => root.unmount()))
    act(() =>
      root.render(
        <Dialog title="Review PA-7" side onClose={() => {}} returnFocus={reviewReturn('PA-7')}>
          <p>The work</p>
        </Dialog>,
      ),
    )
    // The move is made: the board draws the card again in approved.
    old.closest('article')!.remove()
    const moved = cardIn(approved, 'PA-7')
    act(() => root.render(<></>))
    expect(document.activeElement).toBe(moved)
  })

  it('gives focus to the ticket page’s Move when no card shows the ticket', () => {
    const move = document.createElement('button')
    move.dataset.testid = 'move-ticket'
    document.body.append(move)
    expect(reviewReturn('PA-7')()).toBe(move)
  })
})
