// A decision's viewer and Compare (slice 4 plan, section 6; R133;
// decision-pictures.html view 2; decision-visuals.html view 3): one viewer
// over all the decision's pictures in the card's order, each named by its
// set ("Option C · 3 of 6"); Compare sets two options side by side, each
// side stepping through its own option's pictures. While the card answers,
// the viewer says how to answer, and neither holds an option, Choose or
// Send (ui_picture_never_answers). A card the budget cut reads the decision
// whole when a picture it left out is opened.
import { useMemo, useState, type ReactNode } from 'react'
import { getDecision } from '../../api/queries'
import type { DecisionView } from '../../api/types'
import { decisionPictures, type DecisionPicture } from '../../lib/decisionPictures'
import { pixelsText } from '../../lib/attachments'
import { usePhone } from '../../lib/hooks'
import { useOnRedaction } from '../../lib/redacted'
import { ImageCompare, type CompareSet } from '../../ui/ImageCompare'
import { ImageViewer } from '../../ui/ImageViewer'

export interface DecisionPictures {
  pictures: DecisionPicture[]
  /** Opens the viewer at a picture's key ("option-B-2", "look-0", "context-1"). */
  open: (key: string) => void
  /** The viewer or Compare, when open. */
  ui: ReactNode
}

export function useDecisionPictures(d: DecisionView, opts: { answering: boolean }): DecisionPictures {
  const phone = usePhone()
  const [whole, setWhole] = useState<DecisionView>()
  const pictures = useMemo(() => decisionPictures(whole && whole.version === d.version ? whole : d), [whole, d])
  const [at, setAt] = useState<number>()
  const [cmp, setCmp] = useState<{ left: [number, number]; right: [number, number] }>()

  useOnRedaction(() => {
    if (whole)
      getDecision(d.key).then(
        (r) => setWhole(r.decision),
        () => setWhole(undefined),
      )
  })

  async function open(key: string) {
    let list = pictures
    if (!list.some((p) => p.key === key)) {
      // A picture the card cut: the decision whole has it.
      try {
        const w = (await getDecision(d.key)).decision
        setWhole(w)
        list = decisionPictures(w)
      } catch {
        return
      }
    }
    const i = list.findIndex((p) => p.key === key)
    if (i >= 0) setAt(i)
  }

  // Compare's sets: the options that have pictures.
  const sets: CompareSet[] = useMemo(() => {
    const view = whole && whole.version === d.version ? whole : d
    return (view.options ?? [])
      .map((o) => ({ key: o.key, label: `${o.key}: ${o.label}`, pictures: pictures.filter((p) => p.place === 'option' && p.option === o.key) }))
      .filter((x) => x.pictures.length > 0)
  }, [pictures, whole, d])

  const labelOf = (p: DecisionPicture) => {
    if (p.place === 'option') return (d.options ?? []).find((o) => o.key === p.option)?.label ?? p.set
    return p.caption || p.alt || p.set
  }
  const ui = (
    <>
      {at !== undefined && pictures[at] && (
        <ImageViewer
          pictures={pictures}
          index={at}
          setName={(p) => {
            const q = p as DecisionPicture
            return `${q.set} · ${q.n} of ${q.of}`
          }}
          title={(p) => labelOf(p as DecisionPicture)}
          detail={(p) => [p.caption && (p as DecisionPicture).place === 'option' ? p.caption : '', pixelsText(p.width, p.height)].filter(Boolean).join(' · ')}
          instruction={opts.answering ? (phone ? 'To answer, go back to the card and choose there.' : 'To answer, close this and choose on the card.') : undefined}
          note={(p) => (p.attached ? <>Attached by {p.attached}</> : null)}
          onCompare={
            sets.length >= 2
              ? (i) => {
                  const q = pictures[i]
                  const right = Math.max(0, sets.findIndex((x) => x.key === q.option))
                  const left = right === 0 ? 1 : 0
                  setAt(undefined)
                  setCmp({ left: [left, 0], right: [right, q.place === 'option' ? q.n - 1 : 0] })
                }
              : undefined
          }
          backLabel="Card"
          onClose={() => setAt(undefined)}
          testId="decision-viewer"
        />
      )}
      {cmp && (
        <ImageCompare
          sets={sets}
          left={cmp.left}
          right={cmp.right}
          title="Compare two options"
          eyebrow={d.key}
          caption={(p) => (
            <>
              <b>{p.caption || p.alt}</b>
              {p.width && p.height ? ` · ${pixelsText(p.width, p.height)}` : ''}
            </>
          )}
          backLabel="Card"
          onClose={() => setCmp(undefined)}
          testId="decision-compare"
        />
      )}
    </>
  )
  return { pictures, open: (k) => void open(k), ui }
}
