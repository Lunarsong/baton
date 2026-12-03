// The composer's step after a refusal of local paths alone (R209, BAT-29;
// needed-paths.html, B's refusal and step): each refused path with the host
// it is on, the host chosen from the workspace's live connections' labels,
// and Mark and post, the one primary (R92). A home path says what its
// account name is stored as, and offers its portable form, a suggestion
// only: a secondary button that says what it writes, "Write %USERPROFILE%\…
// instead", its path cut with an ellipsis when long, on its own line on a
// phone.
import { useEffect, useLayoutEffect, useState } from 'react'
import { Host } from '../../icons'
import { guard } from '../../lib/guard'
import { holdsUnmarked, markOffer, markPaths, writePortable, type MarkOffer } from '../../lib/hostMarks'
import { Button } from '../../ui/Button'
import { Select } from '../../ui/Select'
import { problemOf } from '../../components/ProblemNotice'
import s from './HostMarkStep.module.css'

const stepGuard = guard('ui_host_mark_step', 'a refusal of local paths alone offers no step to mark them with their host')

export function HostMarkStep({ error, body, onBody, onPost, busy, onShown }: { error: unknown; body: string; onBody: (b: string) => void; onPost: () => void; busy?: boolean; onShown?: (paths: number) => void }) {
  // The offer is read once per refusal, from the text that was posted: its
  // offsets name places in that text, not in the draft as it is edited.
  const [seen, setSeen] = useState<{ error: unknown; offer: MarkOffer | null }>({ error: undefined, offer: null })
  let offer = seen.offer
  if (error !== seen.error) {
    offer = error && !stepGuard.off() ? markOffer(problemOf(error), body) : null
    setSeen({ error, offer })
  }
  const hosts = offer?.hosts ?? []
  const [host, setHost] = useState('')
  const [unchosen, setUnchosen] = useState(false)
  // The marked draft posts once the composer holds it.
  const [pending, setPending] = useState<string>()
  useEffect(() => {
    if (pending === undefined || body !== pending) return
    setPending(undefined)
    onPost()
  }, [body, pending, onPost])
  const paths = (offer?.paths ?? []).filter((p) => holdsUnmarked(body, p.path))
  // How many paths the step offers, for the refusal above to point at it,
  // before it paints, so the long refusal is never drawn or announced first.
  useLayoutEffect(() => onShown?.(paths.length), [paths.length, onShown])
  if (!offer || paths.length === 0) return null
  const chosen = host || (hosts.length === 1 ? hosts[0] : '')
  const one = paths.length === 1
  const mark = () => {
    if (!chosen) return setUnchosen(true)
    const next = markPaths(
      body,
      paths.map((p) => p.path),
      chosen,
    )
    setPending(next)
    onBody(next)
  }
  return (
    <section className={s.step} aria-labelledby="host-mark-h" data-testid="host-mark-step">
      <h3 className={s.title} id="host-mark-h">
        {one ? 'Mark it as a path on a host?' : 'Mark them as paths on a host?'}
      </h3>
      <p className={s.lead}>A reader sees each path with its host, and Copy. Inside a mark, only the path rules stop checking.</p>
      <ul className={s.paths}>
        {paths.map((p) => (
          <li key={p.path} data-testid="host-mark-path">
            <span className={s.path}>
              <code data-testid="host-mark-path-text">{p.path}</code>
              {chosen && (
                <span className={s.on}>
                  <Host size={12} /> on <strong>{chosen}</strong>
                </span>
              )}
            </span>
            {p.home && (
              <span className={s.home}>
                Stored as <code>{p.home}</code>. Where it works on every host, write that instead.{' '}
                <Button size="sm" className={s.portable} onClick={() => onBody(writePortable(body, p.path, p.home!))} title={`Write ${p.home} instead`}>
                  Write <span className={s.portablePath}>{p.home}</span> instead
                </Button>
              </span>
            )}
          </li>
        ))}
      </ul>
      <div className={s.row}>
        <Select
          label={one ? 'Host' : paths.length === 2 ? 'Host for both' : 'Host for all'}
          value={chosen}
          onChange={(e) => (setHost(e.target.value), setUnchosen(false))}
          options={[...(chosen ? [] : [{ value: '', label: 'Choose a host' }]), ...hosts.map((h) => ({ value: h, label: h }))]}
          error={unchosen ? 'Choose the host the paths are on.' : undefined}
          className={s.host}
          data-testid="host-mark-host"
        />
      </div>
      <div className={s.row}>
        <Button variant="primary" busy={busy || pending !== undefined} onClick={mark} data-testid="host-mark-post">
          Mark and post
        </Button>
        <span className={s.note}>Recorded with your name and the host.</span>
      </div>
    </section>
  )
}
