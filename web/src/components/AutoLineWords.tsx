// An Automatic line's words (BAT-225, design C): the handle it names in
// bold, and each ticket key it cites a link. A key opens in a new tab, so
// the draft or the question being written stays where it is. Handles stay
// whole on a narrow screen.
import { Fragment } from 'react'
import { Link } from 'react-router'
import type { AutoLine } from '../lib/autoAssign'
import { keepWhole } from './KeepWhole'

export function AutoLineWords({ line }: { line: AutoLine }) {
  if (!line.parts) return <>{keepWhole(line.line)}</>
  return (
    <>
      {line.parts.map((p, i) =>
        typeof p === 'string' ? (
          <Fragment key={i}>{keepWhole(p)}</Fragment>
        ) : 'who' in p ? (
          <b key={i}>{keepWhole(p.who)}</b>
        ) : (
          <Link key={i} to={`/t/${p.key}`} target="_blank" rel="noopener">
            {p.key}
          </Link>
        ),
      )}
    </>
  )
}
