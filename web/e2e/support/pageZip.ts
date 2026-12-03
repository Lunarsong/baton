// A page's zip for an upload of the kind page (R400): each file stored as
// is, dated 1 January 1980, in the order given.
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

/** A zip of the files: a text or the bytes of each. */
export function pageZip(files: Record<string, string | Buffer>): Buffer {
  const parts: Buffer[] = []
  const central: Buffer[] = []
  let off = 0
  for (const [name, body] of Object.entries(files)) {
    const n = Buffer.from(name)
    const d = typeof body === 'string' ? Buffer.from(body) : body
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

/** The made-up page the specs open: two screens, a button between them, its own style and script, and the theme from #theme. */
export const CHECKOUT: Record<string, string> = {
  'index.html':
    '<!doctype html><html><head><meta charset="utf-8"><title>Checkout steps</title><link rel="stylesheet" href="style.css"></head><body><main class="wrap"><h1>Harbour Goods</h1><p id="screen">Shipping</p><button id="next" type="button">Continue to payment</button></main><script src="app.js"></script></body></html>\n',
  'style.css':
    'body{margin:0;font:15px system-ui,sans-serif;background:#f6f7f9;color:#15171b}.dark body{background:#15171b;color:#e8e9eb}.wrap{max-width:520px;margin:0 auto;padding:28px 20px}button{display:block;width:100%;height:44px;margin-top:18px;border:0;border-radius:8px;background:#8aa4ff;color:#111;font:inherit;font-weight:650}\n',
  'app.js':
    "document.documentElement.className = location.hash.indexOf('theme=dark') >= 0 ? 'dark' : 'light'\nvar screen = document.getElementById('screen')\nscreen.dataset.ran = 'yes'\ndocument.getElementById('next').addEventListener('click', function () { screen.textContent = 'Payment' })\n",
}
