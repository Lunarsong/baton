// The arc's empty Decisions line (BAT-111): it names the decisions the
// arc's tickets wait on, read from the rollup's open waits, and says "wait
// on", since one whose answer waits on a ratification that holds its
// tickets is still waited on.
import { renderToStaticMarkup } from 'react-dom/server'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { ArcDecisionsNone } from './ArcPage'

const line = (rollup: Parameters<typeof ArcDecisionsNone>[0]['rollup']) =>
  renderToStaticMarkup(
    <MemoryRouter>
      <ArcDecisionsNone rollup={rollup} />
    </MemoryRouter>,
  )

describe('ArcDecisionsNone', () => {
  it('names each decision its tickets wait on once, as a link, and no other wait', () => {
    const html = line({ blocked: [{ key: 'PA-3', decision: 'PA-D2' }, { key: 'PA-4', decision: 'PA-D2' }, { key: 'PA-5', owed_by: 'lead' }, { key: 'PA-6', decision: 'PA-D7' }] } as never)
    expect(html).toContain('None on this project itself; its tickets wait on')
    expect(html.match(/href="\/d\/PA-D2"/g)).toHaveLength(1)
    expect(html).toContain('href="/d/PA-D7"')
    expect(html).not.toContain('lead')
    expect(html).not.toContain('open')
  })

  it('says its tickets wait on none when no wait is a decision', () => {
    expect(line({ blocked: [{ key: 'PA-5', owed_by: 'lead' }] } as never)).toBe('None on this project, and its tickets wait on none.')
    expect(line(undefined)).toBe('None on this project, and its tickets wait on none.')
  })
})
