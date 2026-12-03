// A tall made-up screenshot for the picture specs (238, 239): a page of
// rows 1280 pixels wide and 5,200 tall, a dark side bar down its left and a
// coloured band every 400 rows, encoded here so no fixture is committed.
import { deflateSync } from 'node:zlib'
import type { UploadFile } from './api'

const CRC = Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c >>> 0
})
function crc(b: Buffer): number {
  let c = 0xffffffff
  for (const x of b) c = CRC[(c ^ x) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}
function chunk(type: string, data: Buffer): Buffer {
  const head = Buffer.alloc(8)
  head.writeUInt32BE(data.length, 0)
  head.write(type, 4, 'latin1')
  const tail = Buffer.alloc(4)
  tail.writeUInt32BE(crc(Buffer.concat([head.subarray(4), data])), 0)
  return Buffer.concat([head, data, tail])
}

export const TALL = { w: 1280, h: 5200 }

/** The tall screenshot as an upload takes it. */
export function tallScreenshot(name = 'order-10482.png'): UploadFile {
  const { w, h } = TALL
  const raw = Buffer.alloc((w * 3 + 1) * h)
  for (let y = 0; y < h; y++) {
    const o = y * (w * 3 + 1)
    const band = Math.floor(y / 400)
    for (let x = 0; x < w; x++) {
      let c = [243, 244, 247]
      if (x < 180) c = [30, 34, 44]
      else if (y % 400 < 40) c = [40 + band * 15, 120, 200 - band * 10]
      else if (y % 40 === 0 || (x > 900 && x < 904)) c = [214, 218, 224]
      raw.set(c, o + 1 + x * 3)
    }
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(w, 0)
  ihdr.writeUInt32BE(h, 4)
  ihdr.set([8, 2, 0, 0, 0], 8)
  const bytes = Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), chunk('IHDR', ihdr), chunk('IDAT', deflateSync(raw)), chunk('IEND', Buffer.alloc(0))])
  return { name, bytes, type: 'image/png' }
}
