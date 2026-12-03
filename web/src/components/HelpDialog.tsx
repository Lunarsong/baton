import { Link } from 'react-router'
import { keyMap } from '../lib/keys'
import { useSingleKeys } from '../lib/shortcuts'
import { Dialog } from '../ui/Dialog'
import { Shortcut } from '../ui/Shortcut'
import s from './HelpDialog.module.css'

/** A key that works while single-key shortcuts are off: Esc, Tab, Enter, or a chord with Cmd or Ctrl. */
export function worksWithSingleKeysOff(keys: string[]): boolean {
  return keys.every((k) => k === 'Esc' || k === 'Tab' || k === 'Enter' || k.startsWith('Mod+'))
}

/** Where focus goes back to: the help button the person can see, else Menu, which opened it below 1,100 pixels. */
function helpButton(): HTMLElement | null {
  const shown = [...document.querySelectorAll<HTMLElement>('[data-help-button]')].find((el) => el.getClientRects().length > 0)
  return shown ?? document.querySelector<HTMLElement>('[aria-controls="appbar-nav"]')
}

/**
 * The shortcuts help (the blend's .help-group and .help-list): each key and
 * what it does, by where it works. With the account's single-key shortcuts
 * off, its first line says so and names where to turn them on, and it
 * lists only the keys that still work. Without a workspace to file in, it
 * offers neither New ticket's c nor Ask's q (R286).
 */
export function HelpDialog({ onClose, canStart = true }: { onClose: () => void; canStart?: boolean }) {
  const singleKeys = useSingleKeys()
  const keys = keyMap.filter((k) => (singleKeys || worksWithSingleKeysOff(k.keys)) && (canStart || !(k.where === 'Anywhere' && (k.keys[0] === 'c' || k.keys[0] === 'q'))))
  const groups = [...new Set(keys.map((k) => k.where))]
  return (
    // Opened by ? or the help button, it goes back to that button, or to
    // Menu where the bar is folded (round 3, R3-12).
    <Dialog title="Keyboard shortcuts" onClose={onClose} returnFocus={helpButton}>
      {singleKeys ? (
        <p className={s.note}>Shortcuts are off while a text field has focus.</p>
      ) : (
        <p className={s.note} data-testid="shortcuts-off-note">
          Single-key shortcuts are off. Turn them on in{' '}
          <Link to="/me#keyboard" onClick={onClose}>
            Your account
          </Link>
          .
        </p>
      )}
      {groups.map((g) => (
        <section key={g} className={s.group}>
          <h3 className={s.groupTitle}>{g}</h3>
          <dl className={s.list}>
            {keys
              .filter((k) => k.where === g)
              .map((k) => (
                <div key={k.keys.join('+') + k.action} className={s.row}>
                  <dt>
                    <Shortcut keys={k.keys} />
                  </dt>
                  <dd>{k.action}</dd>
                </div>
              ))}
          </dl>
        </section>
      ))}
    </Dialog>
  )
}
