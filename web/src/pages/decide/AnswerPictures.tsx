// An answer's pictures (slice 4 plan, section 6; ruling 22;
// decision-pictures.html view 3): the comment stays plain text, stored byte
// for byte (I13), and its pictures sit under it: Add picture, or an image
// pasted into the comment, uploads to the ticket the decision blocks or is
// about; each stored picture shows with Remove, which withdraws it, since
// nothing cites it before Send (ruling 32); one uploading keeps its chip,
// and Send waits for it. At most four.
import { useRef, useState } from 'react'
import { Plus, Trash } from '../../icons'
import { attachmentRef, refsById, type AttachmentInfo, type DecisionImage } from '../../lib/attachments'
import { imagePicture } from '../../lib/decisionPictures'
import { ImageViewer } from '../../ui/ImageViewer'
import { canRetry, uploadStatus, type Upload, type Uploads } from '../../lib/uploads'
import { Button } from '../../ui/Button'
import { PictureStrip } from '../../ui/PictureStrip'
import { Thumbnail, type Picture } from '../../ui/Thumbnail'
import { UploadChip, UploadChips } from '../../ui/UploadChip'
import s from './Decide.module.css'

/** At most this many pictures with an answer (ruling 22). */
export const ANSWER_PICTURES_MAX = 4

/** The answer's stored pictures as the kit shows them: the browser's own copy until the decision is read again. */
export function answerPictures(us: readonly Upload[]): Picture[] {
  return us.filter((u) => u.state === 'stored' && u.ack && u.picture).map((u) => ({ key: u.key, id: u.ack!.id, ticket: u.ticket, src: u.preview, href: u.preview, alt: u.alt, state: 'ready' }))
}

/** The answer body's images, in the order they were added. */
export function answerImages(us: readonly Upload[]) {
  return us.filter((u) => u.state === 'stored' && u.ack && u.picture).map((u) => ({ image: attachmentRef(u.ack!.id) }))
}

export function AnswerPictures({ uploads, locked, onOpen }: { uploads: Uploads; locked: boolean; onOpen: (i: number) => void }) {
  const file = useRef<HTMLInputElement>(null)
  const stored = answerPictures(uploads.uploads)
  const pending = uploads.uploads.filter((u) => u.state !== 'stored')
  const room = ANSWER_PICTURES_MAX - stored.length - pending.filter((u) => u.state !== 'refused').length
  const ticket = uploads.ticket
  return (
    <div className={s.answerPics} data-testid="answer-pictures">
      {stored.length > 0 && (
        <ul className={s.picEdits} aria-label="Pictures with your answer">
          {stored.map((p, i) => (
            <li key={p.key} className={s.picEdit}>
              <Thumbnail picture={p} size="sm" onOpen={() => onOpen(i)} label={`Open ${p.alt}`} testId="answer-picture" />
              <Button
                variant="ghost"
                size="sm"
                icon={<Trash size={14} />}
                disabled={locked}
                className={s.picRemove}
                onClick={() => uploads.cancel(p.key)}
                aria-label={`Remove ${p.alt}: it is withdrawn, since nothing cites it yet`}
                data-testid="answer-picture-remove"
              >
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
      {ticket ? (
        <p className={s.picAdd}>
          <Button variant="ghost" size="sm" icon={<Plus size={14} />} disabled={locked || room <= 0} onClick={() => file.current?.click()} data-testid="answer-add-picture">
            Add picture
          </Button>
          <span className={s.picHint}>{room <= 0 ? `At most ${ANSWER_PICTURES_MAX} pictures.` : `On ${ticket}; paste one into the comment too.`}</span>
          <input
            ref={file}
            type="file"
            hidden
            multiple
            accept="image/png,image/jpeg,image/gif,image/webp"
            data-testid="answer-file"
            onChange={(e) => {
              for (const f of [...(e.target.files ?? [])].slice(0, Math.max(0, room))) void uploads.add(f, { source: 'pick' })
              e.target.value = ''
            }}
          />
        </p>
      ) : null}
    </div>
  )
}

/** The answer's pictures once sent: the strip under the comment as written. */
export function SentPictures({ pictures, onOpen }: { pictures: readonly Picture[]; onOpen: (i: number) => void }) {
  if (pictures.length === 0) return null
  return <PictureStrip pictures={pictures} label="Pictures with your answer" onOpen={onOpen} size="sm" testId="sent-pictures" />
}

/**
 * An answer's pictures wherever it is quoted (the decision's page, a
 * ratification, a decision entry on a ticket, copied byte for byte with the
 * answer, I13): a small strip under the comment, from the read's refs,
 * opening its own viewer. A picture its read does not list keeps its place.
 */
export function QuotedPictures({ images, refs, who, testid = 'answer-pictures-shown' }: { images: readonly DecisionImage[] | null | undefined; refs: readonly AttachmentInfo[] | null | undefined; who: string; testid?: string }) {
  const [at, setAt] = useState<number>()
  const list = images ?? []
  if (list.length === 0) return null
  const byId = refsById(refs)
  const pictures = list.map((img, i) => imagePicture(img, byId, `answer-${i}`, `${who}’s answer`))
  return (
    <div className={s.answerPart}>
      <PictureStrip pictures={pictures} label={`Pictures with ${who}’s answer`} onOpen={setAt} size="sm" testId={testid} />
      {at !== undefined && pictures[at] && (
        <ImageViewer pictures={pictures} index={at} setName={(_p, i, n) => `${who}’s answer · ${i + 1} of ${n}`} title={(p) => p.caption || p.alt} backLabel="the answer" onClose={() => setAt(undefined)} />
      )}
    </div>
  )
}
