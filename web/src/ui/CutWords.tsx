import { useLayoutEffect, useRef } from 'react'
import { cutToFit } from '../lib/cutWords'

interface Words {
  text: string
  /** The words were cut before they came: they end in "…" even when all of them fit. */
  cut?: boolean
  before?: string
  after?: string
  /** Never a part of a first word: for words after one that says enough alone. */
  wordsOnly?: boolean
}

const drawn = new Map<HTMLElement, Words>()
let sizes: ResizeObserver | undefined

const whole = (w: Words, cut = w.cut) => `${w.before ?? ''}${w.text}${cut ? '…' : ''}${w.after ?? ''}`

/** Sets each line's words to what its width holds. All are written, then all measured, so many lines cost one layout. */
function fit(els: Iterable<Element>) {
  const on = [...els].filter((e): e is HTMLElement => drawn.has(e as HTMLElement) && !!e.firstChild)
  const say = (e: Element, words: string) => {
    if (e.firstChild!.nodeValue !== words) e.firstChild!.nodeValue = words
  }
  for (const e of on) say(e, whole(drawn.get(e)!, true))
  const words = on.map((e) => {
    const w = drawn.get(e)!
    const room = e.getBoundingClientRect().width
    if (!room) return whole(w)
    const range = document.createRange()
    const upTo = (n: number) => {
      range.setStart(e.firstChild!, 0)
      range.setEnd(e.firstChild!, n)
      return range.getBoundingClientRect().width
    }
    const from = (w.before ?? '').length
    const said = upTo(from + w.text.length)
    const all = upTo(whole(w, true).length)
    const dots = upTo(from + w.text.length + 1) - said
    if (all - (w.cut ? 0 : dots) <= room) return whole(w)
    return whole({ ...w, text: cutToFit(w.text, (n) => upTo(from + n) + all - said <= room - 0.5, w.wordsOnly) }, true)
  })
  on.forEach((e, i) => say(e, words[i]!))
}

/**
 * Words on one line, as many as its width holds: a line that is cut ends at
 * a word, with "…", at every width, and again when the width or the page's
 * fonts change. before and after stand round them whatever is cut (a pair
 * of quotation marks). Its box must take its width from what is round it.
 */
export function CutWords({ text, cut, before, after, wordsOnly, className }: Words & { className?: string }) {
  const ref = useRef<HTMLSpanElement>(null)
  useLayoutEffect(() => {
    const el = ref.current
    if (!el || typeof ResizeObserver === 'undefined') return
    if (!sizes) {
      sizes = new ResizeObserver((es) => fit(es.map((e) => e.target)))
      // A font that lands late changes the words' width, not their box's.
      document.fonts?.addEventListener?.('loadingdone', () => fit(drawn.keys()))
    }
    drawn.set(el, { text, cut, before, after, wordsOnly })
    // Observed anew, it is measured before the next paint.
    sizes.observe(el)
    return () => {
      drawn.delete(el)
      sizes!.unobserve(el)
    }
  }, [text, cut, before, after, wordsOnly])
  return (
    <span ref={ref} className={className} data-cut-words="">
      {whole({ text, cut, before, after })}
    </span>
  )
}
