// The workflow editor's Limits and timings tab (workflow-limits.html; slice 3
// plan, section 6, Elsewhere): the claim limits for the workspace, each role
// and each agent; the timings, with the 8 hours a claim keeps without a
// change shown as fixed; and the roles whose agents may take over. Each
// field keeps the text typed into it, and the draft takes only a parsed
// value; a refusal from config.validate is drawn on its field, in words.
import { useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { Config, MemberView, Violation } from '../../api/types'
import { Close, Plus, Warning } from '../../icons'
import { cx } from '../../lib/cx'
import {
  duration,
  heldHint,
  limitsField,
  limitsWords,
  limitText,
  limitWas,
  NO_CHANGE_HINT,
  NO_CHANGE_S,
  parseLimit,
  parseTiming,
  renewWords,
  setLimit,
  setTakeover,
  setTiming,
  shown,
  takeoverRoles,
  timingOf,
  timingWas,
  TIMINGS,
  tooWords,
  typoWords,
  type LimitScope,
  type TimingKey,
} from '../../lib/limits'
import type { Draft } from '../../lib/workflowDraft'
import { Popover, PopoverItem } from '../../ui/Popover'
import s from './Workflow.module.css'

export interface LimitsProps {
  ws: string
  /** The stored config, which "was" and a value typed back read. */
  stored: Config
  draft: Draft
  change: (f: (d: Draft) => Draft) => void
  /** The workspace's members: the roles and agents a limit or the takeover may name. */
  members: readonly Pick<MemberView, 'handle' | 'kind' | 'roles'>[]
  /** config.validate's refusals of this tab's fields. */
  refused: readonly Violation[]
  /** Each field's text while it is typed, by field ("timings.lease_s", "limits.roles.reviewer"). */
  text: Record<string, string>
  setText: (f: (t: Record<string, string>) => Record<string, string>) => void
  /** The fields whose text is not a value. */
  typos: readonly string[]
  /** The workspace's live claims (board.get's claims_held), once the board has answered. */
  held?: number
}

/** A field's element id: "lt-timings-lease_s". */
export function limitsFieldId(field: string): string {
  return `lt-${field.replace(/[^A-Za-z0-9_-]/g, '-')}`
}

/** The workspace's row's line: where it is set, and how many claims are held now. */
function heldWords(held: number | undefined): string {
  const h = heldHint(held)
  return `Set on Config’s Capacity card.${h.endsWith('held now.') ? h.slice('Empty: no limit.'.length) : ''}`
}

export function LimitsTab({ ws, stored, draft, change, members, refused, text, setText, typos, held }: LimitsProps) {
  const cfg = draft.cfg
  const [added, setAdded] = useState<Record<LimitScope, string[]>>({ roles: [], agents: [] })
  const refusal = new Map(refused.map((v) => [limitsField(v.field), v]))
  const typed = (f: string, v: string) => setText((t) => ({ ...t, [f]: v }))
  // A field left with a value shows it as the draft holds it.
  const settle = (f: string) => !typos.includes(f) && setText((t) => (f in t ? Object.fromEntries(Object.entries(t).filter(([k]) => k !== f)) : t))
  const focus = (f: string) => requestAnimationFrame(() => document.getElementById(limitsFieldId(f))?.focus())

  // The words under a field: its refusal or typo, else its line.
  const problem = (f: string, extra = '') =>
    typos.includes(f) ? typoWords(f) : refusal.has(f) ? [limitsWords(f), extra].filter(Boolean).join(' ') : ''

  const roles = [...new Set(members.flatMap((m) => m.roles ?? []))].sort()
  const agents = members.filter((m) => m.kind === 'agent').map((m) => m.handle).sort()
  const named = (scope: LimitScope) => [...new Set([...Object.keys(stored.limits?.[scope] ?? {}), ...Object.keys(cfg.limits?.[scope] ?? {}), ...added[scope]])].sort()

  const limitField = (f: string, before: number | undefined, now: number | undefined, write: (n: number | undefined) => void, props: { label?: string; placeholder?: string; describedBy?: string }) => {
    const bad = problem(f)
    return (
      <input
        id={limitsFieldId(f)}
        className={cx(s.input, s['lt-num'])}
        type="text"
        inputMode="numeric"
        placeholder={props.placeholder}
        aria-label={props.label}
        aria-invalid={bad ? true : undefined}
        aria-describedby={bad ? `${limitsFieldId(f)}-err` : props.describedBy}
        value={text[f] ?? limitText(now)}
        onChange={(e) => {
          typed(f, e.target.value)
          const n = parseLimit(e.target.value)
          if (!Number.isNaN(n)) write(n)
        }}
        onBlur={() => settle(f)}
        data-testid={`lt-field-${f}`}
        data-was={limitWas(before, now) || undefined}
      />
    )
  }

  const pairs = (scope: LimitScope, offer: readonly string[], noun: string) => {
    const names = named(scope)
    const left = offer.filter((n) => !names.includes(n))
    const bad = names.map((n) => `limits.${scope}.${n}`).find((f) => problem(f))
    return (
      <span className={cx(s['lt-c'], s['lt-pairs'])}>
        {names.map((name) => {
          const f = `limits.${scope}.${name}`
          const [before, now] = [stored.limits?.[scope]?.[name], cfg.limits?.[scope]?.[name]]
          const was = limitWas(before, now)
          return (
            <label key={name} className={cx(s['lt-pair'], was && s.changed)}>
              <span>{name}</span>
              {limitField(f, before, now, (n) => change((d) => ({ ...d, cfg: setLimit(d.cfg, scope, n, name) })), { label: was ? `${name}’s limit, changed from ${before || 'none'}` : `${name}’s limit` })}
              {was && <span className={s.was}>{was}</span>}
            </label>
          )
        })}
        <Popover label={`Add ${noun}`} icon={<Plus size={14} />} variant="ghost" size="sm" align="start" fixed testid={`lt-add-${scope}`}>
          {(close) => (
            <div className={s['lt-add']}>
              {left.length ? (
                left.map((n) => (
                  <PopoverItem
                    key={n}
                    onClick={() => {
                      setAdded((a) => ({ ...a, [scope]: [...a[scope], n] }))
                      close()
                      focus(`limits.${scope}.${n}`)
                    }}
                  >
                    {n}
                  </PopoverItem>
                ))
              ) : (
                <p className={s.hint}>{scope === 'roles' ? 'Every role the members hold has a limit here.' : 'Every agent has a limit here.'}</p>
              )}
            </div>
          )}
        </Popover>
        {bad && <Err id={`${limitsFieldId(bad)}-err`}>{problem(bad)}</Err>}
      </span>
    )
  }

  const timingRow = (t: (typeof TIMINGS)[number]) => {
    const f = `timings.${t.key}`
    const id = limitsFieldId(f)
    const now = timingOf(cfg, t.key)
    const was = timingWas(stored, cfg, t.key)
    const bad = problem(f, tooWords(t.key, now))
    return (
      <div key={t.key} className={cx(s['lt-row'], was && s.changed, bad && s.bad)} data-testid={`lt-row-${t.key}`}>
        <label className={s['lt-l']} htmlFor={id}>
          {t.label}
        </label>
        <span className={s['lt-c']}>
          <input
            id={id}
            className={cx(s.input, s['lt-num'])}
            type="text"
            inputMode="decimal"
            aria-invalid={bad ? true : undefined}
            aria-describedby={`${id}-${bad ? 'err' : 'hint'}`}
            value={text[f] ?? shown(now, t.unit)}
            onChange={(e) => {
              typed(f, e.target.value)
              const sec = parseTiming(e.target.value, t.key, [timingOf(stored, t.key), now])
              if (!Number.isNaN(sec)) change((d) => ({ ...d, cfg: setTiming(d.cfg, stored, t.key as TimingKey, sec) }))
            }}
            onBlur={() => settle(f)}
            data-testid={`lt-field-${f}`}
          />
          <span className={s.unit}>{t.unit}</span>
          {was && <span className={s.was}>{was}</span>}
        </span>
        {bad ? <Err id={`${id}-err`}>{bad}</Err> : <span className={s.hint} id={`${id}-hint`}>{t.key === 'lease_s' ? renewWords(now) : t.hint}</span>}
      </div>
    )
  }

  const chosen = takeoverRoles(cfg)
  const offerTk = [...new Set([...roles, ...takeoverRoles(stored), 'coordinator'])].filter((r) => !chosen.includes(r)).sort()
  const tkBad = problem('grants.claim_takeover')
  const wsF = 'limits.workspace'
  const wsWas = limitWas(stored.limits?.workspace, cfg.limits?.workspace)
  const wsBad = problem(wsF)

  return (
    <div role="tabpanel" aria-label="Limits and timings" data-testid="wf-limits">
      <p className={s.explain}>How much work may be held at once, how long a claim lives without word from its holder, and who may take one over. Column limits stay on States and columns.</p>

      <section className={s['lt-sec']} aria-labelledby="lt-lim">
        <h2 id="lt-lim">Claim limits</h2>
        <p className={s['lt-why']}>How many tickets may be held at once. A claim past a limit is refused, and the agent is told which limit; an ended claim never counts.</p>
        <div className={s['lt-rows']}>
          {/* The workspace's number, Agents at once, is set on Config's
              Capacity card (R391); this row reads it and links there. */}
          <div className={cx(s['lt-row'], wsWas && s.changed, wsBad && s.bad)} data-testid="lt-ws">
            <span className={s['lt-l']}>This workspace</span>
            <span className={s['lt-c']}>
              <b data-testid="lt-ws-value">{cfg.limits?.workspace || 'No limit'}</b>
              <Link to={`/w/${ws}/admin/config#capacity`} data-testid="lt-ws-config">
                Agents at once, in Config
              </Link>
            </span>
            {wsBad ? (
              <Err id={`${limitsFieldId(wsF)}-err`}>{wsBad}</Err>
            ) : (
              <span className={s.hint} id="lt-ws-hint">
                {heldWords(held)}
              </span>
            )}
          </div>
          <div className={s['lt-row']}>
            <span className={s['lt-l']}>Each role</span>
            {pairs('roles', roles, 'a role')}
            <span className={s.hint}>A role’s claims, by the role each session acts in.</span>
          </div>
          <div className={s['lt-row']}>
            <span className={s['lt-l']}>Each agent</span>
            {pairs('agents', agents, 'an agent')}
            <span className={s.hint}>Every session of the agent together.</span>
          </div>
        </div>
      </section>

      <section className={s['lt-sec']} aria-labelledby="lt-tim">
        <h2 id="lt-tim">Timings</h2>
        <p className={s['lt-why']}>A holder renews its claim while it works, and reports progress as it goes. These set when a silent holder loses its claim, and when work is called stale.</p>
        <div className={s['lt-rows']}>
          {TIMINGS.flatMap((t) => [
            timingRow(t),
            t.key === 'run_gap_s' && (
              <div key="fixed" className={cx(s['lt-row'], s.fixed)} data-testid="lt-row-fixed">
                <span className={s['lt-l']}>With no change</span>
                <span className={s['lt-c']}>
                  <b>{duration(NO_CHANGE_S)}</b>
                  <span className={s.unit}>fixed</span>
                </span>
                <span className={s.hint}>{NO_CHANGE_HINT}</span>
              </div>
            ),
          ])}
        </div>
      </section>

      <section className={s['lt-sec']} aria-labelledby="lt-tko">
        <h2 id="lt-tko">Who may take over</h2>
        <p className={s['lt-why']}>Roles whose agents may take over another agent’s claim, when its holder is idle, has missed two renewals or has ended its session. A person takes over or breaks a claim from the ticket page; a person’s claim only another person may.</p>
        <div className={s['lt-rows']}>
          <div className={cx(s['lt-row'], tkBad && s.bad)}>
            <span className={s['lt-l']} id="lt-tk-l">
              Roles
            </span>
            <span className={s['lt-c']}>
              <span className={s.picker} role="group" aria-labelledby="lt-tk-l" id={limitsFieldId('grants.claim_takeover')} tabIndex={-1} data-testid="lt-takeover">
                {chosen.map((r) => (
                  <span key={r} className={s.pchip}>
                    {r}
                    <button type="button" aria-label={`Remove ${r}`} onClick={() => change((d) => ({ ...d, cfg: setTakeover(d.cfg, stored, takeoverRoles(d.cfg).filter((x) => x !== r)) }))}>
                      <Close size={12} />
                    </button>
                  </span>
                ))}
                {!chosen.length && <span className={s.hint}>None: no agent may take over.</span>}
                <Popover label="Add a role" icon={<Plus size={14} />} variant="ghost" size="sm" align="start" fixed testid="lt-add-takeover">
                  {(close) => (
                    <div className={s['lt-add']}>
                      {offerTk.length ? (
                        offerTk.map((r) => (
                          <PopoverItem
                            key={r}
                            onClick={() => {
                              change((d) => ({ ...d, cfg: setTakeover(d.cfg, stored, [...takeoverRoles(d.cfg), r]) }))
                              close()
                            }}
                          >
                            {r}
                          </PopoverItem>
                        ))
                      ) : (
                        <p className={s.hint}>Every role the members hold may take over.</p>
                      )}
                    </div>
                  )}
                </Popover>
              </span>
            </span>
            {tkBad && <Err id={`${limitsFieldId('grants.claim_takeover')}-err`}>{tkBad}</Err>}
          </div>
        </div>
      </section>
    </div>
  )
}

function Err({ id, children }: { id: string; children: ReactNode }) {
  return (
    <span className={cx(s.hint, s.err)} id={id}>
      <Warning size={14} />
      {children}
    </span>
  )
}
