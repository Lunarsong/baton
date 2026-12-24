// Runs once before the end-to-end tests: builds the UI when web/dist holds
// no build (or BATON_E2E_BUILD=1), then a baton binary that embeds it
// (unless BATON_BIN names one), then starts one throwaway server to find out
// whether baton serves the UI itself or the test UI server must stand in
// front of it (BATON_E2E_UI=auto). On PostgreSQL it makes the migrated
// database the tests' servers start on copies of. Workers inherit what it
// sets. What it returns runs after the tests: it removes the binary it
// built, the files the tests wrote (BATON_E2E_FILES) and that database.
import { execFileSync } from 'node:child_process'
import { existsSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { distDir, engine, repoDir, webDir } from './env'
import { makeTemplate, startBaton } from './server'

export default async function globalSetup() {
  const eng = engine()
  if (process.env.BATON_E2E_BUILD === '1' || !existsSync(join(distDir, 'index.html'))) {
    execFileSync('npm', ['run', 'build'], { cwd: webDir, stdio: 'inherit' })
  }
  let built = ''
  if (!process.env.BATON_BIN && !process.env.BATON_E2E_BIN) {
    built = mkdtempSync(join(tmpdir(), 'baton-e2e-bin-'))
    const bin = join(built, 'baton')
    execFileSync('go', ['build', '-o', bin, './cmd/baton'], { cwd: repoDir, stdio: 'inherit' })
    process.env.BATON_E2E_BIN = bin
  }

  const files = mkdtempSync(join(tmpdir(), 'baton-e2e-files-'))
  process.env.BATON_E2E_FILES = files
  const dropTemplate = eng === 'postgres' ? await makeTemplate() : undefined

  const want = process.env.BATON_E2E_UI ?? 'auto'
  if (want === 'direct' || want === 'proxy') {
    process.env.BATON_E2E_UI_MODE = want
  } else {
    process.env.BATON_E2E_UI_MODE = 'direct'
    const b = await startBaton()
    try {
      process.env.BATON_E2E_UI_MODE = (await servesUI(b.apiUrl)) ? 'direct' : 'proxy'
    } finally {
      await b.stop()
    }
  }
  console.log(`e2e: engine ${eng}; the browser talks to ${process.env.BATON_E2E_UI_MODE === 'direct' ? 'baton serve directly' : 'the test UI server in front of baton serve'}`)
  return async () => {
    if (built) rmSync(built, { recursive: true, force: true })
    rmSync(files, { recursive: true, force: true })
    await dropTemplate?.()
  }
}

/** Whether baton answers a UI path with the built UI's page. */
async function servesUI(url: string): Promise<boolean> {
  try {
    const r = await fetch(`${url}/w/BASIC/board`)
    const body = await r.text()
    return r.ok && (r.headers.get('content-type') ?? '').startsWith('text/html') && body.includes('id="root"')
  } catch {
    return false
  }
}
