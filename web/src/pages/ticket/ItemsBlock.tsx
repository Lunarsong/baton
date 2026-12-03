// A ticket's items (slice 2c plan, section 6; ticket-2c.html's Items; R65,
// F1, F2): real check boxes, filled when ticked, what done means under
// each, the owner at the end, after "done · no evidence" in the warning's
// tone where an agent ticked one without evidence. C4 gives the block six
// lines (DC-G4, R146): an item takes one, two with what done means; as
// many whole items as fit show, then "n more", which opens the rest in
// place. Under the summary on the ticket page and in the ticket panel.
// Each item has a row menu, the kit's "…" (R161), holding Edit…, which
// changes its words, what done means and its owner (BAT-65), and Drop…,
// which asks why; each dialog is rendered once after the rows; a dropped
// item's "…" hands focus to the next item's (undoFocus.ts).
import { useEffect, useRef, useState } from 'react'
import { api, call } from '../../api/client'
import { needsKeys } from '../../api/queries'
import type { ItemRow, MemberView } from '../../api/types'
import { forgetOnClear, invalidate, useApi } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { ChevronDown, Close as CloseIcon, Dots, Items as ItemsIcon, Pencil, Plus } from '../../icons'
import { cx } from '../../lib/cx'
import { guard } from '../../lib/guard'
import { allPages, inBatches } from '../../lib/pages'
import { conflictText } from '../../lib/problem'
import { newKey } from '../../lib/useSubmit'
import { Badge } from '../../ui/Badge'
import { Button } from '../../ui/Button'
import { Checkbox } from '../../ui/Check'
import { Count } from '../../ui/Count'
import { Panel } from '../../ui/Panel'
import { Popover, PopoverItem } from '../../ui/Popover'
import { useToast } from '../../ui/Toast'
import { Avatar, type WhoKind } from '../../ui/Who'
import s from './Blocks.module.css'
import { EditItemDialog } from './AddDialogs'
import { UndoDialog } from './UndoDialog'
import { useUndoFocus, type UndoParts } from './undoFocus'
import { useSession } from '../../session'

const sixLines = guard('ui_items_lines', "the Items block shows every item, past C4's six lines, or cuts an item in two")

/** C4's lines for Items. */
export const ITEM_LINES = 6

/** How many items fit C4's lines: one line each, two with what done means; at least one. */
export function itemsThatFit(items: readonly Pick<ItemRow, 'done_when'>[], lines = ITEM_LINES): number {
  if (sixLines.off()) return items.length
  let used = 0
  let n = 0
  for (const it of items) {
    const cost = it.done_when ? 2 : 1
    if (used + cost > lines) break
    used += cost
    n++
  }
  return Math.max(n, Math.min(1, items.length))
}

/** Where Items' rows, menus and Add are, for focus after a drop. */
const ITEM_PARTS: UndoParts = {
  menu: '[data-testid="item-menu"]',
  row: (id) => `[data-testid="item"][data-id="${CSS.escape(id)}"]`,
  add: '[data-testid="items-add"]',
  dialog: 'item-drop',
}

/** The items read for a ticket's block: every one, by position, open and done, each page followed. */
export function itemsKey(ticket: string): string {
  return `item.list:${ticket}:all`
}

const wholeItems = guard('ui_items_whole', 'an item.list row cut to fit is drawn cut: its Done when, then its text, lose their ends')
const keptWhole = guard('ui_items_whole_kept', 'every read of a ticket’s items reads each cut row whole again, at a version already read')

const getItem = (ticket: string, id: string) => call(() => api.GET('/v1/tickets/{key}/items/{id}', { params: { path: { key: ticket, id } } })).then((r) => r.item)
type WholeItem = Awaited<ReturnType<typeof getItem>>

// Whole reads, by ticket and item, at the version the list gave (R372).
const kept = new Map<string, { version: number; read: Promise<WholeItem | undefined> }>()
const KEPT_MAX = 2000

/**
 * An item read whole with item.get; undefined when the read fails. The read
 * is kept while the item's version holds, so a reload of the list, or a live
 * change to one item, reads again only the rows whose version moved, and the
 * arc's outcome reuses the rows its plan read (R372).
 */
export function wholeItem(ticket: string, row: { id: string; version: number }): Promise<WholeItem | undefined> {
  const k = `${ticket}/${row.id}`
  const had = kept.get(k)
  if (had && had.version === row.version && !keptWhole.off()) return had.read
  const read = getItem(ticket, row.id).catch(() => undefined)
  kept.delete(k)
  kept.set(k, { version: row.version, read })
  if (kept.size > KEPT_MAX) kept.delete(kept.keys().next().value!)
  // A failed read is not kept: the next read tries again.
  void read.then((w) => {
    if (!w && kept.get(k)?.read === read) kept.delete(k)
  })
  return read
}

/** Forgets every kept whole read: at sign-out, with the read cache, and in tests. */
export function forgetWholeItems(): void {
  kept.clear()
}
forgetOnClear(forgetWholeItems)

/**
 * A ticket's items, every state, each page followed and each row whole.
 * item.list cuts a row over its budget, Done when first and then the text,
 * and marks it truncated; each such row is read whole with item.get, six
 * at a time, before the rows are given to anything that draws them, so no
 * cut text shows (R367). A row whose read fails stays as the list gave it.
 * The items block and the arc page read through this one fetcher, under
 * itemsKey. A row read whole at its version is not read again (wholeItem).
 */
export async function readItems(ticket: string) {
  // Every page: at the caps (50 open items, and the done ones) the rows
  // fill more than one, and the count is every item's (review round 3, S3).
  const list = await allPages((cursor?: string) => call(() => api.GET('/v1/tickets/{key}/items', { params: { path: { key: ticket }, query: { state: 'all', limit: 50, cursor } } })), 'items')
  const cut = (list.items ?? []).filter((i) => i.truncated)
  if (cut.length === 0 || wholeItems.off()) return list
  const got = await inBatches(cut, 6, (i) => wholeItem(ticket, i))
  const whole = new Map(cut.map((i, n) => [i.id, got[n]] as const))
  return {
    ...list,
    items: (list.items ?? []).map((i) => {
      const w = whole.get(i.id)
      return w ? { ...i, text: w.text, done_when: w.done_when, owner: w.owner, truncated: false } : i
    }),
  }
}

export function ItemsBlock({ ticket, canWrite, kindOf, members, onChanged, onAdd, level = 2 }: { ticket: string; canWrite: boolean; kindOf?: (h: string) => string | undefined; members?: readonly MemberView[]; onChanged: () => void; onAdd?: () => void; level?: 2 | 3 }) {
  const list = useApi(itemsKey(ticket), () => readItems(ticket))
  const [all, setAll] = useState(false)
  // The item a row's menu chose to drop: its dialog is the block's, after the rows.
  const [dropping, setDropping] = useState<ItemRow>()
  // The item a row's menu chose to edit.
  const [editing, setEditing] = useState<ItemRow>()
  const toast = useToast()
  const items = (list.data?.items ?? []).filter((i) => i.state !== 'dropped')
  const blockRef = useRef<HTMLElement>(null)
  const focus = useUndoFocus(blockRef, ITEM_PARTS, items.map((i) => i.id).join(' '))
  const me = useSession().me?.person.handle
  if (list.data && items.length === 0 && !onAdd) return null
  const done = items.filter((i) => i.state === 'done').length
  const fit = all ? items.length : itemsThatFit(items)
  const shown = items.slice(0, fit)
  const rest = items.slice(fit)
  const reload = () => {
    void list.reload()
    invalidate(needsKeys.all)
    onChanged()
  }
  return (
    <Panel
      title={
        <>
          Items
          {items.length > 0 && (
            <>
              <span className="sr-only">, {done} of {items.length} done</span>
              <Count n={`${done}/${items.length}`} className={s.headCount} testid="items-count" aria-hidden="true" />
            </>
          )}
        </>
      }
      icon={<ItemsIcon size={14} />}
      level={level}
      testid="items-block"
      ref={blockRef}
      // With no item, the head alone, its Add item the way in.
      className={items.length === 0 ? s.bare : undefined}
      action={
        canWrite && onAdd ? (
          <Button variant="ghost" size="sm" icon={<Plus size={14} />} onClick={onAdd} aria-haspopup="dialog" data-testid="items-add">
            Add item
          </Button>
        ) : undefined
      }
    >
      <ProblemNotice error={list.error} />
      {items.length > 0 && (
        <ul className={s.items} aria-label={`Items on ${ticket}`}>
          {shown.map((it) => (
            <ItemLine
              key={it.id}
              ticket={ticket}
              it={it}
              canWrite={canWrite}
              kindOf={kindOf}
              onDone={reload}
              onDrop={() => {
                focus.opening(it.id)
                setDropping(it)
              }}
              onEdit={members ? () => setEditing(it) : undefined}
            />
          ))}
        </ul>
      )}
      {rest.length > 0 && (
        <p className={s.foot}>
          <Button variant="link" size="sm" icon={<ChevronDown size={14} />} onClick={() => setAll(true)} aria-expanded={false} data-testid="items-more">
            {rest.length} more {rest.length === 1 ? 'item' : 'items'}
            {rest.some((i) => i.state === 'done') ? ` · ${rest.filter((i) => i.state === 'done').length} done` : ''}
          </Button>
        </p>
      )}
      {editing && members && (
        <EditItemDialog
          key={editing.id}
          ticket={ticket}
          id={editing.id}
          members={members}
          me={me ?? ''}
          onClose={() => setEditing(undefined)}
          onDone={() => {
            setEditing(undefined)
            reload()
          }}
        />
      )}
      {dropping && (
        <UndoDialog
          key={dropping.id}
          title="Drop this item?"
          subject={`${dropping.text}${dropping.truncated ? '…' : ''}`}
          what={`${dropping.owner ? `Owned by ${ownerWords(dropping.owner)}.` : 'No one owns it.'} A dropped item leaves Items and is not counted.`}
          reasonLabel="Why drop it?"
          keptWith="the item"
          keep="Keep the item"
          act="Drop the item"
          testid="item-drop"
          returnFocus={focus.returnFocus}
          onClose={() => setDropping(undefined)}
          onSend={async (reason, key) => {
            await call(() => api.PATCH('/v1/tickets/{key}/items/{id}', { params: { path: { key: ticket, id: dropping.id } }, body: { expected_version: dropping.version, state: 'dropped', reason, idempotency_key: key } }))
            toast(`Dropped: ${dropping.text}${dropping.truncated ? '…' : ''}`, 'success')
            focus.sent()
            setDropping(undefined)
            reload()
          }}
          // Changed while the dialog was open: read again, and say what happened (review round 3, N1).
          onRefused={async (e) => {
            const fresh = (await call(() => api.GET('/v1/tickets/{key}/items/{id}', { params: { path: { key: ticket, id: dropping.id } } }))).item
            if (fresh.state === 'dropped') {
              reload()
              return { gone: true, words: `${byWords(fresh.closed?.by?.handle, me)} dropped this item meanwhile, so there is nothing to drop.` }
            }
            setDropping({ ...dropping, version: fresh.version, state: fresh.state })
            return { gone: false, words: `${conflictText('The item', e.problem)} Drop the item drops it as it is now.` }
          }}
        />
      )}
    </Panel>
  )
}

/** Who did something, as a sentence starts: a handle, "You", or "Someone". */
function byWords(handle: string | undefined, me: string | undefined): string {
  return !handle ? 'Someone' : handle === me ? 'You' : handle
}

/** An item's owner in words: a handle, "role reviewer", or "the holder" for ticket:holder, whoever holds the ticket. */
export function ownerWords(owner: string): string {
  if (owner === 'ticket:holder') return 'the holder'
  return owner.startsWith('role:') ? `role ${owner.slice(5)}` : owner
}

/** One item: its box, its words, what done means, and its owner at the end. */
function ItemLine({ ticket, it, canWrite, kindOf, onDone, onDrop, onEdit }: { ticket: string; it: ItemRow; canWrite: boolean; kindOf?: (h: string) => string | undefined; onDone: () => void; onDrop: () => void; onEdit?: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  // The box shows the tick at once; a refusal puts it back and says why.
  const [shown, setShown] = useState<boolean>()
  // A newer read of the item is the truth again.
  useEffect(() => setShown(undefined), [it.version])
  const isDone = shown ?? it.state === 'done'
  async function toggle() {
    const next = !isDone
    setShown(next)
    setBusy(true)
    setError(undefined)
    try {
      await call(() => api.PATCH('/v1/tickets/{key}/items/{id}', { params: { path: { key: ticket, id: it.id } }, body: { expected_version: it.version, state: next ? 'done' : 'open', idempotency_key: newKey() } }))
      onDone()
    } catch (e) {
      setShown(undefined)
      setError(e)
    } finally {
      setBusy(false)
    }
  }
  const owner = it.owner ?? ''
  return (
    <li className={s.item} data-testid="item" data-id={it.id} data-state={it.state}>
      <Checkbox className={s.check} label={<span className={cx(isDone && s.itemDone)}>{`${it.text}${it.truncated ? '…' : ''}`}</span>} checked={isDone} disabled={!canWrite || busy} onChange={() => void toggle()} data-testid="item-box" />
      {it.done_when && <span className={s.itemWhen}>Done when: {it.done_when}</span>}
      <span className={s.itemEnd}>
        {isDone && it.unverified && (
          <span title="An agent ticked it without evidence">
            <Badge tone="warning" testid="item-unverified">
              done · no evidence
            </Badge>
          </span>
        )}
        {owner.startsWith('role:') || owner === 'ticket:holder' ? (
          ownerWords(owner)
        ) : owner ? (
          <>
            <Avatar handle={owner} kind={kindOf?.(owner) as WhoKind} size={20} />
            {owner}
          </>
        ) : null}
      </span>
      {canWrite && (
        <span className={s.rmenu}>
          <Popover label={`More for the item: ${it.text}${it.truncated ? '…' : ''}`} text={null} icon={<Dots size={14} />} variant="ghost" size="sm" className={s.rmenuButton} panelClassName={s.menuPanel} fixed testid="item-menu">
            {(close) => (
              <>
                {onEdit && (
                  <PopoverItem
                    icon={<Pencil size={14} />}
                    onClick={() => {
                      close()
                      onEdit()
                    }}
                    testid="item-edit-open"
                  >
                    <span className={s.mi}>
                      <span>Edit…</span>
                      <span className={s.miHint}>Its words, what done means, its owner</span>
                    </span>
                  </PopoverItem>
                )}
                <PopoverItem
                  icon={<CloseIcon size={14} />}
                  onClick={() => {
                    close()
                    onDrop()
                  }}
                  testid="item-drop-open"
                >
                  <span className={s.mi}>
                    <span>Drop…</span>
                    <span className={s.miHint}>Take it off the list, saying why</span>
                  </span>
                </PopoverItem>
              </>
            )}
          </Popover>
        </span>
      )}
      {error !== undefined && <ProblemNotice error={error} />}
    </li>
  )
}
