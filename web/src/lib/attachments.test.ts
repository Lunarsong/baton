import { describe, expect, it } from 'vitest'

const A = 'at_01JB7K2FAAAAAAAAAAAAAAAAAA'
const B = 'at_01JB7K2FBBBBBBBBBBBBBBBBBB'
import { altFromName, attachmentRef, bytesText, contentPath, imageMarkdown, isPicture, mergeRefs, pictureOf, placeText, refId, screenshotName, THUMBNAIL_PATH, thumbnailPath, thumbnailSrcset } from './attachments'
import { canRetry, citedIds, refusalText, uploadStatus, type Upload } from './uploads'

describe('references', () => {
  it('names an attachment as attachment:at_… and reads it back', () => {
    expect(attachmentRef(A)).toBe(`attachment:${A}`)
    expect(refId(`attachment:${A}`)).toBe(A)
    expect(refId('attachment:at_7K2F')).toBeUndefined()
    expect(refId(` attachment:${A}`)).toBeUndefined()
    expect(refId(`attachment:${A}/x`)).toBeUndefined()
    expect(refId('https://example.org/a.png')).toBeUndefined()
  })
  it('writes a picture as one image node, its alt text escaped', () => {
    expect(imageMarkdown('Screenshot 10:41', A)).toBe(`![Screenshot 10:41](attachment:${A})`)
    expect(imageMarkdown('a [b] c\\d', 'at_1')).toBe('![a \\[b\\] c\\\\d](attachment:at_1)')
  })
  it('finds the ids a text cites', () => {
    expect([...citedIds(`x ![a](attachment:${A}) and ![b](attachment:${B})`)]).toEqual([A, B])
  })
})

describe('paths on Baton’s origin', () => {
  it('reads a thumbnail under the ticket’s key, 400 or 800 pixels', () => {
    expect(thumbnailPath('PA-9', A)).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail`)
    expect(thumbnailPath('PA-9', A, 800)).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail?size=800`)
    expect(thumbnailSrcset('PA-9', A)).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail 1x, /v1/tickets/PA-9/attachments/${A}/thumbnail?size=800 2x`)
  })
  it('matches only a thumbnail path', () => {
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/thumbnail`)).toBe(true)
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/thumbnail?size=800`)).toBe(true)
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/content`)).toBe(false)
    expect(THUMBNAIL_PATH.test(`//example.org/v1/tickets/PA-9/attachments/${A}/thumbnail`)).toBe(false)
    expect(THUMBNAIL_PATH.test(`https://example.org/v1/tickets/PA-9/attachments/${A}/thumbnail`)).toBe(false)
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/thumbnail?size=800&x=1`)).toBe(false)
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/thumbnail?v=9f86d081884c`)).toBe(true)
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/thumbnail?size=800&v=9f86d081884c`)).toBe(true)
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/thumbnail?v=9f86d081884c&x=1`)).toBe(false)
    expect(THUMBNAIL_PATH.test(`/v1/tickets/PA-9/attachments/${A}/thumbnail?v=../content`)).toBe(false)
  })
  it('addresses a live file by its hash, so the browser keeps it (R212 item 5)', () => {
    const v = '9f86d081884c'
    expect(thumbnailPath('PA-9', A, 400, v)).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail?v=${v}`)
    expect(thumbnailPath('PA-9', A, 800, v)).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail?size=800&v=${v}`)
    expect(thumbnailSrcset('PA-9', A, v)).toBe(`/v1/tickets/PA-9/attachments/${A}/thumbnail?v=${v} 1x, /v1/tickets/PA-9/attachments/${A}/thumbnail?size=800&v=${v} 2x`)
    expect(contentPath('PA-9', A, v)).toBe(`/v1/tickets/PA-9/attachments/${A}/content?v=${v}`)
    expect(contentPath('PA-9', A, 'not-a-hash')).toBe(`/v1/tickets/PA-9/attachments/${A}/content`)
    const live = pictureOf({ id: A, ticket: 'PA-9', state: 'ready', sha256: v, width: 10, height: 10 }, 'shot')
    expect([live.src, live.href]).toEqual([`/v1/tickets/PA-9/attachments/${A}/thumbnail?v=${v}`, `/v1/tickets/PA-9/attachments/${A}/content?v=${v}`])
    expect(live.srcSet).toContain(`thumbnail?size=800&v=${v} 2x`)
    const redacted = pictureOf({ id: A, ticket: 'PA-9', state: 'redacted' }, 'shot')
    expect([redacted.src, redacted.href]).toEqual([undefined, undefined])
  })
})

describe('words', () => {
  it('sizes files in bytes, KB and MB', () => {
    // The terminal names a size alike: these are TestSizeTextIsThePages' (internal/cli/size_test.go).
    const sizes: [number, string][] = [[1, '1 byte'], [860, '860 bytes'], [1000, '1 KB'], [312_000, '312 KB'], [1_200_000, '1.2 MB'], [3_000_000, '3 MB'], [31_400_000, '31.4 MB'], [610_140_000, '610 MB'], [1_400_000_000, '1.4 GB'], [2_500_000_000_000, '2.5 TB']]
    for (const [n, words] of sizes) expect(bytesText(n)).toBe(words)
  })
  it('names a pasted screenshot by its time, and a picked file by its name', () => {
    expect(screenshotName(new Date(2026, 9, 12, 10, 41))).toBe('Screenshot 10:41')
    expect(altFromName('receipt-after.png')).toBe('receipt after')
  })
  it('knows the raster types a picture may be', () => {
    expect(isPicture('image/png')).toBe(true)
    expect(isPicture('image/svg+xml')).toBe(false)
  })
  it('says where a place is', () => {
    expect(placeText({ object: 'summary', id: 't_1', place: 'notes' })).toBe('the description')
    expect(placeText({ object: 'entry', id: 'e_1', place: 'body' })).toBe('entry e_1')
  })
  it('merges reads’ refs, each id once', () => {
    const a = { id: 'at_1', state: 'ready' as const, ticket: 'PA-9' }
    expect(mergeRefs([a], [{ ...a, state: 'redacted' }], null)).toEqual([{ ...a, state: 'redacted' }])
  })
})

describe('an upload’s chip', () => {
  const u: Upload = { key: 'up1', ticket: 'PA-9', name: 'Screenshot 10:41.png', size: 312_000, type: 'image/png', state: 'uploading', progress: 0.64, alt: 'Screenshot 10:41', picture: true }
  it('says where it goes and how far', () => {
    expect(uploadStatus(u)).toBe('Uploading to PA-9 · 64%')
    expect(uploadStatus({ ...u, state: 'checking' })).toBe('Checking for paths and keys…')
  })
  it('keeps the server’s words for a refusal', () => {
    const p = { type: 'x', title: 'Refused', status: 415, code: 'unsupported_media_type' as never, detail: 'SVG files can’t be attached.', fix: 'Attach a PNG.', retryable: false }
    expect(refusalText(p)).toBe('Not attached: SVG files can’t be attached.')
    expect(refusalText({ ...p, detail: 'The file is over the 25 MB limit.' })).toBe('Not attached: the file is over the 25 MB limit.')
    expect(canRetry({ ...p, code: 'storage_unavailable' as never })).toBe(true)
    expect(canRetry(p)).toBe(false)
  })
})
