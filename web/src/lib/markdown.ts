// Markdown as the summary and entries show it (slice 2a plan, section 6;
// its ruling 13; coordinator ruling R38; appendix G10). Two layers:
//
//  1. markdown-it with html off, so raw HTML in the text shows as text; a
//     link keeps only an http or https address (javascript:, data:, file:,
//     mailto: and every other scheme stay text), and opens in a new tab with
//     rel="noopener noreferrer nofollow"; an image never loads: it becomes
//     the link "image: alt (host)", which opens it in a new tab; a table
//     cell's alignment is a data attribute, since the content security
//     policy refuses style attributes.
//     An image whose destination is exactly attachment:at_… (slice 4,
//     ruling 34) is a picture Baton keeps: when the read's refs list its
//     id it becomes a placeholder, <span data-attachment="at_…">, which
//     components/Markdown draws as the attachment's thumbnail on Baton's
//     own origin, built from the refs, never from the text; when they do
//     not, it shows as typed and loads nothing. A link or an autolink to
//     attachment: shows as typed too, since only an image is a reference.
//     A list item that starts with "[ ]" or "[x]" (a check list) shows it
//     as a read-only mark, <span data-task="open|done">[ ]</span>, keeping
//     the characters as typed; never an <input> (slice 2b follow-up plan,
//     section 6).
//     An attachment id written bare in the text (R223.2), outside an image,
//     a link and code, that the read's refs list becomes
//     <span data-bare="at_…">, which components/Markdown draws as the
//     attachment's chip; an id they do not list stays text.
//     A key of a workspace the reader is in (BAT-309: PA-12, PA-P3; the
//     caller says which keys) becomes <span data-ref-key="PA-12">, outside a
//     link, an address and code, which components/Markdown draws as a link
//     to its page. It never holds an address here.
//  2. DOMPurify with an allow-list of tags and attributes, as a second
//     layer: whatever the first layer let through, no element or attribute
//     outside the list survives, no address but http and https, no <img>.
//
// The page's policy (default-src 'self'; img-src 'self' data: blob:)
// would let a data: image load, so the image rule is the renderer's own,
// not the policy's: neither layer ever emits <img>. The only pictures in
// rendered text are the ones components/Markdown makes from a read's refs.
import DOMPurify from 'dompurify'
import markdownit, { type MarkdownIt, type StateCore, type Token } from 'markdown-it'
import { ATTACHMENT_REF, refId, type AttachmentInfo } from './attachments'
import { guard } from './guard'
import { isDecisionKey, keysIn } from './keyRefs'

const noRawHTML = guard('ui_md_no_html', 'markdown renders raw HTML in the text as HTML instead of showing it as text')
const httpOnly = guard('ui_md_link_schemes', 'markdown links keep any address (javascript:, data:, file:, mailto:), not only http and https')
const linkRel = guard('ui_md_link_rel', 'markdown links open in the same tab without rel="noopener noreferrer nofollow"')
const imageAsLink = guard('ui_md_image_link', 'a markdown image renders as an <img> that loads, not as the link "image: alt (host)"')
const sanitizer = guard('ui_md_sanitize', 'the rendered HTML skips the allow-list sanitiser, the second layer')
const taskMarks = guard('ui_md_task_no_input', 'a check-list item\'s [ ] or [x] shows as plain text (or a form control) rather than a read-only mark')
const attachmentOnly = guard('ui_md_attachment_only', 'an attachment: image becomes a picture whether or not its read lists it')
const hostMarkGuard = guard('ui_md_host_mark', 'a path marked with its host, [PATH](host:LABEL), shows as typed, not as the path with its host')
const bareChip = guard('ui_md_bare_chip', 'an attachment id written bare, which the read lists, shows as text, not as the attachment\'s chip')

/** An attachment id as text writes it (R223.2), as internal/mdref's bareID. */
const BARE_ID = /at_[0-9A-HJKMNP-TV-Z]{26}/g
const WORD = /[A-Za-z0-9_]/

/**
 * Where plain text names attachment ids bare: each at_… with no letter,
 * digit or underscore on either side, as mdref.BarePlain reads it.
 */
export function bareIn(text: string): { start: number; end: number; id: string }[] {
  const out: { start: number; end: number; id: string }[] = []
  for (const m of text.matchAll(BARE_ID)) {
    const start = m.index
    const end = start + m[0].length
    if ((start > 0 && WORD.test(text[start - 1])) || (end < text.length && WORD.test(text[end]))) continue
    out.push({ start, end, id: m[0] })
  }
  return out
}

/**
 * The runs of adjacent text among an inline token's children, outside a
 * link, as [from, to) indexes: where an id written bare is read, as
 * mdref.Bare reads goldmark's text. An image, code and a marked path are
 * tokens of their own, so never part of a run.
 */
function textRuns(children: Token[]): [number, number][] {
  const out: [number, number][] = []
  let depth = 0
  let from = -1
  children.forEach((c, i) => {
    if (c.type === 'text' && depth === 0) {
      if (from < 0) from = i
      return
    }
    if (from >= 0) out.push([from, i])
    from = -1
    if (c.type === 'link_open') depth++
    else if (c.type === 'link_close') depth--
  })
  if (from >= 0) out.push([from, children.length])
  return out
}

/**
 * The attachment ids markdown names bare, each once, in order (R223.2):
 * in the text, never in an image, a link, an address in prose or code. The
 * parity corpus holds this to the server's reader (mdref.Bare).
 */
export function bareOf(src: string): string[] {
  const out: string[] = []
  for (const t of md().parse(src, {})) {
    const kids = t.type === 'inline' ? (t.children ?? []) : []
    for (const [a, b] of textRuns(kids)) {
      const run = kids.slice(a, b).map((c) => c.content).join('')
      for (const { id } of bareIn(run)) if (!out.includes(id)) out.push(id)
    }
  }
  return out
}

/**
 * A path marked with its host (R209, BAT-29), [PATH](host:LABEL), as the
 * server reads it (internal/lint/marks.go): the path, then the host label of
 * one of the workspace's connections.
 */
export const HOST_MARK = /\[([^[\]\n]{1,1000})\]\(host:([A-Za-z0-9][A-Za-z0-9._-]{0,39})\)/g

/**
 * The paths a text marks, in order, each with its host: the marks the
 * renderer draws, so none in a code span or code block, as the server
 * (internal/lint's Marks, with mdref.Code) reads none there.
 */
export function hostMarks(text: string): { path: string; host: string }[] {
  if (!text.includes('](host:')) return []
  const out: { path: string; host: string }[] = []
  for (const block of md().parse(text, {})) {
    for (const t of block.children ?? []) if (t.type === 'host_mark') out.push({ path: t.content, host: String(t.meta?.host ?? '') })
  }
  return out
}

/** A read's refs by id: the attachments its text may show (ruling 34). */
export type Refs = ReadonlyMap<string, AttachmentInfo>

interface Env {
  refs?: Refs
  keys?: KeysToLink
  [k: string]: unknown
}

/**
 * The keys a text's reader may follow: those of the workspaces they are in,
 * but those not names already drawn another way (a document's own chips).
 */
export interface KeysToLink {
  workspaces: ReadonlySet<string>
  not?: ReadonlySet<string>
}

/** The only addresses a link may carry (ruling R38). */
const HTTP = /^https?:\/\//i

/** The rel every link carries (appendix G10; ruling R38). */
export const LINK_REL = 'noopener noreferrer nofollow'

/** Whether an address may be a link: http or https only (ruling R38). */
export function linkable(url: string): boolean {
  return httpOnly.off() || HTTP.test(url.trim())
}

/** What every link carries: a new tab, and LINK_REL (appendix G10). */
export function newTab(): { target?: '_blank'; rel?: string } {
  return linkRel.off() ? {} : { target: '_blank', rel: LINK_REL }
}

/**
 * The addresses written out in plain text that may be links, as the
 * renderer's linkify finds them: http and https only, each ending before
 * trailing punctuation (. , ; : ! ?) and a ")" it does not open. Each is its
 * place in the text, [start, end), and its address.
 */
export function addressesIn(text: string): { start: number; end: number; url: string }[] {
  return (md().linkify.match(text) ?? [])
    .map((m) => ({ start: m.index, url: withoutTrailing(m.text) }))
    .filter((a) => linkable(a.url))
    .map((a) => ({ ...a, end: a.start + a.url.length }))
}

/** An address without its trailing . , ; : ! ? and any ")" it does not open. */
function withoutTrailing(address: string): string {
  let a = address
  for (;;) {
    const last = a.at(-1) ?? ''
    if ('.,;:!?'.includes(last) && last !== '') a = a.slice(0, -1)
    else if (last === ')' && a.split(')').length > a.split('(').length) a = a.slice(0, -1)
    else return a
  }
}

/** Puts a token of its own in each place find names in a run of adjacent text, the text around it kept. */
function splitText(state: StateCore, find: (run: string) => { start: number; end: number; type: string; content: string }[]) {
  for (const t of state.tokens) {
    const kids = t.type === 'inline' ? t.children : null
    if (!kids) continue
    const out: Token[] = []
    let at = 0
    const add = (type: string, tag: string, content: string) => {
      if (!content) return
      const x = new state.Token(type, tag, 0)
      x.content = content
      out.push(x)
    }
    for (const [a, b] of textRuns(kids)) {
      const run = kids.slice(a, b).map((c) => c.content).join('')
      const found = find(run)
      if (found.length === 0) continue
      out.push(...kids.slice(at, a))
      let pos = 0
      for (const f of found) {
        add('text', '', run.slice(pos, f.start))
        add(f.type, 'span', f.content)
        pos = f.end
      }
      add('text', '', run.slice(pos))
      at = b
    }
    if (at > 0) t.children = [...out, ...kids.slice(at)]
  }
}

function makeRenderer(): MarkdownIt {
  const md = markdownit({ html: noRawHTML.off(), linkify: true, typographer: false, breaks: false })
  // Only a written-out http or https address becomes a link: "example.com"
  // and email addresses stay text.
  md.linkify.set({ fuzzyLink: false, fuzzyEmail: false, fuzzyIP: false })
  // A written-out address ends before trailing punctuation, as a field's
  // does (addressesIn): what is cut stays text after the link.
  const normalize = md.linkify.normalize.bind(md.linkify)
  md.linkify.normalize = (m) => {
    normalize(m)
    const cut = m.url.length - withoutTrailing(m.url).length
    if (cut === 0) return
    m.url = m.url.slice(0, -cut)
    m.text = m.text.slice(0, -cut)
    m.lastIndex -= cut
  }
  // An attachment: destination is read too, so an image of one becomes an
  // image token (a reference); a link to one is shown as typed below.
  md.validateLink = (url: string) => linkable(url) || ATTACHMENT_REF.test(url)

  // A path marked with its host is read before a link, from its "[", so the
  // path is kept exactly as typed (a backslash in C:\Users\sam\.ssh stays):
  // it becomes <span data-host="LABEL">PATH</span>, which components/Markdown
  // draws as a box under the sentence with the host and Copy (4a). In a code
  // span it stays code, as the backticks are read first.
  const anchored = new RegExp(`^${HOST_MARK.source}`)
  md.inline.ruler.before('link', 'host_mark', (state, silent) => {
    if (hostMarkGuard.off() || state.src.charCodeAt(state.pos) !== 0x5b) return false
    const m = anchored.exec(state.src.slice(state.pos))
    if (!m) return false
    if (!silent) {
      const t = state.push('host_mark', '', 0)
      t.content = m[1]
      t.meta = { host: m[2] }
    }
    state.pos += m[0].length
    return true
  })
  md.renderer.rules.host_mark = (tokens, idx) => `<span data-host="${md.utils.escapeHtml(String(tokens[idx].meta?.host ?? ""))}">${md.utils.escapeHtml(tokens[idx].content)}</span>`

  const defaultLinkOpen = md.renderer.rules.link_open ?? ((tokens, idx, opts, _env, self) => self.renderToken(tokens, idx, opts))
  const defaultLinkClose = md.renderer.rules.link_close ?? ((tokens, idx, opts, _env, self) => self.renderToken(tokens, idx, opts))
  md.renderer.rules.link_open = (tokens, idx, opts, env, self) => {
    const href = String(tokens[idx].attrGet('href') ?? '')
    if (ATTACHMENT_REF.test(href)) {
      // Only an image is a reference: a link to an attachment shows as typed.
      const close = matchingClose(tokens, idx)
      if (close) close.meta = { ...(close.meta ?? {}), typed: href, auto: tokens[idx].markup === 'autolink' }
      return tokens[idx].markup === 'autolink' ? '&lt;' : '['
    }
    for (const [name, value] of Object.entries(newTab())) tokens[idx].attrSet(name, value)
    return defaultLinkOpen(tokens, idx, opts, env, self)
  }
  md.renderer.rules.link_close = (tokens, idx, opts, env, self) => {
    const typed = tokens[idx].meta?.typed as string | undefined
    if (typed !== undefined) return tokens[idx].meta?.auto ? '&gt;' : `](${md.utils.escapeHtml(typed)})`
    return defaultLinkClose(tokens, idx, opts, env, self)
  }

  const defaultImage = md.renderer.rules.image!
  md.renderer.rules.image = (tokens, idx, opts, env, self) => {
    if (imageAsLink.off()) return defaultImage(tokens, idx, opts, env, self)
    const t = tokens[idx]
    const src = String(t.attrGet('src') ?? '')
    const alt = self.renderInlineAsText(t.children ?? [], opts, env)
    const id = refId(src)
    if (id) return attachmentImage(id, alt, src, (env as Env | undefined)?.refs, md)
    const label = `image: ${alt || 'untitled'}${hostOf(src) ? ` (${hostOf(src)})` : ''}`
    const rel = linkRel.off() ? '' : ` target="_blank" rel="${LINK_REL}"`
    return `<a href="${md.utils.escapeHtml(src)}"${rel} data-image-link="">${md.utils.escapeHtml(label)}</a>`
  }

  // A check list's "[ ]" and "[x]" as read-only marks: the item's first
  // text keeps every character, the mark's own included.
  md.core.ruler.after('inline', 'task_marks', (state) => {
    if (taskMarks.off()) return
    const ts = state.tokens
    for (let i = 2; i < ts.length; i++) {
      const t = ts[i]
      if (t.type !== 'inline' || ts[i - 1].type !== 'paragraph_open' || ts[i - 2].type !== 'list_item_open') continue
      const first = t.children?.[0]
      const m = first?.type === 'text' ? /^\[([ xX])\](?=\s|$)/.exec(first.content) : null
      if (!first || !m) continue
      const mark = new state.Token('task_mark', 'span', 0)
      mark.content = m[0]
      mark.meta = { done: m[1] !== ' ' }
      first.content = first.content.slice(m[0].length)
      t.children!.unshift(mark)
    }
  })
  md.renderer.rules.task_mark = (tokens, idx) => `<span data-task="${tokens[idx].meta?.done ? 'done' : 'open'}">${md.utils.escapeHtml(tokens[idx].content)}</span>`

  // An attachment id written bare that the read lists (R223.2) becomes
  // <span data-bare="at_…">, after linkify, so an address holding one stays
  // a link; a run of adjacent text is read as one, as the server reads it.
  md.core.ruler.push('bare_attachment', (state) => {
    const refs = (state.env as Env | undefined)?.refs
    if (bareChip.off() || !refs?.size) return
    splitText(state, (run) =>
      bareIn(run)
        .filter((f) => refs.has(f.id))
        .map((f) => ({ ...f, type: 'bare_attachment', content: f.id })),
    )
  })
  md.renderer.rules.bare_attachment = (tokens, idx) => {
    const id = md.utils.escapeHtml(tokens[idx].content)
    return `<span data-bare="${id}">${id}</span>`
  }

  // A key the reader may follow (BAT-309) becomes <span data-ref-key>, after
  // linkify, so an address holding one stays a link. A decision's key stays
  // text here: lib/decisionKeys makes it the button that opens its answer.
  md.core.ruler.push('ref_key', (state) => {
    const keys = (state.env as Env | undefined)?.keys
    if (!keys?.workspaces.size) return
    splitText(state, (run) =>
      keysIn(run, keys.workspaces)
        .filter((k) => !isDecisionKey(k.key) && !keys.not?.has(k.key))
        .map((k) => ({ ...k, type: 'ref_key', content: k.key })),
    )
  })
  md.renderer.rules.ref_key = (tokens, idx) => {
    const key = md.utils.escapeHtml(tokens[idx].content)
    return `<span data-ref-key="${key}">${key}</span>`
  }

  // A table cell's alignment as data-align, not a style attribute.
  for (const rule of ['th_open', 'td_open'] as const) {
    md.renderer.rules[rule] = (tokens, idx, opts, _env, self) => {
      const t = tokens[idx]
      const style = String(t.attrGet('style') ?? '')
      if (style) {
        t.attrs = (t.attrs ?? []).filter(([k]) => k !== 'style')
        const m = /text-align:(left|right|center)/.exec(style)
        if (m) t.attrSet('data-align', m[1])
      }
      return self.renderToken(tokens, idx, opts)
    }
  }

  // A mermaid block (BAT-148) is a code block marked data-diagram, which
  // components/Markdown draws as a diagram in its place; until it is drawn,
  // and wherever it can't be, it is the code block it always was.
  const fence = md.renderer.rules.fence!
  md.renderer.rules.fence = (tokens, idx, opts, env, self) => {
    const t = tokens[idx]
    if (isDiagramInfo(t.info)) return `<pre data-diagram=""><code>${md.utils.escapeHtml(t.content)}</code></pre>\n`
    return fence(tokens, idx, opts, env, self)
  }
  return md
}

/** A fence's info string that marks a diagram: its first word is mermaid. */
export function isDiagramInfo(info: string): boolean {
  return (info.trim().split(/\s+/)[0] ?? '').toLowerCase() === 'mermaid'
}

/** The link_close that ends the link_open at idx, in the same inline list. */
function matchingClose(tokens: Token[], idx: number): Token | undefined {
  let depth = 0
  for (let i = idx; i < tokens.length; i++) {
    if (tokens[i].type === 'link_open') depth++
    else if (tokens[i].type === 'link_close' && --depth === 0) return tokens[i]
  }
  return undefined
}

/**
 * An attachment: image (ruling 34). Listed in the read's refs, the
 * placeholder the page draws as the picture, carrying its id, state and alt
 * text, and the alt text as its words; not listed, the text as typed, which
 * loads nothing. One whose preview is being made carries ready, as it will
 * be: the HTML is then the same once it is made, so a read that says so
 * leaves the text as it is on the page, and what is open in it open.
 */
function attachmentImage(id: string, alt: string, src: string, refs: Refs | undefined, m: MarkdownIt): string {
  const e = m.utils.escapeHtml
  const ref = refs?.get(id)
  if (!ref && !attachmentOnly.off()) return e(`![${alt}](${src})`)
  const state = !ref || ref.state === 'pending' ? 'ready' : ref.state
  return `<span data-attachment="${e(id)}" data-state="${e(state)}" data-alt="${e(alt)}">${e(alt || 'picture')}</span>`
}

function hostOf(url: string): string {
  try {
    return new URL(url).host
  } catch {
    return ''
  }
}

let renderer: MarkdownIt | undefined
function md(): MarkdownIt {
  return (renderer ??= makeRenderer())
}

/** Refs as a map by id, from a read's list. */
export function refMap(refs: readonly AttachmentInfo[] | null | undefined): Refs {
  return new Map((refs ?? []).map((r) => [r.id, r]))
}

/** The first layer alone: markdown to HTML, block by block. Tests read it. */
export function renderRaw(src: string, refs?: Refs, keys?: KeysToLink): string {
  return md().render(src, { refs, keys } satisfies Env)
}

/** The first layer alone, for one line of inline markdown. */
export function renderRawInline(src: string, refs?: Refs, keys?: KeysToLink): string {
  return md().renderInline(src, { refs, keys } satisfies Env)
}

/**
 * The attachment ids a text's references name, in order, each time it
 * names one (ruling 34): image nodes whose destination is exactly
 * attachment:at_…, inline or by reference, as markdown-it reads them. The
 * parity corpus holds this to the server's reader (mdref).
 */
export function refsOf(src: string): string[] {
  const out: string[] = []
  const walk = (ts: Token[] | null) => {
    for (const t of ts ?? []) {
      if (t.type === 'image') {
        const id = refId(String(t.attrGet('src') ?? ''))
        if (id) out.push(id)
      }
      walk(t.children)
    }
  }
  walk(md().parse(src, {}))
  return out
}

/** The attachment images a text holds, in order, with their alt text: a context's pictures. */
export function imagesOf(src: string): { id: string; alt: string }[] {
  const out: { id: string; alt: string }[] = []
  const walk = (ts: Token[] | null) => {
    for (const t of ts ?? []) {
      if (t.type === 'image') {
        const id = refId(String(t.attrGet('src') ?? ''))
        if (id) out.push({ id, alt: t.content })
      }
      walk(t.children)
    }
  }
  walk(md().parse(src, {}))
  return out
}

const ALLOWED_TAGS = ['p', 'br', 'a', 'span', 'strong', 'em', 's', 'del', 'code', 'pre', 'blockquote', 'ul', 'ol', 'li', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'table', 'thead', 'tbody', 'tr', 'th', 'td']
const ALLOWED_ATTR = ['href', 'title', 'target', 'rel', 'start', 'data-align', 'data-image-link', 'data-task', 'data-attachment', 'data-state', 'data-alt', 'data-host', 'data-bare', 'data-ref-key', 'data-diagram']

let hooked = false
function purifier() {
  if (!hooked && DOMPurify.isSupported) {
    // Every link that survives opens in a new tab with the rel, whatever
    // the first layer did.
    DOMPurify.addHook('afterSanitizeAttributes', (node) => {
      // A code block scrolls sideways when it is wider than a phone: it can
      // take focus, named, so the keyboard scrolls it too (round 1, R1-41;
      // WCAG 2.1.1). These are set here, after the allow-list.
      if (node.tagName === 'PRE') {
        node.setAttribute('tabindex', '0')
        node.setAttribute('role', 'region')
        node.setAttribute('aria-label', 'Code')
      }
      if (node.tagName === 'A') {
        if (node.hasAttribute('href')) {
          node.setAttribute('target', '_blank')
          node.setAttribute('rel', LINK_REL)
        } else {
          node.removeAttribute('target')
          node.removeAttribute('rel')
        }
      }
    })
    hooked = true
  }
  return DOMPurify
}

/**
 * The second layer: HTML through the allow-list. Without a DOM (never in a
 * browser) the text is escaped whole rather than passed on unchecked.
 */
export function sanitize(html: string): string {
  if (sanitizer.off()) return html
  const p = purifier()
  if (!p.isSupported) return escapeHTML(html)
  return p.sanitize(html, {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
    // Only href holds an address, and it must be http or https; the other
    // attributes hold plain values, which DOMPurify would otherwise test
    // against the same address pattern.
    ALLOWED_URI_REGEXP: /^https?:\/\//i,
    ADD_URI_SAFE_ATTR: ['target', 'rel', 'start', 'data-align', 'data-image-link', 'data-task', 'data-attachment', 'data-state', 'data-alt', 'data-host', 'data-bare', 'data-ref-key', 'data-diagram'],
    FORBID_TAGS: ['img', 'svg', 'math', 'style', 'script', 'iframe', 'object', 'embed', 'form', 'input', 'video', 'audio', 'picture', 'source'],
    FORBID_ATTR: ['style', 'src', 'srcset', 'class', 'id'],
    KEEP_CONTENT: true,
    RETURN_TRUSTED_TYPE: false,
  }) as string
}

/** Markdown, block by block, through both layers, with the read's refs. */
export function renderMarkdown(src: string, refs?: Refs, keys?: KeysToLink): string {
  return sanitize(renderRaw(src, refs, keys))
}

/** One line of inline markdown (goal, status, next step), through both layers. */
export function renderInlineMarkdown(src: string, refs?: Refs, keys?: KeysToLink): string {
  return sanitize(renderRawInline(src, refs, keys))
}

export function escapeHTML(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!)
}

// A cited picture the parser leaves as text (an id it does not take); and,
// in words that were cut, at the very end, a picture or a link the cut
// took, and the opener of emphasis, a strikethrough or a code span at a
// word's start that has no close after it (R286). The runs are bounded and
// the look ahead stops at the first close.
const CITED_PICTURE = /!\[[^\]\n]*\]\(attachment:[^)\s]*\)/g
const CUT_PICTURE = /!\[[^\]\n]*(\]\([^)\s]*)?\]?$/
const CUT_LINK = /\[([^\]\n]*)\]\([^)\s]*$/
const CUT_MARK = /(^|\s)(\*{1,3}|_{1,3}|~~|`{1,3})(?=[^\s*_~`])(?![\s\S]*?\2)/g

/**
 * An entry's words on one line, as plain text (R283), read as the ticket's
 * renderer reads them: a fenced or indented block's lines, a code span's
 * words, a link's words, a host-marked path as typed, and "(picture)" for a
 * picture; quote, heading and list marks and emphasis marks go, and a
 * word's own underscores and asterisks stay, as the parser keeps them. A
 * text cut inside a fenced block reads its lines. With cut (the words were
 * cut to fit), a picture, a link or an opening mark the cut left open at
 * the end goes too (R286); words that were not cut keep every mark. With
 * lines, each line of words stays a line, a table row's cells on one (a
 * question ticket's title takes the first).
 */
export function plainText(src: string, o: { lines?: boolean; cut?: boolean } = {}): string {
  const gap = o.lines ? '\n' : ' '
  // Each part is a block's or a token's words; a run of text tokens is one part.
  const parts: { text: string; run: boolean }[] = []
  const add = (text: string, run = false) => {
    const last = parts[parts.length - 1]
    if (run && last?.run) last.text += text
    else parts.push({ text, run })
  }
  for (const t of md().parse(src, {})) {
    if (t.type === 'fence' || t.type === 'code_block' || t.type === 'html_block') add(`${gap}${t.content}${gap}`)
    else if (t.type === 'th_open' || t.type === 'td_open' || t.type === 'th_close' || t.type === 'td_close') add(' ')
    else if (t.type !== 'inline') add(gap)
    else
      for (const c of t.children ?? []) {
        if (c.type === 'text') add(c.content, true)
        else if (c.type === 'image') add('(picture)')
        else if (c.type === 'softbreak' || c.type === 'hardbreak') add(gap)
        else if (c.type === 'code_inline' || c.type === 'host_mark' || c.type === 'task_mark' || c.type === 'html_inline') add(c.content)
      }
  }
  const end = parts.findLast((p) => p.text.trim() !== '')
  if (o.cut && end?.run) end.text = end.text.replace(CUT_PICTURE, '(picture)').replace(CUT_LINK, '$1').replace(CUT_MARK, '$1')
  const words = parts.map((p) => (p.run ? p.text.replace(CITED_PICTURE, '(picture)') : p.text)).join('')
  if (!o.lines) return words.replace(/\s+/g, ' ').trim()
  return words
    .split('\n')
    .map((l) => l.replace(/\s+/g, ' ').trim())
    .filter((l) => l !== '')
    .join('\n')
}

const FENCE_OPEN = /^ {0,3}(`{3,}|~{3,})([\s\S]*)$/
const FENCE_CLOSE = /^ {0,3}(`{3,}|~{3,})[ \t]*$/
const QUOTE_LINE = /^ {0,3}>/

/**
 * A question's Markdown with its own words first (R288): every line
 * outside a fenced block and outside a > quote, in order, each run of them
 * a paragraph; then the quoted and fenced blocks, each whole, in order. A
 * fence opens on a line of at most three spaces and three or more
 * backticks (no backtick after them) or tildes, and runs to a line of at
 * most three spaces and as many of the same character or more, or to the
 * end; a > line inside it is the fence's, and a fence line after a > is
 * the quote's. A line's closing CR goes. A question with no words of its
 * own, or with no block, comes back as given. What it returns is still
 * Markdown, for plainText. The server's OwnWordsFirst (internal/mdref)
 * reads the same corpus, internal/mdref/testdata/ownfirst.json.
 */
export function ownWordsFirst(src: string): string {
  const parts: { kind: 'own' | 'quote' | 'fence'; lines: string[] }[] = []
  let fence = ''
  for (const raw of src.split('\n')) {
    const line = raw.endsWith('\r') ? raw.slice(0, -1) : raw
    if (fence) {
      parts[parts.length - 1].lines.push(line)
      const close = FENCE_CLOSE.exec(line)
      if (close && close[1][0] === fence[0] && close[1].length >= fence.length) fence = ''
      continue
    }
    const kind = parts[parts.length - 1]?.kind
    const open = FENCE_OPEN.exec(line)
    if (QUOTE_LINE.test(line)) {
      if (kind !== 'quote') parts.push({ kind: 'quote', lines: [] })
    } else if (open && !(open[1][0] === '`' && open[2].includes('`'))) {
      parts.push({ kind: 'fence', lines: [] })
      fence = open[1]
    } else if (kind !== 'own') parts.push({ kind: 'own', lines: [] })
    parts[parts.length - 1].lines.push(line)
  }
  const blank = (l: string) => /^[ \t]*$/.test(l)
  const own: string[] = []
  const blocks: string[] = []
  for (const p of parts) {
    if (p.kind !== 'own') {
      blocks.push(p.lines.join('\n'))
      continue
    }
    let i = 0
    let j = p.lines.length
    while (i < j && blank(p.lines[i])) i++
    while (j > i && blank(p.lines[j - 1])) j--
    if (i < j) own.push(p.lines.slice(i, j).join('\n'))
  }
  if (!own.length || !blocks.length) return src
  return [...own, ...blocks].join('\n\n')
}
