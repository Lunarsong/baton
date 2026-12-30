// The account page, as the blend's account.html draws it (look step plan,
// section 2.4): Appearance first (the theme, dark by default, and the
// palette, Slate by default, each choice a card with a preview drawn in its
// own colours), then Keyboard (the single-key shortcuts switch, R121c's
// R1-35), Display name, Password, and the connections this person answers
// for, in their groups. Each setting is stored on the account, so it
// follows the person to every browser. A refused choice reads the account
// again, so the page then shows what is stored and the next choice is sent
// against it.
import { useId, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react'
import { api, ApiError, call, type ProblemDoc } from '../api/client'
import { keys } from '../api/queries'
import type { ConnectionRow, ConnectionView } from '../api/types'
import { useApi } from '../api/useApi'
import { Page } from '../components/Page'
import { ProblemNotice } from '../components/ProblemNotice'
import { ListShortfall, ShowWhole } from '../components/Whole'
import { Check, Host } from '../icons'
import { actorShort, ago, plural } from '../lib/format'
import { guard } from '../lib/guard'
import { useNamedSection, useNow } from '../lib/hooks'
import { applyLook, defaultPalette, palettes, type Palette, type Theme } from '../lib/look'
import { myConnectionGroups } from '../lib/myConnections'
import { allPages, moreThanShown } from '../lib/pages'
import { checkNewPassword } from '../lib/password'
import { conflictActor } from '../lib/problem'
import { setSingleKeys } from '../lib/shortcuts'
import { useSubmit } from '../lib/useSubmit'
import { useDraft } from '../lib/drafts'
import { useMe, useSession } from '../session'
import { Badge } from '../ui/Badge'
import { Button } from '../ui/Button'
import { Switch } from '../ui/Check'
import { EmptyState } from '../ui/EmptyState'
import { Panel } from '../ui/Panel'
import { Loading } from '../ui/Spinner'
import { TextField } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import { readSignins, SignInActivity, SIGNINS } from './security/SignInActivity'
import { connectionStatus } from './team/Connections'
import s from './Me.module.css'

const themes: Theme[] = ['dark', 'light']
const themeName: Record<Theme, string> = { dark: 'Dark', light: 'Light' }
const paletteIds = Object.keys(palettes) as Palette[]

/** A line in sentence case, as it stands alone under a name. */
const sentence = (line: string) => line.charAt(0).toUpperCase() + line.slice(1)

/** "Slate or Graphite", from the palettes the build ships. */
const paletteNames = paletteIds.map((p) => palettes[p].name).join(' or ')

/** Change password, from the sign-in activity's notice: the page's own Password section, its first field focused. */
function toPassword() {
  document.getElementById('password')?.scrollIntoView({ block: 'start' })
  document.querySelector<HTMLInputElement>('#password input[name="current_password"]')?.focus({ preventScroll: true })
}

export function MePage() {
  const me = useMe()
  const p = me.person
  return (
    <Page title="Your account" sub={`${p.handle}${p.operator ? ' · operator' : ''} · signed in with a web session`} width={960}>
      <Settings />
      <Setting id="display-name" title="Display name">
        <NameForm key={`name-${p.version}`} />
      </Setting>
      <Setting id="password" title="Password">
        <PasswordForm />
      </Setting>
      <SignInActivity onChangePassword={toPassword} />
      <MyConnections />
    </Page>
  )
}

/**
 * One of the page's sections (the blend's .setting): a region named by its
 * heading, the heading and its line in a 240-pixel column, the body beside
 * it; one column on a phone.
 */
function Setting({ id, title, line, ready, children }: { id: string; title: string; line?: ReactNode; /** False until what it and the sections above it list is read: the address brings it to the top then. */ ready?: boolean; children: ReactNode }) {
  const ref = useNamedSection(id, ready)
  return (
    <section ref={ref} className={s.setting} aria-labelledby={`${id}-title`} id={id} data-testid={`setting-${id}`}>
      <div className={s.head}>
        <h2 id={`${id}-title`}>{title}</h2>
        {line && <p>{line}</p>}
      </div>
      <div className={s.body}>{children}</div>
    </section>
  )
}

type Change = { theme: Theme } | { palette: Palette } | { shortcuts: boolean }

const rereadOnRefusal = guard(
  'ui_settings_reread',
  'a refused theme, palette or switch puts back the account as the page last read it, so the page shows and remembers a look the account no longer stores, and every later choice is refused until a reload',
)

/**
 * A refusal of a setting as the person reads it. A version refusal (the
 * account changed in another tab, browser or session since this page read
 * it) says who changed it and what the page shows now, where the server's
 * words are for an API client; any other refusal is the server's own.
 */
function settingRefusal(e: unknown, me: string, reread: boolean): unknown {
  if (!(e instanceof ApiError) || e.code !== 'version_conflict') return e
  const p = e.problem
  const newest = [...(p.events_since ?? [])].sort((a, b) => b.seq - a.seq)[0]
  const a = conflictActor(p)
  const detail = newest?.yours
    ? 'You changed your account in another tab or an earlier request since this page read it.'
    : a?.handle && a.handle !== me
      ? `Your account was changed by ${actorShort(a)} since this page read it.`
      : a?.handle
        ? 'You changed your account in another browser or session since this page read it.'
        : 'Your account changed since this page read it.'
  const fix = reread ? 'This page now shows what is stored. Choose again.' : 'Reload the page to see what is stored, then choose again.'
  return new ApiError({ ...p, detail, fix } as ProblemDoc)
}

/**
 * Appearance and Keyboard: each choice applies at once and is sent alone
 * (me.update with that field), then the session is read again. One request
 * at a time: while one sends, the groups and the switch ignore a change and
 * say so with aria-disabled, staying focusable, so the keyboard's focus
 * stays where it was. A refusal is said at the top of the section it
 * refused, and the account is read again: the page then shows, applies and
 * remembers the look and switch stored now, and the next choice is sent
 * against the account's version now. If that read fails too, the page puts
 * back the account as it last read it.
 */
function Settings() {
  const me = useMe()
  const { refresh, signedIn } = useSession()
  const toast = useToast()
  const [shown, setShown] = useState<{ theme?: Theme; palette?: Palette; shortcuts?: boolean }>({})
  const [refused, setRefused] = useState<'look' | 'keys'>()
  const [sending, setSending] = useState<keyof Change>()
  const p = me.person
  const theme: Theme = shown.theme ?? (p.theme === 'light' ? 'light' : 'dark')
  const palette: Palette = shown.palette ?? (Object.hasOwn(palettes, p.palette) ? (p.palette as Palette) : defaultPalette)
  const shortcuts = shown.shortcuts ?? p.shortcuts !== false

  const submit = useSubmit(async (change: Change) => {
    setSending(Object.keys(change)[0] as keyof Change)
    setShown((v) => ({ ...v, ...change }))
    if ('theme' in change) applyLook({ theme: change.theme })
    if ('palette' in change) applyLook({ palette: change.palette })
    if ('shortcuts' in change) setSingleKeys(change.shortcuts)
    try {
      await call(() => api.PATCH('/v1/me', { body: { expected_version: p.version, ...change } }))
    } catch (e) {
      // The account as stored now: auth.session applies its look and
      // switch and gives the page its version (session.tsx). A read that
      // fails leaves the account as the page last read it.
      let reread = false
      if (!rereadOnRefusal.off()) {
        try {
          const read = await call(() => api.GET('/v1/auth/session'))
          // Someone else may have signed in from another tab: this one never becomes theirs.
          if (read.person.handle === p.handle) {
            signedIn(read)
            reread = true
          }
        } catch {
          // Said in the refusal's fix: reload to see what is stored.
        }
      }
      if (!reread) {
        applyLook({ theme: p.theme, palette: p.palette })
        setSingleKeys(p.shortcuts !== false)
      }
      setShown({})
      setRefused('shortcuts' in change ? 'keys' : 'look')
      throw settingRefusal(e, p.handle, reread)
    } finally {
      setSending(undefined)
    }
    setRefused(undefined)
    await refresh()
    setShown({})
    if ('theme' in change) toast(`Theme: ${themeName[change.theme]}. It follows you to every browser.`, 'success')
    else if ('palette' in change) toast(`Palette: ${palettes[change.palette].name}. It follows you to every browser.`, 'success')
    else toast(change.shortcuts ? 'Single-key shortcuts on. They stay on in every browser.' : 'Single-key shortcuts off. They stay off in every browser.', 'success')
  })
  const choose = (change: Change) => {
    if (submit.busy) return
    void submit.run(change)
  }
  const busy = submit.busy
  const busyField = busy ? sending : undefined

  return (
    <>
      <Setting id="appearance" title="Appearance" line={`Themes: dark or light, in ${paletteNames}. What you choose follows you to every browser.`}>
        {refused === 'look' && <ProblemNotice error={submit.error} />}
        <ChoiceGroup
          legend="Theme"
          name="theme"
          value={theme}
          busy={busy}
          saving={busyField === 'theme'}
          options={themes.map((t) => ({ value: t, name: themeName[t], isDefault: t === 'dark', look: { theme: t, palette } }))}
          onChoose={(t) => choose({ theme: t as Theme })}
        />
        <ChoiceGroup
          legend="Palette"
          name="palette"
          value={palette}
          busy={busy}
          saving={busyField === 'palette'}
          options={paletteIds.map((id) => ({ value: id, name: palettes[id].name, line: sentence(palettes[id].line), isDefault: id === defaultPalette, look: { theme, palette: id } }))}
          onChoose={(id) => choose({ palette: id as Palette })}
        />
      </Setting>
      <Setting id="keyboard" title="Keyboard">
        {refused === 'keys' && <ProblemNotice error={submit.error} />}
        <div className={s.switchRow}>
          <div className={s.switchText}>
            <b id="shortcuts-label">Single-key shortcuts</b>
            <p id="shortcuts-what">
              Keys such as <kbd>?</kbd> and <kbd>C</kbd> act at once. Turn them off if you use speech input or press keys by accident.
            </p>
          </div>
          <Switch
            aria-labelledby="shortcuts-label"
            aria-describedby="shortcuts-what"
            checked={shortcuts}
            stateWord
            busy={busy}
            onChange={(e) => choose({ shortcuts: e.target.checked })}
            data-testid="shortcuts-switch"
          />
        </div>
      </Setting>
    </>
  )
}

interface Choice {
  value: string
  name: string
  line?: string
  isDefault: boolean
  /** The preview's palette and theme: it draws from that palette's own tokens. */
  look: { theme: Theme; palette: Palette }
}

/**
 * A radio group of labelled cards (the blend's .choice-group): each card a
 * native radio, hidden, named by its name and described by its line, with
 * a preview in its own palette and theme. The arrows move and choose, as a
 * radio group's do; while a change sends they move nothing, and the group
 * says so with aria-disabled.
 */
function ChoiceGroup({ legend, name, value, busy, saving, options, onChoose }: { legend: string; name: string; value: string; busy: boolean; saving: boolean; options: Choice[]; onChoose: (v: string) => void }) {
  const id = useId()
  const hold = (e: KeyboardEvent) => {
    if (busy && ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', ' '].includes(e.key)) e.preventDefault()
  }
  return (
    <fieldset className={s.group} data-testid={`choose-${name}`} onKeyDown={hold}>
      <legend className={s.legend}>
        {legend}
        {saving && (
          <span className={s.saving} role="status">
            <span className={s.spin} aria-hidden="true" />
            Saving…
          </span>
        )}
      </legend>
      <div className={s.choices}>
        {options.map((o) => (
          <label key={o.value} className={s.choice} data-value={o.value}>
            <input
              type="radio"
              name={name}
              value={o.value}
              checked={value === o.value}
              aria-disabled={busy || undefined}
              aria-labelledby={`${id}-${o.value}`}
              aria-describedby={o.line ? `${id}-${o.value}-line` : undefined}
              onChange={() => {
                if (!busy) onChoose(o.value)
              }}
            />
            <Preview {...o.look} />
            <span className={s.choiceRow}>
              <span className={s.radio} aria-hidden="true" />
              <span className={s.choiceText}>
                <span className={s.choiceName} id={`${id}-${o.value}`}>
                  {o.name}
                  {o.isDefault && <span className={s.default}> (default)</span>}
                </span>
                {o.line && (
                  <span className={s.choiceLine} id={`${id}-${o.value}-line`}>
                    {o.line}
                  </span>
                )}
              </span>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

/**
 * A preview (the blend's .pv): a scoped palette in miniature, carrying its
 * data-palette and data-theme, so it draws from that palette's own tokens
 * in that theme whatever the page shows: the page's ground, a workspace
 * tile, the app bar's filled count, a card a decision holds (its edge in
 * the accent's tint) with a line of text, and the accent's fill. Its words
 * are drawn, not read: the card's own name and line say what it is.
 */
function Preview({ theme, palette }: { theme: Theme; palette: Palette }) {
  return (
    <span className={s.preview} data-theme={theme} data-palette={palette} aria-hidden="true" data-testid={`preview-${palette}-${theme}`}>
      <span className={s.pvTop}>
        <span className={s.pvTile}>B</span>
        Board
        <span className={s.pvCount}>2</span>
      </span>
      <span className={s.pvCard}>
        <span className={s.pvText}>
          <b>A ticket</b>
          <span>B-12</span>
        </span>
        <span className={s.pvFill} />
      </span>
    </span>
  )
}

function NameForm() {
  const me = useMe()
  const { refresh } = useSession()
  const toast = useToast()
  const [name, setName] = useState(me.person.display_name)
  const submit = useSubmit(async () => {
    await call(() => api.PATCH('/v1/me', { body: { expected_version: me.person.version, display_name: name.trim() } }))
    await refresh()
    toast('Display name saved.', 'success')
  })
  useDraft(name.trim() !== '' && name.trim() !== me.person.display_name && !submit.busy)
  return (
    <>
      <ProblemNotice error={submit.error} />
      {/* The page's one form shape: the field at the password fields'
          width, its button under it (round 3, R3-59). */}
      <form
        className={s.form}
        onSubmit={(e) => {
          e.preventDefault()
          if (name.trim()) void submit.run()
        }}
      >
        <TextField label="Display name" hideLabel name="display_name" value={name} onChange={(e) => setName(e.target.value)} maxLength={80} />
        <Button type="submit" busy={submit.busy} disabled={name.trim() === me.person.display_name}>
          Save
        </Button>
      </form>
    </>
  )
}

function PasswordForm() {
  const me = useMe()
  const toast = useToast()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const [checked, setChecked] = useState(false)
  const pw = checkNewPassword(next, again, me.person.handle)
  const submit = useSubmit(async () => {
    const r = await call(() => api.POST('/v1/me/password', { body: { current_password: current, new_password: next } }))
    setCurrent('')
    setNext('')
    setAgain('')
    setChecked(false)
    toast(`Password changed; ${plural(r.sessions_ended, 'other session')} signed out.`, 'success')
  })
  function onSubmit(e: FormEvent) {
    e.preventDefault()
    setChecked(true)
    if (current && !pw.password && !pw.again) void submit.run()
  }
  return (
    <form onSubmit={onSubmit} noValidate className={s.form}>
      <ProblemNotice error={submit.error} />
      <TextField label="Current password" type="password" name="current_password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} error={checked && !current ? 'Required.' : undefined} />
      <TextField label="New password" type="password" name="new_password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} hint="12 to 256 characters. Your other web sessions are signed out." error={checked ? pw.password : undefined} />
      <TextField label="New password again" type="password" name="new_password_again" autoComplete="new-password" value={again} onChange={(e) => setAgain(e.target.value)} error={checked ? pw.again : undefined} />
      <Button type="submit" busy={submit.busy}>
        Change password
      </Button>
    </form>
  )
}

function MyConnections() {
  const now = useNow()
  const toast = useToast()
  const connections = useApi(keys.myConnections, () =>
    allPages((cursor?: string) => call(() => api.GET('/v1/connections', { params: { query: { responsible: 'me', limit: 200, cursor } } })), 'connections'),
  )
  // The section above, whose rows push this one down as they come.
  const signins = useApi(SIGNINS, readSignins)
  const confirm = useSubmit(async (c: ConnectionRow) => {
    await call(() => api.POST('/v1/agents/{handle}/connections/{id}/confirm', { params: { path: { handle: c.agent, id: c.id } }, body: { expected_version: c.version } }))
    toast(`You are now the confirmed responsible human for ${c.host_label}.`, 'success')
    await connections.reload()
  })
  const list = connections.data?.connections ?? []
  // The groups: waiting for the viewer's confirmation, counted as Team
  // counts it, so "9 wait for you to confirm" there is 9 here (round 3,
  // R3-59); not enrolled yet; confirmed; and revoked, which a revoked
  // connection is only ever under.
  const groups = myConnectionGroups(list)
  return (
    // Spoken to "you", as every other heading (R3-59).
    <Setting id="connections" ready={[connections, signins].every((r) => r.data || (r.error && !r.loading))} title="Connections you answer for" line="Confirming one says you answer for what its agent does from there, and you are told when it is refused something.">
      <ProblemNotice error={connections.error ?? confirm.error} />
      <ListShortfall shown={list.length} page={connections.data} />
      {connections.loading && !connections.data ? (
        <Loading what="Loading connections" />
      ) : list.length === 0 ? (
        <EmptyState title="None yet.">An admin names you as the responsible human when adding an agent's connection.</EmptyState>
      ) : (
        groups.map((g) => (
          <Panel key={g.id} id={`my-connections-${g.id}-group`} title={g.title} level={3} count={g.rows.length} countOn={g.id === 'confirm'} testid={`my-connections-${g.id}`}>
            <ul className={s.rows}>
              {g.rows.map((c) => (
                <MyConnection key={c.id} m={c} now={now} confirming={confirm.busy} onConfirm={() => void confirm.run(c)} />
              ))}
            </ul>
          </Panel>
        ))
      )}
    </Setting>
  )
}

/**
 * One connection this person answers for (the blend's .conn-row): its
 * host, its agent and workspaces, when it came in and was last used, and
 * Confirm, its "+n more", or what it is. A row cut to its budget names
 * only the first workspaces (and may cut its names): "+N more" fetches the
 * connection whole (connection.get), and a cut row is confirmed only once
 * it shows whole, so the person confirms what the connection really
 * reaches (finding budgets-08). A revoked one is never offered for
 * confirmation.
 */
function MyConnection({ m, now, confirming, onConfirm }: { m: ConnectionRow; now: number; confirming: boolean; onConfirm: () => void }) {
  const [whole, setWhole] = useState<ConnectionView>()
  const show = useSubmit(async () => {
    setWhole((await call(() => api.GET('/v1/agents/{handle}/connections/{id}', { params: { path: { handle: m.agent, id: m.id } } }))).connection)
  })
  const workspaces = whole?.workspaces ?? m.workspaces ?? []
  const more = whole ? 0 : moreThanShown(workspaces.length, m.workspaces_count)
  const cut = !whole && (!!m.truncated || more > 0)
  const st = connectionStatus(whole ?? m, now)
  return (
    <li className={s.row} data-testid="my-connection" data-host={m.host_label}>
      <span className={s.icon} aria-hidden="true">
        <Host />
      </span>
      <div className={s.text}>
        <b>{whole?.host_label ?? m.host_label}</b> for {whole?.agent ?? m.agent} in {workspaces.join(', ')}
        {more > 0 && ` and ${more} more`}
        <span className={s.sub}>
          {st.text}
          {m.last_used_at ? ` · last used ${ago(m.last_used_at, now)}` : ''}
        </span>
        <ProblemNotice error={show.error} />
      </div>
      {m.revoked_at ? (
        <Badge tone="danger">revoked</Badge>
      ) : m.responsible_confirmed_at ? (
        <Badge tone="success">
          <Check size={12} />
          confirmed
        </Badge>
      ) : cut ? (
        <ShowWhole more={more} what={`workspaces of ${m.host_label}, to confirm it`} busy={show.busy} onClick={() => void show.run()} />
      ) : (
        <Button size="sm" busy={confirming} onClick={onConfirm}>
          Confirm
        </Button>
      )}
    </li>
  )
}
