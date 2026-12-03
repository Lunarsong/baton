import { useLayoutEffect, useRef, useState, type HTMLAttributes } from 'react'

/**
 * A line that fits its box by width: of lines, longest first, the first the
 * box shows whole, measured after layout and again whenever the box's width
 * changes or the page's fonts land. The last is cut by the box's own ellipsis
 * if even it does not fit.
 * A shortened line carries the first, whole, as its title. A box that wraps
 * (white-space: normal) never cuts, so it shows the first.
 */
export function FitLine({ lines, ...rest }: { lines: readonly string[] } & Omit<HTMLAttributes<HTMLSpanElement>, 'children' | 'title'>) {
  const ref = useRef<HTMLSpanElement>(null)
  const key = lines.join('\n')
  // Which line shows, for which lines: new lines, or a new width, start again from the first.
  const [fit, setFit] = useState({ key, at: 0 })
  const at = fit.key === key ? Math.min(fit.at, lines.length - 1) : 0
  useLayoutEffect(() => {
    const el = ref.current
    if (el && at < lines.length - 1 && el.scrollWidth > el.clientWidth) setFit({ key, at: at + 1 })
  })
  useLayoutEffect(() => {
    const el = ref.current
    // A font that swaps in late (font-display: swap) widens the line, not its box: fit again once the fonts are in.
    void document.fonts?.ready.then(() => setFit({ key: '', at: 0 }))
    if (!el || typeof ResizeObserver === 'undefined') return
    let width = el.clientWidth
    const ro = new ResizeObserver(() => {
      if (el.clientWidth === width) return
      width = el.clientWidth
      setFit({ key: '', at: 0 })
    })
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return (
    <span ref={ref} {...rest} title={at > 0 ? lines[0] : undefined}>
      {lines[at]}
    </span>
  )
}
