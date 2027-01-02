// @vitest-environment jsdom
// Redact… (slice 4 plan, sections 4 and 6; D6): the plan's places by count,
// never the text; the button waits for a reason and the typed word; a text
// changed after the plan was read is refused, nothing redacted, and the plan
// can be read again. It says where the old text may still be, before and
// after, as the server has it (BAT-32).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { dayClock } from '../lib/format'
import { occurrenceLines, occurrenceName, placeLines, RedactDialog } from './RedactDialog'

const plan = {
  as_of_seq: 30,
  counts: { rows: 1, events: 3, copies: 0, files: 0, pictures: 0, responses: 1 },
  places: [
    { kind: 'row', object: 'entry', id: 'e_1', ticket: 'PA-9', field: 'body' },
    { kind: 'event', object: 'entry', id: 'e_1', ticket: 'PA-9', seq: 12 },
  ],
  occurrences: [] as { object: string; id: string; ticket?: string; field: string; span: number[]; seq?: number; needs?: { object: string; id: string; field: string }[]; edit_first?: { object: string; id: string; field: string }[] }[],
  occurrences_count: 0,
  observers: [],
  earlier: [] as { target: number; seq: number; type: string; at: number; place: string; excerpt: string }[],
  earlier_count: 0,
  old_text: { state: 'soon', not_cleared: 0 } as { state: string; not_cleared?: number },
}
/** The apply's answer; without one it refuses with version_conflict. */
let ack: unknown
const person = { handle: 'lead', operator: false }
const calls: string[] = []
const bodies: unknown[] = []
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => {
      const r = await send()
      return r.data
    }),
    api: {
      POST: vi.fn(async (path: string, init?: { body?: unknown }) => {
        calls.push(path)
        bodies.push(init?.body)
        if (path.endsWith('/plan')) return { data: plan }
        if (ack) return { data: { redaction: ack } }
        throw new (real.ApiError as typeof ApiError)({ type: 'x', title: 'Conflict', status: 409, code: 'version_conflict', detail: 'It changed.', fix: 'Read it again.', retryable: false })
      }),
    },
  }
})
vi.mock('../session', () => ({ useMe: () => ({ person }) }))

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
  ack = undefined
  person.operator = false
  Object.assign(plan, { old_text: { state: 'soon', not_cleared: 0 }, earlier: [], earlier_count: 0, occurrences: [], occurrences_count: 0, observers: [] })
})

function type(el: HTMLInputElement, v: string) {
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, v)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

describe('placeLines', () => {
  it('counts each kind of place in words, never the text', () => {
    const lines = placeLines(plan.places as never, plan.counts)
    expect(lines.map((l) => `${l.n} ${l.what}`)).toEqual(['1 place it is kept', '3 events', '1 stored reply to a retried request, emptied'])
  })
})

describe('held places in words (R167-G3)', () => {
  it('names a removed rule’s pattern and a retired template’s reason, not the API’s names', () => {
    const lines = placeLines(
      [
        { kind: 'row', object: 'lint_rule', id: 'lr_1', field: 'pattern' },
        { kind: 'row', object: 'template', id: 'tp_1', field: 'retire_reason' },
        { kind: 'row', object: 'lint_allow', id: 'la_1', field: 'reason' },
      ] as never,
      { rows: 3, events: 0, copies: 0, files: 0, pictures: 0, responses: 0 },
    )
    expect(lines[0].where).toBe('the removed lint rule’s pattern; the retired template’s reason; the reason of a removed allowed text')
    expect(occurrenceName({ object: 'lint_rule', field: 'pattern' })).toBe('the removed lint rule’s pattern')
    expect(occurrenceName({ object: 'template', field: 'retire_reason', seq: 4 })).toBe('an event of the retired template’s reason')
    // An active rule's event names its object; its hold says what to edit first.
    expect(occurrenceName({ object: 'lint_rule', field: 'reason', seq: 7, edit_first: [{}] })).toBe('an event of its lint rule, reason')
    expect(occurrenceName({ object: 'entry', field: 'body' })).toBe('entry body')
  })

  it('tells a removed rule, a removed allowed text and a request for one by the rule, and what becomes of an open request', () => {
    const span = [0, 27]
    const la = { object: 'lint_allow', id: 'la_1', rule: 'email', span }
    expect(
      occurrenceLines([
        { object: 'lint_rule', id: 'lr_1', field: 'pattern', rule: 'partner-name', span },
        { ...la, field: 'pattern' },
        { ...la, id: 'la_2', field: 'pattern' },
        { ...la, field: 'reason' },
        { object: 'proposal', id: 'pr_1', ticket: 'PA-P3', field: 'body.pattern', rule: 'email', span },
        { object: 'proposal', id: 'pr_2', ticket: 'PA-P4', field: 'body.pattern', rule: 'email', open: true, span },
        { object: 'proposal', id: 'pr_2', ticket: 'PA-P4', field: 'reason', span },
        { object: 'proposal', id: 'pr_2', ticket: 'PA-P4', field: 'reason', seq: 9, span, needs: [{ object: 'proposal', id: 'pr_2', field: 'reason' }] },
        { object: 'entry', id: 'e_1', ticket: 'PA-7', field: 'body', span },
        { ...la, field: 'reason', seq: 8, edit_first: [{ object: 'lint_allow', id: 'la_1', field: 'reason' }] },
      ]),
    ).toEqual([
      'the removed lint rule partner-name’s pattern',
      'a removed allowed text for the rule email (1)',
      'a removed allowed text for the rule email (2)',
      'the reason of a removed allowed text for the rule email, characters 0 to 27',
      'request PA-P3: an allowed text for the rule email',
      'request PA-P4: an allowed text for the rule email, still open: once redacted it can only be denied',
      'request PA-P4: its reason, characters 0 to 27',
      'an event of request PA-P4, reason, characters 0 to 27; with its request’s reason, which still holds the words',
      'PA-7 entry body, characters 0 to 27',
      'an event of an allowed text for the rule email, reason, characters 0 to 27; that allowed text’s reason still holds the words, which no redaction changes: edit or remove it first',
    ])
  })
})

describe('RedactDialog', () => {
  it('waits for a reason and the word, and says when the text changed after the plan', async () => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const go = () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!
    expect(document.querySelector('[data-testid="redact-places"]')!.textContent).toContain('3events')
    expect(go().disabled).toBe(true)
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'build host name')
    expect(go().disabled).toBe(true)
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    expect(go().disabled).toBe(false)
    await act(async () => go().click())
    expect(document.querySelector('[data-testid="redact-conflict"]')!.textContent).toContain('Nothing was redacted')
    expect([...document.querySelectorAll('button')].some((b) => b.textContent === 'Read the plan again')).toBe(true)
    expect(calls).toEqual(['/v1/workspaces/{ws}/redactions/plan', '/v1/workspaces/{ws}/redactions'])
  })
})

describe('RedactDialog, earlier values', () => {
  it('lists what a field held before, and sends the ticked events and an event occurrence in events, a row occurrence as a target', async () => {
    plan.earlier = [{ target: 0, seq: 4, type: 'ticket.created', at: 1_790_000_000_000, place: 'title', excerpt: 'Deploy notes for the old host' }]
    plan.earlier_count = 1
    plan.occurrences = [
      { object: 'ticket', id: 't_2', ticket: 'PA-2', field: 'was.title', span: [0, 20], seq: 9 },
      { object: 'entry', id: 'e_3', ticket: 'PA-2', field: 'body', span: [4, 24] },
    ]
    plan.occurrences_count = 2
    calls.length = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const rows = document.querySelector('[data-testid="redact-earlier"]')!
    expect(rows.textContent).toContain('ticket.created')
    expect(rows.textContent).toContain('its title: “Deploy notes for the old host”')
    for (const box of document.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:not([data-testid="redact-only-earlier"])')) await act(async () => box.click())
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    const go = document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!
    expect(go.textContent).toBe('Redact 4 places')
    await act(async () => go.click())
    const sent = bodies[bodies.length - 1] as { targets: { id: string }[]; events?: number[] }
    expect(sent.targets.map((t) => t.id)).toEqual(['PA-1', 'e_3'])
    expect([...(sent.events ?? [])].sort()).toEqual([4, 9])
  })
})

describe('RedactDialog, an event whose row still holds the words', () => {
  it('sends the row’s fields its needs name with the ticked event, once each (R162)', async () => {
    plan.earlier = []
    plan.earlier_count = 0
    plan.occurrences = [
      { object: 'ticket', id: 't_2', ticket: 'PA-2', field: 'title', span: [7, 27] },
      { object: 'ticket', id: 't_2', ticket: 'PA-2', field: 'title', span: [7, 27], seq: 9, needs: [{ object: 'ticket', id: 't_2', field: 'title' }] },
      { object: 'proposal', id: 'pr_1', ticket: 'PA-P1', field: 'reason', span: [0, 20], seq: 11, needs: [{ object: 'proposal', id: 'pr_1', field: 'reason' }] },
    ]
    plan.occurrences_count = 3
    calls.length = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const boxes = [...document.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:not([data-testid="redact-only-earlier"])')]
    expect(boxes[2].parentElement!.textContent).toContain('with its request’s reason, which still holds the words')
    for (const box of boxes) await act(async () => box.click())
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    const sent = bodies[bodies.length - 1] as { targets: { object: string; id: string; field: string }[]; events?: number[] }
    expect(sent.targets).toEqual([
      { object: 'ticket', id: 'PA-1', field: 'title' },
      { object: 'ticket', id: 't_2', field: 'title' },
      { object: 'proposal', id: 'pr_1', field: 'reason' },
    ])
    expect(sent.events).toEqual([9, 11])
  })

  it('keeps an event of an object no redaction changes off while the object holds the words, naming it to edit first (R165)', async () => {
    plan.earlier = []
    plan.earlier_count = 0
    plan.occurrences = [
      { object: 'lint_rule', id: 'lr_1', field: 'reason', span: [6, 35], seq: 7, edit_first: [{ object: 'lint_rule', id: 'lr_1', field: 'reason' }] },
      { object: 'member', id: 'a_2', field: 'roles[1]', span: [0, 29], seq: 8 },
    ]
    plan.occurrences_count = 2
    calls.length = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const boxes = [...document.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:not([data-testid="redact-only-earlier"])')]
    expect(boxes[0].disabled).toBe(true)
    expect(boxes[0].parentElement!.textContent).toContain('lint rule lr_1’s reason still holds the words, which no redaction changes: edit or remove it first')
    expect(boxes[1].disabled).toBe(false)
    for (const box of boxes) await act(async () => box.click())
    expect(boxes[0].checked).toBe(false)
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    const sent = bodies[bodies.length - 1] as { targets: { object: string; id: string; field: string }[]; events?: number[] }
    expect(sent.targets).toEqual([{ object: 'ticket', id: 'PA-1', field: 'title' }])
    expect(sent.events).toEqual([8])
  })
})

describe('RedactDialog, only the earlier values', () => {
  it('leaves the text now as it is: its target goes with earlier_only, and only the ticked event counts', async () => {
    plan.earlier = [{ target: 0, seq: 4, type: 'ticket.created', at: 1_790_000_000_000, place: 'title', excerpt: 'Deploy notes for the old host' }]
    plan.earlier_count = 1
    plan.occurrences = []
    plan.occurrences_count = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const only = document.querySelector<HTMLInputElement>('[data-testid="redact-only-earlier"]')!
    await act(async () => only.click())
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    const go = document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!
    // Nothing ticked yet: nothing would change.
    expect(go.disabled).toBe(true)
    await act(async () => document.querySelector<HTMLInputElement>('[data-testid="redact-earlier"] input[type="checkbox"]')!.click())
    expect(go.disabled).toBe(false)
    expect(go.textContent).toBe('Redact 1 place')
    await act(async () => go.click())
    const sent = bodies[bodies.length - 1] as { targets: { id: string; earlier_only?: boolean }[]; events?: number[] }
    expect(sent.targets).toEqual([{ object: 'ticket', id: 'PA-1', field: 'title', earlier_only: true }])
    expect(sent.events).toEqual([4])
  })
})

describe('RedactDialog, search and similar tickets', () => {
  it('names them, and not how the server calls them', async () => {
    plan.observers = ["search: called in the redaction's command", "similar: called in the redaction's command"] as never
    const root = createRoot(document.body.appendChild(document.createElement('div')))
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={() => {}} />))
    cleanup.push(() => act(() => root.unmount()))
    expect(document.querySelector('[data-testid="redact-observers"]')?.textContent).toBe('It leaves search and similar tickets at the same time.')
  })
})

describe('RedactDialog, where the old text may still be (BAT-32)', () => {
  const COPIES = 'Backups and other copies made before this: change a password or key that leaked, and have old backups deleted.'
  const since = new Date(2026, 9, 1, 9, 5).getTime()
  const SINCE = dayClock(since, Date.now())
  // The state; who reads it; the sentence before Redact; the line after it.
  const cases: [string, 'runs the server' | 'does not', string, string][] = [
    [
      'soon',
      'does not',
      'Baton clears what you redact from its database file too, usually within a minute; whoever saves at that moment waits a little.',
      'Baton’s database file: Baton clears it on its own, usually within a minute. Until then, Lint says that it is still there.',
    ],
    [
      'soon',
      'runs the server',
      'Baton clears what you redact from its database file too, usually within a minute; whoever saves at that moment waits a little.',
      'Baton’s database file: Baton clears it on its own, usually within a minute. Server admin says when none is left.',
    ],
    [
      'by_hand',
      'does not',
      'Baton’s database file is too large to clear while people work: it keeps what you redact until a person who runs this server clears it.',
      'Baton’s database file: too large to clear while people work. Ask a person who runs this server to clear it; Server admin shows them how. Until then, Lint says that it is still there.',
    ],
    [
      'by_hand',
      'runs the server',
      'Baton’s database file is too large to clear while people work: it keeps what you redact until you stop the server and run the command that Server admin then shows.',
      'Baton’s database file: too large to clear while people work. Stop the server and run the command that Server admin shows.',
    ],
    [
      'no_space',
      'does not',
      'The disk has too little room to clear Baton’s database file: it keeps what you redact until a person who runs this server makes room.',
      'Baton’s database file: the disk has too little room to clear it. Ask a person who runs this server to make room; Baton then clears it on its own. Until then, Lint says that it is still there.',
    ],
    [
      'no_space',
      'runs the server',
      'The disk has too little room to clear Baton’s database file: it keeps what you redact until you make room; once you redact, Server admin says how much.',
      'Baton’s database file: the disk has too little room to clear it. Make the room that Server admin names; Baton then clears it on its own.',
    ],
    [
      'failing',
      'does not',
      'Clearing Baton’s database file fails at present: it keeps what you redact until a later try succeeds or a person who runs this server clears it.',
      `Baton’s database file: clearing it has failed since ${SINCE}. Baton goes on trying; a person who runs this server can clear it, and Server admin shows them how. Until then, Lint says that it is still there.`,
    ],
    [
      'failing',
      'runs the server',
      'Clearing Baton’s database file fails at present: it keeps what you redact until a later try succeeds or you clear it yourself; once you redact, Server admin shows how.',
      `Baton’s database file: clearing it has failed since ${SINCE}. Baton goes on trying; Server admin shows how to clear it yourself.`,
    ],
    [
      'server',
      'does not',
      'PostgreSQL’s own files may keep what you redact for a time that Baton can’t see or shorten. A person who runs this server can shorten it.',
      'PostgreSQL’s own files: for a time that Baton can’t see or shorten. A person who runs this server can shorten it.',
    ],
    [
      'server',
      'runs the server',
      'PostgreSQL’s own files may keep what you redact for a time that Baton can’t see or shorten. Baton’s README says how you can, under Security notes.',
      'PostgreSQL’s own files: for a time that Baton can’t see or shorten. Baton’s README says how you can, under Security notes.',
    ],
  ]
  it.each(cases)('%s, to somebody who %s', async (state, who, before, after) => {
    person.operator = who === 'runs the server'
    plan.old_text = state === 'server' ? { state } : { state, not_cleared: 0 }
    ack = { id: 'rd_1', at: 1, marker: 'redacted by lead, 12 Oct: a key', counts: plan.counts, old_text: state === 'server' ? { state } : { state, not_cleared: 1, ...(state === 'failing' ? { failing_since: since } : {}) } }
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () =>
      root.render(
        <MemoryRouter>
          <RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={() => {}} />
        </MemoryRouter>,
      ),
    )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    expect(document.querySelector('[data-testid="redact-old-text"]')?.textContent).toBe(before)
    // Copies are said once, after, where something can be done about them.
    expect(document.querySelector('[data-testid="redact-dialog"]')!.textContent).not.toContain('backup')
    // A link here would leave a half-filled form.
    expect(document.querySelector('[data-testid="redact-dialog"] a')).toBeNull()
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'a key')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    expect([...document.querySelectorAll('[data-testid="redact-still"] li')].map((x) => x.textContent)).toEqual([after, COPIES])
    // Server admin opens for those who run the server alone; the others are led to Lint, which says when it is out.
    const link = document.querySelector('[data-testid="redact-still"] a')
    expect(link?.getAttribute('href') ?? null).toBe(state === 'server' ? null : person.operator ? '/admin#workspaces' : '/w/PA/admin/lint')
  })

  it.each<[string[], number, string]>([
    [['partner-name'], 1, 'The lint rule partner-name: its pattern holds some words of the text you redacted. If they have to go too, edit the rule: a removed rule keeps its pattern. The rule’s history keeps only a code made from the old pattern, which shows no word but can confirm a guess.'],
    [['a', 'b'], 2, 'The lint rules a and b: their patterns hold some words of the text you redacted. If they have to go too, edit the rules: a removed rule keeps its pattern. The rules’ history keeps only a code made from each old pattern, which shows no word but can confirm a guess.'],
    [['a', 'b', 'c', 'd', 'e'], 7, 'The lint rules a, b, c, d, e and 2 more: their patterns hold some words of the text you redacted. If they have to go too, edit the rules: a removed rule keeps its pattern. The rules’ history keeps only a code made from each old pattern, which shows no word but can confirm a guess.'],
  ])('names the lint rules made of the words, and leads to each: %o', async (rules, count, want) => {
    plan.old_text = { state: 'soon', not_cleared: 0 }
    ack = { id: 'rd_1', at: 1, marker: 'redacted by lead, 12 Oct: a key', counts: plan.counts, old_text: { state: 'soon', not_cleared: 1 }, lint_rules: rules, lint_rules_count: count }
    const closed = vi.fn()
    const host = document.body.appendChild(document.createElement('div'))
    const root = createRoot(host)
    await act(async () =>
      root.render(
        <MemoryRouter>
          <RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={closed} />
        </MemoryRouter>,
      ),
    )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'a key')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    const line = document.querySelector('[data-testid="redact-rules"]')!
    expect(line.textContent).toBe(want)
    expect([...line.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(rules.map((r) => `/w/PA/admin/lint#${[r, ...rules.filter((x) => x !== r)].map((x) => `rule-${x}`).join(',')}`))
    expect(document.querySelector('[data-testid="redact-still"]')!.lastElementChild!.textContent).toMatch(count === 1 ? /^Backups and other copies made before this, or before you edit the rule: / : /^Backups and other copies made before this, or before you edit the rules: /)
    // Opened on Lint itself, the dialog would hide the rule it leads to.
    await act(async () => line.querySelector('a')!.click())
    expect(closed).toHaveBeenCalledOnce()
  })

  const TAKE = 'If they have to go too, edit'
  const SCAN = 'Longer texts that hold the words, such as a request’s reason: Scan on Lint lists where they are, once no allowed text lets them through.'
  it.each<[string, Record<string, unknown>, string | null, string | null, string[], string]>([
    ['none', {}, null, null, [], ''],
    [
      'one',
      { lint_allow: [{ id: 'la_1', rule: 'email' }], lint_allow_count: 1 },
      'An allowed text for the rule email holds some of these words too, and stays as it is: edit it on the Lint page.',
      `An allowed text for the rule email: it holds some words of the text you redacted, and members of PA can still read it. ${TAKE} it: a removed one keeps its text.`,
      ['la_1'],
      ', or before you edit the allowed text',
    ],
    [
      'several, in one line, numbered where the rule is the same',
      { lint_allow: [{ id: 'la_1', rule: 'email' }, { id: 'la_2', rule: 'email' }, { id: 'la_3', rule: 'partner' }], lint_allow_count: 3 },
      '3 allowed texts hold some of these words too, and stay as they are: edit them on the Lint page.',
      `3 allowed texts, for the rules email (1), email (2) and partner: they hold some words of the text you redacted, and members of PA can still read them. ${TAKE} them: a removed one keeps its text.`,
      ['la_1', 'la_2', 'la_3'],
      ', or before you edit the allowed texts',
    ],
    [
      'more than the answer names, beside a rule',
      { lint_rules: ['partner'], lint_rules_count: 1, lint_allow: [{ id: 'la_1', rule: 'email' }, { id: 'la_2', rule: 'partner' }], lint_allow_count: 7 },
      'The lint rule partner and 7 allowed texts hold some of these words too, and stay as they are: edit them on the Lint page.',
      `7 allowed texts, for the rules email, partner and 5 more: they hold some words of the text you redacted, and members of PA can still read them. ${TAKE} them: a removed one keeps its text.`,
      ['la_1', 'la_2'],
      ', or before you edit the rule and the allowed texts',
    ],
    ['rules alone', { lint_rules: ['a', 'b'], lint_rules_count: 4 }, 'The lint rules a, b and 2 more hold some of these words too, and stay as they are: edit them on the Lint page.', null, [], ', or before you edit the rules'],
  ])('says before and after which allowed texts hold the words, never what they say: %s', async (_, keeps, before, after, ids, copies) => {
    Object.assign(plan, { lint_rules: undefined, lint_rules_count: undefined, lint_allow: undefined, lint_allow_count: undefined }, keeps)
    plan.old_text = { state: 'soon', not_cleared: 0 }
    ack = { id: 'rd_1', marker: 'redacted by lead, 12 Oct: a key', counts: plan.counts, old_text: { state: 'soon', not_cleared: 1 }, ...keeps } as never
    const closed = vi.fn()
    const host = document.body.appendChild(document.createElement('div'))
    const root = createRoot(host)
    await act(async () =>
      root.render(
        <MemoryRouter>
          <RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={closed} />
        </MemoryRouter>,
      ),
    )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
      Object.assign(plan, { lint_rules: undefined, lint_rules_count: undefined, lint_allow: undefined, lint_allow_count: undefined })
    })
    expect(document.querySelector('[data-testid="redact-lint"]')?.textContent ?? null).toBe(before)
    // A link here would leave a half-filled form.
    expect(document.querySelector('[data-testid="redact-dialog"] a')).toBeNull()
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'a key')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    const line = document.querySelector('[data-testid="redact-allow"]')
    expect(line?.textContent ?? null).toBe(after)
    // Each leads to its own row, and names the others for Lint to mark.
    const all = [...((plan as { lint_rules?: string[] }).lint_rules ?? []).map((r) => `rule-${r}`), ...ids.map((id) => `allow-${id}`)]
    expect([...(line?.querySelectorAll('a') ?? [])].map((a) => a.getAttribute('href'))).toEqual(
      ids.map((id) => `/w/PA/admin/lint#${[`allow-${id}`, ...all.filter((x) => x !== `allow-${id}`)].join(',')}`),
    )
    expect(document.querySelector('[data-testid="redact-still"]')!.lastElementChild!.textContent).toBe(COPIES.replace('before this', `before this${copies}`))
    // What quotes the words is for Scan to find, which the rules alone need no word about.
    const scan = document.querySelector('[data-testid="redact-scan"]')
    expect(scan?.textContent ?? null).toBe(line && SCAN)
    if (!line) return
    expect(scan!.querySelector('a')!.getAttribute('href')).toBe(`/w/PA/admin/lint#${all.join(',')}`)
    await act(async () => line.querySelector('a')!.click())
    expect(closed).toHaveBeenCalledOnce()
  })

  it.each([
    ['a removed allowed text', { object: 'lint_allow', id: 'la_1', field: 'pattern', rule: 'email' }, SCAN],
    ['a request for one', { object: 'proposal', id: 'pr_1', ticket: 'PA-P3', field: 'body.pattern', rule: 'email' }, SCAN],
    ['a removed rule', { object: 'lint_rule', id: 'lr_1', field: 'pattern', rule: 'partner' }, null],
    ['a note', { object: 'entry', id: 'e_3', ticket: 'PA-2', field: 'body' }, null],
  ])('sends to Scan once it named a removed allowed text or a request for one, and for no other place: %s', async (_, place, said) => {
    Object.assign(plan, { occurrences: [place], occurrences_count: 1, old_text: { state: 'soon', not_cleared: 0 } })
    ack = { id: 'rd_1', marker: 'redacted by lead, 12 Oct: a key', counts: plan.counts, old_text: { state: 'soon', not_cleared: 1 } } as never
    const host = document.body.appendChild(document.createElement('div'))
    const root = createRoot(host)
    await act(async () =>
      root.render(
        <MemoryRouter>
          <RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={() => {}} />
        </MemoryRouter>,
      ),
    )
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'a key')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    const scan = document.querySelector('[data-testid="redact-scan"]')
    expect(scan?.textContent ?? null).toBe(said)
    expect(scan?.querySelector('a')?.getAttribute('href')).toBe(said ? '/w/PA/admin/lint' : undefined)
  })

  it('names first the places that nobody ticked, which people can still read', async () => {
    plan.earlier = [{ target: 0, seq: 4, type: 'ticket.created', at: 1_790_000_000_000, place: 'title', excerpt: 'Deploy notes for the old host' }]
    plan.earlier_count = 1
    // The first is an event that goes with the row the second is, so ticking it takes both.
    plan.occurrences = [
      { object: 'entry', id: 'e_3', ticket: 'PA-2', field: 'was.body', seq: 9, needs: [{ object: 'entry', id: 'e_3', field: 'body' }] },
      { object: 'entry', id: 'e_3', ticket: 'PA-2', field: 'body' },
      { object: 'ticket', id: 't_2', ticket: 'PA-2', field: 'title' },
    ] as never
    plan.occurrences_count = 3
    // Room was made after the plan: the answer's state is what holds.
    plan.old_text = { state: 'no_space', not_cleared: 0 }
    ack = { id: 'rd_1', at: 1, marker: 'redacted by lead, 12 Oct: a key', counts: plan.counts, old_text: { state: 'soon', not_cleared: 1 } }
    const still = async (tick: number[]) => {
      const host = document.body.appendChild(document.createElement('div'))
      const root = createRoot(host)
      await act(async () =>
        root.render(
          <MemoryRouter>
            <RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={() => {}} />
          </MemoryRouter>,
        ),
      )
      const boxes = [...document.querySelectorAll<HTMLInputElement>('[data-testid="redact-dialog"] input[type="checkbox"]')]
      // The earlier value, "only the earlier values", then the three occurrences.
      expect(boxes).toHaveLength(5)
      for (const i of tick) await act(async () => boxes[i].click())
      type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'a key')
      type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
      await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
      const lines = [...document.querySelectorAll('[data-testid="redact-still"] li')].map((x) => x.textContent)
      act(() => root.unmount())
      host.remove()
      return lines
    }
    const file = 'Baton’s database file: Baton clears it on its own, usually within a minute. Until then, Lint says that it is still there.'
    expect(await still([])).toEqual(['4 places in Baton left as they are: they may still show the same words, and each has to be redacted on its own.', file, COPIES])
    expect(await still([0, 2])).toEqual(['1 place in Baton left as it is: it may still show the same words, and has to be redacted on its own.', file, COPIES])
    expect(await still([0, 2, 4])).toEqual([file, COPIES])
  })
})
