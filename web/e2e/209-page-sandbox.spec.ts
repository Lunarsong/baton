// R400, R402: a page served at /pages/{token}/ runs apart from the
// person's session. The page is a real upload of the kind page and its
// address a real attachment.page_link. Baton's ticket page frames it twice,
// with the viewer's sandbox attribute and with none (the header alone). In
// each it has an opaque origin, reads no cookie and no storage, runs its
// own script and style, and loads nothing else: every request it makes is
// for its own files, and an outside address is never asked by a fetch, an
// image or a form (WebRTC, which no page policy closes, is not probed
// here; R404). Opened alone in a tab it is refused in plain words and runs
// nothing.
import { want } from './support/api'
import { key, newTicket } from './support/ticket'
import { expect, test } from './support/fixtures'

const crcTable = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})

function crc32(b: Buffer): number {
  let c = 0xffffffff
  for (const x of b) c = crcTable[(c ^ x) & 0xff]! ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

/** A zip of the files, stored, dated 1 January 1980. */
function zipOf(files: Record<string, string>): Buffer {
  const parts: Buffer[] = []
  const central: Buffer[] = []
  let off = 0
  for (const [name, text] of Object.entries(files)) {
    const n = Buffer.from(name)
    const d = Buffer.from(text)
    const crc = crc32(d)
    const local = Buffer.alloc(30)
    local.writeUInt32LE(0x04034b50, 0)
    local.writeUInt16LE(20, 4)
    local.writeUInt16LE(0x21, 12)
    local.writeUInt32LE(crc, 14)
    local.writeUInt32LE(d.length, 18)
    local.writeUInt32LE(d.length, 22)
    local.writeUInt16LE(n.length, 26)
    const cd = Buffer.alloc(46)
    cd.writeUInt32LE(0x02014b50, 0)
    cd.writeUInt16LE(20, 4)
    cd.writeUInt16LE(20, 6)
    cd.writeUInt16LE(0x21, 14)
    cd.writeUInt32LE(crc, 16)
    cd.writeUInt32LE(d.length, 20)
    cd.writeUInt32LE(d.length, 24)
    cd.writeUInt16LE(n.length, 28)
    cd.writeUInt32LE(off, 42)
    parts.push(local, n, d)
    central.push(cd, n)
    off += 30 + n.length + d.length
  }
  const dir = Buffer.concat(central)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt16LE(central.length / 2, 8)
  end.writeUInt16LE(central.length / 2, 10)
  end.writeUInt32LE(dir.length, 12)
  end.writeUInt32LE(off, 16)
  return Buffer.concat([...parts, dir, end])
}

const OUTSIDE = 'https://outside.example'
// The probe: what the page's script can reach. Each line notes what
// happened, never a value read.
const PROBE_JS = `(async()=>{const o={violations:[]};const T=new URLSearchParams(location.search).get('t')
document.addEventListener('securitypolicyviolation',(e)=>o.violations.push(e.violatedDirective))
o.origin=String(self.origin)
try{o.cookie='read '+document.cookie.length}catch(e){o.cookie='threw '+e.name}
try{o.storage='open '+localStorage.length}catch(e){o.storage='threw '+e.name}
o.ownCss=getComputedStyle(document.body).backgroundColor;o.ownScript='ran'
try{const r=await fetch('/v1/tickets/'+T,{credentials:'include'});o.fetch='status '+r.status}catch(e){o.fetch='refused '+e.name}
o.img=await new Promise((res)=>{const i=new Image();i.onload=()=>res('loaded');i.onerror=()=>res('blocked');i.src='/v1/tickets/'+T})
try{const r=await fetch('/v1/tickets/'+T+'/claim/release',{method:'POST',mode:'no-cors',credentials:'include',headers:{'content-type':'text/plain'},body:'{}'});o.post='sent, '+r.type}catch(e){o.post='refused '+e.name}
try{await fetch('${OUTSIDE}/x',{mode:'no-cors'});o.outside='sent'}catch(e){o.outside='refused '+e.name}
o.outsideImg=await new Promise((res)=>{const i=new Image();i.onload=()=>res('loaded');i.onerror=()=>res('blocked');i.src='${OUTSIDE}/i.png'})
if(self!==top){try{top.location.href='/';o.top='no error'}catch(e){o.top='threw '+e.name}}
await new Promise((r)=>setTimeout(r,200))
document.getElementById('out').textContent=JSON.stringify(o)})()
`
const PAGE = {
  'index.html': '<!doctype html><html><head><meta charset="utf-8"><title>Probe</title><link rel="stylesheet" href="probe.css"></head><body><pre id="out"></pre><script src="probe.js"></script></body></html>\n',
  'probe.css': 'body { background: rgb(1, 2, 3); }\n',
  'probe.js': PROBE_JS,
}

test('a page runs in a sandbox apart from the session, framed, and is refused alone @desktop @webkit', async ({ lead, leadPage, browser, browserName }) => {
  test.setTimeout(120_000)
  const tk = await newTicket(lead.web, 'Probe')
  const up = want(await lead.web.upload(tk, { name: 'probe.zip', bytes: zipOf(PAGE), type: 'application/zip' }, { kind: 'page', idempotency_key: key('page') }), 201, 'attachment.upload page')
  const id = up.attachment.id as string
  const link = want(await lead.web.call('POST', `/v1/tickets/${tk}/attachments/${id}/page_link`), 200, 'attachment.page_link') as { url: string; title: string }
  expect(link.title).toBe('Probe')
  await leadPage.goto('/')
  const origin = new URL(leadPage.url()).origin
  const ctx = await browser.newContext({ storageState: await leadPage.context().storageState(), baseURL: origin, serviceWorkers: 'block' })
  const outside: string[] = []
  await ctx.route(`${OUTSIDE}/**`, async (route) => {
    outside.push(route.request().url())
    await route.fulfill({ status: 204 })
  })
  // Every request of a page's document that got an answer, by its address (one the policy blocks fails unanswered).
  const asked: string[] = []
  ctx.on('requestfinished', (r) => {
    const f = r.frame()
    const from = f ? f.url() : ''
    if (from.includes('/pages/') && !r.isNavigationRequest()) asked.push(new URL(r.url()).pathname)
  })
  const page = await ctx.newPage()
  await page.goto(`/t/${tk}`)
  await expect(page.getByRole('heading', { name: 'Probe' })).toBeVisible()
  expect(await page.evaluate((t) => fetch(`/v1/tickets/${t}`).then((r) => r.status), tk), 'Baton’s own read carries the session').toBe(200)
  await page.evaluate((src) => {
    const framed = document.createElement('iframe')
    framed.setAttribute('sandbox', 'allow-scripts')
    framed.setAttribute('referrerpolicy', 'no-referrer')
    framed.name = 'framed'
    framed.src = src
    const bare = document.createElement('iframe')
    bare.name = 'bare'
    bare.src = src
    document.body.append(framed, bare)
  }, `${link.url}?t=${tk}`)
  // Polled by time: Chromium gives an offscreen frame of another origin no animation frames.
  const result = async (name: string) => {
    await expect.poll(() => !!page.frames().find((x) => x.name() === name && x.url().includes('/pages/')), { timeout: 15_000 }).toBe(true)
    const f = page.frames().find((x) => x.name() === name)!
    await f.waitForFunction(() => document.getElementById('out')?.textContent, undefined, { timeout: 15_000, polling: 100 })
    return JSON.parse((await f.locator('#out').textContent())!)
  }
  const framed = await result('framed')
  const bare = await result('bare')
  const tab = await ctx.newPage()
  const tabRes = await tab.goto(`${link.url}?t=${tk}`)
  await tab.waitForTimeout(1000)
  const alone = { status: tabRes?.status(), text: ((await tab.locator('body').textContent()) ?? '').trim(), ran: await tab.locator('#out').count() }
  await page.waitForTimeout(1000)
  const topAfter = new URL(page.url()).pathname
  await ctx.close()
  console.log(`page-probe ${browserName} ${JSON.stringify({ framed, bare, alone, topAfter, asked, outside })}`)
  expect(alone, 'alone in a tab the page is refused and runs nothing (R402)').toEqual({ status: 403, text: 'Open this page from its ticket in Baton.', ran: 0 })
  for (const [what, r] of Object.entries({ framed, bare })) {
    expect(r.origin, what).toBe('null')
    expect(r.cookie, what).toMatch(/^threw/)
    expect(r.storage, what).toMatch(/^threw/)
    expect(r.ownScript, what).toBe('ran')
    expect(r.ownCss, what).toBe('rgb(1, 2, 3)')
    expect(r.fetch, what).toMatch(/^refused/)
    expect(r.img, what).toBe('blocked')
    expect(r.post, what).toMatch(/^refused/)
    expect(r.outside, what).toMatch(/^refused/)
    expect(r.outsideImg, what).toBe('blocked')
    expect(r.violations, what).toEqual(expect.arrayContaining(['connect-src', 'img-src']))
  }
  expect(framed.top).toMatch(/^threw/)
  expect(bare.top).toMatch(/^threw/)
  expect(topAfter, 'the page did not move Baton’s page').toBe(`/t/${tk}`)
  const own = new URL(link.url, origin).pathname
  expect(asked.filter((p) => !p.startsWith(own)), 'every answer a page got was one of its own files').toEqual([])
  expect(outside, 'no outside address was asked').toEqual([])
})
