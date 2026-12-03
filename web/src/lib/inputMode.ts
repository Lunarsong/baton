// How the person is working right now (round 1, R1-05): :root carries
// data-input="keyboard" from the first key pressed and "pointer" from the
// first tap or click, so a keyboard cursor the page placed by itself (the
// board's first card, Decide's chosen row, the batch's card) is drawn only
// for someone using the keyboard. Visible focus for a keyboard user is
// unchanged: the first key shows it.

/** Starts following the input; returns the function that stops. */
export function installInputMode(target: Window = window): () => void {
  const root = target.document.documentElement
  const keyboard = (e: KeyboardEvent) => {
    // A modifier alone (Shift before a click) is not keyboard work.
    if (['Shift', 'Control', 'Alt', 'Meta'].includes(e.key)) return
    root.dataset.input = 'keyboard'
  }
  const pointer = () => {
    root.dataset.input = 'pointer'
  }
  target.addEventListener('keydown', keyboard, true)
  target.addEventListener('pointerdown', pointer, true)
  return () => {
    target.removeEventListener('keydown', keyboard, true)
    target.removeEventListener('pointerdown', pointer, true)
    delete root.dataset.input
  }
}
