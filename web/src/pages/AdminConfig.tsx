// A workspace's Config page (R391): one column of summary cards, a card per
// group of settings (ConfigCards), and at its foot Edit as JSON, the whole
// config as JSON (plan section 6): sent whole with expected_version; 422
// config_invalid lists every violation beside the text, and 409
// version_conflict offers to reload. A refusal cut to its 1.5 KB envelope
// lists only the problems that fit, so the page then runs config.validate,
// the dry run, with the same draft and lists every one (finding
// budgets-06); Check runs it on demand, saving nothing. The cards read the
// config as last read or saved; while the JSON holds unsaved edits no card
// saves. Edit as JSON asks before it drops an open card's changes, and the
// JSON's own unsaved edits are an open draft (R361): leaving the page asks.
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { flushSync } from 'react-dom'
import { useLocation, useNavigate, useParams } from 'react-router'
import { api, ApiError, call } from '../api/client'
import { keys, useConfig } from '../api/queries'
import type { Config, Violation } from '../api/types'
import { invalidate, useApi } from '../api/useApi'
import { archivedWords, RestoreWorkspace, useArchivedHere } from '../components/Archived'
import { Page, useWorkspaceLabel } from '../components/Page'
import { useFocus } from './arcs/data'
import { ConfigCards, FloorLine, floorCheck } from './ConfigCards'
import c from './ConfigCards.module.css'
import { CARDS, floorNote, openOfHash, type CardId } from '../lib/configCards'
import { preparedFrom } from '../lib/prepared'
import { useDraft, useShellAsks } from '../lib/drafts'
import { Dialog } from '../ui/Dialog'
import d from '../ui/Dialog.module.css'
import { ProblemNotice } from '../components/ProblemNotice'
import { ErrorState } from '../ui/ErrorState'
import { plural } from '../lib/format'
import { parseJSON } from '../lib/json'
import { conflictText, omittedOf, problemCount, projectWords } from '../lib/problem'
import { useSubmit } from '../lib/useSubmit'
import { useSession } from '../session'
import { Button, ButtonLink } from '../ui/Button'
import { TextArea } from '../ui/TextField'
import { useToast } from '../ui/Toast'
import s from './AdminConfig.module.css'
import f from './Forms.module.css'
import { cx } from '../lib/cx'
import { storedText } from './ServerAdmin'

export function AdminConfigPage() {
  const { ws = '' } = useParams()
  const config = useConfig(ws)
  // The hash names what is open (R391): a card (#capacity; #authority, the
  // workflow editor's Authority tab's "Open Config", opens Decisions) or the
  // JSON (#json); the open card in view once the config is read.
  const { hash, state } = useLocation()
  const navigate = useNavigate()
  const open = openOfHash(hash)
  const setOpen = (o: CardId | 'json' | undefined) => void navigate({ hash: o ? `#${o}` : '' }, { replace: true })
  const read = !!config.data
  // A prepared change a refusal carried here (#workflow): the workflow card
  // shows it, in view, until it is applied or put away.
  const prepared = preparedFrom(state)
  const hasPrepared = !!prepared
  useEffect(() => {
    if (read && open && open !== 'json') requestAnimationFrame(() => document.getElementById(hash === '#authority' ? 'authority' : `cfg-${open}`)?.scrollIntoView({ block: 'start' }))
    else if (read && hasPrepared) requestAnimationFrame(() => document.getElementById('cfg-workflow')?.scrollIntoView({ block: 'start' }))
  }, [read, open, hash, hasPrepared])
  const focus = useFocus(ws)
  // The problems a card's save met in keys it does not edit, above the cards.
  const [elsewhere, setElsewhere] = useState<Violation[]>([])
  const wsLabel = useWorkspaceLabel(ws)
  const toast = useToast()
  const { isAdmin, me } = useSession()
  const admin = isAdmin(ws)
  const archived = useArchivedHere()
  const [text, setText] = useState('')
  // The text as last read or saved: a switch below may change the config
  // only while the JSON holds no unsaved edit.
  const [baseline, setBaseline] = useState('')
  const [version, setVersion] = useState<number>()
  const [parseError, setParseError] = useState('')
  // Every problem in the draft, from config.validate: after a refusal that
  // left some out, or a check.
  const [full, setFull] = useState<{ violations: Violation[]; checked: boolean }>()
  // The open card's changes: Edit as JSON asks before it drops them.
  const [cardChanges, setCardChanges] = useState(0)
  const [jsonAsk, setJsonAsk] = useState(false)
  const askRef = useRef<HTMLDivElement>(null)
  const asking = jsonAsk && cardChanges > 0
  // The ask goes with the card's changes: a card closed or undone while it asks takes it away.
  useEffect(() => {
    if (cardChanges === 0) setJsonAsk(false)
  }, [cardChanges])
  useEffect(() => {
    if (asking) askRef.current?.querySelector('button')?.focus()
  }, [asking])
  const keepCard = () => {
    flushSync(() => setJsonAsk(false))
    document.querySelector<HTMLElement>('[data-testid="cfg-json"]')?.focus()
  }

  useShellAsks(() => asking && keepCard())

  // Fill the editor from the server once; reloading fetches it afresh.
  const loaded = config.data
  useEffect(() => {
    if (loaded && version === undefined) {
      setText(JSON.stringify(loaded.config, null, 2))
      setBaseline(JSON.stringify(loaded.config, null, 2))
      setVersion(loaded.config_version)
    }
  }, [loaded, version])

  /** config.validate: every problem in a draft, storing nothing. */
  const validate = async (cfg: Config) => {
    const r = await call(() => api.POST('/v1/workspaces/{ws}/config/validate', { params: { path: { ws } }, body: { config: cfg } }))
    return r.violations ?? []
  }

  // What the JSON's edit lowers of the human-only floor, from
  // config.validate 400 ms after the last keystroke, listed above it (R398),
  // with its shape_move_missing warnings, which Save does not ask about.
  const [floor, setFloor] = useState<{ key: string; valid: boolean; list: Violation[]; shape?: Violation[] }>()
  const [asked, setAsked] = useState<Violation[]>()
  useEffect(() => {
    const parsed = admin && text !== baseline ? parseJSON(text) : undefined
    if (!parsed?.ok) {
      setFloor(undefined)
      return
    }
    let gone = false
    const t = setTimeout(() => {
      floorCheck(ws, parsed.value as Config)
        .then((r) => !gone && setFloor({ key: text, ...r }))
        .catch(() => undefined)
    }, 400)
    return () => {
      gone = true
      clearTimeout(t)
    }
  }, [admin, text, baseline, ws])

  // Save asks first when the save lowers the floor; Save anyway saves (R398).
  const submit = useSubmit(async (anyway?: boolean) => {
    const parsed = parseJSON(text)
    if (!parsed.ok) {
      setParseError(parsed.error)
      return
    }
    setParseError('')
    if (!anyway) {
      const r = floor?.key === text ? floor : await floorCheck(ws, parsed.value as Config).catch(() => ({ valid: true, list: [] as Violation[] }))
      setFloor({ key: text, ...r })
      if (r.valid && r.list.length) {
        setAsked(r.list)
        return
      }
    }
    setAsked(undefined)
    setFull(undefined)
    const r = await call(() =>
      api.PUT('/v1/workspaces/{ws}/config', {
        params: { path: { ws } },
        body: { config: parsed.value as Config, expected_version: version },
      }),
    ).catch(async (e: unknown) => {
      // The refusal listed only the problems that fit: the dry run lists
      // every one.
      if (e instanceof ApiError && e.problem.code === 'config_invalid' && omittedOf(e.problem) > 0) {
        await validate(parsed.value as Config)
          .then((violations) => setFull({ violations, checked: false }))
          .catch(() => undefined) // the cut list and its count stay
      }
      throw e
    })
    setVersion(r.config_version)
    setBaseline(text)
    toast(`Config saved: version ${r.config_version}.`, 'success')
    invalidate(keys.config(ws))
    invalidate(`board.get:${ws}`)
  })

  // The JSON's edits, not saved and not being saved, are an open draft (R361), whichever view shows.
  useDraft(admin && text !== baseline && !submit.busy)
  const checking = useSubmit(async () => {
    const parsed = parseJSON(text)
    if (!parsed.ok) {
      setParseError(parsed.error)
      return
    }
    setParseError('')
    submit.setError(undefined)
    setFull({ violations: await validate(parsed.value as Config), checked: true })
  })

  /** Reads the config afresh into the JSON, the cards and the version; a card's conflict calls it too. */
  const refetch = async (): Promise<Config> => {
    const fresh = await call(() => api.GET('/v1/workspaces/{ws}/config', { params: { path: { ws } } }))
    submit.setError(undefined)
    setParseError('')
    setFull(undefined)
    setText(JSON.stringify(fresh.config, null, 2))
    setBaseline(JSON.stringify(fresh.config, null, 2))
    setVersion(fresh.config_version)
    invalidate(keys.config(ws))
    return fresh.config
  }
  const reloading = useSubmit(async () => {
    await refetch()
  })
  const reload = () => void reloading.run()

  function onSubmit(e: FormEvent) {
    e.preventDefault()
    void submit.run()
  }

  // Loading and failed, the page keeps its own frame, title and sub (round 2, R2-08).
  if (!loaded)
    return config.error ? (
      <ErrorState page="Config" frame={{ docTitle: `${ws} config`, sub: wsLabel }} error={config.error} what={`The ${ws} config`} onRetry={() => config.reload()} />
    ) : (
      <Page title="Config" docTitle={`${ws} config`} sub={wsLabel} loading="Loading the config" />
    )

  const err = submit.error instanceof ApiError ? submit.error.problem : undefined
  // A refusal, its violations replaced by every problem the dry run found.
  const whole = err && full ? new ApiError({ ...err, violations: full.violations, omitted: undefined, fix: 'Correct every problem and save again.' }) : undefined
  const checked = !submit.error && full?.checked ? full.violations : undefined
  // The config the cards read: as last read or saved, not the JSON being typed.
  const cfg = baseline ? (JSON.parse(baseline) as Config) : loaded.config
  const v = version ?? loaded.config_version
  const blocked = text !== baseline ? 'Save or discard the JSON edits first (Edit as JSON).' : undefined
  const onSaved = (next: Config, saved: number) => {
    const t = JSON.stringify(next, null, 2)
    setText(t)
    setBaseline(t)
    setVersion(saved)
    setFull(undefined)
    submit.setError(undefined)
  }
  const jsonForm = (
    <>
        {/* Team's panel (team.html's .panel): the problems a Check or a Save
            lists at its top, the JSON in mono at a key's size, its hint, and
            the panel's foot with its one primary last. A viewer who may not
            change it reads it with no foot (the written layouts). */}
        <form onSubmit={onSubmit} className={s.panel} noValidate data-testid="config-panel">
          <div className={s.problems} aria-label="Problems" role="group">
            {err?.code === 'version_conflict' ? (
              <div role="alert" className={s.conflict} data-testid="config-conflict">
                <p>{conflictText('The config', err)}</p>
                <p>Reloading discards your edits.</p>
                <Button onClick={reload}>Reload the config</Button>
              </div>
            ) : err?.code === 'config_invalid' ? (
              <div data-testid="config-violations">
                <ProblemNotice
                  error={whole ?? submit.error}
                  title={`${plural(full ? full.violations.length : problemCount(err), 'problem')}; nothing was saved.`}
                  showDetail={false}
                />
              </div>
            ) : checked ? (
              <div data-testid="config-check">
                {checked.length === 0 ? (
                  <p role="status" className={s.help}>
                    The check found no problem; nothing was saved.
                  </p>
                ) : (
                  <ProblemNotice
                    error={new ApiError({ type: 'urn:baton:problem:config_invalid', title: '', status: 0, code: 'config_invalid', detail: '', fix: 'Correct every problem before saving.', retryable: false, violations: checked })}
                    title={`The check found ${plural(checked.length, 'problem')}; nothing was saved.`}
                    showDetail={false}
                  />
                )}
              </div>
            ) : (
              <ProblemNotice error={submit.error ?? checking.error ?? reloading.error} />
            )}
          </div>
          <div className={s.body}>
            {text !== baseline &&
              floor?.list.map((v, i) => (
                <FloorLine key={i} lines={[v.detail ?? v.code]} testid="cfg-json-floor" />
              ))}
            {text !== baseline &&
              floor?.shape?.map((v, i) => (
                <FloorLine key={i} lines={[v.detail ?? v.code]} testid="cfg-json-shape" />
              ))}
            <TextArea
              label="Config (JSON)"
              name="config"
              className={s.area}
              value={text}
              onChange={(e) => setText(e.target.value)}
              spellCheck={false}
              readOnly={!admin}
              rows={30}
              error={parseError || undefined}
              hint={
                admin
                  ? 'Labels are declared in "labels"; a ticket may only carry declared labels.'
                  : archived
                    ? archivedWords(archived)
                    : `Only an admin of ${ws} may change it${me?.person.operator ? ' (operators too must be admins here)' : ''}.`
              }
            />
          </div>
          {admin && (
            <div className={s.foot}>
              <Button onClick={reload}>Discard and reload</Button>
              <Button onClick={() => void checking.run()} busy={checking.busy}>
                Check
              </Button>
              <Button type="submit" variant="primary" busy={submit.busy} aria-haspopup="dialog">
                Save config
              </Button>
            </div>
          )}
          {asked && (
            <Dialog
              title="Save config?"
              onClose={() => setAsked(undefined)}
              testid="cfg-floor-confirm"
              footer={
                <>
                  <Button onClick={() => setAsked(undefined)} data-testid="cfg-floor-cancel">
                    Cancel
                  </Button>
                  <Button variant="primary" busy={submit.busy} onClick={() => void submit.run(true)} data-testid="cfg-floor-save">
                    Save anyway
                  </Button>
                </>
              }
            >
              {asked.map((v, i) => (
                <p key={i} className={c.asked}>
                  {projectWords(v.detail)}
                </p>
              ))}
              <p className={c.askedNote}>{floorNote(asked)}</p>
            </Dialog>
          )}
        </form>
    </>
  )
  return (
    <Page
      title="Config"
      docTitle={`${ws} config`}
      sub={wsLabel}
      actions={
        // An archived workspace is read-only: Restore in place of the way
        // into the editor (R397). Else the workflow editor's Advanced (JSON)
        // leads here, and this leads back (slice 2d plan, section 6).
        archived ? (
          <RestoreWorkspace w={archived} />
        ) : (
          <ButtonLink variant="ghost" size="sm" to={`/w/${ws}/admin/workflow`} data-testid="config-workflow">
            Edit the workflow
          </ButtonLink>
        )
      }
    >
      <p className={s.help}>Version {version ?? loaded.config_version}.</p>
      {open === 'json' ? (
        <>
          <div className={c.jhead}>
            <Button variant="ghost" size="sm" onClick={() => setOpen(undefined)} data-testid="cfg-back">
              ← Back to the forms
            </Button>
            <span>The whole config at once. Every card saves into this same config.</span>
          </div>
          <StoredLine ws={ws} />
          {jsonForm}
        </>
      ) : (
        <>
          {elsewhere.length > 0 && (
            <div className={c.above} data-testid="cfg-elsewhere">
              <ProblemNotice
                error={new ApiError({ type: 'urn:baton:problem:config_invalid', title: '', status: 0, code: 'config_invalid', detail: '', fix: 'Correct it in Edit as JSON or the workflow editor, then save the card again.', retryable: false, violations: elsewhere })}
                title={`${plural(elsewhere.length, 'problem')} in settings the open card does not show; nothing was saved.`}
                showDetail={false}
              />
            </div>
          )}
          {/* The files line shows above the cards only past 80 percent of the quota. */}
          <StoredLine ws={ws} onlyHigh />
          {text !== baseline && <p className={s.help}>The JSON holds edits not saved: save or discard them in Edit as JSON before a card saves.</p>}
          <ConfigCards
            ws={ws}
            config={cfg}
            version={v}
            admin={admin}
            open={open}
            setOpen={(o) => {
              setElsewhere([])
              setOpen(o)
            }}
            blocked={blocked}
            nowMax={focus.data ? focus.data.now_max || 3 : undefined}
            reload={refetch}
            onSaved={onSaved}
            setElsewhere={setElsewhere}
            rulesDefault={loaded.agent_rules_default}
            onChanges={setCardChanges}
            prepared={prepared}
            onPrepared={(applied) => {
              if (applied) onSaved(applied.config, applied.version)
              void navigate({ hash: '' }, { replace: true })
            }}
          />
          <div className={c.jfoot}>
            <Button onClick={() => (cardChanges > 0 ? setJsonAsk(true) : setOpen('json'))} data-testid="cfg-json">
              {admin ? 'Edit as JSON' : 'Show as JSON'}
            </Button>
            <span>The whole config at once, for those who want it.</span>
          </div>
          {asking && (
            <div ref={askRef} className={d.discard} role="alertdialog" aria-labelledby="cfg-json-ask-q" data-testid="cfg-json-ask" onKeyDown={(e) => e.key === 'Escape' && keepCard()}>
              <span id="cfg-json-ask-q">Discard your changes to {CARDS.find((x) => x.id === open)?.name ?? 'the open card'}?</span>
              <Button onClick={keepCard}>Keep editing</Button>
              <Button
                variant="danger"
                onClick={() => {
                  setJsonAsk(false)
                  setCardChanges(0)
                  setOpen('json')
                }}
              >
                Discard and open the JSON
              </Button>
            </div>
          )}
        </>
      )}
    </Page>
  )
}

/**
 * The workspace's files against its quota, under the version line
 * (workspace.storage; ruling 35; attach.md): in the warning tone past 80
 * percent of attachments.quota_bytes.
 */
function StoredLine({ ws, onlyHigh }: { ws: string; onlyHigh?: boolean }) {
  const st = useApi(ws ? `workspace.storage:${ws}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/storage', { params: { path: { ws } } })))
  if (!st.data) return null
  const t = storedText(st.data)
  if (onlyHigh && !t.high) return null
  return (
    <p className={cx(s.help, t.high && f.warnTone)} data-testid="config-stored">
      Files: {t.text} stored{t.high ? '. Uploads stop at the quota; an admin raises it on the Files and templates card.' : '.'}
    </p>
  )
}
