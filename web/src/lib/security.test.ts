import { describe, expect, it } from 'vitest'
import type { Notification } from './notifications'
import { dayWords, recentSignIns, secFilter, secHref, secKind, secShown, secWhat, secWhen, secWho, signInBanner, signInLine, signInNotice, unreadSigninRow, type SecurityEvent, type SignIn } from './security'

const now = new Date(2026, 10, 4, 9, 20).getTime()
const at = (d: number, h: number, m: number) => new Date(2026, 10, d, h, m).getTime()
const ev = (e: Partial<SecurityEvent>): SecurityEvent => ({ code: 'unauthenticated', count: 1, minute: at(4, 9, 12), ...e })
const agents = new Set(['impl-2'])

describe('security events', () => {
  it('words each row by its code and rule: a failed sign-in names a handle and no credential', () => {
    const signin = ev({ actor: 'lead', address: '198.51.100.23', count: 5 })
    expect(secKind(signin)).toBe('signin')
    expect(secWhat(signin, secWho(signin, agents))).toBe('Failed sign-in: wrong password.')
    const unknown = ev({ actor: '(unknown)' })
    expect(secWho(unknown, agents)).toEqual({ name: 'A handle no account has', kind: 'none' })
    expect(secWhat(unknown, secWho(unknown, agents))).toBe('Failed sign-in: no account has that handle.')
    const token = ev({ credential: 'tok_1', actor: 'impl-2' })
    expect(secKind(token)).toBe('other')
    expect(secKind(ev({ code: 'rate_limited', actor: 'lead' }))).toBe('signin')
    expect(secKind(ev({ code: 'rate_limited', actor: 'impl-2', credential: 'c_1' }))).toBe('other')
    const twice = ev({ code: 'connection_mismatch', actor: 'impl-2', credential: 'c_1' })
    expect(secKind(twice)).toBe('address')
    expect(secWhat(twice, secWho(twice, agents))).toBe('Its connection was used from another address, so it was refused. Revoke it on Team if that was not impl-2.')
    expect(secKind(ev({ code: 'human_only_decision' }))).toBe('human')
    expect(secKind(ev({ code: 'session_ended' }))).toBe('revoked')
    const lint = ev({ code: 'redaction_lint', rule: 'no-private-keys', actor: 'impl-2', credential: 'c_1' })
    expect(secKind(lint)).toBe('lint')
    expect(secWhat(lint, secWho(lint, agents))).toBe('Lint refused a write: rule no-private-keys.')
    expect(secWhat(ev({ code: 'something_new' }), secWho(ev({}), agents))).toBe('Refused: something_new.')
  })

  it('words a refusal from its operation and object: what was tried, on what, and why (ui_security_tried)', () => {
    const moved = ev({ code: 'human_only', actor: 'impl-2', credential: 'c_1', operation: 'ticket.transition', object: 'PB-7' })
    expect(secWhat(moved, secWho(moved, agents))).toBe('Tried to move PB-7: only a person can do this, in the web UI.')
    const cfg = ev({ code: 'access_required', actor: 'impl-2', credential: 'c_1', operation: 'config.change', object: 'PB' })
    expect(secWhat(cfg, secWho(cfg, agents))).toBe("Tried to change PB's settings: it needs more access than it has.")
    const away = ev({ code: 'connection_mismatch', actor: 'impl-2', credential: 'c_1', operation: 'ticket.transition', object: 'PB-7' })
    expect(secWhat(away, secWho(away, agents))).toBe('Tried to move PB-7 from another address, so it was refused. Revoke its connection on Team if that was not impl-2.')
  })

  it('opens where an operator acts: an agent on Team, a person’s account on Server admin, the operator’s own sign-in activity', () => {
    expect(secHref(secWho(ev({ actor: 'impl-2', credential: 'c_1' }), agents), 'lead')).toBe('/team?q=impl-2')
    expect(secHref(secWho(ev({ actor: 'pat' }), agents), 'lead')).toBe('/admin?q=pat')
    expect(secHref(secWho(ev({ actor: 'lead' }), agents), 'lead')).toBe('/me#signins')
    expect(secHref(secWho(ev({}), agents), 'lead')).toBeUndefined()
    expect(secWho(ev({ actor: 'pat' }), agents).name).toBe('pat’s account')
  })

  it('says when in security.html’s words, and filters by kind and window with the shown count', () => {
    expect(secWhen(at(4, 9, 12), now)).toBe('09:12')
    expect(secWhen(at(3, 17, 2), now)).toBe('Yesterday 17:02')
    expect(dayWords(at(2, 8, 39), now)).toBe('Mon')
    expect(dayWords(at(20, 8, 39) - 30 * 86400_000, now)).toBe('21 Oct')
    const rows = [ev({ actor: 'lead', count: 5 }), ev({ code: 'redaction_lint', actor: 'impl-2', credential: 'c', minute: at(3, 16, 40) }), ev({ actor: 'pat', count: 9, minute: at(1, 11, 5) })]
    expect(secFilter(rows, 'all', 86400_000, now)).toHaveLength(2)
    expect(secFilter(rows, 'signin', 7 * 86400_000, now).map((e) => e.actor)).toEqual(['lead', 'pat'])
    expect(secShown(secFilter(rows, 'all', 7 * 86400_000, now))).toBe('3 rows · 15 events')
    expect(secShown(rows.slice(1, 2))).toBe('1 row · 1 event')
  })
})

describe('sign-in activity', () => {
  const failed: SignIn = { at: at(4, 9, 14), minute: at(4, 9, 12), address: '198.51.100.23', client: 'web', result: 'failed', count: 5, new: true }
  const signedIn: SignIn = { at: at(3, 8, 41), minute: at(3, 8, 41), address: '192.0.2.15', client: 'web', result: 'signed_in', count: 1 }
  const before: SignIn = { at: at(2, 8, 39), minute: at(2, 8, 39), address: '192.0.2.15', client: 'web', result: 'failed', count: 1 }
  const row = (n: Partial<Notification>): Notification => ({ id: 'signin:s1', kind: 'sign_in_failed', at: at(4, 9, 14), text: '5 failed sign-ins to your account, from an address new to you, 09:12 to 09:14', new: true, ...n }) as Notification

  it('words each row: failures from a new address in the warning’s tone, spread over minutes as a span', () => {
    expect(signInLine(failed, now)).toEqual({ tone: 'warn', title: '5 failed sign-ins', address: '198.51.100.23', meta: 'new to you · today 09:12 to 09:14' })
    expect(signInLine(signedIn, now)).toEqual({ tone: 'ok', title: 'Signed in', address: '192.0.2.15', meta: 'yesterday 08:41' })
    expect(signInLine(before, now)).toEqual({ tone: 'fail', title: '1 failed sign-in', address: '192.0.2.15', meta: 'used before · Mon 08:39' })
    expect(signInLine({ ...before, result: 'throttled', count: 2 }, now).title).toBe('2 sign-ins held back')
    expect(recentSignIns([failed, { ...before, at: now - 31 * 86400_000 }], now)).toEqual([failed])
  })

  it('opens with a notice while the bell’s failed sign-ins row is unread (ui_signin_notice_new)', () => {
    const unread = unreadSigninRow([row({ id: 'signin:old', at: at(1, 9, 0) }), row({}), { ...row({}), kind: 'claim_broken' } as Notification])
    expect(unread?.id).toBe('signin:s1')
    expect(signInNotice(unread, [failed, signedIn, before], now)).toEqual({ count: 5, addresses: ['198.51.100.23'], span: 'today 09:12 to 09:14' })
    expect(signInNotice(row({ new: false }), [failed], now)).toBeUndefined()
    expect(unreadSigninRow([row({ new: false })])).toBeUndefined()
    // Rows paged out: the row's own count still says it.
    expect(signInNotice(row({}), [], now)?.count).toBe(5)
  })

  it('the next sign-in’s banner reads the row’s count and whether one address or several', () => {
    expect(signInBanner(row({}))).toEqual({ lead: '5 failed sign-ins to your account', rest: ' while you were away, from an address new to you.' })
    expect(signInBanner(row({ text: '7 failed sign-ins to your account, from addresses new to you, 09:12 to 09:30' })).rest).toBe(' while you were away, from addresses new to you.')
  })
})
