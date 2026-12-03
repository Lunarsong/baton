// One entry whole (entry.get): its body as markdown, its type's own
// fields, its evidence, and how it left its current or open state. The
// top screen's rows and the stream's collapsed lines open to it in place.
import type { EntryView, EvidenceRef } from '../../api/types'
import { AttachmentRef } from '../../components/AttachmentRef'
import { Markdown } from '../../components/Markdown'
import { refsById, type AttachmentInfo } from '../../lib/attachments'
import { OutsideLink } from '../../components/OutsideLink'
import { actorLine, dateTime } from '../../lib/format'
import { LINK_REL } from '../../lib/markdown'
import { DecisionEntry } from './DecisionEntry'
import s from './EntryWhole.module.css'

export function EntryWhole({ entry: e, showBody = true }: { entry: EntryView; showBody?: boolean }) {
  const f = e.fields ?? {}
  const facts: [string, React.ReactNode][] = []
  if (f.stopped_at) facts.push(['Stopped at', f.stopped_at])
  if ((f.next ?? []).length) facts.push(['Next', <ol key="n">{(f.next ?? []).map((n, i) => <li key={i}>{n}</li>)}</ol>])
  if (f.work && (f.work.branch || f.work.head || (f.work.paths ?? []).length))
    facts.push(['Work', [f.work.branch && `branch ${f.work.branch}`, f.work.head && `head ${f.work.head}`, (f.work.paths ?? []).join(', ')].filter(Boolean).join(' · ')])
  if (f.at) facts.push(['At', f.at])
  if (f.addressee) facts.push(['Asks', `${f.addressee === 'any_human' ? 'any human' : f.addressee}${f.assign_request ? ', asked automatically' : ''}`])
  if (f.evidence_key) facts.push(['Key', f.evidence_key])
  if (e.resolution) facts.push(['Resolved by', e.resolution.url ? <Ext key="r" href={e.resolution.url} /> : e.resolution.revision ? `revision ${e.resolution.revision}` : `entry ${e.resolution.entry}`])
  if (e.reason) facts.push([e.state === 'declined' ? 'Declined because' : 'Reason', e.reason])
  return (
    <div className={s.whole} data-testid="entry-whole">
      {showBody && e.type === 'decision' ? <DecisionEntry entry={e} /> : showBody && e.body && <Markdown text={e.body} headingBase={4} refs={e.refs} />}
      {facts.length > 0 && (
        <dl className={s.facts}>
          {facts.map(([k, v]) => (
            <div key={k}>
              <dt>{k}</dt>
              <dd>{v}</dd>
            </div>
          ))}
        </dl>
      )}
      {(e.evidence ?? []).length > 0 && <Evidence refs={e.evidence ?? []} files={e.refs} />}
      <p className={s.by}>
        {actorLine(e.created.by)}, {dateTime(e.created.at)}
        {e.closed && (
          <>
            {' '}
            · {e.state} by {actorLine(e.closed.by)}, {dateTime(e.closed.at)}
          </>
        )}
      </p>
    </div>
  )
}

/** An entry's evidence: each outside address says where it opens (R129), an entry of the ticket by its id. */
export function Evidence({ refs, files }: { refs: readonly EvidenceRef[]; files?: readonly AttachmentInfo[] | null }) {
  return (
    <ul className={s.evidence} aria-label="Evidence">
      {refs.map((r, i) => (
        <li key={i}>
          {r.attachment ? (
            <AttachmentRef id={r.attachment} info={refsById(files).get(r.attachment)} />
          ) : r.url && /^https?:\/\//i.test(r.url) ? (
            <OutsideLink href={r.url} noteClassName={s.where}>
              {r.url_kind ? `${r.url_kind.replace(/_/g, ' ')}: ` : ''}
              {r.url}
            </OutsideLink>
          ) : r.url ? (
            <span>{r.url}</span>
          ) : (
            <a href={`#${r.entry}`}>entry {r.entry}</a>
          )}
        </li>
      ))}
    </ul>
  )
}

/** An outside address: http or https only, in a new tab, with the rel (ruling R38). */
export function Ext({ href }: { href: string }) {
  if (!/^https?:\/\//i.test(href)) return <span>{href}</span>
  return (
    <a href={href} target="_blank" rel={LINK_REL}>
      {href}
    </a>
  )
}
