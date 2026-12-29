// A decision's evidence (R127 #9; decision.html's .ev): "Evidence", then
// each reference's kind in words and its address as its host and the end
// of its path in mono, "Pull request · git.example.com › …/pull/48 ↗",
// never the raw address. The whole address is the link's title. A host
// that opens only on one computer or one network says so after it (R127
// #6), and each link's name says where it opens and that it opens in a new
// tab. An entry of a ticket is named by its id.
import type { EvidenceRef } from '../../api/types'
import { AttachmentRef } from '../../components/AttachmentRef'
import { OutsideLink } from '../../components/OutsideLink'
import { OpenNew } from '../../icons'
import { refsById, type AttachmentInfo } from '../../lib/attachments'
import { evidenceWhere, kindWords, whereOpens } from '../../lib/where'
import s from './Decide.module.css'

export function DecisionEvidence({ refs, files, testid = 'evidence' }: { refs: readonly EvidenceRef[]; /** The read's refs: what they say of each file cited. */ files?: readonly AttachmentInfo[] | null; testid?: string }) {
  if (refs.length === 0) return null
  const info = refsById(files)
  return (
    <div className={s.ev} data-testid={testid}>
      <span className={s.eyebrow}>Evidence</span>
      <ul className={s.evList}>
        {refs.map((r, i) => (
          <li key={i} className={s.evItem}>
            {r.url ? <EvidenceLink href={r.url} kind={r.url_kind} /> : r.attachment ? <AttachmentRef id={r.attachment} info={info.get(r.attachment)} /> : <a href={`#${r.entry}`}>entry {r.entry}</a>}
          </li>
        ))}
      </ul>
    </div>
  )
}

function EvidenceLink({ href, kind }: { href: string; kind?: string }) {
  const words = kindWords(kind)
  if (!whereOpens(href)) return <span>{href}</span>
  return (
    <>
      {words && <span>{words}</span>}
      <OutsideLink href={href} className={s.evLink} noteClassName={s.evNote} testid="evidence-link">
        <span className={s.evWhere}>{evidenceWhere(href)}</span>
        <OpenNew size={14} />
      </OutsideLink>
    </>
  )
}
