import { saveModifier } from '../lib/keys'
import s from './Shortcut.module.css'

/**
 * Keys as the help dialog and hints show them: a sequence ("g then b"),
 * each step a key or a chord. A chord is written "Mod+Enter" and drawn as
 * its caps side by side, as the blend draws "⌘ Enter", Mod as ⌘ on a Mac
 * and Ctrl elsewhere (round 1, R1-59), so one chord looks the same in the
 * help and in every editor.
 */
export function Shortcut({ keys }: { keys: string[] }) {
  return (
    <span className={s.keys}>
      {keys.map((k, i) => (
        <span key={i} className={s.key}>
          {i > 0 && <span className={s.then}>then</span>}
          <Chord chord={k} />
        </span>
      ))}
    </span>
  )
}

function Chord({ chord }: { chord: string }) {
  const parts = chord.length > 1 && chord.includes('+') ? chord.split('+') : [chord]
  return (
    <>
      {parts.map((p, j) => (
        <kbd key={j}>{p === 'Mod' ? saveModifier() : p}</kbd>
      ))}
    </>
  )
}
