// A ticket's links in one line under its facts (slice 2c plan, section 6;
// ticket-2c.html's .tlinks; C4: one line on a desktop): its parent, its
// children, the tickets it blocks, what it duplicates, relates to and
// supersedes (read from either end; on a duplicate, not the ticket it went
// into, which its banner names), and its pages (a pull request first),
// then Link. On a phone it wraps into rows of 44-pixel links. Each key in
// the line reaches 32 pixels with a mouse without moving the line (R129).
// After Link, the kit's "…" (R161) lists Remove… for the parent and each
// link, read from link.list as it opens; each asks first in the kit's
// dialog, rendered after the line. Focus goes back to the "…", or to Link
// once nothing is left to remove (undoFocus.ts).
import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import { needsKeys } from '../../api/queries'
import type { CurrentLinks, LinkBrief, LinkList } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { OutsideLink } from '../../components/OutsideLink'
import { Close as CloseIcon, Dots, OpenNew, Parent, Plus } from '../../icons'
import { plural } from '../../lib/format'
import { allPages } from '../../lib/pages'
import { conflictText } from '../../lib/problem'
import { useSession } from '../../session'
import { linksPrFirst } from '../../lib/review'
import { lineTicketLinks, linkRemovals, linkVerb, type Removal } from '../../lib/undo'
import { Button } from '../../ui/Button'
import { Popover, PopoverItem } from '../../ui/Popover'
import { useToast } from '../../ui/Toast'
import { UndoDialog } from './UndoDialog'
import { useUndoFocus, type UndoParts } from './undoFocus'
import s from './LinksLine.module.css'

/** Where the line's "…" and Link are, for focus after a removal: the line has one menu, and no row of its own per link. */
const LINE_PARTS: UndoParts = {
  menu: '[data-testid="links-menu"]',
  row: (id) => `[data-link-row="${CSS.escape(id)}"]`,
  add: '[data-testid="links-add"]',
  dialog: 'link-remove',
}

const URL_WORDS: Record<string, string> = { pull_request: 'pull request', commit: 'commit', branch: 'branch', build: 'build', ci_run: 'CI run' }

/** A link to another ticket, from this end: "relates to PA-14", "duplicated by PA-9". */
function ticketWords(l: LinkBrief): string {
  return linkVerb(l)
}

export function LinksLine({ ticket, version, links, duplicateOf, canWrite, onAdd, onChanged }: { ticket: string; version: number; links: CurrentLinks | undefined; /** The ticket a duplicate went into. */ duplicateOf?: string; canWrite: boolean; onAdd: () => void; onChanged: () => void }) {
  const [removing, setRemoving] = useState<Removal>()
  const toast = useToast()
  const me = useSession().me?.person.handle
  const lineRef = useRef<HTMLParagraphElement>(null)
  const focus = useUndoFocus(lineRef, LINE_PARTS, `${links?.parent ?? ''}|${(links?.links ?? []).map((l) => l.id).join(' ')}|${links?.count ?? 0}`)
  const tickets = lineTicketLinks(links?.links, duplicateOf)
  const pages = linksPrFirst(links?.links)
  const blocks = links?.blocks ?? []
  const blocksMore = Math.max(0, (links?.blocks_count ?? blocks.length) - blocks.length)
  const children = links?.children ?? 0
  const more = Math.max(0, (links?.count ?? 0) - (links?.links ?? []).length)
  const any = !!links?.parent || children > 0 || blocks.length > 0 || tickets.length > 0 || pages.length > 0
  if (!any && !canWrite) return null
  // Something Remove… can take off: the parent, or a link.
  const removable = !!links?.parent || (links?.count ?? 0) > 0
  return (
    <>
    <p ref={lineRef} className={s.line} data-testid="links-line">
      {any && <Parent size={14} className={s.icon} />}
      {links?.parent && (
        <span className={s.tl} data-testid="link-parent">
          Child of{' '}
          <Link className={s.key} to={`/t/${links.parent}`}>
            {links.parent}
          </Link>
        </span>
      )}
      {children > 0 && (
        <span className={s.tl}>
          <Children ticket={ticket} count={children} />
        </span>
      )}
      {blocks.map((k) => (
        <span key={`b:${k}`} className={s.tl} data-testid="link-blocks">
          blocks{' '}
          <Link className={s.key} to={`/t/${k}`}>
            {k}
          </Link>
        </span>
      ))}
      {blocksMore > 0 && <span className={s.tl}>and {blocksMore} more</span>}
      {tickets.map((l) => (
        <span key={l.id} className={s.tl} data-testid="link-ticket" data-kind={l.kind}>
          {ticketWords(l)}{' '}
          <Link className={s.key} to={`/t/${l.ticket}`}>
            {l.ticket}
          </Link>
        </span>
      ))}
      {pages.map((l) => (
        <span key={l.id} className={s.tl} data-testid="link-page">
          <OutsideLink href={l.url!} className={s.page}>
            {URL_WORDS[l.url_kind ?? ''] ?? 'page'}
            <OpenNew size={12} />
          </OutsideLink>
        </span>
      ))}
      {more > 0 && <span className={s.tl}>{plural(more, 'more link')}</span>}
      {canWrite && (
        <Button variant="ghost" size="sm" icon={<Plus size={14} />} onClick={onAdd} aria-haspopup="dialog" className={s.add} data-testid="links-add">
          Link
        </Button>
      )}
      {canWrite && removable && (
        <Popover label="More for the links: remove one" text={null} icon={<Dots size={14} />} variant="ghost" size="sm" className={s.more} boxClassName={s.moreBox} panelClassName={s.menuPanel} testid="links-menu">
          {(close) => (
            <RemoveMenu
              ticket={ticket}
              version={version}
              blocks={blocks}
              blockCount={blocks.length + blocksMore}
              childCount={children}
              onPick={(r) => {
                close()
                focus.opening(r.id)
                setRemoving(r)
              }}
            />
          )}
        </Popover>
      )}
    </p>
    {removing && (
      <UndoDialog
        key={removing.id}
        title={removing.title}
        subject={removing.subject}
        what={removing.kind === 'parent' ? `It leaves this ticket’s links line and ${links?.parent ?? 'the parent'}’s children. Nothing else changes; Link sets it again.` : removing.kind === 'page' ? 'It leaves this ticket’s links line. Nothing else changes; Link adds it again.' : 'It leaves both tickets’ links lines. Nothing else changes; Link adds it again.'}
        keep={removing.kind === 'parent' ? 'Keep the parent' : 'Keep the link'}
        act={removing.kind === 'parent' ? 'Remove the parent' : 'Remove the link'}
        testid="link-remove"
        returnFocus={focus.returnFocus}
        onClose={() => setRemoving(undefined)}
        onSend={async (_reason, key) => {
          await call(() => api.POST('/v1/tickets/{key}/links/{id}/remove', { params: { path: { key: ticket, id: removing.id } }, body: { expected_version: removing.version, idempotency_key: key } }))
          toast(removing.done, 'success')
          focus.sent()
          setRemoving(undefined)
          invalidate(needsKeys.all)
          onChanged()
        }}
        // Changed while the dialog was open: read again, and say what happened (review round 3, N1).
        onRefused={async (e) => {
          if (removing.kind === 'parent') {
            const now = await call(() => api.GET('/v1/tickets/{key}', { params: { path: { key: ticket } } }))
            const parent = (await call(() => api.GET('/v1/tickets/{key}/links', { params: { path: { key: ticket }, query: { limit: 1 } } }))).parent
            if (parent !== links?.parent) {
              onChanged()
              return { gone: true, words: `${ticket}’s parent was removed or changed meanwhile, so there is nothing to remove.` }
            }
            setRemoving({ ...removing, version: now.ticket.version })
            return { gone: false, words: `${conflictText(ticket, e.problem)} Remove the parent removes it as it is now.` }
          }
          const fresh = (await call(() => api.GET('/v1/tickets/{key}/links/{id}', { params: { path: { key: ticket, id: removing.id } } }))).link
          if (fresh.removed) {
            onChanged()
            const by = fresh.removed.by?.handle
            return { gone: true, words: `${!by ? 'Someone' : by === me ? 'You' : by} removed this link meanwhile, so there is nothing to remove.` }
          }
          setRemoving({ ...removing, version: fresh.version })
          return { gone: false, words: `${conflictText('The link', e.problem)} Remove the link removes it as it is now.` }
        }}
      />
    )}
    </>
  )
}

/**
 * The links line's menu (R161; ticket-2c.html's "The links line's menu"):
 * Remove… for the parent and each live link, read from link.list as it
 * opens, every page of it, with each link's version; then what it does
 * not remove, and where that is done.
 */
function RemoveMenu({ ticket, version, blocks, blockCount, childCount, onPick }: { ticket: string; version: number; blocks: string[]; blockCount: number; childCount: number; onPick: (r: Removal) => void }) {
  const [list, setList] = useState<LinkList>()
  const [error, setError] = useState<unknown>()
  useEffect(() => {
    let live = true
    // Every page: at the cap (50 live links) the rows fill more than one (review round 3, S3).
    allPages((cursor?: string) => call(() => api.GET('/v1/tickets/{key}/links', { params: { path: { key: ticket }, query: { limit: 50, cursor } } })), 'links').then(
      (r) => live && setList(r),
      (e) => live && setError(e),
    )
    return () => {
      live = false
    }
  }, [ticket])
  if (error) return <ProblemNotice error={error} title="The links could not be read." />
  if (!list) return <span className={s.reading}>Reading…</span>
  const removals = linkRemovals(ticket, list.parent ? { key: list.parent, version } : undefined, list.links ?? [])
  const notes = [
    blockCount === 1 && blocks[0] ? `${blocks[0]} waits on this ticket: cancel that wait under ${blocks[0]}’s Waits.` : blockCount > 0 ? 'The tickets it blocks wait on it: cancel each wait under that ticket’s Waits.' : '',
    childCount > 0 || list.children > 0 ? 'A child leaves from its own links line.' : '',
  ].filter(Boolean)
  return (
    <>
      <span className={s.menuHead} aria-hidden="true">
        Remove a link
      </span>
      {removals.map((r) => (
        <PopoverItem key={r.id} icon={<CloseIcon size={14} />} onClick={() => onPick(r)} testid="link-remove-open">
          {r.label}…
        </PopoverItem>
      ))}
      {notes.length > 0 && <span className={s.menuNote}>{notes.join(' ')}</span>}
    </>
  )
}

/** "2 children": every child listed on demand, by its whole title, each a link (ticket.list's parent=, with=child). */
function Children({ ticket, count }: { ticket: string; count: number }) {
  const [rows, setRows] = useState<{ key: string; title: string }[]>()
  const [failed, setFailed] = useState(false)
  async function read() {
    if (rows) return
    const ws = ticket.split('-')[0]
    const r = await allPages((cursor?: string) => call(() => api.GET('/v1/workspaces/{ws}/tickets', { params: { path: { ws }, query: { parent: ticket, with: 'child', limit: 200, cursor } } })), 'tickets').catch(() => undefined)
    setFailed(!r) // the next look reads them again
    if (r) setRows((r.tickets ?? []).map((t) => ({ key: t.key, title: t.title })))
  }
  return (
    <span onFocusCapture={() => void read()} onPointerEnter={() => void read()}>
      <Popover label={`The children of ${ticket}`} text={plural(count, 'child', 'children')} variant="ghost" size="sm" align="start" className={s.children} testid="link-children">
        {() =>
          !rows ? (
            <p className={s.reading}>{failed ? 'The children could not be read.' : 'Reading…'}</p>
          ) : (
            <ul className={s.childList}>
              {rows.map((c) => (
                <li key={c.key}>
                  <Link to={`/t/${c.key}`} className={s.child}>
                    <span className={s.key}>{c.key}</span> {c.title}
                  </Link>
                </li>
              ))}
            </ul>
          )
        }
      </Popover>
    </span>
  )
}
