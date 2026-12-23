import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Check, Close, Info, Warning } from '../icons'
import { cx } from '../lib/cx'
import { HeldLines } from './HeldLines'
import s from './Toast.module.css'

export type ToastTone = 'info' | 'success' | 'error'

interface ToastItem {
  id: number
  tone: ToastTone
  text: ReactNode
}

export type Show = (text: ReactNode, tone?: ToastTone) => void

const ToastContext = createContext<Show>(() => {})

/** How long a toast stays when nobody is reading it: news briefly, a failure longer. */
const STAY: Record<ToastTone, number> = { success: 5_000, info: 6_000, error: 10_000 }

/** Shows a short message: role status for news, role alert for a failure. */
export function useToast(): Show {
  return useContext(ToastContext)
}

/**
 * The toasts. Each stays its time only while nobody is on it: a pointer
 * over it or focus in it (its Dismiss button) holds it until they leave
 * (round 1, R1-55; WCAG 2.2.1). On a phone only the newest shows, with a
 * count of the others, and it rises above a sticky Send bar (R1-54).
 * Under them, nearest the foot so that no toast moves its Undo, are the
 * Sends still counting whose page was left.
 */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([])
  const next = useRef(1)

  const dismiss = useCallback((id: number) => setItems((xs) => xs.filter((x) => x.id !== id)), [])
  const show = useCallback<Show>((text, tone = 'info') => {
    const id = next.current++
    setItems((xs) => [...xs.slice(-3), { id, tone, text }])
  }, [])
  const value = useMemo(() => show, [show])
  const news = items.filter((t) => t.tone !== 'error')
  const failures = items.filter((t) => t.tone === 'error')
  // The one a phone shows: the newest failure, else the newest news.
  const newest = (failures[failures.length - 1] ?? news[news.length - 1])?.id
  const item = (t: ToastItem) => <Item key={t.id} t={t} older={t.id !== newest} more={t.id === newest ? items.length - 1 : 0} onClose={() => dismiss(t.id)} />

  return (
    <ToastContext.Provider value={value}>
      {children}
      <div className={s.region} data-count={items.length}>
        <div role="status" aria-live="polite" className={s.stack}>
          {news.map(item)}
        </div>
        <div role="alert" className={s.stack}>
          {failures.map(item)}
        </div>
        <HeldLines toast={show} />
      </div>
    </ToastContext.Provider>
  )
}

function Item({ t, older, more = 0, onClose }: { t: ToastItem; older: boolean; more?: number; onClose: () => void }) {
  const Icon = t.tone === 'success' ? Check : t.tone === 'error' ? Warning : Info
  // Held while a pointer is over it or focus is in it; its time runs again
  // from the start when they leave.
  const [held, setHeld] = useState(false)
  const close = useRef(onClose)
  close.current = onClose
  useEffect(() => {
    if (held) return
    const timer = setTimeout(() => close.current(), STAY[t.tone])
    return () => clearTimeout(timer)
  }, [held, t.tone])
  return (
    <div
      className={cx(s.toast, s[t.tone], older && s.older)}
      data-testid="toast"
      onPointerEnter={() => setHeld(true)}
      onPointerLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setHeld(false)
      }}
    >
      <Icon />
      <div className={s.text}>{t.text}</div>
      {more > 0 && (
        <span className={s.more} aria-hidden="true">
          +{more}
        </span>
      )}
      <button type="button" className={s.close} aria-label="Dismiss" onClick={onClose}>
        <Close size={14} />
      </button>
    </div>
  )
}
