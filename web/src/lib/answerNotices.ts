// What a kept change's answer warns of that no page shows, in one place: the
// page that makes the change and the one that approves an agent's proposal of
// it say the same words (BAT-294).
import { noteFocusFull } from './arcActions'
import { noteUnknownMentions } from './mentions'
import { noteWaitLoops } from './waitLoops'

/** Shows each notice of a change's answer in a toast of its own, quietly, beside its news: every send of a move, or of a proposal's approval, routes its answer here. */
export function noteAnswer(show: (text: string, tone: 'info', stays?: () => boolean) => void, answer: unknown): void {
  noteUnknownMentions(show, answer)
  // An arc reopened with the focus full is kept, not placed: the words say to place it by hand.
  noteFocusFull(show, answer)
  noteWaitLoops(show, answer)
}

/** The same notices as text, for a card that says what became of its own send. */
export function answerNotices(answer: unknown): string[] {
  const said: string[] = []
  noteAnswer((text) => void said.push(text), answer)
  return said
}
