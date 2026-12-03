// @vitest-environment jsdom
// Review round 3, S4 (WCAG 2.4.3): a row that Cancel…, Withdraw…, Remove or
// Drop… takes out of its block hands focus to the next row's "…", else the
// previous row's, else the block's Add, else the title around the block.
import { afterEach, describe, expect, it } from 'vitest'
import { undoTarget, type UndoParts } from './undoFocus'

const parts: UndoParts = {
  menu: '[data-testid="item-menu"]',
  row: (id) => `[data-testid="item"][data-id="${id}"]`,
  add: '[data-testid="items-add"]',
  dialog: 'item-drop',
}

afterEach(() => {
  document.body.innerHTML = ''
})

/** A block of items, each with its "…", and the block's Add; the page around it. */
function block(ids: string[], add = true): { main: HTMLElement; el: HTMLElement } {
  const main = document.createElement('main')
  main.id = 'main'
  main.tabIndex = -1
  const h1 = document.createElement('h1')
  h1.tabIndex = -1
  const el = document.createElement('section')
  if (add) {
    const b = document.createElement('button')
    b.dataset.testid = 'items-add'
    el.append(b)
  }
  const ul = document.createElement('ul')
  for (const id of ids) {
    const li = document.createElement('li')
    li.dataset.testid = 'item'
    li.dataset.id = id
    const menu = document.createElement('button')
    menu.dataset.testid = 'item-menu'
    li.append(menu)
    ul.append(li)
  }
  el.append(ul)
  main.append(h1, el)
  document.body.append(main)
  return { main, el }
}

const menuOf = (el: HTMLElement, id: string) => el.querySelector<HTMLElement>(`[data-id="${id}"] [data-testid="item-menu"]`)
const drop = (el: HTMLElement, id: string) => el.querySelector(`[data-id="${id}"]`)!.remove()

describe('undoTarget (ui_undo_focus; review round 3, S4)', () => {
  it('gives focus to the next row’s menu once the row is gone, else the previous row’s', () => {
    const { main, el } = block(['a', 'b', 'c'])
    drop(el, 'b')
    expect(undoTarget(el, parts, { id: 'b', index: 1, around: main })).toBe(menuOf(el, 'c'))
    drop(el, 'c')
    expect(undoTarget(el, parts, { id: 'c', index: 1, around: main })).toBe(menuOf(el, 'a'))
  })
  it('names the next row while the row is still drawn, for a dialog that closes before the block is read again', () => {
    const { main, el } = block(['a', 'b', 'c'])
    expect(undoTarget(el, parts, { id: 'b', index: 1, around: main })).toBe(menuOf(el, 'c'))
  })
  it('gives focus to the block’s Add when no row is left, else the title around the block', () => {
    const { main, el } = block(['a'])
    drop(el, 'a')
    expect(undoTarget(el, parts, { id: 'a', index: 0, around: main })).toBe(el.querySelector('[data-testid="items-add"]'))
    // The ticket panel's blocks have no Add, and go when their last row does.
    const other = block(['a'], false)
    other.el.remove()
    expect(undoTarget(other.el, parts, { id: 'a', index: 0, around: other.main })).toBe(other.main.querySelector('h1'))
  })
})
