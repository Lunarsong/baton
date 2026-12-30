// @vitest-environment jsdom
// Open drafts (R361): the registry the app shell's leave guard reads, the
// browser's leave prompt while a draft is open, and which clicks leave the
// page by an in-app link.
import { act, createElement } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { discardDrafts, DraftScope, draftsSettle, hasDraft, leaveThen, leavesBy, openDraft, setLeaveAsk, useDraft, useLeft, type LinkClick } from './drafts'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

/** Whether a reload or a closed tab would get the browser's leave prompt now. */
function prompts(): boolean {
  const e = new Event('beforeunload', { cancelable: true })
  window.dispatchEvent(e)
  return e.defaultPrevented
}

afterEach(() => discardDrafts())

describe('the registry', () => {
  it('holds a draft until each one opened is closed, and Discard closes them all', () => {
    expect(hasDraft()).toBe(false)
    const a = openDraft()
    const b = openDraft()
    expect(hasDraft()).toBe(true)
    a()
    a()
    expect(hasDraft()).toBe(true)
    b()
    expect(hasDraft()).toBe(false)
    const [c, d] = [openDraft(), openDraft()]
    discardDrafts()
    expect(hasDraft()).toBe(false)
    c()
    d()
  })

  it('asks the browser to prompt on a reload or a closed tab only while a draft is open', () => {
    expect(prompts()).toBe(false)
    const close = openDraft()
    expect(prompts()).toBe(true)
    close()
    expect(prompts()).toBe(false)
    const again = openDraft()
    discardDrafts()
    expect(prompts()).toBe(false)
    again()
  })
})

describe('Discard (BAT-314)', () => {
  it('lets go until the leave has gone; an editor still there then holds its text again, a gone one does not', () => {
    const [stays, goes] = [openDraft(), openDraft()]
    discardDrafts()
    expect(hasDraft()).toBe(false)
    goes()
    draftsSettle()
    expect(hasDraft()).toBe(true)
    expect(prompts()).toBe(true)
    stays()
    expect(hasDraft()).toBe(false)
    expect(prompts()).toBe(false)
  })

  it('holds again by itself when nothing left', () => {
    vi.useFakeTimers()
    const close = openDraft()
    discardDrafts()
    vi.advanceTimersByTime(10_000)
    expect(hasDraft()).toBe(true)
    close()
    vi.useRealTimers()
  })

  it('of one dialog lets go of the editors in it alone, and closes nothing of the shell’s', () => {
    const scope = {}
    let left = 0
    function InDialog() {
      useDraft(true)
      return null
    }
    function Page() {
      useDraft(true)
      useLeft(() => void left++)
      return createElement(DraftScope.Provider, { value: scope }, createElement(InDialog))
    }
    const root = createRoot(document.createElement('div'))
    act(() => root.render(createElement(Page)))
    discardDrafts(scope)
    expect(hasDraft()).toBe(true)
    draftsSettle()
    expect(left).toBe(0)
    discardDrafts()
    expect(hasDraft()).toBe(false)
    draftsSettle()
    expect(left).toBe(1)
    draftsSettle()
    expect(left).toBe(1)
    act(() => root.unmount())
    expect(hasDraft()).toBe(false)
  })
})

describe('useDraft', () => {
  function Editor({ changed }: { changed: boolean }) {
    useDraft(changed)
    return null
  }

  it('holds a draft while the editor has changes, and lets it go once they are gone or the editor closes (a save)', () => {
    const root = createRoot(document.createElement('div'))
    act(() => root.render(createElement(Editor, { changed: false })))
    expect(hasDraft()).toBe(false)
    act(() => root.render(createElement(Editor, { changed: true })))
    expect(hasDraft()).toBe(true)
    expect(prompts()).toBe(true)
    act(() => root.render(createElement(Editor, { changed: false })))
    expect(hasDraft()).toBe(false)
    act(() => root.render(createElement(Editor, { changed: true })))
    act(() => root.unmount())
    expect(hasDraft()).toBe(false)
    expect(prompts()).toBe(false)
  })
})

describe('leavesBy', () => {
  const here = { origin: 'https://baton.test', pathname: '/w/PA/docs/PA-7', search: '' }
  const click = (c: Partial<LinkClick>): LinkClick => ({ button: 0, modified: false, defaultPrevented: false, href: 'https://baton.test/w/PA/docs', target: '', download: false, keepsDraft: false, ...c })

  it('is true for a plain click on an in-app link to another page, or the same page with another query', () => {
    expect(leavesBy(click({}), here)).toBe(true)
    expect(leavesBy(click({ target: '_self' }), here)).toBe(true)
    expect(leavesBy(click({ href: 'https://baton.test/w/PA/docs/PA-7?version=1' }), here)).toBe(true)
  })

  it('is false for a place on the same page, another site, a new tab or window, a download, a link that carries the draft, or a click already handled', () => {
    expect(leavesBy(click({ href: 'https://baton.test/w/PA/docs/PA-7#s-2' }), here)).toBe(false)
    expect(leavesBy(click({ href: 'https://elsewhere.test/w/PA/docs' }), here)).toBe(false)
    expect(leavesBy(click({ target: '_blank' }), here)).toBe(false)
    expect(leavesBy(click({ modified: true }), here)).toBe(false)
    expect(leavesBy(click({ button: 1 }), here)).toBe(false)
    expect(leavesBy(click({ download: true }), here)).toBe(false)
    expect(leavesBy(click({ keepsDraft: true }), here)).toBe(false)
    expect(leavesBy(click({ defaultPrevented: true }), here)).toBe(false)
    expect(leavesBy(click({ href: 'not a url' }), here)).toBe(false)
  })
})

describe('leaveThen', () => {
  it('goes at once with no draft open, or with no shell to ask; with a draft, only through the shell’s ask, on Discard', () => {
    const went: string[] = []
    leaveThen(() => went.push('no draft'))
    const close = openDraft()
    leaveThen(() => went.push('no shell'))
    let pending: (() => void) | undefined
    const unset = setLeaveAsk((then) => (pending = then))
    leaveThen(() => went.push('asked'))
    expect(went).toEqual(['no draft', 'no shell'])
    pending?.()
    expect(went).toEqual(['no draft', 'no shell', 'asked'])
    unset()
    close()
    expect(hasDraft()).toBe(false)
  })
})
