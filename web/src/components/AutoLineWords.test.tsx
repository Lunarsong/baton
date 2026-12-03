// An Automatic line's words (BAT-225, design C): the handle it names is
// bold and each ticket key it cites is a link, opened in a new tab so a
// draft stays where it is.
import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import type { AssignedView } from '../ui/picker/types'
import { newTicketLine, questionLine } from '../lib/autoAssign'
import { AutoLineWords } from './AutoLineWords'

const sure: AssignedView = { to: 'to', sure: true, reason: 'similar', n: 2, tickets: ['PA-7', 'PA-12'] }
const html = (line: Parameters<typeof AutoLineWords>[0]['line']) => renderToStaticMarkup(<MemoryRouter><AutoLineWords line={line} /></MemoryRouter>)

describe('AutoLineWords', () => {
  it("bolds New ticket's pick and links its keys, whatever the handle is called", () => {
    const out = html(newTicketLine(sure, { type: 'bug', state: 'Ready', ready: 'Ready', filesIn: true }))
    expect(out).toBe('Automatic: <b>to</b> · worked on 2 similar tickets: <a rel="noopener" href="/t/PA-7" target="_blank" data-discover="true">PA-7</a>, <a rel="noopener" href="/t/PA-12" target="_blank" data-discover="true">PA-12</a>.')
  })

  it("bolds a question's addressee once, and leaves a line with no pick as words", () => {
    // Each handle is kept whole on a phone (KeepWhole); the words around it are unchanged.
    const line = html(questionLine({ to: 'impl-2', sure: true, reason: 'on_ticket', n: 0 }, { block: false, ticket: { holder: 'impl-2', assignees: [] } }))
    expect(line.match(/<span class="_whole_[^"]*">impl-2<\/span>/g)).toHaveLength(2)
    expect(line.replace(/<span class="_whole_[^"]*">([^<]*)<\/span>/g, '$1')).toBe("Goes to <b>impl-2</b>: impl-2 holds this ticket&#x27;s claim.")
    expect(html(questionLine(undefined, { block: false }))).toBe('Automatic: the board picks who answers, from who works on the ticket or worked on similar ones.')
  })
})
