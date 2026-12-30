// The refusal of an approval over a redaction, from the server's own words.
import { describe, expect, test } from 'vitest'
import { redactedWords } from './RedactedSince'

const said = (what: string) => `${what}. Nothing was saved: PA-P3's text, written by coord-1, may still hold the words that were taken out.`

describe('redactedWords', () => {
  test('one field, several, and a document’s text, each with the marker as it reads', () => {
    const item = { key: 'PA-P3', operation: 'item.update' }
    expect(redactedWords(said('Item 01JA6 of PA-7: fields.text was redacted, and now reads "redacted by lead, 2026-12-30: a \\"token\\""'), item)).toBe('The item’s text was redacted after PA-P3 was proposed, and now reads “redacted by lead, 2026-12-30: a "token"”.')
    expect(redactedWords(said('Item 01JA6 of PA-7: fields.done_when, fields.detail were redacted, and now read "redacted by lead, 2026-12-30: a token"'), item)).toBe('The item’s done when and notes were redacted after PA-P3 was proposed, and now read “redacted by lead, 2026-12-30: a token”.')
    expect(redactedWords(said('PA-DOC3 version 1: text was redacted, and now reads "redacted by lead, 2026-12-30: a token"'), { key: 'PA-P4', operation: 'doc.save' })).toBe('The document’s text was redacted after PA-P4 was proposed, and now reads “redacted by lead, 2026-12-30: a token”.')
  })
  test('words it does not know are shown as the server wrote them', () => {
    expect(redactedWords('PA-7 was redacted.', { key: 'PA-P3', operation: 'item.update' })).toBe('PA-7 was redacted.')
  })
})
