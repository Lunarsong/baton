// Team's paragraph on the arcs permission (BAT-111, team-arcs-permission.html
// :211): in one workspace it ends with that workspace's admins by handle,
// "here, lead"; under All workspaces, or before the members are read, it
// names none.
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ArcsGrant } from './ArcsGrant'

const text = (where: string, admins?: string[]) => renderToStaticMarkup(<ArcsGrant where={where} admins={admins} />).replace(/<[^>]+>/g, '')

describe('ArcsGrant', () => {
  it("names one workspace's admins by handle", () => {
    expect(text('Project A', ['lead'])).toContain('An admin of Project A gives it or takes it away, and holds it at edit: here, lead.')
    expect(text('Project A', ['design', 'lead', 'qa'])).toContain('holds it at edit: here, design, lead and qa.')
  })

  it('names none under All workspaces or before the members are read', () => {
    expect(text('a workspace')).toContain('An admin of a workspace gives it or takes it away, and holds it at edit.')
    expect(text('Project A', [])).toMatch(/holds it at edit\.$/)
  })
})
