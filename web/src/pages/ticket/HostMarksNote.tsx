// The line under an entry that marks paths with their host (R209, 2a; the
// coordinator's ruling 5): "impl-2 marked 2 paths on win-1 · listed on the
// Lint page". The writer alone marks; the mark is recorded and listed on the
// Lint page, which an admin opens from here.
import { Link } from 'react-router'
import { Check } from '../../icons'
import { plural } from '../../lib/format'
import { hostMarks } from '../../lib/markdown'
import { useSession } from '../../session'
import s from './HostMarksNote.module.css'

export function HostMarksNote({ text, author, ticket }: { text: string; author: string; ticket: string }) {
  const { membership } = useSession()
  const ws = ticket.slice(0, ticket.lastIndexOf('-'))
  const admin = membership(ws)?.access === 'admin'
  const marks = hostMarks(text)
  if (marks.length === 0) return null
  const hosts = [...new Set(marks.map((m) => m.host))]
  const listed = 'listed on the Lint page'
  return (
    <p className={s.note} data-testid="host-marks-note">
      <Check size={12} />
      <span>
        {author} marked {plural(marks.length, 'path')} on {hosts.join(', ')} · {admin ? <Link to={`/w/${ws}/admin/lint`}>{listed}</Link> : listed}
      </span>
    </p>
  )
}
