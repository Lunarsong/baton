// Where a line of words that does not fit is cut: at the end of a word.
import { guard } from './guard'

const atWord = guard('ui_cut_at_word', 'a line cut to its width ends in the middle of a word')

/** Where text may end: before white space, and after a letter of a script that writes no spaces. */
export function wordEnds(text: string): number[] {
  const out: number[] = []
  for (const m of text.matchAll(/(?<=\S)(?=\s)|(?<=[\p{scx=Han}\p{scx=Hiragana}\p{scx=Katakana}])(?=\S)/gu)) out.push(m.index)
  return out
}

/** The longest start of text that fits, ending at a word and without the comma or stop after it; of a first word that alone does not fit, as many of its letters as do, or none with wordsOnly. */
export function cutToFit(text: string, fits: (end: number) => boolean, wordsOnly = false): string {
  const most = (ends: readonly number[]) => {
    let lo = 0
    let hi = ends.length
    while (lo < hi) {
      const mid = (lo + hi) >> 1
      if (fits(ends[mid]!)) lo = mid + 1
      else hi = mid
    }
    return lo ? ends[lo - 1]! : 0
  }
  let at = 0
  const letters = () => most([...text].map((c) => (at += c.length)))
  const end = atWord.off() ? letters() : most(wordEnds(text)) || (wordsOnly ? 0 : letters())
  return text.slice(0, end).replace(/[\s,;:.]+$/, '')
}
