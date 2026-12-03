// A test-only stand-in for the UI half of baton serve: it serves the built
// UI from web/dist, with index.html for any other path that does not start
// with /v1/, and forwards /v1/, /healthz and /readyz to a real baton serve.
// It sends appendix G10's content security policy, so the UI is tested under
// it. The end-to-end run uses it only while baton does not serve the UI
// itself (BATON_E2E_UI=auto finds out); baton then runs with --dev-origin
// set to this server's origin, as with Vite's development server.
import { createReadStream, statSync } from 'node:fs'
import { createServer, request, type IncomingMessage, type Server, type ServerResponse } from 'node:http'
import { extname, join, normalize, sep } from 'node:path'

// The server's policy (internal/httpapi.ContentSecurityPolicy), which the
// browser tests check every page against.
export const CSP = "default-src 'self'; img-src 'self' data: blob:; connect-src 'self'; form-action 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

const types: Record<string, string> = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.ico': 'image/x-icon',
  '.json': 'application/json',
  '.woff2': 'font/woff2',
  '.txt': 'text/plain; charset=utf-8',
}

function forwarded(path: string): boolean {
  return path.startsWith('/v1/') || path === '/v1' || path === '/healthz' || path === '/readyz'
}

export interface UIProxy {
  url: string
  close(): Promise<void>
}

/** Serves dist on port and forwards the API to target (baton's own URL). */
export function startUIProxy(dist: string, port: number, target: string): Promise<UIProxy> {
  const t = new URL(target)
  const server: Server = createServer((req, res) => {
    const path = (req.url ?? '/').split('?')[0]
    if (forwarded(path)) return forward(req, res, t)
    serveFile(dist, path, res)
  })
  return new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(port, '127.0.0.1', () => {
      resolve({
        url: `http://127.0.0.1:${port}`,
        close: () =>
          new Promise<void>((r) => {
            server.closeAllConnections()
            server.close(() => r())
          }),
      })
    })
  })
}

function forward(req: IncomingMessage, res: ServerResponse, t: URL) {
  const headers = { ...req.headers, host: t.host }
  const up = request({ host: t.hostname, port: t.port, method: req.method, path: req.url, headers }, (r) => {
    res.writeHead(r.statusCode ?? 502, r.headers)
    r.pipe(res)
  })
  up.on('error', () => {
    if (!res.headersSent) res.writeHead(502, { 'content-type': 'text/plain' })
    res.end('baton is not reachable')
  })
  // A browser that gives up on a long-poll ends the forwarded request too.
  res.on('close', () => up.destroy())
  req.pipe(up)
}

function serveFile(dist: string, path: string, res: ServerResponse) {
  let file = normalize(join(dist, decodeURIComponent(path)))
  if (!file.startsWith(dist.endsWith(sep) ? dist : dist + sep)) file = join(dist, 'index.html')
  let ok = false
  try {
    ok = statSync(file).isFile()
  } catch {
    ok = false
  }
  if (!ok) file = join(dist, 'index.html')
  const html = extname(file) === '.html'
  res.writeHead(200, {
    'content-type': types[extname(file)] ?? 'application/octet-stream',
    'content-security-policy': CSP,
    'referrer-policy': 'no-referrer',
    'x-content-type-options': 'nosniff',
    'cache-control': html ? 'no-store' : 'max-age=3600',
  })
  createReadStream(file).pipe(res)
}
