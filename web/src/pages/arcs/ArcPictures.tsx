// An arc's Pictures panel (BAT-148, the owner's option A): right after The
// plan, closed to one line, "Pictures 6" and Show, only on an arc with at
// least one picture or diagram (ticket.get's pictures_count). Show opens
// it in place and reads ticket.pictures once: The result, the arc's own
// pictures three across (two on a phone), each with its caption, its pins
// and their numbered list; then each step whose detail shows pictures or
// diagrams, in plan order, "In its details", its pictures and its diagrams
// full width through the house Markdown. A picture opens the house image
// viewer with its callouts as pins and listed beside it. Hide closes it.
import { useId, useState } from 'react'
import { api, call } from '../../api/client'
import type { components } from '../../api/schema'
import { TRUST_FEED, useApi } from '../../api/useApi'
import { Markdown } from '../../components/Markdown'
import { ChevronDown, ChevronUp, ImageIcon } from '../../icons'
import { bytesText, pictureOf, pixelsText, refsById } from '../../lib/attachments'
import { usePreviews } from '../../lib/previews'
import { ImageCompare } from '../../ui/ImageCompare'
import { ImageViewer } from '../../ui/ImageViewer'
import { Panel } from '../../ui/Panel'
import { Callouts, PinnedImage, type Mark } from '../../ui/Pins'
import { Spinner } from '../../ui/Spinner'
import type { Picture } from '../../ui/Thumbnail'
import { useArcItems } from './ArcPage'
import s from './ArcPictures.module.css'

type Out = components['schemas']['TicketPicturesOut']
type ArcPicture = components['schemas']['ArcPicture']

/** ticket.pictures' read key: the panel reads it when Show opens it, and nothing before. */
export const picturesKey = (arc: string) => `ticket.pictures:${arc}`

/**
 * Whether a batch of the arc's events names what its Pictures panel shows
 * (R383): the arc's pictures set, a step added with a detail, a step's
 * detail or state changed, or an attachment or redaction. The panel's read
 * is trusted until one does.
 */
export function namesPictures(es: readonly { type: string; data?: unknown }[]): boolean {
  return es.some((e) => {
    const d = (e.data ?? {}) as { set?: Record<string, unknown>; detail?: string }
    const fields = d.set?.fields
    if (e.type === 'ticket.updated') return typeof fields === 'object' && fields !== null && 'pictures' in fields
    if (e.type === 'item.added') return !!d.detail
    if (e.type === 'item.updated') return !!d.set && ('detail' in d.set || 'state' in d.set)
    return e.type.startsWith('attachment.') || e.type === 'redaction.applied'
  })
}

export function ArcPictures({ arc, count }: { arc: string; count: number | undefined }) {
  const [open, setOpen] = useState(false)
  const body = useId()
  if (!count) return null
  return (
    <Panel
      title="Pictures"
      icon={<ImageIcon size={16} />}
      count={count}
      testid="arc-pictures"
      countTestid="arc-pictures-count"
      action={
        <button type="button" className={s.toggle} aria-expanded={open} aria-controls={body} onClick={() => setOpen((v) => !v)} data-testid="arc-pictures-toggle">
          {open ? <ChevronUp size={14} /> : <ChevronDown size={14} />}
          {open ? 'Hide' : 'Show'}
          <span className="sr-only"> the pictures</span>
        </button>
      }
    >
      <div id={body} hidden={!open}>
        {open && <PicturesBody arc={arc} />}
      </div>
    </Panel>
  )
}

/** One picture of a group: what the panel and the viewer show of it. */
interface Shown {
  pic: Picture
  marks: readonly Mark[]
  where: string
}

function PicturesBody({ arc }: { arc: string }) {
  // Trusted until the ticket's feed names what it shows (namesPictures),
  // so Hide and Show again read nothing (R383).
  const read = useApi(picturesKey(arc), () => call(() => api.GET('/v1/tickets/{key}/pictures', { params: { path: { key: arc } } })), { trust: TRUST_FEED })
  const items = useArcItems(arc)
  const drawn = usePreviews(read.data?.refs ?? [])
  const [viewing, setViewing] = useState<number>()
  const [comparing, setComparing] = useState<[number, number]>()
  if (!read.data) {
    return <div className={s.body}>{read.loading ? <Spinner size={14} label="Reading the pictures" /> : <p className={s.failed}>The pictures could not be read. Reload the page to try again.</p>}</div>
  }
  const d: Out = read.data
  const refs = refsById(drawn)
  // The plan's numbers, as The plan draws them: live steps by position.
  const live = [...(items.data?.items ?? [])].filter((i) => i.state !== 'dropped').sort((a, b) => a.position - b.position)
  const number = (id: string) => {
    const i = live.findIndex((x) => x.id === id)
    return i >= 0 ? i + 1 : undefined
  }
  const all: Shown[] = []
  const shown = (p: ArcPicture, i: number, group: string, where: string): Shown | undefined => {
    const id = p.image.replace(/^attachment:/, '')
    const ref = refs.get(id)
    if (!ref) return undefined
    const pic = { ...pictureOf(ref, p.caption || ref.filename || 'A picture', `${group}:${i}`), caption: p.caption || undefined }
    const out = { pic, marks: (p.callouts ?? []).map((c) => ({ x: c.x, y: c.y, label: c.label })), where }
    all.push(out)
    return out
  }
  const res = d.result ?? []
  const result = res.map((p, i) => shown(p, i, 'result', 'The project’s pictures'))
  const steps = (d.steps ?? []).map((st) => {
    const n = number(st.item)
    return { st, n, diagrams: st.diagrams ?? [], pics: (st.pictures ?? []).map((p, i) => shown(p, i, st.item, n ? `Step ${n}’s details` : 'A step’s details')) }
  })
  const tile = (x: Shown | undefined) =>
    x && (
      <figure key={x.pic.key} className={s.tile}>
        <button type="button" className={s.frame} data-picture={x.pic.key} aria-label={`Open ${x.pic.caption || x.pic.alt}${x.marks.length ? `, ${x.marks.length} callouts` : ''}`} onClick={() => setViewing(all.indexOf(x))}>
          {x.pic.src ? <PinnedImage marks={x.marks} ratio={x.pic.width && x.pic.height ? x.pic.width / x.pic.height : undefined} src={x.pic.src} srcSet={x.pic.srcSet} alt="" loading="lazy" /> : <ImageIcon size={20} />}
        </button>
        {x.pic.caption && <figcaption className={s.caption}>{x.pic.caption}</figcaption>}
        {x.marks.length > 0 && <Callouts marks={x.marks} label={`Callouts on ${x.pic.caption || x.pic.alt}`} className={s.callouts} />}
      </figure>
    )
  return (
    <div className={s.body} data-testid="arc-pictures-body">
      {res.length > 0 && (
        <section className={s.group} aria-labelledby={`${arc}-pictures-result`} data-testid="arc-pictures-result">
          <h3 className={s.groupHead} id={`${arc}-pictures-result`}>
            The result <span className={s.muted}>{res.length === 1 ? '1 picture' : `${res.length} pictures`} of what it will look like</span>
          </h3>
          <div className={s.grid}>{result.map(tile)}</div>
        </section>
      )}
      {steps.map(({ st, n, pics, diagrams }) => (
        <section key={st.item} className={s.group} aria-labelledby={`${st.item}-pictures`} data-testid="arc-pictures-step">
          <h3 className={s.groupHead} id={`${st.item}-pictures`}>
            {n !== undefined && (
              <span className={s.num}>
                <span className="sr-only">Step </span>
                {n}
              </span>
            )}
            <span>{st.text}</span> <span className={s.muted}>In its details</span>
          </h3>
          {pics.some(Boolean) && <div className={s.grid}>{pics.map(tile)}</div>}
          {diagrams.map((dg, i) => (
            <div key={i} className={s.diagram} data-testid="arc-pictures-diagram">
              <Markdown text={'```mermaid\n' + dg + (dg.endsWith('\n') ? '' : '\n') + '```\n'} headingBase={4} />
            </div>
          ))}
        </section>
      ))}
      {d.omitted_steps ? <p className={s.more}>{d.omitted_steps === 1 ? 'One more step has pictures: open its Details in The plan.' : `${d.omitted_steps} more steps have pictures: open their Details in The plan.`}</p> : null}
      {viewing !== undefined && all[viewing] && (
        <ImageViewer
          pictures={all.map((x) => x.pic)}
          index={viewing}
          setName={(_p, i, n) => `${arc}’s pictures · ${i + 1} of ${n}`}
          title={(p) => p.caption || p.alt}
          detail={(p) => [pixelsText(p.width, p.height), p.id && refs.get(p.id)?.size ? bytesText(refs.get(p.id)!.size!) : ''].filter(Boolean).join(' · ') || null}
          note={(p) => {
            const x = all.find((y) => y.pic.key === p.key)
            return x ? `${p.attached ? `${p.attached} · ` : ''}Used in ${x.where.charAt(0).toLowerCase()}${x.where.slice(1)}` : null
          }}
          marks={(p) => all.find((y) => y.pic.key === p.key)?.marks}
          onCompare={(i) => {
            setViewing(undefined)
            // As the Gallery's: the picture showing on the right, the one before it on the left.
            setComparing([i > 0 ? i - 1 : Math.min(1, all.length - 1), i])
          }}
          backLabel={arc}
          onClose={() => setViewing(undefined)}
        />
      )}
      {comparing && (
        <ImageCompare
          sets={[{ key: arc, label: arc, pictures: all.map((x) => x.pic) }]}
          left={[0, comparing[0]]}
          right={[0, comparing[1]]}
          title="Compare two pictures"
          eyebrow={`${arc}’s pictures`}
          caption={(p) => (
            <>
              <b>{p.caption || p.alt}</b>
              {p.width && p.height ? ` · ${pixelsText(p.width, p.height)}` : ''}
            </>
          )}
          backLabel={arc}
          onClose={() => setComparing(undefined)}
        />
      )}
    </div>
  )
}
