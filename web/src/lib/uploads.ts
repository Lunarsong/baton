// A form's uploads (slice 4 plan, section 6; ruling 32): each file its own
// upload, with its progress, Cancel and Try again, and the withdrawal of
// what the form uploaded and nothing cites. The shared editor, a decision's
// answer form and the raise form use it.
//
// The web withdraws (attachment.withdraw) what it uploaded and nothing
// cites: on Cancel and Remove, for a file the posted text no longer cites,
// when a draft is discarded, and when an answer or raise form is left
// without sending. If the browser never gets to (it closes, the network
// drops), the file stays on its ticket as an attachment nothing cites, which
// its uploader may withdraw from the gallery for the rest of 24 hours. The
// server never withdraws on its own.
//
// A form that makes the ticket (New ticket, BAT-64) holds its files in the
// browser until the ticket exists: a held picture's reference names a local
// id that Preview draws from the browser's copy, and sendHeld sends them all
// to the ticket once made; pointHeld then names each stored one's id.
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, call, isAbort, type ProblemDoc } from '../api/client'
import { uploadAttachment, type AttachmentAck } from '../api/upload'
import { altFromName, isPicture, redrawPicture, screenshotName } from './attachments'
import { newKey } from './useSubmit'

export type UploadState = 'held' | 'uploading' | 'checking' | 'stored' | 'refused'

export interface Upload {
  /** This form's own key for the upload. */
  key: string
  ticket: string
  name: string
  size: number
  type: string
  /** The browser's own copy of a picture (a blob: address), before it is stored. */
  preview?: string
  state: UploadState
  /** Of the request's whole body, 0 to 1. */
  progress: number
  problem?: ProblemDoc
  /** The attachment, once stored. */
  ack?: AttachmentAck
  /** The alt text a stored picture's reference takes. */
  alt: string
  /** A picture: it is cited by a reference; any other file is attached to the ticket alone. */
  picture: boolean
  /** Held until its ticket exists: the local id its reference names until then. */
  held?: string
}

export type UploadSource = 'paste' | 'pick' | 'drop'

export interface AddOptions {
  source: UploadSource
  /** The ticket it goes to; the hook's own when absent. */
  ticket?: string
  alt?: string
  /** Called once the server has stored it. */
  onStored?: (u: Upload) => void
  /** Called at once when it is held in the browser, its ticket not yet made. */
  onHeld?: (u: Upload) => void
}

/** A held file's local id: an attachment id's shape with a zero time part, which no stored attachment has. */
const HELD_PREFIX = 'at_0000000000'
const CROCKFORD = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'
function heldId(): string {
  return HELD_PREFIX + [...crypto.getRandomValues(new Uint8Array(16))].map((b) => CROCKFORD[b & 31]).join('')
}

/** A held picture's reference as the editor writes it, ![alt](attachment:<local id>), or the bare reference. */
const HELD_REF = /(!\[(?:\\.|[^\\\]])*\]\()?attachment:(at_0000000000[0-9A-HJKMNP-TV-Z]{16})(\))?/g

/**
 * The text pointed at what was stored: each held reference names its
 * attachment, and one held no longer (refused or removed) is taken out
 * whole, so the server never reads an id it does not know.
 */
export function pointHeld(text: string, stored: ReadonlyMap<string, string>): string {
  return text.replace(HELD_REF, (m, open: string | undefined, id: string, close: string | undefined) => {
    const to = stored.get(id)
    if (to) return m.replace(id, to)
    return open && close ? '' : m.replace(`attachment:${id}`, '')
  })
}

/** The text without its held references: what the create sends, before anything is stored. */
export function withoutHeld(text: string): string {
  return pointHeld(text, new Map())
}

/** Where the held reference with the local id stands in the text, whole; Remove takes it out. */
export function heldAt(text: string, id: string): { from: number; to: number } | undefined {
  for (const m of text.matchAll(HELD_REF)) {
    if (m[2] !== id) continue
    const whole = m[1] && m[3]
    const from = m.index + (whole ? 0 : (m[1]?.length ?? 0))
    return { from, to: from + (whole ? m[0].length : `attachment:${id}`.length) }
  }
  return undefined
}

/** Withdraws one upload; a refusal leaves it, as nothing then changed. */
export async function withdrawAttachment(ticket: string, id: string): Promise<boolean> {
  try {
    await call(() => api.POST('/v1/tickets/{key}/attachments/{id}/withdraw', { params: { path: { key: ticket, id } }, body: {} }))
    return true
  } catch {
    return false
  }
}

/** The attachment ids a text cites, as written: what posting it keeps. */
export function citedIds(text: string): Set<string> {
  return new Set([...text.matchAll(/attachment:(at_[0-9A-HJKMNP-TV-Z]{26})/g)].map((m) => m[1]))
}

let seq = 0

/** What sends a holding form's files when it names nothing else: New ticket's Create (BAT-64). */
const HELD_UNTIL = 'you create the ticket'

/**
 * A form's uploads to a ticket. While the component is mounted it holds
 * what it uploaded; leaving it unsent (unmounting before markSent) withdraws
 * every stored upload that the text handed to keepCited does not cite.
 * A holding form names what sends its held files: until, as "you ask"
 * (the Ask dialog, R249); "you create the ticket" when it names none.
 * start is what a form taken up again already uploaded; keep, while a held
 * Send has them, withdraws nothing on leaving.
 */
export function useUploads(ticket: string | undefined, opts: { withdrawOnLeave?: boolean; hold?: boolean; until?: string; start?: Upload[]; keep?: boolean } = {}) {
  const [uploads, setUploads] = useState<Upload[]>(opts.start ?? [])
  const keep = useRef(false)
  keep.current = opts.keep === true
  // idem is the upload's idempotency key: Try again sends it again, so a
  // file stored though its answer was lost is attached once.
  const live = useRef(new Map<string, { file: File; abort: AbortController; opts: AddOptions; idem: string }>())
  const all = useRef<Upload[]>([])
  all.current = uploads
  const sent = useRef(false)
  const withdrawOnLeave = opts.withdrawOnLeave !== false
  const hold = opts.hold === true

  const patch = useCallback((key: string, p: Partial<Upload>) => {
    setUploads((us) => us.map((u) => (u.key === key ? { ...u, ...p } : u)))
  }, [])

  /** Sends one file; resolves with it stored or refused, or with nothing once stopped. */
  const send = useCallback(
    async (key: string): Promise<Upload | undefined> => {
      const l = live.current.get(key)
      const u = all.current.find((x) => x.key === key)
      if (!l || !u) return undefined
      patch(key, { state: 'uploading', progress: 0, problem: undefined })
      try {
        const out = await uploadAttachment({
          ticket: u.ticket,
          file: l.file,
          filename: l.file.name,
          idempotencyKey: l.idem,
          signal: l.abort.signal,
          onProgress: (s, t) => patch(key, { progress: t > 0 ? s / t : 0 }),
          onSent: () => patch(key, { state: 'checking', progress: 1 }),
        })
        const stored: Upload = { ...u, state: 'stored', progress: 1, ack: out.attachment, problem: undefined }
        patch(key, { state: 'stored', progress: 1, ack: out.attachment, problem: undefined })
        l.opts.onStored?.(stored)
        return stored
      } catch (e) {
        if (isAbort(e)) return undefined
        const p = e instanceof ApiError ? e.problem : undefined
        patch(key, { state: 'refused', problem: p })
        return { ...u, state: 'refused', problem: p }
      }
    },
    [patch],
  )

  /**
   * Starts one file's upload; returns its key, or undefined without a
   * ticket. A holding form keeps it in the browser instead, until sendHeld.
   */
  const add = useCallback(
    async (input: File, o: AddOptions): Promise<string | undefined> => {
      const to = o.ticket ?? ticket
      if (!to && !hold) return undefined
      const picture = isPicture(input.type)
      // A picked or dropped photo is drawn again, leaving its metadata
      // behind; a pasted one is already the browser's own PNG (ruling 33).
      const file = o.source === 'paste' ? input : await redrawPicture(input)
      const named = o.source === 'paste' && picture ? new File([file], `${o.alt ?? screenshotName()}.${extOf(file.type)}`, { type: file.type }) : file
      const key = `up${++seq}`
      const u: Upload = {
        key,
        ticket: to ?? '',
        name: named.name,
        size: named.size,
        type: named.type,
        preview: picture && typeof URL.createObjectURL === 'function' ? URL.createObjectURL(named) : undefined,
        state: to ? 'uploading' : 'held',
        progress: 0,
        alt: o.alt ?? (o.source === 'paste' ? screenshotName() : altFromName(named.name)),
        picture,
        ...(to ? {} : { held: heldId() }),
      }
      live.current.set(key, { file: named, abort: new AbortController(), opts: o, idem: newKey() })
      all.current = [...all.current, u]
      setUploads((us) => [...us, u])
      if (to) void send(key)
      else o.onHeld?.(u)
      return key
    },
    [ticket, hold, send],
  )

  /**
   * Sends every held file to the ticket just made, each with its progress
   * on its chip; resolves with each stored or refused (Create, BAT-64).
   */
  const sendHeld = useCallback(
    async (to: string): Promise<Upload[]> => {
      const held = all.current.filter((u) => u.state === 'held')
      all.current = all.current.map((u) => (u.state === 'held' ? { ...u, ticket: to } : u))
      setUploads(all.current)
      const out = await Promise.all(held.map((u) => send(u.key)))
      return out.filter((u): u is Upload => u !== undefined)
    },
    [send],
  )

  const forget = useCallback((key: string) => {
    const u = all.current.find((x) => x.key === key)
    if (u?.preview) URL.revokeObjectURL?.(u.preview)
    live.current.delete(key)
    all.current = all.current.filter((x) => x.key !== key)
    setUploads((us) => us.filter((x) => x.key !== key))
  }, [])

  /** Cancel: stops an upload in flight, or withdraws a stored one; either way it leaves. */
  const cancel = useCallback(
    (key: string) => {
      const u = all.current.find((x) => x.key === key)
      const l = live.current.get(key)
      if (!u) return
      if (u.state === 'uploading' || u.state === 'checking') l?.abort.abort()
      if (u.state === 'stored' && u.ack) void withdrawAttachment(u.ticket, u.ack.id)
      forget(key)
    },
    [forget],
  )

  /** Try again: the same file, under its first request's key. */
  const retry = useCallback(
    (key: string) => {
      const l = live.current.get(key)
      if (!l) return
      l.abort = new AbortController()
      void send(key)
    },
    [send],
  )

  /** Leaves a stored or refused upload in place on the server, and the list. */
  const dismiss = forget

  /** Withdraws every stored upload whose id the text does not cite, and forgets them all. */
  const keepCited = useCallback(
    async (text: string, keepFiles = true) => {
      const cited = citedIds(text)
      const gone = all.current.filter((u) => u.state === 'stored' && u.ack && (u.picture || !keepFiles) && !cited.has(u.ack.id))
      await Promise.all(gone.map((u) => withdrawAttachment(u.ticket, u.ack!.id)))
      for (const u of all.current) {
        if (u.state === 'uploading' || u.state === 'checking') live.current.get(u.key)?.abort.abort()
        if (u.preview) URL.revokeObjectURL?.(u.preview)
      }
      live.current.clear()
      all.current = []
      setUploads([])
    },
    [],
  )

  /** Withdraws every stored upload (a discarded draft, Cancel on a form). */
  const discard = useCallback(() => keepCited('', false), [keepCited])

  /** The form was sent: what it holds stays; nothing is withdrawn on leaving. */
  const markSent = useCallback(() => {
    sent.current = true
  }, [])

  // Leaving the form unsent withdraws what it uploaded and nothing cites.
  useEffect(() => {
    sent.current = false
    return () => {
      if (sent.current || keep.current || !withdrawOnLeave) return
      for (const u of all.current) {
        if (u.state === 'uploading' || u.state === 'checking') live.current.get(u.key)?.abort.abort()
        if (u.state === 'stored' && u.ack && u.picture) void withdrawAttachment(u.ticket, u.ack.id)
      }
    }
  }, [withdrawOnLeave])

  const busy = uploads.some((u) => u.state === 'uploading' || u.state === 'checking')
  return { ticket, uploads, add, cancel, retry, dismiss, keepCited, discard, markSent, busy, hold, until: opts.until ?? HELD_UNTIL, sendHeld }
}

export type Uploads = ReturnType<typeof useUploads>

function extOf(type: string): string {
  return type === 'image/jpeg' ? 'jpg' : type === 'image/gif' ? 'gif' : type === 'image/webp' ? 'webp' : 'png'
}

/**
 * The chip's words for an upload's state: "Uploading to PA-9 · 64%",
 * "Checking for paths and keys…", or the refusal in the server's words.
 * A held one is kept until what its form names (useUploads' until).
 */
export function uploadStatus(u: Upload, until = HELD_UNTIL): string {
  if (u.state === 'held') return `Kept in this browser until ${until}`
  if (u.state === 'uploading') return `Uploading to ${u.ticket} · ${Math.round(u.progress * 100)}%`
  if (u.state === 'checking') return 'Checking for paths and keys…'
  if (u.state === 'stored') return u.picture ? `Stored on ${u.ticket}` : `Attached to ${u.ticket}; it is listed under Attachments`
  return refusalText(u.problem)
}

/** A refused upload's first line, in words. */
export function refusalText(p: ProblemDoc | undefined): string {
  if (!p) return 'Not attached: the upload stopped.'
  if (p.code === 'network') return 'Couldn’t send it: the server could not be reached.'
  if (p.code === 'storage_unavailable') return 'Couldn’t store it: Baton’s file storage isn’t answering.'
  if (p.status === 415) return `Not attached: ${trimStop(p.detail) || 'this kind of file can’t be attached'}.`
  if (p.status === 413) return `Not attached: ${trimStop(p.detail) || 'it is over the limit'}.`
  if (p.code === 'redaction_lint') return `Not attached: ${trimStop(p.detail) || 'the lint refused it'}.`
  return `Not attached: ${trimStop(p.detail) || p.title}.`
}

/** Whether a refused upload can be sent again as it is (the store or the network). */
export function canRetry(p: ProblemDoc | undefined): boolean {
  // 504 and 524 are a proxy's, which gave up on an answer still to come.
  return !!p && (p.retryable || p.status === 504 || p.status === 524 || p.code === 'network' || p.code === 'storage_unavailable' || p.code === 'busy' || p.code === 'lint_rules_changed')
}

function trimStop(s: string | undefined): string {
  const t = (s ?? '').trim().replace(/\.$/, '')
  // An ordinary word starting the sentence is lowered; an acronym (SVG) is not.
  return /^[A-Z][a-z]/.test(t) ? t.charAt(0).toLowerCase() + t.slice(1) : t
}
