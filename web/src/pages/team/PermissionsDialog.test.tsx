// @vitest-environment jsdom
// The connection page's Edit permissions (connection.update): it offers the
// six permissions, and a save of one of them keeps the connection's arcs
// level, which the dialog names and leaves to Team's arcs column (arcs plan,
// section 4, ruling 6).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { ConnectionRow } from '../../api/types'
import { PermissionsDialog } from './Connections'

const bodies: { scopes?: string[]; confirm?: string[] }[] = []
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data),
    api: {
      PATCH: vi.fn(async (_path: string, init?: { body?: { scopes?: string[]; confirm?: string[] } }) => {
        bodies.push(init?.body ?? {})
        return { data: { sessions_ended: 0 } }
      }),
    },
  }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  bodies.length = 0
})

const row = (scopes: string[]) => ({ id: 'c_1', agent: 'plan-1', host_label: 'box-p', version: 3, scopes, workspaces: ['PA'] }) as unknown as ConnectionRow

async function open(scopes: string[]) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const done: string[] = []
  await act(async () => root.render(<PermissionsDialog m={row(scopes)} onClose={() => {}} onDone={(text) => done.push(text)} />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { host, done }
}

describe('Edit permissions and the arcs level', () => {
  async function saveAttach(host: HTMLElement) {
    await act(async () => (host.querySelector('input[data-value="attach"]') as HTMLInputElement).click())
    await act(async () => (host.querySelector('[data-testid="rescope-save"]') as HTMLButtonElement).click())
  }

  it('keeps the level held through a save of another permission', async () => {
    const { host } = await open(['read', 'write', 'arcs'])
    await saveAttach(host)
    expect(bodies).toHaveLength(1)
    expect(bodies[0].scopes).toEqual(expect.arrayContaining(['read', 'write', 'attach', 'arcs']))
    expect(bodies[0].scopes).toHaveLength(4)
    // The level is held, not given: nothing to confirm.
    expect(bodies[0].confirm).toBeUndefined()
  })

  it('names the level held, and the save’s words name it last', async () => {
    const { host, done } = await open(['read', 'write', 'arcs'])
    expect(host.querySelector('[data-testid="rescope-arcs"]')?.textContent).toBe('projects · Edit: this dialog keeps it. Change it in Team’s projects column.')
    await saveAttach(host)
    expect(done).toEqual(['box-p now has read, write, attach, projects · edit.'])
  })

  it('names no level for a connection without one', async () => {
    const { host } = await open(['read', 'write'])
    expect(host.querySelector('[data-testid="rescope-arcs"]')).toBeNull()
  })
})
