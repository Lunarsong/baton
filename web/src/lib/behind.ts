// R106's Not moved mark in words (R170). The ticket's notice, the Check row
// and the board's one Not moved line (lib/notMoved.ts) say it whole. The
// API's name stays behind_flag; its codes are the eight below, every code
// the server declares (internal/api/testdata/behind_codes.json). Slice 3's
// two say what the server's digest says: the reason, then how it clears.

export type BehindCode =
  | 'working_unmoved'
  | 'items_settled_unmoved'
  | 'handoff_unmoved'
  | 'claimed_unmoved'
  | 'items_untouched'
  | 'working_unheld'
  | 'done_unmoved'
  | 'approved_unmoved'

interface Words {
  /** In full: "handed off but not moved". */
  full: string
  /** What the agent did, for a Check row: "handed it off but did not move it". */
  did: string
  /** The same, naming the ticket, for a Check row's title (needs-3.html): "handed PA-18 off but did not move it"; working_unmoved's names the state when given (R381). */
  didOn: (key: string, state?: string) => string
  /** How it clears, on the ticket. */
  clears: string
}

const WORDS: Record<BehindCode, Words> = {
  // Work by the agent that holds or took the claim since the ticket entered
  // its state (R381), said plainly: "plan-1 worked on PA-2 but hasn't moved
  // it out of Backlog".
  working_unmoved: {
    full: "an agent worked on this but hasn't moved it",
    did: "worked on it but hasn't moved it",
    didOn: (k, state) => (state ? `worked on ${k} but hasn't moved it out of ${state}` : `worked on ${k} but hasn't moved it`),
    clears: 'Move it on once the work has started. It clears when the ticket moves.',
  },
  items_settled_unmoved: {
    full: 'items settled but not moved',
    did: 'settled its items but did not move it',
    didOn: (k) => `settled its items on ${k} but did not move it`,
    clears: 'Move it on, or reopen an item if work is left. It clears when the ticket moves.',
  },
  // Handed off a day ago and nobody took it, in the one wording the board's
  // list, the ticket's notice, the Check row and the digest share (R389);
  // the card reads "handed off · waiting" until someone takes it (R384,
  // R388).
  handoff_unmoved: {
    full: 'handed off a day ago and nobody picked it up',
    did: 'handed it off a day ago and nobody picked it up',
    didOn: (k) => `handed ${k} off a day ago and nobody picked it up`,
    clears: 'Pick it up, or ask a person who should. It clears when someone claims it or the ticket moves.',
  },
  claimed_unmoved: {
    full: 'claimed, unmoved',
    did: 'holds it but has not moved it',
    didOn: (k) => `holds ${k} but has not moved it`,
    clears: 'Move it, or release it. It clears when the ticket moves into work or its claim ends.',
  },
  items_untouched: {
    full: 'items untouched',
    did: 'has not touched its items',
    didOn: (k) => `has not touched its items on ${k}`,
    clears: 'Settle them, or release it. It clears when the holder touches an item or its claim ends.',
  },
  // The flow checks (BAT-D50 B): work on a ticket with no claim, the
  // agent's own to fix; and a note saying the work is done on a ticket not
  // yet in review, which Baton never moves on words alone.
  working_unheld: {
    full: "worked on without a claim",
    did: "worked on it without claiming it",
    didOn: (k, state) => (state ? `worked on ${k} without claiming it; it's still in ${state}` : `worked on ${k} without claiming it`),
    clears: 'Claim it if the work is under way. It clears when its agent claims it or the ticket moves.',
  },
  done_unmoved: {
    full: "said it's done, but not moved",
    did: "said it's done, but did not move it",
    didOn: (k, state) => (state ? `said ${k} is done, but it's still in ${state}` : `said ${k} is done, but did not move it`),
    clears: 'Move it to review if it is done, or tell the agent what is left. It clears when the ticket moves.',
  },
  // Approved over an hour ago, and its agent may close it but has not
  // (BAT-269).
  approved_unmoved: {
    full: 'approved, not closed',
    did: 'has not closed it since it was approved',
    didOn: (k) => `has not closed ${k} since it was approved`,
    clears: 'Close it, or send it back if work is left. It clears when the ticket moves.',
  },
}

/** approved_unmoved on a ticket with n items still to do (BAT-187): they come before the close. */
const approvedToDo = (n: number): Words => ({
  full: `approved, ${n} to do`,
  did: `still has ${n} to do on it since it was approved`,
  didOn: (k) => `still has ${n} to do on ${k} since it was approved`,
  clears: 'Once that is done, close it. It clears when the ticket moves.',
})

/** A Not moved reason in words, with an approved ticket's items still to do; a code not listed reads by its name. */
export function behindWords(code: string | undefined, toDo = 0): Words {
  if (code === 'approved_unmoved' && toDo > 0) return approvedToDo(toDo)
  const w = code ? WORDS[code as BehindCode] : undefined
  if (w) return w
  const c = code || 'not moved'
  return { full: c, did: `left it Not moved (${c})`, didOn: (k) => `left ${k} Not moved (${c})`, clears: 'It clears when the ticket moves.' }
}

/**
 * A Not moved reason naming who made its newest change (R386), as the
 * ticket's notice and the card's hover say it: "plan-1 worked on this but
 * hasn't moved it out of Backlog" (the state when given), "impl-1 handed it
 * off but did not move it"; without a handle, its full words.
 */
export function behindSaid(code: string | undefined, by?: string, state?: string, toDo = 0): string {
  const w = behindWords(code, toDo)
  if (!by) return w.full
  if (code === 'working_unmoved') return `${by} worked on this but hasn't moved it${state ? ` out of ${state}` : ''}`
  return `${by} ${w.did}`
}

