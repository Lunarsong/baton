// Markdown on the page (slice 2a plan, section 6): lib/markdown's two
// layers, then into the DOM. The render's own time is on the element as
// data-render-ms, and the length of the text it rendered as
// data-source-length, which the browser test of a 16 KB pathological body
// reads.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type HTMLAttributes, type MouseEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Check, Copy, FullScreen, Host } from '../icons'
import { isFileRef, pictureOf, pixelsText, type AttachmentInfo } from '../lib/attachments'
import { Button } from '../ui/Button'
import { cx } from '../lib/cx'
import { Link } from 'react-router'
import { useMembers } from '../api/queries'
import { linkDecisionKeys } from '../lib/decisionKeys'
import { insideControl, useReaderWorkspaces } from '../lib/keyRefs'
import { nameSlots, type NameSlot } from '../lib/docNames'
import { holdPlace } from '../lib/holdPlace'
import { refMap, renderInlineMarkdown, renderMarkdown, type Refs } from '../lib/markdown'
import { memberHref, mentionName, mentionSlots, type MentionSlot } from '../lib/mentions'
import type { PageRef } from '../lib/interactivePages'
import { pictureNow, useWaiting } from '../lib/previews'
import { annotateLinks } from '../lib/where'
import { ImageViewer } from '../ui/ImageViewer'
import pic from '../ui/Picture.module.css'
import { offWords, type Picture } from '../ui/Thumbnail'
import { AttachmentRef } from './AttachmentRef'
import { DecisionPeek, type Peek } from './DecisionPeek'
import { Diagram } from './Diagram'
import { KeyLink } from './KeyText'
import { PageCard } from './PageCard'
import s from './Markdown.module.css'

export interface MarkdownProps extends Omit<HTMLAttributes<HTMLElement>, 'children' | 'dangerouslySetInnerHTML'> {
  text: string
  /** One line of inline markdown (goal, status, next step), without blocks. */
  inline?: boolean
  /**
   * Every block on the body's 22-pixel line, headings at the text's size, so
   * a clamp of n lines ends on a line boundary (round 1, R1-18): the ticket's
   * clamped description.
   */
  compact?: boolean
  /**
   * The heading level a markdown "#" becomes (default 3), so a person's
   * headings sit under the page's own sections in the outline: 3 in the
   * ticket's summary, History and a decision's context, 4 in an entry
   * (round 2, R2-27). The words are unchanged; only the element is.
   */
  headingBase?: number
  /**
   * Where the text is shown ("Description", "History, change 12"), to name
   * its code blocks, so the same block shown twice on one page is not two
   * regions of one name (round 3, R3-52).
   */
  place?: string
  /**
   * Each link says where it opens (R127 #6): a decision's context. The ↗
   * and the host parsed from its address follow its words, then where that
   * host opens, and its name says so and that it opens in a new tab
   * (lib/where's annotateLinks). Links in a ticket's text are as they are.
   */
  where?: boolean
  /**
   * The read's refs (slice 4, ruling 34): the attachments the text may
   * show. An attachment: image whose id they list is drawn as its
   * thumbnail from Baton's own origin, at most 400 pixels wide, opening the
   * viewer; one they do not list shows as typed and loads nothing.
   */
  refs?: readonly AttachmentInfo[] | null
  /**
   * Each picture as a one-line chip in the line it takes (C4): the ticket's
   * clamped description, a decision's context.
   */
  pictureChips?: boolean
  /**
   * Opens a picture in the host's viewer (a decision's, which steps
   * through all its pictures): its Full screen, once it is open in place,
   * or its click in compact or inline text. Without it the text opens its
   * own viewer over its own pictures.
   */
  onPicture?: (id: string) => void
  /** The text's owner, for its viewer: "PA-9" names the set and Back. */
  pictureSet?: string
  /**
   * Where a page the text cites is opened from, for the page viewer's
   * eyebrow ("Step 1’s details"); else the text's place, else "The text".
   */
  pagesFrom?: string
  /**
   * The workspace whose members the text may mention (BAT-67): each
   * @handle naming one shows as the member's name, linking to them on
   * Team (lib/mentions). Without it, or for a handle naming no member, the
   * text is as typed.
   */
  mentions?: string
  /**
   * Names the text makes, each drawn in its place by chip (a design
   * document's tickets and arcs with their state, lib/docNames). Keep it
   * stable between renders: a new value finds the names again.
   */
  names?: NameChips
}

/** The names to find in the text, and how each is drawn. */
export interface NameChips {
  names: readonly string[]
  chip: (name: string) => ReactNode
}

function el<K extends keyof HTMLElementTagNameMap>(tag: K, cls?: string, attrs: Record<string, string> = {}): HTMLElementTagNameMap[K] {
  const e = document.createElement(tag)
  if (cls) e.className = cls
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v)
  return e
}

/** What each picture's node was drawn from, so one that would be the same stays. */
const drawnFrom = new WeakMap<HTMLElement, string>()

/**
 * Draws each placeholder the renderer left for a listed attachment as its
 * picture: the image's address is built from the refs (its ticket and id),
 * never read from the text. One whose preview was being made when the text
 * was read is drawn as it is now (lib/previews). A picture drawn before
 * that would be drawn the same is left as it is, with the focus and what is
 * open of it. Returns the pictures in the text's order.
 */
export function drawPictures(root: HTMLElement, refs: Refs, chips: boolean): Picture[] {
  const out: Picture[] = []
  // A placeholder, or a picture drawn before (it keeps the placeholder's
  // data), so drawing again in the other mode replaces it.
  root.querySelectorAll<HTMLElement>('[data-attachment]').forEach((ph, i) => {
    const ref = refs.get(ph.dataset.attachment ?? '')
    // A bare id's chip (bareSlots) is React's, never redrawn here; a page
    // is its card's (pageSlots), never a picture.
    if (!ref || ph.closest('[data-bare]') || ref.kind === 'page' || isFileRef(ref)) return
    const alt = ph.dataset.alt ?? ''
    const p = pictureNow(pictureOf(ref, alt, `${ref.id}#${i}`))
    out.push(p)
    const from = JSON.stringify([out.length - 1, chips, p])
    if (drawnFrom.get(ph) === from) return
    let node: HTMLElement
    if (p.src) {
      node = el('button', chips ? pic.chip : s.mdImg, { type: 'button', 'data-picture': ref.id, 'data-index': String(out.length - 1), 'aria-label': `Open the picture: ${alt || 'untitled'}`, ...(chips && alt ? { title: alt } : {}) })
      const fr = el('span', pic.fr)
      const img = el('img', undefined, { src: p.src, alt: '', loading: 'lazy', decoding: 'async', draggable: 'false' })
      if (!chips && p.srcSet) img.setAttribute('srcset', p.srcSet)
      if (!chips && ref.width && ref.height) {
        img.setAttribute('width', String(ref.width))
        img.setAttribute('height', String(ref.height))
      }
      fr.append(img)
      node.append(fr)
      if (chips) node.append(Object.assign(el('span', pic.t), { textContent: alt || 'Picture' }))
    } else {
      const words = p.state === 'redacted' ? `Redacted${p.redacted ? ` ${p.redacted}` : ''}` : offWords(p).title
      if (p.state === 'no_preview' && p.href) {
        node = el('a', chips ? pic.chip : s.mdOff, { href: p.href, target: '_blank', rel: 'noopener', 'data-state': p.state })
      } else node = el('span', chips ? `${pic.chip} ${pic.chipOff}` : s.mdOff, { role: 'img', 'data-state': p.state })
      node.setAttribute('aria-label', `${alt || 'A picture'}: ${words}`)
      // A chip cuts its words at the line's end, its hover text whole.
      if (chips) {
        node.title = `${alt || 'Picture'}: ${words}`
        node.append(Object.assign(el('span', pic.t), { textContent: node.title }))
      } else node.textContent = `${alt || 'Picture'}: ${words}`
    }
    node.dataset.attachment = ref.id
    node.dataset.alt = alt
    drawnFrom.set(node, from)
    // A picture drawn before was on the page: what is read below it stays put.
    if (drawnFrom.has(ph)) holdPlace(ph, () => ph.replaceWith(node))
    else ph.replaceWith(node)
  })
  return out
}

/**
 * A picture opened in place (R473): a slot for it after the block its chip
 * is in (after the slots of pictures opened before it there), or, for a
 * thumbnail, right after the thumbnail, which it stands in for.
 */
function inPlaceSlot(root: HTMLElement, shot: HTMLElement, chip: boolean): HTMLElement {
  const slot = el('div', pic.slot, { 'data-in-place': '' })
  if (!chip) {
    shot.after(slot)
    return slot
  }
  const cell = shot.closest('li, td, th')
  if (cell && root.contains(cell)) {
    cell.append(slot)
    return slot
  }
  let block: Element = shot
  while (block.parentElement && block.parentElement !== root) block = block.parentElement
  while (block.nextElementSibling?.hasAttribute('data-in-place')) block = block.nextElementSibling
  block.after(slot)
  return slot
}

/** Marks a picture's chip or thumbnail open in place, or folded; an open thumbnail hides behind its picture. */
function markOpen(shot: HTMLElement, open: boolean) {
  shot.setAttribute('aria-expanded', String(open))
  shot.classList.toggle(pic.opened, open)
  if (!shot.classList.contains(pic.chip)) shot.hidden = open
}

/**
 * A picture open in place: at the column's width, a tall one cut at its
 * top with Show all of it; Full screen opens the viewer, and Close or a
 * click on the picture folds it back.
 */
function InPlace({ p, focus, onFold, onFull }: { p: Picture; focus: boolean; onFold: () => void; onFull: () => void }) {
  const crop = useRef<HTMLDivElement>(null)
  const closeRef = useRef<HTMLButtonElement>(null)
  const [tall, setTall] = useState(false)
  const [all, setAll] = useState(false)
  // Measured while cut: when it opens, when it loads, when Show its top cuts
  // it again, and whenever the crop's size changes, as when the column widens.
  const measure = useCallback(() => {
    const c = crop.current
    const img = c?.querySelector('img')
    if (c && img && !all) setTall(img.offsetHeight > c.clientHeight + 1)
  }, [all])
  useLayoutEffect(() => {
    measure()
    const c = crop.current
    if (!c || typeof ResizeObserver === 'undefined') return
    const watch = new ResizeObserver(measure)
    watch.observe(c)
    return () => watch.disconnect()
  }, [measure])
  // Nothing scrolls: the picture opens under the line just pressed.
  useEffect(() => {
    if (focus) closeRef.current?.focus({ preventScroll: true })
  }, [focus])
  const size = pixelsText(p.width, p.height)
  return (
    <figure className={pic.fig} data-testid="picture-in-place">
      <div ref={crop} className={cx(pic.crop, !all && pic.cut, tall && !all && pic.fade)}>
        <img src={p.href ?? p.src} alt={p.alt || ''} width={p.width} height={p.height} decoding="async" onLoad={measure} onClick={onFold} data-testid="picture-in-place-image" />
      </div>
      <figcaption>
        <b>{p.alt || 'Picture'}</b>
        {size && <span>{size}</span>}
        {(tall || all) && (
          <button type="button" className={pic.bt} aria-expanded={all} onClick={() => setAll((v) => !v)} data-testid="picture-show-all">
            {all ? 'Show its top ▴' : 'Show all of it ▾'}
          </button>
        )}
        {/* Focused first, so the viewer comes back to it in every browser. */}
        <button
          type="button"
          className={cx(pic.bt, pic.full)}
          onClick={(e) => {
            e.currentTarget.focus()
            onFull()
          }}
          data-testid="picture-full-screen"
        >
          <FullScreen size={14} />
          Full screen
        </button>
        <button ref={closeRef} type="button" className={pic.bt} aria-label={`Close the picture: ${p.alt || 'untitled'}`} onClick={onFold} data-testid="picture-fold">
          Close ▴
        </button>
      </figcaption>
    </figure>
  )
}

/** A page the text cites, drawn in its slot as its card. */
interface PageSlot {
  slot: HTMLElement
  page: PageRef
}

/**
 * Each placeholder the renderer left for a listed attachment of the kind
 * page (R400) becomes an empty slot in its place, which PageCard fills: the
 * page's still and title, opening it in the viewer, built from the refs,
 * never from the text. A slot made earlier is kept.
 */
export function pageSlots(root: HTMLElement, refs: Refs): PageSlot[] {
  const out: PageSlot[] = []
  root.querySelectorAll<HTMLElement>('[data-attachment], [data-page-slot]').forEach((ph) => {
    const id = ph.dataset.pageSlot ?? ph.dataset.attachment ?? ''
    const ref = refs.get(id)
    if (!ref || ref.kind !== 'page' || ph.closest('[data-bare]')) return
    let slot = ph
    if (ph.dataset.pageSlot === undefined) {
      slot = el('span', undefined, { 'data-page-slot': id })
      ph.replaceWith(slot)
    }
    out.push({ slot, page: ref })
  })
  return out
}

/** An attachment id written bare, drawn in its slot as its chip. */
interface BareChip {
  slot: HTMLElement
  id: string
  /** A cited file's own words for it. */
  words?: string
}

/**
 * Each attachment id written bare that the read lists (lib/markdown's
 * <span data-bare="at_…">, R223.2) becomes an empty slot in its place,
 * which AttachmentRef fills: a picture's thumbnail and name, opening the
 * viewer, or a file's name. So does a file cited as a picture is,
 * `![Rollout plan](attachment:at_…)`, by those words (BAT-312). A slot made
 * earlier is kept.
 */
const slotBares = new WeakMap<HTMLElement, BareChip>()
export function bareSlots(root: HTMLElement, refs?: Refs): BareChip[] {
  const out: BareChip[] = []
  root.querySelectorAll<HTMLElement>('span[data-bare], span[data-attachment]').forEach((ph) => {
    // A chip's own parts, drawn in its slot.
    if (ph.parentElement?.closest('[data-bare]')) return
    const made = slotBares.get(ph)
    if (made) {
      out.push(made)
      return
    }
    const cited = ph.dataset.bare === undefined
    if (cited && !isFileRef(refs?.get(ph.dataset.attachment ?? ''))) return
    const id = ph.dataset.bare ?? ph.dataset.attachment ?? ''
    const slot = el('span', s.bare, { 'data-testid': 'bare-attachment', 'data-bare': id })
    const b = { slot, id, words: cited ? ph.dataset.alt : undefined }
    slotBares.set(slot, b)
    out.push(b)
    ph.replaceWith(slot)
  })
  return out
}

/** A key's slot, where its link is drawn. */
interface KeySlot {
  slot: HTMLElement
  key: string
}

/**
 * Each key the reader may follow (lib/markdown's <span data-ref-key>,
 * BAT-309) becomes an empty slot in its place, which KeyLink fills. In a
 * text that is itself inside a link or a control, the key stays its words.
 * A slot made earlier is kept.
 */
const slotKeys = new WeakMap<HTMLElement, KeySlot>()
export function keySlots(root: HTMLElement): KeySlot[] {
  if (insideControl(root)) return []
  return [...root.querySelectorAll<HTMLElement>('span[data-ref-key]')].map((slot) => {
    const made = slotKeys.get(slot)
    if (made) return made
    const k = { slot, key: slot.dataset.refKey ?? '' }
    slot.textContent = ''
    slotKeys.set(slot, k)
    return k
  })
}

/** A path marked with its host, drawn in its slot. */
interface HostPath {
  slot: HTMLElement
  path: string
  host: string
}

/** A mermaid block's slot and its text. */
interface DiagramSlot {
  slot: HTMLElement
  source: string
}

/**
 * Each mermaid block (lib/markdown's <pre data-diagram="">) becomes an empty
 * slot in its place, which Diagram fills (BAT-148). The slot keeps the
 * mark, so a slot made earlier is found again and kept with its text.
 */
const slotDiagrams = new WeakMap<HTMLElement, DiagramSlot>()
export function diagramSlots(root: HTMLElement): DiagramSlot[] {
  const out: DiagramSlot[] = []
  root.querySelectorAll<HTMLElement>('[data-diagram]').forEach((ph) => {
    const made = slotDiagrams.get(ph)
    if (made) {
      out.push(made)
      return
    }
    if (ph.tagName !== 'PRE') return
    const slot = el('div', s.diagram, { 'data-testid': 'diagram', 'data-diagram': '' })
    const d = { slot, source: ph.textContent ?? '' }
    slotDiagrams.set(slot, d)
    out.push(d)
    ph.replaceWith(slot)
  })
  return out
}

/**
 * Each path the text marks with its host (lib/markdown's
 * <span data-host="LABEL">PATH</span>) becomes an empty slot in its place,
 * which HostPathBox fills: a box under the sentence (4a, R209). A slot
 * made earlier is kept with its path, so running it twice is harmless.
 */
const slotPaths = new WeakMap<HTMLElement, HostPath>()
export function hostPathSlots(root: HTMLElement): HostPath[] {
  const out: HostPath[] = []
  root.querySelectorAll<HTMLElement>('span[data-host]').forEach((ph) => {
    const made = slotPaths.get(ph)
    if (made) {
      out.push(made)
      return
    }
    const slot = el('span', s.hostPath, { 'data-testid': 'host-path', 'data-host': ph.dataset.host ?? '' })
    const h = { slot, path: ph.textContent ?? '', host: ph.dataset.host ?? '' }
    slotPaths.set(slot, h)
    out.push(h)
    ph.replaceWith(slot)
  })
  return out
}

/** A marked path: the path in monospace, "on LABEL", and Copy. */
function HostPathBox({ path, host }: { path: string; host: string }) {
  const [copied, setCopied] = useState(false)
  async function copy(e: MouseEvent) {
    e.stopPropagation()
    try {
      await navigator.clipboard.writeText(path)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // Clipboard access can be refused; the path stays selectable.
    }
  }
  return (
    <>
      <span className={s.hostText}>
        <code className={s.hostCode}>{path}</code>
        <span className={s.hostOn}>
          <Host size={12} /> on <strong>{host}</strong>
        </span>
      </span>
      <Button size="sm" icon={copied ? <Check size={14} /> : <Copy size={14} />} onClick={(e) => void copy(e)} aria-label={`Copy ${path}`}>
        {copied ? 'Copied' : 'Copy'}
      </Button>
    </>
  )
}

/**
 * A rendered text's headings moved so its highest one is base, the rest
 * keeping their steps below it, or, compact, drawn as a strong paragraph
 * (they are shown at the text's size there). A description that starts at
 * "##" under History's h2 is then an h3, never an h4 with a gap above it
 * (round 3, R3-51). Each heading keeps its level in the text as
 * data-level, which sets its type role whatever element it becomes (the
 * overview's rendered markdown: "#" and "##" a section's title, deeper a
 * sub-heading). The HTML has been through the allow-list, which keeps no
 * attribute on a heading, so the tags are exactly <hN> and </hN>.
 */
export function shiftHeadings(html: string, base: number, compact?: boolean): string {
  if (compact) return html.replace(/<h[1-6]>/g, '<p><strong>').replace(/<\/h[1-6]>/g, '</strong></p>')
  const levels = [...html.matchAll(/<h([1-6])>/g)].map((m) => Number(m[1]))
  if (levels.length === 0) return html
  const shift = base - Math.min(...levels)
  const to = (n: string) => Math.max(1, Math.min(6, Number(n) + shift))
  return html.replace(/<h([1-6])>/g, (_, n: string) => `<h${to(n)} data-level="${n}">`).replace(/<\/h([1-6])>/g, (_, n: string) => `</h${to(n)}>`)
}

export function Markdown({ text, inline, compact, headingBase = 3, place, where, refs, pictureChips, onPicture, pictureSet, pagesFrom, mentions, names: nameChips, className, ...rest }: MarkdownProps) {
  const map = useMemo(() => refMap(refs), [refs])
  // The keys the reader may follow, but those a document draws as its chips.
  const workspaces = useReaderWorkspaces()
  const chipped = nameChips?.names
  const keys = useMemo(() => workspaces && { workspaces, not: chipped && new Set(chipped) }, [workspaces, chipped])
  const { html, ms } = useMemo(() => {
    const t = performance.now()
    const rendered = inline ? renderInlineMarkdown(text, map, keys) : shiftHeadings(renderMarkdown(text, map, keys), headingBase, compact)
    const html = where ? annotateLinks(rendered) : rendered
    return { html, ms: performance.now() - t }
  }, [text, inline, headingBase, compact, where, map, keys])
  const ref = useRef<HTMLElement>(null)
  const [peek, setPeek] = useState<Peek>()
  const [pictures, setPictures] = useState<Picture[]>([])
  const [viewing, setViewing] = useState<number>()
  // A picture opens in place in block text that is not cut short (R473);
  // in compact or inline text its click opens the viewer.
  const inPlace = !inline && !compact
  const [opened, setOpened] = useState<{ i: number; slot: HTMLElement; focus: boolean }[]>([])
  const openedRef = useRef(opened)
  openedRef.current = opened
  // New text, or text cut short: its slots are gone, so nothing is open
  // (before the pictures are drawn and marked).
  useLayoutEffect(() => {
    for (const o of openedRef.current) o.slot.remove()
    openedRef.current = []
    setOpened([])
  }, [html, inPlace])
  // The pictures the refs list, drawn in the placeholders' places; those
  // open in place stay marked open. One whose preview is being made is
  // drawn again once it is (made changes then), and no other with it.
  const made = useWaiting(pictures)
  useLayoutEffect(() => {
    const root = ref.current
    if (!root) return
    setPictures(drawPictures(root, map, !!pictureChips || !!inline))
    if (!inPlace) return
    root.querySelectorAll<HTMLElement>('button[data-picture][data-index]').forEach((b) => markOpen(b, openedRef.current.some((o) => o.i === Number(b.dataset.index))))
  }, [html, map, pictureChips, inline, inPlace, made])
  const fold = (i: number) => {
    const o = openedRef.current.find((x) => x.i === i)
    if (!o) return
    setOpened((all) => all.filter((x) => x.i !== i))
    o.slot.remove()
    const shot = ref.current?.querySelector<HTMLElement>(`button[data-picture][data-index="${i}"]`)
    if (shot) {
      markOpen(shot, false)
      shot.focus({ preventScroll: true })
    }
  }
  const full = (i: number) => {
    const id = pictures[i]?.id
    if (onPicture && id) onPicture(id)
    else setViewing(i)
  }
  // The pages the refs list, each as its card in its place (R400).
  const [pageCards, setPageCards] = useState<PageSlot[]>([])
  useLayoutEffect(() => {
    const root = ref.current
    if (root) setPageCards(pageSlots(root, map))
  }, [html, map])
  // Each path marked with its host, in a box in its place (4a, R209).
  const [hostPaths, setHostPaths] = useState<HostPath[]>([])
  useLayoutEffect(() => {
    const root = ref.current
    if (root) setHostPaths(hostPathSlots(root))
  }, [html])
  // Each attachment id written bare that the refs list, as its chip (R223.2).
  const [bares, setBares] = useState<BareChip[]>([])
  useLayoutEffect(() => {
    const root = ref.current
    if (root) setBares(bareSlots(root, map))
  }, [html, map])
  // Each key of a workspace the reader is in, as a link to its page (BAT-309).
  const [refKeys, setRefKeys] = useState<KeySlot[]>([])
  useLayoutEffect(() => {
    const root = ref.current
    if (root) setRefKeys(keySlots(root))
  }, [html])
  // Each mermaid block, drawn as a diagram in its place (BAT-148); before
  // the code blocks are named, so its placeholder is not counted as one.
  const [diagrams, setDiagrams] = useState<DiagramSlot[]>([])
  useLayoutEffect(() => {
    const root = ref.current
    if (root) setDiagrams(diagramSlots(root))
  }, [html])
  // Each @handle naming a member, whatever its capitals (R417), as the
  // member's name linking to them, or the handle as typed for a member
  // whose name is their handle (BAT-67).
  const members = useMembers(mentions && text.includes('@') ? mentions : undefined)
  const names = useMemo(() => new Map((members.data?.members ?? []).map((m) => [m.handle, m.display_name])), [members.data])
  const [named, setNamed] = useState<MentionSlot[]>([])
  useLayoutEffect(() => {
    const root = ref.current
    if (root) setNamed(mentionSlots(root, new Set(names.keys())))
  }, [html, names])
  // Slice 2b (appendix C4): each decision key in the text opens its answer in place.
  // Each code block is named by its place and first line, so a text with
  // several is not several landmarks named "Code" (round 2, R2-27). Only a
  // block that scrolls sideways is a focusable region, so the keyboard can
  // scroll it (R1-41); one that fits is neither a Tab stop nor a landmark
  // (round 3, R3-52). Measured again when the text's width changes.
  useLayoutEffect(() => {
    const root = ref.current
    if (!root) return
    linkDecisionKeys(root, workspaces)
    const name = () =>
      root.querySelectorAll<HTMLElement>('pre').forEach((pre, i) => {
        if (pre.scrollWidth > pre.clientWidth + 1) {
          const first = (pre.textContent ?? '').trim().split('\n')[0].slice(0, 40)
          pre.setAttribute('tabindex', '0')
          pre.setAttribute('role', 'region')
          pre.setAttribute('aria-label', `${place ? `${place}, code block` : 'Code block'} ${i + 1}${first ? `: ${first}` : ''}`)
        } else {
          pre.removeAttribute('tabindex')
          pre.removeAttribute('role')
          pre.removeAttribute('aria-label')
        }
      })
    name()
    if (typeof ResizeObserver === 'undefined' || !root.querySelector('pre')) return
    const watch = new ResizeObserver(name)
    watch.observe(root)
    return () => watch.disconnect()
  }, [html, place, workspaces])
  // A design document's names, each in a slot for its chip; after the
  // decision keys are buttons, so a decision key keeps its button.
  const [chips, setChips] = useState<NameSlot[]>([])
  useLayoutEffect(() => {
    const root = ref.current
    if (root && nameChips) setChips(nameSlots(root, nameChips.names))
  }, [html, nameChips])
  const onClick = (e: MouseEvent<HTMLElement>) => {
    const shot = (e.target as HTMLElement).closest<HTMLElement>('button[data-picture]')
    if (shot && ref.current?.contains(shot)) {
      e.preventDefault()
      e.stopPropagation()
      const i = Number(shot.dataset.index ?? 0)
      if (inPlace && shot.dataset.index !== undefined) {
        if (openedRef.current.some((o) => o.i === i)) fold(i)
        else {
          const chip = shot.classList.contains(pic.chip)
          // The slot is made once, outside the update, which may run twice.
          const slot = inPlaceSlot(ref.current!, shot, chip)
          setOpened((all) => [...all, { i, slot, focus: !chip }])
          markOpen(shot, true)
        }
      } else if (onPicture) onPicture(shot.dataset.picture!)
      else setViewing(i)
      return
    }
    const b = (e.target as HTMLElement).closest<HTMLElement>('button[data-decision-key]')
    if (!b || !ref.current?.contains(b)) return
    e.preventDefault()
    e.stopPropagation()
    const r = b.getBoundingClientRect()
    setPeek({ key: b.dataset.decisionKey!, over: b.closest('dialog[open]'), at: { left: r.left, top: r.top, bottom: r.bottom } })
  }
  const close = useCallback(() => setPeek(undefined), [])
  const Tag = inline ? 'span' : 'div'
  return (
    <>
      <Tag
        ref={ref as never}
        className={cx(s.md, inline && s.inline, compact && s.compact, className)}
        data-md=""
        data-render-ms={ms.toFixed(1)}
        data-source-length={text.length}
        dangerouslySetInnerHTML={{ __html: html }}
        onClick={onClick}
        {...rest}
      />
      {hostPaths.map((h, i) => createPortal(<HostPathBox path={h.path} host={h.host} />, h.slot, `host-path-${i}`))}
      {bares.map((b, i) => createPortal(<AttachmentRef id={b.id} info={map.get(b.id)} label="" words={b.words} backLabel={pictureSet} />, b.slot, `bare-${i}`))}
      {refKeys.map((k, i) => createPortal(<KeyLink k={k.key} />, k.slot, `key-${i}`))}
      {diagrams.map((d, i) => createPortal(<Diagram source={d.source} />, d.slot, `diagram-${i}`))}
      {pageCards.map((p, i) =>
        createPortal(<PageCard page={p.page} where={pagesFrom ?? place ?? 'The text'} backLabel={pictureSet ?? p.page.ticket} chip={!!pictureChips || !!inline} />, p.slot, `page-${i}`),
      )}
      {mentions &&
        named.map((m, i) =>
          createPortal(
            <Link className={s.mention} to={memberHref(mentions, m.handle)} title={`@${m.handle}`} data-testid="mention">
              @{mentionName(names.get(m.handle), m.handle, m.typed)}
            </Link>,
            m.slot,
            `mention-${i}`,
          ),
        )}
      {nameChips && chips.map((c, i) => createPortal(nameChips.chip(c.name), c.slot, `name-${i}`))}
      {opened.map((o) => pictures[o.i] && createPortal(<InPlace p={pictures[o.i]} focus={o.focus} onFold={() => fold(o.i)} onFull={() => full(o.i)} />, o.slot, `in-place-${o.i}`))}
      {peek && <DecisionPeek peek={peek} onClose={close} />}
      {viewing !== undefined && pictures.length > 0 && (
        <ImageViewer
          pictures={pictures}
          index={viewing}
          setName={(_p, i, n) => `${place ?? pictureSet ?? 'The text'}’s pictures · ${i + 1} of ${n}`}
          title={(p) => p.alt || 'Picture'}
          note={(p) => (p.attached ? `Attached by ${p.attached}` : null)}
          backLabel={pictureSet ?? 'the text'}
          onClose={() => setViewing(undefined)}
        />
      )}
    </>
  )
}
