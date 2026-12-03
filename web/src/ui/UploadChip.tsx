// UploadChip: one file uploading under the shared editor, an answer form or
// a raise form (slice 4 plan, section 6; attach.md, view 2). Uploading with
// its progress and Cancel; checking, while the server reads the file for
// paths and keys; refused by the lint (its rule and fix), by type (415) or
// size (413), or the store not answering, with Try again. Each file is its
// own chip: one refused never stops another.
//
// Props:
//
//   name, size     string, number           the file's name and size in bytes
//   preview        string                   the browser's own copy of a picture (blob:)
//   picture        boolean                  a picture, or a file (its mark)
//   state          'held' | 'uploading' | 'checking' | 'stored' | 'refused'
//                                           (held: kept in the browser until its
//                                           ticket is made, with Remove)
//   progress       number                   0 to 1
//   status         string                   the state in words ("Uploading to PA-9 · 64%")
//   fix            ReactNode                a refusal's rule and fix
//   onCancel       () => void               Cancel: stops it, or withdraws it once stored
//   onRetry        () => void               Try again, where sending it again can help
//   onDismiss      () => void               Dismiss a refusal
//   testId
//
// UploadChips holds a form's chips: announced politely while they upload,
// and at once (role="alert") when one is refused.
import type { ReactNode } from 'react'
import { Ban, FileIcon, ImageIcon, Warning } from '../icons'
import { bytesText } from '../lib/attachments'
import { cx } from '../lib/cx'
import { Button } from './Button'
import s from './UploadChip.module.css'

export interface UploadChipProps {
  name: string
  size: number
  preview?: string
  picture?: boolean
  state: 'held' | 'uploading' | 'checking' | 'stored' | 'refused'
  progress: number
  status: string
  fix?: ReactNode
  /** A refusal of the file itself (type or size), drawn with the ban mark. */
  banned?: boolean
  onCancel?: () => void
  onRetry?: () => void
  onDismiss?: () => void
  testId?: string
}

export function UploadChip(p: UploadChipProps) {
  const refused = p.state === 'refused'
  const working = p.state === 'uploading' || p.state === 'checking'
  return (
    <div className={cx(s.chip, refused && s.refused)} data-testid={p.testId ?? 'upload-chip'} data-state={p.state}>
      {p.preview ? (
        <span className={s.pic} aria-hidden="true">
          <img src={p.preview} alt="" />
        </span>
      ) : (
        <span className={s.mark} aria-hidden="true">
          {p.picture ? <ImageIcon size={16} /> : <FileIcon size={16} />}
        </span>
      )}
      <span className={s.nm}>
        {p.name} <span className={s.sz}>{bytesText(p.size)}</span>
      </span>
      <span className={s.st}>
        {working && (
          <span className={s.bar} aria-hidden="true">
            <span style={{ width: `${Math.round(p.progress * 100)}%` }} />
          </span>
        )}
        {refused && (p.banned ? <Ban size={14} /> : <Warning size={14} />)}
        {p.status}
      </span>
      {working && p.onCancel && (
        <Button variant="ghost" size="sm" className={s.act} onClick={p.onCancel} aria-label={`Cancel the upload of ${p.name}`}>
          Cancel
        </Button>
      )}
      {refused && p.onRetry && (
        <Button size="sm" className={s.act} onClick={p.onRetry}>
          Try again
        </Button>
      )}
      {refused && !p.onRetry && p.onDismiss && (
        <Button variant="ghost" size="sm" className={s.act} onClick={p.onDismiss} aria-label={`Dismiss: ${p.name} was not attached`}>
          Dismiss
        </Button>
      )}
      {p.state === 'held' && p.onCancel && (
        <Button variant="ghost" size="sm" className={s.act} onClick={p.onCancel} aria-label={`Remove ${p.name}`}>
          Remove
        </Button>
      )}
      {p.state === 'stored' && p.onCancel && (
        <Button variant="ghost" size="sm" className={s.act} onClick={p.onCancel} aria-label={`Withdraw ${p.name}`}>
          Withdraw
        </Button>
      )}
      {p.fix && <span className={s.fix}>{p.fix}</span>}
    </div>
  )
}

export function UploadChips({ children, refused, testId }: { children: ReactNode; refused?: boolean; testId?: string }) {
  return (
    <div className={s.chips} role={refused ? 'alert' : 'status'} aria-live={refused ? undefined : 'polite'} data-testid={testId ?? 'upload-chips'}>
      {children}
    </div>
  )
}
