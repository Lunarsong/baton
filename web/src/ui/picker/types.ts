// The grouped picker's contract (BAT-226): one control for choosing
// members and roles, with Automatic on top where the board may pick
// (BAT-225). Agents, People and Roles are its groups, each A to Z by
// handle; search spans every group, Enter takes the first match, and the
// arrow keys cross groups. It is a popover on a wide screen and a
// full-screen sheet on a phone.
import type { ReactNode } from 'react'
import type { components } from '../../api/schema'

/** assignee.suggest's pick and why, as ticket.create, a question and a ticket view carry it. */
export type AssignedView = components['schemas']['AssignedView']

/** assignee.suggest's reply: a pick and why, at as_of_seq. */
export type AssigneeSuggestOut = components['schemas']['AssigneeSuggestOut']

/** The value a picker sets: a member's handle, `role:<label>`, `any_human`, or Automatic. */
export type PickerValue = string

/** Automatic's value in a picker's selection: it matches no handle, role or any_human, so a member called auto is still a member (ticket.create sends `assign: auto`). */
export const AUTOMATIC = '@automatic' as const

/** One row of a group. */
export interface PickerOption {
  /** What the picker sets: a handle, or `role:<label>`. */
  value: PickerValue
  /** The row's name: a handle, a person's name, or a role's label. */
  label: string
  /** The row's second words: an agent's role ("implementer"), a person's handle, or who holds a role ("1 agent"). */
  detail?: string
  /** Shown and not choosable, with why (a member who cannot write, say). */
  disabledReason?: string
}

/** The picker's groups, in their order. */
export type PickerGroupKind = 'agents' | 'people' | 'roles' | 'values'

/** One group: its rows, A to Z by handle. */
export interface PickerGroup {
  kind: PickerGroupKind
  /** Its heading: "Agents", "People" or "Roles". */
  title: string
  options: PickerOption[]
}

/**
 * What the line under Automatic says: sure (a pick), unsure (no pick, the
 * reason in words), none (no agent fits), or pending (a suggestion is on
 * its way).
 */
export type AutomaticState = 'sure' | 'unsure' | 'none' | 'pending'

/** The Automatic slot, at New ticket's Assignees, the composer's Addressed to and the Ask dialog's To. */
export interface PickerAutomatic {
  /** The line under it, such as "Automatic: impl-2 · worked on 3 similar tickets". */
  line: string
  state: AutomaticState
}

/** An extra row after the groups, such as the board filter's "No one". */
export interface PickerExtra {
  value: PickerValue
  label: string
}

/** The grouped picker's props. */
export interface PickerProps {
  /** The control's label, such as "Assignees" or "To". */
  label: string
  groups: PickerGroup[]
  /** True for chips (several values); false for one value. */
  multi: boolean
  /** The chosen values; `AUTOMATIC` while Automatic is chosen. */
  value: PickerValue[]
  onChange: (value: PickerValue[]) => void
  /** Present where the board may pick: Automatic is the first row, chosen by default. */
  automatic?: PickerAutomatic
  extra?: PickerExtra
  /**
   * A row for the words typed, after the groups, where a value need not be
   * listed yet (a role no one holds, as `Use “auditor”`); undefined offers
   * none. Called only with words, trimmed; a row whose value a group lists is dropped.
   */
  offer?: (q: string) => PickerOption | undefined
  /** The viewer's own value: marked "you", never moved out of its group's order. */
  you?: PickerValue
  /** The search box's placeholder; "Search agents, people and roles" when absent. */
  placeholder?: string
  disabled?: boolean
  /** What the field says while nothing is chosen; "None" when absent. */
  empty?: string
  /** Words under the field, tied to its button for a screen reader; a line may bold a handle and link its keys. */
  hint?: ReactNode
  /** Why the choice is refused: under the field, and the button marked invalid. */
  error?: string
  /** The label is read by a screen reader and not shown, where a caption beside the field names it already. */
  hideLabel?: boolean
  /** Drawn as one button in a row of filters, "Label: value" (BAT-244). */
  bar?: boolean
  /** More ids that describe the button, beside its hint and error: a row's error, where the host shows one. */
  describedby?: string
}
