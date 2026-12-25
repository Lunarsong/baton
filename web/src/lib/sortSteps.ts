// The ask that puts a project's tickets on the steps of its plan (BAT-182,
// BAT-D125): one press asks the agent that wrote the plan, with a question
// marked sort_steps. Here are the question's words, which an agent that
// never saw the page can do the whole job from; the tickets and steps read
// again from them; and the line the project's page says, from the ask, its
// answer and where the tickets are now.
import { guard } from './guard'
import { plainText } from './markdown'

/** The most tickets an ask names; past them it says how to list the rest. */
export const ASK_TICKETS_MAX = 200
/** An entry's body holds 16,384 bytes; the ask keeps under it by cutting the steps' words, never an id. */
const ASK_BYTES = 16_000
/** The most characters of an answer the line gives; past them it links to the whole. */
export const ANSWER_CHARS = 400
/** How long the answer's line stands alone once every ticket is on a step. */
export const ALONE_MS = 24 * 60 * 60_000

const countGuard = guard('ui_sort_count', 'the project’s page says the agent put on steps every ticket it was asked about, wherever they are, or credits it with a ticket moved after its answer')
const nobodyGuard = guard('ui_sort_nobody', 'the project’s page offers to ask a person, or an agent with no live connection, to sort its tickets, so the press asks nobody')
const againGuard = guard('ui_sort_again', 'the project’s page offers the ask again right after its answer, with no ticket or step the agent was not asked about')

export interface AskStep {
  id: string
  /** Its number in the plan. */
  n: number
  text: string
}

/** The question's words: the tickets, the open steps, how to move one, what a refusal needs, and what to answer. tag is this ask's own, so the hand-off it asks for is a new one each time. */
export function askText({ ws, arc, tickets, steps, tag }: { ws: string; arc: string; tickets: readonly string[]; steps: readonly AskStep[]; tag: string }): string {
  const named = tickets.slice(0, ASK_TICKETS_MAX)
  const more = tickets.length - named.length
  const list = `baton call ticket.list ws=${ws} arc=${arc} limit=200`
  const one = tickets.length === 1
  const text = (chars: number) =>
    [
      // A row of baton needs keeps the start alone: what is asked, then the read that gives the rest.
      `Put the ${one ? 'ticket' : `${tickets.length} tickets`} of ${arc} that ${one ? 'is' : 'are'} on no step where ${one ? 'it belongs' : 'they belong'}. Read how with \`baton call entry.get key=${arc} id=ID\`: ID is the target in the command that answers this question. Move ${one ? 'it' : 'each'} onto the step of the plan it belongs to, then answer with what fits no step, and why.`,
      `Tickets on no step${more > 0 ? `, the first ${named.length} of ${tickets.length}` : ''}: ${named.join(', ')}`,
      ...(more > 0 ? [`The other ${more} are the rows with no item that \`${list}\` gives. Sort them too.`] : []),
      'Open steps of the plan, each by its number, its id and its words:',
      ['```', ...steps.map((s) => `${s.n}  ${s.id}  ${cut(s.text.replace(/\s+/g, ' ').trim(), chars)}`), '```'].join('\n'),
      [
        `1. Read what each is about. \`${list}\` gives each ticket’s title and version; when it gives a next_cursor, send that as cursor for the rest. \`baton call ticket.get key=${named[0]}\` gives one ticket’s goal, and \`baton call item.list key=${arc}\` each step’s Done when.`,
        `2. Move one ticket at a time, with its version and the step’s id: \`baton call ticket.update key=${named[0]} --body '{"expected_version":VERSION,"fields":{"from_item":"STEP ID"}}'\`. Send from_item alone: then the ticket needs no claim of yours, finished or not.`,
        `3. A refusal says what the move needs. On version_conflict, send it again with the version it names. A ticket someone holds, or that is being worked on, moves only while you hold ${arc}: claim it with \`baton call claim.take key=${arc} --body '{}'\`, move those tickets, then give it back with \`baton call handoff.write key=${arc} --body '{"stopped_at":"Sorted its tickets onto its plan’s steps.","release":true,"idempotency_key":"${arc}:sorted:${tag}"}'\`. If another agent holds ${arc}, leave them where they are and name them in your answer.`,
        `4. Leave a ticket that fits no step where it is; make no step for it. Then answer this question, with the command \`baton needs\` gives for it: the tickets that fit no step, and why each does not. If each is on a step, say so.`,
      ].join('\n'),
    ].join('\n\n')
  let out = ''
  for (const chars of [200, 120, 80, 40, 20]) {
    out = text(chars)
    if (new TextEncoder().encode(out).length <= ASK_BYTES) break
  }
  return out
}

/** s within n characters, its end marked where it was cut. */
function cut(s: string, n: number): string {
  const r = Array.from(s)
  return r.length <= n ? s : `${r.slice(0, n - 1).join('').trimEnd()}…`
}

/** The tickets and the open steps an ask names, read from its words as askText writes them; none from other words. */
export function askNames(body: string): { tickets: string[]; steps: string[] } {
  const line = /^Tickets on no step[^:\n]*: (.+)$/m.exec(body)?.[1] ?? ''
  return { tickets: line.split(', ').filter((k) => /^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]*$/.test(k)), steps: [...body.matchAll(/^\d+ {2}(i_[0-9A-Z]{26})(?: |$)/gm)].map((m) => m[1]!) }
}

/** The project's ask that stands or was answered last, as its page reads it. */
export interface SortAsk {
  id: string
  /** The agent asked, by handle. */
  to: string
  at: number
  tickets: string[]
  steps: string[]
  /** Who answered, when and in what words; no words when someone marked it answered without an answer. */
  answer?: { entry?: string; by: string; at: number; words?: string }
}

/** Who can be asked: the agent that wrote the plan, and whether it has a live connection; no handle when a person wrote it, or no one is known to have. */
export interface SortPlanner {
  handle?: string
  live: boolean
}

/** One sentence of the line: what is in bold, then the rest. */
export interface Said {
  lead: string
  rest: string
  /** The answer's entry, linked where its words were cut. */
  whole?: string
}

export interface SortLine {
  /** What was asked, or what came of it. */
  said?: Said
  /** What is still on no step, and whom the button asks. */
  offer?: Said & { ask?: string }
}

/** "just now", "1 minute ago", "3 hours ago", "2 days ago". */
export function agoWords(at: number, now: number): string {
  const min = Math.floor(Math.max(0, now - at) / 60_000)
  const of = (n: number, unit: string) => `${n} ${unit}${n === 1 ? '' : 's'} ago`
  if (min < 1) return 'just now'
  if (min < 60) return of(min, 'minute')
  return min < 24 * 60 ? of(Math.floor(min / 60), 'hour') : of(Math.floor(min / (24 * 60)), 'day')
}

/** Whether the ask is offered: a ticket is on no step, a step is open, no ask stands, and one of the two is new since the last. */
export function offersAsk({ none, openSteps, ask }: { none: readonly string[]; openSteps: readonly string[]; ask: SortAsk | undefined }): boolean {
  if (!none.length || !openSteps.length || (ask && !ask.answer)) return false
  return !ask || againGuard.off() || none.some((k) => !ask.tickets.includes(k)) || openSteps.some((id) => !ask.steps.includes(id))
}

/**
 * The line over the tickets that are on no step: what was asked and what came
 * of it, then what is left to ask. children are the project's tickets, each
 * with whether it is on a live step and when it last changed; none those on
 * no step; planner undefined while it is not read yet.
 */
export function sortLine(o: { children: readonly { key: string; onStep: boolean; changedAt?: number }[]; none: readonly string[]; openSteps: readonly string[]; ask: SortAsk | undefined; planner: SortPlanner | undefined; now: number }): SortLine {
  const { ask, none, planner, now } = o
  const out: SortLine = {}
  if (ask && (!ask.answer || none.length || now - ask.answer.at < ALONE_MS)) out.said = saidOf(ask, o.children, now)
  if (planner && offersAsk(o)) {
    const one = none.length === 1
    const lead = `${none.length} ticket${one ? ' is' : 's are'} on no step.`
    if (planner.handle && (planner.live || nobodyGuard.off())) out.offer = { lead, rest: `${planner.handle} wrote the plan and can put ${one ? 'it' : 'each'} where it belongs.`, ask: planner.handle }
    else {
      const own = `${one ? 'put it' : 'put each'} on its step from the ticket’s own page.`
      out.offer = { lead, rest: planner.handle ? `${planner.handle} wrote the plan and cannot be asked just now: ${own}` : own[0]!.toUpperCase() + own.slice(1) }
    }
  }
  return out
}

/** What was asked, how it stands, and once it is answered what came of it: counted from where the tickets asked about are now. */
function saidOf(ask: SortAsk, children: readonly { key: string; onStep: boolean; changedAt?: number }[], now: number): Said {
  const by = new Map(children.map((c) => [c.key, c]))
  // One that left the project is in neither number.
  const asked = ask.tickets.flatMap((k) => by.get(k) ?? [])
  const all = countGuard.off()
  const on = all ? asked : asked.filter((c) => c.onStep)
  const n = asked.length
  const a = ask.answer
  if (!a) {
    const what = n === 0 ? 'the tickets that are on no step' : n === 1 ? asked[0]!.key : `${n} tickets`
    return { lead: `${ask.to} was asked to put ${what} on ${n === 1 ? 'a step' : 'steps'}`, rest: `, ${agoWords(ask.at, now)}.${n > 1 && on.length ? ` ${on.length} ${on.length === 1 ? 'is on one' : 'are on steps'} so far.` : ''}` }
  }
  const ago = agoWords(a.at, now)
  const whole = a.words === undefined ? undefined : plainText(a.words).trim()
  const short = whole === undefined ? undefined : cut(whole, ANSWER_CHARS)
  const said = short ? `: “${short}”` : '.'
  const link = short !== whole ? a.entry : undefined
  // The count is the agent's doing only while none of them changed since it answered: a person may have moved the rest by hand.
  if (n > 0 && a.words !== undefined && a.by === ask.to && (all || !on.some((c) => (c.changedAt ?? 0) > a.at))) {
    const lead = n === 1 ? (on.length ? `${a.by} put ${asked[0]!.key} on a step` : `${a.by} left ${asked[0]!.key} on no step`) : `${a.by} put ${on.length === n ? `all ${n} on steps` : on.length ? `${on.length} of ${n} on steps` : `none of ${n} on a step`}`
    return { lead, rest: `, ${ago}${said}`, whole: link }
  }
  const answered = a.words === undefined ? `${a.by} marked the question answered ${ago}.` : `${a.by} answered ${ago}${said}`
  if (n === 0) return { lead: `${a.by} ${a.words === undefined ? 'marked the question answered' : 'answered'}`, rest: `, ${ago}${a.words === undefined ? '.' : said}`, whole: link }
  const lead = n === 1 ? `${asked[0]!.key} is on ${on.length ? 'a' : 'no'} step.` : on.length === n ? `All ${n} are on steps.` : on.length ? `${on.length} of ${n} ${on.length === 1 ? 'is on a step' : 'are on steps'}.` : `None of ${n} is on a step.`
  return { lead, rest: ` ${answered}`, whole: link }
}
