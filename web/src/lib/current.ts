// Which workspace the page is about: the one in its path (/w/PA/board), the
// one a ticket, decision or proposal key names (/t/PA-7, /d/PA-D16,
// /p/PA-P1; audit F06), else the one used last.

const workspaceKey = /^[A-Z][A-Z0-9]{1,9}$/

/** The workspace key in a path, if it names one. */
export function wsFromPath(pathname: string): string | undefined {
  const w = /^\/w\/([^/]+)/.exec(pathname)
  if (w) return workspaceKey.test(w[1]) ? w[1] : undefined
  const t = /^\/t\/([^/]+)/.exec(pathname)
  if (t) return wsOfTicket(decodeURIComponent(t[1]))
  const dp = /^\/(d|p)\/([^/]+)/.exec(pathname)
  if (dp) {
    const k = new RegExp(`^(.+)-${dp[1] === 'd' ? 'D' : 'P'}\\d+$`).exec(decodeURIComponent(dp[2]))
    return k && workspaceKey.test(k[1]) ? k[1] : undefined
  }
  return undefined
}

/** A ticket key's workspace: "PA-7" is in PA. */
export function wsOfTicket(key: string): string | undefined {
  const i = key.lastIndexOf('-')
  if (i <= 0) return undefined
  const ws = key.slice(0, i)
  return workspaceKey.test(ws) ? ws : undefined
}

const storeKey = 'baton.workspace'

/** Where the last workspace is kept: per account, so two people on one browser keep their own (round 1, R1-07). */
function keyFor(account?: string): string {
  return account ? `${storeKey}:${account}` : storeKey
}

/** Remembers the workspace last shown, in this browser only. */
export function rememberWs(ws: string, account?: string): void {
  try {
    localStorage.setItem(keyFor(account), ws)
  } catch {
    // Storage can be off; the choice is only a convenience.
  }
}

export function lastWs(account?: string): string | undefined {
  try {
    return localStorage.getItem(keyFor(account)) ?? undefined
  } catch {
    return undefined
  }
}

const ticketKey = 'baton.ticket'

/**
 * Remembers the ticket last opened, per account, in this browser only, so a
 * phone's board opens on that ticket's state (round 2, R2-77).
 */
export function rememberTicket(key: string, account?: string): void {
  try {
    localStorage.setItem(account ? `${ticketKey}:${account}` : ticketKey, key)
  } catch {
    // Storage can be off; the choice is only a convenience.
  }
}

export function lastTicket(account?: string): string | undefined {
  try {
    return localStorage.getItem(account ? `${ticketKey}:${account}` : ticketKey) ?? undefined
  } catch {
    return undefined
  }
}
