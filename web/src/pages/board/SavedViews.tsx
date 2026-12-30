// Saved views on the board (board-3.html's saved views): the View select,
// the filter bar that shows what the board keeps, and Save view…, whose
// dialog names what a view keeps and replaces a changed view or saves a new
// one; admins may share one with the workspace. The page's link carries
// the view (?view=id).
import { useState } from 'react'
import { api, ApiError, call } from '../../api/client'
import { useApi } from '../../api/useApi'
import { Chevron, Close, Filter as FilterIcon } from '../../icons'
import { projectWords } from '../../lib/problem'
import { mayReplace, viewBody, viewGroups, viewParts, type View, type ViewPart, type ViewState } from '../../lib/views'
import { Button } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { Dialog } from '../../ui/Dialog'
import { Select } from '../../ui/Select'
import { TextField } from '../../ui/TextField'
import s from './Board.module.css'

/** The workspace's views the viewer can pick: their own and those shared. */
export function useViews(ws: string) {
  const q = useApi(ws ? `views:${ws}` : null, () => call(() => api.GET('/v1/workspaces/{ws}/views', { params: { path: { ws } } })))
  return { views: q.data?.views ?? [], reload: q.reload }
}

/** The View select: yours, then those shared in the workspace, then Everything. */
export function ViewSelect({ views, picked, changed, me, wsName, onPick }: { views: readonly View[]; picked?: View; changed: boolean; me: string; wsName: string; onPick: (id: string) => void }) {
  const groups = viewGroups(views, me, wsName)
  const options = [
    ...groups.flatMap((g) => g.views.map(({ view, note }) => ({ value: view.id, label: `${view.name}${note ? ` · ${note}` : ''}${view.id === picked?.id && changed ? ' · changed' : ''}`, group: g.heading }))),
    { value: '', label: views.length ? 'Everything, no view' : 'View: Everything' },
  ]
  const name = picked ? `View: ${picked.name}${changed ? ' · changed' : ''}` : 'View: Everything'
  // Closed, it says "View: <name>" (board-3.html), drawn over the select,
  // whose list keeps the bare names; the select is named "View".
  return (
    <span className={s.viewSelect}>
      <Select label="View" hideLabel className={s.viewField} value={picked?.id ?? ''} onChange={(e) => onPick(e.target.value)} options={options} title={name} data-testid="board-view" />
      <span className={s.viewName} aria-hidden="true" data-testid="board-view-name">
        {name}
      </span>
    </span>
  )
}

/** A phone's line for the view picked, under the title (board-3.html): its name, changed, and how many filters it keeps; it opens the filters. */
export function PhoneViewLine({ parts, picked, changed, onOpen }: { parts: ViewPart[]; picked?: View; changed: boolean; onOpen: () => void }) {
  if (!picked) return null
  const n = parts.filter((p) => p.key !== 'lanes').length
  return (
    <button type="button" className={s.viewLine} aria-haspopup="dialog" onClick={onOpen} data-testid="board-view-line">
      <FilterIcon size={14} aria-hidden="true" />
      <span className={s.viewLineText}>
        {picked.name}
        {changed ? ', changed' : ''} · {n === 1 ? '1 filter' : `${n} filters`}
      </span>
      <Chevron size={14} aria-hidden="true" className={s.viewLineChev} />
    </button>
  )
}

/** The filter bar under the title: each part the board keeps, removable, and Save view… once it differs from the view picked. */
export function FilterBar({ parts, picked, changed, onRemove, onClear, onSave }: { parts: ViewPart[]; picked?: View; changed: boolean; onRemove: (p: ViewPart) => void; onClear: () => void; onSave: () => void }) {
  if (!parts.length && !picked) return null
  // Clear, at the bar's end beside Save view… (board-3.html), takes every filter away; a view's lanes are not a filter.
  const filtered = parts.some((p) => p.key !== 'lanes')
  return (
    <div className={s.filterBar} role="group" aria-label="Filters in use" data-testid="board-filterbar">
      <span className={s.fbHead}>{picked ? picked.name : 'Showing'}</span>
      {parts.map((p) => (
        <span key={p.key} className={s.fchip} data-testid="board-fchip">
          {p.words}
          {p.key !== 'lanes' && (
            <button type="button" aria-label={`Remove ${p.words}`} onClick={() => onRemove(p)}>
              <Close size={12} aria-hidden="true" />
            </button>
          )}
        </span>
      ))}
      <span className={s.fbEnd}>
        {picked && changed && <span className={s.savedNote}>Changed from {picked.name}</span>}
        {filtered && (
          <Button variant="ghost" size="sm" onClick={onClear} data-testid="board-clear">
            Clear
          </Button>
        )}
        {(!picked || changed) && parts.length > 0 && (
          <Button size="sm" aria-haspopup="dialog" onClick={onSave} data-testid="board-save-view">
            Save view…
          </Button>
        )}
      </span>
    </div>
  )
}

/** Save view…: what the view keeps, its name, Share for admins; Replace the changed view, or Save as new. */
export function SaveViewDialog({ ws, wsName, state, laneWords, picked, me, admin, onClose, onSaved }: { ws: string; wsName: string; state: ViewState; laneWords: string; picked?: View; me: string; admin: boolean; onClose: () => void; onSaved: (v: View) => void }) {
  const replaceable = picked && mayReplace(picked, me, admin) ? picked : undefined
  const [name, setName] = useState(picked ? `${picked.name}, changed` : '')
  const [shared, setShared] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [key] = useState(() => crypto.randomUUID())
  const save = async (replace?: View) => {
    const n = replace ? replace.name : name.trim()
    if (!n) return setError('Name the view.')
    setBusy(true)
    setError('')
    try {
      const body = replace
        ? { id: replace.id, expected_version: replace.version, name: n, filter: viewBody(state), shared: replace.shared, idempotency_key: `${key}-r` }
        : { name: n, filter: viewBody(state), ...(admin && shared ? { shared: true } : {}), idempotency_key: key }
      const v = await call(() => api.POST('/v1/workspaces/{ws}/views', { params: { path: { ws } }, body }))
      onSaved(v)
    } catch (e) {
      setError(e instanceof ApiError ? projectWords(e.problem.detail) : 'The view was not saved. Try again.')
      setBusy(false)
    }
  }
  return (
    <Dialog
      title="Save view"
      onClose={onClose}
      dirty={name.trim() !== '' && name !== (picked ? `${picked.name}, changed` : '') && !busy}
      testid="board-save-dialog"
      footer={
        <>
          <Button variant="ghost" onClick={onClose} data-dialog-cancel>
            Cancel
          </Button>
          <Button variant={replaceable ? 'secondary' : 'primary'} busy={busy} onClick={() => void save()} data-testid="board-save-new">
            {picked ? 'Save as new' : 'Save view'}
          </Button>
          {replaceable && (
            <Button variant="primary" busy={busy} onClick={() => void save(replaceable)} data-testid="board-save-replace">
              Replace {replaceable.name}
            </Button>
          )}
        </>
      }
    >
      {picked && <p className={s.svLead}>{replaceable ? `You changed ${picked.name}. Replace it, or save this as a new view.` : `You changed ${picked.name}, which ${picked.owner} keeps. Save this as a new view of your own.`}</p>}
      <TextField label={picked ? 'Name, for a new view' : 'Name'} value={name} maxLength={80} onChange={(e) => setName(e.target.value)} error={error || undefined} data-testid="board-save-name" />
      <div className={s.svKeeps}>
        <b>It keeps:</b>
        <ul>
          {viewParts(state, laneWords).map((p) => (
            <li key={p.key}>{p.words}</li>
          ))}
        </ul>
      </div>
      {admin && (
        <Checkbox
          label={`Share with ${wsName}`}
          hint={`Admins only. Everyone in ${wsName} can pick a shared view; only you and admins change it.`}
          checked={shared}
          onChange={(e) => setShared(e.target.checked)}
          data-testid="board-save-share"
        />
      )}
    </Dialog>
  )
}
