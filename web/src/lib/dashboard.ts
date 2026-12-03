// The Dashboard (BAT-244, D115 A): home at /, with four views by ?view=.
// Waiting on you is the default, Your tickets is ?view=tickets, Finished is
// ?view=finished (BAT-249), and the
// Decisions view is the decision list whole, whose own ?tab= keeps its
// meaning. /decide redirects to the Decisions view with every parameter.

export type DashView = 'waiting' | 'tickets' | 'decisions' | 'finished'

/** The view a Dashboard address shows; anything else is Waiting on you. Finished is ?view=finished (BAT-249). */
export function dashView(search: string): DashView {
  const v = new URLSearchParams(search).get('view')
  return v === 'tickets' || v === 'decisions' || v === 'finished' ? v : 'waiting'
}

/** The Dashboard address of view, keeping the switcher's ?ws= only. */
export function dashHref(view: DashView, ws?: string | null): string {
  const p = new URLSearchParams()
  if (view !== 'waiting') p.set('view', view)
  if (ws) p.set('ws', ws)
  const q = p.toString()
  return q ? `/?${q}` : '/'
}

/**
 * The Decisions view's address for an old /decide address's query: every
 * parameter (tab, others, ws, q, open, urgency, kind, ticket) carried
 * through unchanged, after view=decisions.
 */
export function decisionsHref(search = ''): string {
  const rest = new URLSearchParams(search)
  rest.delete('view')
  const q = rest.toString()
  return `/?view=decisions${q ? `&${q}` : ''}`
}
