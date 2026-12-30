// Attachments as the UI names, shows and sends them (slice 4 plan, sections
// 2 and 6; rulings 32 to 34; R38). An attachment belongs to a ticket and is
// read under that ticket's key, from Baton's own origin only: its content
// at …/content and a picture's thumbnails at …/thumbnail, 400 or 800 pixels
// on the long side. Text cites one as an image whose destination is exactly
// attachment:at_…, and a read lists what its text cites in `refs`; the page
// shows a picture only for an id its read's refs list.
import type { components } from '../api/schema'
import type { Picture } from '../ui/Thumbnail'
import { actorShort, shortDate } from './format'

export type AttachmentInfo = components['schemas']['AttachmentInfo']
export type AttachmentRow = components['schemas']['AttachmentRow']
export type AttachmentView = components['schemas']['AttachmentView']
export type AttachmentPlace = components['schemas']['AttachmentPlace']
export type DecisionImage = components['schemas']['DecisionImage']
export type AttachmentState = AttachmentInfo['state']

/** An attachment's id, as the API writes it: at_ and 26 characters of its alphabet (mdref's idPattern). */
export const ATTACHMENT_ID = /^at_[0-9A-HJKMNP-TV-Z]{26}$/
/** The one destination that is a reference (ruling 34), exactly. */
export const ATTACHMENT_REF = /^attachment:(at_[0-9A-HJKMNP-TV-Z]{26})$/

/** The reference text and decision pictures name: attachment:at_…. */
export function attachmentRef(id: string): string {
  return `attachment:${id}`
}

/** The id an attachment: reference names, or undefined. */
export function refId(ref: string | undefined): string | undefined {
  return ref ? ATTACHMENT_REF.exec(ref)?.[1] : undefined
}

/** A picture's markdown, its alt text escaped so it stays one image node. */
export function imageMarkdown(alt: string, id: string): string {
  const safe = alt.replace(/[\\[\]]/g, (c) => `\\${c}`).replace(/\s+/g, ' ').trim()
  return `![${safe}](${attachmentRef(id)})`
}

function base(ticket: string, id: string): string {
  return `/v1/tickets/${encodeURIComponent(ticket)}/attachments/${encodeURIComponent(id)}`
}

/** A file's hash as its address carries it (v): the first 12 hexadecimal digits of its SHA-256. */
const HASH = /^[0-9a-f]{12}$/

/** The address's v, when the ref or row carries the file's hash: the server then lets the browser keep the answer. */
function hashed(v: string | undefined): string {
  return v && HASH.test(v) ? `v=${v}` : ''
}

/**
 * A picture's thumbnail on Baton's origin: 400 pixels, or 800 for a 2× screen.
 * v is its hash as its ref or row carries it while it is live.
 */
export function thumbnailPath(ticket: string, id: string, size: 400 | 800 = 400, v?: string): string {
  const q = [size === 800 ? 'size=800' : '', hashed(v)].filter(Boolean).join('&')
  return `${base(ticket, id)}/thumbnail${q ? `?${q}` : ''}`
}

/** An attachment's bytes on Baton's origin, at its hash (v) when its ref or row carries it. */
export function contentPath(ticket: string, id: string, v?: string): string {
  const q = hashed(v)
  return `${base(ticket, id)}/content${q ? `?${q}` : ''}`
}

/** The srcset a picture in text takes, so it is sharp on a 2× or 3× screen. */
export function thumbnailSrcset(ticket: string, id: string, v?: string): string {
  return `${thumbnailPath(ticket, id, 400, v)} 1x, ${thumbnailPath(ticket, id, 800, v)} 2x`
}

/** The only addresses an image of the page may load (R38): a thumbnail here. */
export const THUMBNAIL_PATH = /^\/v1\/tickets\/[A-Za-z0-9-]+\/attachments\/at_[0-9A-HJKMNP-TV-Z]{26}\/thumbnail(\?size=800(&v=[0-9a-f]{12})?|\?v=[0-9a-f]{12})?$/

/** An attachment's id shortened for a line: "at_…X9Y". */
export function shortAttachment(id: string): string {
  return id.length > 10 ? `at_…${id.slice(-4)}` : id
}

/**
 * A ref the web makes itself for a picture held in the browser until its
 * ticket exists (BAT-64): local is the browser's own copy (a blob: address),
 * never an address read from the text.
 */
export type LocalRef = AttachmentInfo & { local?: string }

/** A picture's addresses in a state: its thumbnail while it is ready, its file while that opens. */
export function pictureFiles(ticket: string, id: string, state: AttachmentState, v?: string): Pick<Picture, 'src' | 'srcSet' | 'href'> {
  const ready = state === 'ready'
  return {
    src: ready ? thumbnailPath(ticket, id, 400, v) : undefined,
    srcSet: ready ? thumbnailSrcset(ticket, id, v) : undefined,
    href: ready || state === 'no_preview' ? contentPath(ticket, id, v) : undefined,
  }
}

/** A picture as the kit shows it, from a read's ref, or from a held picture's own copy. */
export function pictureOf(ref: LocalRef, alt: string, key = ref.id): Picture {
  const local = ref.local
  return {
    key,
    id: ref.id,
    ticket: ref.ticket,
    v: ref.sha256,
    ...(local ? { src: local, href: local } : pictureFiles(ref.ticket, ref.id, ref.state, ref.sha256)),
    alt,
    state: ref.state,
    redacted: ref.redacted ? `by ${actorShort(ref.redacted.by)}, ${shortDate(ref.redacted.at)}` : undefined,
    width: ref.width,
    height: ref.height,
    attached: ref.attached ? `${actorShort(ref.attached.by)} · ${shortDate(ref.attached.at)}` : undefined,
  }
}

/** refs by id, for a renderer or a strip to look each up. */
export function refsById(refs: readonly AttachmentInfo[] | null | undefined): Map<string, AttachmentInfo> {
  return new Map((refs ?? []).map((r) => [r.id, r]))
}

/** Several reads' refs as one list, each id once, the later read winning. */
export function mergeRefs(...lists: (readonly AttachmentInfo[] | null | undefined)[]): AttachmentInfo[] {
  const m = new Map<string, AttachmentInfo>()
  for (const l of lists) for (const r of l ?? []) m.set(r.id, r)
  return [...m.values()]
}

/** A pasted picture's alt text and name: "Screenshot 10:41". */
export function screenshotName(at = new Date()): string {
  const hh = String(at.getHours()).padStart(2, '0')
  const mm = String(at.getMinutes()).padStart(2, '0')
  return `Screenshot ${hh}:${mm}`
}

/** A file's name without its extension: a picked picture's alt text. */
export function altFromName(name: string): string {
  const b = name.replace(/^.*[\\/]/, '')
  const dot = b.lastIndexOf('.')
  return (dot > 0 ? b.slice(0, dot) : b).replace(/[-_]+/g, ' ').trim() || 'Picture'
}

/** The raster types a picture may be (section 2): PNG, JPEG, GIF, WebP. */
export const PICTURE_TYPES = ['image/png', 'image/jpeg', 'image/gif', 'image/webp'] as const
export function isPicture(type: string | undefined): boolean {
  return !!type && (PICTURE_TYPES as readonly string[]).includes(type.toLowerCase())
}

/** A file's size in words: 312 KB, 1.2 MB, 860 bytes. */
export function bytesText(n: number): string {
  if (n < 1000) return `${n} ${n === 1 ? 'byte' : 'bytes'}`
  const units = ['KB', 'MB', 'GB', 'TB']
  let v = n / 1000
  let u = 0
  while (v >= 1000 && u < units.length - 1) {
    v /= 1000
    u++
  }
  return `${v >= 100 || u === 0 ? Math.round(v) : Math.round(v * 10) / 10} ${units[u]}`
}

/** A picture's size in pixels: "1280 × 800". */
export function pixelsText(w?: number, h?: number): string {
  return w && h ? `${w} × ${h}` : ''
}

/**
 * Whether a ref names a file that is no picture and no page, live: text, an
 * archive or any other. A card over its budget leaves the kind out, where a
 * picture still has its width.
 */
export function isFileRef(ref: LocalRef | undefined): boolean {
  if (!ref || ref.state !== 'ready' || ref.local) return false
  return ref.kind ? ref.kind !== 'image' && ref.kind !== 'page' : !ref.width
}

/** Whether a text file is Markdown, by its name. */
export function isMarkdownName(name: string): boolean {
  return /\.(md|markdown)$/i.test(name)
}

/** The file's kind in words for a tile: ".zip · 14 files", ".log · 1,204 lines". */
export function extensionOf(name: string): string {
  const m = /\.([A-Za-z0-9]{1,8})$/.exec(name)
  return m ? `.${m[1].toLowerCase()}` : ''
}

export function linesText(n: number | undefined): string {
  return n ? `${n.toLocaleString('en-US')} ${n === 1 ? 'line' : 'lines'}` : ''
}

/**
 * Where a place that cites an attachment is, in words: "note e_7K2F",
 * "the description", "the status", "option B's pictures".
 */
export function placeText(p: AttachmentPlace): string {
  if (p.object === 'summary') {
    const f = p.place.replace(/\[\d+\]$/, '')
    const name = f === 'notes' ? 'the description' : f === 'next_step' ? 'the next step' : f === 'evidence' ? "the status's evidence" : `the ${f}`
    return name
  }
  if (p.object === 'entry') return p.place.startsWith('evidence') ? `the evidence of entry ${p.id}` : `entry ${p.id}`
  if (p.object === 'item') return `item ${p.id}`
  if (p.object === 'decision_answer') return `an answer to ${p.id}`
  return `decision ${p.id}`
}

/**
 * Redraws a JPEG, PNG or WebP that a person picked or dropped, in the
 * browser, with its orientation applied, and returns it in its own type
 * (ruling 33). The new file holds the pixels and nothing else: a location,
 * camera details and any picture inside the metadata stay behind, so a
 * phone's photo never meets the server's image-location or image-embedded
 * refusal. A GIF goes as it is (its frames would be lost), as does a file
 * the browser cannot draw; the server's refusal and its fix then stand.
 */
export async function redrawPicture(file: File): Promise<File> {
  const type = file.type.toLowerCase()
  if (type !== 'image/jpeg' && type !== 'image/png' && type !== 'image/webp') return file
  if (typeof createImageBitmap !== 'function' || typeof document === 'undefined') return file
  let bitmap: ImageBitmap | undefined
  try {
    bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
    const canvas = document.createElement('canvas')
    canvas.width = bitmap.width
    canvas.height = bitmap.height
    const g = canvas.getContext('2d')
    if (!g) return file
    g.drawImage(bitmap, 0, 0)
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, type, type === 'image/png' ? undefined : 0.92))
    // A browser that cannot write the type gives PNG; keep the name's
    // extension true to the bytes.
    if (!blob) return file
    const name = blob.type === type ? file.name : `${altFromName(file.name)}.png`
    return new File([blob], name, { type: blob.type, lastModified: file.lastModified })
  } catch {
    return file
  } finally {
    bitmap?.close()
  }
}
