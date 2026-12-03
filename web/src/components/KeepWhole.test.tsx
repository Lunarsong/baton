// Handles and keys inside a sentence stay whole on a narrow screen.
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { KeepWhole, keepWhole } from './KeepWhole'

const html = (text: string) => renderToStaticMarkup(<KeepWhole text={text} />).replace(/ class="[^"]*"/g, '')

describe('KeepWhole', () => {
  it('puts each handle and key with a hyphen in a span that does not break, the words around it as they are', () => {
    expect(html('Waiting for the coordinator · plan-1 assigns it when it next starts a session')).toBe(
      'Waiting for the coordinator · <span>plan-1</span> assigns it when it next starts a session',
    )
    expect(html('Assigned to impl-1, rev-2 by plan-1 · PA-12')).toBe('Assigned to <span>impl-1,</span> <span>rev-2</span> by <span>plan-1</span> · <span>PA-12</span>')
  })
  it('keeps the marks stuck to a handle in its span, and a separator drawn after the text in the last one', () => {
    expect(html('Not sure (best match impl-2) for plan-1\u00a0· now')).toBe('Not sure (best match <span>impl-2)</span> for <span>plan-1\u00a0·</span> now')
    expect(renderToStaticMarkup(<>{keepWhole('Assigned by plan-1', '\u00a0·')}</>).replace(/ class="[^"]*"/g, '')).toBe('Assigned by <span>plan-1<span>\u00a0·</span></span>')
    expect(renderToStaticMarkup(<>{keepWhole('Assigned by lead', '\u00a0·')}</>).replace(/ class="[^"]*"/g, '')).toBe('Assigned by lead<span>\u00a0·</span>')
  })
  it('leaves a sentence with no hyphened word alone', () => {
    expect(html('Not sure who fits (best match lead)')).toBe('Not sure who fits (best match lead)')
  })
})
