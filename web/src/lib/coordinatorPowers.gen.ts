// The coordinator powers, in the Coordinators card's order: each key, its
// group, its default and the words that follow "may now". Generated from
// workflow.CoordinatorPowers (internal/workflow/powers.go); its test
// TestCoordinatorPowersWeb pins this file, and with BATON_WRITE_WEB=1
// writes it again. Do not edit it by hand.
export const COORDINATOR_POWERS = [
  { key: 'close', group: 'Moves kept for people', on: true, words: 'close work' },
  { key: 'review_moves', group: 'Moves kept for people', on: true, words: 'approve and send back' },
  { key: 'reopen', group: 'Moves kept for people', on: true, words: 'reopen and restore' },
  { key: 'other_moves', group: 'Moves kept for people', on: true, words: 'make other people-only moves' },
  { key: 'decisions', group: 'Answering', on: true, words: 'answer decisions' },
  { key: 'questions', group: 'Answering', on: true, words: 'answer questions' },
  { key: 'proposals', group: 'Answering', on: true, words: 'approve proposals' },
  { key: 'pass_wip', group: 'Passing guards', on: true, words: 'pass a full column' },
  { key: 'pass_waits', group: 'Passing guards', on: true, words: 'pass open waits' },
  { key: 'pass_review', group: 'Passing guards', on: true, words: 'pass review by someone else' },
  { key: 'cancel_wait', group: 'Unblocking', on: false, words: 'cancel a wait' },
  { key: 'close_external', group: 'Unblocking', on: false, words: 'close an external wait' },
  { key: 'break_claim', group: 'Unblocking', on: false, words: 'break a claim' },
  { key: 'pass_roles', group: 'Role gates', on: false, words: 'pass role gates' },
  { key: 'own_work', group: 'Own work', on: true, words: 'approve their own work' },
] as const

/** A coordinator power's key, as the config's coordinators.powers keys it. */
export type PowerKey = (typeof COORDINATOR_POWERS)[number]['key']

/** A group of the card's switches. */
export type PowerGroup = (typeof COORDINATOR_POWERS)[number]['group']
