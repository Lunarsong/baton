// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { nameSlots } from './docNames'

function html(s: string): HTMLElement {
  const root = document.createElement('div')
  root.innerHTML = s
  return root
}

describe('a document’s names in its text, as slots for their chips (doc.html)', () => {
  it('makes a slot of each whole name, and leaves a longer key, links, code and buttons as they are', () => {
    const root = html('<p>PA-9 sends the receipt; PA-90 is another, and so is <code>PA-9</code>, <a href="/t/PA-9">PA-9</a> and <button>PA-9</button>. Then PA-9 again.</p>')
    const slots = nameSlots(root, ['PA-9'])
    expect(slots.map((x) => x.name)).toEqual(['PA-9', 'PA-9'])
    expect(root.textContent).toBe(' sends the receipt; PA-90 is another, and so is PA-9, PA-9 and PA-9. Then  again.')
  })

  it('is idempotent: a second pass finds the slots it made and makes no more', () => {
    const root = html('<p>As PA-40 settled.</p>')
    nameSlots(root, ['PA-40'])
    root.querySelector('span[data-name]')!.textContent = 'PA-40 Building'
    expect(nameSlots(root, ['PA-40']).map((x) => x.name)).toEqual(['PA-40'])
    expect(root.querySelectorAll('span[data-name]')).toHaveLength(1)
  })

  it('makes none without names', () => {
    expect(nameSlots(html('<p>PA-9</p>'), [])).toEqual([])
  })
})
