// A list row cut to its budget (appendix C2; slice 1 ruling R14) says
// truncated, with a count beside each list it shortened. useWholeRows keeps
// the rows a page fetched whole, with the operation the row names, and
// shows them in place of the cut ones; ShowWhole is the button that asks,
// saying how many entries the row left out.
import { useCallback, useState } from 'react'
import { shortfallText } from '../lib/pages'
import { Button } from '../ui/Button'

export function useWholeRows<T>(key: (row: T) => string, load: (row: T) => Promise<T>) {
  const [whole, setWhole] = useState<Record<string, T>>({})
  const [busy, setBusy] = useState<string>()
  const [error, setError] = useState<unknown>()
  const fetchWhole = useCallback(
    async (row: T) => {
      const k = key(row)
      setBusy(k)
      setError(undefined)
      try {
        const w = await load(row)
        setWhole((m) => ({ ...m, [k]: w }))
      } catch (e) {
        setError(e)
      } finally {
        setBusy(undefined)
      }
    },
    [key, load],
  )
  return {
    /** The rows, each fetched whole in place of the cut one. */
    show: (rows: T[]) => rows.map((r) => whole[key(r)] ?? r),
    fetchWhole,
    busyKey: busy,
    error,
    /** Forgets the rows fetched whole, as after a change to the list. */
    reset: () => setWhole({}),
  }
}

export function ShowWhole({ more, what, busy, onClick }: { more: number; what: string; busy?: boolean; onClick: () => void }) {
  return (
    <Button size="sm" variant="ghost" busy={busy} onClick={onClick} data-testid="show-whole">
      {more > 0 ? `+${more} more` : 'Show all'}
      <span className="sr-only"> {what}</span>
    </Button>
  )
}

/** Says when a list read with allPages shows fewer rows than its total (finding budgets-09). */
export function ListShortfall({ shown, page }: { shown: number; page: { next_cursor?: string; total?: number } | undefined }) {
  const text = shortfallText(shown, page)
  if (!text) return null
  return (
    <p role="status" data-testid="list-shortfall">
      {text}
    </p>
  )
}
