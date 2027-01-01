// The two ends of a reply on a ticket's page (BAT-78, option C): under an
// entry a line for each of its replies, with who, the first words and when,
// and on a reply a line that says what it answers. Each line is one link to
// the other end: plain words, no links of their own.
import { useState, type MouseEvent } from 'react'
import type { EntryLine } from '../../api/types'
import { Reply } from '../../icons'
import { agoTight, dateTime, dayClock, plural } from '../../lib/format'
import { lineSays, lineWords, REPLIES_SHOWN, repliesText, type Replies } from '../../lib/replies'
import { Button } from '../../ui/Button'
import { CutWords } from '../../ui/CutWords'
import { GivenTo } from '../../components/AnswerWords'
import s from './ReplyLines.module.css'

type Go = (id: string) => void

/** A plain click goes there in place; one that asks for a tab or a window is the browser's. */
const go = (onGo: Go, id: string) => (e: MouseEvent) => {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
  e.preventDefault()
  onGo(id)
}

/** At a reply's top: whom and what it answers. to is undefined while no read has named it. */
export function ReplyingTo({ id, answer, to, viewer, onGo }: { id: string; answer?: boolean; to?: EntryLine; viewer?: string; onGo: Go }) {
  const says = to && lineSays(to)
  const words = to ? lineWords(to) : ''
  return (
    <a className={s.to} href={`#entry-${id}`} onClick={go(onGo, id)} title={to && `${to.author}, ${dateTime(to.created_at)}`} data-testid="entry-replying-to">
      <Reply size={12} />
      <span className={s.whom}>
        {answer ? 'Answering ' : 'Replying to '}
        {to ? <b>{to.author === viewer ? 'you' : to.author}</b> : <b>{answer ? 'an earlier question' : 'an earlier entry'}</b>}
        {to && ': '}
      </span>
      {says && <span className={s.says}>{says}</span>}
      {words && <CutWords className={s.cut} text={words} cut={to?.truncated} wordsOnly={!!says} before="“" after="”" />}
    </a>
  )
}

/** Under an entry: its newest replies, oldest first, and "n earlier replies", which opens the rest in place. */
export function ReplyLines({ replies, writer, now, onEarlier, onGo }: { replies: Replies; writer: string; now: number; onEarlier: () => Promise<void>; onGo: Go }) {
  const [open, setOpen] = useState(false)
  const [reading, setReading] = useState(false)
  const [failed, setFailed] = useState(false)
  const { total, lines } = replies
  const earlier = total - Math.min(REPLIES_SHOWN, lines.length)
  async function show() {
    if (reading) return
    if (open) return setOpen(false)
    if (lines.length < total) {
      setReading(true)
      try {
        await onEarlier()
        setFailed(false)
      } catch {
        return setFailed(true)
      } finally {
        setReading(false)
      }
    }
    setOpen(true)
  }
  const words = plural(earlier, 'earlier reply', 'earlier replies')
  return (
    <div className={s.replies} data-testid="entry-replies">
      {earlier > 0 && (
        <p className={s.earlier}>
          <Button variant="link" size="sm" busy={reading} onClick={() => void show()} aria-expanded={open} data-testid="earlier-replies">
            {open ? `Hide ${words}` : words}
          </Button>
          {failed && !open && (
            <span role="status" data-testid="earlier-failed">
              They couldn’t be read. Try again.
            </span>
          )}
        </p>
      )}
      <ul className={s.lines} aria-label={repliesText(replies)}>
        {(open ? lines : lines.slice(-REPLIES_SHOWN)).map((l) => {
          const says = lineSays(l)
          return (
            <li key={l.id}>
              <a className={s.line} href={`#entry-${l.id}`} onClick={go(onGo, l.id)} title={dateTime(l.created_at)} data-reply={l.id} data-testid="reply-line">
                <span className={s.whose}>
                  <Reply size={12} />
                  <b>{l.author}</b>
                </span>
                <span className={s.words}>
                  {says && <span className={s.says}>{says}</span>}
                  <CutWords className={s.cut} text={lineWords(l, writer)} cut={l.truncated} wordsOnly={!!says} />
                </span>
                <time dateTime={new Date(l.created_at).toISOString()}>
                  <span className={s.long}>{dayClock(l.created_at, now)}</span>
                  <span className={s.short}>{agoTight(l.created_at, now)}</span>
                </time>
              </a>
              <GivenTo under words={l.given_to} className={s.given} />
            </li>
          )
        })}
      </ul>
    </div>
  )
}
