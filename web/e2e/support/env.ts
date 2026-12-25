// What the end-to-end run is configured with, from the environment. The
// global setup fills the BATON_E2E_* variables it finds missing; workers
// inherit them.
//
//   BATON_BIN          a baton binary to test; otherwise the global setup
//                      builds one from this checkout, after the UI build
//   BATON_E2E_ENGINE   sqlite (default) or postgres; postgres is the
//                      default when BATON_TEST_PG_URL is set, and needs it
//   BATON_TEST_PG_URL  the cluster scripts/with-postgres.sh starts; each test
//                      gets a fresh database in it, dropped when it ends
//   BATON_E2E_UI       auto (default), direct or proxy: whether the browser
//                      talks to baton itself, or to a small test server that
//                      serves web/dist and forwards /v1 to baton (for a
//                      server that does not serve the UI yet)
//   BATON_E2E_BUILD    1 rebuilds web/dist even when it holds a build
import { fileURLToPath } from 'node:url'

export const webDir = fileURLToPath(new URL('../..', import.meta.url))
export const repoDir = fileURLToPath(new URL('../../..', import.meta.url))
export const distDir = fileURLToPath(new URL('../../dist', import.meta.url))

export type Engine = 'sqlite' | 'postgres'
export type UIMode = 'direct' | 'proxy'

export function engine(): Engine {
  const e = process.env.BATON_E2E_ENGINE ?? (process.env.BATON_TEST_PG_URL ? 'postgres' : 'sqlite')
  if (e !== 'sqlite' && e !== 'postgres') throw new Error(`BATON_E2E_ENGINE must be sqlite or postgres, not ${e}`)
  if (e === 'postgres' && !process.env.BATON_TEST_PG_URL) {
    throw new Error('BATON_E2E_ENGINE=postgres needs BATON_TEST_PG_URL: run under scripts/with-postgres.sh')
  }
  return e
}

/** The binary the tests start; set by the global setup. */
export function binary(): string {
  const b = process.env.BATON_E2E_BIN ?? process.env.BATON_BIN
  if (!b) throw new Error('no baton binary: the global setup sets BATON_E2E_BIN')
  return b
}

/** Whether the browser talks to baton directly; set by the global setup. */
export function uiMode(): UIMode {
  const m = process.env.BATON_E2E_UI_MODE
  if (m !== 'direct' && m !== 'proxy') throw new Error('BATON_E2E_UI_MODE is not set: the global setup sets it')
  return m
}
