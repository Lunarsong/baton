// @vitest-environment jsdom
// The decision card's head and its weigh-in (R466, R467, BAT-209): what
// you choose between and who recommends which; the recommended option
// carries its reason; Links show only what the context does not name; a
// weigh-in's saved leaning locks the card until Change, and Send waits
// for a change.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { DecisionView } from '../../api/types'
import { LookFirst } from '../../components/LookFirst'
import { newDraft } from '../../lib/decisions'
import { ChoiceLine, contextOpener, useLeaning, type CardState, type Leaning } from './DecisionCard'
import { OptionCard } from './Option'

const post = vi.fn()
vi.mock('../../api/client', async (orig) => ({
  ...(await orig<typeof import('../../api/client')>()),
  api: { POST: (...a: unknown[]) => post(...a) },
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
}))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  post.mockReset()
})

function mount(el: React.ReactNode): HTMLElement {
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

const opts = [
  { key: 'A', label: 'In the payment step, under the card' },
  { key: 'B', label: 'In the order summary, beside the discount code' },
]
const d = {
  key: 'PA-D4',
  options: opts,
  recommendation: { option: 'A', reason: 'The help pages keep their links.' },
  raised: { by: { handle: 'impl-2', kind: 'agent' }, at: 1 },
  leanings: [{ by: 'dee', option: 'B', line: 'Matches the shop.', at: 2 }],
} as unknown as DecisionView

describe('the head (R466)', () => {
  it('says what you choose between and who recommends which; a weigh-in reads The choices', () => {
    expect(mount(<ChoiceLine d={d} />).textContent).toBe('You choose: A In the payment step, under the card or B In the order summary, beside the discount code · impl-2 recommends A')
    expect(mount(<ChoiceLine d={d} weighIn />).textContent).toMatch(/^The choices: A In the payment step/)
    const three = { ...d, options: [...opts, { key: 'C', label: 'Both' }], recommendation: null } as unknown as DecisionView
    expect(mount(<ChoiceLine d={three} />).textContent).toBe('You choose: A In the payment step, under the card, B In the order summary, beside the discount code or C Both')
    expect(mount(<ChoiceLine d={{ ...d, options: opts.slice(0, 1) } as DecisionView} />).textContent).toBe('')
  })

  it('puts the reason on the recommended option, and on no other', () => {
    const el = mount(
      <>
        <OptionCard o={opts[0]} n={1} name="o" chosen={false} recommended reason="The help pages keep their links." by="impl-2" onPick={() => {}} pictures={[]} onOpen={() => {}} />
        <OptionCard o={opts[1]} n={2} name="o" chosen={false} recommended={false} onPick={() => {}} pictures={[]} onOpen={() => {}} />
      </>,
    )
    const reasons = el.querySelectorAll('[data-testid="option-rec-reason"]')
    expect(Array.from(reasons, (r) => r.textContent)).toEqual(['Why impl-2 recommends it: The help pages keep their links.'])
    expect(reasons[0].closest('[data-option]')?.getAttribute('data-option')).toBe('A')
  })
})

describe('Links (R467)', () => {
  it('heads the looks Links and shows only the ones it is given, their pictures by their own index', () => {
    const looks = [
      { kind: 'page', label: 'The FAQ answer', url: 'https://example.org/faq' },
      { kind: 'design', label: 'The checkout mock-up', url: 'https://example.org/mock' },
    ] as DecisionView['looks']
    const onPicture = vi.fn()
    const el = mount(<LookFirst looks={looks} items={[{ look: looks![1], i: 1 }]} decisionKey="PA-D4" pictures={[undefined, { key: 'look-1', id: 'at_1', alt: 'mock', state: 'ready', src: '/x' }]} onPicture={onPicture} />)
    expect(el.querySelector('h3')?.textContent).toMatch(/^Links/)
    expect(Array.from(el.querySelectorAll('[data-testid="look-link"]'), (a) => a.textContent)).toEqual([expect.stringMatching(/^The checkout mock-up/)])
    act(() => (el.querySelector('[data-testid="look-picture"]') as HTMLElement).click())
    expect(onPicture).toHaveBeenCalledWith(1)
  })

  it('says under a link why to look at it, and nothing where the asker gave no reason', () => {
    const looks = [
      { kind: 'design', label: 'The checkout mock-up', url: 'https://example.org/mock', why: 'Shows where the code goes in each option.' },
      { kind: 'page', label: 'The FAQ answer', url: 'https://example.org/faq' },
    ] as DecisionView['looks']
    const el = mount(<LookFirst looks={looks} decisionKey="PA-D4" />)
    const why = Array.from(el.querySelectorAll('[data-testid="look"]'), (t) => t.querySelector('[data-testid="look-why"]')?.textContent)
    expect(why).toEqual(['Shows where the code goes in each option.', undefined])
  })
})

describe('a weigh-in’s saved leaning (BAT-209)', () => {
  function Host({ dv, out, reread }: { dv: DecisionView; out: { lean?: Leaning; state?: CardState; set?: (s: CardState) => void }; reread: () => void }) {
    const [state, setState] = useState<CardState>({ draft: newDraft(dv, 'answer') })
    out.lean = useLeaning(dv, { state, setState }, 'dee', 'lead', reread)
    out.state = state
    out.set = setState
    return null
  }

  it('starts at the saved leaning, locked until Change; Send waits for a change; a retry keeps its key; nothing new says Already sent', async () => {
    const out: { lean?: Leaning; state?: CardState; set?: (s: CardState) => void } = {}
    const reread = vi.fn()
    mount(<Host dv={d} out={out} reread={reread} />)
    expect(out.state!.draft).toMatchObject({ mode: 'option', option: 'B', comment: 'Matches the shop.' })
    expect(out.lean).toMatchObject({ locked: true, canSend: false })
    expect(out.lean!.text).toMatch(/^You lean B\. lead sees it with your name/)

    act(() => out.lean!.change())
    expect(out.lean!.locked).toBe(false)
    expect(out.lean!.canSend).toBe(false)
    act(() => out.set!({ ...out.state!, draft: { ...out.state!.draft, option: 'A' } }))
    expect(out.lean!.canSend).toBe(true)
    expect(out.lean!.text).toBe('You lean A, not sent yet; lead still sees B.')

    post.mockRejectedValueOnce(new Error('offline'))
    await act(() => out.lean!.send())
    expect(out.lean!.error).toBeDefined()
    post.mockResolvedValueOnce({ data: { unchanged: true } })
    await act(() => out.lean!.send())
    const keys = post.mock.calls.map((c) => (c[1] as { body: { idempotency_key: string } }).body.idempotency_key)
    expect(keys).toHaveLength(2)
    expect(keys[0]).toBe(keys[1])
    expect((post.mock.calls[1][1] as { body: object }).body).toMatchObject({ option: 'A', line: 'Matches the shop.' })
    expect(reread).toHaveBeenCalledTimes(1)
  })

  it('spends a key once its Send goes through: the same leaning sent again takes a new one', async () => {
    const out: { lean?: Leaning; state?: CardState; set?: (s: CardState) => void } = {}
    let t = 0
    const now = vi.spyOn(Date, 'now').mockImplementation(() => ++t)
    cleanup.push(() => now.mockRestore())
    mount(<Host dv={d} out={out} reread={() => {}} />)
    act(() => out.lean!.change())
    act(() => out.set!({ ...out.state!, draft: { ...out.state!.draft, option: 'A' } }))
    post.mockResolvedValue({ data: {} })
    await act(() => out.lean!.send())
    // Another tab put B back, so the read still says B: A goes again, as a new intent.
    await act(() => out.lean!.send())
    const keys = post.mock.calls.map((c) => (c[1] as { body: { idempotency_key: string } }).body.idempotency_key)
    expect(keys).toHaveLength(2)
    expect(keys[0]).not.toBe(keys[1])
  })

  it('says Already sent when the server recorded nothing new', async () => {
    const out: { lean?: Leaning; state?: CardState; set?: (s: CardState) => void; setDv?: (d: DecisionView) => void } = {}
    function Page({ first }: { first: DecisionView }) {
      const [dv, setDv] = useState(first)
      out.setDv = setDv
      return <Host dv={dv} out={out} reread={() => {}} />
    }
    // The page's read is older than the leaning: it shows none, and the server already has B.
    mount(<Page first={{ ...d, leanings: [] } as unknown as DecisionView} />)
    act(() => out.set!({ ...out.state!, draft: { ...out.state!.draft, mode: 'option', option: 'B', comment: 'Matches the shop.' } }))
    expect(out.lean!.canSend).toBe(true)
    post.mockResolvedValueOnce({ data: { unchanged: true } })
    await act(() => out.lean!.send())
    // The read again brings B.
    act(() => out.setDv!(d))
    expect(out.lean!.text).toBe('Already sent: you lean B. lead sees it with your name.')
    expect(out.lean).toMatchObject({ locked: true, canSend: false })
  })

  it('keeps a retry’s key to its own decision: one hook moved to another decision sends there with a key of its own (R471)', async () => {
    const out: { lean?: Leaning; state?: CardState; set?: (s: CardState) => void; setDv?: (d: DecisionView) => void } = {}
    function Row({ first }: { first: DecisionView }) {
      const [dv, setDv] = useState(first)
      out.setDv = setDv
      return <Host dv={dv} out={out} reread={() => {}} />
    }
    mount(<Row first={d} />)
    act(() => out.lean!.change())
    act(() => out.set!({ ...out.state!, draft: { ...out.state!.draft, option: 'A' } }))
    post.mockRejectedValueOnce(new Error('offline'))
    await act(() => out.lean!.send())
    expect(out.lean!.error).toBeDefined()
    // The same row now holds PA-D5, with the same words drafted.
    act(() => out.setDv!({ ...d, key: 'PA-D5', leanings: [] } as unknown as DecisionView))
    act(() => out.set!({ ...out.state!, draft: { ...out.state!.draft, mode: 'option', option: 'A', comment: 'Matches the shop.' } }))
    post.mockResolvedValueOnce({ data: {} })
    await act(() => out.lean!.send())
    const sent = post.mock.calls.map((c) => ({ key: (c[1] as { params: { path: { key: string } } }).params.path.key, idem: (c[1] as { body: { idempotency_key: string } }).body.idempotency_key }))
    expect(sent).toHaveLength(2)
    expect(sent[1].key).toBe('PA-D5')
    expect(sent[1].idem).toMatch(/^lean:PA-D5:/)
    expect(sent[1].idem).not.toBe(sent[0].idem)
  })
})

describe('a context picture opens the decision’s whole set', () => {
  it('maps a context picture’s attachment id to its key in the decision’s viewer, and ignores one it does not hold', () => {
    const open = vi.fn()
    const pictures = [
      { key: 'option-A-0', id: 'at_1', place: 'option', option: 'A', n: 1, of: 1, alt: '', state: 'ready' },
      { key: 'context-0', id: 'at_1', place: 'context', n: 1, of: 2, alt: '', state: 'ready' },
      { key: 'context-1', id: 'at_2', place: 'context', n: 2, of: 2, alt: '', state: 'ready' },
    ] as unknown as Parameters<typeof contextOpener>[0]['pictures']
    const opener = contextOpener({ pictures, open })
    opener('at_2')
    opener('at_1')
    opener('at_9')
    expect(open.mock.calls).toEqual([['context-1'], ['context-0']])
  })
})
