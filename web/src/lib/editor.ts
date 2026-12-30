// The markdown editor's actions (slice 2b follow-up plan, section 6; ruling
// R52; invariant I13). Each toolbar button and shortcut is a pure function
// of the text and the selection that returns one edit: a range of the text
// and what replaces it. The editor applies it through the browser's
// insertText, so the browser's own undo works.
//
// An action only ever inserts: the characters of the text keep their order
// and bytes, and the edit adds marks around or before them ("**", "_", "`",
// "[…](url)", "### ", "- ", "1. ", "- [ ] ", "> " and a code fence). It
// never changes a character it did not insert. Pressing the same action
// again, before anything else changes the text or the selection, removes
// exactly what it inserted and nothing else, so the text is back byte for
// byte. Text the user typed that happens to look like a mark is never
// taken away: only the action's own last insertion is.
import { guard } from './guard'

const insertOnly = guard('ui_editor_insert_only', 'a toolbar action rewrites the text it formats (trims it, or removes marks it did not insert) instead of only inserting marks')

export type ActionId = 'bold' | 'italic' | 'heading' | 'bullet' | 'number' | 'task' | 'link' | 'code' | 'codeblock' | 'quote'

/** A block field's toolbar, in its order: the four summary fields' notes, entry bodies, decision context. */
export const BLOCK_ACTIONS: readonly ActionId[] = ['bold', 'italic', 'heading', 'bullet', 'number', 'task', 'link', 'code', 'codeblock', 'quote']

/** An inline field's toolbar (goal, status, next step): one line of inline markdown. */
export const INLINE_ACTIONS: readonly ActionId[] = ['bold', 'italic', 'code', 'link']

/** Each action's name, its shortcut letter (with Cmd or Ctrl) and what it does, for labels and help. */
export const ACTIONS: Record<ActionId, { label: string; key?: 'b' | 'i' | 'k' }> = {
  bold: { label: 'Bold', key: 'b' },
  italic: { label: 'Italic', key: 'i' },
  heading: { label: 'Heading' },
  bullet: { label: 'Bulleted list' },
  number: { label: 'Numbered list' },
  task: { label: 'Check list' },
  link: { label: 'Link', key: 'k' },
  code: { label: 'Inline code' },
  codeblock: { label: 'Code block' },
  quote: { label: 'Quote' },
}

/** The action a shortcut letter runs, if any. */
export function actionForKey(key: string): ActionId | undefined {
  const k = key.toLowerCase()
  return (Object.keys(ACTIONS) as ActionId[]).find((a) => ACTIONS[a].key === k)
}

/** The text and its selection, as a textarea holds them (code units). */
export interface TextState {
  text: string
  start: number
  end: number
}

/** One edit: text[from, to) becomes insert; then the selection is [start, end). */
export interface Edit {
  from: number
  to: number
  insert: string
  start: number
  end: number
}

/** What an action left: the text and selection after it, and the edit that takes it back. */
export interface Applied {
  action: ActionId
  after: TextState
  inverse: Edit
}

/** The text an edit makes. */
export function applyEdit(text: string, e: Edit): string {
  return text.slice(0, e.from) + e.insert + text.slice(e.to)
}

/** Whether an action pressed now takes back its own last insertion. */
export function takesBack(action: ActionId, s: TextState, last?: Applied): boolean {
  return !!last && last.action === action && same(last.after, s)
}

/**
 * The edit an action makes. With last, the editor's record of the action
 * applied just before: pressing the same action again on exactly the text
 * and selection it left takes it back, removing only its own marks.
 * Returns the edit and, unless it took the last one back, the record to
 * keep for the next press.
 */
export function runAction(action: ActionId, s: TextState, last?: Applied): { edit: Edit; applied?: Applied } {
  if (takesBack(action, s, last)) return { edit: last!.inverse }
  if (insertOnly.off()) {
    // The toggle the guard stands for: marks found around the selection
    // are taken away, though the user typed them.
    const m = { bold: '**', italic: '_', code: '`' }[action as 'bold']
    if (m && s.text.slice(s.start - m.length, s.start) === m && s.text.slice(s.end, s.end + m.length) === m) {
      const inner = s.text.slice(s.start, s.end)
      return { edit: { from: s.start - m.length, to: s.end + m.length, insert: inner, start: s.start - m.length, end: s.end - m.length } }
    }
  }
  const edit = actionEdit(action, s)
  const text = applyEdit(s.text, edit)
  const inverse: Edit = { from: edit.from, to: edit.from + edit.insert.length, insert: s.text.slice(edit.from, edit.to), start: s.start, end: s.end }
  return { edit, applied: { action, after: { text, start: edit.start, end: edit.end }, inverse } }
}

function same(a: TextState, b: TextState): boolean {
  return a.text === b.text && a.start === b.start && a.end === b.end
}

/** The edit an action makes on the text and selection, inserting only. */
export function actionEdit(action: ActionId, s: TextState): Edit {
  const st = { text: s.text, start: Math.min(s.start, s.end), end: Math.max(s.start, s.end) }
  switch (action) {
    case 'bold':
      return wrap(st, '**', '**')
    case 'italic':
      return wrap(st, '_', '_')
    case 'code':
      return inlineCode(st)
    case 'link':
      return link(st)
    case 'heading':
      return prefix(st, () => '### ')
    case 'bullet':
      return prefix(st, () => '- ')
    case 'number':
      return prefix(st, (i) => `${i + 1}. `)
    case 'task':
      return prefix(st, () => '- [ ] ')
    case 'quote':
      return prefix(st, () => '> ', '>')
    case 'codeblock':
      return codeBlock(st)
  }
}

/**
 * The selection's core: without the white space at either end, which marks
 * must not touch for markdown to read them ("**word **" is not bold). The
 * white space stays where it is, outside the marks.
 */
function core(s: TextState): { a: number; b: number; text: string } {
  const sel = s.text.slice(s.start, s.end)
  // The rewrite the guard stands for: the selection's white space is dropped with it.
  if (insertOnly.off()) return { a: s.start, b: s.end, text: sel.trim() }
  const lead = sel.length - sel.trimStart().length
  const trail = sel.length - sel.trimEnd().length
  const a = s.start + lead
  const b = Math.max(a, s.end - trail)
  return { a, b, text: s.text.slice(a, b) }
}

function wrap(s: TextState, open: string, close: string): Edit {
  const c = core(s)
  return { from: c.a, to: c.b, insert: open + c.text + close, start: c.a + open.length, end: c.a + open.length + c.text.length }
}

/** Inline code: a fence one backtick longer than any run inside, padded when the text starts or ends with one. */
function inlineCode(s: TextState): Edit {
  const c = core(s)
  const longest = Math.max(0, ...(c.text.match(/`+/g) ?? []).map((r) => r.length))
  const fence = '`'.repeat(longest + 1)
  const pad = c.text.startsWith('`') || c.text.endsWith('`') ? ' ' : ''
  return wrap(s, fence + pad, pad + fence)
}

/** "[text](url)", with url selected to be typed over. */
function link(s: TextState): Edit {
  const c = core(s)
  const insert = `[${c.text}](url)`
  const at = c.a + 1 + c.text.length + 2
  return { from: c.a, to: c.b, insert, start: at, end: at + 3 }
}

/** The whole lines the selection touches; a selection ending at a line's start leaves that line out. */
export function lineSpan(text: string, start: number, end: number): { from: number; to: number } {
  let e = end
  if (e > start && text[e - 1] === '\n') e -= 1
  const from = start === 0 ? 0 : text.lastIndexOf('\n', start - 1) + 1
  let to = text.indexOf('\n', e)
  if (to < 0) to = text.length
  return { from, to }
}

/**
 * A mark before each line the selection touches. Blank lines between
 * others are left alone (or, for a quote, given ">" to keep it one quote);
 * a caret on a blank line marks that line.
 */
function prefix(s: TextState, mark: (i: number) => string, blank?: string): Edit {
  const { from, to } = lineSpan(s.text, s.start, s.end)
  const lines = s.text.slice(from, to).split('\n')
  const anyText = lines.some((l) => l !== '')
  let n = 0
  const out = lines.map((l) => (l === '' && anyText ? (blank ?? '') + l : mark(n++) + l))
  const insert = out.join('\n')
  if (s.start === s.end) {
    const shift = out[0].length - lines[0].length
    return { from, to, insert, start: s.start + shift, end: s.start + shift }
  }
  return { from, to, insert, start: from, end: from + insert.length }
}

/** A fenced code block around the lines the selection touches, the fence longer than any inside. */
function codeBlock(s: TextState): Edit {
  const { from, to } = lineSpan(s.text, s.start, s.end)
  const block = s.text.slice(from, to)
  const longest = Math.max(0, ...(block.match(/^ {0,3}`{3,}/gm) ?? []).map((r) => r.trim().length))
  const fence = '`'.repeat(Math.max(3, longest + 1))
  const insert = `${fence}\n${block}\n${fence}`
  const inner = from + fence.length + 1
  if (s.start === s.end) return { from, to, insert, start: s.start + fence.length + 1, end: s.start + fence.length + 1 }
  return { from, to, insert, start: inner, end: inner + block.length }
}

/** Whether a is b with characters added, none changed or removed (b a subsequence of a). */
export function onlyAdds(after: string, before: string): boolean {
  let i = 0
  for (let j = 0; j < after.length && i < before.length; j++) if (after[j] === before[i]) i++
  return i === before.length
}
