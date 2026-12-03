// @vitest-environment jsdom
// R214: the agent picker reads agent.list with q, lists each agent's
// workspaces and hosts, keeps an agent already in the workspace from being
// chosen, moves with the arrow keys, ticks with Space or chooses with Enter,
// and offers A new agent… last.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AgentView } from '../../api/types'
import { AgentPicker, type AgentPickerProps } from './AgentPicker'

// rev-1's row is cut to PA, as a row too long for its budget is; the
// server judges in from every workspace it is in, ATLAS among them.
const AGENTS: AgentView[] = [
  { handle: 'coord-1', display_name: 'coord-1', version: 1, workspaces: ['PA', 'PB'], hosts: ['mac-2'] },
  { handle: 'impl-2', display_name: 'impl-2', version: 1, workspaces: ['PA'], hosts: ['win-1'] },
  { handle: 'rev-1', display_name: 'rev-1', version: 1, workspaces: ['PA'], workspaces_count: 2, hosts: ['box-r2'] },
]
const MEMBER_OF: Record<string, string[]> = { 'coord-1': ['PA', 'PB'], 'impl-2': ['PA'], 'rev-1': ['ATLAS', 'PA'] }
const asked: (string | undefined)[] = []
const askedIn: (string | undefined)[] = []
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
    api: {
      GET: vi.fn(async (_path: string, init: { params: { query?: { q?: string; in?: string } } }) => {
        const { q, in: ws } = init.params.query ?? {}
        asked.push(q)
        askedIn.push(ws)
        const found = AGENTS.filter((a) => !q || a.handle.includes(q) || (a.hosts ?? []).some((h) => h.includes(q)))
        return { data: { agents: found.map((a) => ({ ...a, ...(ws ? { in_workspace: MEMBER_OF[a.handle].includes(ws) } : {}) })) } }
      }),
    },
  }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  asked.length = 0
  askedIn.length = 0
})

async function mount(props: Partial<AgentPickerProps>) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  let value: string[] = []
  const onChange = vi.fn((v: string[]) => {
    value = v
    render()
  })
  const render = () => root.render(<AgentPicker ws="ATLAS" debounce={0} {...props} value={value} onChange={onChange} />)
  await act(async () => render())
  await act(async () => {})
  cleanup.push(() => (act(() => root.unmount()), host.remove()))
  const input = host.querySelector('input')!
  const rows = () => [...host.querySelectorAll('[role="option"]')] as HTMLElement[]
  const key = async (k: string) => act(async () => void input.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })))
  return { host, input, rows, key, onChange, value: () => value }
}

describe('AgentPicker', () => {
  it('lists each agent with its workspaces and hosts, one already in the workspace (as the server says, whatever its row keeps) not choosable, and A new agent… last', async () => {
    const onNew = vi.fn()
    const p = await mount({ multiple: true, onNew })
    expect(askedIn).toEqual(['ATLAS'])
    expect(p.rows().map((r) => r.textContent)).toEqual([
      'C1coord-1in PA and PB · on mac-2',
      'I2impl-2in PA · on win-1',
      'R1rev-1already in ATLAS · in PA and 1 more · on box-r2',
      'A new agent…enrol one: it joins with a code its host uses',
    ])
    expect(p.rows()[2].getAttribute('aria-disabled')).toBe('true')
    await act(async () => p.rows()[2].click())
    expect(p.onChange).not.toHaveBeenCalled()
    await act(async () => p.rows()[3].click())
    expect(onNew).toHaveBeenCalledWith('')
  })

  it('asks the server with what is typed', async () => {
    const p = await mount({})
    await act(async () => {
      const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!
      set.call(p.input, 'win')
      p.input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => new Promise((r) => setTimeout(r, 5)))
    expect(asked).toContain('win')
    expect(p.rows().map((r) => r.dataset.agent)).toEqual(['impl-2'])
  })

  it('moves with the arrow keys and ticks with Space, several at once', async () => {
    const p = await mount({ multiple: true })
    await p.key('ArrowDown')
    expect(p.input.getAttribute('aria-activedescendant')).toBe(p.rows()[1].id)
    await p.key(' ')
    await p.key('ArrowUp')
    await p.key(' ')
    expect(p.value()).toEqual(['impl-2', 'coord-1'])
    expect(p.rows()[0].getAttribute('aria-selected')).toBe('true')
    // Space on the agent already in ATLAS ticks nothing.
    await p.key('ArrowDown')
    await p.key('ArrowDown')
    await p.key(' ')
    expect(p.value()).toEqual(['impl-2', 'coord-1'])
  })

  it('chooses one with Enter, picking one', async () => {
    const onChoose = vi.fn()
    const p = await mount({ onChoose })
    await p.key('ArrowDown')
    await p.key('Enter')
    expect(onChoose).toHaveBeenCalledWith('impl-2')
    expect(p.value()).toEqual(['impl-2'])
  })
})
