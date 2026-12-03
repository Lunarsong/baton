import { useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { ChevronDown } from '../icons'
import { cx } from '../lib/cx'
import { useOverflow } from '../lib/hooks'
import s from './Fold.module.css'

/**
 * Long text that folds after six lines behind "Show all", its first lines
 * still shown (ruling R99: a decision's context on a phone). It folds only
 * where `when` holds, and only text that is actually cut fades its last
 * line (audit F03), so a short text reads at full strength with no button.
 * className styles the folded box itself (a decision's context box); a
 * box with padding adds it to the six lines through --fold-extra. The
 * toggle is the blend's disclose: its chevron, then its words. lines
 * folds after that many lines in place of six (a plan step's detail, 12).
 */
export function Fold({ when = true, what, lines, children, testid, className }: { when?: boolean; what: string; lines?: number; children: ReactNode; testid?: string; className?: string }) {
  const ref = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  const folded = when && !open
  const cut = useOverflow(ref, [folded, children])
  return (
    <>
      <div ref={ref} className={cx(className, folded && s.folded)} style={lines ? ({ '--fold-lines': lines } as CSSProperties) : undefined} data-cut={folded && cut ? 'true' : undefined} data-testid={testid}>
        {children}
      </div>
      {when && (open || cut) && (
        <button type="button" className={s.toggle} onClick={() => setOpen((o) => !o)} aria-expanded={open} data-testid={testid ? `${testid}-toggle` : undefined}>
          <ChevronDown size={14} className={cx(s.chevron, open && s.chevronOpen)} />
          {open ? 'Show less' : 'Show all'}
          <span className="sr-only"> {what}</span>
        </button>
      )}
    </>
  )
}
