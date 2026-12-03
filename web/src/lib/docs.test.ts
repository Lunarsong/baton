import { describe, expect, it } from 'vitest'
import { aboutFold, aboutRows, arcWords, asThread, changedByName, changedWords, changeWord, chipNames, choices, commentFromHash, commentPlace, commentWords, designDocWords, docHref, docListQuery, docPages, filterCount, linkedHere, mayWriteDocs, proposalHref, readWhole, resolvedLabel, resolvedWords, savedLine, savedWords, sectionBody, sectionOnScreen, sinceRead, staleSentence, stateSaid, threadPages, threads, threadWords, updateWords, type AboutRow, type DocComment, type DocRow, type DocThread } from './docs'

const MIN = 60_000
const HOUR = 60 * MIN
const DAY = 24 * HOUR

function row(over: Partial<DocRow>): DocRow {
  return { key: 'PA-1', title: 'A design', author: 'lead', changed_at: 0, version: 1, ...over }
}

describe('a document row in words (docs.html)', () => {
  it('says its open comments, 0 when none', () => {
    expect(commentWords(3)).toBe('3 open')
    expect(commentWords(0)).toBe('0')
    expect(commentWords(undefined)).toBe('0')
  })
  it('says, under the arc page’s Design row, who wrote a document and its open comments when it has any, and no section count (R360)', () => {
    expect(designDocWords({ author: 'plan-1', open_comments: 2 })).toBe('a design document in Baton, by plan-1 · 2 comments')
    expect(designDocWords({ author: 'plan-1', open_comments: 1 })).toBe('a design document in Baton, by plan-1 · 1 comment')
    expect(designDocWords({ author: 'lead', open_comments: 0 })).toBe('a design document in Baton, by lead')
    expect(designDocWords({ author: 'lead' })).toBe('a design document in Baton, by lead')
  })
  it('says how many sections need updating, and nothing when none do', () => {
    expect(updateWords(1)).toBe('1 section needs updating')
    expect(updateWords(2)).toBe('2 sections need updating')
    expect(updateWords(0)).toBeUndefined()
    expect(updateWords(undefined)).toBeUndefined()
  })
  it('names its arc, the first and how many more, or No arc', () => {
    expect(arcWords(['PA-40'])).toBe('PA-40')
    expect(arcWords(['PA-40', 'PA-20', 'PA-50'])).toBe('PA-40 +2')
    expect(arcWords([])).toBe('No project')
    expect(arcWords(null)).toBe('No project')
  })
  it('says when it changed as the list draws it', () => {
    const now = 100 * DAY
    expect(changedWords(now - 20_000, now)).toBe('just now')
    expect(changedWords(now - 10 * MIN, now)).toBe('10 min ago')
    expect(changedWords(now - HOUR, now)).toBe('1 h ago')
    expect(changedWords(now - DAY - HOUR, now)).toBe('yesterday')
    expect(changedWords(now - 2 * DAY, now)).toBe('2 days ago')
    expect(changedWords(now - 40 * DAY, now)).toBe(new Date(now - 40 * DAY).toISOString().slice(0, 10))
  })
})

describe('the filters (doc.list)', () => {
  it('send only what is on, the search trimmed', () => {
    expect(docListQuery({ q: '  ', needs: false })).toEqual({})
    expect(docListQuery({ q: ' refund ', arc: 'PA-40', author: 'plan-1', needs: true })).toEqual({ q: 'refund', arc: 'PA-40', author: 'plan-1', needs: 'updating' })
  })
  it('count the filters on, the search apart', () => {
    expect(filterCount({ q: 'x', needs: false })).toBe(0)
    expect(filterCount({ q: '', arc: 'PA-40', author: 'lead', needs: true })).toBe(3)
  })
  it("offer each arc and author the rows name, once, in order", () => {
    const rows = [row({ arcs: ['PA-40'], author: 'plan-1' }), row({ arcs: ['PA-20', 'PA-40'], author: 'lead' }), row({ arcs: null, author: 'plan-1' })]
    expect(choices(rows, 'arc')).toEqual(['PA-20', 'PA-40'])
    expect(choices(rows, 'author')).toEqual(['lead', 'plan-1'])
  })
})

describe('reading every page', () => {
  it('follows next until the last page', async () => {
    const pages: Record<string, { docs: DocRow[]; next?: string }> = { '': { docs: [row({ key: 'PA-1' })], next: 'c2' }, c2: { docs: [row({ key: 'PA-2' })], next: 'c3' }, c3: { docs: [row({ key: 'PA-3' })] } }
    const out = await docPages(async (cursor) => pages[cursor ?? ''])
    expect(out.docs.map((d) => d.key)).toEqual(['PA-1', 'PA-2', 'PA-3'])
    expect(out.more).toBe(false)
  })
  it('stops at its cap and says more are left', async () => {
    const out = await docPages(async (cursor) => ({ docs: [row({ key: cursor ?? 'first' })], next: `${cursor ?? ''}n` }), 3)
    expect(out.docs).toHaveLength(3)
    expect(out.more).toBe(true)
  })
  it('stops on a cursor that repeats', async () => {
    const out = await docPages(async () => ({ docs: [row({})], next: 'same' }))
    expect(out.docs).toHaveLength(2)
    expect(out.more).toBe(false)
  })
})

describe('where a document opens', () => {
  it('at its top, a section or a comment (R329)', () => {
    expect(docHref('PA', 'PA-40')).toBe('/w/PA/docs/PA-40')
    expect(docHref('PA', 'PA-40', { section: 'h3' })).toBe('/w/PA/docs/PA-40#h3')
    expect(docHref('PA', 'PA-40', { comment: 'c12' })).toBe('/w/PA/docs/PA-40#comment-c12')
  })
})

describe('who writes', () => {
  it('a member or an admin; a viewer reads', () => {
    expect(mayWriteDocs('admin')).toBe(true)
    expect(mayWriteDocs('member')).toBe(true)
    expect(mayWriteDocs('viewer')).toBe(false)
    expect(mayWriteDocs(undefined)).toBe(false)
  })
})

describe('a document whole, its threads and where its comments sit (doc.html)', () => {
  const c = (id: string, at: number, reply_to?: string): DocComment => ({ id, at, body: id, by: 'lead', on_version: 1, reply_to })

  it('reads the head, then each section in the outline order, without its heading line', async () => {
    const asked: (string | undefined)[] = []
    const whole = await readWhole(async (section) => {
      asked.push(section)
      if (!section) return { key: 'PA-9', title: 'Guest checkout', version: 2, saved_at: 1, saved_by: 'lead', outline: [{ id: 'h1', heading: 'Guest checkout', level: 1 }, { id: 'h2', heading: 'The problem', level: 2, open_comments: 1 }] }
      return { key: 'PA-9', title: 'Guest checkout', version: 2, saved_at: 1, saved_by: 'lead', section: { id: section, heading: section, level: 2 }, text: `## ${section}\n\nWords of ${section}.\n`, comments: section === 'h2' ? [c('c1', 5)] : null, names: section === 'h2' ? [{ kind: 'ticket', name: 'PA-12', state: 'Done' }] : null }
    })
    expect(asked).toEqual([undefined, 'h1', 'h2'])
    expect(whole.sections.map((s) => [s.n, s.outline.id, s.body, s.comments.length, s.names.map((n) => n.name)])).toEqual([
      [1, 'h1', 'Words of h1.\n', 0, []],
      [2, 'h2', 'Words of h2.\n', 1, ['PA-12']],
    ])
  })

  it('chips a section’s tickets and arcs, and leaves decisions, operations, states and files to the text', () => {
    const names = chipNames([
      { kind: 'ticket', name: 'PA-12', state: 'Done' },
      { kind: 'arc', name: 'PA-40', state: 'Building' },
      { kind: 'decision', name: 'PA-D7' },
      { kind: 'operation', name: 'doc.read' },
      { kind: 'state', name: 'Done' },
      { kind: 'file', name: 'web/src/App.tsx' },
    ])
    expect(names.map((n) => n.name)).toEqual(['PA-12', 'PA-40'])
  })

  it('lists what links here: the arcs whose Design row names it, the decisions whose Links name it, then each linked ticket once, read from its end', () => {
    const rows = linkedHere(
      ['PA-40'],
      [
        { id: 'l1', kind: 'relates-to', ticket: 'PA-42', version: 1 },
        { id: 'l2', kind: 'duplicates', ticket: 'PA-43', reverse: true, version: 1 },
        { id: 'l3', kind: 'supersedes', ticket: 'PA-44', version: 1 },
        { id: 'l4', kind: 'relates-to', ticket: 'PA-40', version: 1 },
        { id: 'l5', kind: 'relates-to', ticket: 'PA-45', removed: true, version: 1 },
        { id: 'l6', kind: 'external', url: 'https://example.com/pr/1', version: 1 },
      ],
      [{ key: 'PA-D7', question: 'Which applies first?', state: 'open' }],
    )
    expect(rows).toEqual([
      { key: 'PA-40', why: 'The project’s Design row', to: '/t/PA-40' },
      { key: 'PA-D7', why: 'Links: this document', to: '/d/PA-D7' },
      { key: 'PA-42', why: 'Links to this document', to: '/t/PA-42' },
      { key: 'PA-43', why: 'Duplicates this document', to: '/t/PA-43' },
      { key: 'PA-44', why: 'Superseded by this document', to: '/t/PA-44' },
    ])
  })

  it('names the section a decision’s Links point to, and the arc by its title (R351, R355)', () => {
    const decisions = [
      { key: 'PA-D7', question: 'Which applies first?', state: 'open', section: 'h3' },
      { key: 'PA-D8', question: 'Gone?', state: 'open', section: 'h9' },
    ]
    expect(linkedHere(['PA-40'], [], decisions, { sections: new Map([['h3', 3]]), titles: { 'PA-40': 'Guest checkout' } })).toEqual([
      { key: 'PA-40', title: 'Guest checkout', why: 'The project’s Design row', to: '/t/PA-40' },
      { key: 'PA-D7', why: 'Links: section 3', to: '/d/PA-D7' },
      { key: 'PA-D8', why: 'Links: this document', to: '/d/PA-D8' },
    ])
  })

  it('keeps a section text that does not start with a heading as it is', () => {
    expect(sectionBody('Just words.')).toBe('Just words.')
    expect(sectionBody('# Title')).toBe('')
    expect(sectionBody(undefined)).toBe('')
  })

  it('groups replies under the comment they answer, a reply to a reply in the same thread, oldest first; a reply to a thread not listed (resolved) is left out', () => {
    const got = threads([c('r2', 30, 'r1'), c('a', 10), c('r1', 20, 'a'), c('b', 15), c('lost', 40, 'gone')])
    expect(got.map((t) => [t.root.id, t.replies.map((r) => r.id)])).toEqual([
      ['a', ['r1', 'r2']],
      ['b', []],
    ])
  })

  it('puts comments beside by default, as chosen on a wide screen, and always under below 1,100 pixels', () => {
    expect(commentPlace(undefined, 1280)).toBe('beside')
    expect(commentPlace('under', 1280)).toBe('under')
    expect(commentPlace('beside', 1099)).toBe('under')
    expect(commentPlace(undefined, 390)).toBe('under')
  })

  it('reads the comment a link names, and the folded row in words', () => {
    expect(commentFromHash('#comment-dc_7')).toBe('dc_7')
    expect(commentFromHash('#h3')).toBeUndefined()
    expect(threadWords(1)).toBe('1 comment')
    expect(threadWords(3)).toBe('3 comments')
  })
})

describe('what the page reads from B1e: who saved, About, Needs updating, threads (doc.html, R349)', () => {
  const now = 10 * DAY

  it('names the version read’s saver in the meta line, not the document’s creator', () => {
    expect(savedWords({ version: 6, saved_by: 'dev-2', saved_at: now - 2 * HOUR }, now)).toBe('Version 6, saved by dev-2 2 h ago')
    expect(savedWords({ version: 1, saved_by: 'lead', saved_at: now - DAY }, now)).toBe('Version 1, saved by lead yesterday')
  })

  it('folds the meta line to one line on a phone: the saver, the version and when (design-docs-phone.html)', () => {
    expect(savedLine({ version: 7, saved_by: 'plan-1', saved_at: now - 10 * 60_000 }, now)).toBe('plan-1 · version 7 · 10 min ago')
    expect(savedLine({ version: 1, saved_by: 'lead', saved_at: now - DAY }, now)).toBe('lead · version 1 · yesterday')
  })

  it('gives About each key with its state, an arc its title, and a changed key what changed', () => {
    const changed = changedByName([{ needs: undefined }, { needs: { through: 1, changed: [{ kind: 'decision', name: 'PA-D7', change: 'answered_again' }] } }, { needs: { through: 1, changed: [{ kind: 'decision', name: 'PA-D7', change: 'withdrawn' }] } }])
    expect([...changed]).toEqual([['PA-D7', 'answered again']])
    expect(aboutRows({ arcs: ['PA-40'], tickets: ['PA-41', 'PA-44'], decisions: ['PA-D7'], states: { 'PA-40': 'building', 'PA-41': 'done', 'PA-D7': 'answered' }, titles: { 'PA-40': 'Guest checkout' } }, changed)).toEqual([
      { key: 'PA-40', kind: 'arc', title: 'Guest checkout', st: 'building', changed: false },
      { key: 'PA-41', kind: 'ticket', st: 'done', changed: false },
      { key: 'PA-44', kind: 'ticket', st: undefined, changed: false },
      { key: 'PA-D7', kind: 'decision', st: 'answered again', changed: true },
    ])
  })

  it('folds About on a phone to two names, the changed ones first, then the arc and the decision, with +N for the rest (design-docs-phone.html)', () => {
    const r = (key: string, kind: AboutRow['kind'], changed = false): AboutRow => ({ key, kind, changed })
    const five = [r('PA-40', 'arc'), r('PA-41', 'ticket'), r('PA-42', 'ticket'), r('PA-43', 'ticket'), r('PA-D7', 'decision')]
    expect(aboutFold(five)).toEqual({ shown: [five[0], five[4]], more: 3 })
    const two = [r('PA-40', 'arc'), r('PA-41', 'ticket', true), r('PA-42', 'ticket'), r('PA-43', 'ticket', true), r('PA-D7', 'decision')]
    expect(aboutFold(two)).toEqual({ shown: [two[1], two[3]], more: 3 })
    const one = [r('PA-41', 'ticket'), r('PA-42', 'ticket'), r('PA-43', 'ticket'), r('PA-D7', 'decision', true)]
    expect(aboutFold(one)).toEqual({ shown: [one[0], one[3]], more: 2 })
    // At most two names (R362): three changed show two and +1; two names show whole.
    const three = [r('PA-41', 'ticket', true), r('PA-42', 'ticket', true), r('PA-43', 'ticket', true)]
    expect(aboutFold(three)).toEqual({ shown: [three[0], three[1]], more: 1 })
    expect(aboutFold(five.slice(0, 3))).toEqual({ shown: [five[0], five[1]], more: 1 })
    expect(aboutFold(five.slice(0, 2))).toEqual({ shown: five.slice(0, 2), more: 0 })
  })

  it('says what changed, whom Baton asked and the edit that waits, or that no agent can be asked', () => {
    const say = (r: ReturnType<typeof staleSentence>) => r.names.map((p) => ('text' in p ? p.text : `[${p.name}]`)).join('') + r.asked + (r.proposal ? `[${r.proposal}]` : '') + r.after
    const one = { through: 1, changed: [{ kind: 'decision' as const, name: 'PA-D7', change: 'answered_again' as const }] }
    expect(say(staleSentence({ ...one, asked: 'plan-1', proposal: 'PA-P14' }, 'plan-1'))).toBe('This section names [PA-D7], which was answered again. Baton asked plan-1, the document’s agent, and its edit [PA-P14] waits for review.')
    expect(say(staleSentence({ ...one, asked: 'plan-1' }, 'plan-1'))).toBe('This section names [PA-D7], which was answered again. Baton asked plan-1, the document’s agent.')
    expect(say(staleSentence({ ...one, proposal: 'PA-P14' }, 'plan-1'))).toBe('This section names [PA-D7], which was answered again. plan-1’s edit [PA-P14] waits for review.')
    expect(say(staleSentence({ ...one }, undefined))).toBe('This section names [PA-D7], which was answered again. This document has no agent to ask.')
    const many = staleSentence({ through: 1, changed: [{ kind: 'ticket', name: 'PA-1', change: 'reopened' }, { kind: 'arc', name: 'PA-2', change: 'sent_back' }, { kind: 'state', name: 'in-review', change: 'gone' }], changed_more: 2 }, 'plan-1')
    expect(say(many)).toBe('This section names [PA-1], which was reopened, [PA-2], which was sent back, and [in-review], which is gone. 2 more names changed too.')
    expect(changeWord('plan_approved')).toBe('plan approved')
    expect(proposalHref('PA', 'PA-40', 'PA-P14')).toBe('/w/PA/docs/PA-40?proposal=PA-P14')
  })

  it('says a ticket’s state by its workflow label and an arc’s in the arc page’s words, in About and the chips (R355)', () => {
    // The workflow's label wins over the key made words ("Doing", not "In progress").
    const label = (k: string) => ({ 'in-progress': 'Doing' })[k] ?? k
    expect(stateSaid('ticket', 'in-progress', label)).toBe('Doing')
    expect(stateSaid('ticket', 'done', label)).toBe('Done')
    expect(stateSaid('arc', 'building', label)).toBe('Building')
    expect(stateSaid('decision', 'answered', label)).toBe('answered')
    const say = (kind: string, st: string) => stateSaid(kind, st, label)
    expect(aboutRows({ arcs: ['PA-40'], tickets: ['PA-42', 'PA-43'], decisions: ['PA-D7'], states: { 'PA-40': 'building', 'PA-42': 'in-progress', 'PA-43': 'done', 'PA-D7': 'answered' }, titles: { 'PA-40': 'Guest checkout' } }, new Map([['PA-D7', 'answered again']]), say).map((r) => [r.title, r.st].filter(Boolean).join(' · '))).toEqual(['Guest checkout · Building', 'Doing', 'Done', 'answered again'])
  })

  it('names who changed each name and when, with the answer given and the one it replaced, as doc.html words PA-D7 (R351)', () => {
    const say = (r: ReturnType<typeof staleSentence>) => r.names.map((p) => ('text' in p ? p.text : `[${p.name}]`)).join('') + r.asked + (r.proposal ? `[${r.proposal}]` : '') + r.after
    const again = { kind: 'decision' as const, name: 'PA-D7', change: 'answered_again' as const, by: 'lead', at: now - 3_600_000, seq: 9, answer: 'a link in the receipt email', replaced: 'the order number and email' }
    expect(say(staleSentence({ through: 9, changed: [again], asked: 'plan-1', proposal: 'PA-P14' }, 'plan-1', now))).toBe(
      'This section names [PA-D7], which lead answered again 1 h ago: a link in the receipt email, where the answer was the order number and email. Baton asked plan-1, the document’s agent, and its edit [PA-P14] waits for review.',
    )
    const plan = { kind: 'arc' as const, name: 'PA-40', change: 'plan_approved' as const, by: 'review-1', at: now - 2 * DAY, seq: 4 }
    const gone = { kind: 'operation' as const, name: 'doc.read', change: 'gone' as const }
    expect(say(staleSentence({ through: 9, changed: [plan, gone] }, undefined, now))).toBe('This section names [PA-40], whose plan review-1 approved 2 days ago, and [doc.read], which is gone. This document has no agent to ask.')
    // Since the read: the changes after the seq the mark sent, as a line says them.
    expect(sinceRead({ through: 12, changed: [again, { ...again, name: 'PA-D8', seq: 12, by: 'pat' }] }, 9)).toBe('Since you read it, PA-D8 was answered again by pat, so this section still needs updating.')
    expect(sinceRead({ through: 9, changed: [again] }, 9)).toBe('')
  })

  it('says the waiting edit was decided once proposal.get says so, and offers no review of it (R355)', () => {
    const say = (r: ReturnType<typeof staleSentence>) => r.names.map((p) => ('text' in p ? p.text : `[${p.name}]`)).join('') + r.asked + (r.proposal ? `[${r.proposal}]` : '') + r.after
    const nu = { through: 9, changed: [{ kind: 'ticket' as const, name: 'PA-42', change: 'closed' as const }], asked: 'plan-1', proposal: 'PA-P14' }
    const head = 'This section names [PA-42], which was closed. Baton asked plan-1, the document’s agent, and its edit [PA-P14]'
    expect(say(staleSentence(nu, 'plan-1', now, { state: 'pending' }))).toBe(`${head} waits for review.`)
    expect(staleSentence(nu, 'plan-1', now, { state: 'pending' }).decided).toBe(false)
    expect(say(staleSentence(nu, 'plan-1', now, { state: 'denied', by: 'lead', at: now - 3_600_000 }))).toBe(`${head} was denied by lead 1 h ago.`)
    expect(staleSentence(nu, 'plan-1', now, { state: 'denied', by: 'lead', at: now }).decided).toBe(true)
    expect(say(staleSentence(nu, 'plan-1', now, { state: 'approved', by: 'lead', at: now - 2 * DAY }))).toBe(`${head} was approved by lead 2 days ago.`)
    expect(say(staleSentence(nu, 'plan-1', now, { state: 'withdrawn', by: 'plan-1', at: now }))).toBe(`${head} was withdrawn by plan-1 just now.`)
    expect(say(staleSentence(nu, 'plan-1', now, { state: 'expired' }))).toBe(`${head} expired before anyone reviewed it.`)
    expect(say(staleSentence({ ...nu, asked: undefined }, 'plan-1', now, { state: 'denied', by: 'lead', at: now }))).toBe('This section names [PA-42], which was closed. plan-1’s edit [PA-P14] was denied by lead just now.')
  })

  it('counts the Resolved tab honestly: no number when the read failed, and a plus when it stopped short', () => {
    expect(resolvedLabel(3, false, false)).toBe('Resolved 3')
    expect(resolvedLabel(0, true, false)).toBe('Resolved')
    expect(resolvedLabel(400, false, true)).toBe('Resolved 400+')
  })

  it('reads every page of resolved threads and words who resolved each, and when', async () => {
    const t = (id: string): DocThread => ({ id, at: 1, body: id, by: 'pat', on_version: 1, section: 'h4', resolved_by: 'lead', resolved_at: now - 4 * DAY, replies: [{ id: `${id}r`, at: 2, body: 'r', by: 'lead', on_version: 1, reply_to: id }], replies_more: 0 })
    const pages: Record<string, { threads: DocThread[]; next?: string }> = { '': { threads: [t('a')], next: 'c1' }, c1: { threads: [t('b')], next: 'c1' } }
    const read = await threadPages(async (cursor) => pages[cursor ?? '']!)
    expect(read.threads.map((x) => x.id)).toEqual(['a', 'b'])
    expect(read.more).toBe(false)
    expect((await threadPages(async (c) => ({ threads: [t(c ?? 'x')], next: `${c ?? ''}n` }), 3)).more).toBe(true)
    const th = asThread(read.threads[0]!)
    expect(th.root).not.toHaveProperty('section')
    expect([th.root.id, th.replies.map((r) => r.id)]).toEqual(['a', ['ar']])
    expect(resolvedWords(th.root, now)).toBe('Resolved by lead, 4 days ago')
    expect(resolvedWords({}, now)).toBe('Resolved')
  })

  it('marks a section a link opened until a scroll, the last section at the page’s end, else the last whose top reached the band', () => {
    const tops = [{ id: 'h1', top: -900 }, { id: 'h2', top: -100 }, { id: 'h3', top: 300 }, { id: 'h4', top: 529 }]
    expect(sectionOnScreen(tops, 320, false)).toBe('h3')
    expect(sectionOnScreen(tops, 320, true)).toBe('h4')
    expect(sectionOnScreen(tops, 320, true, 'h3')).toBe('h3')
    expect(sectionOnScreen(tops, 320, true, 'gone')).toBe('h4')
    expect(sectionOnScreen([{ id: 'h1', top: 600 }], 320, false)).toBe('h1')
    expect(sectionOnScreen([], 320, true)).toBeUndefined()
  })
})
