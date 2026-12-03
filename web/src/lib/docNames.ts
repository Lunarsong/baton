// A design document's names in its rendered text (doc.html's .ref chips).
// After markdown is rendered and sanitised, each name doc.read gave the
// section, written as a whole word, becomes an empty slot the page fills
// with the name's chip, as mentions are filled (lib/mentions). Names inside
// a link, code or a button stay as they are, so a decision key keeps the
// button that opens its answer. Only text nodes are split and only empty
// spans are added, so nothing the sanitiser removed returns.

const SKIP = new Set(['A', 'CODE', 'PRE', 'BUTTON', 'KBD'])

/** A slot made for a name, and the name. */
export interface NameSlot {
  slot: HTMLElement
  name: string
}

function escape(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

/** Replaces each of names written in root's text with a span[data-name] slot; every slot in root. */
export function nameSlots(root: Element, names: readonly string[]): NameSlot[] {
  if (names.length > 0) {
    const doc = root.ownerDocument
    const re = new RegExp(`(?<![\\w-])(?:${[...names].sort((a, b) => b.length - a.length).map(escape).join('|')})(?![\\w-])`, 'g')
    const walker = doc.createTreeWalker(root, 4 /* NodeFilter.SHOW_TEXT */)
    const texts: Text[] = []
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      let skip = false
      for (let p = n.parentElement; p && p !== root.parentElement; p = p.parentElement) {
        if (SKIP.has(p.tagName) || p.dataset.name !== undefined || p.dataset.diagram !== undefined) {
          skip = true
          break
        }
      }
      re.lastIndex = 0
      if (!skip && re.test(n.nodeValue ?? '')) texts.push(n as Text)
    }
    for (const t of texts) {
      const s = t.nodeValue ?? ''
      const frag = doc.createDocumentFragment()
      let at = 0
      re.lastIndex = 0 // matchAll starts where the last test left off
      for (const m of s.matchAll(re)) {
        const i = m.index ?? 0
        if (i > at) frag.append(doc.createTextNode(s.slice(at, i)))
        const slot = doc.createElement('span')
        slot.dataset.name = m[0]
        frag.append(slot)
        at = i + m[0].length
      }
      if (at < s.length) frag.append(doc.createTextNode(s.slice(at)))
      t.replaceWith(frag)
    }
  }
  return [...root.querySelectorAll<HTMLElement>('span[data-name]')].map((slot) => ({ slot, name: slot.dataset.name! }))
}
