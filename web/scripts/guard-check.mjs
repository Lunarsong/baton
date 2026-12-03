// Shows that each UI behaviour's unit test fails when the guard that enforces
// it is switched off: the spike's guard pattern (plan section 9), for the
// guards src/lib/guard.ts declares. The Go packages' cases are run by
// scripts/guard-check.sh; this file is named ui-guardcases.txt so that that
// script, which builds a Go package from every guardcases.txt, skips it.
//
//   npm run guard-check
//
// Each line of ui-guardcases.txt reads
//
//   EXPECT GUARDS FILE TEST
//
//   EXPECT  fail, or pass (the guard is redundant there)
//   GUARDS  comma-separated guard names, switched off together
//   FILE    the test file, as src/lib/board.test.ts
//   TEST    the rest of the line: the name of a describe block, or of a
//           test as "describe > test", matched against the start of each
//           test's full name; a case that matches no test is an error
//
// It runs every unit test with every guard on (all must pass), checks that
// every case names a declared guard and every declared guard has a case,
// then runs each case with its guards off and prints one line per case. It
// exits 1 if any case differs from its expectation.
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const web = fileURLToPath(new URL('..', import.meta.url))
const vitest = join(web, 'node_modules', '.bin', 'vitest')

function readCases() {
  const cases = []
  const lines = readFileSync(join(web, 'ui-guardcases.txt'), 'utf8').split('\n')
  lines.forEach((raw, i) => {
    const line = raw.trim()
    if (line === '' || line.startsWith('#')) return
    const m = line.match(/^(fail|pass)\s+(\S+)\s+(\S+)\s+(.+)$/)
    if (!m) {
      console.error(`ui-guardcases.txt:${i + 1}: want EXPECT GUARDS FILE TEST: ${line}`)
      process.exit(2)
    }
    cases.push({ expect: m[1], guards: m[2].split(','), file: m[3], test: m[4] })
  })
  return cases
}

function walk(dir) {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n)
    return statSync(p).isDirectory() ? walk(p) : [p]
  })
}

function declaredGuards() {
  const names = new Set()
  for (const f of walk(join(web, 'src'))) {
    if (!/\.tsx?$/.test(f) || /\.test\.tsx?$/.test(f)) continue
    for (const m of readFileSync(f, 'utf8').matchAll(/\bguard\(\s*'([a-z0-9_]+)'/g)) names.add(m[1])
  }
  return names
}

function escapeRegExp(s) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

function run(args, env) {
  const r = spawnSync(vitest, ['run', '--reporter=dot', ...args], {
    cwd: web,
    env: { ...process.env, ...env },
    encoding: 'utf8',
  })
  return { ok: r.status === 0, out: `${r.stdout}${r.stderr}` }
}

function firstFailure(out) {
  const line = out.split('\n').find((l) => /AssertionError|Error:|expected/i.test(l))
  return (line ?? '').trim().slice(0, 100)
}

const cases = readCases()
const declared = declaredGuards()
let status = 0
for (const c of cases) {
  for (const g of c.guards) {
    if (!declared.has(g)) {
      console.error(`guard-check: ${g} is not declared in src (guard('${g}', …))`)
      status = 1
    }
  }
}
const covered = new Set(cases.flatMap((c) => c.guards))
for (const g of declared) {
  if (!covered.has(g)) {
    console.error(`guard-check: ${g} is declared but has no case in ui-guardcases.txt`)
    status = 1
  }
}
if (status !== 0) process.exit(status)

const all = run([], { BATON_GUARD_OFF: '' })
if (!all.ok) {
  console.error('guard-check: the unit tests fail with every guard on:')
  console.error(all.out)
  process.exit(1)
}

const row = (cells) => cells.map((c, i) => String(c).padEnd([8, 6, 6, 26, 56][i] ?? 0)).join(' | ')
console.log(row(['result', 'expect', 'got', 'guards off', 'test', 'first failure']))
for (const c of cases) {
  const r = run([c.file, '-t', `^${escapeRegExp(c.test)}`], { BATON_GUARD_OFF: c.guards.join(',') })
  const none = /Tests\s+(\d+) skipped \((\d+)\)/.exec(r.out)
  if (r.ok && none && none[1] === none[2]) {
    status = 1
    console.log(row(['MISMATCH', c.expect, 'none', c.guards.join(','), `${c.file} ${c.test}`, 'matched no test']))
    continue
  }
  const got = r.ok ? 'pass' : 'fail'
  const ok = got === c.expect
  if (!ok) status = 1
  console.log(row([ok ? 'ok' : 'MISMATCH', c.expect, got, c.guards.join(','), `${c.file} ${c.test}`, r.ok ? '' : firstFailure(r.out)]))
}
console.log(status === 0 ? `guard-check: ${cases.length} cases as expected` : 'guard-check: some cases differ from their expectation')
process.exit(status)
