// @vitest-environment jsdom
// R209 (4a, BAT-29): a path marked with its host is a box under the
// sentence, the path in monospace, "on LABEL" and Copy, which copies the
// path as stored; the composer's step marks a refused path on the chosen
// host and posts the marked draft.
import { act, StrictMode, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { HostMarkStep } from '../pages/ticket/HostMarkStep'
import { Markdown } from './Markdown'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  window.matchMedia = ((q: string) => ({ matches: false, media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
})

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})
function mount(el: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(el))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

const STORED = String.raw`%USERPROFILE%\Dev\tools\clean-captures.ps1`

describe('Markdown host paths', () => {
  it('draws each marked path as a box with its host and Copy, which copies the path', async () => {
    const write = vi.fn(() => Promise.resolve())
    Object.assign(navigator, { clipboard: { writeText: write } })
    const host = mount(<Markdown text={`Please run [${STORED}](host:win-1) as an administrator.`} />)
    const box = host.querySelector<HTMLElement>('[data-testid="host-path"]')!
    expect(box.querySelector('code')!.textContent).toBe(STORED)
    expect(box.textContent).toContain('on win-1')
    expect(host.textContent).not.toContain('host:win-1')
    const copy = box.querySelector('button')!
    expect(copy.getAttribute('aria-label')).toBe(`Copy ${STORED}`)
    await act(async () => copy.click())
    expect(write).toHaveBeenCalledWith(STORED)
    expect(copy.textContent).toBe('Copied')
  })
  it('keeps the path in its box when its effect runs twice, as StrictMode runs it', () => {
    const host = mount(<StrictMode><Markdown text={`Run [${STORED}](host:win-1) now.`} /></StrictMode>)
    expect([...host.querySelectorAll('[data-testid="host-path"] code')].map((c) => c.textContent)).toEqual([STORED])
  })
})

describe('HostMarkStep', () => {
  const SCRIPT = String.raw`C:\Users\sam\Dev\tools\clean-captures.ps1`
  const BODY = `Run ${SCRIPT} now.`
  const refused = new ApiError({
    type: 'about:blank', title: 'Unprocessable', status: 422, code: 'redaction_lint', detail: 'x', fix: 'y', retryable: false,
    matches: [{ field: 'body', start: 4, end: 4 + SCRIPT.length, rule: 'home-path' }], hosts: ['win-1'],
  })
  function Harness({ onPost }: { onPost: (b: string) => void }) {
    const [body, setBody] = useState(BODY)
    return <HostMarkStep error={refused} body={body} onBody={setBody} onPost={() => onPost(body)} />
  }
  it('offers the refused path on the workspace’s one host with its stored form, and Mark and post posts the marked draft', () => {
    const posted = vi.fn()
    const host = mount(<Harness onPost={posted} />)
    const step = host.querySelector<HTMLElement>('[data-testid="host-mark-step"]')!
    expect(step.querySelector('h3')!.textContent).toBe('Mark it as a path on a host?')
    expect(step.textContent).toContain(`Stored as ${STORED}`)
    expect(step.querySelector('select')!.value).toBe('win-1')
    act(() => step.querySelector<HTMLButtonElement>('[data-testid="host-mark-post"]')!.click())
    expect(posted).toHaveBeenCalledWith(`Run [${SCRIPT}](host:win-1) now.`)
  })
  it('Write … instead, a secondary button naming the portable form, writes it, and the step goes on with the paths the draft still holds', () => {
    const DRIVE = String.raw`D:\captures\run-3`
    const two = `${BODY} It empties ${DRIVE}.`
    const both = new ApiError({ ...refused.problem, matches: [...(refused.problem.matches as object[]), { field: 'body', start: two.indexOf(DRIVE), end: two.indexOf(DRIVE) + DRIVE.length, rule: 'abs-path' }] })
    function Two() {
      const [body, setBody] = useState(two)
      return (
        <>
          <output>{body}</output>
          <HostMarkStep error={both} body={body} onBody={setBody} onPost={() => {}} />
        </>
      )
    }
    const host = mount(<Two />)
    const write = [...host.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent === `Write ${STORED} instead`)
    expect(write?.dataset.variant).toBe('secondary')
    act(() => write!.click())
    expect(host.querySelector('output')!.textContent).toBe(`Run ${STORED} now. It empties ${DRIVE}.`)
    expect([...host.querySelectorAll('[data-testid="host-mark-path-text"]')].map((c) => c.textContent)).toEqual([DRIVE])
  })
  it('offers nothing for a refusal that lists no host', () => {
    const none = new ApiError({ ...refused.problem, hosts: [] })
    const host = mount(<HostMarkStep error={none} body={BODY} onBody={() => {}} onPost={() => {}} />)
    expect(host.querySelector('[data-testid="host-mark-step"]')).toBeNull()
  })
})
