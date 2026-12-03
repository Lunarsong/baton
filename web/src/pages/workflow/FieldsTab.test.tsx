// @vitest-environment jsdom
// R208: a state's field sets in the workflow editor's Required fields tab,
// "or" between them; one control beside the picker adds a set, on a row
// with sets or the selected row only, offering ticket fields in no set;
// focusing a row selects it; removing a set's last field removes the set.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it } from 'vitest'
import type { Config } from '../../api/types'
import { basic } from '../../lib/fixtures.test-util'
import { draftOf, setOneOf, type Draft } from '../../lib/workflowDraft'
import { FieldsTab } from './EditorTabs'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  document.body.innerHTML = ''
})

// The default template's done: a merge or a result.
const cfg: Config = {
  ...basic,
  fields: { ...basic.fields, result_ref: { type: 'reference' } },
  workflow: { ...basic.workflow, states: basic.workflow.states!.map((st) => (st.name === 'done' ? { name: 'done', category: 'done', required_one_of: [['merged_revision'], ['result_ref']] } : st)) },
}

function mount(draft: Draft, sel = '') {
  const calls: { key: string; sets: string[][] }[] = []
  const selected: string[] = []
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <FieldsTab
        stored={draft.cfg}
        draft={draft}
        counts={undefined}
        effects={[]}
        sel={sel}
        label={(k) => k}
        readOnly={false}
        onSelect={(k) => selected.push(k)}
        onFields={() => {}}
        onOneOf={(key, sets) => calls.push({ key, sets })}
      />,
    ),
  )
  cleanup.push(() => act(() => root.unmount()))
  return { el, calls, selected }
}

const row = (el: HTMLElement, state: string) => [...el.querySelectorAll('tbody tr')].find((tr) => tr.querySelector('th')?.textContent === state) as HTMLElement
const addSetIn = (el: HTMLElement, state: string) => row(el, state).querySelector<HTMLSelectElement>('select[aria-label^="Add a field set to"]')
const states = cfg.workflow.states!.map((st) => st.name)

describe('FieldsTab: field sets (R208)', () => {
  it('draws Add a set… on a row with sets and on the selected row only; every row keeps its Add a field…', () => {
    const { el } = mount(draftOf(cfg))
    expect(states.filter((st) => addSetIn(el, st))).toEqual(['done'])
    expect(states.filter((st) => row(el, st).querySelector('select[aria-label^="Require a field in"]'))).toEqual(states)
    const sel = mount(draftOf(cfg), 'in-review').el
    expect(states.filter((st) => addSetIn(sel, st))).toEqual(['in-review', 'done'])
  })

  it('selects the row the user focuses', () => {
    const { el, selected } = mount(draftOf(cfg))
    act(() => row(el, 'in-review').querySelector<HTMLSelectElement>('select[aria-label="Require a field in in-review"]')!.focus())
    expect(selected).toEqual(['in-review'])
  })

  it('offers no field of another set, in Add a set… or in a set’s and…', () => {
    const el = mount(draftOf(cfg)).el
    const and = row(el, 'done').querySelector<HTMLSelectElement>('select[aria-label="Add a field to done’s set 1"]')!
    expect([...and.options].map((o) => o.value)).not.toContain('result_ref')
    const two = draftOf({ ...cfg, workflow: { ...cfg.workflow, states: cfg.workflow.states!.map((st) => (st.name === 'done' ? { ...st, required_one_of: [['head_revision', 'verification'], ['result_ref']] } : st)) } })
    const add = addSetIn(mount(two).el, 'done')!
    expect([...add.options].map((o) => o.value)).not.toContain('verification')
  })

  it('shows done’s sets with “or” between them, and not “none”', () => {
    const done = row(mount(draftOf(cfg)).el, 'done')
    const sets = done.querySelector('[data-testid="wf-sets"]')!
    expect([...sets.children].map((c) => c.getAttribute('aria-label') ?? c.textContent)).toEqual(['done’s set 1', 'or', 'done’s set 2'])
    expect([...sets.querySelectorAll(':scope > [role="group"] > span')].map((c) => c.textContent)).toEqual(['merged_revision', 'result_ref'])
    expect([...done.querySelectorAll('span')].some((s) => s.textContent === 'none')).toBe(false)
  })

  it('adds a set with the one control beside the picker, offering ticket fields only', () => {
    const { el, calls } = mount(draftOf(cfg))
    const add = row(el, 'done').querySelector<HTMLSelectElement>('select[aria-label^="Add a field set to done"]')!
    const offered = [...add.options].map((o) => o.value)
    expect(offered).toContain('head_revision')
    expect(offered.some((v) => v.startsWith('summary.')), 'a set names ticket fields').toBe(false)
    expect(offered, 'a field that is a set on its own already').not.toContain('result_ref')
    expect(add.closest('[role="group"]')?.getAttribute('aria-label'), 'beside the required-fields picker').toBe('Fields done requires')
    act(() => {
      add.value = 'head_revision'
      add.dispatchEvent(new Event('change', { bubbles: true }))
    })
    expect(calls).toEqual([{ key: 'done', sets: [['merged_revision'], ['result_ref'], ['head_revision']] }])
  })

  it('removes a set with its last field', () => {
    const { el, calls } = mount(draftOf(cfg))
    act(() => row(el, 'done').querySelector<HTMLButtonElement>('button[aria-label="Remove result_ref from done’s set 2"]')!.click())
    expect(calls).toEqual([{ key: 'done', sets: [['merged_revision'], []] }])
    const after = setOneOf(draftOf(cfg), 'done', calls[0].sets)
    expect(after.cfg.workflow.states!.find((s) => s.name === 'done')!.required_one_of).toEqual([['merged_revision']])
  })
})
