// Interactive pages (R400, BAT-178): an attachment of the kind page, a zip
// with index.html at its root, which an agent made. People open it in
// Baton's viewer, where its files are served at /pages/{token}/ from a link
// attachment.page_link gives a person's session for 15 minutes; the page
// runs in a sandbox apart from that session (no cookie), loading only its
// own files, though its script can reach the internet through WebRTC,
// which no page policy closes (R404). This is what the Pages line, its
// list, a page's card and the viewer say of a page, and how the viewer
// frames it.
import { bytesText, type AttachmentInfo, type AttachmentRow } from './attachments'

/** A page as a read's refs or the ticket's attachment list carry it: the list's rows also count its files. */
export type PageRef = AttachmentInfo & { files?: number }

const live = (r: { state: string }) => r.state !== 'redacted' && r.state !== 'withdrawn'

/** The ticket's live pages, in the list's order (newest first). */
export function livePages(rows: readonly AttachmentRow[] | undefined): AttachmentRow[] {
  return (rows ?? []).filter((r) => r.kind === 'page' && live(r))
}

/**
 * The ticket's pages as refs, for text on the ticket that cites one (a
 * step's detail): built from the server's own list of the ticket's
 * attachments, never from the text, and only pages.
 */
export function pageRefs(ticket: string, rows: readonly AttachmentRow[] | undefined): PageRef[] {
  return (rows ?? [])
    .filter((r) => r.kind === 'page')
    .map((r) => ({ id: r.id, ticket, kind: 'page', state: r.state, filename: r.filename, title: r.title, files: r.files, size: r.size, sha256: r.sha256, media_type: r.media_type }))
}

/** Its name: the title its index.html gives, else its file's name without .zip. */
export function pageTitle(p: { title?: string; filename?: string }): string {
  return p.title?.trim() || p.filename?.replace(/\.zip$/i, '') || 'An interactive page'
}

/** "3 files, 18 KB"; one file is "1 file"; without a count, the size alone. */
export function pageSize(files: number | undefined, size: number | undefined): string {
  const n = files ? `${files.toLocaleString('en-GB')} ${files === 1 ? 'file' : 'files'}` : ''
  return [n, size !== undefined ? bytesText(size) : ''].filter(Boolean).join(', ')
}

/** The list's and the viewer's line: "Interactive page · attached by plan-1 · 3 files, 18 KB". */
export function pageLine(r: { by?: string; files?: number; size?: number }): string {
  return ['Interactive page', r.by ? `attached by ${r.by}` : '', pageSize(r.files, r.size)].filter(Boolean).join(' · ')
}

/**
 * The frame's address: the link's, with Baton's theme as a fragment (a
 * browser never sends it), for a page that wants to match Baton's look.
 */
export function frameSrc(url: string, theme: string | undefined): string {
  return `${url.split('#')[0]}#theme=${theme === 'light' ? 'light' : 'dark'}`
}

/** The viewer's warning notice above the frame (R404): what a page's script can do. */
export const PAGE_NOTICE = "Runs apart from your Baton session. Don't type passwords or secrets here: a page's script can send what you type to the internet."

/**
 * Whether a failed page_link says pages open only on a server reached over
 * https or on its own computer (R404): the viewer shows its words.
 */
export function pagesRefused(code: string | undefined): boolean {
  return code === 'pages_need_https'
}

/** Whether a failed page_link says the page is gone (withdrawn, redacted, or no longer on the ticket). */
export function pageGone(status: number | undefined): boolean {
  return status === 404 || status === 410
}
