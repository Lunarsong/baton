import { Link } from 'react-router'
import { Behind } from '../../icons'
import { notMovedWords, type NotMovedRow } from '../../lib/notMoved'
import { opensInPlace } from '../../lib/peek'
import { Key } from '../../ui/Key'
import { Popover } from '../../ui/Popover'
import s from './Board.module.css'

/**
 * The board's one Not moved line (BAT-163, the owner's choice C): "7 tickets
 * haven't moved · Show" in the head, on a phone "7 haven't moved", only
 * when there are any. Show opens the list: each ticket's key and title, why
 * it is Not moved, naming the agent, and the move it needs; a row opens its
 * ticket in place, as its card does.
 */
export function NotMovedLine({ rows, phone, onOpen }: { rows: NotMovedRow[]; phone: boolean; onOpen: (key: string) => void }) {
  const n = rows.length
  if (n === 0) return null
  const words = notMovedWords(n, phone)
  const them = n === 1 ? "the ticket that hasn't moved" : `the ${n} tickets that haven't moved`
  return (
    <span
      className={s.notMoved}
      title={`Not moved: ${n === 1 ? 'a ticket' : `${n} tickets`} an agent worked on, held or handed off, that nobody has moved since. Show lists ${n === 1 ? 'it' : 'each'} with the move it needs.`}
      data-testid="board-not-moved"
    >
      <Behind size={14} className={s.notMovedIcon} />
      <span data-testid="board-not-moved-words">{words}</span>
      <span className={s.notMovedDot} aria-hidden="true">
        ·
      </span>
      <Popover
        label={notMovedWords(n, false)}
        text={
          // "Show", "Hide" while the list is open, as the eye reads it; the
          // name says what it shows.
          <>
            <span className={s.notMovedShow} aria-hidden="true">
              Show
            </span>
            <span className={s.notMovedHide} aria-hidden="true">
              Hide
            </span>
            <span className={`sr-only ${s.notMovedShow}`}>Show {them}</span>
            <span className={`sr-only ${s.notMovedHide}`}>Hide {them}</span>
          </>
        }
        variant="link"
        size="sm"
        align="start"
        className={s.notMovedButton}
        boxClassName={s.notMovedBox}
        panelClassName={s.notMovedPanel}
        testid="board-not-moved-show"
      >
        {(close) => (
          <>
            <p className={s.notMovedHead}>{notMovedWords(n, false)}</p>
            <ul className={s.notMovedList}>
              {rows.map((r) => (
                <li key={r.key}>
                  <Link
                    to={`/t/${r.key}`}
                    className={s.notMovedRow}
                    onClick={(e) => {
                      if (!opensInPlace(e)) return
                      e.preventDefault()
                      close()
                      onOpen(r.key)
                    }}
                    aria-haspopup="dialog"
                    data-testid="board-not-moved-row"
                    data-key={r.key}
                  >
                    <span className={s.notMovedTitle}>
                      <Key className={s.notMovedKey}>{r.key}</Key> {r.title}
                    </span>
                    <span className={s.notMovedWhy}>{r.why}</span>
                    <span className={s.notMovedMove}>{r.move} →</span>
                  </Link>
                </li>
              ))}
            </ul>
          </>
        )}
      </Popover>
    </span>
  )
}
