// The links an operator hands a human (plan section 6): /invite#<token> and
// /reset#<token>, with "&handle=<handle>" after the token, so the page can
// say which handle it signs in as. Everything after "#" stays in the
// browser.
import { guard } from './guard'

const handleFromLink = guard('ui_link_handle', 'the invitation and reset pages do not read the handle a link names, so the invitee never sees it')

/**
 * Where signing in returns to: this page with its search and its place (#).
 * A link's token is left out, as an invitation link with a mistyped path
 * opens an unknown page behind the sign-in: after "#" it stays in the
 * browser, while next stands in the address's query, which a reload sends.
 */
export function afterSignIn(at: { pathname: string; search: string; hash: string }): string {
  return at.pathname + at.search + (at.hash.startsWith('#bt_') ? '' : at.hash)
}

export interface LinkFragment {
  /** The link's token: the bearer of password.link_accept. */
  token: string
  /** The handle the link signs in as, when it names one. */
  handle?: string
}

/** Reads a link's fragment ("#bt_…&handle=dev-1", with or without "#"). */
export function parseLinkFragment(hash: string): LinkFragment {
  const frag = hash.replace(/^#/, '')
  const i = frag.indexOf('&')
  if (i < 0) return { token: frag }
  const token = frag.slice(0, i)
  if (handleFromLink.off()) return { token }
  const handle = new URLSearchParams(frag.slice(i + 1)).get('handle') ?? undefined
  return { token, handle: handle || undefined }
}
