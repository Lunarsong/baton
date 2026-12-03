// Docs' Import… (docs.html's Import dialog, R359): a person chooses a
// markdown file and the pictures it cites, in one go; the dialog names the
// file, the sections found from its headings and the pictures it will
// upload, with an optional Path in the repository prefilled with the file's
// name. A browser knows a file's name and bytes, not its repository, commit
// or history, so in place of docs.html's history tickbox a line says how to
// bring its history as versions. Import as version 1 sends doc.import as a
// multipart form: the body, then each picture under the path the text
// cites. The pictures' limits are checked here, before anything is sent.
import { useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { api, call } from '../../api/client'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Upload } from '../../icons'
import { docHref } from '../../lib/docs'
import { importPlan, markdownOf, repoPathRefusal, type ImportPlan } from '../../lib/docImport'
import { plural } from '../../lib/format'
import { Button } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { TextField } from '../../ui/TextField'
import s from './ImportDialog.module.css'

interface Chosen {
  name: string
  text: string
  plan: ImportPlan<File>
}

/** What the person chose: the markdown file read and planned, or why not. */
type Choice = { ok: Chosen } | { refusal: string }

async function read(files: File[]): Promise<Choice> {
  const m = markdownOf(files)
  if (!m.file) return { refusal: m.refusal! }
  const text = await m.file.text()
  return { ok: { name: m.file.name, text, plan: importPlan(m.file.name, text, m.pictures) } }
}

/** doc.import as a multipart form: the body as JSON, then each picture under the path the text cites. */
async function send(ws: string, c: Chosen, path: string, key: string) {
  const body = { title: c.plan.title, text: c.text, repo_path: path || undefined, idempotency_key: key }
  const form = new FormData()
  form.append('body', new Blob([JSON.stringify(body)], { type: 'application/json' }))
  for (const p of c.plan.pictures) form.append('file', p.file, p.path)
  return call(() => api.POST('/v1/workspaces/{ws}/docs/import', { params: { path: { ws } }, body: body as never, bodySerializer: () => form }))
}

/** The Import… button, its file chooser and the dialog. */
export function ImportButton({ ws }: { ws: string }) {
  const input = useRef<HTMLInputElement>(null)
  const [choice, setChoice] = useState<Choice>()
  // Each choice opens a fresh dialog: its path, key and failure start over.
  const [round, setRound] = useState(0)
  const pick = () => {
    if (input.current) input.current.value = ''
    input.current?.click()
  }
  return (
    <>
      <Button onClick={pick} aria-haspopup="dialog" data-testid="docs-import">
        <Upload size={14} />
        Import…
      </Button>
      <input
        ref={input}
        type="file"
        multiple
        hidden
        accept=".md,.markdown,text/markdown,image/*"
        onChange={(e) => {
          const files = [...(e.target.files ?? [])]
          if (files.length)
            void read(files).then((c) => {
              setChoice(c)
              setRound((r) => r + 1)
            })
        }}
      />
      {choice && <ImportDialog key={round} ws={ws} choice={choice} onAgain={pick} onClose={() => setChoice(undefined)} />}
    </>
  )
}

/** Focus goes back to Import… when the dialog closes. */
const importButton = () => document.querySelector<HTMLElement>('[data-testid="docs-import"]')

function ImportDialog({ ws, choice, onAgain, onClose }: { ws: string; choice: Choice; onAgain: () => void; onClose: () => void }) {
  const navigate = useNavigate()
  const c = 'ok' in choice ? choice.ok : undefined
  const [path, setPath] = useState(c?.name ?? '')
  const [key] = useState(() => `import-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState<unknown>()
  const refusal = 'refusal' in choice ? choice.refusal : c?.plan.refusal
  const pathWrong = repoPathRefusal(path)
  const go = async () => {
    if (!c || refusal || pathWrong) return
    setBusy(true)
    setFailed(undefined)
    try {
      const ack = await send(ws, c, path.trim(), key)
      invalidate((k) => k.startsWith(`doc.list:${ws}`) || k.startsWith(`doc.list:arc:${ws}`))
      navigate(docHref(ws, ack.doc))
    } catch (e) {
      setFailed(e)
      setBusy(false)
    }
  }
  const plan = c?.plan
  return (
    <Dialog
      title={c ? `Import ${c.name}` : 'Import a document'}
      onClose={onClose}
      fill
      testid="import-dialog"
      returnFocus={importButton}
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" disabled={!c || !!refusal || !!pathWrong || busy} onClick={() => void go()}>
            Import as version 1
          </Button>
        </>
      }
    >
      {plan && c && (
        <>
          <p className={s.from} data-testid="import-from">
            From <code>{c.name}</code> · {plural(plan.sections.length, 'section')} · {plural(plan.pictures.length, 'picture')}
          </p>
          <ul className={s.sections} data-testid="import-sections">
            {plan.sections.map((x, i) => (
              <li key={i}>
                <span className={s.n}>{i + 1}</span>
                {x.title}
                {x.pictures > 0 && ` · ${plural(x.pictures, 'picture')}`}
              </li>
            ))}
          </ul>
          {plan.missing.length > 0 && (
            <p className={s.note} data-testid="import-missing">
              Not chosen, so {plan.missing.length === 1 ? 'it keeps its link' : 'they keep their links'}: {plan.missing.join(', ')}
            </p>
          )}
          {plan.unused.length > 0 && (
            <p className={s.note} data-testid="import-unused">
              Not cited by the file, so not sent: {plan.unused.join(', ')}
            </p>
          )}
          <fieldset className={s.history}>
            <legend>History</legend>
            <p className={s.v1}>
              <b>The file as version 1</b>
              <span>Version 1 links to the file’s place in the repository, when you give it.</span>
            </p>
            <TextField label="Path in the repository" hint="Optional" value={path} onChange={(e) => setPath(e.target.value)} maxLength={500} error={pathWrong} />
            <p className={s.note} data-testid="import-history">
              To bring its history as versions, run <code>baton doc import --history</code> in the repository, or ask the document’s agent to.
            </p>
          </fieldset>
        </>
      )}
      {refusal && (
        <p className={s.refusal} role="alert" data-testid="import-refusal">
          {refusal}
        </p>
      )}
      {refusal && (
        <Button variant="ghost" onClick={onAgain}>
          Choose again…
        </Button>
      )}
      {failed !== undefined && <ProblemNotice error={failed} title="The file wasn’t imported" />}
    </Dialog>
  )
}
