// Starts a real baton serve for one test (plan section 9): a temporary data
// directory, a free loopback port, a fresh database on the chosen engine,
// and, while baton does not serve the UI itself, the test UI server in
// front of it.
import { execFile, spawn, type ChildProcess } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { binary, distDir, engine, uiMode, type Engine } from './env'
import { startUIProxy, type UIProxy } from './uiproxy'

const run = promisify(execFile)

export interface Baton {
  /** Where the browser goes: baton itself, or the test UI server. */
  url: string
  /** baton's own URL, its public_url: where API clients go. */
  apiUrl: string
  engine: Engine
  dataDir: string
  /** The PostgreSQL database's URL, on that engine. */
  databaseUrl?: string
  /** The setup link's token, from the file baton writes beside its data. */
  setupToken(): string
  log(): string
  /** Stops the server, does what is given while its data lies still, and starts it again at the same address. */
  restart(whileDown: () => void): Promise<void>
  stop(): Promise<void>
}

export interface StartOptions {
  demo?: boolean
  /**
   * The loopback name public_url names, 127.0.0.1 by default. baton still
   * listens on 127.0.0.1; localhost makes 127.0.0.1 another loopback name
   * for the same server, as `baton serve`'s default public_url does.
   */
  publicHost?: '127.0.0.1' | 'localhost'
  /**
   * Keep A13's default limits, 120 writes and 600 requests a minute a
   * credential. Otherwise both are at the maximum, so seeding never waits (R242).
   */
  defaultRates?: boolean
  /** A directory of CLI builds, given as BATON_CLI_DIR, which /cli/ serves. */
  cliDir?: string
}

/** `baton serve`'s largest --write-rate and --request-rate. */
export const RATE_MAX = '1000000'

/** A free TCP port on the loopback address. */
export function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const s = createServer()
    s.once('error', reject)
    s.listen(0, '127.0.0.1', () => {
      const a = s.address()
      const port = typeof a === 'object' && a ? a.port : 0
      s.close(() => resolve(port))
    })
  })
}

/** Runs one statement in the cluster BATON_TEST_PG_URL names. */
async function inCluster(sql: string): Promise<void> {
  const psql = process.env.PG_BIN ? join(process.env.PG_BIN, 'psql') : 'psql'
  await run(psql, ['-q', process.env.BATON_TEST_PG_URL!, '-c', sql])
}

/** The URL of the cluster's database name. */
function databaseURL(name: string): string {
  // The URL's host may be empty (a socket directory in ?host=), which URL rejects.
  const m = process.env.BATON_TEST_PG_URL!.match(/^([a-z]+:\/\/[^/?]*)(?:\/[^?]*)?(\?.*)?$/)
  if (!m) throw new Error('BATON_TEST_PG_URL is not a postgres:// URL')
  return `${m[1]}/${name}${m[2] ?? ''}`
}

/**
 * A migrated database for the tests' servers to start on copies of, which
 * takes a third of the time a start on an empty one does. The global setup
 * makes it, and names it in BATON_E2E_TEMPLATE; what this returns drops it.
 */
export async function makeTemplate(): Promise<() => Promise<void>> {
  const name = `e2e_template_${process.pid}_${Date.now().toString(36)}`
  const dir = mkdtempSync(join(tmpdir(), 'baton-e2e-'))
  await inCluster(`CREATE DATABASE "${name}"`)
  const drop = () => inCluster(`DROP DATABASE IF EXISTS "${name}" WITH (FORCE)`)
  try {
    await run(binary(), ['migrate', '--data', dir, '--database-url', databaseURL(name)], { env: { ...process.env, BATON_DATABASE_URL: '' } })
  } catch (e) {
    await drop()
    throw e
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
  process.env.BATON_E2E_TEMPLATE = name
  return drop
}

let dbCounter = 0

/** A fresh database, its URL, and what drops it. */
async function freshDatabase(): Promise<{ url: string; drop: () => Promise<void> }> {
  const name = `e2e_${process.pid}_${Date.now().toString(36)}_${dbCounter++}`
  const template = process.env.BATON_E2E_TEMPLATE
  await inCluster(`CREATE DATABASE "${name}"${template ? ` TEMPLATE "${template}"` : ''}`)
  return { url: databaseURL(name), drop: () => inCluster(`DROP DATABASE IF EXISTS "${name}" WITH (FORCE)`) }
}

export async function startBaton(opts: StartOptions = {}): Promise<Baton> {
  const eng = engine()
  const mode = uiMode()
  const dataDir = mkdtempSync(join(tmpdir(), 'baton-e2e-'))
  const port = await freePort()
  const apiUrl = `http://${opts.publicHost ?? '127.0.0.1'}:${port}`
  const proxyPort = mode === 'proxy' ? await freePort() : 0
  // The devices' addresses come as X-Forwarded-For from loopback, as from a
  // proxy the operator named: without --trusted-proxy the server would mark
  // each as named by a local process (finding r-11).
  const args = ['serve', '--data', dataDir, '--listen', `127.0.0.1:${port}`, '--public-url', apiUrl, '--trusted-proxy', '127.0.0.0/8', '--trusted-proxy', '::1']
  if (opts.demo) args.push('--demo')
  if (!opts.defaultRates) args.push('--write-rate', RATE_MAX, '--request-rate', RATE_MAX)
  if (mode === 'proxy') args.push('--dev-origin', `http://127.0.0.1:${proxyPort}`)
  const database = eng === 'postgres' ? await freshDatabase() : undefined
  const databaseUrl = database?.url
  if (databaseUrl) args.push('--database-url', databaseUrl)

  let output = ''
  let child: ChildProcess
  let exited: Promise<number | null>
  const startChild = async () => {
    const c = (child = spawn(binary(), args, { stdio: ['ignore', 'pipe', 'pipe'], env: { ...process.env, BATON_DATABASE_URL: '', BATON_CLI_DIR: opts.cliDir ?? '' } }))
    c.stdout?.on('data', (d) => (output += String(d)))
    c.stderr?.on('data', (d) => (output += String(d)))
    exited = new Promise<number | null>((r) => c.once('exit', (code) => r(code)))
    await waitReady(apiUrl, exited, () => output)
  }

  const stopChild = async () => {
    if (child.exitCode === null && child.signalCode === null) {
      child.kill('SIGTERM')
      const t = setTimeout(() => child.kill('SIGKILL'), 5000)
      await exited
      clearTimeout(t)
    }
  }

  try {
    await startChild()
  } catch (e) {
    await stopChild()
    await database?.drop()
    rmSync(dataDir, { recursive: true, force: true })
    throw e
  }

  let proxy: UIProxy | undefined
  if (mode === 'proxy') proxy = await startUIProxy(distDir, proxyPort, apiUrl)

  return {
    url: proxy?.url ?? apiUrl,
    apiUrl,
    engine: eng,
    dataDir,
    databaseUrl,
    setupToken() {
      const link = readFileSync(join(dataDir, 'setup-link'), 'utf8').trim()
      const i = link.indexOf('#')
      if (i < 0) throw new Error(`the setup-link file holds no token: ${link.slice(0, 40)}`)
      return link.slice(i + 1)
    },
    log: () => output,
    async restart(whileDown) {
      await stopChild()
      whileDown()
      await startChild()
    },
    async stop() {
      await proxy?.close()
      await stopChild()
      await database?.drop()
      rmSync(dataDir, { recursive: true, force: true })
    },
  }
}

async function waitReady(url: string, exited: Promise<number | null>, out: () => string): Promise<void> {
  const deadline = Date.now() + 60_000
  let gone = false
  void exited.then(() => (gone = true))
  while (Date.now() < deadline) {
    if (gone) throw new Error(`baton serve exited before it was ready:\n${out()}`)
    try {
      const r = await fetch(`${url}/readyz`)
      if (r.ok) return
    } catch {
      // Not listening yet.
    }
    await new Promise((r) => setTimeout(r, 100))
  }
  throw new Error(`baton serve was not ready within 60 s:\n${out()}`)
}
