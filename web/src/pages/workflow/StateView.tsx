// A state's own view on a phone (workflow-editor-phone.html, "Edit In
// review"): where it sits and what it holds, its fields stacked, two
// switches, its description, Move up, Move down and Remove…. The editor
// opens it at ?state=<key> from the map's Edit <state>; the page's
// breadcrumb leads back to the map.
import { Lock } from '../../icons'
import { plural } from '../../lib/format'
import { Button } from '../../ui/Button'
import { Switch } from '../../ui/Check'
import { MarkdownEditor } from '../../ui/MarkdownEditor'
import { Select } from '../../ui/Select'
import { TextField } from '../../ui/TextField'
import { CATEGORIES, StateProblem, type StatesProps } from './EditorTabs'
import s from './Workflow.module.css'

export interface StateViewProps extends StatesProps {
  state: string
}

export function StateView(p: StateViewProps) {
  const { stored, draft, counts, label, readOnly, state: key } = p
  const states = draft.cfg.workflow.states ?? []
  const i = states.findIndex((x) => x.name === key)
  const st = states[i]
  if (!st) return null
  const was = (stored.workflow.states ?? []).some((x) => x.name === key)
  const name = label(key)
  const n = counts?.[key] ?? 0
  const initial = draft.cfg.workflow.initial
  const start = initial === key
  const bad = p.problems?.get(key) ?? []
  const named = (part: string) => (bad.some((x) => x.at.part === part) ? { 'aria-invalid': true as const } : {})
  const shift = (to: number) => {
    p.onReorder(i, to)
    p.announce(`${name} is ${to + 1} of ${states.length}.`)
  }
  return (
    <div className={s.stateView} data-testid="wf-state-view">
      <p className={s.where}>
        {i + 1} of {states.length} in board order · {plural(n, 'ticket')}
      </p>
      {bad.length > 0 && <StateProblem state={key} bad={bad} label={label} count={n} onMoves={p.onMoves} />}
      <div className={s.fields}>
        <TextField label="Display name" value={st.label ?? key} disabled={readOnly} onChange={(e) => p.onLabel(key, e.target.value === key ? '' : e.target.value)} />
        <div className={s.field}>
          <span className={s.lbl}>Key</span>
          <span className={was ? s.keychip : `${s.keychip} ${s.draft}`}>
            {was && <Lock size={12} />}
            {key}
          </span>
          <span className={s.hint}>{was ? 'Agents and the API use the key; it never changes once saved.' : 'Made from the name; fixed once saved.'}</span>
        </div>
        <div className={s.row2}>
          <Select label="Category" options={[...CATEGORIES]} value={st.category} disabled={readOnly} onChange={(e) => p.onCategory(key, e.target.value)} {...named('category')} />
          <TextField
            label="WIP limit"
            type="number"
            min={0}
            inputMode="numeric"
            placeholder="none"
            value={draft.cfg.columns?.[key]?.wip ?? ''}
            disabled={readOnly}
            onChange={(e) => p.onWip(key, e.target.value ? Number(e.target.value) : undefined)}
          />
        </div>
        <div className={s.stateSwitch}>
          <div className={s.switchText}>
            <b>Awaits a human</b>
            <p>Tickets here wait for a person’s approval.</p>
          </div>
          <Switch aria-label={`${name} awaits a human`} stateWord checked={!!st.awaits_human} disabled={readOnly} onChange={(e) => p.onAwaits(key, e.target.checked)} {...named('awaits_human')} />
        </div>
        <div className={s.stateSwitch}>
          <div className={s.switchText}>
            <b>New tickets start here</b>
            <p>{start ? 'This is the start. Turn it on in another state to move the start there.' : `One state is the start: turning this on moves it here from ${label(initial)}.`}</p>
          </div>
          <Switch
            aria-label={start ? `New tickets start in ${name}` : `New tickets start in ${name}, moving the start from ${label(initial)}`}
            stateWord
            checked={start}
            disabled={readOnly || start}
            onChange={(e) => e.target.checked && p.onInitial(key)}
          />
        </div>
        <MarkdownEditor
          label="Description"
          variant="inline"
          rows={3}
          value={st.description ?? ''}
          readOnly={readOnly}
          maxBytes={500}
          hint="The board shows it under the column’s name. Markdown, up to 500 characters."
          onChange={(v) => p.onDescription(key, v)}
          testId="wf-desc"
        />
        {!readOnly && (
          <div className={s.actions}>
            <Button aria-keyshortcuts="Alt+ArrowUp" disabled={i <= 0} onClick={() => shift(i - 1)}>
              Move up
            </Button>
            <Button aria-keyshortcuts="Alt+ArrowDown" disabled={i >= states.length - 1} onClick={() => shift(i + 1)}>
              Move down
            </Button>
            <Button aria-haspopup="dialog" onClick={() => p.onRemove(key)} data-testid="wf-remove">
              Remove…
            </Button>
          </div>
        )}
      </div>
    </div>
  )
}
