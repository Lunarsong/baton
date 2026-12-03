// @vitest-environment jsdom
// A workspace setting's switch (Grants' provisioning switch), as someone who
// may not change it reads it: who may, or in an archived workspace its
// banner's words, since no one changes it until it is restored (R397).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { Config, WorkspaceSummary } from '../api/types'
import { ToastProvider } from '../ui/Toast'
import { ArchivedContext } from './Archived'
import { SettingSwitch } from './SettingSwitch'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(archived?: WorkspaceSummary): string {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <ArchivedContext.Provider value={archived}>
        <ToastProvider>
          <SettingSwitch ws="PA" name="provisioning_grants" label="Provisioning grants" on onText="Grants work." offText="No grants." config={{} as Config} version={1} admin={false} />
        </ToastProvider>
      </ArchivedContext.Provider>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host.textContent ?? ''
}

describe('a setting’s switch, to someone who may not change it', () => {
  it('names who may change it', () => {
    expect(mount()).toContain('Only an admin of PA may change it.')
  })

  it('in an archived workspace, says it is archived, as its banner does, not that only an admin may change it (R397)', () => {
    const text = mount({ key: 'PA', name: 'Project A', open_tickets: 0, archived_at: new Date(new Date().getFullYear(), 10, 11, 12).getTime() })
    expect(text).toContain('PA is archived: read-only since 11 Nov.')
    expect(text).not.toContain('Only an admin')
  })
})
