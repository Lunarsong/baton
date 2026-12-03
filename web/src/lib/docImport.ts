// The Docs page's Import dialog (docs.html's Import, R359): a person
// chooses a markdown file and its pictures; the file comes in as version 1
// (doc.import). The dialog lists the sections found from the headings and
// the pictures it will upload: each picture the text cites by a relative
// path, matched to a chosen file by its name. An import sends at most 100
// pictures, each at most 25 MB and all of them together at most 25 MB
// (R340, R352; the server's DocImportPicturesCount and DocImportPicturesMax).

/** The most pictures one import sends. */
export const IMPORT_PICTURES = 100
/** The most bytes one picture, and an import's pictures together, hold. */
export const IMPORT_PICTURE_BYTES = 25 << 20
/** The most bytes a version's text, and sections a document, hold (the server's split, internal/doc/split.go). */
export const DOC_TEXT_BYTES = 256 << 10
export const DOC_SECTIONS = 64

export interface Chosen {
  name: string
  size: number
}

export interface ImportSection {
  title: string
  pictures: number
}

export interface ImportPlan<F extends Chosen> {
  title: string
  sections: ImportSection[]
  /** The cited pictures a chosen file matches, each sent under the path the text cites. */
  pictures: { path: string; file: F }[]
  /** The cited pictures no chosen file matches: each keeps its link. */
  missing: string[]
  /** Chosen pictures the text doesn't cite: not sent. */
  unused: string[]
  refusal?: string
}

const FENCE = /^ {0,3}(`{3,}|~{3,})/
// split.go's headingLine: one to six #'s, and a closing run of #'s only after a space.
const HEADING = /^ {0,3}(#{1,6})(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$/
const PICTURE = /!\[[^\]]*\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)/g

/** Whether a cited picture is a path relative to the file (images/flow.png), not a web address, an absolute path or an attachment. */
function relative(path: string): boolean {
  return !/^([a-z][a-z0-9+.-]*:|\/|#)/i.test(path)
}

/** The text's lines outside fenced code, each with whether it is a heading's text. */
function lines(text: string): { heading?: string; line: string }[] {
  const out: { heading?: string; line: string }[] = []
  let fence: string | undefined
  for (const line of text.split('\n')) {
    const f = FENCE.exec(line)
    if (fence) {
      if (f && f[1]![0] === fence[0] && f[1]!.length >= fence.length) fence = undefined
      continue
    }
    if (f) {
      fence = f[1]
      continue
    }
    const h = HEADING.exec(line)
    out.push(h ? { heading: (h[2] ?? '').trim(), line } : { line })
  }
  return out
}

/** The pictures a line cites by a relative path, in order. */
function cites(line: string): string[] {
  return [...line.matchAll(PICTURE)].map((m) => m[1]!).filter(relative)
}

/** A path's last part, the name a chosen file has. */
function baseName(path: string): string {
  return path.slice(path.lastIndexOf('/') + 1)
}

/** The document's title: the text's first heading, or the file's name (baton doc import's choice). */
export function importTitle(text: string, name: string): string {
  return lines(text).find((l) => l.heading)?.heading || name
}

/** The sections found, one per heading outside code (as the server splits them), with the pictures each cites. */
export function importSections(text: string): ImportSection[] {
  const out: ImportSection[] = []
  for (const l of lines(text)) {
    if (l.heading !== undefined) out.push({ title: l.heading, pictures: 0 })
    else if (out.length) out[out.length - 1]!.pictures += cites(l.line).length
  }
  return out
}

/** Every picture the text cites by a relative path, once each, in order. */
export function citedPictures(text: string): string[] {
  return [...new Set(lines(text).flatMap((l) => cites(l.line)))]
}

function mb(n: number): string {
  return `${Math.ceil(n / (1 << 20))} MB`
}

/** Why the pictures can't be sent, in the house style; nothing when they can. */
export function importRefusal(pictures: readonly { path: string; file: Chosen }[]): string | undefined {
  if (pictures.length > IMPORT_PICTURES) return `The file cites ${pictures.length} pictures you chose, and an import sends ${IMPORT_PICTURES} at most. Import it with ${IMPORT_PICTURES} pictures at most, and attach the rest to the document after.`
  const big = pictures.find((p) => p.file.size > IMPORT_PICTURE_BYTES)
  if (big) return `The picture ${big.path} is ${mb(big.file.size)}, over the ${mb(IMPORT_PICTURE_BYTES)} limit. Choose a smaller one, or attach it to the document after.`
  const all = pictures.reduce((n, p) => n + p.file.size, 0)
  if (all > IMPORT_PICTURE_BYTES) return `The pictures come to ${mb(all)} together, over the ${mb(IMPORT_PICTURE_BYTES)} an import's pictures hold. Import the file with smaller pictures, or attach the rest to the document after.`
  return undefined
}

/** The text before the first heading outside code, fenced code included, as the server's split reads it. */
function beforeFirstHeading(text: string): string {
  const all = text.split('\n')
  let fence: string | undefined
  for (let i = 0; i < all.length; i++) {
    const f = FENCE.exec(all[i]!)
    if (fence) {
      if (f && f[1]![0] === fence[0] && f[1]!.length >= fence.length) fence = undefined
      continue
    }
    if (f) fence = f[1]
    else if (HEADING.test(all[i]!)) return all.slice(0, i).join('\n')
  }
  return text
}

/** Why the text can't be a document, by the server's split (R362): over 256 KB, words before the first heading, or more than 64 sections. Nothing when it can. */
export function textRefusal(text: string): string | undefined {
  const bytes = new TextEncoder().encode(text).length
  if (bytes > DOC_TEXT_BYTES) return `The file is ${Math.ceil(bytes / 1024)} KB, over the 256 KB a version holds. Split it into smaller documents, and import each.`
  if (beforeFirstHeading(text).trim() !== '') return 'The file starts without a heading: every part of a document is under a heading. Put one (# Title) at its top, and choose it again.'
  const n = importSections(text).length
  if (n > DOC_SECTIONS) return `The file has ${n} sections, over the ${DOC_SECTIONS} a document holds. Split it into smaller documents, and import each.`
  return undefined
}

/** Why a path in the repository can't be version 1's link (R362): it starts at the repository's top and stays inside it. Nothing when it can. */
export function repoPathRefusal(path: string): string | undefined {
  const p = path.trim()
  if (p.startsWith('/')) return 'Give the path from the repository’s top, without a leading /.'
  if (p.split(/[/\\]/).includes('..')) return 'Give a path inside the repository, without “..”.'
  return undefined
}

/** Which chosen file is the markdown: the one .md or .markdown file; a refusal when there is none or more than one. */
export function markdownOf<F extends Chosen>(chosen: readonly F[]): { file?: F; pictures: F[]; refusal?: string } {
  const md = chosen.filter((f) => /\.(md|markdown)$/i.test(f.name))
  const pictures = chosen.filter((f) => !md.includes(f))
  if (md.length === 0) return { pictures, refusal: 'Choose a markdown file (.md), with the pictures it cites.' }
  if (md.length > 1) return { pictures, refusal: `You chose ${md.length} markdown files. Choose one at a time, with the pictures it cites.` }
  return { file: md[0], pictures }
}

/** The import a markdown file and the chosen pictures make: its title, sections, the pictures to send, and why not when it can't. */
export function importPlan<F extends Chosen>(name: string, text: string, chosen: readonly F[]): ImportPlan<F> {
  const byName = new Map(chosen.map((f) => [f.name, f]))
  const cited = citedPictures(text)
  const pictures: { path: string; file: F }[] = []
  const missing: string[] = []
  for (const path of cited) {
    const file = byName.get(baseName(path))
    if (file) pictures.push({ path, file })
    else missing.push(path)
  }
  const used = new Set(pictures.map((p) => p.file.name))
  return {
    title: importTitle(text, name),
    sections: importSections(text),
    pictures,
    missing,
    unused: chosen.filter((f) => !used.has(f.name)).map((f) => f.name),
    refusal: textRefusal(text) ?? importRefusal(pictures),
  }
}
