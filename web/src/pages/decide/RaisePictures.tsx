// An option's pictures on the raise form (slice 4 plan, section 6; R133;
// decision-pictures.html view 5): Add pictures uploads to the ticket the form
// names in Blocks or About tickets; each picture shows with its caption
// field (24 characters, naming the view) and Remove, which withdraws it;
// one uploading keeps its chip; a picture whose ticket the form no longer
// names says so in place, and Ask refuses as the server would.
import { useRef } from 'react'
import { Plus, Trash } from '../../icons'
import { canRetry, uploadStatus, type Upload, type Uploads } from '../../lib/uploads'
import { Button } from '../../ui/Button'
import { TextField } from '../../ui/TextField'
import { Thumbnail } from '../../ui/Thumbnail'
import { UploadChip, UploadChips } from '../../ui/UploadChip'
import s from './Decide.module.css'

/** At most this many pictures on an option (R133). */
export const OPTION_PICTURES_MAX = 8

export function OptionPictures({ optionKey, uploads, mine, captions, named, onCaption, onAdd }: { optionKey: string; uploads: Uploads; mine: Upload[]; captions: Record<string, string>; named: ReadonlySet<string>; onCaption: (key: string, v: string) => void; onAdd: (files: File[]) => void }) {
  const file = useRef<HTMLInputElement>(null)
  const stored = mine.filter((u) => u.state === 'stored')
  const pending = mine.filter((u) => u.state !== 'stored')
  const room = OPTION_PICTURES_MAX - mine.filter((u) => u.state !== 'refused').length
  return (
    <div className={s.answerPics} data-testid="raise-option-pictures">
      {stored.length > 0 && (
        <ul className={s.picEdits} aria-label={`Option ${optionKey}’s pictures`}>
          {stored.map((u) => (
            <li key={u.key} className={s.picEditWide} data-testid="raise-picture">
              <Thumbnail picture={{ key: u.key, id: u.ack?.id, ticket: u.ticket, src: u.preview, href: u.preview, alt: captions[u.key] || u.alt, state: 'ready' }} size="sm" label={`${u.name} on option ${optionKey}`} />
              <TextField label="Caption" value={captions[u.key] ?? ''} onChange={(e) => onCaption(u.key, e.target.value)} maxLength={24} hint="Names the view: On a desktop" data-testid="raise-picture-caption" />
              {!named.has(u.ticket) && (
                <p className={s.picFlag} role="status">
                  On {u.ticket}, which this decision no longer names.
                </p>
              )}
              <Button variant="ghost" size="sm" icon={<Trash size={14} />} className={s.picRemove} onClick={() => uploads.cancel(u.key)} aria-label={`Remove ${u.name}: it is withdrawn`} data-testid="raise-picture-remove">
                Remove
              </Button>
            </li>
          ))}
        </ul>
      )}
      {pending.length > 0 && (
        <UploadChips refused={pending.some((u) => u.state === 'refused')}>
          {pending.map((u) => (
            <UploadChip
              key={u.key}
              name={u.name}
              size={u.size}
              preview={u.preview}
              picture={u.picture}
              state={u.state}
              progress={u.progress}
              status={uploadStatus(u)}
              fix={u.state === 'refused' ? u.problem?.fix : undefined}
              onCancel={() => uploads.cancel(u.key)}
              onRetry={u.state === 'refused' && canRetry(u.problem) ? () => uploads.retry(u.key) : undefined}
              onDismiss={() => uploads.dismiss(u.key)}
            />
          ))}
        </UploadChips>
      )}
      <p className={s.picAdd}>
        <Button variant="ghost" size="sm" icon={<Plus size={14} />} disabled={!uploads.ticket || room <= 0} onClick={() => file.current?.click()} data-testid="raise-add-pictures">
          Add pictures<span className="sr-only"> to option {optionKey}</span>
        </Button>
        <span className={s.picHint}>{!uploads.ticket ? 'Name a ticket in Blocks or About tickets first.' : room <= 0 ? `At most ${OPTION_PICTURES_MAX} pictures.` : `On ${uploads.ticket}. Give every option the same views in the same order.`}</span>
        <input
          ref={file}
          type="file"
          hidden
          multiple
          accept="image/png,image/jpeg,image/gif,image/webp"
          data-testid="raise-picture-file"
          onChange={(e) => {
            onAdd([...(e.target.files ?? [])].slice(0, Math.max(0, room)))
            e.target.value = ''
          }}
        />
      </p>
    </div>
  )
}
