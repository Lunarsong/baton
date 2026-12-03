import type { ButtonHTMLAttributes, ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './FeedButton.module.css'

export interface FeedButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** News waiting: the accent's tint, edge and strong words (.feed-btn.new). */
  news?: boolean
  icon?: ReactNode
}

/**
 * The blend's pill in a live list (blend.css, .feed-btn): "Show older
 * entries" in a timeline, and, with news, the accent's pill (.feed-btn.new)
 * that holds new rows: needs.html's "2 new" beside Live, a ticket's "2 new
 * entries: show". Its target is --control-h-sm, 44 pixels on a phone or a
 * touch screen (R121c).
 */
export function FeedButton({ news, icon, className, type = 'button', children, ...rest }: FeedButtonProps) {
  return (
    <button type={type} className={cx(s.feed, news && s.news, className)} {...rest}>
      {icon}
      {children}
    </button>
  )
}
