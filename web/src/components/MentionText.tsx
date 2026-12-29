// Plain text with its mentions linked (R390): a document comment's text is
// not Markdown, so it is drawn as written, and only each @handle that names
// a member of workspace ws, whatever its capitals (R417), becomes a link to
// them on Team, showing their name, or the handle as typed for a member
// whose name is their handle, as Markdown draws a mention. A handle that names no member
// stays text.
import { useMemo } from 'react'
import { Link } from 'react-router'
import { useMembers } from '../api/queries'
import { KeyText } from './KeyText'
import { memberHref, mentionName, mentionParts } from '../lib/mentions'
import s from './MentionText.module.css'

export function MentionText({ text, ws }: { text: string; ws: string }) {
  const members = useMembers(text.includes('@') ? ws : undefined)
  const names = useMemo(() => new Map((members.data?.members ?? []).map((m) => [m.handle, m.display_name])), [members.data])
  const parts = useMemo(() => mentionParts(text, new Set(names.keys())), [text, names])
  return (
    <>
      {parts.map((p, i) =>
        'text' in p ? (
          <KeyText key={i} text={p.text} />
        ) : (
          <Link key={i} className={s.mention} to={memberHref(ws, p.handle)} title={`@${p.handle}`} data-testid="mention">
            @{mentionName(names.get(p.handle), p.handle, p.typed)}
          </Link>
        ),
      )}
    </>
  )
}
