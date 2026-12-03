// Where a link opens (R127 #6 and #9; decision-visuals.md, items 6 and 9),
// for the links of a decision's card and page, the context's markdown links
// and the evidence, and for every evidence link (R129). The host shown is always parsed from the address with
// the URL parser, never taken from the link's words or from the start of
// its text, so "127.0.0.1:8765@other.example" shows other.example, and a
// label cannot pass one place off as another. A host is never shortened.
//
//   loopback (127.x, ::1, localhost), and 0.0.0.0 and ::, which a browser
//   that opens them reaches on the computer itself: "only on the computer
//   that runs it"
//   a private range (10.x, 172.16-31.x, 192.168.x, fc00::/7), the
//   link-local ones (169.254.x, fe80::/10), the shared range that mesh
//   networks use (100.64-127.x), and a name no public server answers: one
//   label ("devbox"), or a name under .local, .internal, .lan or
//   .home.arpa: "only on its local network"
//   any other host: the host alone
import { guard } from './guard'

const sayWhere = guard('ui_link_where', 'a link on a decision or an evidence link says nothing of where it opens: a loopback or private host reads as any other, so a link that opens only on one computer or one network looks like a public page')

export type WhereKind = 'loopback' | 'local' | 'public'

export interface Where {
  /** The host and its port, as the URL parser gives them ("127.0.0.1:8765", "[::1]:8080"). */
  host: string
  kind: WhereKind
  /** Where it opens in words, empty for a public host. */
  note: string
}

export const WHERE_NOTES: Record<WhereKind, string> = {
  loopback: 'only on the computer that runs it',
  local: 'only on its local network',
  public: '',
}

/** Where an http or https address opens; undefined for anything else. */
export function whereOpens(href: string): Where | undefined {
  let u: URL
  try {
    u = new URL(href)
  } catch {
    return undefined
  }
  if (u.protocol !== 'http:' && u.protocol !== 'https:') return undefined
  const kind = sayWhere.off() ? 'public' : kindOf(u.hostname)
  return { host: u.host, kind, note: WHERE_NOTES[kind] }
}

/** Names under these suffixes are answered only on a local network: mDNS's .local, and the ones kept for private use. */
const LOCAL_SUFFIXES = ['local', 'internal', 'lan', 'home.arpa']

/** The kind of a host name as the URL parser gives it (an IPv6 address in brackets). */
export function kindOf(hostname: string): WhereKind {
  const h = hostname.toLowerCase().replace(/^\[|\]$/g, '').replace(/\.$/, '')
  if (h === 'localhost' || h.endsWith('.localhost')) return 'loopback'
  const v4 = ipv4(h) ?? mappedV4(h)
  if (v4) {
    const [a, b] = v4
    if (a === 127 || v4.every((x) => x === 0)) return 'loopback'
    if (a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254) || (a === 100 && b >= 64 && b <= 127)) return 'local'
    return 'public'
  }
  if (h.includes(':')) {
    const words = ipv6(h)
    if (!words) return 'public'
    // ::1, and :: (unspecified), which a browser opens on the computer itself.
    if (words.slice(0, 7).every((w) => w === 0) && words[7] <= 1) return 'loopback'
    // fc00::/7 (unique local) and fe80::/10 (link-local).
    if ((words[0] & 0xfe00) === 0xfc00 || (words[0] & 0xffc0) === 0xfe80) return 'local'
    return 'public'
  }
  if (!h.includes('.') || LOCAL_SUFFIXES.some((x) => h === x || h.endsWith(`.${x}`))) return 'local'
  return 'public'
}

function ipv4(h: string): number[] | undefined {
  const m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(h)
  if (!m) return undefined
  const n = m.slice(1).map(Number)
  return n.every((x) => x <= 255) ? n : undefined
}

/** An IPv4 address written inside IPv6 (::ffff:7f00:1, as the parser writes ::ffff:127.0.0.1). */
function mappedV4(h: string): number[] | undefined {
  const words = h.includes(':') ? ipv6(h) : undefined
  if (!words || !words.slice(0, 5).every((w) => w === 0) || words[5] !== 0xffff) return undefined
  return [words[6] >> 8, words[6] & 0xff, words[7] >> 8, words[7] & 0xff]
}

/** An IPv6 address as eight 16-bit words, or undefined. */
function ipv6(h: string): number[] | undefined {
  let s = h
  // A trailing dotted IPv4 part becomes two words.
  const tail = /^(.*:)(\d{1,3}(?:\.\d{1,3}){3})$/.exec(s)
  if (tail) {
    const v4 = ipv4(tail[2])
    if (!v4) return undefined
    s = `${tail[1]}${((v4[0] << 8) | v4[1]).toString(16)}:${((v4[2] << 8) | v4[3]).toString(16)}`
  }
  const halves = s.split('::')
  if (halves.length > 2) return undefined
  const part = (x: string) => (x ? x.split(':') : [])
  const head = part(halves[0])
  const rest = halves.length === 2 ? part(halves[1]) : []
  const fill = halves.length === 2 ? 8 - head.length - rest.length : 0
  if (fill < 0 || (halves.length === 1 && head.length !== 8)) return undefined
  const all = [...head, ...Array<string>(fill).fill('0'), ...rest]
  if (all.length !== 8 || !all.every((w) => /^[0-9a-f]{1,4}$/.test(w))) return undefined
  return all.map((w) => parseInt(w, 16))
}

/**
 * What a link's name adds after its words: where it opens and that it
 * opens in a new tab. " (on docs.example.com; opens in a new tab)", or,
 * when the words already show the host (a bare address, evidence), only
 * where it opens: " (only on its local network; opens in a new tab)".
 */
export function whereName(w: Where | undefined, hostShown = false): string {
  if (!w) return ' (opens in a new tab)'
  const parts = [hostShown ? '' : `on ${w.host}`, w.note].filter(Boolean)
  return ` (${parts.length ? `${parts.join(', ')}; ` : ''}opens in a new tab)`
}

/** Evidence's kinds in words (the API's url_kind). */
const KIND_WORDS: Record<string, string> = {
  pull_request: 'Pull request',
  commit: 'Commit',
  branch: 'Branch',
  build: 'Build',
  ci_run: 'CI run',
}

/** An evidence kind in words: "pull_request" is "Pull request". */
export function kindWords(kind: string | undefined): string {
  if (!kind) return ''
  return KIND_WORDS[kind] ?? kind.charAt(0).toUpperCase() + kind.slice(1).replace(/_/g, ' ')
}

/**
 * The end of an address's path, as evidence shows it (R127 #9): its last
 * part, "…/gift-card-layouts", or its last two when the last is a number or
 * a short id ("…/pull/48"); the whole path when it has no more parts than
 * that; nothing for the root. The query and the fragment are left out.
 */
export function pathEnd(href: string): string {
  let u: URL
  try {
    u = new URL(href)
  } catch {
    return ''
  }
  const parts = u.pathname.split('/').filter(Boolean).map(decodePart)
  if (parts.length === 0) return ''
  const last = parts[parts.length - 1]
  const take = parts.length > 1 && (/^\d+$/.test(last) || last.length <= 3) ? 2 : 1
  const end = parts.slice(-take).join('/')
  return parts.length > take ? `…/${end}` : `/${end}`
}

function decodePart(p: string): string {
  try {
    return decodeURIComponent(p)
  } catch {
    return p
  }
}

/** Evidence's address in place of the raw one: "git.example.com › …/gift-card-layouts". */
export function evidenceWhere(href: string): string {
  const w = whereOpens(href)
  if (!w) return href
  const end = pathEnd(href)
  return end ? `${w.host} › ${end}` : w.host
}

/** The ↗ a link on a decision draws after its words, hidden from screen readers. */
const OPEN_ICON = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false" data-link-open=""><path d="M9 2.5h4.5V7M13.5 2.5L7.5 8.5"/><path d="M11.5 9.5v3a1 1 0 0 1-1 1h-7a1 1 0 0 1-1-1v-7a1 1 0 0 1 1-1h3"/></svg>'

/**
 * Rendered markdown's links, each saying where it opens, as the overview's
 * "Rendered markdown, in a decision's context" draws them: the ↗ and, for
 * screen readers, where it opens and that it opens in a new tab, inside the
 * link; after it the host parsed from its address (data-link-host), then
 * where that host opens (data-link-where), both for the eye only. A bare
 * address shows its host in its own words, so only where it opens follows.
 * An image's link names its host once, after it. Run on HTML that has been
 * through the allow-list: what it adds is built here, the host as text.
 */
export function annotateLinks(html: string): string {
  if (typeof document === 'undefined' || !html.includes('<a')) return html
  const t = document.createElement('template')
  t.innerHTML = html
  for (const a of t.content.querySelectorAll<HTMLAnchorElement>('a[href]')) {
    const href = a.getAttribute('href') ?? ''
    const w = whereOpens(href)
    if (!w) continue
    const words = (a.textContent ?? '').trim()
    const image = a.hasAttribute('data-image-link')
    // The image's own "(host)" goes: the host follows it once, as for any link.
    if (image) {
      const suffix = ` (${w.host})`
      const last = a.lastChild
      if (last && last.nodeType === Node.TEXT_NODE && (last.textContent ?? '').endsWith(suffix)) last.textContent = (last.textContent ?? '').slice(0, -suffix.length)
    }
    const bare = !image && (words === href || words === href.replace(/\/$/, ''))
    a.insertAdjacentHTML('beforeend', OPEN_ICON)
    const sr = document.createElement('span')
    sr.className = 'sr-only'
    sr.textContent = whereName(w, bare)
    a.append(sr)
    const after: HTMLElement[] = []
    if (!bare) {
      const host = document.createElement('span')
      host.setAttribute('data-link-host', '')
      host.setAttribute('aria-hidden', 'true')
      host.textContent = w.host
      after.push(host)
    }
    if (w.note) {
      const note = document.createElement('span')
      note.setAttribute('data-link-where', '')
      note.setAttribute('aria-hidden', 'true')
      note.textContent = w.note
      after.push(note)
    }
    a.after(...after)
  }
  return t.innerHTML
}
