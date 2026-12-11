// A document's text with what changes marked (lib/docDiff), drawn as the
// document draws it: headings, lists, tables, code and links, never its
// markdown. view both is the two texts in one; before and after are each
// one's own. Words taken out are struck and those put in underlined; a
// whole block, row or item has a − or + at its side. A table and a code
// block scroll in their own box, which the keyboard reaches.
import { createElement, Fragment, type ReactNode } from 'react'
import type { Block, Piece, Run } from '../../lib/docDiff'
import { cx } from '../../lib/cx'
import md from '../../components/Markdown.module.css'
import s from './DocDiff.module.css'

export type DiffSide = 'both' | 'before' | 'after'

const shows = (side: DiffSide, of: 'both' | 'before' | 'after') => side === 'both' || of === 'both' || of === side

function wrap(p: Piece, key: number): ReactNode {
  const text: ReactNode = p.text === '\n' ? <br /> : p.text
  return <Fragment key={key}>{p.wraps.reduceRight<ReactNode>((in_, w) => createElement(w.tag === 'del' ? 's' : w.tag, w.attrs, in_), text)}</Fragment>
}

/** The runs a side shows. Words a block has whole are marked once, by the block; the words say so to a screen reader. */
function Runs({ runs, side }: { runs: readonly Run[]; side: DiffSide }) {
  const list = runs.filter((r) => r.kind === 'same' || side === 'both' || (r.kind === 'del') === (side === 'before'))
  return (
    <>
      {list.map((r, i) => {
        const words = r.pieces.map(wrap)
        const space = i > 0 && (r.space || (list[i - 1]!.kind !== 'same' && r.kind !== 'same')) ? ' ' : ''
        if (r.kind === 'same') return <Fragment key={i}>{space}{words}</Fragment>
        const Mark = r.kind
        return (
          <Fragment key={i}>
            {space}
            <Mark>
              <span className="sr-only">{r.kind === 'del' ? 'Taken out: ' : 'Put in: '}</span>
              {words}
            </Mark>
          </Fragment>
        )
      })}
    </>
  )
}

function Blocks({ blocks, side }: { blocks: readonly Block[]; side: DiffSide }) {
  return (
    <>
      {blocks.filter((b) => shows(side, b.side)).map((b, i) => (
        <BlockView key={i} b={b} side={side} />
      ))}
    </>
  )
}

function BlockView({ b, side }: { b: Block; side: DiffSide }) {
  const mark = b.side === 'before' ? s.out : b.side === 'after' ? s.in : undefined
  if (b.type === 'group') {
    const kids = <Blocks blocks={b.children} side={side} />
    if (b.tag === 'table')
      return (
        <div className={s.scroll} role="region" aria-label="Table" tabIndex={0}>
          <table className={mark}>{kids}</table>
        </div>
      )
    if (b.tag === 'pre')
      return (
        <pre className={mark} role="region" aria-label="Code" tabIndex={0}>
          <code>{kids}</code>
        </pre>
      )
    return createElement(b.tag, { ...b.attrs, className: mark }, kids)
  }
  const words = <Runs runs={b.runs} side={side} />
  switch (b.tag) {
    case 'hr':
      return <hr className={mark} />
    case 'text':
      return b.side === 'both' ? words : <div className={mark}>{words}</div>
    case 'line':
      return (
        <span className={cx(s.line, mark)}>
          {words}
          {'\n'}
        </span>
      )
    case 'h1':
    case 'h2':
    case 'h3':
    case 'h4':
    case 'h5':
    case 'h6':
      // The page's own headings name the sections; a heading inside one is drawn, not added to the page's outline.
      return <p className={cx(s.head, mark)}>{words}</p>
    default:
      return createElement(b.tag, { ...b.attrs, className: mark }, words)
  }
}

export function DocDiff({ blocks, side }: { blocks: readonly Block[]; side: DiffSide }) {
  return (
    <div className={cx(md.md, s.diff)} data-testid="doc-diff">
      <Blocks blocks={blocks} side={side} />
    </div>
  )
}
