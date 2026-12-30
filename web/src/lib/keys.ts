// The key map (appendix C5, plan section 6): ? help, g n the Dashboard, g b board, j and k
// between cards, h and l between columns, Enter opens, m moves, c creates,
// / opens Search, as Cmd or Ctrl+K does (searchChord), Esc closes. On a ticket (slice 2a plan, section 6): e edits the summary,
// a adds an entry, j and k move between entries, x expands one, r replies
// to one, . opens an entry's menu. On a decision card (slice 2b
// plan, section 6; appendix C5): 1 to 6 choose an option, c Change…, o
// Other…, d Delegate…, Tab reaches the comment, Cmd or Ctrl+Enter sends
// (the card reads that itself, since modified keys are not shortcuts), u
// undoes, j and k move between cards; g d opens the Dashboard's Decisions. Shortcuts are
// suspended while a text field has focus.
import { guard } from './guard'

const suspendInFields = guard('ui_shortcuts_suspended', 'shortcuts fire while a text field has focus')
const enterNative = guard('ui_enter_native', 'Enter on a focused link or button opens the selected card or row instead of following the link or pressing the button')

export type Action =
  | 'help'
  | 'search'
  | 'needs'
  | 'board'
  | 'decide'
  | 'down'
  | 'up'
  | 'left'
  | 'right'
  | 'open'
  | 'move'
  | 'create'
  | 'ask'
  | 'edit'
  | 'add'
  | 'expand'
  | 'reply'
  | 'menu'
  | 'pick1'
  | 'pick2'
  | 'pick3'
  | 'pick4'
  | 'pick5'
  | 'pick6'
  | 'other'
  | 'delegate'
  | 'undo'

/** The option a pick action chooses: pick1 is the first. */
export function pickIndex(a: Action): number {
  const m = /^pick([1-6])$/.exec(a)
  return m ? Number(m[1]) - 1 : -1
}

/** The keys the help dialog lists, in order, by where they work. */
export const keyMap: { keys: string[]; action: string; where: 'Anywhere' | 'On the board' | 'On a ticket' | 'On a decision card' }[] = [
  { keys: ['?'], action: 'Show this help', where: 'Anywhere' },
  { keys: ['/'], action: 'Search: find a ticket by a word in it', where: 'Anywhere' },
  { keys: ['Mod+K'], action: 'Search, from a text field too; where it makes a link, press it twice', where: 'Anywhere' },
  { keys: ['g', 'n'], action: 'Go to the Dashboard: everything waiting on you', where: 'Anywhere' },
  { keys: ['g', 'b'], action: 'Go to the board', where: 'Anywhere' },
  { keys: ['g', 'd'], action: 'Go to the Dashboard’s Decisions: every decision waiting on you, and those decided', where: 'Anywhere' },
  { keys: ['c'], action: 'Create a ticket', where: 'Anywhere' },
  { keys: ['q'], action: 'Ask a question: on this ticket, another, or a new question ticket', where: 'Anywhere' },
  { keys: ['Esc'], action: 'Close a dialog', where: 'Anywhere' },
  { keys: ['j'], action: 'Next card in the column', where: 'On the board' },
  { keys: ['k'], action: 'Previous card in the column', where: 'On the board' },
  { keys: ['h'], action: 'Column to the left', where: 'On the board' },
  { keys: ['l'], action: 'Column to the right', where: 'On the board' },
  { keys: ['Enter'], action: 'Open the card in place, over the board', where: 'On the board' },
  { keys: ['m'], action: 'Move the card: pick a target state', where: 'On the board' },
  { keys: ['e'], action: 'Edit the summary', where: 'On a ticket' },
  { keys: ['a'], action: 'Add an entry', where: 'On a ticket' },
  { keys: ['j'], action: 'Next entry', where: 'On a ticket' },
  { keys: ['k'], action: 'Previous entry', where: 'On a ticket' },
  { keys: ['x'], action: 'Expand or collapse the entry', where: 'On a ticket' },
  { keys: ['r'], action: 'Reply to the entry', where: 'On a ticket' },
  { keys: ['.'], action: "Open the entry's menu", where: 'On a ticket' },
  { keys: ['m'], action: 'Move the ticket', where: 'On a ticket' },
  { keys: ['Mod+Enter'], action: 'Save the summary or the entry', where: 'On a ticket' },
  { keys: ['1', '…', '6'], action: 'Choose an option', where: 'On a decision card' },
  { keys: ['c'], action: 'Change…: the chosen option, changed in your words (not when you weigh in)', where: 'On a decision card' },
  { keys: ['o'], action: 'Other…: an answer, or a weigh-in, in your own words, none of the options', where: 'On a decision card' },
  { keys: ['d'], action: 'Delegate…: hand the choice to an agent, a person or a role (not when you weigh in)', where: 'On a decision card' },
  { keys: ['Tab'], action: 'Reach the comment box', where: 'On a decision card' },
  { keys: ['Mod+Enter'], action: 'Send, with 10 seconds to undo; again while it counts down, send at once', where: 'On a decision card' },
  { keys: ['u'], action: 'Undo the send', where: 'On a decision card' },
  { keys: ['j'], action: 'Next card', where: 'On a decision card' },
  { keys: ['k'], action: 'Previous card', where: 'On a decision card' },
]

interface TargetLike {
  tagName?: string
  type?: string
  isContentEditable?: boolean
  getAttribute?: (name: string) => string | null
}

const nonText = new Set(['button', 'checkbox', 'radio', 'submit', 'reset', 'range', 'color', 'file', 'image'])

/** Whether focus is in a field that takes typed text. */
export function isTypingTarget(t: TargetLike | null | undefined): boolean {
  if (!t) return false
  if (t.isContentEditable) return true
  const tag = (t.tagName ?? '').toLowerCase()
  if (tag === 'textarea' || tag === 'select') return true
  if (tag === 'input') return !nonText.has((t.type ?? 'text').toLowerCase())
  return false
}

/** Roles whose element Enter activates by itself, as it does a link or a button. */
const activatedRoles = new Set(['button', 'link', 'tab', 'menuitem', 'option', 'checkbox', 'radio', 'switch'])

/**
 * Whether Enter on t already does something of its own: follows a link,
 * presses a button, opens a disclosure, ticks a box. Enter is then the
 * element's, never a shortcut (WCAG 2.1.1): the skip link and the app bar
 * work from the board and Decide as from any page.
 */
export function enterActivates(t: TargetLike | null | undefined): boolean {
  if (!t) return false
  const tag = (t.tagName ?? '').toLowerCase()
  if (tag === 'button' || tag === 'summary' || tag === 'input') return true
  if (tag === 'a' && t.getAttribute?.('href') != null) return true
  const role = t.getAttribute?.('role')
  return !!role && activatedRoles.has(role)
}

export interface KeyLike {
  key: string
  ctrlKey?: boolean
  metaKey?: boolean
  altKey?: boolean
  target?: TargetLike | null
}

/**
 * Reads keys one at a time and returns the action each completes. "g" waits
 * up to 1.5 s for its second key.
 */
export class KeyReader {
  private prefix = ''
  private at = 0

  read(e: KeyLike, now: number): Action | null {
    if (e.ctrlKey || e.metaKey || e.altKey) return null
    if (!suspendInFields.off() && isTypingTarget(e.target)) return null
    if (this.prefix === 'g' && now - this.at < 1500) {
      this.prefix = ''
      return e.key === 'n' ? 'needs' : e.key === 'b' ? 'board' : e.key === 'd' ? 'decide' : null
    }
    this.prefix = ''
    switch (e.key) {
      case '?':
        return 'help'
      case '/':
        return 'search'
      case 'g':
        this.prefix = 'g'
        this.at = now
        return null
      case 'j':
        return 'down'
      case 'k':
        return 'up'
      case 'h':
        return 'left'
      case 'l':
        return 'right'
      case 'Enter':
        // Enter opens the selected card or row only from the page itself
        // (body, main, the board); a focused link or button keeps its own.
        if (!enterNative.off() && enterActivates(e.target)) return null
        return 'open'
      case 'm':
        return 'move'
      case 'c':
        return 'create'
      case 'q':
        return 'ask'
      case 'e':
        return 'edit'
      case 'a':
        return 'add'
      case 'x':
        return 'expand'
      case 'r':
        return 'reply'
      case '.':
        return 'menu'
      case '1':
      case '2':
      case '3':
      case '4':
      case '5':
      case '6':
        return `pick${e.key}` as Action
      case 'o':
        return 'other'
      case 'd':
        return 'delegate'
      case 'u':
        return 'undo'
      default:
        return null
    }
  }
}

/** A position on the board: a column, and a card's index in it. */
export interface Pos {
  col: number
  row: number
}

/**
 * Moves a position on a grid of columns (each a list of cards): j and k
 * within a column, h and l to the nearest column with cards, keeping the
 * row where it can. From no position, any move lands on the first card.
 */
export function step(grid: unknown[][], pos: Pos | null, a: 'down' | 'up' | 'left' | 'right'): Pos | null {
  const first = grid.findIndex((c) => c.length > 0)
  if (first < 0) return null
  if (!pos || !grid[pos.col] || grid[pos.col].length === 0) return { col: first, row: 0 }
  const col = grid[pos.col]
  const row = Math.min(pos.row, col.length - 1)
  switch (a) {
    case 'down':
      return { col: pos.col, row: Math.min(row + 1, col.length - 1) }
    case 'up':
      return { col: pos.col, row: Math.max(row - 1, 0) }
    case 'left':
    case 'right': {
      const d = a === 'left' ? -1 : 1
      for (let c = pos.col + d; c >= 0 && c < grid.length; c += d) {
        if (grid[c].length > 0) return { col: c, row: Math.min(row, grid[c].length - 1) }
      }
      return { col: pos.col, row }
    }
  }
}

/**
 * Whether a key press is Search's own: Cmd+K on a Mac, where Ctrl+K cuts a
 * text field's line, and Ctrl+K elsewhere. It is no single key, so it works
 * in a text field and while the account has single keys off.
 */
export function searchChord(e: Omit<KeyLike, 'target'> & { shiftKey?: boolean; code?: string }): boolean {
  const mac = saveModifier() === '⌘'
  if (e.altKey || e.shiftKey || !!e.metaKey !== mac || !!e.ctrlKey === mac) return false
  // On a layout of other letters, as a Cyrillic one, the key with K on it.
  return e.key.toLowerCase() === 'k' || (e.code === 'KeyK' && !/^[a-z]$/i.test(e.key))
}

/** The key held with Enter to save: Cmd on a Mac, else Ctrl. */
export function saveModifier(): string {
  const n = globalThis.navigator
  return n && /Mac|iPhone|iPad/.test(n.platform || n.userAgent) ? '⌘' : 'Ctrl'
}
