// @vitest-environment jsdom
import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'
import { annotateLinks, evidenceWhere, kindWords, pathEnd, whereName, whereOpens } from './where'

describe('whereOpens (ui_link_where)', () => {
  it('says a loopback host opens only on the computer that runs it', () => {
    for (const href of ['http://127.0.0.1:8765/gift-cards.html', 'http://127.4.5.6/', 'http://[::1]:8080/x', 'http://localhost:5173/', 'http://app.localhost/', 'http://[::ffff:127.0.0.1]/', 'http://0.0.0.0:8080/', 'http://[::]:3000/']) {
      expect(whereOpens(href), href).toMatchObject({ kind: 'loopback', note: 'only on the computer that runs it' })
    }
    expect(whereOpens('http://127.0.0.1:8765/a')?.host).toBe('127.0.0.1:8765')
    expect(whereOpens('http://[::1]:8080/x')?.host).toBe('[::1]:8080')
  })

  it('says a private range opens only on its local network', () => {
    for (const href of ['http://10.0.4.12:3000/checkout', 'http://172.16.0.1/', 'http://172.31.255.254/', 'http://192.168.1.20:5173/', 'http://[fc00::1]/', 'http://[fd12:3456::1]:80/', 'http://169.254.10.1/', 'http://[fe80::1]/']) {
      expect(whereOpens(href), href).toMatchObject({ kind: 'local', note: 'only on its local network' })
    }
  })

  it('says a mesh network’s shared range, and a name no public server answers, open only on its local network', () => {
    for (const href of ['http://100.64.0.1/', 'http://100.101.102.103:8765/x', 'http://100.127.255.254/', 'http://devbox:3000/', 'http://box.local/', 'http://Box.Local./', 'http://ci.internal/runs/1', 'http://nas.lan/', 'http://printer.home.arpa/']) {
      expect(whereOpens(href), href).toMatchObject({ kind: 'local', note: 'only on its local network' })
    }
    expect(whereOpens('http://devbox:3000/')?.host).toBe('devbox:3000')
    for (const href of ['http://100.63.255.255/', 'http://100.128.0.1/', 'https://local.example.com/', 'https://example.lanes.dev/', 'https://internal.example.org/']) {
      expect(whereOpens(href), href).toMatchObject({ kind: 'public', note: '' })
    }
  })

  it('shows any other host alone', () => {
    for (const href of ['https://docs.example.com/checkout/terms', 'http://172.15.0.1/', 'http://172.32.0.1/', 'http://192.169.0.1/', 'http://11.0.0.1/', 'http://[2001:db8::1]/', 'http://[fe00::1]/', 'https://localhost.example.com/']) {
      expect(whereOpens(href), href).toMatchObject({ kind: 'public', note: '' })
    }
  })

  it('shows the host the address goes to, after any user information', () => {
    expect(whereOpens('http://127.0.0.1:8765@other.example/x')).toMatchObject({ host: 'other.example', kind: 'public' })
    expect(whereOpens('http://docs.example.com:pw@127.0.0.1:8765/')).toMatchObject({ host: '127.0.0.1:8765', kind: 'loopback' })
  })

  it('reads an address only as the URL parser does', () => {
    // Other spellings of loopback are parsed to it.
    expect(whereOpens('http://2130706433/')).toMatchObject({ host: '127.0.0.1', kind: 'loopback' })
    expect(whereOpens('http://0x7f.1/')).toMatchObject({ kind: 'loopback' })
    expect(whereOpens('tel:+15550100')).toBeUndefined()
    expect(whereOpens('not an address')).toBeUndefined()
  })
})

describe('whereName', () => {
  it('names the host, where it opens and the new tab', () => {
    expect(whereName(whereOpens('https://docs.example.com/x'))).toBe(' (on docs.example.com; opens in a new tab)')
    expect(whereName(whereOpens('http://127.0.0.1:8765/x'))).toBe(' (on 127.0.0.1:8765, only on the computer that runs it; opens in a new tab)')
    expect(whereName(whereOpens('http://10.0.4.12:3000/checkout'), true)).toBe(' (only on its local network; opens in a new tab)')
    expect(whereName(whereOpens('https://git.example.com/x'), true)).toBe(' (opens in a new tab)')
  })
})

describe('evidence (ui_link_where)', () => {
  it('shows its kind, its host and the end of its path', () => {
    expect(kindWords('pull_request')).toBe('Pull request')
    expect(kindWords('branch')).toBe('Branch')
    expect(kindWords('ci_run')).toBe('CI run')
    expect(evidenceWhere('https://git.example.com/shop/web/tree/gift-card-layouts')).toBe('git.example.com › …/gift-card-layouts')
    expect(evidenceWhere('https://git.example.com/shop/web/pull/48')).toBe('git.example.com › …/pull/48')
    expect(evidenceWhere('https://ci.example.org/runs/9120?x=1#y')).toBe('ci.example.org › /runs/9120')
    expect(evidenceWhere('https://ci.example.org/')).toBe('ci.example.org')
    expect(evidenceWhere('http://127.0.0.1:8765@other.example/a/b/layouts')).toBe('other.example › …/layouts')
    expect(pathEnd('https://h.example/a/b/v1')).toBe('…/b/v1')
  })
})

describe('annotateLinks (ui_link_where)', () => {
  const dom = (html: string) => {
    const d = document.createElement('div')
    d.innerHTML = html
    return d
  }

  it('shows each link’s host and where it opens, and says so in its name', () => {
    const d = dom(annotateLinks(renderMarkdown('In [the mock-up](http://127.0.0.1:8765/gift-cards.html) and [the spec](https://docs.example.com/terms).')))
    const [mock, spec] = [...d.querySelectorAll('a')]
    expect(mock.textContent).toBe('the mock-up (on 127.0.0.1:8765, only on the computer that runs it; opens in a new tab)')
    expect(mock.nextElementSibling?.getAttribute('data-link-host')).toBe('')
    expect(mock.nextElementSibling?.textContent).toBe('127.0.0.1:8765')
    expect(mock.nextElementSibling?.nextElementSibling?.textContent).toBe('only on the computer that runs it')
    expect(spec.textContent).toBe('the spec (on docs.example.com; opens in a new tab)')
    expect(spec.nextElementSibling?.textContent).toBe('docs.example.com')
    expect(spec.nextElementSibling?.nextElementSibling).toBeNull()
    // What is added for the eye is hidden from screen readers; the ↗ too.
    expect(d.querySelectorAll('[data-link-host][aria-hidden="true"], [data-link-where][aria-hidden="true"]')).toHaveLength(3)
    expect(mock.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true')
  })

  it('shows the parsed host, never the one the words name', () => {
    const d = dom(annotateLinks(renderMarkdown('[127.0.0.1:8765](http://127.0.0.1:8765@other.example/x)')))
    expect(d.querySelector('[data-link-host]')?.textContent).toBe('other.example')
    expect(d.querySelector('[data-link-where]')).toBeNull()
  })

  it('names a bare address’s host once, in its words', () => {
    const d = dom(annotateLinks(renderMarkdown('The staging checkout: http://10.0.4.12:3000/checkout')))
    const a = d.querySelector('a')!
    expect(a.textContent).toBe('http://10.0.4.12:3000/checkout (only on its local network; opens in a new tab)')
    expect(d.querySelector('[data-link-host]')).toBeNull()
    expect(d.querySelector('[data-link-where]')?.textContent).toBe('only on its local network')
  })

  it('names an image’s host once, after its link', () => {
    const d = dom(annotateLinks(renderMarkdown('![Receipt](https://files.example.com/r.png)')))
    const a = d.querySelector('a[data-image-link]')!
    expect(a.textContent).toBe('image: Receipt (on files.example.com; opens in a new tab)')
    expect(d.querySelector('[data-link-host]')?.textContent).toBe('files.example.com')
  })
})
