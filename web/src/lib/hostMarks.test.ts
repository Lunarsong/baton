// @vitest-environment jsdom
// R209 (BAT-29): a path marked with its host renders as its slot, kept as
// typed; a refusal of local paths alone offers to mark them, a home path
// with its home variable; marking and the portable form rewrite the draft.
import { describe, expect, it } from 'vitest'
import type { ProblemDoc } from '../api/client'
import { allowEffect, markPlace } from '../pages/AdminLint'
import { homeForm, markOffer, markPaths, writePortable } from './hostMarks'
import { hostMarks, plainText, renderMarkdown } from './markdown'

const SCRIPT = String.raw`C:\Users\sam\Dev\tools\clean-captures.ps1`
const DRIVE = String.raw`D:\captures\run-3`
const BODY = `qa, please run ${SCRIPT} on win-1. It empties ${DRIVE}.`

/** A redaction_lint refusal of the body's matches, listing hosts. */
function refusal(matches: { rule: string; start: number; end: number; field?: string }[], extra: Record<string, unknown> = { hosts: ['win-1'] }): ProblemDoc {
  return { type: 'about:blank', title: 'Unprocessable', status: 422, code: 'redaction_lint', detail: 'x', fix: 'y', retryable: false, matches: matches.map((m) => ({ field: 'body', ...m })), ...extra }
}
const at = (s: string) => [...BODY].join('').indexOf(s)
const home = { rule: 'home-path', start: at(SCRIPT), end: at(SCRIPT) + SCRIPT.length }
const drive = { rule: 'abs-path', start: at(DRIVE), end: at(DRIVE) + DRIVE.length }

describe('renderMarkdown host marks', () => {
  it('renders a marked path as its slot, the path as typed and its host, the sentence going on', () => {
    const html = renderMarkdown(String.raw`Run [C:\Users\sam\.ssh\config](host:win-1) then stop.`).trim()
    expect(html).toBe(String.raw`<p>Run <span data-host="win-1">C:\Users\sam\.ssh\config</span> then stop.</p>`)
  })
  it('keeps a mark in a code span as code, and another scheme as typed', () => {
    expect(renderMarkdown('`[C:\\x](host:win-1)`').trim()).toBe('<p><code>[C:\\x](host:win-1)</code></p>')
    expect(renderMarkdown('[x](hosts:win-1)').trim()).toBe('<p>[x](hosts:win-1)</p>')
  })
  it('keeps a path holding markup, a quote or an ampersand as its text, never as markup', () => {
    const path = String.raw`C:\a<b>x</b><a href="https://example.com">y</a>&"q`
    const div = document.createElement('div')
    div.innerHTML = renderMarkdown(`[${path}](host:win-1)`)
    expect(div.querySelector('span[data-host]')?.textContent).toBe(path)
    expect(div.querySelector('b, a')).toBeNull()
  })
  it('reads the marks of a text, and its plain text keeps the path', () => {
    expect(hostMarks(`[${DRIVE}](host:win-1) and [/srv/a](host:box-b)`)).toEqual([
      { path: DRIVE, host: 'win-1' },
      { path: '/srv/a', host: 'box-b' },
    ])
    expect(plainText(`Run [${DRIVE}](host:win-1).`)).toBe(`Run ${DRIVE}.`)
  })
  it('reads no mark in a code span or code block, as the server (lint.Marks, mdref.Code) reads none', () => {
    const mark = String.raw`[C:\x](host:win-1)`
    for (const code of [`Run \`${mark}\` now.`, `Run \`\`a ${mark} b\`\` now.`, `Run\n\n\`\`\`\n${mark}\n\`\`\`\n`, `> ~~~ps1\n> ${mark}\n> ~~~\n`, `Run\n\n    ${mark}\n`, `- item\n\n  \`\`\`\n  ${mark}\n  \`\`\`\n`]) {
      expect(hostMarks(code), code).toEqual([])
    }
    for (const text of [`Run ${mark} and \`code\`.`, `1.  item\n\n    ${mark}\n`]) {
      expect(hostMarks(text), text).toEqual([{ path: 'C:\\x', host: 'win-1' }])
    }
    expect(hostMarks('[a `b](host:win-1)` c')).toEqual([{ path: 'a `b', host: 'win-1' }])
  })
  it('reads a mark whose [ is escaped as text, as the server (lint.Marks) reads no mark there', () => {
    const text = String.raw`Run \[C:\x](host:win-1) or \\[D:\y](host:win-1), not \\\[E:\z](host:win-1).`
    expect(hostMarks(text)).toEqual([{ path: 'D:\\y', host: 'win-1' }])
    expect(renderMarkdown(String.raw`Run \[C:\x](host:win-1).`).trim()).toBe(String.raw`<p>Run [C:\x](host:win-1).</p>`)
  })
})

describe('markOffer', () => {
  it('offers each refused path once, a home path with its home variable, and the hosts', () => {
    expect(markOffer(refusal([home, drive]), BODY)).toEqual({
      paths: [{ path: SCRIPT, home: String.raw`%USERPROFILE%\Dev\tools\clean-captures.ps1` }, { path: DRIVE, home: undefined }],
      hosts: ['win-1'],
    })
  })
  it('offers nothing when another rule refused too, a match was left out, or there is no host', () => {
    expect(markOffer(refusal([home, { rule: 'jwt', start: 0, end: 2 }]), BODY)).toBeNull()
    expect(markOffer(refusal([home], { hosts: ['win-1'], omitted: 3 }), BODY)).toBeNull()
    expect(markOffer(refusal([home], { hosts: [] }), BODY)).toBeNull()
    expect(markOffer(refusal([home], {}), BODY)).toBeNull()
    expect(markOffer(refusal([{ ...home, field: 'title' }]), BODY)).toBeNull()
  })
})

describe('homeForm', () => {
  it('writes a home path from its home folder’s variable in the host’s own form, and nothing else', () => {
    expect(homeForm(String.raw`C:\Users\sam\x`)).toBe(String.raw`%USERPROFILE%\x`)
    expect(homeForm('/Users/sam/proj/a.log')).toBe('$HOME/proj/a.log')
    expect(homeForm('/home/sam/b.log')).toBe('$HOME/b.log')
    expect(homeForm('c:/Users/sam/x')).toBe('%USERPROFILE%/x')
    expect(homeForm(String.raw`D:\Users\sam\x`)).toBe(String.raw`%USERPROFILE%\x`)
    expect(homeForm(String.raw`C:\Documents and Settings\sam\x`)).toBe(String.raw`%USERPROFILE%\x`)
    expect(homeForm('~sam/proj/a.log')).toBe('$HOME/proj/a.log')
    expect(homeForm('/mnt/c/Users/sam/x')).toBeUndefined()
    expect(homeForm('/srv/app/logs')).toBeUndefined()
    expect(homeForm(DRIVE)).toBeUndefined()
  })
})

describe('markPaths', () => {
  it('marks every written-out path on the host, leaving a marked one as it is', () => {
    expect(markPaths(BODY, [SCRIPT, DRIVE], 'win-1')).toBe(`qa, please run [${SCRIPT}](host:win-1) on win-1. It empties [${DRIVE}](host:win-1).`)
    const once = `[${DRIVE}](host:win-1) and ${DRIVE}`
    expect(markPaths(once, [DRIVE], 'win-1')).toBe(`[${DRIVE}](host:win-1) and [${DRIVE}](host:win-1)`)
  })
  it('marks a path with spaces whole, the one path the server reads, and names its stored form', () => {
    const spaced = String.raw`C:\Users\sam\My Documents\x.txt`
    const marked = markPaths(String.raw`Open ${spaced} and C:\Program Files\tool\run.exe.`, [spaced, String.raw`C:\Program Files\tool\run.exe`], 'win-1')
    expect(marked).toBe(String.raw`Open [C:\Users\sam\My Documents\x.txt](host:win-1) and [C:\Program Files\tool\run.exe](host:win-1).`)
    expect(hostMarks(marked).map((m) => m.path)).toEqual([spaced, String.raw`C:\Program Files\tool\run.exe`])
    expect(homeForm(spaced)).toBe(String.raw`%USERPROFILE%\My Documents\x.txt`)
  })
  it('writes the portable form in the path’s place', () => {
    expect(writePortable(BODY, SCRIPT, String.raw`%USERPROFILE%\Dev\tools\clean-captures.ps1`)).toBe(String.raw`qa, please run %USERPROFILE%\Dev\tools\clean-captures.ps1 on win-1. It empties D:\captures\run-3.`)
  })
})

describe('allowEffect', () => {
  it('says an allow entry for a secret rule has no effect, and nothing for another', () => {
    expect(allowEffect({ no_effect: true })).toBe('No effect: secrets never pass')
    expect(allowEffect({})).toBeNull()
    expect(markPlace({ ticket: 'PA-31', type: 'note', entry: 'e_1' })).toEqual({ text: 'PA-31 · note', to: '/t/PA-31#entry-e_1' })
  })
})
