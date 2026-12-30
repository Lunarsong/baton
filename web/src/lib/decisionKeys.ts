// Decision keys in rendered text (appendix C4: "a decision key anywhere in
// the UI (summaries, items, entries) opens its verbatim answer and comment
// inline"; slice 2b plan, section 6). After markdown is rendered and
// sanitised, each key in its text, such as PA-D7, becomes a button that
// opens the decision's answer in place. Keys inside a link, code or a
// button stay as they are. Only text nodes are split and only elements
// this module makes are added, so nothing the sanitiser removed returns.
import { guard } from './guard'

const keysInline = guard('ui_decision_keys_inline', "a decision key in a summary or an entry stays plain text instead of opening its answer in place")

const KEY = /\b[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}\b/g
const SKIP = new Set(['A', 'CODE', 'PRE', 'BUTTON', 'KBD'])

/**
 * Wraps each decision key in root's text in a button; how many it wrapped.
 * With the reader's workspaces, only those workspaces' keys (BAT-309).
 */
export function linkDecisionKeys(root: Element, workspaces?: ReadonlySet<string>): number {
  if (keysInline.off()) return 0
  const doc = root.ownerDocument
  const walker = doc.createTreeWalker(root, 4 /* NodeFilter.SHOW_TEXT */)
  const texts: Text[] = []
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    let skip = false
    for (let p = n.parentElement; p && p !== root.parentElement; p = p.parentElement) {
      if (SKIP.has(p.tagName) || p.dataset.diagram !== undefined) {
        skip = true
        break
      }
    }
    if (!skip && KEY.test(n.nodeValue ?? '')) texts.push(n as Text)
    KEY.lastIndex = 0
  }
  let count = 0
  for (const t of texts) {
    const s = t.nodeValue ?? ''
    const frag = doc.createDocumentFragment()
    let at = 0
    for (const m of s.matchAll(KEY)) {
      if (workspaces && !workspaces.has(m[0].slice(0, m[0].lastIndexOf('-')))) continue
      const i = m.index ?? 0
      if (i > at) frag.append(doc.createTextNode(s.slice(at, i)))
      const b = doc.createElement('button')
      b.type = 'button'
      b.dataset.decisionKey = m[0]
      b.setAttribute('aria-haspopup', 'dialog')
      b.title = `Show ${m[0]}'s answer`
      b.textContent = m[0]
      frag.append(b)
      at = i + m[0].length
      count++
    }
    if (at < s.length) frag.append(doc.createTextNode(s.slice(at)))
    t.replaceWith(frag)
  }
  return count
}
